package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/domain/issues/issuesync"
	"github.com/guilbep/git-board/domain/releases"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/fake"
	"github.com/guilbep/git-board/kernel"
	"github.com/guilbep/git-board/tools/ghproject"
)

// sendingBoard is a board in a new repository, written as me.
func sendingBoard(t *testing.T) *Board {
	t.Helper()
	dir := t.TempDir()
	if out, err := exec.Command("git", "-C", dir, "init", "-q", "-b", "main").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	b, err := Open(t.Context(), dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { b.Close() })
	me, err := b.People.New(t.Context(), "me", "")
	if err != nil {
		t.Fatal(err)
	}
	b.Issues.Me = me.ID
	return b
}

func newIssue(t *testing.T, b *Board, ops ...kernel.Op) *issuesync.Issue {
	t.Helper()
	is, err := issuesync.CreateIssue(t.Context(), b.Kernel, ops...)
	if err != nil {
		t.Fatal(err)
	}
	return is
}

func doIssue(t *testing.T, b *Board, id string, ops ...kernel.Op) *issuesync.Issue {
	t.Helper()
	is, err := issuesync.DoIssue(t.Context(), b.Kernel, id, ops...)
	if err != nil {
		t.Fatal(err)
	}
	return is
}

func syncRun(t *testing.T, b *Board, run ForgeRun) {
	t.Helper()
	if _, err := b.SyncForges(t.Context(), WaySync, run); err != nil {
		t.Fatal(err)
	}
}

// checked is the summary of run, a check made for it.
func checked(t *testing.T, b *Board, run ForgeRun) *Sending {
	t.Helper()
	s := NewSending()
	run.DryRun, run.Sending = true, s
	syncRun(t, b, run)
	return s
}

// The summary says what a run would send: its counts, each write with its
// old and its new text, and who may read the forge. The check writes
// nothing. The run with it then sends that, and nothing waits.
func TestSendingSaysWhatGoesOut(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	b := sendingBoard(t)
	me := b.Issues.Me
	is := newIssue(t, b, issuesync.NewCreate(string(me), "One", "text"), issuesync.NewComment(string(me), "hello"))
	gone := newIssue(t, b, issuesync.NewCreate(string(me), "Gone", ""))
	f := fake.New("example.com/p")
	f.SetVisibility(forge.Public)
	run := ForgeRun{Forges: []NamedForge{{Name: "p", Kind: "github", Project: "o/r", Forge: f}}, AllowCreate: true}
	syncRun(t, b, run)
	if s := checked(t, b, run); !s.Nothing() || len(s.Forges) != 0 {
		t.Fatalf("nothing to send, and the summary says %+v", s.Forges)
	}

	doIssue(t, b, is.ID, issuesync.SetTitle(string(me), "One, renamed"), issuesync.ChangeLabels(string(me), []string{"bug"}, nil),
		issuesync.EditText(string(me), is.Comments[0].ID, "hello again"), issuesync.NewComment(string(me), strings.Repeat("é", 300)))
	if _, err := b.Issues.Delete(t.Context(), gone.ID); err != nil {
		t.Fatal(err)
	}
	newIssue(t, b, issuesync.NewCreate(string(me), "Two", "new"), issuesync.ChangeLabels(string(me), []string{"new"}, nil))
	sent := len(f.Writes())
	s := checked(t, b, run)
	if len(f.Writes()) != sent {
		t.Fatalf("the check wrote %+v", f.Writes()[sent:])
	}
	if s.Nothing() || s.ID == "" || s.ID == NewSending().ID || len(s.Forges) != 1 {
		t.Fatalf("summary = %+v", s)
	}
	p := s.Forges[0]
	if p.Name != "p" || p.Kind != "github" || p.Project != "o/r" || p.Visibility != forge.Public {
		t.Errorf("forge = %+v", p)
	}
	if want := (SendingCounts{IssuesCreated: 1, IssuesChanged: 2, CommentsPosted: 1, CommentsEdited: 1}); p.Counts != want {
		t.Errorf("counts = %+v, want %+v", p.Counts, want)
	}
	var got []string
	for _, w := range p.Writes {
		got = append(got, w.Title+": "+strings.TrimSpace(w.What+" "+w.Field)+" "+w.Old+" -> "+w.New)
	}
	slices.Sort(got)
	want := []string{"Gone: close  -> " + issuesync.DeletedNote,
		"One, renamed: change label  -> bug", "One, renamed: change title One -> One, renamed",
		"One, renamed: comment  -> " + strings.Repeat("é", 239) + "…", "One, renamed: edit hello -> hello again",
		"Two: change label  -> new", "Two: create  -> new"}
	if !slices.Equal(got, want) {
		t.Errorf("writes:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	out, err := json.Marshal(s)
	if err != nil || !strings.Contains(string(out), `"counts":{"issues_created":1,"issues_changed":2,"comments_posted":1,"comments_edited":1,"releases_created":0,"releases_edited":0}`) {
		t.Errorf("%s, %v", out, err)
	}

	run.Sending = s
	syncRun(t, b, run)
	if n := len(f.Writes()) - sent; n != 8 || s.Waiting() != 0 { // the close is two writes
		t.Fatalf("the run made %d writes, want 8; %d wait: %+v", n, s.Waiting(), f.Writes()[sent:])
	}
	if s := checked(t, b, ForgeRun{Forges: run.Forges, AllowCreate: true}); !s.Nothing() {
		t.Errorf("after the run, still to send: %+v", s.Forges[0])
	}
}

// The board changed once its summary was shown: the run sends what was
// shown and still holds, and counts the rest; the next summary shows it.
func TestSendsOnlyWhatWasShown(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	b := sendingBoard(t)
	me := string(b.Issues.Me)
	is := newIssue(t, b, issuesync.NewCreate(me, "One", "text"), issuesync.NewComment(me, "hello"))
	f := fake.New("example.com/p")
	run := ForgeRun{Forges: []NamedForge{{Name: "p", Forge: f}}, AllowCreate: true}
	syncRun(t, b, run)
	doIssue(t, b, is.ID, issuesync.SetTitle(me, "shown"), issuesync.EditText(me, is.BodyOp, "shown"), issuesync.ChangeLabels(me, []string{"shown"}, nil))
	two := newIssue(t, b, issuesync.NewCreate(me, "Two", "shown"))
	s := checked(t, b, run)

	doIssue(t, b, is.ID, issuesync.EditText(me, is.BodyOp, "newer"), issuesync.ChangeLabels(me, []string{"newer"}, nil),
		issuesync.EditText(me, is.Comments[0].ID, "newer"), issuesync.NewComment(me, "newer"))
	doIssue(t, b, two.ID, issuesync.SetTitle(me, "Two, newer"))
	newIssue(t, b, issuesync.NewCreate(me, "Three", "newer"))
	run.Sending = s
	syncRun(t, b, run)
	got, _ := f.Get("1")
	if got.Title != "shown" || strings.Contains(got.Body, "newer") || !slices.Equal(got.Labels, []string{"shown"}) || len(got.Comments) != 1 || strings.Contains(got.Comments[0].Body, "newer") {
		t.Fatalf("the forge has %+v", got)
	}
	if len(f.All()) != 1 || s.Waiting() != 6 { // a body, a label, an edit, a comment, two issues
		t.Fatalf("%d issues on the forge, %d waiting, want 1 and 6", len(f.All()), s.Waiting())
	}

	run.Sending = checked(t, b, run)
	if c, want := run.Sending.Forges[0].Counts, (SendingCounts{IssuesCreated: 2, IssuesChanged: 1, CommentsPosted: 1, CommentsEdited: 1}); c != want {
		t.Errorf("the next summary counts %+v, want %+v", c, want)
	}
	syncRun(t, b, run)
	got, _ = f.Get("1")
	if !strings.Contains(got.Body, "newer") || len(got.Comments) != 2 || len(f.All()) != 3 || run.Sending.Waiting() != 0 {
		t.Fatalf("the forge has %+v, %d issues, %d waiting", got, len(f.All()), run.Sending.Waiting())
	}
}

// An issue pulled from one forge in the check, and shown as sent to
// another, gets another id in the run: it is still what was shown. One that
// arrives after the check waits.
func TestSendingKnowsWhatItPulled(t *testing.T) {
	t.Parallel()
	b := sendingBoard(t)
	from, to := fake.New("example.com/a"), fake.New("example.com/b")
	ann := forge.Account{ID: "7", Login: "ann"}
	from.Add(forge.Issue{Author: ann, Title: "Theirs", Body: "text", Labels: []string{"bug"}, Comments: []forge.Comment{{Author: ann, Body: "said"}}})
	run := ForgeRun{Forges: []NamedForge{{Name: "a", Forge: from}, {Name: "b", Forge: to}}, AllowCreate: true}
	s := checked(t, b, run)
	if len(s.Forges) != 1 || s.Forges[0].Name != "b" || s.Forges[0].Counts != (SendingCounts{IssuesCreated: 1, CommentsPosted: 1}) {
		t.Fatalf("summary = %+v", s.Forges)
	}
	from.Add(forge.Issue{Author: ann, Title: "Later"})
	run.Sending = s
	syncRun(t, b, run)
	list, err := b.Issues.List(t.Context(), issues.ListReq{})
	if err != nil || len(list) != 2 {
		t.Fatalf("ls = %+v, %v", list, err)
	}
	if slices.ContainsFunc(list, func(is issues.Issue) bool { return is.ID == s.Forges[0].Writes[0].Issue }) {
		t.Fatal("the check's issue has the board's id: this proves nothing")
	}
	all := to.All()
	if len(all) != 1 || all[0].Title != "Theirs" || !slices.Equal(all[0].Labels, []string{"bug"}) || len(all[0].Comments) != 1 || s.Waiting() != 1 {
		t.Fatalf("the other forge has %+v, %d waiting", all, s.Waiting())
	}
}

// Creations that wait for consent are held, not newer: the run says so as
// it does today, and creates none, whatever its own consent.
func TestSendingHoldsCreations(t *testing.T) {
	t.Parallel()
	b := sendingBoard(t)
	newIssue(t, b, issuesync.NewCreate(string(b.Issues.Me), "One", ""))
	f := fake.New("example.com/p")
	run := ForgeRun{Forges: []NamedForge{{Name: "p", Forge: f}}}
	s := checked(t, b, run)
	if len(s.Forges) != 1 || s.Forges[0].Held != 1 || !s.Nothing() {
		t.Fatalf("summary = %+v", s.Forges)
	}
	for _, allow := range []bool{false, true} {
		var held []string
		run.Sending, run.AllowCreate = s, allow
		run.See = func(e SyncEvent) {
			if e.What == "held" {
				held = append(held, e.Text(false, ""))
			}
		}
		syncRun(t, b, run)
		if want := []string{"1 issues not created: they need consent, the first sync with this forge"}; len(f.All()) != 0 || s.Waiting() != 0 || !slices.Equal(held, want) {
			t.Fatalf("allow %v: %d created, %d waiting, held %q", allow, len(f.All()), s.Waiting(), held)
		}
	}
}

// A release is in the summary as the issues are, and one whose notes moved
// since waits.
func TestSendingReleases(t *testing.T) {
	t.Parallel()
	b := sendingBoard(t)
	book := b.Book()
	record := func(tag, notes string) string {
		t.Helper()
		for _, args := range [][]string{{"-c", "user.name=a", "-c", "user.email=a@x", "commit", "-q", "--allow-empty", "-m", tag}, {"tag", tag}} {
			if out, err := exec.Command("git", append([]string{"-C", b.Dir}, args...)...).CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v\n%s", args, err, out)
			}
		}
		commit, err := gitRun(t.Context(), b.Dir, "rev-parse", "HEAD")
		if err != nil {
			t.Fatal(err)
		}
		r, err := book.Create(t.Context(), releases.Record{Commit: strings.TrimSpace(commit)})
		if err != nil {
			t.Fatal(err)
		}
		if err := book.SetNotes(t.Context(), r.ID, notes); err != nil {
			t.Fatal(err)
		}
		return r.ID
	}
	first := record("v1.0.0", "The first.")
	f := fake.New("example.com/p")
	run := ForgeRun{Forges: []NamedForge{{Name: "p", Forge: f}}}
	bodies := func() string {
		rs, err := f.Releases(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, r := range rs {
			out = append(out, r.Tag+" "+r.Body)
		}
		slices.Sort(out)
		return strings.Join(out, ", ")
	}
	syncRun(t, b, run)
	if err := book.SetNotes(t.Context(), first, "The first, edited."); err != nil {
		t.Fatal(err)
	}
	second := record("v1.1.0", "The second.")
	s := checked(t, b, run)
	if got := bodies(); got != "v1.0.0 The first." {
		t.Fatalf("the check left %q", got)
	}
	want := []SendingWrite{{Title: "v1.0.0", What: "release", Field: "edited", Old: "The first.", New: "The first, edited."},
		{Title: "v1.1.0", What: "release", Field: "created", New: "The second."}}
	if len(s.Forges) != 1 || !reflect.DeepEqual(s.Forges[0].Writes, want) || s.Forges[0].Counts != (SendingCounts{ReleasesCreated: 1, ReleasesEdited: 1}) {
		t.Fatalf("summary = %+v", s.Forges)
	}
	if err := book.SetNotes(t.Context(), second, "The second, newer."); err != nil {
		t.Fatal(err)
	}
	run.Sending = s
	syncRun(t, b, run)
	if got := bodies(); got != "v1.0.0 The first, edited." || s.Waiting() != 1 {
		t.Fatalf("the run left %q, %d waiting", got, s.Waiting())
	}
	run.Sending = nil
	syncRun(t, b, run)
	if got := bodies(); got != "v1.0.0 The first, edited., v1.1.0 The second, newer." {
		t.Fatalf("the next run left %q", got)
	}
}

// The Project's edits are in a whole sync's summary, and one newer than it
// waits, its value still to send. Serial: projectBoard swaps OpenProjectV2.
func TestSendingProject(t *testing.T) {
	b, p := projectBoard(t)
	ctx := t.Context()
	if _, err := b.ProjectRun(ctx, ghproject.Labels, true, 0); err != nil {
		t.Fatal(err)
	}
	move := func(n, from, to string) {
		t.Helper()
		if _, err := b.Issues.ChangeLabels(ctx, issueOf(t, b, n), []string{"status:" + to}, []string{"status:" + from}); err != nil {
			t.Fatal(err)
		}
	}
	whole := func(s *Sending, dry bool) (note string) {
		t.Helper()
		if err := b.SyncWhole(ctx, Whole{Remote: "origin", DryRun: dry, Sending: s, Step: func(name, state, line string) {
			if name == StepProject && state == "done" {
				note = line
			}
		}}); err != nil {
			t.Fatal(err)
		}
		return note
	}
	move("1", "ready", "in-review")
	s := NewSending()
	whole(s, true)
	if s.Project == nil || *s.Project != (SendingProject{Name: "o/1", Edits: 1}) || s.Nothing() || len(p.Writes()) != 0 {
		t.Fatalf("summary = %+v, writes %q", s.Project, p.Writes())
	}
	move("2", "backlog", "in-review")
	if note := whole(s, false); note != "2 issue(s) matched, 1 Project write(s), 1 newer waiting" || s.Waiting() != 1 {
		t.Errorf("note %q, %d waiting", note, s.Waiting())
	}
	if w := p.Writes(); !slices.Equal(w, []string{"#1 Status = In review"}) {
		t.Fatalf("writes %q", w)
	}
	whole(nil, false)
	whole(nil, false)
	if w := p.Writes(); !slices.Equal(w, []string{"#1 Status = In review", "#2 Status = In review"}) {
		t.Fatalf("after the next runs, writes %q", w)
	}
}

// What the git push of a whole sync sends is in its summary, with who may
// read it; that push alone asks nothing. Serial: it swaps OpenForge.
func TestSendingGit(t *testing.T) {
	orig := OpenForge
	t.Cleanup(func() { OpenForge = orig })
	OpenForge = func(_ context.Context, f forge.Table) (forge.Forge, error) {
		x := fake.New(f.Host + "/" + f.Project)
		x.SetVisibility(forge.Public)
		return x, nil
	}
	b := pushBoard(t, "https://github.com/acme/pub.git", "")
	newIssue(t, b, issuesync.NewCreate("a", "One", ""))
	check := func() *Sending {
		t.Helper()
		s := NewSending()
		if err := b.SyncWhole(t.Context(), Whole{Remote: "pub", DryRun: true, Sending: s}); err != nil {
			t.Fatal(err)
		}
		return s
	}
	if s := check(); s.Git == nil || *s.Git != (SendingGit{Remote: "pub", Visibility: forge.Public, Issues: 1}) || !s.Nothing() {
		t.Fatalf("git = %+v, nothing %v", s.Git, s.Nothing())
	}
	if _, err := b.Push(t.Context(), "pub"); err != nil {
		t.Fatal(err)
	}
	if s := check(); s.Git != nil {
		t.Fatalf("all pushed, and git = %+v", s.Git)
	}
}

// A Project the file doesn't let git-board write to gets nothing, so the
// summary says nothing of it.
func TestSendingProjectReadOnly(t *testing.T) {
	t.Parallel()
	s := NewSending()
	s.project(ghproject.Report{Project: "o/1", Plan: ghproject.Plan{Edits: []ghproject.Edit{{ItemID: "x"}}}})
	if s.Project != nil || !s.Nothing() {
		t.Errorf("summary = %+v", s.Project)
	}
}

// A board kept outside plain git can't be checked: the summary says why,
// and a run with it sends all, as the person said yes to.
func TestSendingUnknown(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"config", "board.datastore", "markdown:issues"}} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	b, err := Open(t.Context(), dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	me, err := b.People.New(t.Context(), "me", "")
	if err != nil {
		t.Fatal(err)
	}
	newIssue(t, b, issuesync.NewCreate(string(me.ID), "One", ""))
	f := fake.New("example.com/p")
	run := ForgeRun{Forges: []NamedForge{{Name: "p", Forge: f}}, AllowCreate: true}
	s := checked(t, b, run)
	if s.Unknown == "" || s.Nothing() || len(f.All()) != 0 {
		t.Fatalf("summary = %+v", s)
	}
	run.Sending = s
	syncRun(t, b, run)
	if len(f.All()) != 1 || s.Waiting() != 0 {
		t.Fatalf("%d on the forge, %d waiting", len(f.All()), s.Waiting())
	}
}

// Past the first writes the summary keeps the counts, and the run still
// knows each one as shown.
func TestSendingManyWrites(t *testing.T) {
	t.Parallel()
	s := NewSending()
	at := func(i int) issuesync.Write {
		return issuesync.Write{Forge: "example.com/p", Issue: fmt.Sprint(i), What: issuesync.WriteCreate}
	}
	for i := range maxSendingWrites + 5 {
		s.wrote(at(i))
	}
	may, _ := s.hooks(false)
	if f := s.Forges[0]; len(f.Writes) != maxSendingWrites || f.Counts.IssuesCreated != maxSendingWrites+5 || !may(at(maxSendingWrites+4)) || may(at(maxSendingWrites+5)) {
		t.Errorf("%d writes shown, counts %+v", len(f.Writes), f.Counts)
	}
}

// What makes a write another one than the one shown.
func TestWriteKey(t *testing.T) {
	t.Parallel()
	base := issuesync.Write{Forge: "f", Issue: "i", Title: "T", What: issuesync.WriteEdit, New: "x", Comment: "c", Meta: map[string]string{"thread:kind": "ask"}}
	with := func(change func(*issuesync.Write)) issuesync.Write { w := base; change(&w); return w }
	for name, w := range map[string]issuesync.Write{
		"the forge's text":  with(func(w *issuesync.Write) { w.Old = "moved" }),
		"the issue's title": with(func(w *issuesync.Write) { w.Title = "T2" }),
		"a key the marker doesn't carry": with(func(w *issuesync.Write) {
			w.Meta = map[string]string{"thread:kind": "ask", "other": "1"}
		}),
	} {
		if writeKey(w) != writeKey(base) {
			t.Errorf("%s made it another write", name)
		}
	}
	for name, w := range map[string]issuesync.Write{
		"another forge":          with(func(w *issuesync.Write) { w.Forge = "g" }),
		"another issue":          with(func(w *issuesync.Write) { w.Issue = "j" }),
		"another comment":        with(func(w *issuesync.Write) { w.Comment = "d" }),
		"another text":           with(func(w *issuesync.Write) { w.New = "y" }),
		"another marker":         with(func(w *issuesync.Write) { w.Meta = nil }),
		"another kind of write":  with(func(w *issuesync.Write) { w.What = issuesync.WriteComment }),
		"a label, added":         {Forge: "f", Issue: "i", What: issuesync.WriteChange, Field: "label", New: "x"},
		"the same label removed": {Forge: "f", Issue: "i", What: issuesync.WriteChange, Field: "label", Old: "x"},
	} {
		if writeKey(w) == writeKey(base) {
			t.Errorf("%s is the same write", name)
		}
	}
	label := issuesync.Write{Forge: "f", Issue: "i", What: issuesync.WriteChange, Field: "label", New: "x"}
	gone := label
	gone.Old, gone.New = "x", ""
	if writeKey(label) == writeKey(gone) {
		t.Error("a label added is the same write as one removed")
	}
	if editKey(ghproject.Edit{ItemID: "1", Field: "status", Arg: "a"}) == editKey(ghproject.Edit{ItemID: "2", Field: "status", Arg: "a"}) {
		t.Error("two items' edits are one")
	}
}

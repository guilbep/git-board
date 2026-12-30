package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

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
	t.Parallel()
	b := sendingBoard(t)
	me := b.Issues.Me
	is := newIssue(t, b, issuesync.NewCreate(string(me), "One", "text"), issuesync.NewComment(string(me), "hello"))
	gone := newIssue(t, b, issuesync.NewCreate(string(me), "Gone", ""))
	f := fake.New("example.com/p")
	f.SetVisibility(forge.Public)
	run := ForgeRun{Forges: []NamedForge{{Name: "p", Kind: "github", Project: "o/r", Forge: f}}, AllowCreate: true}
	syncRun(t, b, run)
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
	if s := checked(t, b, ForgeRun{Forges: run.Forges, AllowCreate: true}); !s.Nothing() || len(s.Forges) != 0 {
		t.Errorf("after the run, still to send: %+v", s.Forges)
	}
}

// The board changed once its summary was shown: the run sends what was
// shown and still holds, and counts the rest; the next summary shows it.
func TestSendsOnlyWhatWasShown(t *testing.T) {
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
	next := checked(t, b, run)
	if c, want := next.Forges[0].Counts, (SendingCounts{IssuesCreated: 2, IssuesChanged: 1, CommentsPosted: 1, CommentsEdited: 1}); c != want {
		t.Errorf("the next summary counts %+v, want %+v", c, want)
	}
}

// unlisted is a forge whose listing is empty, as when nothing changed there
// since the last run. The fake alone lists what a run wrote in the same
// second.
type unlisted struct{ *fake.Forge }

func (unlisted) Issues(context.Context, int64) ([]forge.Issue, error) { return nil, nil }

// Each kind of write on an issue the forge doesn't list: the check shows
// it, and the run with that summary sends it, one time, with nothing left
// waiting. A backup's own edit has no case: only a listing shows it.
func TestSendsWhatItShowedOfAnUnlistedIssue(t *testing.T) {
	t.Parallel()
	const me = "a"
	label := func(add, remove []string) func(*issuesync.Issue) kernel.Op {
		return func(*issuesync.Issue) kernel.Op { return issuesync.ChangeLabels(me, add, remove) }
	}
	for name, c := range map[string]struct {
		before []kernel.Op // the issue's, before the first sync
		op     func(*issuesync.Issue) kernel.Op
		ops    string // the forge's writes
	}{
		"title":            {op: func(*issuesync.Issue) kernel.Op { return issuesync.SetTitle(me, "T2") }, ops: "set-title"},
		"body":             {op: func(is *issuesync.Issue) kernel.Op { return issuesync.EditText(me, is.BodyOp, "B2") }, ops: "set-body"},
		"status":           {op: func(*issuesync.Issue) kernel.Op { return issuesync.SetStatus(me, issuesync.Closed) }, ops: "set-status"},
		"label added":      {op: label([]string{"new"}, nil), ops: "change-labels"},
		"label removed":    {before: []kernel.Op{issuesync.ChangeLabels(me, []string{"old"}, nil)}, op: label(nil, []string{"old"}), ops: "change-labels"},
		"assignee added":   {op: label([]string{"assignee:bob"}, nil), ops: "set-assignees"},
		"assignee removed": {before: []kernel.Op{issuesync.ChangeLabels(me, []string{"assignee:bob"}, nil)}, op: label(nil, []string{"assignee:bob"}), ops: "set-assignees"},
		"comment":          {op: func(*issuesync.Issue) kernel.Op { return issuesync.NewComment(me, "new") }, ops: "create-comment"},
		"comment edited": {before: []kernel.Op{issuesync.NewComment(me, "hello")},
			op: func(is *issuesync.Issue) kernel.Op { return issuesync.EditText(me, is.Comments[0].ID, "again") }, ops: "edit-comment"},
		"comment's marker": {before: []kernel.Op{issuesync.NewComment(me, "hello")},
			op: func(is *issuesync.Issue) kernel.Op {
				return issuesync.SetMeta(me, is.Comments[0].ID, map[string]string{"thread:resolved": "yes"})
			}, ops: "edit-comment"},
		"reply": {before: []kernel.Op{issuesync.NewComment(me, "hello")},
			op: func(is *issuesync.Issue) kernel.Op {
				return issuesync.NewCommentMeta(me, "answer", map[string]string{"thread:reply-to": is.Comments[0].ID})
			}, ops: "reply"},
		"deleted":    {ops: "set-status create-comment"},
		"issue, new": {ops: "create-issue"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := sendingBoard(t)
			if _, err := issuesync.CreatePerson(t.Context(), b.Kernel, issuesync.NewPerson("", "Bob", ""),
				issuesync.AddAccount("", issuesync.Account{Server: "example.com", ID: "8", Login: "bob"})); err != nil {
				t.Fatal(err)
			}
			is := newIssue(t, b, append([]kernel.Op{issuesync.NewCreate(me, "T", "B")}, c.before...)...)
			f := unlisted{fake.New("example.com/p")}
			run := ForgeRun{Forges: []NamedForge{{Name: "p", Forge: f}}, AllowCreate: true}
			if name != "issue, new" {
				syncRun(t, b, run)
			}
			switch {
			case c.op != nil:
				doIssue(t, b, is.ID, c.op(is))
			case name == "deleted":
				if _, err := b.Issues.Delete(t.Context(), is.ID); err != nil {
					t.Fatal(err)
				}
			}
			sent := len(f.Writes())
			run.Sending = checked(t, b, run)
			if run.Sending.Nothing() {
				t.Fatal("the summary shows nothing")
			}
			for range 2 {
				syncRun(t, b, run)
			}
			var ops []string
			for _, w := range f.Writes()[sent:] {
				ops = append(ops, w.Op)
			}
			if got := strings.Join(ops, " "); got != c.ops || run.Sending.Waiting() != 0 {
				t.Fatalf("sent %q, %d waiting, want %q and none", got, run.Sending.Waiting(), c.ops)
			}
		})
	}
}

// dated is a forge whose issues last changed at a time a test sets, and
// whose listing leaves out those older than since.
type dated struct {
	*fake.Forge
	at int64
}

func (d *dated) Issues(ctx context.Context, since int64) ([]forge.Issue, error) {
	if d.at < since {
		return nil, nil
	}
	list, err := d.Forge.Issues(ctx, 0)
	for i := range list {
		list[i].Updated = d.at
	}
	return list, err
}

// A check shows git-board's title written over the forge's older one, then
// git-board's goes back: the forge's edit is the only change left, and the
// run pulls it. The check read it, and must not have it skipped.
func TestAConflictUndoneAfterTheCheck(t *testing.T) {
	t.Parallel()
	b := sendingBoard(t)
	is := newIssue(t, b, issuesync.NewCreate("a", "T", "B"))
	f := &dated{Forge: fake.New("example.com/p")}
	run := ForgeRun{Forges: []NamedForge{{Name: "p", Forge: f}}, AllowCreate: true}
	if _, err := b.SyncForges(t.Context(), WayPush, run); err != nil { // records no run: the next lists all
		t.Fatal(err)
	}
	f.at = time.Now().Unix() - 600
	f.Edit("1", func(fi *forge.Issue) { fi.Title, fi.Changed["title"] = "theirs", f.at })
	doIssue(t, b, is.ID, issuesync.SetTitle("a", "ours"))
	run.Sending = checked(t, b, run)
	if len(run.Sending.Forges) != 1 {
		t.Fatalf("summary = %+v", run.Sending.Forges)
	}
	doIssue(t, b, is.ID, issuesync.SetTitle("a", "T"))
	syncRun(t, b, run)
	if got, err := issuesync.LoadIssue(b.Kernel, is.ID); err != nil || got.Title != "theirs" {
		t.Fatalf("git-board has %q, %v, want the forge's", got.Title, err)
	}
}

// A forge read by more people than the summary said gets nothing, issues or
// releases, until a person is asked again; one read by fewer gets all.
func TestSendingToAWiderAudience(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		shown, now forge.Visibility
		sent       bool
	}{
		{forge.Private, forge.Public, false}, {forge.Private, forge.Internal, false}, {forge.Internal, forge.Public, false},
		{forge.Private, "", false}, {forge.Private, forge.Private, true}, {forge.Public, forge.Private, true}, {forge.Public, "", true},
	} {
		t.Run(string(c.shown)+" to "+string(c.now), func(t *testing.T) {
			t.Parallel()
			b := sendingBoard(t)
			for _, args := range [][]string{{"-c", "user.name=a", "-c", "user.email=a@x", "commit", "-q", "--allow-empty", "-m", "one"}, {"tag", "v1.0.0"}} {
				if _, err := gitRun(t.Context(), b.Dir, args...); err != nil {
					t.Fatal(err)
				}
			}
			commit, err := gitRun(t.Context(), b.Dir, "rev-parse", "HEAD")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := b.Book().Create(t.Context(), releases.Record{Commit: strings.TrimSpace(commit)}); err != nil {
				t.Fatal(err)
			}
			newIssue(t, b, issuesync.NewCreate("a", "T", "B"))
			f := fake.New("example.com/p")
			f.SetVisibility(c.shown)
			run := ForgeRun{Forges: []NamedForge{{Name: "p", Forge: f}}, AllowCreate: true}
			run.Sending = checked(t, b, run)
			f.SetVisibility(c.now)
			syncRun(t, b, run)
			want, waits := 0, 2
			if c.sent {
				want, waits = 2, 0
			}
			if n := len(f.Writes()); n != want || run.Sending.Waiting() != waits {
				t.Fatalf("%d writes, %d waiting, want %d and %d", n, run.Sending.Waiting(), want, waits)
			}
		})
	}
}

// A push that also reaches a host naming no forge has readers no one can
// tell: its visibility is unknown, not its forge's. Serial: it swaps
// OpenForge.
func TestRemoteVisibility(t *testing.T) {
	orig := OpenForge
	t.Cleanup(func() { OpenForge = orig })
	OpenForge = func(_ context.Context, f forge.Table) (forge.Forge, error) {
		return fake.New(f.Host + "/" + f.Project), nil
	}
	b := sendingBoard(t)
	for _, args := range [][]string{{"remote", "add", "pub", "https://github.com/acme/secret.git"}} {
		if _, err := gitRun(t.Context(), b.Dir, args...); err != nil {
			t.Fatal(err)
		}
	}
	if v := b.remoteVisibility(t.Context(), "pub"); v != forge.Private {
		t.Fatalf("one private forge: %q", v)
	}
	for _, u := range []string{"https://github.com/acme/secret.git", "https://example.com/mirror.git"} {
		if _, err := gitRun(t.Context(), b.Dir, "remote", "set-url", "--add", "--push", "pub", u); err != nil {
			t.Fatal(err)
		}
	}
	folder := filepath.Join(t.TempDir(), "public.git")
	for name, u := range map[string]string{"dir": folder, "file": "file://" + folder, "bad": "https://git.example.org/a%zz.git"} {
		for _, args := range [][]string{{"remote", "add", name, "https://github.com/acme/secret.git"}, {"remote", "set-url", "--add", "--push", name, "https://github.com/acme/secret.git"}, {"remote", "set-url", "--add", "--push", name, u}} {
			if _, err := gitRun(t.Context(), b.Dir, args...); err != nil {
				t.Fatal(err)
			}
		}
		if v := b.remoteVisibility(t.Context(), name); v != "" {
			t.Errorf("a private forge and %s: %q", u, v)
		}
	}
	if v := b.remoteVisibility(t.Context(), "pub"); v != "" {
		t.Fatalf("a private forge and a host that names none: %q, want unknown", v)
	}
}

// An issue pulled from one forge in the check, and shown as sent to
// another, is the same one in the run, whose comment gets another id: it is
// still what was shown. One that arrives after the check waits.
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
	if !slices.ContainsFunc(list, func(is issues.Issue) bool { return is.ID == s.Forges[0].Writes[0].Issue }) {
		t.Fatal("the check's issue has another id than the board's")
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

// barred is a forge whose visibility can't be read while closed.
type barred struct {
	*fake.Forge
	closed bool
}

func (b *barred) Visibility(ctx context.Context) (forge.Visibility, error) {
	if b.closed {
		return "", errors.New("403 forbidden")
	}
	return b.Forge.Visibility(ctx)
}

// A forge the check couldn't read gets nothing, as its summary says, not
// even a release, which needs no visibility: all of it waits, though the
// run can read it.
func TestSendingToAForgeTheCheckLeftOut(t *testing.T) {
	t.Parallel()
	b := sendingBoard(t)
	for _, args := range [][]string{{"-c", "user.name=a", "-c", "user.email=a@x", "commit", "-q", "--allow-empty", "-m", "one"}, {"tag", "v1.0.0"}} {
		if _, err := gitRun(t.Context(), b.Dir, args...); err != nil {
			t.Fatal(err)
		}
	}
	commit, err := gitRun(t.Context(), b.Dir, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.Book().Create(t.Context(), releases.Record{Commit: strings.TrimSpace(commit)}); err != nil {
		t.Fatal(err)
	}
	newIssue(t, b, issuesync.NewCreate("a", "One", ""))
	f := &barred{fake.New("example.com/p"), true}
	run := ForgeRun{Forges: []NamedForge{{Name: "p", Forge: f}}, AllowCreate: true}
	s := checked(t, b, run)
	if len(s.Left) != 1 || s.Left[0].Name != "p" || len(s.Forges) != 0 {
		t.Fatalf("left %+v, forges %+v", s.Left, s.Forges)
	}
	f.closed, run.Sending = false, s
	syncRun(t, b, run)
	if len(f.Writes()) != 0 || s.Waiting() != 2 {
		t.Fatalf("writes %+v, %d waiting, want none and 2", f.Writes(), s.Waiting())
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

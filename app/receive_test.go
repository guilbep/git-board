package app

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/guilbep/git-board/domain/issues/issuesync"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/fake"
	"github.com/guilbep/git-board/tools/ghproject"
	"github.com/guilbep/git-board/tools/ghproject/projectfake"
)

// A whole sync that only receives takes what the git remote, the forge and
// the Project have, and sends them nothing: no write on the forge or the
// Project, no ref moved on the remote, this clone's numbers neither. What
// waits goes with the next sync. Serial: projectBoard swaps OpenProjectV2.
func TestSyncReceives(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	b, p := projectBoard(t)
	ctx := t.Context()
	origin, clone := filepath.Join(t.TempDir(), "origin.git"), filepath.Join(t.TempDir(), "clone")
	git := func(dir string, args ...string) string {
		t.Helper()
		out, err := gitRun(ctx, dir, args...)
		if err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
		return strings.TrimSpace(out)
	}
	ok := func(_ any, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	// origin has an issue this clone hasn't, and not this clone's numbers
	git(b.Dir, "init", "-q", "--bare", origin)
	git(b.Dir, "remote", "add", "origin", origin)
	ok(b.InitNumbers(ctx, "GB", 10))
	newIssue(t, b, issuesync.NewCreate("a", "Numbered", "")) // the forge's own keep their numbers
	ok(b.Push(ctx, "origin"))
	git(b.Dir, "clone", "-q", origin, clone)
	other, err := Open(ctx, clone, Options{})
	ok(nil, err)
	defer other.Close()
	theirs := newIssue(t, other, issuesync.NewCreate("a", "From origin", ""))
	git(clone, "push", "-q", "origin", "refs/board/issue/"+theirs.ID+":refs/board/issue/"+theirs.ID)
	git(origin, "update-ref", seqRef, seqRef+"~1")

	// the forge as projectBoard pulled it, then #1 renamed there and #3 opened
	f := fake.New("github.com/o/r")
	for _, title := range []string{"One", "Two"} {
		f.Add(forge.Issue{Author: forge.Account{ID: "7", Login: "ann"}, Title: title})
	}
	f.Edit("1", func(fi *forge.Issue) { fi.Title = "One, there" })
	f.Add(forge.Issue{Author: forge.Account{ID: "7", Login: "ann"}, Title: "Three"})

	// each side of the Project moved one
	ok(b.ProjectRun(ctx, ghproject.Labels, true, 0))
	ok(b.Issues.ChangeLabels(ctx, issueOf(t, b, "1"), []string{"status:in-review"}, []string{"status:ready"}))
	p.Edit("PVTI_2", func(it *projectfake.Item) { it.Values["Status"] = "Ready" })
	// and this clone has changes to send
	two := issueOf(t, b, "2")
	doIssue(t, b, two, issuesync.SetTitle("a", "Two, here"))
	newIssue(t, b, issuesync.NewCreate("a", "New here", ""))

	var steps []string
	whole := func(w Whole, way Way) {
		t.Helper()
		steps = nil
		w.Remote = "origin"
		w.Step = func(name, state, note string) {
			if state != "running" {
				steps = append(steps, name+" "+state+": "+note)
			}
		}
		w.Forges = func(ctx context.Context) error {
			_, err := b.SyncForges(ctx, way, ForgeRun{Forges: []NamedForge{{Name: "gh", Forge: f}}, DryRun: w.DryRun, AllowCreate: true})
			return err
		}
		if err := b.SyncWhole(ctx, w); err != nil {
			t.Fatal(err)
		}
	}
	refs := func() string { return git(origin, "for-each-ref") }
	before, mine := refs(), git(b.Dir, "for-each-ref", "refs/board/")
	s := NewSending()
	whole(Whole{Receive: true, DryRun: true, Sending: s}, WayPull)
	if git(b.Dir, "for-each-ref", "refs/board/") != mine || !s.Nothing() || s.Git != nil {
		t.Fatalf("the check wrote here, or shows something sent: %+v", s)
	}
	if !strings.Contains(steps[0], "numbers origin hasn't wait to be sent") {
		t.Errorf("the check's steps %q", steps)
	}

	whole(Whole{Receive: true}, WayPull)
	if len(f.Writes()) != 0 || len(p.Writes()) != 0 || refs() != before {
		t.Fatalf("sent: the forge %+v, the Project %q, origin\n%s\nwas\n%s", f.Writes(), p.Writes(), refs(), before)
	}
	if want := []string{"pull done: numbers origin hasn't wait to be sent", "push skipped: only receiving"}; steps[0] != want[0] || steps[3] != want[1] {
		t.Errorf("steps %q, want %q", steps, want)
	}
	titles := func() (out []string) {
		list, err := b.Issues.List(ctx, issuesListAll)
		ok(nil, err)
		for _, is := range list {
			out = append(out, is.Title)
		}
		slices.Sort(out)
		return out
	}
	if want := []string{"From origin", "New here", "Numbered", "One, there", "Three", "Two, here"}; !slices.Equal(titles(), want) {
		t.Errorf("the board has %q, want %q", titles(), want)
	}
	if got := statusOf(t, b, "2"); !slices.Contains(got, "status:ready") {
		t.Errorf("#2 has %q, want the Project's status", got)
	}

	whole(Whole{}, WaySync)
	if got, _ := f.Get("2"); got.Title != "Two, here" || !slices.Contains(p.Writes(), "#1 Status = In review") || refs() == before {
		t.Errorf("the next sync sent not all: %q, %q", got.Title, p.Writes())
	}
}

// A caller that gives a sync that only receives a forge step that sends is
// refused, and nothing is sent: a check of it too.
func TestReceiveRefusesAForgeStepThatSends(t *testing.T) {
	t.Parallel()
	b := sendingBoard(t)
	newIssue(t, b, issuesync.NewCreate("a", "One", ""))
	f := fake.New("example.com/p")
	for _, way := range []Way{WaySync, WayPush} {
		for _, dry := range []bool{false, true} {
			err := b.SyncWhole(t.Context(), Whole{Remote: "origin", Receive: true, DryRun: dry, Forges: func(ctx context.Context) error {
				_, err := b.SyncForges(ctx, way, ForgeRun{Forges: []NamedForge{{Name: "p", Forge: f}}, AllowCreate: true, DryRun: dry})
				return err
			}})
			if err == nil || !strings.Contains(err.Error(), "only receives") || len(f.Writes()) != 0 {
				t.Errorf("%s, a check %v: %v, writes %+v", way, dry, err, f.Writes())
			}
		}
	}
}

// The parts that send are refused in a sync that only receives.
func TestReceivesOnly(t *testing.T) {
	t.Parallel()
	for _, part := range Parts {
		sends := part == issuesync.Create || part == issuesync.Send
		if err := ReceivesOnly([]Part{part}); (err != nil) != sends || sends && Classify(err) != Usage {
			t.Errorf("%s: %v", part, err)
		}
	}
}

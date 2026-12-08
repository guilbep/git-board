package app

import (
	"os/exec"
	"slices"
	"testing"

	"github.com/guilbep/git-board/domain/issues/issuesync"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/fake"
)

// One issue's run (da3bdbf): two issues on the fake forge, each with a
// comment waiting, and the run of one sends that one alone. Its pull
// takes the forge's side of that one alone. An issue with no copy is
// created there, and no other.
func TestSyncForgesOneIssue(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	dir := t.TempDir()
	if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	b, err := Open(t.Context(), dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	me, err := issuesync.CreatePerson(t.Context(), b.Kernel, issuesync.NewPerson("", "me", ""))
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, title := range []string{"One", "Two"} {
		is, err := issuesync.CreateIssue(t.Context(), b.Kernel, issuesync.NewCreate(me.ID, title, ""))
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, is.ID)
	}
	f := fake.New("example.com/p")
	run := ForgeRun{Forges: []NamedForge{{Name: "p", Forge: f}}, AllowCreate: true}
	if _, err := b.SyncForges(t.Context(), WaySync, run); err != nil {
		t.Fatal(err)
	}
	if len(f.All()) != 2 {
		t.Fatalf("%d forge issues, want 2", len(f.All()))
	}
	numberOf, idOf := map[string]string{}, map[string]string{}
	for _, fi := range f.All() {
		numberOf[fi.Title], idOf[fi.Title] = fi.Number, fi.ID
	}

	// a comment waits on each; the run of One sends One's alone
	for _, id := range ids {
		if _, err := issuesync.DoIssue(t.Context(), b.Kernel, id, issuesync.NewComment(me.ID, "waiting on "+id)); err != nil {
			t.Fatal(err)
		}
	}
	before := len(f.Writes())
	run.AllowCreate, run.Issue = false, ids[0]
	rep, err := b.SyncForges(t.Context(), WayPush, run)
	if err != nil {
		t.Fatal(err)
	}
	var sent []string
	for _, w := range f.Writes()[before:] {
		sent = append(sent, w.Op+" #"+w.Issue)
	}
	if !slices.Equal(sent, []string{"create-comment #" + idOf["One"]}) || rep.Pushed != 1 {
		t.Fatalf("the run of One wrote %q, report %+v", sent, rep)
	}

	// the forge renames both; the pull of Two takes Two's alone
	f.Edit(numberOf["One"], func(is *forge.Issue) { is.Title = "One, there" })
	f.Edit(numberOf["Two"], func(is *forge.Issue) { is.Title = "Two, there" })
	run.Issue = ids[1]
	if _, err := b.SyncForges(t.Context(), WayPull, run); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{ids[0]: "One", ids[1]: "Two, there"} {
		th, err := b.Issues.Show(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		if th.Title != want {
			t.Fatalf("after the pull of Two: %s is %q, want %q", id[:7], th.Title, want)
		}
	}

	// two issues with no copy: the run of Three creates Three alone
	var news []string
	for _, title := range []string{"Three", "Four"} {
		is, err := issuesync.CreateIssue(t.Context(), b.Kernel, issuesync.NewCreate(me.ID, title, ""))
		if err != nil {
			t.Fatal(err)
		}
		news = append(news, is.ID)
	}
	run.Issue = news[0]
	if _, err := b.SyncForges(t.Context(), WaySync, run); err != nil {
		t.Fatal(err)
	}
	var titles []string
	for _, fi := range f.All() {
		titles = append(titles, fi.Title)
	}
	slices.Sort(titles)
	if !slices.Equal(titles, []string{"One, there", "Three", "Two, there"}) {
		t.Fatalf("forge issues after the run of Three: %q", titles)
	}
}

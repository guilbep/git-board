package app

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/domain/issues/issuesync"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/fake"
)

// away is a forge that does not answer while why is set.
type away struct {
	*fake.Forge
	why error
	cut string // the number of an issue whose read breaks the pull
}

func (a *away) Complete(ctx context.Context, fi forge.Issue) (forge.Issue, error) {
	if fi.Number == a.cut {
		return fi, errors.New("cut")
	}
	return a.Forge.Complete(ctx, fi)
}

func (a *away) Visibility(ctx context.Context) (forge.Visibility, error) {
	if a.why != nil {
		return "", a.why
	}
	return a.Forge.Visibility(ctx)
}

// An issue says of each forge that the last sync could not reach it, and
// that a value here stands over an edit made there: to whoever shows it, a
// run of a command that ended included. It says too how many changes came in
// with the last whole sync.
func TestAForgeOutOfReachAndAConflict(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	dir := t.TempDir()
	if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	project := "o/app"
	conf := func(sync string) {
		t.Helper()
		text := "[forges.gh]\nkind = \"github\"\nproject = \"" + project + "\"\nsync = " + sync + "\n"
		if err := os.WriteFile(filepath.Join(dir, ".git-board.toml"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	open := func() *Board {
		t.Helper()
		b, err := Open(ctx, dir, Options{Who: true})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { b.Close() })
		return b
	}
	conf("true")
	b := open()
	me, err := issuesync.CreatePerson(ctx, b.Kernel, issuesync.NewPerson("", "me", ""))
	if err != nil {
		t.Fatal(err)
	}
	is, err := issuesync.CreateIssue(ctx, b.Kernel, issuesync.NewCreate(me.ID, "T", "B"))
	if err != nil {
		t.Fatal(err)
	}
	f := &away{Forge: fake.New("github.com/o/app")}
	run := ForgeRun{Forges: []NamedForge{{Name: "gh", Kind: "github", Project: "o/app", Forge: f}}, AllowCreate: true}
	sync := func(dry bool) {
		t.Helper()
		run.DryRun = dry
		if _, err := b.SyncForges(ctx, WaySync, run); err != nil {
			t.Fatal(err)
		}
	}
	mark := ""
	says := func(b *Board, when, left string, conflict, moved bool) {
		t.Helper()
		th, err := b.Issues.Show(ctx, is.ID)
		if err != nil || len(th.Forges) != 1 {
			t.Fatalf("%s: %+v, %v", when, th.Forges, err)
		}
		if g := th.Forges[0]; g.Left != left || g.Conflict != conflict {
			t.Errorf("%s: left %q, conflict %t; want %q, %t", when, g.Left, g.Conflict, left, conflict)
		}
		now, err := b.Issues.ThreadsMark(ctx)
		if err != nil || moved != (now != mark) {
			t.Errorf("%s: a page that has the thread asks it again: %t, %v", when, now != mark, err)
		}
		mark = now
	}
	set := func(title string) {
		t.Helper()
		if _, err := issuesync.DoIssue(ctx, b.Kernel, is.ID, issuesync.SetTitle(me.ID, title)); err != nil {
			t.Fatal(err)
		}
	}
	sync(false)
	says(b, "synced", "", false, true)
	set("T, longer")
	says(b, "a change that waits is no conflict", "", false, false)
	set("T")

	// left out, said until a run reaches it
	f.why = errors.New("Get https://bob:secret@github.com/o/app: timeout\nmore")
	sync(false)
	why := "visibility: Get https://github.com/o/app: timeout more"
	says(b, "left out", why, false, true)
	says(open(), "in another process", why, false, false)
	if list, err := b.Issues.List(ctx, issues.ListReq{Filter: ""}); err != nil || list[0].Forges[0].Left != "" {
		t.Errorf("a list reads it: %+v, %v", list, err)
	}
	conf("false")
	says(open(), "its sync turned off", "", false, true)
	project = "o/new" // on the same host
	conf("true")
	says(open(), "its project gone from the settings", "", false, false)
	project = "O/App"
	conf("true")
	mark = ""
	says(b, "on again", why, false, true)
	if data, err := os.ReadFile(b.leftFile()); err != nil || strings.Contains(string(data), "secret") {
		t.Errorf("the file has a password, or does not read: %v", err)
	}
	f.why = nil
	sync(true) // a check reached it
	says(b, "reached", "", false, true)

	// both changed the title, and the forge refuses the later one, ours
	f.Edit("1", func(fi *forge.Issue) { fi.Title, fi.Changed["title"] = "theirs", 1 })
	set("ours")
	f.Before(func(w fake.Write) error {
		if w.Op == "set-title" {
			return forge.ErrRefused
		}
		return nil
	})
	sync(false)
	says(b, "a conflict", "", true, true)
	f.why = errors.New("gone")
	sync(false)
	says(b, "both", "visibility: gone", true, true)
	f.why = nil
	set("T") // only the forge's edit is left
	sync(true)
	says(b, "undone here", "", false, true)
	if _, err := issuesync.DoIssue(ctx, b.Kernel, is.ID, issuesync.NewComment(me.ID, "a word")); err != nil {
		t.Fatal(err)
	}
	says(b, "undone, and a new comment waits", "", false, false)
	sync(false)
	says(b, "taken", "", false, true)
	if th, err := b.Issues.Show(ctx, is.ID); err != nil || th.Title != "theirs" {
		t.Errorf("the title: %q, %v", th.Title, err)
	}

	// a note that does not read says nothing
	if err := os.WriteFile(b.leftFile(), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	says(b, "a broken note", "", false, false)

	// what came in: counted from the last whole sync, and gone at the next
	came := func(b *Board, when string, want int) {
		t.Helper()
		th, err := b.Issues.Show(ctx, is.ID)
		if err != nil || len(th.Forges) != 1 || th.Forges[0].CameIn != want {
			t.Errorf("%s: %+v (%v), want %d changes that came in", when, th.Forges, err, want)
		}
	}
	came(b, "the title the sync took", 1)
	f.Edit("1", func(fi *forge.Issue) {
		fi.Title, fi.Status, fi.Labels = "again", "closed", []string{"x", "y"}
		fi.Comments = append(fi.Comments, forge.Comment{Body: "hello", Author: forge.Account{ID: "9", Login: "bob"}})
	})
	set("T") // older than the next edit, and sent by none
	f.Edit("1", func(fi *forge.Issue) { fi.Title, fi.Changed["title"] = "later", 1<<40 })
	sync(true)
	came(b, "after a check", 1)
	f.why = errors.New("gone")
	sync(false)
	came(b, "the forge out of reach", 1)
	f.why = nil
	stopped := func() {
		t.Helper()
		if _, err := b.SyncForges(ctx, WaySync, run); err == nil {
			t.Fatal("not cut")
		}
	}
	// cut in the pull: the next goes on, and adds to it
	f.Before(nil)
	f.Add(forge.Issue{Title: "another", Author: forge.Account{ID: "9", Login: "bob"}})
	f.cut = "2"
	stopped()
	came(b, "a pull cut: title, status, labels, a comment", 4)
	f.cut = ""
	f.Edit("1", func(fi *forge.Issue) { fi.Body += " more" })
	sync(false)
	came(open(), "the sync that went on, in another process", 5)
	// stopped after the pull, each time: each counts its own
	f.Before(func(fake.Write) error { return errors.New("cut") })
	for _, v := range []string{"one", "two"} {
		if _, err := issuesync.DoIssue(ctx, b.Kernel, is.ID, issuesync.NewComment(me.ID, v)); err != nil {
			t.Fatal(err)
		}
		f.Edit("1", func(fi *forge.Issue) { fi.Body += v })
		stopped()
		came(b, "a sync that stopped after its pull", 1)
	}
	f.Before(nil)
	// another forge's pull that breaks each time is not this one's
	second := &away{Forge: fake.New("github.com/o/second"), cut: "1"}
	second.Add(forge.Issue{Title: "there", Author: forge.Account{ID: "9", Login: "bob"}})
	one := run.Forges
	run.Forges = append(one[:1:1], NamedForge{Name: "second", Kind: "github", Project: "o/second", Forge: second})
	for _, v := range []string{"three", "four"} {
		f.Edit("1", func(fi *forge.Issue) { fi.Body += v })
		stopped()
		came(b, "a sync that stopped in the other forge's pull", 1)
	}
	run.Forges = one
	sync(false)
	f.Edit("1", func(fi *forge.Issue) { fi.Body, fi.Title, fi.Changed["title"] = "B2", "last", 1<<41 })
	sync(false)
	run.Issue = is.ID
	f.Edit("1", func(fi *forge.Issue) { fi.Status = "open" })
	sync(false)
	came(b, "this issue alone", 2)
	run.Issue = ""
	if _, err := b.SyncForges(ctx, WayPush, run); err != nil {
		t.Fatal(err)
	}
	came(b, "a push", 2)
	conf("false")
	came(open(), "its sync turned off", 0)
	conf("true")
	says(b, "before a quiet sync", "", false, true)
	sync(false)
	came(b, "a sync that brought nothing", 0)
	says(b, "a quiet sync moves the page's mark", "", false, true)
}

// A forge left out is the one its settings name, by its number or its path.
func TestLeftOutIsATablesForge(t *testing.T) {
	t.Parallel()
	l := leftOut{Key: "gitlab.example.org/12", Project: "o/app"}
	for _, c := range []struct {
		host, project string
		want          bool
	}{
		{"gitlab.example.org", "12", true}, {"GitLab.example.org", "O/App", true},
		{"gitlab.example.org", "13", false}, {"gitlab.example.org", "o/new", false}, {"gitlab.example.net", "o/app", false},
	} {
		if got := l.is(forge.Table{Host: c.host, Project: c.project}); got != c.want {
			t.Errorf("%s/%s: %t, want %t", c.host, c.project, got, c.want)
		}
	}
	if (leftOut{Key: "github.com/o/a"}).is(forge.Table{Host: "github.com"}) {
		t.Error("a table with no project is it")
	}
}

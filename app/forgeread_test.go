package app

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/domain/issues/issuesync"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/fake"
)

// The read that nobody asks for takes in what changed and what is new, sends
// nothing, and comes when it is due alone. It swaps the package's door to the
// forges, so it runs serially.
func TestReadDue(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	if err := os.WriteFile(filepath.Join(dir, ".git-board.toml"), []byte("[forges.gh]\nkind = \"github\"\nproject = \"o/app\"\nsync = true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	b, err := Open(ctx, dir, Options{Who: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { b.Close() })
	f := &away{Forge: fake.New("github.com/o/app")}
	was := OpenForge
	t.Cleanup(func() { OpenForge = was })
	OpenForge = func(context.Context, forge.Table) (forge.Forge, error) { return f, nil }
	ann := forge.Account{ID: "7", Login: "ann"}
	f.Add(forge.Issue{Author: ann, Title: "One", Status: "open"})
	read := func(when string, want bool) (created, updated int) {
		t.Helper()
		rep, did, err := b.ReadDue(ctx)
		if did != want || err != nil && f.why == nil {
			t.Fatalf("%s: read %t, %v; want %t", when, did, err, want)
		}
		return rep.Created, rep.Updated
	}
	table := func() forge.Table { return b.Config.Forges.List[0] }
	read("a forge never read waits for a person", false)
	if !b.ReadAt(ctx, table()).IsZero() || b.ReadWords(ctx, time.Now()) != "" {
		t.Error("never read, and it says when")
	}

	run := ForgeRun{Forges: []NamedForge{{Name: "gh", Kind: "github", Project: "o/app", Forge: f}}, AllowCreate: true}
	if _, err := b.SyncForges(ctx, WaySync, run); err != nil {
		t.Fatal(err)
	}
	if at := b.ReadAt(ctx, table()); time.Since(at) > time.Minute {
		t.Errorf("synced now, read %s", at)
	}
	read("read just now", false)
	aged := func(by time.Duration) {
		t.Helper()
		if err := b.noteRead(time.Now().Add(-by), map[string]bool{f.Key(): true}, run.Forges); err != nil {
			t.Fatal(err)
		}
	}
	aged(50 * time.Hour)
	if said := b.ReadWords(ctx, time.Now().Add(-24*time.Hour)); said != "GitHub was read 2 days ago" {
		t.Errorf("it says %q", said)
	}

	// closed there, one opened there, and one here that is not sent
	f.Edit("1", func(fi *forge.Issue) { fi.Status = "closed"; fi.Updated = time.Now().Unix() + 60 })
	f.Add(forge.Issue{Author: ann, Title: "Two", Status: "open"})
	if _, err := issuesync.CreateIssue(ctx, b.Kernel, issuesync.NewCreate("a", "Here", "")); err != nil {
		t.Fatal(err)
	}
	writes := len(f.Writes())
	if c, u := read("due", true); c != 1 || u != 1 {
		t.Errorf("%d created, %d updated", c, u)
	}
	if list, err := b.Issues.List(ctx, issues.ListReq{Filter: "is:open"}); err != nil || len(list) != 2 {
		t.Errorf("open: %+v, %v", list, err)
	}
	if len(f.Writes()) != writes {
		t.Errorf("it sent: %v", f.Writes()[writes:])
	}
	if _, err := os.Stat(b.readingFile()); err == nil {
		t.Error("it left its mark")
	}
	came, _ := b.readCame()
	if len(came) != 1 {
		t.Errorf("came in: %+v", came)
	}
	aged(time.Hour)
	read("due, with nothing there", true)
	if again, _ := b.readCame(); len(again) != 1 {
		t.Error("what came in since the last sync was forgotten")
	}

	aged(time.Hour)
	f.why = errors.New("no network")
	if _, did, err := b.ReadDue(ctx); err == nil {
		t.Errorf("out of reach: read %t with no error", did)
	}
	if time.Since(b.ReadAt(ctx, table())) < 30*time.Minute {
		t.Error("out of reach, and it says read")
	}
	f.why = nil
	if err := b.ReadAlone(ctx, false); err != nil {
		t.Fatal(err)
	}
	b2, err := Open(ctx, dir, Options{Who: true})
	if err != nil {
		t.Fatal(err)
	}
	defer b2.Close()
	if _, did, _ := b2.ReadDue(ctx); did || b2.ReadsAlone(ctx) {
		t.Error("turned off, and it reads")
	}
}

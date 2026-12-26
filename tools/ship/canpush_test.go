package ship_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guilbep/git-board/tools/ship"
)

// A fork's clone (GB-31): origin refuses a push, another remote takes it.
func TestSuggestRemote(t *testing.T) {
	t.Parallel()
	dir, bare := t.TempDir(), filepath.Join(t.TempDir(), "fork.git")
	git := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q", "--bare", bare)
	git("-C", dir, "init", "-q")
	git("-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "first")
	git("-C", dir, "remote", "add", "origin", filepath.Join(t.TempDir(), "gone.git")) // answers no push
	git("-C", dir, "remote", "add", "fork", "https://user:secret@example.invalid/me/app.git")
	git("-C", dir, "config", "url."+bare+".insteadOf", "https://user:secret@example.invalid/me/app.git")

	if err := ship.CanPush(ctx, dir, "origin"); err == nil {
		t.Fatal("origin takes a push")
	}
	// nothing is pushed: the clone's own hook, which can do anything, is not run
	ran := filepath.Join(t.TempDir(), "ran")
	if err := os.WriteFile(filepath.Join(dir, ".git", "hooks", "pre-push"), []byte("#!/bin/sh\ntouch '"+ran+"'\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := ship.CanPush(ctx, dir, "fork"); err != nil {
		t.Fatalf("fork: %v", err)
	}
	if out, _ := exec.Command("git", "-C", bare, "tag").Output(); len(out) != 0 {
		t.Fatalf("the check wrote a tag: %s", out)
	}
	if _, err := os.Stat(ran); err == nil {
		t.Error("the check ran the pre-push hook")
	}
	name, note := ship.SuggestRemote(ctx, dir, "origin")
	if name != "fork" || !strings.Contains(note, "origin doesn't take a push") || !strings.Contains(note, "fork does") {
		t.Fatalf("suggested %q, %q", name, note)
	}
	if name, note := ship.SuggestRemote(ctx, dir, "fork"); name != "" || note != "" {
		t.Fatalf("fork is fine: %q, %q", name, note)
	}
	if got := ship.RepoName(ctx, dir, "fork"); got != "example.invalid/me/app" {
		t.Fatalf("repo = %q", got)
	}
}

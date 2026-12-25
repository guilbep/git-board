package cli

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/fake"
)

// sync --receive pulls from git and from the forge, and sends neither
// anything; it refuses what sends. It swaps app.OpenForge: serial.
func TestSyncReceive(t *testing.T) {
	dir, _ := newBoard(t)
	t.Chdir(dir) // and back after: -C leaves the process there
	origin := filepath.Join(t.TempDir(), "origin.git")
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return string(out)
	}
	git("init", "-q", "--bare", origin)
	git("-C", dir, "remote", "add", "origin", origin)
	toml, err := os.OpenFile(filepath.Join(dir, ".git-board.toml"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := toml.WriteString("\n[forges.gh]\nkind = \"github\"\nproject = \"o/r\"\nsync = true\n"); err != nil {
		t.Fatal(err)
	}
	toml.Close()
	f := fake.New("github.com/o/r")
	f.Add(forge.Issue{Author: forge.Account{ID: "7", Login: "ann"}, Title: "Theirs"})
	was := app.OpenForge
	app.OpenForge = func(context.Context, forge.Table) (forge.Forge, error) { return f, nil }
	t.Cleanup(func() { app.OpenForge = was })

	out, errs, code := run(t, "-C", dir, "sync", "--receive", "--allow-create")
	if code != 0 || !strings.Contains(out, ".: git push to origin: skipped, only receiving\n.: received: nothing sent\n") {
		t.Fatalf("exit %d; stdout %q; stderr %q", code, out, errs)
	}
	if refs := git("-C", origin, "for-each-ref"); refs != "" || len(f.Writes()) != 0 {
		t.Fatalf("sent: origin has %q, the forge took %+v", refs, f.Writes())
	}
	if out, _, _ := run(t, "-C", dir, "ls", "Theirs"); !strings.Contains(out, "Theirs") {
		t.Errorf("the forge's issue didn't come in: %q", out)
	}
	for _, args := range [][]string{{"--only", "send"}, {"--migrate", "status"}} {
		if out, errs, code := run(t, append([]string{"-C", dir, "sync", "--receive"}, args...)...); code != 2 {
			t.Errorf("--receive %v: exit %d, want 2; stdout %q; stderr %q", args, code, out, errs)
		}
	}
}

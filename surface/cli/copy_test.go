package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A copy is added, filled by a sync, stands in for a lost origin, and becomes
// it. It chdirs (-C), so it runs serially.
func TestCopyCommands(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Chdir(t.TempDir()) // and back after: -C leaves the process there
	src, _ := newBoard(t)
	root := t.TempDir()
	origin, other := filepath.Join(root, "origin.git"), filepath.Join(root, "other.git")
	for _, args := range [][]string{{"init", "-q", "--bare", origin}, {"init", "-q", "--bare", other}, {"-C", src, "remote", "add", "origin", origin}} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	do := func(code int, has string, args ...string) {
		t.Helper()
		out, errs, got := run(t, append([]string{"-C", src}, args...)...)
		if got != code || !strings.Contains(out+errs, has) {
			t.Errorf("%q: exit %d, want %d; %q lacks %q", args, got, code, out+errs, has)
		}
	}
	do(0, "no copy: git board copy add", "copy")
	do(2, "--yes confirms it", "copy", "add", "gitlab.com")
	do(2, "go with a forge's name", "copy", "add", other, "--name", "x")
	do(2, "what kind of forge", "copy", "add", "forge.example.org", "--yes")
	do(2, "is origin itself", "copy", "add", origin)
	do(0, "git board sync fills it", "copy", "add", other)
	do(0, "never filled", "copy")
	do(0, "filled "+other+": the board", "copy", "fill")
	do(0, "the copies: "+other+": the board", "sync", "--git")
	do(0, "(this clone)  up to date on", "copy")
	if err := os.Rename(origin, origin+".gone"); err != nil {
		t.Fatal(err)
	}
	do(0, "origin does not answer", "sync", "--git")
	do(0, "origin is "+other, "copy", "use", other)
	do(0, "git push to origin", "sync", "--git")
	do(0, "behind: ", "copy")
	do(0, "what it holds stays there", "copy", "rm", origin)
}

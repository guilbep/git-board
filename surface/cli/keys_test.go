package cli

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The keys in a terminal: added, ended and removed, with what is signed; and
// a comment says that it is signed.
func TestKeysCommand(t *testing.T) {
	dir := t.TempDir()
	key := filepath.Join(t.TempDir(), "key")
	if out, err := exec.CommandContext(t.Context(), "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", key).CombinedOutput(); err != nil {
		t.Skipf("%v %s", err, out)
	}
	gitIn(t, dir, "init", "-q", "-b", "main")
	for _, kv := range [][2]string{{"user.name", "ann"}, {"user.email", "ann@example.com"}, {"commit.gpgsign", "false"}} {
		gitIn(t, dir, "config", kv[0], kv[1])
	}
	commitIn(t, dir, map[string]string{"README.md": "x\n"})
	t.Chdir(dir)
	step := func(want string, code int, args ...string) string {
		t.Helper()
		out, errs, got := run(t, args...)
		if got != code || !strings.Contains(out+errs, want) {
			t.Fatalf("%v: exit %d, want %d with %q\n%s%s", args, got, code, want, out, errs)
		}
		return strings.TrimSpace(out)
	}
	step("ann", 0, "me", "--new")
	step("This computer signs nothing", 0, "keys")
	step("names no SSH key", 2, "keys", "add")
	gitIn(t, dir, "config", "user.signingkey", key)
	step("git board keys add", 0, "keys")
	step("yours, not on main yet", 0, "keys", "add")
	step("ann's already", 2, "keys", "add", "bob")
	step("until 2030-01-01", 0, "keys", "end", "ann", "--on", "2030-01-01")
	step("a day as", 2, "keys", "end", "ann", "--on", "soon")
	step("signs decisions only", 0, "keys", "sign", "decisions")
	step("what to sign", 2, "keys", "sign", "some")
	step("signs each change", 0, "keys", "sign", "all")
	step("on or off", 2, "keys", "require", "maybe")
	commitIn(t, dir, map[string]string{"README.md": "y\n"})
	id := strings.Fields(step("", 0, "new", "-t", "Save works", "-b", "x"))[0]
	step("", 0, "comment", id, "-b", "I take it")
	step("(signed)", 0, "show", id)
	step(`"state": "good"`, 0, "show", id, "--json")
	step("no key of bob", 2, "keys", "remove", "bob")
	step("no key in .allowed_signers", 0, "keys", "remove", "ann")
	step("Not on main yet", 0, "keys", "require", "on")
}

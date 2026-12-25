package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The set-up in a terminal: proposed, then written, and the signers.
func TestCycleSetupCommand(t *testing.T) {
	dir := t.TempDir()
	key := filepath.Join(t.TempDir(), "key")
	if out, err := exec.CommandContext(t.Context(), "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", key).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	gitIn(t, dir, "init", "-q", "-b", "main")
	for _, kv := range [][2]string{{"user.name", "ann"}, {"user.email", "ann@example.com"}, {"commit.gpgsign", "false"}, {"user.signingkey", key}} {
		gitIn(t, dir, "config", kv[0], kv[1])
	}
	commitIn(t, dir, map[string]string{".git-board.toml": "[experimental]\nfeatures = [\"cycle\"]\n", "Makefile": "vet:\n\ttrue\nlint:\n\ttrue\ntest:\n\ttrue\n"})
	t.Chdir(dir)
	step := func(want string, code int, args ...string) {
		t.Helper()
		out, errs, got := run(t, args...)
		if got != code || !strings.Contains(out+errs, want) {
			t.Fatalf("%v: exit %d, want %d with %q\n%s%s", args, got, code, want, out, errs)
		}
	}
	step("propose   check vet: make vet", 0, "cycle", "setup")
	step("propose   signer ann", 0, "cycle", "setup")
	if data, _ := os.ReadFile(".git-board.toml"); strings.Contains(string(data), "cycle.checks") {
		t.Fatalf("written without --write: %s", data)
	}
	step("go with --write", 2, "cycle", "setup", "--check", "vet")
	step("checks    vet\nsuites    none\nsigner    ann ssh-ed25519", 0, "cycle", "setup", "--write", "--check", "vet")
	step("Not on main yet: .git-board.toml, .allowed_signers", 0, "cycle", "setup")
	step("ann  ssh-ed25519", 0, "cycle", "signers")
	step("ann's already", 2, "cycle", "signers", "--add", "bob")
	step("no signer in .allowed_signers", 0, "cycle", "signers", "--remove", "ann")
	step("no signer \"ann\"", 2, "cycle", "signers", "--remove", "ann")
}

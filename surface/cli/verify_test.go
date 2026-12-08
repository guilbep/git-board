package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// sshKey is a new ed25519 key: the private key's path, and the signers
// file line naming it principal.
func sshKey(t *testing.T, principal string) (string, string) {
	t.Helper()
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("no ssh-keygen")
	}
	f := filepath.Join(t.TempDir(), "key")
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", principal, "-f", f).CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen: %v\n%s", err, out)
	}
	pub, _ := os.ReadFile(f + ".pub")
	return f, principal + ` namespaces="git-board-ci" ` + string(pub)
}

// commitIn writes the files and commits them.
func commitIn(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for p, body := range files {
		full := filepath.Join(dir, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "c")
}

// verify --suite reads the named suites alone, against main's rules and
// signers: proven exits 0, a changed file 1, a signer the base doesn't
// list 1 (even one the commit under test adds), an unknown name 2.
func TestVerifySuite(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	alice, aliceLine := sshKey(t, "alice")
	mallory, malloryLine := sshKey(t, "mallory")
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q", "-b", "main")
	for _, kv := range [][2]string{{"user.name", "alice"}, {"user.email", "alice@example.com"}, {"commit.gpgsign", "false"}, {"board.experimental", "cycle"}, {"user.signingkey", alice}} {
		gitIn(t, dir, "config", kv[0], kv[1])
	}
	commitIn(t, dir, map[string]string{
		".git-board.toml":          "[cycle.checks.never]\nrun = [\"false\"]\n[cycle.tests.ci]\nrun = [\"true\"]\nfiles = [\"**\"]\n[cycle.tests.e2e]\nrun = [\"true\"]\nfiles = [\"**\"]\n",
		".allowed_signers":         aliceLine,
		"docs/spec/data-flow.html": "<p>1</p>",
	})
	gitIn(t, dir, "switch", "-q", "-c", "fix")
	commitIn(t, dir, map[string]string{"a.go": "package a"})
	verify := func(code int, has string, args ...string) string {
		t.Helper()
		out, errs, got := run(t, append([]string{"-C", dir, "verify", "--base", "main"}, args...)...)
		if got != code || !strings.Contains(out+errs, has) {
			t.Errorf("verify %v: exit %d, want %d with %q:\n%s%s", args, got, code, has, out, errs)
		}
		return out
	}
	verify(1, "ci not run at", "--suite", "ci")
	verify(2, `no check or test "nope"`, "--suite", "ci,nope")
	out := verify(0, "signed by alice on ", "--suite", "ci", "--run")
	if strings.Contains(out, "never") || strings.Contains(out, "e2e") {
		t.Errorf("--suite ci read other checks:\n%s", out)
	}
	verify(0, "proven", "--suite", "ci")
	verify(1, "e2e not run at", "--suite", "ci", "--suite", "e2e")
	verify(1, "never not run at") // without --suite: the checks, as before

	// a generated docs page out of date: the proof is stale
	commitIn(t, dir, map[string]string{"docs/spec/data-flow.html": "<p>2</p>"})
	verify(1, "ci not run at", "--suite", "ci")

	// the commit under test lists mallory: the base doesn't, so her line
	// never proves it
	commitIn(t, dir, map[string]string{".allowed_signers": aliceLine + malloryLine})
	gitIn(t, dir, "config", "user.signingkey", mallory)
	verify(1, "ran ci: PASSED", "--suite", "ci", "--run")
	verify(1, "ci not run at", "--suite", "ci")
	verify(0, "signed by mallory", "--suite", "ci", "--base", "fix") // the line is there
}

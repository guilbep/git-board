package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The set-up reads the project, writes the checks, a suite and the key
// that signs, and once committed on the base the gate takes a run of it.
func TestCycleSetup(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	dir, b, _ := cycleBoard(t)
	if err := os.WriteFile(filepath.Join(dir, "Makefile"), []byte("lint:\n\ttrue\nvet:\n\ttrue\ntest:\n\ttrue\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitT(t, dir, "config", "user.name", "Ann B")
	s, err := b.ReadCycleSetup(ctx)
	if err != nil || len(s.Checks) != 0 || len(s.Proposed.Checks) != 2 || len(s.Proposed.Tests) != 1 || s.You != nil || s.KeyError == "" || s.Base != "origin/dev" {
		t.Fatalf("before: %+v, %v", s, err)
	}
	key := filepath.Join(t.TempDir(), "key")
	if out, err := exec.CommandContext(ctx, "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "ann@example.com", "-f", key).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	gitT(t, dir, "config", "user.signingkey", key)
	if err := b.WriteCycleSetup(ctx, CycleSetupPick{Checks: []string{"nope"}}); err == nil || !strings.Contains(err.Error(), "lint, vet") {
		t.Errorf("a check not proposed: %v", err)
	}
	if err := b.WriteCycleSetup(ctx, CycleSetupPick{Checks: []string{"lint"}, Name: "ann"}); err != nil {
		t.Fatal(err)
	}
	signers, _ := os.ReadFile(filepath.Join(dir, ".allowed_signers"))
	if !strings.HasPrefix(string(signers), `ann namespaces="git-board-ci" ssh-ed25519 AAAA`) || strings.Contains(string(signers), "@example.com") {
		t.Errorf("the signers file: %s", signers)
	}
	b2, err := Open(ctx, dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer b2.Close()
	s, err = b2.ReadCycleSetup(ctx)
	if err != nil || strings.Join(s.Checks, ",") != "lint" || strings.Join(s.Tests, ",") != "test" || s.You != nil || len(s.Signers) != 1 || !s.Signers[0].Yours || len(s.NotOnBase) != 2 {
		t.Fatalf("after: %+v, %v", s, err)
	}
	if _, ok := s.Proposed.Checks["vet"]; !ok || len(s.Proposed.Checks) != 1 {
		t.Errorf("what is left to propose: %+v", s.Proposed.Checks)
	}
	gitT(t, dir, "add", ".")
	gitT(t, dir, "commit", "-q", "-m", "The cycle's checks")
	gitT(t, dir, "push", "-q", "origin", "dev")
	if s, _ = b2.ReadCycleSetup(ctx); len(s.NotOnBase) != 0 {
		t.Errorf("on the base: %v", s.NotOnBase)
	}
	if _, err := b2.RunChecks(ctx, "", "", nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, _, g, err := b2.Verify(ctx, "", ""); err != nil || !g.Proven || g.Checks[0].Signer != "ann" {
		t.Errorf("proven: %+v %v", g, err)
	}
	if err := b2.AddCycleSigner(ctx, "bob", ""); err == nil || !strings.Contains(err.Error(), "ann's already") {
		t.Errorf("the same key twice: %v", err)
	}
	if err := b2.RemoveCycleSigner(s.Signers[0].Key); err != nil {
		t.Fatal(err)
	}
	if err := b2.AddCycleSigner(ctx, "ann2", ""); err != nil {
		t.Fatal(err)
	}
	if s, _ = b2.ReadCycleSetup(ctx); len(s.Signers) != 1 || s.Signers[0].Name != "ann2" {
		t.Errorf("signers: %+v", s.Signers)
	}
}

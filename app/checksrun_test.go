package app

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/guilbep/git-board/domain/releases/proof"
)

// checksRepo is a repository on main whose base declares the checks
// toml, with a throwaway signing key in its config and the signers file
// naming it; the cycle on.
func checksRepo(t *testing.T, toml string) (string, *Board) {
	t.Helper()
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("no ssh-keygen")
	}
	dir := t.TempDir()
	key := filepath.Join(t.TempDir(), "key")
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "alice", "-f", key).CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen: %v\n%s", err, out)
	}
	pub, _ := os.ReadFile(key + ".pub")
	gitT(t, dir, "init", "-q", "-b", "main")
	for name, body := range map[string]string{".git-board.toml": toml, ".allowed_signers": `alice namespaces="git-board-ci" ` + string(pub)} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gitT(t, dir, "add", "-A")
	gitT(t, dir, "commit", "-q", "-m", "checks")
	gitT(t, dir, "config", "user.name", "alice")
	gitT(t, dir, "config", "user.email", "alice@example.com")
	b, err := Open(t.Context(), dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { b.Close() })
	if _, err := b.RunChecks(t.Context(), "", "", nil, nil); err == nil || Classify(err) != Off {
		t.Fatalf("cycle off: %v", err)
	}
	gitT(t, dir, "config", "board.experimental", "cycle")
	b2, err := Open(t.Context(), dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { b2.Close() })
	gitT(t, dir, "config", "user.signingkey", "") // over a global one
	if _, err := b2.RunChecks(t.Context(), "", "", nil, nil); err == nil || !strings.Contains(err.Error(), "user.signingkey") {
		t.Fatalf("no key: %v", err)
	}
	gitT(t, dir, "config", "user.signingkey", key)
	return dir, b2
}

// The runner writes what the gate reads: a passing check proven, a
// failing one FAILED, in Verify's words; a second run skips the proven
// one and runs the failed one again.
func TestRunChecks(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	_, b := checksRepo(t, "[cycle.checks.good]\nrun = [\"true\"]\n[cycle.checks.bad]\nrun = [\"false\"]\n[cycle.checks.forge]\nrun = [\"true\"]\nwhere = \"ci\"\n")
	var told []string
	res, err := b.RunChecks(ctx, "", "", nil, func(name string, r proof.Result, err error) { told = append(told, name+" "+r.Verdict) })
	if err != nil || len(res) != 2 || strings.Join(told, ",") != "bad FAILED,good PASSED" {
		t.Fatalf("run: %+v %v %v", res, told, err)
	}
	_, _, g, err := b.Verify(ctx, "", "")
	if err != nil || g.Proven || len(g.Checks) != 2 {
		t.Fatalf("verify: %+v %v", g, err)
	}
	for _, c := range g.Checks {
		want := map[string]string{"good": proof.Passed, "bad": proof.Failed}[c.Name]
		if c.Verdict != want || c.Signer != "alice" || c.Proven != (c.Name == "good") {
			t.Errorf("%s: %+v, want %s", c.Name, c.Status, want)
		}
	}
	// the page reads these keys (web/src/checksrun.ts)
	data, _ := json.Marshal(CycleView{Proof: &g})
	for _, k := range []string{`"proof":{"proven":false`, `"name":"good","key":`, `"verdict":"PASSED","proven":true`, `"signer":"alice"`} {
		if !strings.Contains(string(data), k) {
			t.Errorf("proof JSON has no %s: %s", k, data)
		}
	}
	r, err := b.PrepareChecks(ctx, "", "", nil)
	if err != nil || strings.Join(r.Names, ",") != "bad" {
		t.Errorf("again: %+v %v", r, err)
	}
	if _, err := b.PrepareChecks(ctx, "", "", []string{"forge"}); err == nil {
		t.Error("where = ci ran")
	}
	if _, err := b.PrepareChecks(ctx, "", "", []string{"nope"}); err == nil || Classify(err) != NotFound {
		t.Errorf("unknown name: %v", err)
	}
}

// A run cut short leaves no checkout behind, and nothing for git
// worktree prune to clean.
func TestRunChecksCancelled(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	// cut once the check runs, not by the clock: the checkout is made
	marker := filepath.Join(t.TempDir(), "started")
	dir, b := checksRepo(t, "[cycle.checks.slow]\nrun = [\"sh\", \"-c\", \"touch "+marker+"; exec sleep 30\"]\n")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go func() {
		for ctx.Err() == nil {
			if _, err := os.Stat(marker); err == nil {
				cancel()
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
	}()
	start := time.Now()
	if _, err := b.RunChecks(ctx, "", "", nil, nil); err == nil {
		t.Fatal("a cancelled run is no error")
	}
	if _, err := os.Stat(marker); err != nil || time.Since(start) > 20*time.Second {
		t.Errorf("the check never started (%v), or outlived its context", err)
	}
	if left := gitT(t, dir, "worktree", "list", "--porcelain"); strings.Count(left, "worktree ") != 1 {
		t.Errorf("checkout left behind:\n%s", left)
	}
	if out := gitT(t, dir, "worktree", "prune", "-n", "-v"); out != "" {
		t.Errorf("prune finds: %s", out)
	}
	if _, _, g, _ := b.Verify(t.Context(), "", ""); len(g.Checks) != 1 || g.Checks[0].Result != nil {
		t.Errorf("a cancelled run recorded: %+v", g)
	}
}

// The suites beside the checks in the cycle's read: each [cycle.tests.*]
// with its verdict and signer at the head, a where = "ci" one marked.
func TestCycleSuites(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	dir, b := checksRepo(t, "[cycle.checks.ok]\nrun = [\"true\"]\n[cycle.tests.ci]\nrun = [\"true\"]\n[cycle.tests.e2e]\nrun = [\"true\"]\n[cycle.tests.forge]\nrun = [\"true\"]\nwhere = \"ci\"\n")
	if _, err := b.RunChecks(ctx, "", "", []string{"ci"}, nil); err != nil {
		t.Fatal(err)
	}
	rules, err := AtBase(ctx, dir, "main")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, s := range suites(ctx, dir, rules, gitT(t, dir, "rev-parse", "HEAD")) {
		got = append(got, s.Name+":"+s.Verdict+":"+s.Signer+":"+map[bool]string{true: "ci"}[s.CI])
	}
	if strings.Join(got, ",") != "ci:PASSED:alice:,e2e:::,forge:::ci" {
		t.Errorf("suites %q", got)
	}
}

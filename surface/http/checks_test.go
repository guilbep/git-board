package httpapi

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/guilbep/git-board/app"
)

// POST /api/issues/{id}/tests/run: refused before anything runs without
// a signing key; then 202 at once, a checks event per check and one at
// the end, and the gate reads the signed results at the branch's head.
func TestRunChecks(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("no ssh-keygen")
	}
	dir, ids := newBoard(t)
	id := string(ids[1])
	key := filepath.Join(t.TempDir(), "key")
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "ada", "-f", key).CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen: %v\n%s", err, out)
	}
	pub, _ := os.ReadFile(key + ".pub")
	toml := boardToml + "\n[experimental]\nfeatures = [\"cycle\"]\n\n[cycle.checks.good]\nrun = [\"true\"]\n\n[cycle.checks.bad]\nrun = [\"false\"]\n"
	for name, body := range map[string]string{".git-board.toml": toml, ".allowed_signers": `ada namespaces="git-board-ci" ` + string(pub)} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gitRun(t, dir, "config", "user.name", "ada")
	gitRun(t, dir, "config", "user.email", "ada@example.com")
	gitRun(t, dir, "config", "commit.gpgsign", "false")
	gitRun(t, dir, "config", "user.signingkey", "")
	gitRun(t, dir, "checkout", "-q", "-b", "main")
	gitRun(t, dir, "add", ".git-board.toml", ".allowed_signers")
	gitRun(t, dir, "commit", "-q", "-m", "checks")
	gitRun(t, dir, "switch", "-q", "-c", "fix/"+id[:7]+"-x")
	gitRun(t, dir, "commit", "-q", "--allow-empty", "-m", "fix")
	head := strings.TrimSpace(gitRun(t, dir, "rev-parse", "HEAD"))
	gitRun(t, dir, "switch", "-q", "main")
	a := newAPI(t, dir)
	path := "/api/issues/" + id + "/tests/run"

	if e := want[apiError](t, a.do("POST", path, map[string]any{}, "Origin", a.srv.URL), 400); e.Code != "invalid" || !strings.Contains(e.Message, "user.signingkey") {
		t.Fatalf("no key: %+v", e)
	}
	gitRun(t, dir, "config", "user.signingkey", key)
	events, stop := a.s.events.subscribe(audience{here: true})
	defer stop()
	res := want[checksRes](t, a.do("POST", path, map[string]any{}, "Origin", a.srv.URL), 202)
	if res.Commit != head || strings.Join(res.Running, ",") != "bad,good" {
		t.Fatalf("202 = %+v, want bad,good at %s", res, head)
	}
	var told []string
	for done := false; !done; {
		select {
		case data := <-events:
			var e Event
			_ = json.Unmarshal(data, &e)
			if e.Kind != "checks" {
				continue
			}
			if e.ID != id || e.Step == nil {
				t.Fatalf("event: %s", data)
			}
			told = append(told, e.Step.Name+" "+e.Step.State)
			done = e.Step.State == "done"
			if done && e.Step.Line != "proofs not pushed: no remote origin" {
				t.Errorf("the run's note on its proofs: %q", e.Step.Line)
			}
		case <-time.After(30 * time.Second):
			t.Fatalf("no end: %v", told)
		}
	}
	if strings.Join(told, ",") != "bad FAILED,good PASSED, done" {
		t.Errorf("events: %v", told)
	}
	b, err := app.Open(t.Context(), dir, app.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	_, _, g, err := b.Verify(t.Context(), "main", head)
	if err != nil || g.Proven || len(g.Checks) != 2 || g.Checks[0].Verdict != "FAILED" || !g.Checks[1].Proven {
		t.Errorf("verify: %+v %v", g, err)
	}
	if left := gitRun(t, dir, "worktree", "list", "--porcelain"); strings.Count(left, "worktree ") != 1 {
		t.Errorf("checkout left behind:\n%s", left)
	}
}

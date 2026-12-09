package app

import (
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/forge"
)

// At Verify, once the pull request merged on a base that declares
// checks, the cycle's read holds their verdicts at the merged commit
// (what the sign-off asks for), and Run the checks runs there, not at
// the branch's head.
func TestVerifyProofAtMergedCommit(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("no ssh-keygen")
	}
	t.Parallel()
	ctx := t.Context()
	dir, b, f := cycleBoardWith(t, "\n[cycle.checks.ok]\nrun = [\"true\"]\n")
	key := filepath.Join(t.TempDir(), "key")
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "dev", "-f", key).CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen: %v\n%s", err, out)
	}
	gitT(t, dir, "config", "user.name", "dev")
	gitT(t, dir, "config", "user.email", "dev@example.com")
	gitT(t, dir, "config", "user.signingkey", key)
	is, err := b.Issues.New(ctx, issues.NewReq{Title: "Save works", Body: "Saving.\n\n## Done when\n- [ ] it saves\n", Assign: []string{"status=ready"}})
	if err != nil {
		t.Fatal(err)
	}
	id := is.ID
	branch := "feat/" + id[:7] + "-save"
	gitT(t, dir, "switch", "-q", "-c", branch)
	head := commitFile(t, dir, "save.go", "package save\n")
	gitT(t, dir, "push", "-q", "origin", branch)
	gitT(t, dir, "switch", "-q", "dev")
	gitT(t, dir, "merge", "-q", "--no-ff", "-m", "merge", branch)
	merged := gitT(t, dir, "rev-parse", "HEAD")
	gitT(t, dir, "push", "-q", "origin", "dev")
	gitT(t, dir, "fetch", "-q", "origin")
	f.AddPR(branch, forge.PR{Number: 1, State: "MERGED", Head: head, MergeCommit: merged, Title: "Save works"})
	if _, err := b.Issues.Set(issues.Ungated(ctx), issues.SetReq{Name: id, Assign: []string{"status=qa"}}); err != nil {
		t.Fatal(err)
	}

	v, err := b.cycleRead(ctx, id, "", true)
	if err != nil || v.Step != 7 {
		t.Fatalf("at Verify: %+v, %v", v.Cycle, err)
	}
	if v.Proof == nil || v.Proof.Proven || v.ProofAt != merged || merged == head {
		t.Fatalf("the proof at the merged commit %s (head %s): %+v at %q", merged, head, v.Proof, v.ProofAt)
	}
	r, err := b.PrepareIssueChecks(ctx, id, nil)
	if err != nil || r.Commit != merged {
		t.Fatalf("the run is at %+v (%v), want the merged commit %s", r, err, merged)
	}
}

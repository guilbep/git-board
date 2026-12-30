package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/guilbep/git-board/domain/cycle"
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
	r, err := b.PrepareIssueChecks(ctx, id, nil, false)
	if err != nil || r.Commit != merged {
		t.Fatalf("the run is at %+v (%v), want the merged commit %s", r, err, merged)
	}
}

// The merged commit is on origin only, as after a merge on the forge: the
// read says so in words, Run the checks fetches the base and runs there,
// and with the criterion checked the sign-off needs no reason.
func TestVerifyRunFetchesTheMergedCommit(t *testing.T) {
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
	pub, err := os.ReadFile(key + ".pub")
	if err != nil {
		t.Fatal(err)
	}
	gitT(t, dir, "config", "user.name", "dev")
	gitT(t, dir, "config", "user.email", "dev@example.com")
	gitT(t, dir, "config", "user.signingkey", key)
	commitFile(t, dir, ".allowed_signers", `dev namespaces="git-board-ci" `+string(pub))
	gitT(t, dir, "push", "-q", "origin", "dev")
	is, err := b.Issues.New(ctx, issues.NewReq{Title: "Save works", Body: "## Done when\n- [ ] it saves\n", Assign: []string{"status=ready"}})
	if err != nil {
		t.Fatal(err)
	}
	id := is.ID
	branch := "feat/" + id[:7] + "-save"
	gitT(t, dir, "switch", "-q", "-c", branch)
	head := commitFile(t, dir, "save.go", "package save\n")
	gitT(t, dir, "push", "-q", "origin", branch)
	gitT(t, dir, "switch", "-q", "dev")
	// the forge merges: another clone, so this one has not the commit yet
	other := t.TempDir()
	gitT(t, other, "clone", "-q", "-b", "dev", gitT(t, dir, "remote", "get-url", "origin"), ".")
	gitT(t, other, "merge", "-q", "--no-ff", "-m", "merge", "origin/"+branch)
	merged := gitT(t, other, "rev-parse", "HEAD")
	gitT(t, other, "push", "-q", "origin", "dev")
	f.AddPR(branch, forge.PR{Number: 1, State: "MERGED", Head: head, MergeCommit: merged, Title: "Save works"})
	if _, err := b.Issues.Set(issues.Ungated(ctx), issues.SetReq{Name: id, Assign: []string{"status=qa"}}); err != nil {
		t.Fatal(err)
	}
	zero := 0
	if _, err := b.Act(ctx, CycleAct{Name: id, Action: "check", Index: &zero}); err != nil {
		t.Fatal(err)
	}

	v, err := b.cycleRead(ctx, id, "", true)
	if err != nil || v.Step != 7 || v.Proof == nil || v.Proof.Proven || v.ProofAt != merged {
		t.Fatalf("at Verify, the proof at %s: %+v at %q, %v", merged, v.Proof, v.ProofAt, err)
	}
	if want := "not in this clone"; !strings.Contains(v.Proof.Reason, want) {
		t.Fatalf("the reason %q, want it to say %q", v.Proof.Reason, want)
	}
	if _, err := b.Act(ctx, CycleAct{Name: id, Action: "signoff"}); err == nil {
		t.Fatal("signed off with nothing proven and no reason")
	}
	r, err := b.PrepareIssueChecks(ctx, id, nil, false)
	if err != nil || r.Commit != merged {
		t.Fatalf("the run is at %+v (%v), want the merged commit %s", r, err, merged)
	}
	res, err := r.Run(ctx, nil)
	if err != nil || len(res) != 1 || res[0].Verdict != "PASSED" || res[0].Commit != merged {
		t.Fatalf("the run: %+v, %v", res, err)
	}
	if v, err = b.cycleRead(ctx, id, "", true); err != nil || v.Proof == nil || !v.Proof.Proven {
		t.Fatalf("proven at the merged commit: %+v, %v", v.Proof, err)
	}
	v, err = b.Act(ctx, CycleAct{Name: id, Action: "signoff"})
	if err != nil || v.Evidence.Status != "validated" {
		t.Fatalf("the sign-off with no reason: %+v, %v", v.Evidence.Status, err)
	}
}

// No check declared on the base, the merged commit on origin only: no
// proof is asked, a run pasted at the head frees the sign-off, and a plan
// not marked delivered does not hold it.
func TestVerifyNoChecksMergedElsewhere(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	dir, b, f := cycleBoard(t)
	is, err := b.Issues.New(ctx, issues.NewReq{Title: "Save works", Body: "## Done when\n- [ ] it saves\n", Assign: []string{"status=ready"}})
	if err != nil {
		t.Fatal(err)
	}
	id := is.ID
	branch := "feat/" + id[:7] + "-save"
	gitT(t, dir, "switch", "-q", "-c", branch)
	commitFile(t, dir, "docs/src/implementation-plans/"+id[:7]+".md", "---\nissue: "+id[:7]+"\nstatus: accepted\n---\n\nThe plan.\n")
	head := commitFile(t, dir, "save.go", "package save\n")
	gitT(t, dir, "push", "-q", "origin", branch)
	gitT(t, dir, "switch", "-q", "dev")
	other := t.TempDir()
	gitT(t, other, "clone", "-q", "-b", "dev", gitT(t, dir, "remote", "get-url", "origin"), ".")
	gitT(t, other, "merge", "-q", "--no-ff", "-m", "merge", "origin/"+branch)
	gitT(t, other, "push", "-q", "origin", "dev")
	f.AddPR(branch, forge.PR{Number: 1, State: "MERGED", Head: head, MergeCommit: gitT(t, other, "rev-parse", "HEAD"), Title: "Save works"})
	if _, err := b.Issues.Set(issues.Ungated(ctx), issues.SetReq{Name: id, Assign: []string{"status=qa"}}); err != nil {
		t.Fatal(err)
	}
	zero := 0
	for _, a := range []CycleAct{{Action: "check", Index: &zero}, {Action: "verify", Output: "ok"}} {
		a.Name = id
		if _, err := b.Act(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	v, err := b.cycleRead(ctx, id, "", true)
	if err != nil || v.Step != 7 || v.Proof != nil || v.Note != "plan not marked delivered" {
		t.Fatalf("at Verify, no proof asked: %+v, note %q, %v", v.Proof, v.Note, err)
	}
	if _, err := b.Act(ctx, CycleAct{Name: id, Action: "signoff"}); err != nil {
		t.Fatalf("the sign-off with a run at the head and no reason: %v", err)
	}
}

// A criterion marked (proved by: <name>) counts as checked for the
// sign-off when that suite is proven, signed, at the head; until then it
// is a person's to check, and the sign-off without a reason is refused.
func TestCriterionProvedByATest(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("no ssh-keygen")
	}
	t.Parallel()
	ctx := t.Context()
	dir, b, _ := cycleBoardWith(t, "\n[cycle.tests.e2e]\nrun = [\"true\"]\n")
	key := filepath.Join(t.TempDir(), "key")
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "dev", "-f", key).CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen: %v\n%s", err, out)
	}
	pub, err := os.ReadFile(key + ".pub")
	if err != nil {
		t.Fatal(err)
	}
	gitT(t, dir, "config", "user.name", "dev")
	gitT(t, dir, "config", "user.email", "dev@example.com")
	gitT(t, dir, "config", "user.signingkey", key)
	commitFile(t, dir, ".allowed_signers", `dev namespaces="git-board-ci" `+string(pub))
	gitT(t, dir, "push", "-q", "origin", "dev")
	body := "## Done when\n- [ ] it saves (proved by: e2e)\n- [ ] it reads (how: open it) (proved by: nope)\n"
	is, err := b.Issues.New(ctx, issues.NewReq{Title: "Save works", Body: body, Assign: []string{"status=ready"}})
	if err != nil {
		t.Fatal(err)
	}
	id := is.ID
	gitT(t, dir, "switch", "-q", "-c", "feat/"+id[:7]+"-save")
	head := commitFile(t, dir, "save.go", "package save\n")
	gitT(t, dir, "push", "-q", "origin", "feat/"+id[:7]+"-save")
	if _, err := b.Issues.Set(issues.Ungated(ctx), issues.SetReq{Name: id, Assign: []string{"status=qa"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Act(ctx, CycleAct{Name: id, Action: "verify", Output: "ok"}); err != nil {
		t.Fatal(err)
	}
	one := 1
	if _, err := b.Act(ctx, CycleAct{Name: id, Action: "check", Index: &one}); err != nil {
		t.Fatal(err)
	}
	v, err := b.Cycle(ctx, id, "")
	if err != nil || v.Step != 7 {
		t.Fatalf("at Verify: %+v, %v", v.Cycle, err)
	}
	if want := []string{"it saves", "it reads"}; !slices.Equal(v.Evidence.Criteria, want) {
		t.Fatalf("the criteria %q, want %q", v.Evidence.Criteria, want)
	}
	if want := []cycle.Mark{{ProvedBy: "e2e", Verdict: "not run"}, {How: "open it", ProvedBy: "nope", Verdict: "not declared"}}; !slices.Equal(v.Evidence.Marks, want) {
		t.Fatalf("the marks %+v, want %+v", v.Evidence.Marks, want)
	}
	if _, err := b.Act(ctx, CycleAct{Name: id, Action: "signoff"}); err == nil || !strings.Contains(err.Error(), "1 of 2 acceptance criteria not checked") {
		t.Fatalf("signed off with e2e not run and no reason: %v", err)
	}
	r, err := b.PrepareChecks(ctx, v.Evidence.Base, head, []string{"e2e"})
	if err != nil {
		t.Fatal(err)
	}
	if res, err := r.Run(ctx, nil); err != nil || len(res) != 1 || res[0].Verdict != "PASSED" {
		t.Fatalf("e2e ran: %+v, %v", res, err)
	}
	if v, err = b.Cycle(ctx, id, ""); err != nil || !v.Evidence.Marks[0].Proven || v.Evidence.Marks[0].Verdict != "PASSED" {
		t.Fatalf("e2e proven: %+v, %v", v.Evidence.Marks, err)
	}
	if _, err := b.Act(ctx, CycleAct{Name: id, Action: "signoff"}); err != nil {
		t.Fatalf("the sign-off with e2e proven and no reason: %v", err)
	}
}

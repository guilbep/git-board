package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/fake"
)

// updateCase is a board whose issue's branch is on origin and behind its
// base dev by one commit; both touched a.txt when conflict.
func updateCase(t *testing.T, conflict bool) (dir, branch, id string, b *Board) {
	t.Helper()
	dir, b, _ = cycleBoard(t)
	for _, kv := range [][2]string{{"user.name", "dev"}, {"user.email", "dev@example.com"}, {"commit.gpgsign", "false"}} {
		gitT(t, dir, "config", kv[0], kv[1])
	}
	is, err := b.Issues.New(t.Context(), issues.NewReq{Title: "Update", Body: "## Done when\n- one\n", Assign: []string{"status=in-progress"}, Force: true})
	if err != nil {
		t.Fatal(err)
	}
	commitFile(t, dir, "a.txt", "one\n")
	gitT(t, dir, "push", "-q", "origin", "dev")
	branch = "feat/" + is.ID[:7] + "-update"
	gitT(t, dir, "switch", "-q", "-c", branch)
	commitFile(t, dir, "b.txt", "mine\n")
	if conflict {
		commitFile(t, dir, "a.txt", "mine\n")
	}
	gitT(t, dir, "push", "-q", "origin", branch)
	gitT(t, dir, "switch", "-q", "dev")
	commitFile(t, dir, "a.txt", "theirs\n")
	gitT(t, dir, "push", "-q", "origin", "dev")
	return dir, branch, is.ID, b
}

func realPath(t *testing.T, p string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// Update the branch: behind its base with no conflict, in the worktree
// that has it checked out, the base is merged in and the branch pushed.
func TestUpdateBranchMerges(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	dir, branch, id, b := updateCase(t, false)
	wt := filepath.Join(t.TempDir(), "wt")
	gitT(t, dir, "worktree", "add", "-q", wt, branch)
	if v, err := b.Cycle(t.Context(), id, ""); err != nil || v.Behind != 1 {
		t.Fatalf("behind %d, %v: Update the branch is not offered", v.Behind, err)
	}
	v, err := b.Act(t.Context(), CycleAct{Name: id, Action: "update-branch"})
	if err != nil {
		t.Fatal(err)
	}
	head := gitT(t, dir, "rev-parse", branch)
	if gitT(t, dir, "rev-parse", "origin/dev") != gitT(t, dir, "rev-parse", head+"^2") {
		t.Errorf("the base is not merged in: %s", gitT(t, dir, "log", "--oneline", "-3", branch))
	}
	if gitT(t, wt, "rev-parse", "HEAD") != head {
		t.Errorf("the worktree did not move with the branch")
	}
	if remote := gitT(t, dir, "ls-remote", "origin", "refs/heads/"+branch); !strings.HasPrefix(remote, head) {
		t.Errorf("origin has %q, want %s", remote, head)
	}
	if v.Behind != 0 {
		t.Errorf("behind %d after the update", v.Behind)
	}
}

// A conflict: the merge is aborted, the files and the worktree named,
// the branch and the worktree as they were.
func TestUpdateBranchConflict(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	dir, branch, id, b := updateCase(t, true)
	wt := filepath.Join(t.TempDir(), "wt")
	gitT(t, dir, "worktree", "add", "-q", wt, branch)
	before := gitT(t, dir, "rev-parse", branch)
	_, err := b.Act(t.Context(), CycleAct{Name: id, Action: "update-branch"})
	var e *Error
	if !errors.As(err, &e) || e.Code != "conflict" || !strings.Contains(err.Error(), "\na.txt") || !strings.Contains(err.Error(), realPath(t, wt)) || !strings.Contains(err.Error(), "a person's hands") {
		t.Fatalf("a conflict: %v", err)
	}
	if gitT(t, dir, "rev-parse", branch) != before || gitT(t, wt, "status", "--porcelain") != "" {
		t.Errorf("left half done: %s, %q", gitT(t, dir, "rev-parse", branch), gitT(t, wt, "status", "--porcelain"))
	}
	if _, err := gitRunIn(t.Context(), wt, "", "rev-parse", "-q", "--verify", "MERGE_HEAD"); err == nil {
		t.Error("a merge is still in progress")
	}
}

// A worktree with uncommitted changes is refused, and left as it is.
func TestUpdateBranchDirty(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	dir, branch, id, b := updateCase(t, false)
	wt := filepath.Join(t.TempDir(), "wt")
	gitT(t, dir, "worktree", "add", "-q", wt, branch)
	if err := os.WriteFile(filepath.Join(wt, "b.txt"), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	before := gitT(t, dir, "rev-parse", branch)
	_, err := b.Act(t.Context(), CycleAct{Name: id, Action: "update-branch"})
	if err == nil || !strings.Contains(err.Error(), "the worktree at "+realPath(t, wt)+" has uncommitted changes") {
		t.Fatalf("a dirty worktree: %v", err)
	}
	if gitT(t, dir, "rev-parse", branch) != before || gitT(t, wt, "status", "--porcelain") != "M b.txt" {
		t.Errorf("changed: %s, %q", gitT(t, dir, "rev-parse", branch), gitT(t, wt, "status", "--porcelain"))
	}
}

// The branch checked out nowhere: merged in a temporary worktree, moved,
// pushed, and the temporary worktree gone. The base branch is untouched.
func TestUpdateBranchNowhere(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	dir, branch, id, b := updateCase(t, false)
	dev := gitT(t, dir, "rev-parse", "dev")
	if _, err := b.Act(t.Context(), CycleAct{Name: id, Action: "update-branch"}); err != nil {
		t.Fatal(err)
	}
	head := gitT(t, dir, "rev-parse", branch)
	if gitT(t, dir, "rev-parse", head+"^2") != dev {
		t.Errorf("the base is not merged in")
	}
	if remote := gitT(t, dir, "ls-remote", "origin", "refs/heads/"+branch); !strings.HasPrefix(remote, head) {
		t.Errorf("origin has %q, want %s", remote, head)
	}
	if n := strings.Count(gitT(t, dir, "worktree", "list"), "\n"); n != 0 || gitT(t, dir, "rev-parse", "dev") != dev {
		t.Errorf("a worktree is left, or dev moved:\n%s", gitT(t, dir, "worktree", "list"))
	}
}

// Push the branch: the commits here that origin lacks are counted, and
// pushed; a push that is not a fast-forward is refused with git's reason.
func TestPushBranch(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	dir, branch, id, b := updateCase(t, false)
	gitT(t, dir, "switch", "-q", branch)
	head := commitFile(t, dir, "c.txt", "more\n")
	gitT(t, dir, "switch", "-q", "dev")
	if v, err := b.Cycle(t.Context(), id, ""); err != nil || v.Ahead != 1 || !v.Pushed {
		t.Fatalf("ahead %d, pushed %v, %v", v.Ahead, v.Pushed, err)
	}
	v, err := b.Act(t.Context(), CycleAct{Name: id, Action: "push-branch"})
	if err != nil || v.Ahead != 0 {
		t.Fatalf("pushed: ahead %d, %v", v.Ahead, err)
	}
	if remote := gitT(t, dir, "ls-remote", "origin", "refs/heads/"+branch); !strings.HasPrefix(remote, head) {
		t.Errorf("origin has %q, want %s", remote, head)
	}
	// rewritten here: never forced
	other := gitT(t, dir, "commit-tree", head+"^{tree}", "-p", head+"^", "-m", "rewritten")
	gitT(t, dir, "update-ref", "refs/heads/"+branch, other)
	if _, err := b.Act(t.Context(), CycleAct{Name: id, Action: "push-branch"}); err == nil || !strings.Contains(err.Error(), "rejected") {
		t.Errorf("a push that is not a fast-forward: %v", err)
	}
	if remote := gitT(t, dir, "ls-remote", "origin", "refs/heads/"+branch); !strings.HasPrefix(remote, head) {
		t.Errorf("origin moved: %q", remote)
	}
}

// Run it again: a failed check of the pull request runs again on the
// forge, found by its name on the PR the forge answers.
func TestRerunCheck(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	dir, branch, id, b := updateCase(t, false)
	f := fake.New("github.com/o/r")
	b.PRs.Open = func(context.Context, *Board) (forge.Puller, error) { return f, nil }
	run := "https://github.com/o/r/actions/runs/1/job/2"
	n := f.AddPR(branch, forge.PR{Head: gitT(t, dir, "rev-parse", branch), Base: "dev", Mergeable: "MERGEABLE", MergeState: "UNSTABLE",
		Checks: []forge.Check{{Name: "e2e", State: "failure", URL: run}, {Name: "lint", State: "success"}}})
	if _, err := b.Act(t.Context(), CycleAct{Name: id, Action: "rerun-check", Number: n, Check: "lint"}); err == nil {
		t.Error("a check that passed runs again")
	}
	v, err := b.Act(t.Context(), CycleAct{Name: id, Action: "rerun-check", Number: n, Check: "e2e"})
	if err != nil {
		t.Fatal(err)
	}
	if pr := v.Evidence.PR; pr == nil || pr.Checks[0].State != "pending" || pr.Checks[0].URL != run {
		t.Errorf("after the rerun: %+v", pr)
	}
}

// A conflict with the branch checked out nowhere: aborted, the temporary
// worktree removed, the branch as it was.
func TestUpdateBranchNowhereConflict(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	dir, branch, id, b := updateCase(t, true)
	before := gitT(t, dir, "rev-parse", branch)
	_, err := b.Act(t.Context(), CycleAct{Name: id, Action: "update-branch"})
	if err == nil || !strings.Contains(err.Error(), "\na.txt") || !strings.Contains(err.Error(), "after checking out "+branch+" in ") {
		t.Fatalf("a conflict: %v", err)
	}
	if gitT(t, dir, "rev-parse", branch) != before {
		t.Error("the branch moved")
	}
	if n := strings.Count(gitT(t, dir, "worktree", "list"), "\n"); n != 0 {
		t.Errorf("a worktree is left:\n%s", gitT(t, dir, "worktree", "list"))
	}
}

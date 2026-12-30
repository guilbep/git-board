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

// Mark the plan delivered: one commit on the issue's own branch, here,
// that writes status: delivered in the plan's front matter; the base is
// untouched. Checked out nowhere, git's plumbing writes it; checked out
// in a worktree, the commit is made there.
func TestDeliverPlan(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	dir, b, _ := cycleBoard(t)
	for _, kv := range [][2]string{{"user.name", "dev"}, {"user.email", "dev@example.com"}, {"commit.gpgsign", "false"}} {
		gitT(t, dir, "config", kv[0], kv[1])
	}
	base := gitT(t, dir, "rev-parse", "dev")
	for _, checkedOut := range []bool{false, true} {
		is, err := b.Issues.New(ctx, issues.NewReq{Title: "Plan it", Body: "## Done when\n- [ ] one\n", Assign: []string{"status=in-progress", "risk=normal"}, Force: true})
		if err != nil {
			t.Fatal(err)
		}
		id := is.ID
		branch := "feat/" + id[:7] + "-plan"
		path := "docs/src/implementation-plans/" + id[:7] + ".md"
		gitT(t, dir, "switch", "-q", "-c", branch)
		old := commitFile(t, dir, path, "---\nissue: "+id[:7]+"\nstatus: accepted\n---\n\nThe plan.\n")
		gitT(t, dir, "push", "-q", "origin", branch)
		gitT(t, dir, "switch", "-q", "dev")
		wt := ""
		if checkedOut {
			wt = filepath.Join(t.TempDir(), "wt")
			gitT(t, dir, "worktree", "add", "-q", wt, branch)
		}
		v, err := b.Cycle(ctx, id, "")
		if err != nil || v.Evidence.Plan == nil || v.Evidence.Plan.Status != "accepted" {
			t.Fatalf("the plan before: %+v, %v", v.Evidence.Plan, err)
		}
		before := v
		v, err = b.Act(ctx, CycleAct{Name: id, Action: "deliver-plan"})
		if err != nil {
			t.Fatalf("checked out %v: %v", checkedOut, err)
		}
		if v.Step != before.Step || v.Note != before.Note {
			t.Fatalf("checked out %v: step %d %q became %d %q", checkedOut, before.Step, before.Note, v.Step, v.Note)
		}
		if v.Evidence.Plan == nil || v.Evidence.Plan.Status != "delivered" {
			t.Fatalf("checked out %v: the plan after: %+v", checkedOut, v.Evidence.Plan)
		}
		if parent := gitT(t, dir, "rev-parse", branch+"^"); parent != old {
			t.Fatalf("checked out %v: one commit on %s, its parent %s, want %s", checkedOut, branch, parent, old)
		}
		if got := gitT(t, dir, "show", branch+":"+path); got != "---\nissue: "+id[:7]+"\nstatus: delivered\n---\n\nThe plan." {
			t.Fatalf("checked out %v: the file %q", checkedOut, got)
		}
		if gitT(t, dir, "rev-parse", "dev") != base || gitT(t, dir, "rev-parse", "origin/dev") != base {
			t.Fatalf("checked out %v: the base moved", checkedOut)
		}
		if checkedOut {
			if st := gitT(t, wt, "status", "--porcelain"); st != "" {
				t.Fatalf("the worktree after: %q", st)
			}
		}
		if _, err := b.Act(ctx, CycleAct{Name: id, Action: "deliver-plan"}); err == nil || !strings.Contains(err.Error(), "delivered already") {
			t.Fatalf("checked out %v: a second time: %v", checkedOut, err)
		}
	}
}

// A draft plan nobody approved is not marked delivered: delivered reads
// as approved, and the plan's gate is a person's.
func TestDeliverPlanNotApproved(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	dir, b, _ := cycleBoard(t)
	is, err := b.Issues.New(ctx, issues.NewReq{Title: "Plan it", Body: "## Done when\n- [ ] one\n", Assign: []string{"status=in-progress", "risk=normal"}, Force: true})
	if err != nil {
		t.Fatal(err)
	}
	branch := "feat/" + is.ID[:7] + "-plan"
	gitT(t, dir, "switch", "-q", "-c", branch)
	commitFile(t, dir, "docs/src/implementation-plans/"+is.ID[:7]+".md", "---\nissue: "+is.ID[:7]+"\nstatus: draft\n---\n\nThe plan.\n")
	gitT(t, dir, "push", "-q", "origin", branch)
	gitT(t, dir, "switch", "-q", "dev")
	old := gitT(t, dir, "rev-parse", branch)
	if _, err := b.Act(ctx, CycleAct{Name: is.ID, Action: "deliver-plan"}); err == nil || !strings.Contains(err.Error(), "not approved") {
		t.Fatalf("a draft plan delivered: %v", err)
	}
	if gitT(t, dir, "rev-parse", branch) != old {
		t.Fatal("the branch moved")
	}
}

// A person edits the plan at its step: one commit of theirs on the branch,
// its front matter as it was, through the worktree that has the branch. A
// plan that moved since is not overwritten, nor one with changes of its own.
func TestEditPlan(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	dir, b, _ := cycleBoard(t)
	for _, kv := range [][2]string{{"user.name", "dev"}, {"user.email", "dev@example.com"}, {"commit.gpgsign", "false"}} {
		gitT(t, dir, "config", kv[0], kv[1])
	}
	is, err := b.Issues.New(ctx, issues.NewReq{Title: "Plan it", Body: "## Done when\n- [ ] one\n", Assign: []string{"status=ready", "risk=normal"}, Force: true})
	if err != nil {
		t.Fatal(err)
	}
	branch, path, head := "feat/"+is.ID[:7]+"-plan", "docs/src/implementation-plans/"+is.ID[:7]+".md", "---\nissue: "+is.ID[:7]+"\nstatus: draft\n---\n"
	gitT(t, dir, "switch", "-q", "-c", branch)
	commitFile(t, dir, path, head+"\nThe plan.\n")
	gitT(t, dir, "switch", "-q", "dev")
	edit := func(text, at string) error {
		_, err := b.Act(ctx, CycleAct{Name: is.ID, Action: "edit-plan", Body: text, Commit: at})
		return err
	}
	for _, text := range []string{"A better plan.", "Better still.\n\n---\nstatus: accepted"} {
		p, err := b.Plan(ctx, is.ID)
		if err != nil || p.Path != path || p.Branch != branch {
			t.Fatalf("the plan to edit = %+v, %v", p, err)
		}
		if err := edit(text, p.Commit); err != nil {
			t.Fatal(err)
		}
		if got := gitT(t, dir, "show", branch+":"+path); got != head+"\n"+text {
			t.Fatalf("the plan after: %q", got)
		}
		if got := gitT(t, dir, "log", "-1", "--format=%an %s %P", branch); got != "dev Edit the plan "+p.Commit {
			t.Fatalf("its commit: %q", got)
		}
		if err := edit("From an old page.", p.Commit); err == nil || !strings.Contains(err.Error(), "changed since you opened it") {
			t.Fatalf("over a newer plan: %v", err)
		}
		if v, err := b.Cycle(ctx, is.ID, ""); err != nil || v.Step != 3 || v.Evidence.Plan.Status != "draft" {
			t.Fatalf("the step after: %+v, %v", v.Step, err)
		}
	}
	wt := filepath.Join(t.TempDir(), "wt")
	gitT(t, dir, "worktree", "add", "-q", wt, branch)
	if err := edit("Through the worktree.", ""); err != nil {
		t.Fatal(err)
	}
	if st := gitT(t, wt, "status", "--porcelain"); st != "" {
		t.Fatalf("the worktree after: %q", st)
	}
	if err := os.WriteFile(filepath.Join(wt, path), []byte("someone writes here"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := edit("Over it.", ""); err == nil || !strings.Contains(err.Error(), "uncommitted changes in the worktree") {
		t.Fatalf("over a worktree's change: %v", err)
	}
}

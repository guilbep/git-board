package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/guilbep/git-board/domain/cycle"

	"github.com/guilbep/git-board/inside"
)

// The branch's own git writes from the cycle panel: Update the branch
// merges the base into the issue's branch, Push the branch sends it to
// origin. Neither rebases nor forces: a person with no terminal finishes
// from the page, and nothing on origin is rewritten.

// branchAct checks that the action names the issue's own branch, never
// the base, and answers the branch and its base.
func branchAct(cur CycleView) (branch, base string, err error) {
	ev := cur.Evidence
	switch {
	case ev.Branch == "":
		return "", "", usagef("no branch names this issue yet")
	case ev.Base == "" || ev.Branch == ev.Base || "origin/"+ev.Branch == ev.Base:
		return "", "", usagef("%s is the base branch: git-board does not change it", ev.Branch)
	}
	return ev.Branch, ev.Base, nil
}

// updateBranch fetches the base from origin and merges it into the
// issue's branch: in the worktree that has the branch checked out, else
// in a temporary one, the branch then moved with a compare-and-swap. On
// a conflict the merge is aborted and the error names the files. Then it
// pushes the branch, never forced.
func (b *Board) updateBranch(ctx context.Context, cur CycleView) error {
	branch, base, err := branchAct(cur)
	if err != nil {
		return err
	}
	if err := b.fetchBase(ctx, base); err != nil {
		return err
	}
	base = strings.TrimPrefix(base, NumbersRemote+"/")
	from := "refs/remotes/" + NumbersRemote + "/" + base
	ref := "refs/heads/" + branch
	old, err := gitRunIn(ctx, b.Dir, "", "rev-parse", "--verify", "-q", ref)
	if err != nil { // only on origin: the branch starts here from origin's
		if old, err = gitRunIn(ctx, b.Dir, "", "rev-parse", "--verify", "-q", "refs/remotes/"+NumbersRemote+"/"+branch); err != nil {
			return usagef("no branch %s here or on %s", branch, NumbersRemote)
		}
		if _, err := gitRunIn(ctx, b.Dir, "", "update-ref", ref, old, ""); err != nil {
			return err
		}
	}
	if _, err := gitRunIn(ctx, b.Dir, "", "merge-base", "--is-ancestor", from, ref); err == nil {
		return b.pushBranch(ctx, branch) // nothing to merge: the push sends what origin lacks
	}
	wt, err := worktreeOf(ctx, b.Dir, ref)
	if err != nil {
		return err
	}
	if wt != "" {
		if st, err := gitRunIn(ctx, wt, "", "status", "--porcelain", "--untracked-files=no"); err != nil {
			return err
		} else if st != "" {
			return usagef("the worktree at %s has uncommitted changes: commit them, then update the branch", wt)
		}
		if err := merge(ctx, wt, from, base, branch, "in the worktree at "+wt); err != nil {
			return err
		}
		return b.pushBranch(ctx, branch)
	}
	err = b.detached(ctx, branch, old, func(tmp string) error {
		return merge(ctx, tmp, from, base, branch, "after checking out "+branch+" in "+b.Dir)
	})
	if err != nil {
		return err
	}
	return b.pushBranch(ctx, branch)
}

// detached runs do in a temporary worktree at old, the branch checked
// out nowhere, then moves the branch to what do committed there with a
// compare-and-swap. The worktree is removed on every way out.
func (b *Board) detached(ctx context.Context, branch, old string, do func(dir string) error) error {
	tmp, err := os.MkdirTemp("", "git-board-update-")
	if err != nil {
		return err
	}
	tmp = filepath.Join(tmp, "wt")
	defer func() {
		_, _ = gitRunIn(context.WithoutCancel(ctx), b.Dir, "", "worktree", "remove", "--force", tmp)
		_ = os.RemoveAll(filepath.Dir(tmp))
	}()
	if _, err := gitRunIn(ctx, b.Dir, "", "worktree", "add", "-q", "--detach", tmp, old); err != nil {
		return err
	}
	if err := do(tmp); err != nil {
		return err
	}
	head, err := gitRunIn(ctx, tmp, "", "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	if _, err := gitRunIn(ctx, b.Dir, "", "update-ref", "refs/heads/"+branch, head, old); err != nil {
		return &Error{Class: Changed, Code: "changed", Err: fmt.Errorf("%s moved during the update: nothing was changed: %w", branch, err)}
	}
	return nil
}

// deliverPlan writes status: delivered in the plan's front matter on the
// issue's own branch, as one commit here, not pushed: the plan changes
// in the pull request of its work, never on the base, and never once
// merged. In the worktree that has the branch checked out, else in a
// temporary one.
func (b *Board) deliverPlan(ctx context.Context, cur CycleView) error {
	branch, _, err := branchAct(cur)
	if err != nil {
		return err
	}
	ev := cur.Evidence
	switch {
	case ev.Plan == nil:
		return usagef("no plan file names this issue")
	case ev.Plan.Status == "delivered":
		return usagef("the plan is marked delivered already")
	case !cycle.ApprovedPlan(ev): // delivered reads as approved: never a way round the plan's gate
		return usagef("the plan is not approved yet: approve it first")
	case ev.PR != nil && ev.PR.State == "MERGED":
		return usagef("#%d is merged: the plan changes in a new pull request now", ev.PR.Number)
	}
	return b.writePlan(ctx, branch, ev.Plan.Path, "Mark the plan delivered", func(_, data string) (string, error) {
		text, ok := delivered(data)
		if !ok {
			return "", usagef("%s has no front matter to write status: delivered in", ev.Plan.Path)
		}
		return text, nil
	})
}

// writePlan commits a change of the plan's file on the issue's branch, as the
// person whose git this is: through the worktree that has the branch checked
// out, where the file must have no change of its own, else through one of its
// own. change takes the branch's commit and the file there.
func (b *Board) writePlan(ctx context.Context, branch, path, message string, change func(commit, data string) (string, error)) error {
	ref := "refs/heads/" + branch
	old, err := gitRunIn(ctx, b.Dir, "", "rev-parse", "--verify", "-q", ref)
	fromOrigin := err != nil // only on origin: the branch starts here from origin's
	if fromOrigin {
		if old, err = gitRunIn(ctx, b.Dir, "", "rev-parse", "--verify", "-q", "refs/remotes/"+NumbersRemote+"/"+branch); err != nil {
			return usagef("no branch %s here or on %s", branch, NumbersRemote)
		}
	}
	data, err := gitStdin(ctx, b.Dir, nil, "show", old+":"+path)
	if err != nil {
		return usagef("%s is not on %s: the plan is written where it is", path, branch)
	}
	text, err := change(old, data)
	if err != nil || text == data {
		return err
	}
	if fromOrigin {
		if _, err := gitRunIn(ctx, b.Dir, "", "update-ref", ref, old, ""); err != nil {
			return err
		}
	}
	commit := func(dir string) error {
		if err := inside.Write(dir, filepath.FromSlash(path), []byte(text)); err != nil {
			return err
		}
		_, err := gitRunIn(ctx, dir, "", "commit", "-q", "-m", message, "--", path)
		return err
	}
	wt, err := worktreeOf(ctx, b.Dir, ref)
	if err != nil {
		return err
	}
	if wt == "" {
		return b.detached(ctx, branch, old, commit)
	}
	if st, err := gitRunIn(ctx, wt, "", "status", "--porcelain", "--", path); err != nil {
		return err
	} else if st != "" {
		return usagef("%s has uncommitted changes in the worktree at %s: commit them first", path, wt)
	}
	return commit(wt)
}

// PlanText is a plan as a person edits it: its Markdown below the front
// matter, and the branch's commit it was read at.
type PlanText struct {
	Path   string `json:"path"`
	Branch string `json:"branch"`
	Commit string `json:"commit"`
	Text   string `json:"text"`
}

// Plan is the plan's text on the issue's branch, here or on origin.
func (b *Board) Plan(ctx context.Context, name string) (PlanText, error) {
	cur, err := b.Cycle(ctx, name, "")
	if err != nil {
		return PlanText{}, err
	}
	branch, _, err := branchAct(cur)
	if err != nil {
		return PlanText{}, err
	}
	if cur.Evidence.Plan == nil {
		return PlanText{}, usagef("no plan file names this issue")
	}
	p := PlanText{Path: cur.Evidence.Plan.Path, Branch: branch}
	if p.Commit, err = gitRunIn(ctx, b.Dir, "", "rev-parse", "--verify", "-q", "refs/heads/"+branch); err != nil {
		if p.Commit, err = gitRunIn(ctx, b.Dir, "", "rev-parse", "--verify", "-q", "refs/remotes/"+NumbersRemote+"/"+branch); err != nil {
			return PlanText{}, usagef("no branch %s here or on %s", branch, NumbersRemote)
		}
	}
	data, err := gitStdin(ctx, b.Dir, nil, "show", p.Commit+":"+p.Path)
	if err != nil {
		return PlanText{}, usagef("%s is not on %s: the plan is edited where it is", p.Path, branch)
	}
	_, p.Text = belowFrontMatter(data)
	return p, nil
}

// editPlan writes the plan's text at the Plan step, before its approval. Its
// front matter stays, so its status does too. a.Commit, when given, is the
// commit the text was read at: a plan that moved since is not overwritten.
func (b *Board) editPlan(ctx context.Context, cur CycleView, a CycleAct) error {
	branch, _, err := branchAct(cur)
	switch {
	case err != nil:
		return err
	case cur.Evidence.Plan == nil:
		return usagef("no plan file names this issue")
	case cur.Step != 3 || cur.Done || cycle.ApprovedPlan(cur.Evidence):
		return usagef("the plan is edited at the Plan step, before its approval")
	case strings.TrimSpace(a.Body) == "":
		return usagef("a plan has a text")
	}
	path := cur.Evidence.Plan.Path
	return b.writePlan(ctx, branch, path, "Edit the plan", func(commit, data string) (string, error) {
		if a.Commit != "" && a.Commit != commit {
			if read, err := gitStdin(ctx, b.Dir, nil, "show", a.Commit+":"+path); err != nil || read != data {
				return "", &Error{Class: Changed, Code: "changed", Err: errors.New("the plan changed since you opened it: open it again")}
			}
		}
		head, _ := belowFrontMatter(data)
		text := strings.TrimSpace(strings.ReplaceAll(a.Body, "\r\n", "\n")) + "\n"
		if head != "" {
			text = head + "\n" + text
		}
		return text, nil
	})
}

// belowFrontMatter cuts a document after its front matter: head, with both of its
// lines ("" for none), and the text below.
func belowFrontMatter(doc string) (head, text string) {
	if first, _, _ := strings.Cut(doc, "\n"); strings.TrimSpace(first) != "---" {
		return "", doc
	}
	lines := strings.SplitAfter(doc, "\n")
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			return strings.Join(lines[:i+1], ""), strings.TrimLeft(strings.Join(lines[i+1:], ""), "\r\n")
		}
	}
	return "", doc
}

// delivered is a document with its front matter's status line set to
// delivered, added when it has none; false without front matter.
func delivered(doc string) (string, bool) {
	lines := strings.Split(doc, "\n")
	if strings.TrimSpace(lines[0]) != "---" {
		return doc, false
	}
	for i := 1; i < len(lines); i++ {
		switch {
		case strings.HasPrefix(lines[i], "status:"):
			lines[i] = "status: delivered"
			return strings.Join(lines, "\n"), true
		case strings.TrimSpace(lines[i]) == "---":
			return strings.Join(slices.Insert(lines, i, "status: delivered"), "\n"), true
		}
	}
	return doc, false
}

// fetchBase fetches the base branch from origin into its remote ref.
func (b *Board) fetchBase(ctx context.Context, base string) error {
	base = strings.TrimPrefix(base, NumbersRemote+"/")
	if _, err := gitNet(ctx, b.Dir, "fetch", NumbersRemote, "+refs/heads/"+base+":refs/remotes/"+NumbersRemote+"/"+base); err != nil {
		return &Error{Class: Usage, Err: fmt.Errorf("%s not fetched from %s: %w", base, NumbersRemote, err)}
	}
	return nil
}

// merge merges from into the branch checked out in dir. On a conflict it
// aborts, so nothing is left half done, and names the files; where says
// where a person resolves them.
func merge(ctx context.Context, dir, from, base, branch, where string) error {
	_, err := gitRunIn(ctx, dir, "", "merge", "--no-edit", "--no-ff", from)
	if err == nil {
		return nil
	}
	files, _ := gitRunIn(ctx, dir, "", "diff", "--name-only", "--diff-filter=U")
	if _, merging := gitRunIn(ctx, dir, "", "rev-parse", "-q", "--verify", "MERGE_HEAD"); merging == nil {
		_, _ = gitRunIn(context.WithoutCancel(ctx), dir, "", "merge", "--abort")
	}
	if files == "" {
		return &Error{Class: Usage, Err: fmt.Errorf("git did not merge %s into %s: %w", base, branch, err)}
	}
	return &Error{Class: Usage, Code: "conflict", Err: fmt.Errorf("git cannot merge %s into %s alone. These files conflict and need a person's hands, %s:\n%s", base, branch, where, files)}
}

// worktreeOf is the worktree that has ref checked out, "" for none.
func worktreeOf(ctx context.Context, dir, ref string) (string, error) {
	out, err := gitRunIn(ctx, dir, "", "worktree", "list", "--porcelain")
	if err != nil {
		return "", err
	}
	path := ""
	for line := range strings.SplitSeq(out, "\n") {
		if p, ok := strings.CutPrefix(line, "worktree "); ok {
			path = p
		} else if line == "branch "+ref {
			return path, nil
		}
	}
	return "", nil
}

// pushOwnBranch pushes the issue's branch: Push the branch.
func (b *Board) pushOwnBranch(ctx context.Context, cur CycleView) error {
	branch, _, err := branchAct(cur)
	if err != nil {
		return err
	}
	return b.pushBranch(ctx, branch)
}

// pushBranch pushes the issue's branch to origin, never forced: a push
// that is not a fast-forward is refused with git's reason.
func (b *Board) pushBranch(ctx context.Context, branch string) error {
	ref := "refs/heads/" + branch
	if _, err := gitNet(ctx, b.Dir, "push", "--porcelain", NumbersRemote, ref+":"+ref); err != nil {
		return &Error{Class: Usage, Err: fmt.Errorf("%s not pushed to %s: %w", branch, NumbersRemote, err)}
	}
	return nil
}

// gitNet runs git against a remote: a minute at most, and no prompt for
// credentials (the server has no terminal).
func gitNet(ctx context.Context, dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	cmd.Cancel, cmd.WaitDelay = func() error { return cmd.Process.Signal(os.Interrupt) }, 5*time.Second // git then removes its lock files
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		why := strings.TrimSpace(stderr.String() + "\n" + out.String())
		if why == "" {
			why = err.Error()
		}
		return "", errors.New(why)
	}
	return strings.TrimSpace(out.String()), nil
}

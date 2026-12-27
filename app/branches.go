package app

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/tools/branches"
	"github.com/guilbep/git-board/tools/code"
)

// An issue's branches, as its head shows them: a chip each, with the
// cycle on or off, and the next one, made from the page.

// IssueBranch is a branch naming an issue, its copies here and on origin
// as one: its state in a word, and whose move it is.
type IssueBranch struct {
	Name string `json:"name"`
	// State is new, in the base, in progress, not pushed, draft, checks
	// run, checks fail, conflicts, changes asked, in review, ready to
	// merge, merged or closed.
	State string `json:"state"`
	// Turn is who moves next: author, reviewer, machines, anyone, or ""
	// for a branch that is over.
	Turn   string      `json:"turn,omitempty"`
	Here   bool        `json:"here"`   // in this clone
	Pushed bool        `json:"pushed"` // on origin
	Ahead  int         `json:"ahead"`
	Behind int         `json:"behind"`
	Last   code.Commit `json:"last_commit"`
	PR     *forge.PR   `json:"pr,omitempty"`
}

// IssueBranches are an issue's, and the next one git-board would make.
type IssueBranches struct {
	Next     branches.Suggestion `json:"next"`
	Branches []IssueBranch       `json:"branches"`
	// Note is what a create could not do: the branch made, and not pushed.
	Note string `json:"note,omitempty"`
}

// ReadIssueBranches lists the branches naming the issue, the last
// committed first, each with its pull request as the forge has it.
func (b *Board) ReadIssueBranches(ctx context.Context, id string) (IssueBranches, error) {
	th, err := b.Issues.Show(ctx, id)
	if err != nil {
		return IssueBranches{}, err
	}
	return b.branchesOf(ctx, th)
}

func (b *Board) branchesOf(ctx context.Context, th issues.Thread) (IssueBranches, error) {
	anc := b.keptCode(ctx)
	next, err := branches.Suggest(ctx, anc.Repo(), b.Config.Branches, th.Issue)
	if err != nil {
		return IssueBranches{}, err
	}
	linked, err := branches.LinkedIn(ctx, anc, th.Issue, next.Start)
	if err != nil {
		return IssueBranches{}, err
	}
	out := IssueBranches{Next: next, Branches: []IssueBranch{}}
	inBase := map[string]bool{}
	for _, l := range linked {
		if l.Remote != "" && l.Remote != NumbersRemote {
			continue
		}
		i := slices.IndexFunc(out.Branches, func(x IssueBranch) bool { return x.Name == l.Name })
		if i < 0 {
			i = len(out.Branches)
			out.Branches = append(out.Branches, IssueBranch{Name: l.Name})
		}
		x := &out.Branches[i]
		x.Here, x.Pushed = x.Here || l.Remote == "", x.Pushed || l.Remote != ""
		if x.Last.SHA == "" || l.LastCommit.Date.After(x.Last.Date) { // the newer copy, the local one on a tie
			x.Ahead, x.Behind, x.Last, inBase[l.Name] = l.Ahead, l.Behind, l.LastCommit, l.InBase && !l.Merged
		}
	}
	var pushed []string
	for _, x := range out.Branches {
		if x.Pushed {
			pushed = append(pushed, x.Name)
		}
	}
	if b.PRs != nil && len(pushed) > 0 {
		b.PRs.Refresh(ctx, b, pushed, false)
	}
	for i := range out.Branches {
		x := &out.Branches[i]
		if b.PRs != nil {
			x.PR, _ = b.PRs.PR(x.Name)
		}
		x.State, x.Turn = branchState(*x, inBase[x.Name])
	}
	slices.SortStableFunc(out.Branches, func(p, q IssueBranch) int { return q.Last.Date.Compare(p.Last.Date) })
	return out, nil
}

// branchState is a branch's state and whose move it is; squashed says
// its changes are in the base under other commits.
func branchState(x IssueBranch, squashed bool) (state, turn string) {
	if pr := x.PR; pr != nil {
		check := func(state string) bool {
			return slices.ContainsFunc(pr.Checks, func(c forge.Check) bool { return c.State == state })
		}
		switch {
		case pr.State == "MERGED":
			return "merged", ""
		case pr.State == "CLOSED":
			return "closed", ""
		case pr.Draft:
			return "draft", "author"
		case check("failure"):
			return "checks fail", "author"
		case pr.Mergeable == "CONFLICTING":
			return "conflicts", "author"
		case pr.Decision == "CHANGES_REQUESTED":
			return "changes asked", "author"
		case check("pending") || pr.Checking:
			return "checks run", "machines"
		case pr.CanMerge && pr.Decision != "REVIEW_REQUIRED":
			return "ready to merge", "anyone"
		}
		return "in review", "reviewer"
	}
	switch {
	case squashed:
		return "merged", ""
	case x.Ahead == 0 && x.Behind == 0:
		return "new", "author"
	case x.Ahead == 0: // merged by a commit, or never worked on: git does not tell
		return "in the base", ""
	case !x.Pushed:
		return "not pushed", "author"
	}
	return "in progress", "author"
}

// CreateIssueBranch makes the issue's next branch from the base, name or
// the suggested one, and pushes it to origin. What is checked out here
// stays. A branch made and not pushed is no error: Note says why.
func (b *Board) CreateIssueBranch(ctx context.Context, id, name string) (IssueBranches, error) {
	th, err := b.Issues.Show(ctx, id)
	if err != nil {
		return IssueBranches{}, err
	}
	r := b.Code()
	next, err := branches.Suggest(ctx, r, b.Config.Branches, th.Issue)
	if err != nil {
		return IssueBranches{}, err
	}
	if name = strings.TrimSpace(name); name == "" {
		name = next.Suggested
	}
	switch {
	case !branches.Valid(name):
		return IssueBranches{}, usagef("git takes no branch named %q: letters, digits, and . _ / - between them", name)
	case !branches.Names(name, th.Issue):
		return IssueBranches{}, usagef("the name %q does not name the issue: git-board finds a branch by it, as in %s", name, next.Suggested)
	}
	all, err := r.Branches(ctx)
	if err != nil {
		return IssueBranches{}, err
	}
	if slices.ContainsFunc(all, func(x code.Branch) bool { return x.Name == name }) {
		return IssueBranches{}, usagef("there is a branch %s already", name)
	}
	if err := r.CreateBranch(ctx, name, next.Start); err != nil {
		return IssueBranches{}, usagef("%v", err)
	}
	note := ""
	if _, err := gitRunIn(ctx, b.Dir, "", "remote", "get-url", NumbersRemote); err != nil {
		note = fmt.Sprintf("%s is made here. There is no %s to push it to.", name, NumbersRemote)
	} else if err := b.pushBranch(ctx, name); err != nil {
		note = fmt.Sprintf("The branch is made in this clone. %v", err)
	} else {
		_, _ = gitRunIn(ctx, b.Dir, "", "branch", "--set-upstream-to="+NumbersRemote+"/"+name, name)
	}
	out, err := b.ReadIssueBranches(ctx, string(th.ID))
	out.Note = note
	return out, err
}

// BranchName is the name that the board's settings give a first branch of an
// issue.
func (b *Board) BranchName(is issues.Issue) string { return branches.Name(b.Config.Branches, is) }

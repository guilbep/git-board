package app

import (
	"strings"
	"testing"

	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/tools/code"
)

// Create makes the branch and pushes it, and what is checked out stays,
// its uncommitted work too; a name that is no branch's, or not this
// issue's, is refused.
func TestCreateIssueBranch(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	dir, b, _ := cycleBoard(t)
	is, err := b.Issues.New(ctx, issues.NewReq{Title: "Save works"})
	if err != nil {
		t.Fatal(err)
	}
	commitFile(t, dir, "local.txt", "not on origin\n")
	before := gitT(t, dir, "rev-parse", "HEAD") + gitT(t, dir, "symbolic-ref", "HEAD")
	l, err := b.CreateIssueBranch(ctx, is.ID, "")
	if err != nil || l.Note != "" || len(l.Branches) != 1 {
		t.Fatalf("created: %+v, %v", l, err)
	}
	x := l.Branches[0]
	if x.State != "new" || x.Turn != "author" || !x.Here || !x.Pushed || !strings.HasSuffix(x.Name, "/1-save-works") || !strings.HasSuffix(l.Next.Suggested, "/2-save-works") {
		t.Errorf("the branch: %+v, next %s", x, l.Next.Suggested)
	}
	if at := gitT(t, dir, "ls-remote", "origin", "refs/heads/"+x.Name); !strings.HasPrefix(at, gitT(t, dir, "rev-parse", "origin/dev")) {
		t.Errorf("on origin: %q", at)
	}
	if after := gitT(t, dir, "rev-parse", "HEAD") + gitT(t, dir, "symbolic-ref", "HEAD"); after != before {
		t.Errorf("the checkout moved: %s, was %s", after, before)
	}
	for name, why := range map[string]string{"--force": "no branch named", "a b": "no branch named", "fix/other": "does not name the issue", x.Name: "already"} {
		if _, err := b.CreateIssueBranch(ctx, is.ID, name); err == nil || Code(err) != "invalid" || !strings.Contains(err.Error(), why) {
			t.Errorf("%q: %v", name, err)
		}
	}
	// origin gone: made, and the note says it is not pushed
	gitT(t, dir, "remote", "set-url", "origin", t.TempDir()+"/nowhere")
	if l, err = b.CreateIssueBranch(ctx, is.ID, ""); err != nil || !strings.Contains(l.Note, "not pushed to origin") || len(l.Branches) != 2 {
		t.Errorf("no origin: %+v, %v", l, err)
	}
}

// A chip's state and whose move it is.
func TestBranchState(t *testing.T) {
	t.Parallel()
	open := func(mod func(*forge.PR)) *forge.PR {
		pr := &forge.PR{Number: 1, State: "OPEN"}
		if mod != nil {
			mod(pr)
		}
		return pr
	}
	last := code.Commit{SHA: "a"}
	for _, c := range []struct {
		x        IssueBranch
		squashed bool
		want     string
	}{
		{x: IssueBranch{Last: last, Pushed: true}, want: "new author"},
		{x: IssueBranch{Behind: 2, Pushed: true}, want: "in the base "},
		{x: IssueBranch{Ahead: 1}, want: "not pushed author"},
		{x: IssueBranch{Ahead: 1, Pushed: true}, want: "in progress author"},
		{x: IssueBranch{Ahead: 1, Pushed: true}, squashed: true, want: "merged "},
		{x: IssueBranch{PR: open(func(p *forge.PR) { p.Draft = true })}, want: "draft author"},
		{x: IssueBranch{PR: open(nil)}, want: "in review reviewer"},
		{x: IssueBranch{PR: open(func(p *forge.PR) { p.Checks = []forge.Check{{State: "pending"}} })}, want: "checks run machines"},
		{x: IssueBranch{PR: open(func(p *forge.PR) { p.CanMerge, p.Checks = true, []forge.Check{{State: "failure"}, {State: "pending"}} })}, want: "checks fail author"},
		{x: IssueBranch{PR: open(func(p *forge.PR) { p.Decision = "CHANGES_REQUESTED" })}, want: "changes asked author"},
		{x: IssueBranch{PR: open(func(p *forge.PR) { p.Mergeable = "CONFLICTING" })}, want: "conflicts author"},
		{x: IssueBranch{PR: open(func(p *forge.PR) { p.CanMerge = true })}, want: "ready to merge anyone"},
		{x: IssueBranch{PR: &forge.PR{State: "MERGED"}}, want: "merged "},
		{x: IssueBranch{PR: &forge.PR{State: "CLOSED"}}, want: "closed "},
	} {
		if s, turn := branchState(c.x, c.squashed); s+" "+turn != c.want {
			t.Errorf("%+v: %q %q, want %q", c.x, s, turn, c.want)
		}
	}
}

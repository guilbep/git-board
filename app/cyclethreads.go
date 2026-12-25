package app

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/guilbep/git-board/domain/cycle"
	"github.com/guilbep/git-board/domain/issues"
)

// CycleThread is a line comment of the review and its answers, with
// where its line is now.
type CycleThread struct {
	ID       string       `json:"id"` // its first comment: what resolve and a reply name
	Path     string       `json:"path"`
	Side     string       `json:"side"` // old or new
	Line     int          `json:"line"` // where it was written, at Commit
	Commit   string       `json:"commit,omitempty"`
	By       string       `json:"by"`
	Agent    *cycle.Agent `json:"agent,omitempty"`
	At       time.Time    `json:"at"`
	Body     string       `json:"body"`
	Replies  int          `json:"replies"`
	Resolved bool         `json:"resolved,omitempty"`
	// HeadLine is the line at the branch's head, 0 when it is not known
	// (Changed, or the commit is not here any more).
	HeadLine int `json:"head_line,omitempty"`
	// Changed says a commit since changed the line, or took it away.
	Changed bool `json:"changed,omitempty"`
}

// CycleReview is a reviewer's last verdict on the whole change: one of
// each person, and of each agent.
type CycleReview struct {
	State  string       `json:"state"`
	By     string       `json:"by"`
	Agent  *cycle.Agent `json:"agent,omitempty"`
	At     time.Time    `json:"at"`
	Commit string       `json:"commit,omitempty"`
	Body   string       `json:"body"`
	// After counts the branch's commits since, OnBranch when it still has
	// the one reviewed.
	After    int  `json:"after"`
	OnBranch bool `json:"on_branch"`
}

// cycleReviews are the reviewers' last verdicts, the latest last; commits
// are the branch's, newest first.
func cycleReviews(th issues.Thread, commits []cycle.Commit) []CycleReview {
	var out []CycleReview
	for _, e := range th.Events {
		r := e.Review
		if r == nil || r.State == "" || r.Path != "" {
			continue
		}
		x := CycleReview{State: r.State, By: cmp.Or(e.Author.Login, e.Author.Name), Agent: cycle.AgentOf(e.Meta), At: e.At, Commit: r.Commit, Body: e.Body}
		if i := slices.IndexFunc(commits, func(c cycle.Commit) bool { return c.SHA == r.Commit }); i >= 0 {
			x.After, x.OnBranch = i, true
		}
		out = slices.DeleteFunc(out, func(y CycleReview) bool {
			return y.By == x.By && (y.Agent == nil) == (x.Agent == nil) && (x.Agent == nil || *y.Agent == *x.Agent)
		})
		out = append(out, x)
	}
	return out
}

// cycleThreads are the review's line threads in the order they were
// opened, each placed at head.
func (b *Board) cycleThreads(ctx context.Context, th issues.Thread, head string) []CycleThread {
	var out []CycleThread
	at := map[string]int{}
	for _, e := range th.Events {
		r := e.Review
		if r == nil || r.Path == "" {
			continue
		}
		if i, ok := at[r.ReplyTo]; ok && r.ReplyTo != "" {
			out[i].Replies++
			continue
		}
		at[e.ID] = len(out)
		out = append(out, CycleThread{ID: e.ID, Path: r.Path, Side: cmp.Or(r.Side, "new"), Line: r.Line, Commit: r.Commit,
			By: cmp.Or(e.Author.Login, e.Author.Name), Agent: cycle.AgentOf(e.Meta), At: e.At, Body: e.Body, Resolved: r.Resolved})
	}
	for i := range out {
		t := &out[i]
		t.HeadLine, t.Changed = b.lineAt(ctx, *t, head)
	}
	return out
}

// lineAt is where a thread's line is at head. A line of the old side is
// the base's: it is known at the commit the comment was written on alone.
func (b *Board) lineAt(ctx context.Context, t CycleThread, head string) (line int, changed bool) {
	if head == "" || t.Commit == "" {
		return 0, false
	}
	if t.Commit == head {
		return t.Line, false
	}
	if t.Side == "old" {
		return 0, false
	}
	hunks, err := keptDiff(b.Dir+"\x00line\x00"+t.Commit+"\x00"+head+"\x00"+t.Path, func() ([]DiffHunk, error) {
		h, _, err := b.Code().DiffFile(ctx, t.Commit, head, 0, t.Path)
		return h, err
	})
	if err != nil { // the commit is gone: a branch written again
		return 0, false
	}
	return movedLine(hunks, t.Line)
}

// movedLine is where line n of the old side is on the new one; changed,
// when the diff takes it away.
func movedLine(hunks []DiffHunk, n int) (line int, changed bool) {
	by, last := 0, 0 // last: the old line before where the diff is
	for _, h := range hunks {
		for _, l := range h.Lines {
			switch {
			case l.Op == "+":
				if last < n {
					by++
				}
			case l.Op == "-" && l.Old == n:
				return 0, true
			case l.Old == n:
				return l.New, false
			case l.Op == "-" && l.Old < n:
				by--
			}
			if l.Op != "+" {
				last = l.Old
			}
		}
	}
	return n + by, false
}

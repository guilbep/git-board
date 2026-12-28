// Package work is the Work page's rows: every open issue's cycle, grouped
// into what needs the viewer and what waits on others (the Inbox's shape,
// domain/issues' inbox, with the cycle as its source).
package work

import (
	"slices"
	"strings"
	"time"

	"github.com/guilbep/git-board/domain/cycle"

	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/domain/people"
)

// Row is one open issue's cycle, slimmed for a list.
type Row struct {
	Issue    issues.Issue `json:"issue"`
	Step     int          `json:"step"`
	Of       int          `json:"of"`
	Name     string       `json:"name"`
	Risk     string       `json:"risk,omitempty"`
	Done     bool         `json:"done"`
	Waits    cycle.Waits  `json:"waits"`
	Mine     bool         `json:"mine"`
	Actions  []string     `json:"actions,omitempty"`
	Since    time.Time    `json:"since"`    // when the gate started waiting
	Involved bool         `json:"involved"` // the viewer's issue
	Question *Question    `json:"question,omitempty"`
	Branch   string       `json:"branch,omitempty"`  // the evidence branch (agents match it)
	Problem  string       `json:"problem,omitempty"` // what of the issue does not read: its step is not known
	More     int          `json:"more,omitempty"`    // how many like it follow, left out (Groups.First)
}

// Stuck makes the row wait for anyone to repair what does not read: the
// step read without it is no step to act on.
func (r *Row) Stuck(problem, repair string) {
	r.Problem, r.Actions, r.Done, r.Mine = problem, nil, false, true
	r.Waits = cycle.Waits{What: repair, Anyone: true}
}

// First is the start of the groups, for a page that shows it before the rest:
// of what needs you, the first needs rows of each step and wait, and the first
// waiting rows of the others. The last one kept of each says how many are left
// out. g stays as it is.
func (g Groups) First(needs, waiting int) Groups {
	out := g
	out.Needs = firstOf(g.Needs, needs, func(r *Row) any {
		return struct {
			step                    int
			name, login, what, risk string
			anyone, mine, asks      bool
		}{r.Step, r.Name, r.Waits.Login, r.Waits.What, r.Risk, r.Waits.Anyone, r.Mine, r.Question != nil}
	})
	out.Waiting = firstOf(g.Waiting, waiting, func(*Row) any { return nil })
	return out
}

func firstOf(rows []Row, most int, like func(*Row) any) []Row {
	out := []Row{}
	type kept struct{ n, last int }
	seen := map[any]*kept{}
	for i := range rows {
		k := like(&rows[i])
		at := seen[k]
		if at == nil {
			at = &kept{}
			seen[k] = at
		}
		if at.n == most {
			out[at.last].More++
			continue
		}
		at.n, at.last = at.n+1, len(out)
		out = append(out, rows[i])
	}
	return out
}

// Question is an agent's question to the viewer: a comment with ask
// metadata, else the newest comment ending in ? the viewer hasn't
// answered.
type Question struct {
	ID   string     `json:"id"`
	Body string     `json:"body"`
	By   people.Who `json:"by"`
	At   time.Time  `json:"at"`
}

// Groups is Needs you and Waiting on others, oldest wait first.
type Groups struct {
	Needs   []Row `json:"needs"`
	Waiting []Row `json:"waiting"`
	// Problem says why no issue's security findings can be read: each row
	// says it too.
	Problem string `json:"problem,omitempty"`
}

// RowOf is the thread's row, from its computed cycle.
func RowOf(th issues.Thread, c cycle.Cycle, me issues.InboxMe) Row {
	r := Row{Issue: th.Issue, Step: c.Position(), Of: c.Of, Name: c.Name, Risk: c.Risk, Done: c.Done, Waits: c.Waits, Mine: c.Mine,
		Actions: c.Actions, Involved: Involved(th, me), Branch: c.Evidence.Branch}
	if me != (issues.InboxMe{}) { // a question is asked of someone: home may read for no one
		r.Question = QuestionOf(th, me)
	}
	r.Since = Since(th)
	if r.Question != nil {
		r.Since = r.Question.At
	}
	return r
}

// Group sorts the rows into the two groups: a row needs the viewer when
// it carries a question, or its gate waits for the viewer, or (team) for
// anyone; otherwise it waits on others when team, or when the viewer's.
func Group(rows []Row, me string, team bool) Groups {
	g := Groups{Needs: []Row{}, Waiting: []Row{}}
	for _, r := range rows {
		switch {
		case r.Done:
		case r.Question != nil || (!r.Waits.Anyone && r.Waits.For(me)) || (team && r.Waits.Anyone):
			g.Needs = append(g.Needs, r)
		case team || r.Involved:
			g.Waiting = append(g.Waiting, r)
		}
	}
	oldest := func(a, b Row) int {
		if c := a.Since.Compare(b.Since); c != 0 {
			return c
		}
		return strings.Compare(a.Issue.ID, b.Issue.ID)
	}
	slices.SortFunc(g.Needs, oldest)
	slices.SortFunc(g.Waiting, oldest)
	return g
}

// Since is when the thread's last gate change happened: its last event
// that isn't a plain comment (a comment with metadata is a sign-off, an
// approval, a run or a check), the creation otherwise.
// ponytail: the last state change, not the gate's own start; the step
// history (replaying the events through Compute) would give that.
func Since(th issues.Thread) time.Time {
	var at time.Time
	for _, e := range th.Events {
		if e.Kind != "comment" || len(e.Meta) > 0 {
			at = e.At
		}
	}
	return at
}

// Involved tells whether the issue is the viewer's: its author, or a
// field naming the login (assignee, pm, reviewer…).
func Involved(th issues.Thread, me issues.InboxMe) bool {
	if me.Is(th.Author) {
		return true
	}
	if me.Login == "" {
		return false
	}
	return slices.ContainsFunc(th.AllLabels(), func(l string) bool {
		_, v, ok := strings.Cut(l, ":")
		return ok && strings.EqualFold(v, me.Login)
	})
}

// QuestionOf is the newest question by someone else: a comment with ask
// metadata, else one ending in ?; nil once the viewer commented after it.
// ponytail: nothing marks an identity as an agent yet, so any other
// person's question counts; M5 names the agent on the worktree.
func QuestionOf(th issues.Thread, me issues.InboxMe) *Question {
	var ask, mark *Question
	for _, e := range th.Events {
		if e.Kind != "comment" {
			continue
		}
		if me.Is(e.Author) {
			ask, mark = nil, nil // answered
			continue
		}
		q := &Question{ID: e.ID, Body: e.Body, By: e.Author, At: e.At}
		switch {
		case e.Meta["ask"] != "":
			ask = q
		case strings.HasSuffix(strings.TrimSpace(e.Body), "?"):
			mark = q
		}
	}
	if ask != nil {
		return ask
	}
	return mark
}

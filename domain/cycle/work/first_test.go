package work

import (
	"fmt"
	"testing"

	"github.com/guilbep/git-board/domain/cycle"
	"github.com/guilbep/git-board/domain/issues"
)

// The start of the groups keeps the order, says how many it leaves out, and
// changes nothing of the groups it is of.
func TestFirst(t *testing.T) {
	t.Parallel()
	var g Groups
	for i := range 20 {
		r := Row{Issue: issues.Issue{ID: fmt.Sprint(i)}, Step: 1 + i%2, Waits: cycle.Waits{What: "approve the plan"}}
		if i%2 == 1 && i > 10 {
			r.Question = &Question{ID: "q"} // asked: a group of its own on the page
		}
		g.Needs = append(g.Needs, r)
		g.Waiting = append(g.Waiting, r)
	}
	f := g.First(3, 4)
	said := func(rows []Row) (out string) {
		for _, r := range rows {
			out += fmt.Sprintf("%s+%d ", r.Issue.ID, r.More)
		}
		return out
	}
	// even: 0 to 18, ten; odd without a question: 1 to 9; with one: 11 to 19
	if got, want := said(f.Needs), "0+0 1+0 2+0 3+0 4+7 5+2 11+0 13+0 15+2 "; got != want {
		t.Errorf("needs %s\nwant  %s", got, want)
	}
	if got, want := said(f.Waiting), "0+0 1+0 2+0 3+16 "; got != want {
		t.Errorf("waiting %s\nwant    %s", got, want)
	}
	for _, r := range g.Needs {
		if r.More != 0 {
			t.Fatal("it wrote in the groups it is of")
		}
	}
	if f := (Groups{}).First(3, 4); f.Needs == nil || f.Waiting == nil {
		t.Error("nothing is [] in JSON, never null")
	}
}

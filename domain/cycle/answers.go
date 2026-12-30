package cycle

import (
	"cmp"
	"slices"
	"strings"

	"github.com/guilbep/git-board/domain/issues"
)

// The order of the security entries that several machines write (plan 252).
// Their clocks can differ, and each has the others' entries in an order of
// its own, so an answer names the last ones that its writer saw. Every
// machine then reads the same state from the same entries.

// After is the metadata key of those ids, separated by spaces; NoAnswer is
// its value when there was none. An entry of an older git-board has no key.
const (
	After    = "security:after"
	NoAnswer = "none"
)

func isAnswer(e issues.Event) bool {
	return e.Meta["security:of"] != "" && (e.Meta["security:state"] != "" || e.Meta["security:still"] != "")
}

// LastAnswers are the ids of the answers to a finding that no other one
// follows: what an answer written now names (After). More than one when two
// machines answered without seeing each other.
func LastAnswers(events []issues.Event, finding string) string {
	var as []issues.Event
	for _, e := range events {
		if isAnswer(e) && e.Meta["security:of"] == finding {
			as = append(as, e)
		}
	}
	_, followed := follows(as)
	var out []string
	for i, a := range as {
		if !followed[i] {
			out = append(out, SecurityID(a))
		}
	}
	slices.Sort(out)
	return cmp.Or(strings.Join(slices.Compact(out), " "), NoAnswer)
}

// InOrder is the entries in the one order that every machine gives them:
// the findings, then the answers, then the looks. An answer comes after
// those that its writer saw. Of two that did not see each other, the one that
// says "open" comes last, and so it wins.
func InOrder(events []issues.Event) []issues.Event {
	byTime := func(a, b issues.Event) int { return a.At.Compare(b.At) }
	var findings, looks []issues.Event
	answers := map[string][]issues.Event{}
	var asked []string // the findings that have answers
	for _, e := range events {
		of := e.Meta["security:of"]
		switch {
		case isAnswer(e):
			if answers[of] == nil {
				asked = append(asked, of)
			}
			answers[of] = append(answers[of], e)
		case e.Meta["security:severity"] != "":
			findings = append(findings, e)
		default:
			looks = append(looks, e)
		}
	}
	slices.SortStableFunc(findings, byTime)
	slices.SortStableFunc(looks, byTime)
	slices.Sort(asked)
	out := slices.Grow(findings, len(events)-len(findings))
	for _, of := range asked {
		out = append(out, answersInOrder(answers[of])...)
	}
	return append(out, looks...)
}

// answersInOrder are one finding's answers in order.
func answersInOrder(as []issues.Event) []issues.Event {
	before, followed := follows(as)
	rank := func(i int) int {
		m, r := as[i].Meta, 0
		switch {
		case m["security:state"] == "open":
			r = 3
		case m["security:still"] != "":
			r = 2
		case m["security:state"] == "accepted":
			r = 1
		}
		if r >= 2 && !followed[i] {
			r += 2 // nobody answered it yet: it comes after all the others
		}
		return r
	}
	left := make([]int, len(as))
	for i := range left {
		left[i] = i
	}
	slices.SortFunc(left, func(i, j int) int {
		return cmp.Or(rank(i)-rank(j), as[i].At.Compare(as[j].At), cmp.Compare(as[i].ID, as[j].ID))
	})
	done := make([]bool, len(as))
	out := make([]issues.Event, 0, len(as))
	for len(left) > 0 {
		at := slices.IndexFunc(left, func(i int) bool {
			return !slices.ContainsFunc(before[i], func(j int) bool { return !done[j] })
		})
		at = max(at, 0) // they name each other in a circle: broken, and read all the same
		done[left[at]] = true
		out = append(out, as[left[at]])
		left = slices.Delete(left, at, at+1)
	}
	return out
}

// follows says which answers each one comes after, and which have one that
// does. Those of an older git-board, which name none, follow each other by
// their time.
func follows(as []issues.Event) (before [][]int, followed []bool) {
	before, followed = make([][]int, len(as)), make([]bool, len(as))
	by := make(map[string]int, len(as))
	var old []int
	for i, a := range as {
		by[SecurityID(a)] = i
		if a.Meta[After] == "" {
			old = append(old, i)
		}
	}
	link := func(i, after int) {
		if i != after {
			before[i], followed[after] = append(before[i], after), true
		}
	}
	for i, a := range as {
		for _, id := range strings.Fields(a.Meta[After]) {
			if j, ok := by[id]; ok { // one not here yet counts for nothing
				link(i, j)
			}
		}
	}
	opens := func(e issues.Event) int {
		if e.Meta["security:state"] == "open" {
			return 1
		}
		return 0
	}
	slices.SortFunc(old, func(i, j int) int {
		return cmp.Or(as[i].At.Compare(as[j].At), opens(as[i])-opens(as[j]), cmp.Compare(as[i].ID, as[j].ID))
	})
	for k := 1; k < len(old); k++ {
		link(old[k], old[k-1])
	}
	return before, followed
}

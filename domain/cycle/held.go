package cycle

import "slices"

// Held is why the cycle holds a move of the status from one value to
// another made outside its own actions, "" when it lets the move through
// (dc39549). A forward move that crosses a gate the cycle defines, and
// that gate not passed, is held: the plan's approval to in-progress, the
// checks' proof at the head to in-review (proven answers it, asked only
// then), and each validation status's sign-off to leave it (in-review's,
// with no validation status). A move backward, or within one stage, is
// free.
func Held(in Input, from, to string, proven func() (bool, string)) string {
	s := in.Stages
	rank := func(v string) int {
		switch s.StageOf(v) {
		case "ready":
			return 1
		case "in-progress":
			return 2
		case "in-review":
			return 3
		case "validation":
			return 4 + slices.Index(s.Validation, v)
		case "done":
			return 4 + len(s.Validation)
		}
		return 0
	}
	a, b := rank(from), rank(to)
	if b <= a {
		return ""
	}
	listed := func(kind string) bool {
		return slices.ContainsFunc(list(s), func(x Step) bool { return x.Kind == kind })
	}
	if a < 2 && b >= 2 {
		switch {
		case listed("risk") && in.Risk == "":
			return "the risk class is not set"
		case in.Risk != "low" && !ApprovedPlan(in):
			return "the plan is not approved"
		}
	}
	if a < 3 && b >= 3 && in.Head != "" && proven != nil {
		if ok, why := proven(); !ok {
			return why
		}
	}
	if a < 4 && b >= 4 {
		if why := SecurityLeft(in, in.Head); why != "" {
			return why
		}
	}
	// the statuses a sign-off leaves, each in the move's way
	held := slices.Clone(s.Validation)
	if len(held) == 0 && len(s.InReview) > 0 {
		v := s.InReview[0]
		if s.StageOf(from) == "in-review" {
			v = from
		}
		held = []string{v}
	}
	for _, v := range held {
		if r := rank(v); r < a || r >= b {
			continue
		}
		if !slices.ContainsFunc(in.Signoffs, func(x Signoff) bool { return x.Status == v }) {
			return v + " is not signed off"
		}
	}
	return ""
}

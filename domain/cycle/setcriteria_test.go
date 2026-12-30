package cycle

import (
	"testing"
)

// The criteria change in their place, under a heading of theirs, or at the
// end; a line that stays keeps its box and markers, and no other text moves.
func TestSetCriteria(t *testing.T) {
	t.Parallel()
	heads := []string{"acceptance criteria", "done when"}
	for _, c := range []struct {
		name, was string
		items     []string
		want      string
	}{
		{"none", "Fold the legend.\n", []string{"It folds"}, "Fold the legend.\n\n## Acceptance criteria\n\n- [ ] It folds\n"},
		{"empty", "", []string{"It folds"}, "## Acceptance criteria\n\n- [ ] It folds"},
		{"in place", "Why.\n\n## Done when\n\n- [x] It folds (how: press it)\n* It opens\n\n## Notes\n\n- a note",
			[]string{"New first", "It folds (how: press it)", "It opens again"},
			"Why.\n\n## Done when\n\n- [ ] New first\n- [x] It folds (how: press it)\n- [ ] It opens again\n\n## Notes\n\n- a note"},
		{"a heading alone", "Why.\n\n## Acceptance criteria\n\nTo write.", []string{"One", "Two"}, "Why.\n\n## Acceptance criteria\n\n- [ ] One\n- [ ] Two\n\nTo write."},
		{"a task list", "Why.\n\n- [ ] One", []string{"One", "Two"}, "Why.\n\n- [ ] One\n- [ ] Two"},
		{"twice the same", "## Done when\n- [x] Same\n- [ ] Same", []string{"Same", "Same", "Same"}, "## Done when\n- [x] Same\n- [ ] Same\n- [ ] Same"},
	} {
		if got, ok := SetCriteria(c.was, heads, c.items); !ok || got != c.want {
			t.Errorf("%s: %v\n%q\nwant\n%q", c.name, ok, got, c.want)
		}
	}
	for _, items := range [][]string{nil, {"two\nlines"}, {" spaces "}} {
		if got, ok := SetCriteria("Why.", heads, items); ok {
			t.Errorf("%q: %q", items, got)
		}
	}
}

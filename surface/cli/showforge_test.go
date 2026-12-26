package cli

import (
	"testing"

	"github.com/guilbep/git-board/domain/issues"
)

// show says what keeps an issue and a forge apart, in the page's words.
func TestShowSaysTheForgesState(t *testing.T) {
	t.Parallel()
	u := "https://github.com/o/r/issues/7"
	for want, f := range map[string]issues.Forge{
		"#7 " + u:                              {},
		"#7 " + u + "  out of reach (timeout)": {Left: "timeout", Conflict: true},
		"#7 " + u + "  changed here and there since the last sync": {Conflict: true},
	} {
		f.Name, f.URL, f.Number = "GitHub", u, "7"
		if got := fieldLines(issues.Issue{Forges: []issues.Forge{f}}, &issues.Schema{}); len(got) != 1 || got[0] != [2]string{"GitHub", want} {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

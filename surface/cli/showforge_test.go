package cli

import (
	"os"
	"path/filepath"
	"strings"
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
		"#7 " + u + "  changed here and there since the last sync": {Conflict: true, CameIn: 2},
		"#7 " + u + "  1 change came in with the last sync":        {CameIn: 1},
		"#7 " + u + "  3 changes came in with the last sync":       {CameIn: 3},
	} {
		f.Name, f.URL, f.Number = "GitHub", u, "7"
		if got := fieldLines(issues.Issue{Forges: []issues.Forge{f}}, &issues.Schema{}); len(got) != 1 || got[0] != [2]string{"GitHub", want} {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

// Each git process is a millisecond or more of a show. One without findings
// asks for no private place: that is a dozen (#376). Serial: GIT_TRACE is the
// process's.
func TestShowGitProcesses(t *testing.T) {
	dir, ids := newBoard(t)
	commitIn(t, dir, map[string]string{".git-board.toml": "[experimental]\nfeatures = [\"cycle\"]\n"}) // only there is a place asked for
	t.Chdir(dir)
	trace := filepath.Join(t.TempDir(), "trace")
	t.Setenv("GIT_TRACE", trace)
	if out, errs, code := run(t, "show", string(ids[0])); code != 0 {
		t.Fatalf("show: %d\n%s%s", code, out, errs)
	}
	data, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(data), "trace: built-in: git "); n > 6 {
		t.Errorf("show started %d git processes, more than 6:\n%s", n, data)
	}
}

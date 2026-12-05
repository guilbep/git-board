package app

import (
	"testing"

	"github.com/guilbep/git-board/domain/releases/proof"
)

func TestUnprovenNote(t *testing.T) {
	t.Parallel()
	declared := []proof.CheckStatus{{}}
	for _, c := range []struct {
		note string
		g    proof.GateResult
		want string
	}{
		{"", proof.GateResult{Proven: true, Checks: declared}, ""},
		{"x", proof.GateResult{Reason: "nothing gates"}, "x"}, // none declared
		{"", proof.GateResult{Checks: declared, Reason: "ok not run"}, "checks not proven at 1234567: ok not run"},
		{"GitHub #4 open", proof.GateResult{Checks: declared, Reason: "ok not run"}, "GitHub #4 open; checks not proven at 1234567: ok not run"},
	} {
		if got := unprovenNote(c.note, c.g, "1234567890"); got != c.want {
			t.Errorf("unprovenNote(%q, %+v) = %q, want %q", c.note, c.g, got, c.want)
		}
	}
}

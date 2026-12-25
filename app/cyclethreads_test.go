package app

import (
	"testing"

	"github.com/guilbep/git-board/tools/code"
)

// Where a line is after a diff: lines added and removed above it move it,
// those below do not, and one the diff takes away is changed.
func TestMovedLine(t *testing.T) {
	t.Parallel()
	// old: 1 2 3 4 5 6 …; line 3 goes, a and b come after 4
	h := []code.Hunk{{Lines: []code.Line{
		{Op: " ", Old: 2, New: 2}, {Op: "-", Old: 3}, {Op: " ", Old: 4, New: 3},
		{Op: "+", New: 4}, {Op: "+", New: 5}, {Op: " ", Old: 5, New: 6},
	}}, {Lines: []code.Line{{Op: " ", Old: 20, New: 21}, {Op: "+", New: 22}}}}
	for n, want := range map[int]int{1: 1, 2: 2, 3: 0, 4: 3, 5: 6, 12: 13, 20: 21, 30: 32} {
		if line, changed := movedLine(h, n); line != want || changed != (n == 3) {
			t.Errorf("line %d: %d, changed %v, want %d", n, line, changed, want)
		}
	}
	// lines added at the top of the file
	if line, _ := movedLine([]code.Hunk{{Lines: []code.Line{{Op: "+", New: 1}, {Op: " ", Old: 1, New: 2}}}}, 1); line != 2 {
		t.Errorf("after a line at the top: %d", line)
	}
}

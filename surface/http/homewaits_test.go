package httpapi

import (
	"testing"

	"github.com/guilbep/git-board/home"
)

// A thousand boards have 90,000 issues that wait: the page is sent the first
// of yours and the first of anyone's, and counts them all.
func TestFirstWaits(t *testing.T) {
	t.Parallel()
	list := func(yours, anyone int) (out []home.Waiting) {
		for i := range yours + anyone {
			out = append(out, home.Waiting{Yours: i < yours})
		}
		return out
	}
	for _, c := range []struct{ yours, anyone, sent int }{
		{0, 0, 0}, {3, 0, 3}, {0, 4, 4}, {3, 4, 7}, {500, 4, 204}, {3, 90_000, 203}, {500, 500, 400},
	} {
		first, yours, anyone := firstWaits(list(c.yours, c.anyone))
		if first == nil || len(first) != c.sent || yours != c.yours || anyone != c.anyone {
			t.Errorf("%d and %d: %d sent, %d and %d counted", c.yours, c.anyone, len(first), yours, anyone)
		}
		if c.yours > 0 && !first[0].Yours || c.anyone > 0 && first[len(first)-1].Yours {
			t.Errorf("%d and %d: yours are not first", c.yours, c.anyone)
		}
	}
}

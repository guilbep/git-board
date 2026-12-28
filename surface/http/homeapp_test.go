package httpapi

import (
	"strings"
	"testing"

	"github.com/guilbep/git-board/home"
)

func TestHomeSays(t *testing.T) {
	t.Parallel()
	if got := homeSays([]home.Told{{Line: "a"}, {Line: "b"}, {Line: "c"}, {Line: "d"}, {Line: "e"}}); got != "a\nb\nc\nand 2 more" {
		t.Errorf("%q", got)
	}
	if got := homeSays([]home.Told{{Line: "a\x1b[2J"}}); strings.Contains(got, "\x1b") {
		t.Errorf("%q", got)
	}
}

package httpapi

import (
	"strings"
	"testing"
)

func TestHomeSays(t *testing.T) {
	t.Parallel()
	if got := homeSays([]string{"a", "b", "c", "d", "e"}); got != "a\nb\nc\nand 2 more" {
		t.Errorf("%q", got)
	}
	if got := homeSays([]string{"a\x1b[2J"}); strings.Contains(got, "\x1b") {
		t.Errorf("%q", got)
	}
}

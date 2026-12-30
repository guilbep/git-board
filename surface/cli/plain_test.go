package cli

import (
	"strings"
	"testing"
)

// A terminal is shown words alone, however the writes cut them.
func TestPlainTerminal(t *testing.T) {
	t.Parallel()
	const said = "a \x1b[31mred\x07 \u009b2J\u202eline\r\n\tdéjà 日本 😀.\n"
	const want = "a [31mred 2Jline\n\tdéjà 日本 😀.\n"
	for size := 1; size < len(said); size++ {
		var b strings.Builder
		p := &plainTerminal{to: &b}
		for at := 0; at < len(said); at += size {
			part := said[at:min(at+size, len(said))]
			if n, err := p.Write([]byte(part)); n != len(part) || err != nil {
				t.Fatal(n, err)
			}
		}
		if b.String() != want {
			t.Fatalf("by %d: %q", size, b.String())
		}
	}
}

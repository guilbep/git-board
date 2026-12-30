package proof

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadLog(t *testing.T) {
	t.Parallel()
	dir := repo(t)
	logs, err := LogDir(ctx(t), dir)
	if err != nil {
		t.Fatal(err)
	}
	name := strings.Repeat("ab", 32)
	if err := os.WriteFile(filepath.Join(logs, name), []byte("first line\n\x1b[31mred\x1b[0m\nlast\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		limit int
		want  string
		cut   bool
	}{{1000, "first line\nred\nlast\n", false}, {12, "red\nlast\n", true}} {
		got, cut, err := ReadLog(ctx(t), dir, "sha256:"+name, c.limit)
		if err != nil || got != c.want || cut != c.cut {
			t.Errorf("limit %d: %q %v %v", c.limit, got, cut, err)
		}
	}
}

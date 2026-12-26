package code_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/guilbep/git-board/tools/code"
)

// A repository only read tells as git merge-tree does whether a branch's
// changes are in the base: each case is a branch from one start, and what
// the base did since.
func TestChangesInRead(t *testing.T) {
	t.Parallel()
	const text = "1\n2\n3\n4\n5\n6\n7\n8\n9\n"
	type files map[string]string // a "" removes; "+x" makes it a program
	for _, c := range []struct {
		name         string
		branch, base files
		want         bool
	}{
		{"squashed", files{"a": "x\n" + text, "new": "n\n"}, files{"a": "x\n" + text, "new": "n\n"}, true},
		{"squashed, then the same file changed", files{"a": "x\n" + text}, files{"a": "x\n" + text + "10\n"}, true},
		{"the base went on alone", files{"a": "x\n" + text}, files{"b": "other\n"}, false},
		{"other lines of the file", files{"a": "x\n" + text}, files{"a": text + "10\n"}, false},
		{"a conflict", files{"a": "x\n"}, files{"a": "y\n"}, false},
		{"one file of two", files{"a": "x\n" + text, "new": "n\n"}, files{"a": "x\n" + text}, false},
		{"removed in both", files{"b": ""}, files{"b": "", "a": "x\n"}, true},
		{"removed in the branch", files{"b": ""}, files{"a": "x\n"}, false},
		{"removed in the base", files{"b": "x\n"}, files{"b": ""}, false},
		{"added in both, not the same", files{"new": "n\n"}, files{"new": "m\n"}, false},
		{"a program in the branch", files{"b": "+x"}, files{"b": "x\n"}, false},
		{"renamed, squashed, then changed", files{"a": "", "to": "x\n" + text}, files{"a": "", "to": "x\n" + text + "10\n"}, true},
		{"renamed, squashed, and the old name is back", files{"a": "", "to": "x\n" + text}, files{"to": "x\n" + text + "10\n"}, false},
		{"renamed in the branch alone", files{"a": "", "to": "x\n" + text}, files{"a": text + "10\n"}, false},
		{"a program in both", files{"b": "+x"}, files{"b": "+x", "a": "x\n"}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir, scratch := t.TempDir(), t.TempDir()
			put := func(fs files) {
				for name, text := range fs {
					path := filepath.Join(dir, name)
					var err error
					switch text {
					case "":
						err = os.Remove(path)
					case "+x":
						err = os.Chmod(path, 0o755)
					default:
						err = os.WriteFile(path, []byte(text), 0o644)
					}
					if err != nil {
						t.Fatal(err)
					}
				}
				git(t, dir, "add", "-A")
				git(t, dir, "commit", "-q", "-m", "x")
			}
			git(t, dir, "init", "-q", "-b", "main")
			put(files{"a": text, "b": "b\n"})
			git(t, dir, "switch", "-q", "-c", "fix")
			put(c.branch)
			git(t, dir, "switch", "-q", "main")
			put(c.base)
			if got := (code.Repo{Dir: dir}).ChangesIn(t.Context(), "main", "fix"); got != c.want {
				t.Errorf("git merge-tree: %v, want %v", got, c.want)
			}
			if got := (code.Repo{Dir: dir, Scratch: scratch}).ChangesIn(t.Context(), "main", "fix"); got != c.want {
				t.Errorf("only read: %v, want %v", got, c.want)
			}
			if left, _ := os.ReadDir(scratch); len(left) > 0 {
				t.Errorf("left %v", left)
			}
		})
	}
}

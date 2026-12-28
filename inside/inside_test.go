package inside

import (
	"os"
	"path/filepath"
	"testing"
)

// A link leads no write out of the folder, whether it is the file, a folder
// above it, or leads to nothing yet; one that stays in it is followed.
func TestWriteStaysInside(t *testing.T) {
	t.Parallel()
	top := t.TempDir()
	dir, out := filepath.Join(top, "repo"), filepath.Join(top, "mine")
	for _, d := range []string{filepath.Join(dir, "real"), out} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	kept := filepath.Join(out, "profile")
	if err := os.WriteFile(kept, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, to := range map[string]string{"file": "../mine/profile", "whole": kept, "folder": "../mine", "none": "../mine/none", "here": "real"} {
		if err := os.Symlink(to, filepath.Join(dir, name)); err != nil {
			t.Skip("no links here: ", err)
		}
	}
	for _, name := range []string{"file", "whole", "folder/profile", "folder/new", "none", "../mine/profile"} {
		if err := Write(dir, name, []byte("theirs")); err == nil {
			t.Errorf("%s was written", name)
		}
		if err := Check(dir, name); err == nil {
			t.Errorf("%s: Check says nothing", name)
		}
	}
	if data, _ := os.ReadFile(kept); string(data) != "mine" {
		t.Errorf("the file outside has %q", data)
	}
	if es, _ := os.ReadDir(out); len(es) != 1 {
		t.Errorf("outside: %v", es)
	}
	for _, name := range []string{"a", "new/deep/b", "here/c"} {
		if err := Check(dir, name); err != nil {
			t.Error(err)
		}
		if err := Write(dir, name, []byte("x")); err != nil {
			t.Error(err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "real", "c")); err != nil {
		t.Error("a link that stays in the folder is followed: ", err)
	}
}

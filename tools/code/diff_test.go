package code_test

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/guilbep/git-board/tools/code"
)

// The lines a branch wrote, of each file: added, changed, renamed,
// deleted, binary, with a name that git quotes, and with lines that look
// like a diff's own; and the files' names and contents at the commit.
func TestTouched(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	commit := func() string {
		t.Helper()
		git(t, dir, "add", "-A")
		git(t, dir, "commit", "-q", "-m", "x")
		out, err := exec.Command("git", "-C", dir, "rev-parse", "HEAD").Output()
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(out))
	}
	git(t, dir, "init", "-q", "-b", "main")
	// what a person's settings could turn around
	for _, kv := range []string{"diff.noprefix", "diff.mnemonicPrefix", "diff.interHunkContext"} {
		git(t, dir, "config", kv, "9")
	}
	ten := "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"
	write("changed.go", ten)
	write("moved.go", ten)
	write("moved and changed.go", ten)
	write("lost.go", ten)
	write("shorter.go", ten)
	write("same.go", ten)
	write("like a diff", ten)
	from := commit()
	write("changed.go", "0\n1\n2\n3\n4\nfive\nsix\n7\n8\n9\n10")
	write("a dir/new file.go", "a\nb\n")
	write("tab\tand \"é\".go", "a\n")
	write("empty.go", "")
	write("picture.png", "\x00\x01\n\x02")
	write("shorter.go", "1\n2\n10\n")
	write("like a diff", "++ b/same.go\n2\n3\n4\n5\nsix\n7\n8\n9\n10\n")
	git(t, dir, "mv", "moved.go", "sub.go")
	git(t, dir, "mv", "moved and changed.go", "both.go")
	write("both.go", strings.Replace(ten, "3\n", "three\n", 1))
	git(t, dir, "rm", "-q", "lost.go")
	to := commit()

	r := code.Repo{Dir: dir}
	got, err := r.Touched(t.Context(), from, to)
	want := map[string]code.Touched{
		"changed.go": {{1, 1}, {6, 7}, {11, 11}}, "a dir/new file.go": {{1, 2}}, "tab\tand \"é\".go": {{1, 1}},
		"empty.go": nil, "picture.png": nil, "shorter.go": nil, "sub.go": nil, "both.go": {{3, 3}}, "like a diff": {{1, 1}, {6, 6}},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("%v\n got %v\nwant %v", err, got, want)
	}
	if l := got["changed.go"]; !l.Has(6, 6) || !l.Has(2, 6) || !l.Has(7, 20) || l.Has(2, 5) || l.Has(8, 10) || code.Touched(nil).Has(1, 9) {
		t.Errorf("Has: %v", l)
	}
	if none, err := r.Touched(t.Context(), to, to); err != nil || len(none) != 0 {
		t.Errorf("no commit: %v, %v", none, err)
	}
	if _, err := r.Touched(t.Context(), "--output=x", to); err == nil {
		t.Error("an option for a revision")
	}

	names, err := r.Files(t.Context(), to)
	if err != nil || len(names) != len(want)+1 || !slices.Contains(names, "same.go") || !slices.Contains(names, "tab\tand \"é\".go") {
		t.Errorf("the files: %q, %v", names, err)
	}
	texts, err := r.ReadFiles(t.Context(), to, []string{"empty.go", "not there.go", "a dir", "picture.png", "a dir/new file.go"})
	for k, v := range map[string]string{"empty.go": "", "picture.png": "\x00\x01\n\x02", "a dir/new file.go": "a\nb\n"} {
		if v2, ok := texts[k]; !ok || string(v2) != v {
			t.Errorf("%s: %q", k, v2)
		}
	}
	if err != nil || len(texts) != 3 {
		t.Errorf("the texts: %q, %v", slices.Collect(maps.Keys(texts)), err)
	}
	if _, err := r.ReadFiles(t.Context(), to, []string{"a\nb"}); err == nil {
		t.Error("a name with a line break is asked")
	}
}

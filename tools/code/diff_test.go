package code_test

import (
	"maps"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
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
	git(t, dir, "config", "diff.relative", "true")
	git(t, dir, "config", "diff.odd.command", "false")
	git(t, dir, "config", "diff.odd.textconv", "false")
	git(t, dir, "config", "diff.odd.binary", "true")
	write(".gitattributes", "hidden.go -diff\nbinary.go binary\nodd.go diff=odd\n")
	for _, kv := range []string{"diff.noprefix", "diff.mnemonicPrefix", "diff.interHunkContext"} {
		git(t, dir, "config", kv, "9")
	}
	ten := "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"
	write("changed.go", ten)
	write("hidden.go", ten)
	write("binary.go", ten)
	write("odd.go", ten)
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
	for _, f := range []string{"hidden.go", "binary.go", "odd.go"} { // what .gitattributes takes out of a diff
		write(f, strings.Replace(ten, "3\n", "three\n", 1))
	}
	write("picture.png", "\x00\x01\n\x02")
	write("shorter.go", "1\n2\n10\n")
	write("like a diff", "++ b/same.go\n2\n3\n4\n5\nsix\n7\n8\n9\n10\n")
	git(t, dir, "mv", "moved.go", "sub.go")
	git(t, dir, "mv", "moved and changed.go", "both.go")
	write("both.go", strings.Replace(ten, "3\n", "three\n", 1))
	git(t, dir, "rm", "-q", "lost.go")
	to := commit()

	r := code.Repo{Dir: filepath.Join(dir, "a dir")} // from a folder inside it
	got, err := r.Touched(t.Context(), from, to)
	all := code.Touched{{1, math.MaxInt}} // git names none of its lines
	want := map[string]code.Touched{
		"changed.go": {{1, 1}, {6, 7}, {11, 11}}, "a dir/new file.go": {{1, 2}}, "tab\tand \"é\".go": {{1, 1}},
		"empty.go": all, "picture.png": {{1, 2}}, "hidden.go": {{3, 3}}, "binary.go": {{3, 3}}, "odd.go": {{3, 3}}, "shorter.go": nil, "sub.go": nil, "both.go": {{3, 3}}, "like a diff": {{1, 1}, {6, 6}},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("%v\n got %v\nwant %v", err, got, want)
	}
	if l := got["changed.go"]; !l.Has(6, 6) || !l.Has(2, 6) || !l.Has(7, 20) || l.Has(2, 5) || l.Has(8, 10) || code.Touched(nil).Has(1, 9) {
		t.Errorf("Has: %v", l)
	}
	if !got["empty.go"].Has(4, 4) {
		t.Error("a changed file with no known lines has none")
	}
	if none, err := r.Touched(t.Context(), to, to); err != nil || len(none) != 0 {
		t.Errorf("no commit: %v, %v", none, err)
	}
	if _, err := r.Touched(t.Context(), "--output=x", to); err == nil {
		t.Error("an option for a revision")
	}

	names, err := r.Files(t.Context(), to)
	if err != nil || len(names) != len(want)+2 || !slices.Contains(names, "same.go") || !slices.Contains(names, "tab\tand \"é\".go") {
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

// GIT_DIFF_OPTS asks for lines around the changes, over what git board
// says: they are no lines of the branch, and what follows still reads.
func TestTouchedWithContext(t *testing.T) { // sets the environment: serial
	t.Setenv("GIT_DIFF_OPTS", "-u3")
	dir := t.TempDir()
	git(t, dir, "init", "-q", "-b", "main")
	for i, text := range []string{"1\n2\n3\n4\n5\n", "1\n2\nthree\n4\n5\nsix\n"} {
		for _, f := range []string{"a.go", "b.go"} {
			if err := os.WriteFile(filepath.Join(dir, f), []byte(text), 0o644); err != nil {
				t.Fatal(i, err)
			}
		}
		git(t, dir, "add", ".")
		git(t, dir, "commit", "-q", "-m", "x")
	}
	got, err := code.Repo{Dir: dir}.Touched(t.Context(), "HEAD^", "HEAD")
	lines := code.Touched{{3, 3}, {6, 6}}
	if want := (map[string]code.Touched{"a.go": lines, "b.go": lines}); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("%v, %v", got, err)
	}
}

// A very large file is not read: it counts as changed throughout, under
// its new name, and one that took its old name too. The others have their
// lines. What git writes is small. Not parallel: it counts what the whole
// process takes.
func TestTouchedLeavesOutLargeFiles(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	dir := t.TempDir()
	large := strings.Repeat("0123456789abcde\n", code.MaxText/16+1)
	commit := func(files map[string]string) {
		t.Helper()
		for f, text := range files {
			if err := os.WriteFile(filepath.Join(dir, f), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		git(t, dir, "add", "-A")
		git(t, dir, "commit", "-q", "-m", "x")
	}
	git(t, dir, "init", "-q", "-b", "main")
	commit(map[string]string{"gone": large + "g", "was": large + "w", "a.go": "1\n", "shrinks": large + "s", "same": large})
	for _, f := range []string{"gone", "was"} {
		if err := os.Remove(filepath.Join(dir, f)); err != nil {
			t.Fatal(err)
		}
	}
	commit(map[string]string{"new *": large + "n", "is": large + "w2", "was": "small\n", "a.go": "1\n2\n", "shrinks": "s\n", "new 1": "x\n"})
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	got, err := code.Repo{Dir: dir}.Touched(t.Context(), "HEAD^", "HEAD")
	runtime.ReadMemStats(&after)
	all := code.Touched{{1, math.MaxInt}}
	want := map[string]code.Touched{"new *": all, "is": all, "was": all, "shrinks": all, "a.go": {{2, 2}}, "new 1": {{1, 1}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("%v, %v", got, err)
	}
	if took := (after.TotalAlloc - before.TotalAlloc) >> 20; took > 5 {
		t.Errorf("it took %d MB", took)
	}
	sizes, err := code.Repo{Dir: dir}.Sizes(t.Context(), "HEAD", []string{"a.go", "gone", "same"})
	if err != nil || !reflect.DeepEqual(sizes, map[string]int64{"a.go": 4, "same": int64(len(large))}) {
		t.Errorf("sizes %v, %v", sizes, err)
	}
}

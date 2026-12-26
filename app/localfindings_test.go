package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guilbep/git-board/domain/cycle"
)

const entryIssue = "0123456789abcdef0123456789abcdef01234567"

// anEntry is a finding as securityAct writes one.
func anEntry(severity, text string) findingEntry {
	return findingEntry{ID: newEntryID(), Author: "a1", Time: time.Unix(1_700_000_000, 0).UTC(), Body: cycle.FindingText(severity, "", 0, text),
		Meta: map[string]string{"cycle:step": "security", "security:severity": severity}}
}

// entriesOf is the issue's entries, which must read.
func entriesOf(t *testing.T, s findingStore, issue string) []findingEntry {
	t.Helper()
	got, err := s.Read(t.Context(), issue)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// The entries come back as written, their free metadata too, once each, in
// a folder and files that only this user reads; the last one taken out
// removes the file.
func TestLocalFindings(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	dir := filepath.Join(t.TempDir(), "security")
	s := findingFiles{dir: dir}
	if got := entriesOf(t, s, entryIssue); got != nil {
		t.Fatalf("with no file: %+v", got)
	}
	if st, err := s.Stamps(ctx); err != nil || len(st) != 0 {
		t.Fatalf("with no folder: %v, %v", st, err)
	}
	one, two := anEntry("high", "one"), anEntry("low", "two")
	two.Meta["sarif:rule"] = "go/sql"
	if err := os.MkdirAll(dir, 0o755); err != nil { // one others read is closed
		t.Fatal(err)
	}
	if err := s.Add(ctx, entryIssue, one); err != nil {
		t.Fatal(err)
	}
	before, err := s.Stamps(ctx)
	if err != nil || len(before) != 1 {
		t.Fatalf("the stamps: %v, %v", before, err)
	}
	if err := s.Add(ctx, entryIssue, one, two, two); err != nil {
		t.Fatal(err)
	}
	if after, err := s.Stamps(ctx); err != nil || after[entryIssue] == before[entryIssue] {
		t.Errorf("a second entry moved no stamp: %v, %v", after, err)
	}
	got := entriesOf(t, s, entryIssue)
	if len(got) != 2 || got[0].ID != one.ID || got[1].Body != two.Body || !got[0].Time.Equal(one.Time) || got[0].Author != "a1" || got[1].Meta["sarif:rule"] != "go/sql" {
		t.Errorf("read back: %+v", got)
	}
	if runtime.GOOS != "windows" {
		for p, want := range map[string]os.FileMode{"": 0o700, entryIssue + ".json": 0o600, "lock": 0o600} {
			st, err := os.Stat(filepath.Join(dir, p))
			if err != nil {
				t.Fatal(err)
			}
			if st.Mode().Perm() != want {
				t.Errorf("%q: %v, want %v", p, st.Mode().Perm(), want)
			}
		}
	}
	// what a crash left goes with the next write
	if err := os.WriteFile(filepath.Join(dir, "1.tmp"), []byte("half"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.Take(ctx, entryIssue, one.ID); err != nil {
		t.Fatal(err)
	}
	if got := entriesOf(t, s, entryIssue); len(got) != 1 || got[0].ID != two.ID {
		t.Errorf("one taken out: %+v", got)
	}
	if err := s.Take(ctx, entryIssue, two.ID); err != nil {
		t.Fatal(err)
	}
	if des, err := os.ReadDir(dir); err != nil || len(des) != 1 || des[0].Name() != "lock" {
		t.Errorf("the last one taken out leaves %v, %v", des, err)
	}
	if err := s.Add(ctx, "../../x", one); err == nil {
		t.Error("an id that is a path is written")
	}
	if err := s.Add(ctx, entryIssue, two, findingEntry{ID: newEntryID()}); err == nil || entriesOf(t, s, entryIssue) != nil {
		t.Errorf("an entry nobody reads is kept, or half of the entries: %v", err)
	}
}

// Twenty writers at once lose nothing.
func TestLocalFindingsAtOnce(t *testing.T) {
	t.Parallel()
	s := findingFiles{dir: filepath.Join(t.TempDir(), "security")}
	var wg sync.WaitGroup
	want := make([]string, 20)
	for i := range want {
		e := anEntry("medium", "x")
		want[i] = e.ID
		wg.Go(func() {
			if err := s.Add(t.Context(), entryIssue, e); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	var got []string
	for _, e := range entriesOf(t, s, entryIssue) {
		got = append(got, e.ID)
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("%d of %d entries are there", len(got), len(want))
	}
}

// Every worktree reads and writes the same entries.
func TestLocalFindingsInWorktrees(t *testing.T) {
	t.Parallel()
	dir, b, _ := cycleBoard(t)
	other := filepath.Join(t.TempDir(), "wt")
	gitT(t, dir, "worktree", "add", "-q", "-b", "other", other)
	o, err := Open(t.Context(), other, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer o.Close()
	for _, x := range []*Board{b, o} {
		if err := x.hereFindings().Add(t.Context(), entryIssue, anEntry("high", "one")); err != nil {
			t.Fatal(err)
		}
	}
	for _, x := range []*Board{b, o} {
		if got := entriesOf(t, x.hereFindings(), entryIssue); len(got) != 2 {
			t.Errorf("%s sees %+v", x.Dir, got)
		}
	}
}

// A file that does not read is an error that names it and quotes nothing,
// never "no findings"; and nothing is written over it.
func TestLocalFindingsBroken(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	s := findingFiles{dir: filepath.Join(t.TempDir(), "security")}
	if err := s.Add(ctx, entryIssue, anEntry("high", "one")); err != nil {
		t.Fatal(err)
	}
	path := s.Where(entryIssue)
	whole, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	with := func(change func(*findingEntry)) string {
		e := anEntry("high", "sEcReT")
		change(&e)
		out, _ := json.Marshal([]findingEntry{e})
		return string(out)
	}
	for name, text := range map[string]string{
		"empty": "", "null": "null", "no list": `{"id": "sEcReT"}`, "an empty list": "[]", "half": string(whole[:len(whole)/2]), "a word": "sEcReT",
		"more after it":     string(whole) + "x",
		"no id":             with(func(e *findingEntry) { e.ID = "" }),
		"no author":         with(func(e *findingEntry) { e.Author = "" }),
		"no time":           with(func(e *findingEntry) { e.Time = time.Time{} }),
		"no meta":           with(func(e *findingEntry) { e.Meta = nil }),
		"another severity":  with(func(e *findingEntry) { e.Meta["security:severity"] = "sEcReT" }),
		"an unknown answer": with(func(e *findingEntry) { e.Meta = map[string]string{"security:of": e.ID, "security:state": "sEcReT"} }),
	} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := s.Read(ctx, entryIssue)
		if err == nil || got != nil || !strings.Contains(err.Error(), path) || strings.Contains(err.Error(), "sEcReT") {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
		if err := s.Add(ctx, entryIssue, anEntry("low", "x")); err == nil {
			t.Errorf("%s: written over", name)
		}
		if now, _ := os.ReadFile(path); string(now) != text {
			t.Errorf("%s: the file changed", name)
		}
	}
	// what cannot be read at all, whoever runs the test
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Read(ctx, entryIssue); err == nil || !strings.Contains(err.Error(), path) {
		t.Errorf("unreadable: %v", err)
	}
}

// What stands in the place of the folder or of a file and is not one is an
// error, never "no findings": a link, dangling or not, a folder, a file too
// large. A folder or a file that others may read is closed when read.
func TestLocalFindingsNoPlainFile(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("links and rights are Unix's here")
	}
	ctx := t.Context()
	fresh := func() findingFiles {
		t.Helper()
		s := findingFiles{dir: filepath.Join(t.TempDir(), "security")}
		if err := s.Add(ctx, entryIssue, anEntry("high", "one")); err != nil {
			t.Fatal(err)
		}
		return s
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for name, change := range map[string]func(s findingFiles){
		"a file's dangling link": func(s findingFiles) {
			must(os.Remove(s.Where(entryIssue)))
			must(os.Symlink(filepath.Join(s.dir, "gone"), s.Where(entryIssue)))
		},
		"a file's link": func(s findingFiles) {
			must(os.Rename(s.Where(entryIssue), filepath.Join(s.dir, "other")))
			must(os.Symlink(filepath.Join(s.dir, "other"), s.Where(entryIssue)))
		},
		"a folder's dangling link": func(s findingFiles) {
			must(os.RemoveAll(s.dir))
			must(os.Symlink(s.dir+"-gone", s.dir))
		},
		"a folder's link": func(s findingFiles) {
			must(os.Rename(s.dir, s.dir+"-other"))
			must(os.Symlink(s.dir+"-other", s.dir))
		},
		"a file for the folder": func(s findingFiles) {
			must(os.RemoveAll(s.dir))
			must(os.WriteFile(s.dir, nil, 0o600))
		},
		"a file too large": func(s findingFiles) { must(os.Truncate(s.Where(entryIssue), 1<<30)) },
	} {
		s := fresh()
		change(s)
		if got, err := s.Read(ctx, entryIssue); err == nil || got != nil || !strings.Contains(err.Error(), s.dir) {
			t.Errorf("%s: %v, %v", name, got, err)
		}
		if err := s.Add(ctx, entryIssue, anEntry("low", "two")); err == nil {
			t.Errorf("%s: written", name)
		}
		if _, err := s.Stamps(ctx); err == nil && strings.Contains(name, "folder") {
			t.Errorf("%s: no error from the stamps", name)
		}
	}

	s := fresh()
	must(os.Chmod(s.dir, 0o755))
	must(os.Chmod(s.Where(entryIssue), 0o644))
	entriesOf(t, s, entryIssue)
	for path, want := range map[string]os.FileMode{s.dir: 0o700, s.Where(entryIssue): 0o600} {
		if st, err := os.Stat(path); err != nil || st.Mode().Perm() != want {
			t.Errorf("%s after a read: %v, %v", path, st.Mode(), err)
		}
	}
}

package git

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/guilbep/git-board/store"
)

// The heads are those of packed-refs as it is now: kept while it is the same,
// read again after a new one, after one of the same size, and when a file's
// date is so near that another could have it. What a caller does to the heads
// it got changes nothing.
func TestPackedRefsAreKept(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "packed-refs")
	id := func(i int) string { return fmt.Sprintf("%040x", i) }
	write := func(at time.Time, version int, ids ...int) {
		t.Helper()
		text := "# pack-refs with: peeled fully-peeled sorted \n"
		for _, i := range ids {
			text += id(version) + " refs/board/issue/" + id(i) + "\n"
		}
		// as git does it: a new file takes the name
		if err := os.WriteFile(path+".new", []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path+".new", at, at); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(path+".new", path); err != nil {
			t.Fatal(err)
		}
	}
	s := &Store{gitDir: dir, commonDir: dir}
	look := func(when string, version int, ids ...int) {
		t.Helper()
		for range 4 { // read, read and kept, kept
			hs, err := s.Heads(t.Context(), "issue", "person")
			if err != nil || len(hs) != len(ids) {
				t.Fatalf("%s: %v %v", when, hs, err)
			}
			for i, h := range hs {
				if h != (store.Head{Kind: "issue", ID: id(ids[i]), Version: id(version)}) {
					t.Fatalf("%s: %+v", when, h)
				}
				hs[i] = store.Head{}
			}
		}
	}
	look("no file", 0)
	old := time.Now().Add(-time.Hour)
	write(old, 1, 1, 2)
	look("first", 1, 1, 2)
	if !s.packed.kept {
		t.Error("an old file is not kept")
	}
	write(old.Add(time.Second), 2, 1, 2)
	look("the same size", 2, 1, 2)
	write(time.Now(), 3, 1, 2, 3)
	look("now", 3, 1, 2, 3)
	if s.packed.kept {
		t.Error("a file of this moment is kept: another may have its date")
	}
	if err := os.MkdirAll(filepath.Join(dir, "refs/board/issue"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(old, 4, 1, 3)
	look("older again", 4, 1, 3)
	if err := os.WriteFile(filepath.Join(dir, "refs/board/issue", id(2)), []byte(id(4)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	look("a loose one between", 4, 1, 2, 3)
	if err := s.Close(); err != nil || s.packed.kept || s.packed.text != "" {
		t.Errorf("a store at rest keeps the file: %v", err)
	}
	look("read on", 4, 1, 2, 3)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	look("the file is gone", 4, 2)
}

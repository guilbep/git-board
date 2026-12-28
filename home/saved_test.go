package home

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/guilbep/git-board/tools/boardgen"
)

// A home that starts has the rows of the one before, without opening a
// board, until something of a repository moves; a search opens it.
func TestSavedRows(t *testing.T) {
	t.Parallel()
	dir, cache := t.TempDir(), t.TempDir()
	for i, name := range []string{"a", "b"} {
		if _, err := boardgen.Git(t.Context(), filepath.Join(dir, name), boardgen.Options{Issues: 30, People: 3, Seed: uint64(i + 1)}); err != nil {
			t.Fatal(err)
		}
	}
	start := func() (*Home, *int) {
		h, err := New(Options{Folder: dir, Cache: cache})
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		h.opened = func() { n++ } // one at a time, below
		h.slots = make(chan struct{}, 1)
		return h, &n
	}
	look := func(h *Home) Rows {
		r, err := h.Look(t.Context(), nil)
		if err != nil || len(r.Waits) == 0 {
			t.Fatalf("%v: %d wait", err, len(r.Waits))
		}
		return r
	}
	h, n := start()
	first := look(h)
	if *n != 2 {
		t.Fatalf("a first look opens each board: %d", *n)
	}

	h, n = start()
	if r := look(h); *n != 0 || !reflect.DeepEqual(r, first) {
		t.Fatalf("a second start opened %d boards, the same rows: %v", *n, reflect.DeepEqual(r, first))
	}
	search := func(ctx context.Context, wait bool) Results {
		r, err := h.Search(ctx, SearchReq{Filter: "is:open", Wait: wait})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if r := search(t.Context(), false); r.Left != 2 || r.Total != 0 {
		t.Errorf("a search before they are open: %d left, %d found", r.Left, r.Total)
	}
	h.Rouse(t.Context())
	if r := search(t.Context(), false); r.Left != 0 || r.Total == 0 || *n != 2 {
		t.Errorf("a search after: %d left, %d found, %d opened", r.Left, r.Total, *n)
	}
	if r := look(h); !reflect.DeepEqual(r, first) || *n != 2 {
		t.Errorf("a search left other rows, or a look read them again (%d)", *n)
	}

	// something moves: that one is read again
	toml := filepath.Join(dir, "a", ".git-board.toml")
	if err := os.Chtimes(toml, time.Time{}, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	h, n = start()
	if r := look(h); *n != 1 || !reflect.DeepEqual(r, first) {
		t.Errorf("after a change %d boards were opened", *n)
	}
	// another person's rows are not mine
	h, n = start()
	h.o.Me = "dev0"
	if look(h); *n != 2 {
		t.Errorf("for another person %d boards were opened", *n)
	}
}

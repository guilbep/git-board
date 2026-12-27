package home

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guilbep/git-board/tools/boardgen"
)

// The speed of a look at $GIT_BOARD_BENCH_HOME, a folder of 200 boards of
// 100 issues, made there the first time (make perf):
//
//	GIT_BOARD_BENCH_HOME=/tmp/home200 go test ./home -run - -bench .
func benchFolder(b *testing.B) string {
	dir := os.Getenv("GIT_BOARD_BENCH_HOME")
	if dir == "" {
		b.Skip("GIT_BOARD_BENCH_HOME: a folder to measure on")
	}
	for i := range 200 {
		at := filepath.Join(dir, fmt.Sprintf("group%d", i%10), fmt.Sprintf("repo%d", i))
		if _, err := os.Stat(filepath.Join(at, ".git", "packed-refs")); err == nil {
			continue
		}
		if _, err := boardgen.Git(b.Context(), at, boardgen.Options{Issues: 100, People: 5, Seed: uint64(i + 1)}); err != nil {
			b.Fatal(err)
		}
	}
	return dir
}

func benchLook(b *testing.B, h *Home) {
	r, err := h.Look(b.Context(), nil)
	if err != nil || len(r.Repositories) != 200 || len(r.Waits) == 0 {
		b.Fatalf("%v: %d repositories, %d issues that wait", err, len(r.Repositories), len(r.Waits))
	}
}

func benchHome(b *testing.B, dir, cache string) *Home {
	h, err := New(Options{Folder: dir, Cache: cache})
	if err != nil {
		b.Fatal(err)
	}
	return h
}

// The list of repositories alone.
func BenchmarkFind(b *testing.B) {
	dir := benchFolder(b)
	for b.Loop() {
		if f, err := Find(b.Context(), dir); err != nil || len(f.Repos) != 200 {
			b.Fatalf("%v: %d", err, len(f.Repos))
		}
	}
}

// Every row, with no view yet.
func BenchmarkLookFirst(b *testing.B) {
	dir := benchFolder(b)
	for b.Loop() {
		benchLook(b, benchHome(b, dir, b.TempDir()))
	}
}

// Every row in a new process: the views are there.
func BenchmarkLook(b *testing.B) {
	dir, cache := benchFolder(b), b.TempDir()
	benchLook(b, benchHome(b, dir, cache))
	for b.Loop() {
		benchLook(b, benchHome(b, dir, cache))
	}
}

// A look again, nothing changed: the marks alone.
func BenchmarkLookAgain(b *testing.B) {
	h := benchHome(b, benchFolder(b), b.TempDir())
	benchLook(b, h)
	for b.Loop() {
		benchLook(b, h)
	}
}

// A search over every board of a home that has read them: a field, words in
// the titles and texts, and all of it. The first builds the text index.
func BenchmarkSearch(b *testing.B) {
	h := benchHome(b, benchFolder(b), b.TempDir())
	benchLook(b, h)
	for _, filter := range []string{"page", "is:open status:ready", "page in:comments", "is:open"} {
		search := func() {
			if r, err := h.Search(b.Context(), SearchReq{Filter: filter, Limit: 50}); err != nil || r.Total == 0 || r.Left+len(r.Missing) > 0 {
				b.Fatalf("%s: %v, %d found, %v", filter, err, r.Total, r.Missing)
			}
		}
		search()
		b.Run(strings.ReplaceAll(filter, " ", "_"), func(b *testing.B) {
			for b.Loop() {
				search()
			}
		})
	}
}

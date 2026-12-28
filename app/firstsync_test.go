package app

import (
	"fmt"
	"os/exec"
	"strings"
	"testing"

	"github.com/guilbep/git-board/domain/issues/issuesync"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/fake"
	"github.com/guilbep/git-board/store"
)

// A first sync starts no git for each issue, and writes its records for many
// at once: with one each, 500 issues took 29 s, and twice as many four times that.
func TestAFirstSyncWritesTogether(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	b, err := Open(t.Context(), dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { b.Close() })
	f := fake.New("github.com/o/r")
	const n = 250
	for i := range n {
		f.Add(forge.Issue{Title: fmt.Sprint("Issue ", i), Status: "open", Author: forge.Account{ID: "1", Login: "dev"}})
	}
	counts := &store.Counts{}
	ctx := store.WithCounts(t.Context(), counts)
	if _, err := issuesync.Sync(ctx, b.Kernel, issuesync.Options{}, f); err != nil {
		t.Fatal(err)
	}
	if got := counts.Processes.Load(); got > 40 {
		t.Errorf("%d git processes for %d issues", got, n)
	}
	out, err := exec.Command("git", "-C", dir, "rev-list", "--count", "--glob=refs/board/sync/*").Output()
	if err != nil {
		t.Fatal(err)
	}
	var writes int
	if _, err := fmt.Sscan(strings.TrimSpace(string(out)), &writes); err != nil || writes > 6 {
		t.Errorf("the records were written %d times for %d issues, %v", writes, n, err)
	}
	if hs, err := b.Kernel.Store().Heads(t.Context(), "issue"); err != nil || len(hs) != n {
		t.Errorf("%d issues here, %v", len(hs), err)
	}
}

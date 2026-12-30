package git

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/guilbep/git-board/store/storetest"
)

// The lock a killed git left stops nothing: not a write, not a sync. A new
// one is a living git's, and a branch's is the person's.
func TestCutOffLock(t *testing.T) {
	t.Parallel()
	origin := initBare(t)
	a, b := clone(t, origin), clone(t, origin)
	left := func(s *Store, ref string, old time.Duration) string {
		t.Helper()
		path := filepath.Join(s.commonDir, ref+".lock")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		at := time.Now().Add(-old)
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
		return path
	}
	id := storetest.ID(1)
	v1, err := a.Add(ctx, "issue", id, packAt(t, 1, "create"), "")
	if err != nil {
		t.Fatal(err)
	}
	ref := "refs/board/issue/" + id
	left(a, ref, time.Hour)
	if _, err := a.Add(ctx, "issue", id, packAt(t, 2, "comment"), v1); err != nil {
		t.Fatalf("a write: %v", err)
	}
	if err := a.Push(ctx, "origin", "issue"); err != nil {
		t.Fatal(err)
	}
	left(b, "refs/board-remotes/origin/issue/"+id, time.Hour)
	if _, err := b.Fetch(ctx, "origin", "issue"); err != nil {
		t.Fatalf("a fetch: %v", err)
	}
	left(b, ref, time.Hour)
	if _, err := b.Merge(ctx, "origin", "issue"); err != nil {
		t.Fatalf("a merge: %v", err)
	}
	if got := ops(t, b, id); len(got) != 2 {
		t.Errorf("the other clone has %v", got)
	}

	for ref, old := range map[string]time.Duration{"refs/board/issue/new": 0, "refs/heads/main": time.Hour} {
		path := left(b, ref, old)
		out, err := exec.Command("git", "--git-dir", b.commonDir, "update-ref", ref, v1).CombinedOutput()
		if err == nil || !strings.Contains(string(out), "File exists") || ClearCutOff(errors.New(string(out))) {
			t.Errorf("%s: cleared, or never held: %s", ref, out)
		}
		if _, err := os.Stat(path); err != nil {
			t.Errorf("%s: %v", ref, err)
		}
	}
	left(b, "refs/board/issue/"+storetest.ID(2), 0)
	if _, err := b.git(ctx, nil, "update-ref", "refs/board/issue/"+storetest.ID(2), v1); err == nil || !strings.HasSuffix(err.Error(), "File exists.\nanother git is at work on the board, or was cut off: try again in a minute") {
		t.Errorf("a living git's lock: %v", err)
	}
}

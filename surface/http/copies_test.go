package httpapi

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A run of scope copies fills them, and nothing else: origin gets nothing.
func TestFillCopies(t *testing.T) {
	t.Parallel()
	dir, _ := newBoard(t)
	origin, place := filepath.Join(t.TempDir(), "origin.git"), filepath.Join(t.TempDir(), "copy.git")
	gitRun(t, "", "init", "-q", "--bare", origin)
	gitRun(t, "", "init", "-q", "--bare", place)
	gitRun(t, dir, "remote", "add", "origin", origin)
	a := newAPI(t, dir)
	if e := want[apiError](t, a.do("POST", "/api/sync", map[string]any{"scope": "copies", "dry_run": true}), 400); e.Field != "scope" {
		t.Errorf("with more = %+v", e)
	}
	if e := want[apiError](t, a.do("POST", "/api/copies/make", map[string]any{"host": "forge.example.org"}), 400); e.Field != "host" {
		t.Errorf("a forge of no kind = %+v", e)
	}
	want[copiesRes](t, a.do("POST", "/api/copies", map[string]any{"address": place}), 200)
	if run := want[Run](t, a.do("POST", "/api/sync", map[string]any{"scope": "copies"}), 202); run.Checking {
		t.Errorf("it asks first: %+v", run)
	}
	var st syncRes
	for end := time.Now().Add(30 * time.Second); st.Run == nil || st.Run.State == "running"; time.Sleep(20 * time.Millisecond) {
		if st = want[syncRes](t, a.do("GET", "/api/sync", nil), 200); time.Now().After(end) {
			t.Fatal("it does not end")
		}
	}
	if st.Run.State != "done" || len(st.Run.Steps) != 2 || !strings.Contains(st.Run.Steps[1].Line, "the board") {
		t.Errorf("the run = %+v", st.Run)
	}
	if c := want[copiesRes](t, a.do("GET", "/api/copies", nil), 200); len(c.Copies) != 1 || c.Copies[0].SentAt.IsZero() {
		t.Errorf("the copies = %+v", c)
	}
	if refs := gitRun(t, origin, "for-each-ref"); refs != "" {
		t.Errorf("origin got %s", refs)
	}
	if refs := gitRun(t, place, "for-each-ref"); !strings.Contains(refs, "refs/board/issue/") {
		t.Errorf("the copy has %s", refs)
	}
}

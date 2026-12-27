package httpapi

import (
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guilbep/git-board/home"
)

// A worktree that an issue's branch is in shows with that issue, to who is
// at this computer alone; and a page opens no folder but one of those.
func TestWorktrees(t *testing.T) {
	t.Parallel()
	dir, ids := newBoard(t)
	id := string(ids[0])
	branch, tree := id[:7]+"-draw-it", filepath.Join(t.TempDir(), "draw")
	for _, args := range [][]string{
		{"-c", "user.name=Ana", "-c", "user.email=ana@example.org", "commit", "-q", "--allow-empty", "-m", "Start"},
		{"worktree", "add", "-q", "-b", branch, tree},
	} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	a, page := newAPI(t, dir), []string{"Origin", ""}
	page[1] = a.srv.URL
	got := want[worktreesRes](t, a.do("GET", "/api/worktrees", nil), 200)
	real, _ := filepath.EvalSymlinks(tree)
	if len(got.Worktrees) != 1 || got.Worktrees[0].ID != id || got.Worktrees[0].Branch != branch || got.Worktrees[0].Dir != real || got.Programs == nil {
		t.Errorf("the worktrees: %+v", got)
	}
	if t2 := want[home.Tree](t, a.do("POST", "/api/worktrees", map[string]any{"branch": "other"}, page...), 200); t2.Command[0] != "git" || t2.Dir == "" {
		t.Errorf("a new one: %+v", t2)
	}
	want[map[string]any](t, a.do("POST", "/api/worktrees", map[string]any{"branch": branch}, page...), 400)
	want[map[string]any](t, a.do("POST", "/api/worktrees/open", map[string]any{"dir": t.TempDir(), "with": "editor"}, page...), 400)

	from := func(method, path string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(`{}`))
		r.RemoteAddr, r.Host = "192.0.2.1:1234", "127.0.0.1:8080"
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		a.s.Handler().ServeHTTP(w, r)
		return w
	}
	if w := from("GET", "/api/worktrees"); w.Code != http.StatusOK || strings.Contains(w.Body.String(), branch) || strings.Contains(w.Body.String(), "programs") {
		t.Errorf("from elsewhere: %d %s", w.Code, w.Body)
	}
	if w := from("GET", "/api/looks"); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"here":false`) || strings.Contains(w.Body.String(), "theme.toml") {
		t.Errorf("the look, from elsewhere: %d %s", w.Code, w.Body)
	}
	if l := want[looksRes](t, a.do("PUT", "/api/looks", map[string]any{"look": "fir"}, page...), 200); !l.Here || l.Look != "fir" {
		t.Errorf("the look: %+v", l)
	}
	want[map[string]any](t, a.do("PUT", "/api/looks", map[string]any{"look": "url(x)"}, page...), 400)
	for _, path := range []string{"/api/worktrees", "/api/worktrees/open", "/api/looks"} {
		method := "POST"
		if path == "/api/looks" {
			method = "PUT"
		}
		if w := from(method, path); w.Code != http.StatusForbidden {
			t.Errorf("%s from elsewhere: %d %s", path, w.Code, w.Body)
		}
	}
}

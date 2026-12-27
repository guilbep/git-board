package httpapi

import (
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

// Behind a proxy that names who logged in, each login writes as the person
// that it chose, and is asked first. A server started again still knows. A
// request without a login, or with two, is refused.
func TestLoginHeader(t *testing.T) {
	t.Parallel()
	dir, _ := newBoard(t)
	serve := func() *Server {
		s, err := New(ctx, Options{Dir: dir, Version: "test", Exposed: []string{"board.example.com"}, Proxied: true, LoginHeader: "X-Forwarded-User"})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = s.Close() })
		return s
	}
	s := serve()
	do := func(method, path, body string, logins ...string) (int, map[string]any) {
		t.Helper()
		r := httptest.NewRequest(method, "http://board.example.com"+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "https://board.example.com")
		for _, l := range logins {
			r.Header.Add("X-Forwarded-User", l)
		}
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	for _, logins := range [][]string{nil, {""}, {"ana", "bob"}} {
		for _, path := range []string{"/api/board", "/api/events"} {
			if got, out := do("GET", path, "", logins...); got != 403 || out["code"] != "no-login" {
				t.Errorf("%s with the logins %q: %d, %v", path, logins, got, out)
			}
		}
	}
	const issue = `{"title":"From a login"}`
	if got, out := do("POST", "/api/issues", issue, "ana"); got != 409 || out["code"] != "no-identity" {
		t.Errorf("a login that chose nobody writes: %d, %v", got, out)
	}
	author := func(login string) string {
		t.Helper()
		_, made := do("POST", "/api/issues", issue, login)
		id, _ := made["id"].(string)
		_, th := do("GET", "/api/issues/"+id, "", login)
		who, _ := th["author"].(map[string]any)
		name, _ := who["name"].(string)
		return name
	}
	for login, name := range map[string]string{"ana": "Ana", "bob": "Bob"} {
		if got, out := do("PUT", "/api/me", `{"name":"`+name+`","email":"`+login+`@example.com"}`, login); got != 200 {
			t.Fatalf("%s: %d, %v", login, got, out)
		}
	}
	for range 2 {
		for login, name := range map[string]string{"ana": "Ana", "bob": "Bob"} {
			if got := author(login); got != name {
				t.Errorf("%s writes as %q", login, got)
			}
			if _, out := do("GET", "/api/me", "", login); out["me"].(map[string]any)["name"] != name {
				t.Errorf("%s is %v", login, out)
			}
		}
		s = serve() // again, from its file
	}
	h := s.boards.get()
	defer s.boards.release(h)
	if h.b.Issues.Me != "" && strings.Contains(read(t, filepath.Join(dir, ".git", "config")), "Ana") {
		t.Error("a login changed who the clone writes as")
	}
	if !sameBoard(h.b, h.b.As("x", nil)) {
		t.Error("a sync's yes, on the same board, is refused")
	}
}

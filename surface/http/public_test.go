package httpapi

import (
	"net/http/httptest"
	"strings"
	"testing"
)

// Behind a proxy on this machine the board answers at its public name, and
// its page writes. Nobody there is this machine, with the headers of a proxy
// or without: no code runs, and no route of this machine's answers.
func TestPublicURL(t *testing.T) {
	t.Parallel()
	dir, _ := newBoard(t)
	name, err := publicHost("https://Board.example.com/")
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(ctx, Options{Dir: dir, Version: "test", Exposed: []string{name}, Proxied: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	h := s.Handler()
	do := func(method, path, body, host, origin string) (int, string) {
		r := httptest.NewRequest(method, "http://"+host+path, strings.NewReader(body))
		r.RemoteAddr = "127.0.0.1:5000"
		r.Header.Set("Content-Type", "application/json")
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	const at, own = "board.example.com", "https://board.example.com"
	views := `{"set":{"views.mine.sort":"updated"}}`
	for _, c := range []struct {
		what, method, path, body, host, origin string
		want                                   int
	}{
		{"read", "GET", "/api/config", "", at, "", 200},
		{"written by its page", "PATCH", "/api/config", views, at, own, 200},
		{"written by another's page", "PATCH", "/api/config", views, at, "https://evil.example", 403},
		{"at another name", "GET", "/api/config", "", "evil.example", "", 403},
		{"a command set", "PATCH", "/api/config", `{"set":{"cycle.checks.unit.run":["id"]}}`, at, own, 403},
		{"the store changed", "PUT", "/api/datastore", `{}`, at, own, 403},
		{"a remote added", "POST", "/api/remotes/x", `{}`, at, own, 403},
		{"the store changed, as localhost", "PUT", "/api/datastore", `{}`, "localhost", "http://localhost", 403},
	} {
		if got, body := do(c.method, c.path, c.body, c.host, c.origin); got != c.want {
			t.Errorf("%s: %d, want %d: %s", c.what, got, c.want, body)
		}
	}
	for _, bad := range []string{"http://board.example.com", "board.example.com", "https://", "https://a.example/board", "https://u:p@a.example", "https://a.example?x"} {
		if _, err := publicHost(bad); err == nil {
			t.Errorf("%s was taken", bad)
		}
	}
}

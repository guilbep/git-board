package app

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A token is kept once its host said whose it is, and home then finds it.
// It sets the environment: serial.
func TestHostLogin(t *testing.T) {
	dir := t.TempDir()
	store, conf := filepath.Join(dir, "store"), filepath.Join(dir, "gitconfig")
	if err := os.WriteFile(conf, []byte("[credential]\n\thelper = store --file="+filepath.ToSlash(store)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", conf)
	for _, name := range []string{"GITLAB_TOKEN", "GITHUB_TOKEN", "FORGEJO_TOKEN"} {
		t.Setenv(name, "")
	}
	for _, kind := range []string{"github", "gitlab", "forgejo"} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if !strings.Contains(r.Header.Get("Authorization")+r.Header.Get("Private-Token"), "good") {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(`{"id":7,"login":"ana","username":"ana"}`))
		}))
		defer srv.Close()
		host := strings.TrimPrefix(srv.URL, "http://")
		if l := LoginAt(t.Context(), host, kind); l.Login != "" || l.Problem != "" {
			t.Errorf("%s, before: %+v", kind, l)
		}
		if _, err := KeepToken(t.Context(), host, kind, "bad"); err == nil || !strings.Contains(err.Error(), "refuses this token") {
			t.Errorf("%s, a bad token: %v", kind, err)
		}
		if kept, _ := os.ReadFile(store); strings.Contains(string(kept), "bad") {
			t.Errorf("%s: a refused token is kept", kind)
		}
		if login, err := KeepToken(t.Context(), host, kind, " good\n"); login != "ana" || err != nil {
			t.Errorf("%s: %q, %v", kind, login, err)
		}
		if l := LoginAt(t.Context(), host, kind); l.Login != "ana" || l.Source != "git's credential helper" {
			t.Errorf("%s, after: %+v", kind, l)
		}
	}
	if _, err := KeepToken(t.Context(), "github.com", "github", "a\npassword=b"); err == nil {
		t.Error("a token of two lines")
	}
}

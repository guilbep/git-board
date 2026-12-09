package github

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// tokenWorld is a fake credential helper that answers helper ("" for
// none), a fake gh on PATH that answers gh for github.com (absent for
// ""), and a /user that refuses a token that starts with "stale". Each world has its own
// gh path and API, so the process's caches start empty for it.
type tokenWorld struct {
	api   string
	asked *atomic.Int32 // /user requests
	dir   string        // gh's folder: its calls and env
}

func newTokenWorld(t *testing.T, helper, gh string) tokenWorld {
	t.Helper()
	dir := t.TempDir()
	h := filepath.Join(dir, "helper")
	script := "#!/bin/sh\nwhile read l; do [ -z \"$l\" ] && break; done\n"
	if helper != "" {
		script += "[ \"$1\" = get ] && echo password=" + helper + "\n"
	}
	if err := os.WriteFile(h, []byte(script+"exit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{"GIT_CONFIG_COUNT": "2",
		"GIT_CONFIG_KEY_0": "credential.helper", "GIT_CONFIG_VALUE_0": "",
		"GIT_CONFIG_KEY_1": "credential.helper", "GIT_CONFIG_VALUE_1": h} {
		t.Setenv(k, v)
	}
	bin := filepath.Join(dir, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(git, filepath.Join(bin, "git")); err != nil {
		t.Fatal(err)
	}
	// PATH: the bin folder, then the rest of PATH with no gh in it
	path := []string{bin}
	for _, d := range filepath.SplitList(os.Getenv("PATH")) {
		if _, err := os.Stat(filepath.Join(d, "gh")); err != nil {
			path = append(path, d)
		}
	}
	if gh != "" {
		fake := "#!/bin/sh\nexport -p > \"${0%/*}/env\"\necho \"$@\" >> \"${0%/*}/calls\"\n" +
			"[ \"$*\" = \"auth token --hostname github.com\" ] && echo " + gh + " && exit 0\nexit 1\n"
		if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(fake), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", strings.Join(path, string(os.PathListSeparator)))
	w := tokenWorld{asked: new(atomic.Int32), dir: bin}
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		w.asked.Add(1)
		if r.URL.Path != "/user" || strings.HasPrefix(r.Header.Get("Authorization"), "Bearer stale") {
			http.Error(rw, `{"message":"Bad credentials"}`, http.StatusUnauthorized)
			return
		}
		if r.Header.Get("Authorization") == "Bearer flaky" {
			http.Error(rw, "", http.StatusBadGateway)
			return
		}
		rw.Write([]byte(`{"login":"ann","id":1}`))
	}))
	t.Cleanup(srv.Close)
	w.api = srv.URL
	return w
}

// calls is how many times gh was started.
func (w tokenWorld) calls() int {
	b, _ := os.ReadFile(filepath.Join(w.dir, "calls"))
	return strings.Count(string(b), "\n")
}

// TestTokenFromGh: the first token GitHub accepts among the environment,
// git's credential helper and gh's login, each refusal asked once, and
// none asked with one token only. It sets environment variables, so it stays serial.
func TestTokenFromGh(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	for _, c := range []struct {
		name, env, helper, gh, want, source string
		requests                            int32
	}{
		{"env alone", "from-env", "", "", "from-env", "", 0},
		{"env wins", "from-env", "fresh", "from-gh", "from-env", "", 1},
		// a refused token never hides a working one (ea8f70e)
		{"env refused, helper", "stale-env", "fresh", "", "fresh", FromHelper + " (GITHUB_TOKEN is refused)", 1},
		{"env refused, gh", "stale-env", "", "from-gh", "from-gh", FromGh + " (GITHUB_TOKEN is refused)", 1},
		{"env and helper refused, gh", "stale-env", "stale", "from-gh", "from-gh", FromGhOverA + " (GITHUB_TOKEN is refused)", 2},
		{"env refused, alone", "stale-env", "", "", "stale-env", "", 0},
		{"helper alone", "", "fresh", "", "fresh", FromHelper, 0},
		{"helper empty, gh", "", "", "from-gh", "from-gh", FromGh, 0},
		{"helper refused, gh", "", "stale", "from-gh", "from-gh", FromGhOverA, 1},
		{"helper taken, gh another", "", "fresh", "from-gh", "fresh", FromHelper, 1},
		{"helper and gh the same", "", "fresh", "fresh", "fresh", FromHelper, 0},
		{"helper refused, no gh", "", "stale", "", "stale", FromHelper, 0},
		// a 5xx is no refusal, and isn't kept: asked again
		{"helper unchecked, gh another", "", "flaky", "from-gh", "flaky", FromHelper, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newTokenWorld(t, c.helper, c.gh)
			t.Setenv("GITHUB_TOKEN", c.env)
			for _, k := range []string{"GH_TOKEN", "GH_ENTERPRISE_TOKEN", "GITHUB_ENTERPRISE_TOKEN"} {
				t.Setenv(k, "narrow-"+k)
			}
			for range 2 {
				got, err := lookupAt(t.Context(), w.api, "github.com", "ann")
				if got != c.want || err != nil {
					t.Fatalf("lookup = %q, %v; want %q", got, err, c.want)
				}
			}
			if got := Source("github.com", "ann"); got != c.source {
				t.Errorf("Source = %q, want %q", got, c.source)
			}
			if n := w.asked.Load(); n != c.requests {
				t.Errorf("%d requests to /user, want %d", n, c.requests)
			}
			if n := w.calls(); c.gh != "" && n != 1 {
				t.Errorf("gh started %d times, want once", n)
			}
			if c.gh == "" {
				return
			}
			env, err := os.ReadFile(filepath.Join(w.dir, "env"))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(env), "GH_PROMPT_DISABLED") {
				t.Fatalf("gh's environment unrecorded: %q", env)
			}
			for _, k := range []string{"GH_TOKEN", "GITHUB_TOKEN", "GH_ENTERPRISE_TOKEN", "GITHUB_ENTERPRISE_TOKEN"} {
				if strings.Contains(string(env), " "+k+"=") || strings.Contains(string(env), "\n"+k+"=") {
					t.Errorf("gh ran with %s set", k)
				}
			}
		})
	}
}

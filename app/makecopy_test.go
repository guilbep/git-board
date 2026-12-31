package app

import (
	"encoding/json"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/guilbep/git-board/forge"
)

// makes is a forge where ana can make repositories, with its git.
type makes struct {
	host, dir string
	wrote     []string
	bodies    []map[string]any
}

func newMakes(t *testing.T) *makes {
	t.Helper()
	out, err := exec.Command("git", "--exec-path").Output()
	if err != nil {
		t.Fatal(err)
	}
	backend := filepath.Join(strings.TrimSpace(string(out)), "git-http-backend")
	f := &makes{dir: t.TempDir()}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, basic, _ := r.BasicAuth()
		if !strings.Contains(r.Header.Get("Authorization")+r.Header.Get("Private-Token")+basic, "good") {
			w.Header().Set("WWW-Authenticate", "Basic")
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if strings.Contains(r.URL.Path, ".git/") {
			(&cgi.Handler{Path: backend, Env: []string{"GIT_PROJECT_ROOT=" + f.dir, "GIT_HTTP_EXPORT_ALL=1", "REMOTE_USER=ana"}, InheritEnv: []string{"PATH", "HOME"}}).ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		answer := func(name string) {
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 1, "full_name": "ana/" + name, "path_with_namespace": "ana/" + name})
		}
		switch p := r.URL.Path; {
		case strings.HasSuffix(p, "/user"):
			_, _ = w.Write([]byte(`{"id":7,"login":"ana","username":"ana"}`))
		case r.Method == http.MethodGet:
			name := p[strings.LastIndexByte(p, '/')+1:]
			if _, err := os.Stat(filepath.Join(f.dir, "ana", name+".git")); err != nil {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			answer(name)
		default:
			var in map[string]any
			_ = json.NewDecoder(r.Body).Decode(&in)
			f.wrote, f.bodies = append(f.wrote, r.Method+" "+p), append(f.bodies, in)
			name, _ := in["name"].(string)
			if r.Method != http.MethodPost {
				return
			}
			bare := filepath.Join(f.dir, "ana", name+".git")
			if out, err := exec.Command("git", "init", "-q", "--bare", bare).CombinedOutput(); err != nil {
				t.Errorf("%v: %s", err, out)
			}
			answer(name)
		}
	}))
	t.Cleanup(srv.Close)
	f.host = strings.TrimPrefix(srv.URL, "http://")
	return f
}

// One step makes a private repository on each kind of forge, and fills it.
// It sets the environment: serial.
func TestMakeCopy(t *testing.T) {
	conf := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(conf, []byte("[credential]\n\thelper = \"!f() { echo username=ana; echo password=good; }; f\"\n[user]\n\tname = ana\n\temail = ana@example.com\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", conf)
	t.Setenv("GIT_ALLOW_PROTOCOL", "http:file")
	for _, name := range []string{"GITLAB_TOKEN", "GITHUB_TOKEN", "FORGEJO_TOKEN"} {
		t.Setenv(name, "")
	}
	seed, origin := t.TempDir(), emptyBare(t, "maps.git")
	gitT(t, seed, "init", "-q", "-b", "main")
	commitFile(t, seed, "main.go", "package main\n")
	gitT(t, seed, "branch", "a-first")
	gitT(t, seed, "tag", "v1.0.0")
	gitT(t, seed, "push", "-q", origin, "main", "a-first", "v1.0.0")
	for kind, second := range map[string]string{"github": "PUT /api/v3/repos/ana/maps/actions/permissions", "gitlab": "", "forgejo": "PATCH /api/v1/repos/ana/maps"} {
		t.Run(kind, func(t *testing.T) {
			f := newMakes(t)
			b := cloned(t, origin)
			writeT(t, b, "one")
			ask := NewCopy{Host: f.host, Kind: kind}
			if _, err := b.MakeCopy(t.Context(), NewCopy{Host: f.host, Kind: kind, Public: true}); err == nil || len(f.wrote) > 0 {
				t.Errorf("a public copy of who knows what: %v, %q", err, f.wrote)
			}
			address, err := b.MakeCopy(t.Context(), ask)
			if err != nil || address != "http://"+f.host+"/ana/maps.git" {
				t.Fatalf("%q, %v", address, err)
			}
			if f.bodies[0]["private"] != true && f.bodies[0]["visibility"] != "private" {
				t.Errorf("it is not private: %v", f.bodies[0])
			}
			if want := second; want != "" && (len(f.wrote) != 2 || f.wrote[1] != want) || want == "" && f.bodies[0]["builds_access_level"] != "disabled" {
				t.Errorf("its workflows can run: %q %v", f.wrote, f.bodies)
			}
			// pressed again before it was filled: the same one is used
			n := len(f.wrote)
			if again, err := b.MakeCopy(t.Context(), ask); again != address || err != nil || len(f.wrote) != n {
				t.Errorf("again: %q, %v, %q", again, err, f.wrote)
			}
			said := ""
			far := 0
			if err := b.FillCopies(t.Context(), func(_, state, note string) { said += state + " " + note + "\n" }, func(done, total int) { far = max(far, done*100/total) }); err != nil {
				t.Fatalf("%v: %s", err, said)
			}
			if !strings.Contains(said, "done http://"+f.host+"/ana/maps.git: the board, 2 branches and 1 tag") || far != 100 {
				t.Errorf("it said %q, and got to %d%%", said, far)
			}
			refs, err := remoteRefs(t.Context(), b.Dir, address)
			if err != nil || !hasBoard(refs) || refs["refs/heads/main"] == "" || refs["refs/tags/v1.0.0"] == "" {
				t.Errorf("the copy has %v, %v", refs, err)
			}
			all, err := b.ListCopies(t.Context())
			if err != nil || len(all) != 1 || all[0].SentAt.IsZero() || all[0].Problem != "" {
				t.Errorf("the copies: %+v, %v", all, err)
			}
			// one that holds something else is left alone
			other := cloned(t, origin)
			if _, err := other.MakeCopy(t.Context(), ask); err == nil || !strings.Contains(err.Error(), "holds something") {
				t.Errorf("another's: %v", err)
			}
		})
	}
}

// The team's file gets the address too, and this clone uses it at once.
func TestTheTeamsCopySoon(t *testing.T) {
	t.Parallel()
	b := cloned(t, emptyBare(t, "origin.git"))
	place := emptyBare(t, "copy.git")
	if err := b.AddCopy(t.Context(), place, false); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := b.TeamCopy(t.Context(), place); err != nil {
			t.Fatal(err)
		}
		var err error
		if b, err = Open(t.Context(), b.Dir, Options{Who: true}); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { b.Close() })
	}
	all, err := b.ListCopies(t.Context())
	if err != nil || len(all) != 1 || !all[0].Soon || all[0].Waits || all[0].Team {
		t.Errorf("%+v, %v", all, err)
	}
}

// The name is origin's, and origin's own forge is not offered.
func TestCopyName(t *testing.T) {
	t.Parallel()
	b := cloned(t, emptyBare(t, "origin.git"))
	for origin, want := range map[string]string{"https://github.com/o/maps.git": "maps", "git@host:maps.git": "maps", "git@host:o/maps/": "maps", "": "work"} {
		if got := b.ownName(origin); got != want {
			t.Errorf("%q: %q, want %q", origin, got, want)
		}
	}
}

// git's own words of how far it is are no reason of a failure.
func TestPushWords(t *testing.T) {
	t.Parallel()
	var got []int
	w := pushWords{see: func(done, total int) { got = append(got, done, total) }}
	for _, p := range []string{"Enumerating objects: 9, done.\nWriting obj", "ects:  50% (2/4)\rWriting objects: 100% (4/4), 1 KiB | 1 MiB/s, done.\n", "remote: Resolving deltas: 100% (1/1)\nfatal: no way", " in"} {
		if _, err := w.Write([]byte(p)); err != nil {
			t.Fatal(err)
		}
	}
	w.end()
	if want := []int{2, 4, 4, 4}; !slices.Equal(got, want) || gitSaid(w.said.String(), forge.ErrRefused) != "fatal: no way in" {
		t.Errorf("%v, %q", got, w.said.String())
	}
}

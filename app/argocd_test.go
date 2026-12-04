package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guilbep/git-board/tools/ship"
)

// What Argo CD says of each overlay, read with GET alone: its sync and
// health, behind when it compared with a commit older than the overlay's
// newest, no application for an overlay none reads, and a problem said,
// never an error, with no token or no server. Serial: it sets the token's
// variable.
func TestDeployments(t *testing.T) {
	ctx := t.Context()
	// a config repository of two commits: Argo CD saw the first only
	cfg := t.TempDir()
	gitT(t, cfg, "init", "-q", "-b", "main")
	commit := func(body string) string {
		if err := os.MkdirAll(filepath.Join(cfg, "apps/app/overlays/prod"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(cfg, "apps/app/overlays/prod/kustomization.yaml"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		gitT(t, cfg, "add", "-A")
		gitT(t, cfg, "commit", "-q", "-m", body)
		return gitT(t, cfg, "rev-parse", "HEAD")
	}
	first, second := commit("a: 1\n"), commit("a: 2\n")

	seen, asked := first, 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		if r.Method != http.MethodGet || r.Header.Get("Authorization") != "Bearer tok" {
			t.Errorf("%s %s, Authorization %q: one GET with the token", r.Method, r.URL, r.Header.Get("Authorization"))
			w.WriteHeader(http.StatusForbidden)
			return
		}
		fmt.Fprintf(w, `{"items":[{"metadata":{"name":"app-prod"},"spec":{"source":{"repoURL":%q,"path":"apps/app/overlays/prod"}},
			"status":{"sync":{"status":"Synced","revision":%q},"health":{"status":"Healthy"}}}]}`, cfg, seen)
	}))
	t.Cleanup(srv.Close)

	dir := t.TempDir()
	gitT(t, dir, "init", "-q", "-b", "main")
	toml := "[release]\nenvironments = [\"prod\"]\nargocd = \"" + srv.URL + "\"\n"
	if err := os.WriteFile(filepath.Join(dir, ".git-board.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	b, err := Open(ctx, dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { b.Close() })
	envs := []ship.EnvState{{Name: "prod", Targets: []ship.TargetState{
		{Name: "k8s", Repo: cfg, Path: "apps/app/overlays/prod", Since: &ship.Change{Commit: second}},
		{Name: "openshift", Repo: cfg, Path: "apps/app/overlays/none"},
	}}}
	cache := t.TempDir()

	t.Setenv(ArgoTokenEnv, "")
	if d := b.Deployments(ctx, envs, cache); !d.Configured || !strings.Contains(d.Problem, ArgoTokenEnv) || len(d.Targets) != 0 {
		t.Errorf("no token: %+v", d)
	}
	t.Setenv(ArgoTokenEnv, "tok")
	// a server the environment doesn't name gets no token: the fake fails
	// the test on any request without it, and none reaches it
	for _, other := range []string{"", "argocd.example.org", "https://evil.example.org"} {
		t.Setenv(ArgoServerEnv, other)
		if d := b.Deployments(ctx, envs, cache); !strings.Contains(d.Problem, "isn't sent") || len(d.Targets) != 0 || asked != 0 {
			t.Errorf("ARGOCD_SERVER=%q: %+v, %d requests", other, d, asked)
		}
	}
	t.Setenv(ArgoServerEnv, strings.TrimPrefix(srv.URL, "http://"))
	d := b.Deployments(ctx, envs, cache)
	want := []Deployment{
		{Env: "prod", Target: "k8s", App: "app-prod", Sync: "Synced", Health: "Healthy", Behind: true},
		{Env: "prod", Target: "openshift"},
	}
	if d.Problem != "" || len(d.Targets) != 2 || d.Targets[0] != want[0] || d.Targets[1] != want[1] {
		t.Errorf("Argo CD saw the first commit: %+v", d)
	}
	seen = second
	if d := b.Deployments(ctx, envs, cache); len(d.Targets) != 2 || d.Targets[0].Behind {
		t.Errorf("Argo CD saw the newest commit: %+v", d)
	}
	srv.Close()
	if d := b.Deployments(ctx, envs, cache); !strings.HasPrefix(d.Problem, "Argo CD not reached") || len(d.Targets) != 0 {
		t.Errorf("no server: %+v", d)
	}
}

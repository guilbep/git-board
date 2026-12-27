package home

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// A look writes nothing on the forge. A yes forks once, and the code comes
// with the first repository as upstream.
func TestFork(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"github", "gitlab"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			f := newLab(t, kind)
			f.add("lab/app", nil)
			root := t.TempDir()
			h := homeAt(t, root)
			f.addTo(h)
			f.rowsOf(h)
			writes := func() (n int) {
				f.mu.Lock()
				defer f.mu.Unlock()
				for _, a := range f.asked {
					if strings.HasPrefix(a, "POST ") && !strings.Contains(a, "git-upload-pack") {
						n++
					}
				}
				return n
			}
			name := f.host + "/lab/app"
			would, err := h.Fork(t.Context(), name, false)
			if err != nil || would.From != name || would.To != f.host+"/ana/app" || writes() != 0 {
				t.Fatalf("%+v, %v, %d writes", would, err, writes())
			}
			did, err := h.Fork(t.Context(), name, true)
			if err != nil || writes() != 1 {
				t.Fatalf("%v, %d writes", err, writes())
			}
			if real, _ := filepath.EvalSymlinks(root); did.Dir != filepath.Join(real, f.host, "ana", "app") {
				t.Error(did.Dir)
			}
			config, err := os.ReadFile(filepath.Join(did.Dir, ".git", "config"))
			if err != nil {
				t.Fatal(err)
			}
			for remote, path := range map[string]string{"origin": "ana/app", "upstream": "lab/app"} {
				if got := ownConfig(filepath.Join(did.Dir, ".git"), `[remote "`+remote+`"]`, "url"); got != f.url(path) {
					t.Errorf("%s is %s", remote, got)
				}
			}
			if strings.Contains(string(config), "secret") {
				t.Error("the login is in the clone's settings")
			}
			f.rowsOf(h)
			if !slices.ContainsFunc(h.Now().Repositories, func(r Repository) bool { return r.Path == f.host+"/ana/app" }) {
				t.Error("the fork is not in the list")
			}
		})
	}
}

package httpapi

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guilbep/git-board/app"
)

// Settings › Keys: a key is added, ends, and goes, with the setting; and what
// another machine writes is never signed with this one's key.
func TestKeys(t *testing.T) {
	t.Parallel()
	dir, ids := newBoard(t)
	id := string(ids[0])
	key := filepath.Join(t.TempDir(), "key")
	if out, err := exec.CommandContext(t.Context(), "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "", "-f", key).CombinedOutput(); err != nil {
		t.Skipf("%v %s", err, out)
	}
	gitRun(t, dir, "config", "user.signingkey", key)
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", "start")
	a := newAPI(t, dir)
	own := []string{"Origin", a.srv.URL}

	k := want[app.Keys](t, a.do("GET", "/api/keys", nil), 200)
	if k.Yours == nil || k.Signs != "all" || len(k.Keys) != 0 || k.Hosted {
		t.Fatalf("before: %+v", k)
	}
	k = want[app.Keys](t, a.do("POST", "/api/keys", map[string]any{"name": "", "key": ""}, own...), 200)
	if len(k.Keys) != 1 || !k.Keys[0].Yours || k.Keys[0].OnBase || !k.NotOnBase {
		t.Fatalf("added: %+v", k)
	}
	want[apiError](t, a.do("POST", "/api/keys", map[string]any{"name": "eve", "key": "no key"}, own...), 400)
	want[apiError](t, a.do("PATCH", "/api/keys", map[string]any{"signs": "some"}, own...), 400)
	k = want[app.Keys](t, a.do("PATCH", "/api/keys", map[string]any{"signs": "decisions", "required": true}, own...), 200)
	if k.Signs != "decisions" || !k.RequiredHere || k.Required {
		t.Errorf("the settings: %+v", k)
	}
	want[app.Keys](t, a.do("PATCH", "/api/keys", map[string]any{"signs": "all", "required": false}, own...), 200)

	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "-c", "commit.gpgsign=false", "commit", "-q", "-m", "keys")
	seal := func(a *api) string {
		t.Helper()
		if r := a.do("POST", "/api/issues/"+id+"/comments", map[string]any{"body": "hello"}, "Origin", a.srv.URL); r.StatusCode >= 300 {
			t.Fatalf("a comment: %d", r.StatusCode)
		}
		th := want[struct {
			Events []struct{ Seal *struct{ State string } }
		}](t, a.do("GET", "/api/issues/"+id, nil), 200)
		if s := th.Events[len(th.Events)-1].Seal; s != nil {
			return s.State
		}
		return ""
	}
	if s := seal(a); s != "good" {
		t.Errorf("a comment from this computer: %q", s)
	}
	exposed := newExposedAPI(t, dir)
	if s := seal(exposed); s != "none" {
		t.Errorf("a comment on a server that others reach: %q", s)
	}
	if k := want[app.Keys](t, exposed.do("GET", "/api/keys", nil), 200); !k.Hosted || k.Yours != nil {
		t.Errorf("the page there: %+v", k)
	}

	k = want[app.Keys](t, a.do("PATCH", "/api/keys", map[string]any{"key": k.Keys[0].Key, "until": "2030-01-01"}, own...), 200)
	if len(k.Keys) != 1 || k.Keys[0].Before != "2030-01-01" {
		t.Errorf("ended: %+v", k.Keys)
	}
	if k = want[app.Keys](t, a.do("DELETE", "/api/keys?key="+strings.NewReplacer("+", "%2B", "/", "%2F").Replace(k.Keys[0].Key), map[string]any{}, own...), 200); len(k.Keys) != 0 {
		t.Errorf("removed: %+v", k.Keys)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, ".allowed_signers")); strings.Contains(string(data), "ssh-") {
		t.Errorf("the file: %s", data)
	}
}

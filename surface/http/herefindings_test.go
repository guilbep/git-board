package httpapi

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// far answers a request from another machine (serve --addr).
func (a *api) far(method, path, body string) (code int, etag, answer string) {
	a.t.Helper()
	r := httptest.NewRequest(method, "http://localhost"+path, strings.NewReader(body)).WithContext(ctx)
	r.RemoteAddr = "192.0.2.7:4711"
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	a.s.Handler().ServeHTTP(w, r)
	return w.Code, w.Header().Get("ETag"), w.Body.String()
}

// secureBoard is newBoard with the security step listed.
func secureBoard(t *testing.T) (dir, issue string) {
	t.Helper()
	dir, ids := newBoard(t)
	on := boardToml + "\n[experimental]\nfeatures = [\"cycle\"]\n\n[cycle]\nready = \"todo\"\nsteps = [\"code\", \"review\", \"security\"]\n"
	if err := os.WriteFile(filepath.Join(dir, ".git-board.toml"), []byte(on), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, string(ids[1])
}

// keepFinding writes a high finding in the clone, as another program does.
func keepFinding(t *testing.T, dir, issue, text string) (id string) {
	t.Helper()
	id = "0123456789abcdef0123456789abcdef01234567:0"
	data, _ := json.Marshal([]map[string]any{{"id": id, "author": "a1", "time": time.Now(), "body": text, "meta": map[string]string{"security:severity": "high"}}})
	folder := filepath.Join(dir, ".git", "board", "security")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, issue+".json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	return id
}

// A finding that is only in this clone shows to this machine's requests; a
// request from another machine sees none, in no answer, error, count or
// ETag, and its merge is refused with no more than the step's name.
func TestFindingsOfThisClone(t *testing.T) {
	t.Parallel()
	const secret = "sEcReT-text"
	dir, id := secureBoard(t)
	a := newAPI(t, dir)
	paths := []string{"/api/issues/" + id + "/cycle", "/api/cycle?who=team", "/api/state", "/api/issues/" + id}
	type answer struct{ etag, body string }
	before := map[string]answer{}
	for _, p := range paths {
		code, etag, body := a.far("GET", p, "")
		if code != 200 {
			t.Fatalf("%s: %d %s", p, code, body)
		}
		before[p] = answer{etag, body}
	}
	farWork := before["/api/cycle?who=team"]
	near := a.do("GET", "/api/cycle?who=team", nil).Header.Get("ETag")
	find := keepFinding(t, dir, id, secret)

	type cycle struct {
		SecurityLeft string `json:"security_left"`
		Evidence     struct {
			Security struct {
				Findings []struct {
					ID, Text string
					OnlyHere bool `json:"only_here"`
				}
			}
		}
	}
	c := want[cycle](t, a.do("GET", "/api/issues/"+id+"/cycle", nil), 200)
	if fs := c.Evidence.Security.Findings; len(fs) != 1 || fs[0].Text != secret || !fs[0].OnlyHere || fs[0].ID != find {
		t.Fatalf("on this machine: %+v", c)
	}
	if now := a.do("GET", "/api/cycle?who=team", nil, "If-None-Match", near); now.StatusCode != 200 || now.Header.Get("ETag") == near {
		t.Errorf("the Work page here answers %d from before the finding", now.StatusCode)
	}
	if st := want[struct {
		Findings []struct{ Findings int } `json:"findings_here"`
	}](t, a.do("GET", "/api/state", nil), 200); len(st.Findings) != 1 || st.Findings[0].Findings != 1 {
		t.Errorf("the state here: %+v", st)
	}

	for _, p := range paths {
		if _, etag, body := a.far("GET", p, ""); etag != before[p].etag || body != before[p].body {
			t.Errorf("%s from another machine changed:\n%s\n%s", p, before[p].body, body)
		}
	}
	if farWork.etag == near || farWork.etag == "" {
		t.Errorf("one ETag for two answers: %q", near)
	}
	for _, tc := range []struct{ action, body, want string }{
		{"merge", `{"number": 1, "sha": "abc"}`, "the merge waits for the security step"},
		{"settle-finding", `{"state": "fixed", "comment": "` + find + `"}`, "no security finding"},
	} {
		code, _, body := a.far("POST", "/api/issues/"+id+"/cycle/"+tc.action, tc.body)
		if code < 400 || !strings.Contains(body, tc.want) || strings.Contains(body, secret) || strings.Contains(body, "high") {
			t.Errorf("%s from another machine: %d %s", tc.action, code, body)
		}
	}
	if strings.Contains(a.logs(), secret) {
		t.Error("the log has the finding")
	}
}

// The watcher tells this machine's pages that an issue's cycle moved when
// the clone's entries do, by the issue's id alone, and no page elsewhere.
func TestFindingsOfThisCloneAreTold(t *testing.T) {
	t.Parallel()
	dir, id := secureBoard(t)
	a := newAPI(t, dir)
	here, stop := a.s.events.subscribe(true)
	defer stop()
	far, stopFar := a.s.events.subscribe(false)
	defer stopFar()
	a.s.findings(ctx, false)
	a.s.findings(ctx, true)
	keepFinding(t, dir, id, "sEcReT")
	a.s.findings(ctx, true)
	a.s.findings(ctx, true)
	if err := os.Remove(filepath.Join(dir, ".git", "board", "security", id+".json")); err != nil {
		t.Fatal(err)
	}
	a.s.findings(ctx, true)
	for range 2 {
		select {
		case e := <-here:
			if string(e) != `{"kind":"cycle","id":"`+id+`"}` {
				t.Errorf("told %s", e)
			}
		default:
			t.Error("not told")
		}
	}
	select {
	case e := <-here:
		t.Errorf("told once more: %s", e)
	case e := <-far:
		t.Errorf("another machine is told %s", e)
	default:
	}
}

package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/forge"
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
		{"settle-finding", `{"state": "fixed", "comment": "` + find + `"}`, "Do not post it as a comment"},
		{"import-findings", `{"scan": "` + secret + `"}`, "Do not post it as a comment"},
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
	here, stop := a.s.events.subscribe(audience{here: true})
	defer stop()
	far, stopFar := a.s.events.subscribe(audience{})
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

// A proxy on this machine says that it hands over someone else's request:
// that one comes from another machine.
func TestAForwardedRequestIsFromElsewhere(t *testing.T) {
	t.Parallel()
	const secret = "sEcReT-text"
	dir, id := secureBoard(t)
	a := newAPI(t, dir)
	keepFinding(t, dir, id, secret)
	body := func(header ...string) string {
		t.Helper()
		data, err := io.ReadAll(a.do("GET", "/api/issues/"+id+"/cycle", nil, header...).Body)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	if !strings.Contains(body(), secret) {
		t.Fatal("this machine does not see its own finding")
	}
	for _, h := range []string{"Forwarded", "X-Forwarded-For", "X-Real-IP"} {
		if s := body(h, "192.0.2.7"); strings.Contains(s, secret) || !strings.Contains(s, `"step"`) {
			t.Errorf("%s: %s", h, s)
		}
	}
}

// A finding, its answer and a look recorded on the page are in no answer
// but the cycle's of this machine: no list, search, inbox, change, export
// or run's summary, no log at its most verbose, no event, no write to the
// forge. A plain comment's word is found where it should be.
func TestNoFindingLeavesTheServer(t *testing.T) {
	// TestFindingsOfThisClone is the quick one, in make ci
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	const secret, plain = "zqsecretqz", "zqplainqz"
	old, f, ids := sendingAPI(t)
	f.SetVisibility(forge.Public)
	toml, err := os.ReadFile(filepath.Join(old.dir, ".git-board.toml"))
	if err != nil {
		t.Fatal(err)
	}
	on := string(toml) + "\n[experimental]\nfeatures = [\"cycle\"]\n\n[cycle]\nsteps = [\"code\", \"review\", \"security\"]\n"
	if err := os.WriteFile(filepath.Join(old.dir, ".git-board.toml"), []byte(on), 0o644); err != nil {
		t.Fatal(err)
	}
	a, id := newAPI(t, old.dir), string(ids[1])
	watch, stop := context.WithCancel(ctx)
	defer stop()
	go a.s.Watch(watch, 10*time.Millisecond)
	events, unsubscribe := a.s.events.subscribe(audience{here: true})
	defer unsubscribe()
	far, unsubscribeFar := a.s.events.subscribe(audience{})
	defer unsubscribeFar()
	text := func(path string) string {
		t.Helper()
		res := a.do("GET", path, nil)
		body, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		return string(body)
	}
	var snap struct{ Cursor string }
	if err := json.Unmarshal([]byte(text("/api/snapshot")), &snap); err != nil {
		t.Fatal(err)
	}

	post := func(action string, body map[string]any) (v struct {
		KeptHere *app.KeptHere `json:"kept_here"`
		Import   *app.Imported `json:"import"`
		Evidence struct {
			Security struct {
				Findings []struct{ ID, State, Why, Still string }
				Looks    []struct{ Body string }
			}
		}
	}) {
		t.Helper()
		body["body"] = secret + " " + action
		res := a.do("POST", "/api/issues/"+id+"/cycle/"+action, body)
		data, _ := io.ReadAll(res.Body)
		if res.StatusCode != 200 || json.Unmarshal(data, &v) != nil {
			t.Fatalf("%s: %d %s", action, res.StatusCode, data)
		}
		return v
	}
	v := post("security-finding", map[string]any{"severity": "high", "path": secret + ".go"})
	if v.KeptHere == nil || len(v.KeptHere.Why) != 1 || len(v.Evidence.Security.Findings) != 1 {
		t.Errorf("recorded: %+v", v)
	}
	post("settle-finding", map[string]any{"comment": v.Evidence.Security.Findings[0].ID, "state": "accepted"})
	v = post("security-look", map[string]any{})
	if s := v.Evidence.Security; s.Findings[0].State != "accepted" || s.Findings[0].Why != secret+" settle-finding" || len(s.Looks) != 1 {
		t.Errorf("answered and looked: %+v", s)
	}
	// refused: what was typed is not repeated in the log
	a.do("POST", "/api/issues/"+id+"/cycle/security-finding", map[string]any{"severity": "none", "body": secret})
	// a scan's, on a branch of the issue; and one that is refused
	for _, args := range [][]string{{"switch", "-q", "-C", "main"}, {"commit", "-q", "--allow-empty", "-m", "base"}, {"switch", "-q", "-c", "feat/" + id[:7] + "-x"}, {"commit", "-q", "--allow-empty", "-m", "work"}} {
		if out, err := exec.Command("git", append([]string{"-C", a.dir, "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	scan := `{"version": "2.1.0", "runs": [{"tool": {"driver": {"name": "` + secret + ` tool"}}, "results": [{"ruleId": "` + secret + `", "level": "error", "message": {"text": "` + secret + `"}, "locations": [{"physicalLocation": {"artifactLocation": {"uri": "` + secret + `.go"}}}]}]}]}`
	v = post("import-findings", map[string]any{"scan": scan, "all": true})
	if v.Import == nil || v.Import.New != 1 || len(v.Evidence.Security.Findings) != 2 {
		t.Errorf("imported: %+v", v.Import)
	}
	post("settle-finding", map[string]any{"comment": v.Evidence.Security.Findings[1].ID, "state": "fixed", "agent": "coder"})
	if v = post("import-findings", map[string]any{"scan": scan, "all": true}); v.Evidence.Security.Findings[1].Still == "" {
		t.Errorf("still reported: %+v", v.Import)
	}
	if res := a.do("POST", "/api/issues/"+id+"/cycle/import-findings", map[string]any{"scan": `{"version": "` + secret + `"}`}); res.StatusCode != 400 {
		t.Errorf("a scan that does not read: %d", res.StatusCode)
	}
	a.comment(t, ids[1], plain)
	// and someone else's, who writes on this machine too: what an inbox tells
	b, err := app.Open(ctx, a.dir, app.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	bob, err := b.People.New(ctx, "Bob", "bob@example.com")
	if err != nil {
		t.Fatal(err)
	}
	b.Issues.Me = bob.ID
	if _, err := b.Act(ctx, app.CycleAct{Name: id, Action: "security-finding", Severity: "low", Body: secret + " of Bob"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := b.Issues.Comment(ctx, id, plain+" of Bob"); err != nil {
		t.Fatal(err)
	}

	r := ran(t, a, map[string]any{"scope": "forges"})
	if s := string(r.Sending); r.State != "asks" || strings.Contains(s, secret) || !strings.Contains(s, plain) {
		t.Errorf("the summary: %s %s", r.State, s)
	}
	if r := ran(t, a, map[string]any{"scope": "forges", "yes": true}); r.State != "done" {
		t.Errorf("the run: %s %s", r.State, r.Error)
	}
	if w := fmt.Sprintf("%+v %+v", f.Writes(), f.All()); strings.Contains(w, secret) || !strings.Contains(w, plain) {
		t.Errorf("the forge: %s", w)
	}

	// each with a word its answer must have
	for path, has := range map[string]string{"/api/issues/" + id: plain, "/api/issues/" + id + "/log": id, "/api/snapshot": id, "/api/changes?since=" + snap.Cursor: id,
		"/api/labels": "bug", "/api/inbox": `"news":["1 comment"]`, "/api/state": `"findings_here":[{"issue":"` + id + `"`, "/api/sync": `"state":"done"`, "/api/cycle?who=team": id,
		"/api/insights": "{", "/api/issues/" + id + "/branches": "{", "/api/people": "Bob"} {
		if body := text(path); strings.Contains(body, secret) || !strings.Contains(body, has) {
			t.Errorf("%s has the finding, or no %q: %s", path, has, body)
		}
	}
	if logs := a.logs(); strings.Contains(logs, secret) || !strings.Contains(logs, "/cycle/security-finding") {
		t.Errorf("the log: %s", logs)
	}
	if s := text("/api/issues?filter=" + secret); strings.Contains(s, id) {
		t.Errorf("a search finds the finding: %s", s)
	}
	if s := text("/api/issues?filter=" + plain); !strings.Contains(s, id) {
		t.Errorf("a search finds no comment: %s", s)
	}
	for _, path := range []string{"/cycle", ""} {
		if _, _, body := a.far("GET", "/api/issues/"+id+path, ""); strings.Contains(body, secret) || strings.Contains(body, "security.go") {
			t.Errorf("another machine gets %s", body)
		}
	}
	if s := text("/api/issues/" + id + "/cycle"); !strings.Contains(s, secret) {
		t.Errorf("the cycle lost it: %s", s)
	}
	told, wrote := false, false
	for deadline := time.After(3 * time.Second); !told || !wrote; {
		select {
		case e := <-events:
			if strings.Contains(string(e), secret) {
				t.Errorf("an event: %s", e)
			}
			told = told || string(e) == `{"kind":"cycle","id":"`+id+`"}`
			wrote = wrote || strings.HasPrefix(string(e), `{"kind":"issue","id":"`+id+`"`) // the comment's
		case <-deadline:
			t.Fatalf("no event says that the cycle moved (%v), or the issue (%v)", told, wrote)
		}
	}
	heard := false
	for len(far) > 0 {
		e := string(<-far)
		heard = heard || strings.HasPrefix(e, `{"kind":"issue"`)
		if strings.Contains(e, secret) || strings.Contains(e, `"kind":"cycle"`) {
			t.Errorf("another machine is told %s", e)
		}
	}
	if !heard {
		t.Error("another machine is told nothing at all")
	}
	for len(events) > 0 {
		if e := <-events; strings.Contains(string(e), secret) {
			t.Errorf("an event: %s", e)
		}
	}
}

// The page publishes with its own header, from this machine, and by what it
// showed; a script's request without it, another machine's and an agent's
// are refused.
func TestPublishFindingsRoute(t *testing.T) {
	t.Parallel()
	dir, id := secureBoard(t)
	a := newAPI(t, dir)
	type view struct {
		Publish []app.Publishing
	}
	v := want[view](t, a.do("POST", "/api/issues/"+id+"/cycle/security-finding", map[string]any{"severity": "high", "body": "It is open."}), 200)
	if len(v.Publish) != 1 || v.Publish[0].Warnings[0] != "This problem is not fixed yet. Publishing tells everyone." {
		t.Fatalf("what can be published: %+v", v)
	}
	path, body := "/api/issues/"+id+"/cycle/publish-findings", map[string]any{"shown": v.Publish[0].Shown}
	want[apiError](t, a.do("POST", path, body), 403)
	want[apiError](t, a.do("POST", path, body, "X-Git-Board-Client", "git-board-agents"), 403) // contrib/board-agents sends that one
	if code, _, answer := a.far("POST", path, `{"shown": "`+v.Publish[0].Shown+`"}`); code != 403 || strings.Contains(answer, "It is open") {
		t.Errorf("another machine: %d %s", code, answer)
	}
	want[apiError](t, a.do("POST", path, map[string]any{"shown": v.Publish[0].Shown, "agent": "coder"}, "X-Git-Board-Publish", "1"), 403)
	want[apiError](t, a.do("POST", path, map[string]any{}, "X-Git-Board-Publish", "1"), 400)
	want[apiError](t, a.do("POST", path, map[string]any{"shown": "x"}, "X-Git-Board-Publish", "1"), 409)
	if got := want[view](t, a.do("POST", path, body, "X-Git-Board-Publish", "1"), 200); len(got.Publish) != 0 {
		t.Errorf("after it: %+v", got)
	}
	if s := want[map[string]any](t, a.do("GET", "/api/issues/"+id, nil), 200); !strings.Contains(fmt.Sprint(s["events"]), "It is open.") {
		t.Errorf("the issue has no comment: %v", s["events"])
	}
}

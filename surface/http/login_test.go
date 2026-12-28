package httpapi

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/domain/people"
)

// lab is a GitLab with one project, lab/maps, and people who see more or less
// of it.
type lab struct {
	*httptest.Server
	mu        sync.Mutex
	people    map[string]labPerson // by name; a code and a token are the name
	down      bool
	refreshed int
	challenge string
	verifier  string
}

type labPerson struct {
	id                    int
	project, issues, code bool
	level                 int
}

func newLab(t *testing.T) *lab {
	l := &lab{people: map[string]labPerson{
		"dev":      {id: 1, project: true, issues: true, code: true, level: 30},
		"reader":   {id: 2, project: true, issues: true, code: true, level: 20},
		"guest":    {id: 3, project: true, issues: true, level: 10},
		"manager":  {id: 4, project: true, issues: true, level: 10},
		"stranger": {id: 5},
	}}
	l.Server = httptest.NewServer(http.HandlerFunc(l.serve))
	t.Cleanup(l.Close)
	return l
}

func (l *lab) serve(w http.ResponseWriter, r *http.Request) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.down {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	if r.URL.Path == "/oauth/token" {
		_ = r.ParseForm()
		if r.Form.Get("client_secret") != "app-secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		name := r.Form.Get("code")
		if t := r.Form.Get("refresh_token"); t != "" {
			name = strings.TrimPrefix(t, "again-")
			l.refreshed++
		} else {
			l.verifier = r.Form.Get("code_verifier")
		}
		if _, ok := l.people[name]; !ok {
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, `{"error":"invalid_grant"}`)
			return
		}
		fmt.Fprintf(w, `{"access_token":%q,"refresh_token":%q,"expires_in":7200}`, name, "again-"+name)
		return
	}
	name := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	p, ok := l.people[name]
	path := r.URL.EscapedPath()
	const at = "/api/v4/projects/lab%2Fmaps"
	switch {
	case !ok:
		w.WriteHeader(http.StatusUnauthorized)
	case path == "/api/v4/user":
		fmt.Fprintf(w, `{"id":%d,"username":%q,"name":%q}`, p.id, name, strings.ToUpper(name[:1])+name[1:])
	case !p.project:
		w.WriteHeader(http.StatusNotFound)
	case path == at:
		fmt.Fprintf(w, `{"permissions":{"project_access":null,"group_access":{"access_level":%d}}}`, p.level)
	case path == at+"/issues" && p.issues, path == at+"/repository/branches" && p.code:
		fmt.Fprint(w, `[]`)
	default:
		w.WriteHeader(http.StatusForbidden)
	}
}

type hostedServer struct {
	t   *testing.T
	s   *Server
	h   http.Handler
	lab *lab
	dir string

	mu  sync.Mutex
	at  time.Time
	jar map[string]string // a session by its person
}

const boardHost = "http://board.example.com"

func newHosted(t *testing.T) *hostedServer {
	t.Helper()
	dir, _ := newBoard(t)
	if out, err := exec.Command("git", "-C", dir, "remote", "add", "origin", "https://gitlab.com/lab/maps.git").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	f, err := os.OpenFile(dir+"/.git-board.toml", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprint(f, "\n[roles]\nproject-manager = \"manager\"\n[experimental]\nfeatures = [\"cycle\"]\n[release]\ncommand = \"make release\"\n")
	f.Close()
	x := &hostedServer{t: t, lab: newLab(t), dir: dir, at: time.Now(), jar: map[string]string{}}
	x.s, err = New(ctx, Options{Dir: dir, Version: "test", Exposed: []string{"board.example.com"}, Proxied: true,
		Login: &ForgeLogin{ID: "app", Secret: "app-secret", Public: "https://board.example.com", Web: x.lab.URL}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = x.s.Close() })
	x.s.door.now = func() time.Time { x.mu.Lock(); defer x.mu.Unlock(); return x.at }
	x.h = x.s.Handler()
	return x
}

func (x *hostedServer) later(d time.Duration) { x.mu.Lock(); defer x.mu.Unlock(); x.at = x.at.Add(d) }

func (x *hostedServer) send(method, path, body string, cookies ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, boardHost+path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "https://board.example.com")
	for _, c := range cookies {
		r.Header.Add("Cookie", c)
	}
	w := httptest.NewRecorder()
	x.h.ServeHTTP(w, r)
	return w
}

// login goes to the forge and back, and keeps the session.
func (x *hostedServer) login(name string) *httptest.ResponseRecorder {
	x.t.Helper()
	w := x.send("GET", "/login?to=%2F%23%2Fissues%2F1", "")
	to, _ := url.Parse(w.Header().Get("Location"))
	c := w.Result().Cookies()[0]
	w = x.send("GET", "/login/callback?code="+name+"&state="+to.Query().Get("state"), "", c.Name+"="+c.Value)
	for _, c := range w.Result().Cookies() {
		if c.Name == sessionCookie {
			if !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode {
				x.t.Errorf("the session's cookie is %v", c)
			}
			x.jar[name] = c.Name + "=" + c.Value
		}
	}
	return w
}

func (x *hostedServer) do(name, method, path, body string) (int, map[string]any) {
	x.t.Helper()
	w := x.send(method, path, body, x.jar[name])
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func (x *hostedServer) want(name, method, path, body string, status int) map[string]any {
	x.t.Helper()
	got, out := x.do(name, method, path, body)
	if got != status {
		x.t.Errorf("%s: %s %s: %d, want %d: %v", name, method, path, got, status, out)
	}
	return out
}

// Every route says what it asks of a person, so that a new one is not open by
// mistake; and none is named that is gone.
func TestEveryRouteNeeds(t *testing.T) {
	t.Parallel()
	src, err := os.ReadFile("board.go")
	if err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?:Route\((mux|local), |mux\.HandleFunc\()"([A-Z]+ /api/[^"]*)"`).FindAllStringSubmatch(string(src), -1) {
		have[m[2]] = true
		if _, ok := needs[m[2]]; !ok && m[1] != "local" {
			t.Errorf("%s: say in needs (login.go) who may use it on a server", m[2])
		}
	}
	for p := range needs {
		if !have[p] {
			t.Errorf("needs has %s, which is no route", p)
		}
	}
	for _, p := range localRoutes {
		if _, ok := needs[p]; ok {
			t.Errorf("%s runs on a person's own computer alone, and needs has it", p)
		}
	}
}

// A person logs in at the forge, and comes back where they were. A login that
// did not start in their browser, or that the forge refuses, gives nothing.
func TestForgeLogin(t *testing.T) {
	t.Parallel()
	x := newHosted(t)
	for _, path := range []string{"/api/board", "/api/issues", "/api/events", "/api/me", "/api/nothing", "//api/issues"} {
		if got, out := x.do("", "GET", path, ""); got != 401 || out["code"] != "login" {
			t.Errorf("%s without a login: %d, %v", path, got, out)
		}
	}
	w := x.send("GET", "/login", "")
	to, _ := url.Parse(w.Header().Get("Location"))
	q := to.Query()
	if w.Code != 302 || to.Path != "/oauth/authorize" || q.Get("scope") != "read_api" || q.Get("redirect_uri") != "https://board.example.com/login/callback" || q.Get("code_challenge_method") != "S256" {
		t.Errorf("the forge is asked with %s", to)
	}
	mine := w.Result().Cookies()[0]
	for why, c := range map[string]string{"another state": "/login/callback?code=dev&state=forged", "no state": "/login/callback?code=dev", "a no": "/login/callback?error=access_denied&state=" + q.Get("state")} {
		w := x.send("GET", c, "", mine.Name+"="+mine.Value)
		if w.Code < 400 || strings.Contains(w.Header().Get("Set-Cookie"), sessionCookie+"=") {
			t.Errorf("%s: %d", why, w.Code)
		}
	}
	if w := x.send("GET", "/login/callback?code=dev&state="+q.Get("state"), ""); w.Code != 400 {
		t.Errorf("a login that another browser started: %d", w.Code)
	}
	if w := x.login("stranger"); w.Code != 403 || x.jar["stranger"] != "" {
		t.Errorf("one whom the forge shows no project: %d", w.Code)
	}
	if w := x.login("dev"); w.Code != 302 || w.Header().Get("Location") != "/#/issues/1" {
		t.Errorf("back at %d %s", w.Code, w.Header().Get("Location"))
	}
	x.want("dev", "GET", "/api/board", "", 200)
	for _, to := range []string{"https://evil.example.com", "//evil.example.com", "/\\evil.example.com", "javascript:alert(1)", "evil", "/\t/evil.example.com", ""} {
		if got := inside(to); got != "/" {
			t.Errorf("a login that asks for %q goes back to %q", to, got)
		}
	}
	if to := "/r/lab/maps/#/issues/1?step=code"; inside(to) != to {
		t.Errorf("a board of a Library: %q", inside(to))
	}
	// out: the session is nobody's
	if w := x.send("POST", "/login/out", "{}", x.jar["dev"]); w.Code != 204 {
		t.Errorf("logout: %d", w.Code)
	}
	x.want("dev", "GET", "/api/board", "", 401)
}

// What each sees and does is what the forge lets them, and a role goes beside.
func TestForgeRights(t *testing.T) {
	t.Parallel()
	x := newHosted(t)
	who := []string{"dev", "reader", "guest", "manager"}
	for _, n := range who {
		if w := x.login(n); w.Code != 302 {
			t.Fatalf("%s: %d %s", n, w.Code, w.Body)
		}
	}
	made := x.want("guest", "POST", "/api/issues", `{"title":"From a guest"}`, 201)
	id, _ := made["id"].(string)
	const no = 403
	for _, c := range []struct {
		method, path, body string
		can                [4]int
	}{
		{"GET", "/api/issues", "", [4]int{200, 200, 200, 200}},
		{"GET", "/api/issues/" + id, "", [4]int{200, 200, 200, 200}},
		{"POST", "/api/issues/" + id + "/comments", `{"body":"a word"}`, [4]int{201, 201, 201, 201}},
		{"GET", "/api/issues/" + id + "/log", "", [4]int{200, 200, no, no}},
		{"GET", "/api/config", "", [4]int{200, 200, 200, 200}},
		{"PATCH", "/api/issues/" + id, `{"set":["status=todo"]}`, [4]int{200, no, no, 200}},
		{"PATCH", "/api/issues/" + id, `{"labels":{"add":["x"]}}`, [4]int{200, no, no, 200}},
		{"PATCH", "/api/issues/" + id, `{"status":"closed"}`, [4]int{200, no, no, 200}},
		{"PATCH", "/api/issues/" + id, `{"title":"Better"}`, [4]int{200, no, 200, 200}},
		{"POST", "/api/issues", `{"title":"t","labels":["x"]}`, [4]int{201, no, no, 201}},
		{"GET", "/api/forges/auth", "", [4]int{200, no, no, no}},
		{"PUT", "/api/me", `{"name":"Bob","email":"b@example.com"}`, [4]int{no, no, no, no}},
		{"PATCH", "/api/config", `{"set":{}}`, [4]int{no, no, no, no}},
		{"PUT", "/api/datastore", `{}`, [4]int{no, no, no, no}},
		{"POST", "/api/issues/" + id + "/branches", `{}`, [4]int{no, no, no, no}},
		{"GET", "/api/sync", "", [4]int{200, no, no, no}},
		{"PATCH", "/api/forges/x", `{}`, [4]int{no, no, no, no}},
		// with the server's login, which can do more than theirs
		{"POST", "/api/issues/" + id + "/cycle/merge", `{}`, [4]int{no, no, no, no}},
		{"POST", "/api/issues/" + id + "/cycle/open-pull", `{}`, [4]int{no, no, no, no}},
		{"POST", "/api/issues/" + id + "/cycle/edit-pull", `{}`, [4]int{no, no, no, no}},
		{"POST", "/api/issues/" + id + "/cycle/rerun-check", `{}`, [4]int{no, no, no, no}},
		{"GET", "/api/nothing", "", [4]int{404, 404, 404, 404}},
	} {
		for i, n := range who {
			x.want(n, c.method, c.path, c.body, c.can[i])
		}
	}
	for n, sees := range map[string]bool{"reader": true, "guest": false} {
		if text := fmt.Sprint(x.want(n, "GET", "/api/config", "", 200)["text"]); strings.Contains(text, "make release") != sees || !strings.Contains(text, "project-manager") {
			t.Errorf("%s reads these settings:\n%s", n, text)
		}
	}
	// a comment is changed by who wrote it
	th := x.want("dev", "GET", "/api/issues/"+id, "", 200)
	for _, e := range th["events"].([]any) {
		e := e.(map[string]any)
		if e["kind"] != "comment" {
			continue
		}
		name := e["author"].(map[string]any)["login"]
		for _, n := range []string{"reader", "guest"} {
			want := no
			if n == name {
				want = 200
			}
			x.want(n, "PATCH", "/api/issues/"+id+"/comments/"+e["id"].(string), `{"body":"other words"}`, want)
		}
	}
	x.want("dev", "DELETE", "/api/issues/"+id, "", 204)
}

// A login is the person who has the account, and one is made with the first
// thing that they write: to look makes nobody.
func TestForgePerson(t *testing.T) {
	t.Parallel()
	x := newHosted(t)
	h := x.s.boards.get()
	defer x.s.boards.release(h)
	ana, err := h.b.PersonAt(ctx, people.Account{Server: "gitlab.com", ID: "1", Login: "an-old-login"}, "Ana", true)
	if err != nil {
		t.Fatal(err)
	}
	count := func() int { ps, _ := h.b.People.Everyone(ctx); return len(ps) }
	before := count()
	x.login("dev")
	x.login("guest")
	if me := x.want("dev", "GET", "/api/me", "", 200)["me"].(map[string]any); me["id"] != string(ana) || me["name"] != "Ana" {
		t.Errorf("dev is %v", me)
	}
	out := x.want("guest", "GET", "/api/me", "", 200)
	if me := out["me"].(map[string]any); me["name"] != "Guest" || out["login"].(map[string]any)["fields"] != false {
		t.Errorf("guest is %v", out)
	}
	for _, p := range []string{"/api/inbox", "/api/state", "/api/snapshot", "/api/people", "/api/labels", "/api/fields", "/api/keys", "/api/uploads", "/api/config"} {
		x.want("guest", "GET", p, "", 200)
	}
	x.want("guest", "POST", "/api/inbox/seen", `{"issues":[]}`, 200)
	x.want("guest", "PATCH", "/api/config", `{}`, 403)
	if count() != before {
		t.Error("to look made a person")
	}
	for range 2 {
		made := x.want("guest", "POST", "/api/issues", `{"title":"Mine"}`, 201)
		if a := made["author"].(map[string]any); a["name"] != "Guest" {
			t.Errorf("written by %v", a)
		}
	}
	x.login("guest") // again, another day
	x.want("guest", "POST", "/api/issues", `{"title":"Mine too"}`, 201)
	if count() != before+1 {
		t.Errorf("%d people, want one more than %d", count(), before)
	}
}

// Whom the forge removes sees nothing some minutes later. When the forge does
// not answer, its last answer holds some minutes more, and then the page is
// closed for all.
func TestForgeAsksAgain(t *testing.T) {
	t.Parallel()
	x := newHosted(t)
	set := func(f func()) { x.lab.mu.Lock(); defer x.lab.mu.Unlock(); f() }
	x.login("dev")
	x.login("guest")
	x.login("reader")
	set(func() { x.lab.people["guest"] = labPerson{id: 3} })
	set(func() { delete(x.lab.people, "reader") })
	x.want("guest", "GET", "/api/issues", "", 200)
	x.later(rightsHold)
	if out := x.want("guest", "GET", "/api/issues", "", 403); out["code"] != "no-project" {
		t.Errorf("guest: %v", out)
	}
	x.want("reader", "GET", "/api/issues", "", 401)
	x.want("dev", "GET", "/api/issues", "", 200)

	set(func() { x.lab.down = true })
	x.later(rightsHold)
	x.want("dev", "GET", "/api/issues", "", 200)
	x.later(rightsGrace)
	if out := x.want("dev", "GET", "/api/issues", "", 503); out["code"] != "forge-silent" {
		t.Errorf("dev: %v", out)
	}
	set(func() { x.lab.down = false })
	x.want("dev", "GET", "/api/issues", "", 503) // not asked at each request
	x.later(askAgain)
	x.want("dev", "GET", "/api/issues", "", 200)

	for range 13 { // the token ends after two hours
		x.later(10 * time.Minute)
		x.want("dev", "GET", "/api/issues", "", 200)
	}
	if x.lab.refreshed == 0 {
		t.Error("the token that ended was not asked again")
	}
	x.later(idleHold + time.Minute)
	x.want("dev", "GET", "/api/issues", "", 401)
}

// One who does not see the code reads the words of a review, and not where in
// the code they are.
func TestHideLines(t *testing.T) {
	t.Parallel()
	th := issues.Thread{Events: []issues.Event{{Kind: "comment", Body: "Why twice?", Meta: map[string]string{"review:path": "secret.go", "review:line": "3", "signoff:status": "done"},
		Review: &issues.Review{Path: "secret.go", Line: 3, Text: "x := 1", State: "COMMENT", Branch: "b"}}}}
	hideLines(&th)
	data, _ := json.Marshal(th)
	if s := string(data); strings.Contains(s, "secret") || strings.Contains(s, "x := 1") || !strings.Contains(s, "Why twice?") || !strings.Contains(s, "signoff:status") {
		t.Errorf("a thread without the code: %s", s)
	}
}

func TestAttached(t *testing.T) {
	t.Parallel()
	hash := strings.Repeat("0a", 16)
	for u, want := range map[string]bool{
		"https://github.com/user-attachments/assets/1b2c":                      true,
		"https://github.com/o/r/assets/12/34":                                  true,
		"https://gitlab.example.com/lab/maps/uploads/" + hash + "/a.png":       true,
		"https://private-user-images.githubusercontent.com/1/2.png?jwt=x":      true,
		"https://raw.githubusercontent.com/o/private/main/plan.png":            false,
		"https://github.com/o/r/raw/main/assets/plan.png":                      false,
		"https://gitlab.example.com/lab/maps/-/raw/main/uploads/plan.png":      false,
		"https://github.com/user-attachments/../o/private/raw/main/plan.png":   false,
		"https://github.com/user-attachments/%2e%2e/o/private/raw/m/plan.png":  false,
		"https://gitlab.example.com/x/uploads/" + hash + "/../../-/raw/main/a": false,
	} {
		if got := isAttached(u); got != want {
			t.Errorf("%s: %v", u, got)
		}
	}
}

func TestIssueStream(t *testing.T) {
	t.Parallel()
	var b broker
	ch, stop := b.subscribe(audience{issues: true})
	defer stop()
	for _, k := range slices.Sorted(maps.Keys(map[string]bool{"checks": true, "issue": true, "release": true, "sync": true})) {
		b.publish(Event{Kind: k})
	}
	if got := string(<-ch); !strings.Contains(got, `"issue"`) || len(ch) != 0 {
		t.Errorf("told %s, and %d more", got, len(ch))
	}
}

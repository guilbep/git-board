package httpapi

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guilbep/git-board/home"
	"github.com/guilbep/git-board/tools/boardgen"
)

// homeAlone says that TestHome runs in a process of its own: home keeps
// every git of its process from writing, which the other tests here need.
const homeAlone = "GIT_BOARD_TEST_HOME"

// The home server answers this machine's own page alone, opens the
// repositories of its list and nothing else, uses a board that runs, and
// stops those it started.
func TestHome(t *testing.T) {
	if os.Getenv(homeAlone) == "" {
		t.Parallel()
		cmd := exec.Command(os.Args[0], "-test.run", "^TestHome$", "-test.v")
		cmd.Env = append(os.Environ(), homeAlone+"=1", "GIT_BOARD_DATASTORE=markdown:x")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		return
	}
	root, notes := t.TempDir(), t.TempDir()
	git := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v, %s", args, err, out)
		}
	}
	at := func(name string) string { return filepath.Join(root, name) }
	b, err := boardgen.Git(t.Context(), at("lab/app"), boardgen.Options{Issues: 1, People: 1})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"runs", "liar", "quiet"} {
		git("init", "-q", at(name))
	}
	if err := os.MkdirAll(at("broken/.git"), 0o755); err != nil {
		t.Fatal(err)
	}
	// a board that runs already, and a clone whose file names no board of
	// this machine
	running := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `{"git_dir": %q}`, at("runs/.git"))
	}))
	defer running.Close()
	asked := false
	elsewhere := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked = true
		fmt.Fprintf(w, `{"git_dir": %q}`, at("liar/.git"))
	}))
	defer elsewhere.Close()
	for name, url := range map[string]string{"runs": running.URL, "liar": elsewhere.URL + "/elsewhere"} {
		if err := writeInstance(at(name+"/.git"), Instance{URL: url, PID: os.Getpid()}); err != nil {
			t.Fatal(err)
		}
	}

	h, err := home.New(home.Options{Folder: root, Cache: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	// a board's server: it notes where it starts, with what environment, and
	// that it was told to stop
	const board = `[ "$(basename "$PWD")" = quiet ] && exit 0
echo "$(basename "$PWD") $GIT_ALLOW_PROTOCOL $GIT_BOARD_DATASTORE" >> "$0/starts"
trap 'echo x >> "$0/stops"; exit 0' INT
echo "the board is at http://localhost:1 (Ctrl-C stops it)"
while :; do sleep 0.02; done`
	s := newHomeServer(ctx, HomeOptions{Home: h, Log: slog.New(slog.DiscardHandler), Command: []string{"sh", "-c", board, notes}})
	srv := httptest.NewServer(s.handler())
	defer srv.Close()
	var session map[string]string // the person's browser
	set := ""                     // the last cookie given
	var setting sync.Mutex        // two ask at once, below
	do := func(method, path, body string, header map[string]string) (int, string) {
		t.Helper()
		req, err := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if method != "GET" {
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Origin", srv.URL)
		}
		for k, v := range session {
			req.Header.Set(k, v)
		}
		for k, v := range header {
			if req.Header.Set(k, v); k == "Host" {
				req.Host = v
			} else if v == "" {
				req.Header.Del(k)
			}
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		data, _ := io.ReadAll(res.Body)
		given := res.Header.Get("Set-Cookie")
		if given != "" && !strings.HasSuffix(given, "; Path=/api/home; HttpOnly; SameSite=Strict") {
			t.Errorf("cookie: %s", given)
		}
		setting.Lock()
		set = given
		setting.Unlock()
		if !unframed(res.Header) {
			t.Errorf("%s %s: a site may frame it: %v", method, path, res.Header)
		}
		return res.StatusCode, strings.TrimSpace(string(data))
	}

	// home answers the browser that gave back a code, once: a cookie and a
	// key, each nothing without the other
	enter := func(code string) (int, string, map[string]string) {
		status, body := do("POST", "/api/home/enter", `{"code":"`+code+`"}`, nil)
		var got struct{ Key string }
		_ = json.Unmarshal([]byte(body), &got)
		cookie, _, _ := strings.Cut(set, ";")
		return status, body, map[string]string{"Cookie": cookie, homeKeyHeader: got.Key}
	}
	closed := func(name, method, path string, header map[string]string) {
		t.Helper()
		if status, body := do(method, path, `{}`, header); status != 401 || !strings.Contains(body, "git board home again") {
			t.Errorf("%s: %s %s: %d, %s", name, method, path, status, body)
		}
	}
	first := s.door.invite()
	_, _, was := enter(first)
	for _, path := range []string{"GET /api/home", "POST /api/home/open", "POST /api/home/code", "GET /api/home/icon", "GET /api/home/programs", "PUT /api/home/programs", "GET /api/home/folder", "PUT /api/home/folder", "GET /api/home/looks", "PUT /api/home/looks", "GET /api/home/settings", "PUT /api/home/settings", "POST /api/home/notifications", "GET /api/home/logins", "POST /api/home/logins", "GET /api/home/logins/device", "POST /api/home/logins/device", "POST /api/home/start", "GET /api/home/search", "GET /api/home/issue", "POST /api/home/read", "POST /api/home/organizations", "DELETE /api/home/organizations", "POST /api/home/refresh", "PUT /api/home/refresh", "DELETE /api/home/refresh", "POST /api/home/get", "POST /api/home/sync", "POST /api/home/clones", "DELETE /api/home/clones", "POST /api/home/forks", "PUT /api/home/kinds", "POST /api/home/sends", "POST /api/home/worktrees", "GET /api/home/recipes", "POST /api/home/recipes", "GET /api/home/tidy", "POST /api/home/tidy", "GET /api/home/new", "GET /api/home/enter"} {
		method, path, _ := strings.Cut(path, " ")
		closed("nobody", method, path, nil)
		closed("a cookie alone", method, path, map[string]string{"Cookie": was["Cookie"]})
		closed("a key with another cookie", method, path, map[string]string{"Cookie": was["Cookie"] + "x", homeKeyHeader: was[homeKeyHeader]})
	}
	closed("a session makes no other", "POST", "/api/home/code", was)
	if status, body := do("GET", "/api/home", "", was); status != 200 {
		t.Fatalf("a session: %d, %s", status, body)
	}
	if status, body, _ := enter(first); status != 401 || !strings.Contains(body, "another user") {
		t.Errorf("a code used twice: %d, %s", status, body)
	}
	closed("after a code used twice", "GET", "/api/home", was)
	old := s.door.invite()
	s.door.until = time.Now()
	for name, code := range map[string]string{"an old code": old, "a code before the last": first, "none": ""} {
		if status, body, _ := enter(code); status != 401 || !strings.Contains(body, "too old") {
			t.Errorf("%s: %d, %s", name, status, body)
		}
	}
	_, _, was = enter(s.door.invite())
	_, _, session = enter(s.door.invite())
	closed("the browser before the last", "GET", "/api/home", was)

	// a program of the list, on a checkout of the list, asked by home's page
	t.Setenv("DISPLAY", "")
	for body, want := range map[string]string{`{"repository":"nowhere","with":"editor"}`: "no code of it here", `{"repository":"lab/app","dir":"/etc","with":"editor"}`: "no such worktree"} {
		if status, got := do("GET", "/api/home?again=1", "", nil); status != 200 {
			t.Fatal(got)
		}
		if status, got := do("POST", "/api/home/start", body, nil); status != 400 || !strings.Contains(got, want) {
			t.Errorf("start %s: %d, %s", body, status, got)
		}
		if status, _ := do("POST", "/api/home/start", body, map[string]string{"Origin": ""}); status != 403 {
			t.Errorf("start without the page's origin: %d", status)
		}
	}
	if status, body := do("GET", "/api/home?again=1", "", nil); status != 200 {
		t.Fatalf("GET /api/home: %d, %s", status, body)
	}
	issue := string(b.Issues[0])
	open := func(repo, issue string) string {
		data, _ := json.Marshal(openReq{repo, issue})
		return string(data)
	}
	if _, err := h.Look(ctx, nil); err != nil { // all read
		t.Fatal(err)
	}
	get := func(route, name, value string) (int, string) {
		return do("GET", "/api/home/"+route+"?"+url.Values{name: {value}}.Encode(), "", nil)
	}
	for _, c := range []struct {
		route, name, value string
		status             int
		has                string
	}{
		{"search", "filter", "repo:lab", 200, `"id":"` + issue},
		{"search", "filter", "repo:runs", 200, `"total":0`},
		{"search", "filter", "updated:soon", 400, `"field":"filter"`},
		{"issue", "name", "lab/app#" + issue, 200, `"html":"`},
		{"issue", "name", "lab/app#nope", 404, "not-found"},
		{"issue", "name", "../src/lab/app#" + issue, 404, "not-found"},
	} {
		if status, body := get(c.route, c.name, c.value); status != c.status || !strings.Contains(body, c.has) {
			t.Errorf("%s %s: %d, %s; want %d, %q", c.route, c.value, status, body, c.status, c.has)
		}
	}
	// an issue's text asks nothing of any host, and leads nowhere in the page
	for text, want := range map[string]string{
		"![a map](https://x.example/a.png)": `<a href="https://x.example/a.png" target="_blank" rel="nofollow noopener noreferrer">Picture: a map</a>`,
		"![](/api/home/open)":               "Picture: without a name",
		`<img alt="<b>" src="//x.example">`: "Picture: without a name",
		"[all](#/search/x) [up](../x)":      "<a>all</a> <a>up</a>",
		"[good](https://x.example)":         `<a href="https://x.example" rel="nofollow noopener" target="_blank">good</a>`,
	} {
		if got := strings.TrimSpace(quiet(render(text, nil))); strings.TrimSuffix(strings.TrimPrefix(got, "<p>"), "</p>") != want {
			t.Errorf("%s: %s, want %s", text, got, want)
		}
	}
	for _, c := range []struct {
		name, method, body string
		header             map[string]string
		status             int
		has                string
	}{
		{"another name for this machine", "GET", "", map[string]string{"Host": "evil.example"}, 403, "Host"},
		{"through a tunnel", "GET", "", map[string]string{"X-Forwarded-For": "10.0.0.1"}, 403, "this machine only"},
		{"another site's page", "POST", open("lab/app", ""), map[string]string{"Origin": "https://evil.example"}, 403, "another site"},
		{"no page", "POST", open("lab/app", ""), map[string]string{"Origin": ""}, 403, "own page"},
		{"a form", "POST", open("lab/app", ""), map[string]string{"Content-Type": "text/plain"}, 415, "JSON"},
		{"a path out", "POST", open("../src", ""), nil, 404, "no such repository"},
		{"a whole path", "POST", open(at("lab/app"), ""), nil, 404, "no such repository"},
		{"a folder", "POST", open("lab", ""), nil, 404, "no such repository"},
		{"a broken one", "POST", open("broken", ""), nil, 404, "no such repository"},
		{"another site marks as read", "POST /read", `{"issues":[]}`, map[string]string{"Origin": "https://evil.example"}, 403, "another site"},
		{"read, a path out", "POST /read", `{"issues":[{"repository":"../src","id":"` + issue + `","events":[]}]}`, nil, 404, "not-found"},
		{"read, not said what", "POST /read", `{"issues":[{"repository":"lab/app","id":"` + issue + `"}]}`, nil, 400, "events"},
		{"read", "POST /read", `{"issues":[{"repository":"lab/app","id":"` + issue + `","events":["` + issue + `"]}]}`, nil, 200, "{}"},
		{"another site adds", "POST /organizations", `{"name":"github.com/lab"}`, map[string]string{"Origin": "https://evil.example"}, 403, "another site"},
		{"no page removes", "DELETE /organizations?place=github.com/lab", "", map[string]string{"Origin": ""}, 403, "own page"},
		{"no page refreshes", "POST /refresh", "{}", map[string]string{"Origin": ""}, 403, "own page"},
		{"no page gets code", "POST /get", "{}", map[string]string{"Origin": ""}, 403, "own page"},
		{"add, no organization", "POST /organizations", `{"name":"github.com/../x"}`, nil, 400, `"field":"name"`},
		{"add, not said what it does", "POST /organizations", `{"name":"github.com/lab","go":true}`, nil, 400, "ask without go first"},
		{"remove one that is not there", "DELETE /organizations?place=github.com/lab&go=true", "", nil, 404, "not-found"},
		{"refresh none", "POST /refresh", "{}", nil, 404, "not-found"},
		{"code of a clone that is in no organization", "POST /get", `{"address":"lab/app"}`, nil, 404, "not-found"},
		{"no issue's id", "POST", open("lab/app", "../../x"), nil, 400, "whole id"},
		{"a board that runs", "POST", open("runs", ""), nil, 200, `"` + running.URL + `"`},
	} {
		path := "/api/home"
		method, to, _ := strings.Cut(c.method, " ")
		if method == "POST" || method == "DELETE" {
			path += cmp.Or(to, "/open")
		}
		if status, body := do(method, path, c.body, c.header); status != c.status || !strings.Contains(body, c.has) {
			t.Errorf("%s: %d, %s; want %d, %q", c.name, status, body, c.status, c.has)
		}
	}
	// one work at a time beside the requests, which a person can stop; what
	// went wrong is said, and forgotten when they saw it
	if err := s.work("refresh", "", func(ctx context.Context, tell func(string, int, int)) (question, error) {
		tell("read", 1, 2)
		<-ctx.Done()
		return nil, ctx.Err()
	}); err != nil {
		t.Fatal(err)
	}
	const add = `{"name":"127.0.0.1:1/lab","kind":"github"}`
	for _, c := range []struct {
		request, body string
		status        int
		has           string
	}{
		{"POST /organizations", add, 409, "home refreshes your organizations"},
		{"DELETE /organizations?place=github.com/lab", "", 409, "or press Stop"},
		{"DELETE /refresh", "", 200, ""},
		{"GET ", "", 200, `"running":false,"doing":"read","done":1,"total":2,"error":"stopped"`},
		{"POST /organizations", add, 200, ""},
		{"GET ", "", 200, `"error":"no login for 127.0.0.1:1`},
		{"DELETE /refresh", "", 200, ""},
		{"GET ", "", 200, `"reading"`},
	} {
		method, to, _ := strings.Cut(c.request, " ")
		status, body := do(method, "/api/home"+to, c.body, nil)
		if status != c.status || !strings.Contains(body, c.has) || c.has == `"reading"` && strings.Contains(body, `"job"`) {
			t.Errorf("%s: %d, %s; want %d, %q", c.request, status, body, c.status, c.has)
		}
		if status == 200 && method != "GET" {
			s.kids.Wait()
		}
	}
	if status, body := do("GET", "/api/home/search?filter=&offset=1&limit=9223372036854775807", "", nil); status != 200 {
		t.Errorf("a very large limit: %d, %s", status, body)
	}
	if starts, _ := os.ReadFile(filepath.Join(notes, "starts")); len(starts) > 0 {
		t.Fatalf("started: %s", starts)
	}

	// two clicks at once start one board; an address that is no
	// board's here is not asked
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			if status, body := do("POST", "/api/home/open", open("lab/app", issue), nil); status != 200 || !strings.Contains(body, "http://localhost:1/#/issues/"+issue) {
				t.Errorf("open: %d, %s", status, body)
			}
		})
	}
	wg.Wait()
	if status, body := do("POST", "/api/home/open", open("liar", ""), nil); status != 200 || !strings.Contains(body, "http://localhost:1") || asked {
		t.Errorf("a clone that names no board: %d, %s, asked %v", status, body, asked)
	}
	// nor is it by the board that home starts, which looks there too; and one
	// that says nothing has a reason
	if _, ok := Running(at("liar/.git")); ok || asked {
		t.Errorf("running at an address that is no board's here: %v, asked %v", ok, asked)
	}
	// a live process that says nothing can be a board: its folder is not
	// deleted. One that serves another repository, or is dead, is none
	var says atomic.Value // text, for the server below
	says.Store("")
	silent := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if says.Load() == "" {
			panic(http.ErrAbortHandler)
		}
		fmt.Fprintf(w, `{"git_dir":%q}`, says.Load())
	}))
	defer silent.Close()
	served := t.TempDir()
	for _, x := range []struct {
		pid  int
		says string
		want bool
	}{{os.Getpid(), "", true}, {os.Getpid(), served, true}, {os.Getpid(), root, false}, {1 << 30, "", false}} {
		says.Store(x.says)
		if err := writeInstance(served, Instance{URL: silent.URL, PID: x.pid}); err != nil {
			t.Fatal(err)
		}
		if got := MayRun(served); got != x.want {
			t.Errorf("process %d that says %q may run the board: %v", x.pid, x.says, got)
		}
	}
	if status, body := do("POST", "/api/home/open", open("quiet", ""), nil); status == 200 || !strings.Contains(body, "did not start: it named no address") {
		t.Errorf("a board that says nothing: %d, %s", status, body)
	}
	for url, want := range map[string]bool{"http://localhost:1": true, "http://[::1]:1": true, "http://192.0.2.1:1": false, "http://board.example:1": false, "http://localhost:1/x": false, "https://localhost:1": false} {
		if servedHere(url) != want {
			t.Errorf("%s served here: %v", url, !want)
		}
	}
	// each with the person's environment, not home's own
	allowed := ""
	for _, kv := range h.Before {
		if v, ok := strings.CutPrefix(kv, "GIT_ALLOW_PROTOCOL="); ok {
			allowed = v
		}
	}
	if starts, _ := os.ReadFile(filepath.Join(notes, "starts")); string(starts) != "app "+allowed+" \nliar "+allowed+" \n" {
		t.Errorf("started:\n%s", starts)
	}
	// a second home finds the first by a file that its owner alone reads,
	// and gets an address of its own
	_, file, _ := h.Server()
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, nil, 0o644); err != nil { // left there
		t.Fatal(err)
	}
	ready, ended := make(chan string, 1), make(chan error, 1)
	var log strings.Builder
	go func() {
		ended <- ServeHome(ctx, HomeOptions{Home: h, Addr: "127.0.0.1:0", Log: slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug})),
			Ready: func(url string) { ready <- url }})
	}()
	page, code, _ := strings.Cut(<-ready, "#/code=")
	at2, ok := HomeRunning(ctx, h)
	if page2, code2, _ := strings.Cut(at2, "#/code="); !ok || page2 != page || code2 == code || code2 == "" {
		t.Errorf("a second home: %s, %v; the first: %s", at2, ok, page)
	}
	inst, err := readHome(file)
	if err != nil {
		t.Fatal(err)
	}
	for path, open := range map[string]os.FileMode{file: 0o640, filepath.Dir(file): 0o755} {
		st, err := os.Stat(path)
		if err != nil || st.Mode().Perm()&0o077 != 0 {
			t.Errorf("%s: %v, %v", path, st.Mode(), err)
		}
		_ = os.Chmod(path, open)
		if at, ok := HomeRunning(ctx, h); ok {
			t.Errorf("%s open to others: taken, %s", path, at)
		}
		_ = os.Chmod(path, st.Mode().Perm())
	}
	// it is stopped from another program that has the file, and by nobody else
	res, err := http.Post(strings.TrimSuffix(page, "/home/")+"/api/home/stop", "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	if res.Body.Close(); res.StatusCode == http.StatusOK {
		t.Error("home is stopped by anyone")
	}
	if ok, err := StopHome(ctx, h); !ok || err != nil {
		t.Errorf("stop: %v, %v", ok, err)
		stop()
	}
	if err := <-ended; err != nil {
		t.Error(err)
	}
	if ctx.Err() != nil {
		t.Error("it did not stop by itself")
	}
	stop()
	for _, secret := range []string{code, inst.Secret} {
		if secret == "" || strings.Contains(log.String(), secret) {
			t.Errorf("%q is in the log:\n%s", secret, &log)
		}
	}
	s.kids.Wait()
	if stops, _ := os.ReadFile(filepath.Join(notes, "stops")); string(stops) != "x\nx\n" {
		t.Errorf("told to stop: %q, want both", stops)
	}
	for _, addr := range []string{"0.0.0.0:0", ":0", "192.168.1.2:0", "home.example:0", "[::]:0"} {
		if err := ServeHome(ctx, HomeOptions{Home: h, Addr: addr}); err == nil || !strings.Contains(err.Error(), "this computer") {
			t.Errorf("--addr %s: %v, want refused", addr, err)
		}
	}
}

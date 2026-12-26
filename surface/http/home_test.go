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
	"testing"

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
	for _, name := range []string{"runs", "liar"} {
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
	const board = `echo "$(basename "$PWD") $GIT_ALLOW_PROTOCOL $GIT_BOARD_DATASTORE" >> "$0/starts"
trap 'echo x >> "$0/stops"; exit 0' INT
echo "the board is at http://localhost:1 (Ctrl-C stops it)"
while :; do sleep 0.02; done`
	s := newHomeServer(ctx, HomeOptions{Home: h, Log: slog.New(slog.DiscardHandler), Command: []string{"sh", "-c", board, notes}})
	srv := httptest.NewServer(s.handler())
	defer srv.Close()
	do := func(method, path, body string, header map[string]string) (int, string) {
		t.Helper()
		req, err := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if method == "POST" {
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Origin", srv.URL)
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
		return res.StatusCode, strings.TrimSpace(string(data))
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
		{"no issue's id", "POST", open("lab/app", "../../x"), nil, 400, "whole id"},
		{"a board that runs", "POST", open("runs", ""), nil, 200, `"` + running.URL + `"`},
	} {
		path := "/api/home"
		method, to, _ := strings.Cut(c.method, " ")
		if method == "POST" {
			path += cmp.Or(to, "/open")
		}
		if status, body := do(method, path, c.body, c.header); status != c.status || !strings.Contains(body, c.has) {
			t.Errorf("%s: %d, %s; want %d, %q", c.name, status, body, c.status, c.has)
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
	stop()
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

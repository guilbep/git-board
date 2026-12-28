package httpapi

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/guilbep/git-board/hosted"
)

// labs is a GitLab with a group, its repositories over HTTP, and people who
// see some of them.
type labs struct {
	*httptest.Server
	mu   sync.Mutex
	down bool
	sees map[string]map[string]int // person, project: their level; 0 for the issues alone
	ids  []string                  // the projects; an id is the place in it, from 1
}

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=T", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func newLabs(t *testing.T, root string, projects ...string) *labs {
	l := &labs{ids: projects, sees: map[string]map[string]int{}}
	exe, err := exec.Command("git", "--exec-path").Output()
	if err != nil {
		t.Fatal(err)
	}
	backend := &cgi.Handler{Path: filepath.Join(strings.TrimSpace(string(exe)), "git-http-backend"), Env: []string{"GIT_PROJECT_ROOT=" + root, "GIT_HTTP_EXPORT_ALL=1"}}
	l.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		l.mu.Lock()
		down := l.down
		l.mu.Unlock()
		switch {
		case down:
			w.WriteHeader(http.StatusBadGateway)
		case strings.Contains(r.URL.Path, ".git/"):
			backend.ServeHTTP(w, r)
		default:
			l.api(w, r)
		}
	}))
	t.Cleanup(l.Close)
	return l
}

func (l *labs) api(w http.ResponseWriter, r *http.Request) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if r.URL.Path == "/oauth/token" {
		fmt.Fprintf(w, `{"access_token":%q}`, r.FormValue("code"))
		return
	}
	who := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if who == "" {
		who = r.Header.Get("PRIVATE-TOKEN")
	}
	p := strings.TrimPrefix(r.URL.EscapedPath(), "/api/v4")
	switch {
	case p == "/user":
		fmt.Fprintf(w, `{"id":%d,"username":%q,"name":%q}`, len(who)*100+int(who[0]), who, "Person "+who)
	case p == "/groups/lab/projects" && who == "server":
		var out []map[string]any
		for i, name := range l.ids {
			out = append(out, map[string]any{"id": i + 1, "path_with_namespace": name, "default_branch": "main", "description": "About " + name})
		}
		_ = json.NewEncoder(w).Encode(out)
	default:
		for i, name := range l.ids {
			at := fmt.Sprintf("/projects/%d", i+1)
			level, ok := l.sees[who][name]
			if !ok || p != at && !strings.HasPrefix(p, at+"/") {
				continue
			}
			switch {
			case p == at:
				fmt.Fprintf(w, `{"permissions":{"project_access":{"access_level":%d}}}`, level)
			case p == at+"/issues" || level > 0:
				fmt.Fprint(w, `[]`)
			default:
				w.WriteHeader(http.StatusForbidden)
			}
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}
}

// A Library shows each person the projects that the forge shows them, and no
// other; sends what they write to the forge; and takes what is new there. The
// settings of one project reach no other.
func TestLibrary(t *testing.T) { // serial: the server's login is in the environment
	root, dir := t.TempDir(), t.TempDir()
	names := []string{"lab/maps", "lab/sub/soil", "lab/secret", "lab/plain"}
	for _, name := range names {
		work, _ := newBoard(t)
		if name == "lab/plain" { // no board
			work = t.TempDir()
			gitIn(t, work, "init", "-q", "-b", "main")
		}
		if name == "lab/maps" {
			if err := os.Symlink("/etc/hostname", filepath.Join(work, "link")); err != nil {
				t.Fatal(err)
			}
			f, _ := os.OpenFile(filepath.Join(work, ".git-board.toml"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
			fmt.Fprint(f, "\n[forges.other]\nkind = \"gitlab\"\nproject = \"3\"\nhost = \"gitlab.com\"\nsync = true\n")
			f.Close()
		}
		gitIn(t, work, "add", ".")
		gitIn(t, work, "commit", "-q", "--allow-empty", "-m", "all")
		bare := filepath.Join(root, name+".git")
		gitIn(t, work, "clone", "-q", "--bare", ".", bare)
		gitIn(t, work, "push", "-q", bare, "HEAD:refs/heads/main")
		if name != "lab/plain" {
			gitIn(t, work, "push", "-q", bare, "refs/board/*:refs/board/*")
		}
		gitIn(t, bare, "symbolic-ref", "HEAD", "refs/heads/main")
		gitIn(t, bare, "config", "http.receivepack", "true")
	}
	forge := newLabs(t, root, names...)
	forge.sees["dev"] = map[string]int{"lab/maps": 30, "lab/sub/soil": 20}
	forge.sees["guest"] = map[string]int{"lab/maps": 0}
	host := strings.TrimPrefix(forge.URL, "http://")
	t.Setenv("GITLAB_TOKEN", "server")
	t.Setenv("GITLAB_HOST", host)
	t.Setenv("GIT_ALLOW_PROTOCOL", "file:http")
	disk, err := hosted.New(dir, []string{host + "/lab"}, "gitlab")
	if err != nil {
		t.Fatal(err)
	}
	pages := fstest.MapFS{"index.html": {Data: []byte("a board")}, "hosted.html": {Data: []byte("the library")}, "theme.js": {Data: []byte("theme")}}
	l := newLibrary(ctx, LibraryOptions{Disk: disk, Public: "https://board.example.com", Login: ForgeLogin{ID: "app", Secret: "s"}, Log: slog.New(slog.DiscardHandler), Static: pages})
	exposed := []string{"board.example.com"}
	found, err := disk.List(ctx, true, func(path string, err error) { t.Errorf("%s: %v", path, err) })
	if err != nil || len(found) != 3 {
		t.Fatalf("%v, %v", found, err)
	}
	l.put(found, exposed)
	l.listed, l.exposed = true, exposed
	if gitIn(t, found[0].Dir, "for-each-ref", "refs/board/issue") == "" {
		t.Error("a board shows without its issues")
	}
	t.Cleanup(func() {
		for _, x := range l.shelves() {
			x.stop()
		}
		l.close()
	})
	x := &hostedServer{t: t, h: l.handler(exposed), jar: map[string]string{}}
	want := func(who, method, path, body string, status int) map[string]any {
		t.Helper()
		w := x.send(method, path, body, x.jar[who])
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		if w.Code != status {
			t.Errorf("%s: %s %s: %d, want %d: %s", who, method, path, w.Code, status, w.Body)
		}
		return out
	}

	// the pages say the same of a project that is not theirs and of none
	for path, says := range map[string]string{"/": "the library", "/r/lab/maps/": "a board", "/r/lab/secret/": "a board", "/r/lab/none/": "a board", "/r/lab/none/theme.js": "theme", "/r/lab/maps/theme.js": "theme"} {
		if w := x.send("GET", path, ""); w.Code != 200 || w.Body.String() != says {
			t.Errorf("%s: %d %s", path, w.Code, w.Body)
		}
	}
	for _, path := range []string{"/r/lab/maps", "/r/lab/secret", "/r/lab/none"} {
		if w := x.send("GET", path, ""); w.Code != 302 || w.Header().Get("Location") != path+"/" {
			t.Errorf("%s: %d %s", path, w.Code, w.Header().Get("Location"))
		}
	}
	for _, path := range []string{"/api/library", "/api/library/search?q=x", "/r/lab/maps/api/issues", "/r/lab/none/api/issues"} {
		want("", "GET", path, "", 401)
	}
	for _, who := range []string{"dev", "guest"} {
		x.login(who)
	}
	secret, none := want("dev", "GET", "/r/lab/secret/api/issues", "", 403), want("dev", "GET", "/r/lab/none/api/issues", "", 403)
	if fmt.Sprint(secret) != fmt.Sprint(none) {
		t.Errorf("a project that is not theirs is told: %v, %v", secret, none)
	}
	sees := func(who string) string {
		var out []string
		for _, p := range want(who, "GET", "/api/library", "", 200)["projects"].([]any) {
			out = append(out, p.(map[string]any)["path"].(string))
		}
		return strings.Join(out, " ")
	}
	if got := sees("dev"); got != "lab/maps lab/sub/soil" {
		t.Errorf("dev sees %s", got)
	}
	if got := sees("guest"); got != "lab/maps" {
		t.Errorf("guest sees %s", got)
	}
	want("guest", "GET", "/r/lab/sub/soil/api/issues", "", 403)
	want("guest", "GET", "/r/lab/maps/api/issues", "", 200)

	// the project without a board: told to who asks and may see it, and started
	// by who pushes there
	forge.mu.Lock()
	forge.sees["guest"]["lab/plain"], forge.sees["dev"]["lab/plain"] = 0, 30
	forge.mu.Unlock()
	bare := func(who string) string { return fmt.Sprint(want(who, "GET", "/api/library/bare", "", 200)["projects"]) }
	if got := bare("dev"); got != "[map[about:About lab/plain path:lab/plain start:true]]" {
		t.Errorf("dev: without a board: %s", got)
	}
	if got := bare("guest"); got != "[map[about:About lab/plain path:lab/plain start:false]]" {
		t.Errorf("guest: without a board: %s", got)
	}
	want("guest", "POST", "/api/library/start", `{"project":"lab/plain"}`, 403)
	want("dev", "POST", "/api/library/start", `{"project":"lab/secret"}`, 403)
	want("dev", "POST", "/api/library/start", `{"project":"lab/plain"}`, 200)
	if gitIn(t, filepath.Join(root, "lab/plain.git"), "for-each-ref", "refs/board/person") == "" {
		t.Error("the board that was started is not at the forge")
	}
	if got := bare("dev"); got != "[]" {
		t.Errorf("without a board after the start: %s", got)
	}
	want("dev", "GET", "/r/lab/plain/api/issues", "", 200)
	if found, err = disk.List(ctx, false, func(path string, err error) { t.Errorf("%s: %v", path, err) }); err != nil || len(found) != 4 {
		t.Errorf("the list after the start: %v, %v", found, err)
	}
	forge.mu.Lock()
	delete(forge.sees["dev"], "lab/plain")
	forge.mu.Unlock()

	// what one project's settings name is not asked with the server's login
	for _, p := range []string{"GET /api/sync", "POST /api/sync", "GET /api/releases/discover", "GET /api/releases/next", "GET /api/deployments", "GET /api/github-project", "POST /api/remotes/origin/push"} {
		method, path, _ := strings.Cut(p, " ")
		want("dev", method, "/r/lab/maps"+path, "", 403)
	}
	maps, _ := l.shelfAt("/r/lab/maps/")
	if fs := maps.s.boards.cur.b.Config.Forges.List; len(fs) != 1 || fs[0].Project != "1" || fs[0].Host != host {
		t.Errorf("the board knows the forges %+v", fs)
	}
	if st, err := os.Lstat(filepath.Join(maps.p.Dir, "link")); err != nil || !st.Mode().IsRegular() {
		t.Errorf("a link of the repository is one on the server: %v, %v", st, err)
	}

	// a picture of a project that is not theirs is not fetched for them
	hash := strings.Repeat("ab", 16)
	for path, want := range map[string]bool{"lab/maps/uploads/": true, "-/project/1/uploads/": true, "lab/secret/uploads/": false, "-/project/3/uploads/": false, "lab/maps2/uploads/": false} {
		a := &access{library: true, of: "1", path: "lab/maps"}
		if got := a.pictureHere("https://" + host + "/" + path + hash + "/a.png"); got != want {
			t.Errorf("a picture of %s: %v", path, got)
		}
	}

	for raw, want := range map[string]bool{"https://github.com/user-attachments/assets/x": true, "https://github.com/Lab/maps/assets/1/x": true, "https://github.com/lab/secret/assets/1/x": false} {
		if got := (&access{library: true, path: "lab/maps"}).pictureHere(raw); got != want {
			t.Errorf("%s: %v", raw, got)
		}
	}

	// what one writes is at the forge within seconds, in their name
	made := want("guest", "POST", "/r/lab/maps/api/issues", `{"title":"From a guest of the lab"}`, 201)
	id := made["id"].(string)
	if by := made["author"].(map[string]any)["login"]; by != "guest" {
		t.Errorf("written by %v", by)
	}
	origin := filepath.Join(root, "lab/maps.git")
	for i := 0; ; i++ {
		if exec.Command("git", "-C", origin, "rev-parse", "--verify", "-q", "refs/board/issue/"+id).Run() == nil {
			break
		}
		if i == 100 {
			t.Fatalf("not at the forge after 10 s: %s", maps.lateness())
		}
		time.Sleep(100 * time.Millisecond)
	}
	hits := want("dev", "GET", "/api/library/search?q="+url.QueryEscape("guest of the lab"), "", 200)
	if hits["total"] != 1.0 || hits["hits"].([]any)[0].(map[string]any)["project"] != "lab/maps" {
		t.Errorf("a search finds %v", hits)
	}

	// what is new at the forge comes, the settings of the project too
	other := t.TempDir()
	gitIn(t, other, "clone", "-q", origin, "w")
	w := filepath.Join(other, "w")
	if err := os.WriteFile(filepath.Join(w, "new.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, w, "add", ".")
	gitIn(t, w, "commit", "-q", "-m", "new")
	gitIn(t, w, "push", "-q", "origin", "main")
	if err := maps.exchange(ctx, disk, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(maps.p.Dir, "new.txt")); err != nil {
		t.Error("the code at the forge did not come")
	}

	// its releases are its tags, whatever its settings name
	gitIn(t, w, "tag", "-a", "v1.2.3", "-m", "one")
	gitIn(t, w, "push", "-q", "origin", "v1.2.3")
	if err := maps.exchange(ctx, disk, false); err != nil {
		t.Fatal(err)
	}
	if got := want("dev", "GET", "/r/lab/maps/api/releases", "", 200); got["enabled"] != false || len(got["releases"].([]any)) != 1 {
		t.Errorf("releases: %v", got)
	}
	want("dev", "GET", "/r/lab/maps/api/releases/v1.2.3", "", 200)
	want("guest", "GET", "/r/lab/maps/api/releases", "", 403)

	// who only writes texts has a pace, and who pushes has none
	refused := 0
	for range paceFirst + 2 {
		for _, who := range []string{"guest", "dev"} {
			if w := x.send("POST", "/r/lab/maps/api/issues/"+id+"/comments", `{"body":"more"}`, x.jar[who]); w.Code == http.StatusTooManyRequests {
				refused++
				if who == "dev" {
					t.Error("one who pushes is held")
				}
			} else if w.Code != 201 && w.Code != 200 {
				t.Fatalf("%s: %d %s", who, w.Code, w.Body)
			}
		}
	}
	if refused < 2 {
		t.Errorf("%d writes were refused", refused)
	}
	// and nothing at all where only members write
	l.door.members = true
	want("guest", "POST", "/r/lab/maps/api/issues", `{"title":"Not here"}`, 403)
	want("guest", "GET", "/r/lab/maps/api/issues", "", 200)
	want("dev", "POST", "/r/lab/maps/api/issues/"+id+"/comments", `{"body":"mine"}`, 201)
	l.door.members = false

	// a project that the forge does not list any more is gone, and one that
	// has another name is at its new address
	forge.mu.Lock()
	forge.ids[1] = "lab/earth"
	forge.sees["dev"]["lab/earth"] = 20
	forge.mu.Unlock()
	if err := os.Rename(filepath.Join(root, "lab/sub/soil.git"), filepath.Join(root, "lab/earth.git")); err != nil {
		t.Fatal(err)
	}
	if found, err = disk.List(ctx, true, func(string, error) {}); err != nil {
		t.Fatal(err)
	}
	l.put(found, exposed)
	if got := sees("dev"); got != "lab/earth lab/maps lab/plain" { // the last: until the forge is asked again
		t.Errorf("dev sees %s", got)
	}
	want("dev", "GET", "/r/lab/earth/api/issues", "", 200)
	want("dev", "GET", "/r/lab/sub/soil/api/issues", "", 403)

	// a server that starts while the forge is down has its boards, and shows
	// nobody anything
	if known := disk.Known(); len(known) != 4 {
		t.Errorf("known: %v", known)
	}
	forge.mu.Lock()
	forge.down = true
	forge.mu.Unlock()
	l.door.now = func() time.Time { return time.Now().Add(rightsHold + rightsGrace) }
	if out := want("dev", "GET", "/api/library", "", 503); out["code"] != "forge-silent" {
		t.Errorf("the forge is down: %v", out)
	}
}

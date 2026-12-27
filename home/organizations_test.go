package home

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/forge"
)

// lab is a forge with one organization, lab: its API and its git, over
// HTTP. A request that is no read fails the test, and so does a login that
// is not this host's.
type lab struct {
	t    testing.TB
	kind string
	host string
	dir  string // the bare repositories

	mu        sync.Mutex
	repos     []forge.Repository
	before    func(w http.ResponseWriter, r *http.Request) bool // answers in place of the forge
	asked     []string
	issues    map[string][]*labIssue // by the repository's id (forgeissues_test.go)
	unchanged int                    // answers of 304
	left      int                    // of 5000 requests, when it has a limit
}

func newLab(t testing.TB, kind string) *lab {
	f := &lab{t: t, kind: kind, dir: t.TempDir()}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	f.host = strings.TrimPrefix(srv.URL, "http://")
	return f
}

func (f *lab) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	before, repos := f.before, slices.Clone(f.repos)
	f.asked = append(f.asked, r.Method+" "+r.URL.String())
	f.mu.Unlock()
	_, basic, _ := r.BasicAuth()
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ") + r.Header.Get("PRIVATE-TOKEN")
	if token != "secret-"+f.host && basic != "secret-"+f.host {
		f.t.Errorf("%s %s with the login %q %q", r.Method, r.URL, token, basic)
	}
	isGit := strings.Contains(r.URL.Path, ".git/")
	if r.Method != "GET" && !strings.HasSuffix(r.URL.Path, "/fork") && !strings.HasSuffix(r.URL.Path, "/forks") && !(isGit && r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/git-upload-pack")) || r.URL.Query().Get("service") == "git-receive-pack" {
		f.t.Errorf("not a read: %s %s", r.Method, r.URL)
	}
	if before != nil && before(w, r) {
		return
	}
	if isGit && !strings.HasPrefix(r.URL.Path, "/api/") {
		(&cgi.Handler{Path: gitBackend(f.t), Env: []string{"GIT_PROJECT_ROOT=" + f.dir, "GIT_HTTP_EXPORT_ALL=1"}, InheritEnv: []string{"PATH", "HOME"}}).ServeHTTP(w, r)
		return
	}
	answer := func(v any) { _ = json.NewEncoder(w).Encode(v) }
	switch p := r.URL.Path; {
	case p == "/api/v3/user" || p == "/api/v4/user":
		answer(map[string]any{"id": 7, "login": "ana", "username": "ana"})
	case p == "/api/v3/orgs/lab/repos" || p == "/api/v3/orgs/team/repos" || p == "/api/v4/groups/lab/projects":
		out := []map[string]any{}
		for i, x := range repos {
			m := map[string]any{"id": i + 1, "full_name": x.Path, "path_with_namespace": x.Path, "default_branch": x.Branch, "pushed_at": x.Pushed, "last_activity_at": x.Pushed, "archived": x.Archived, "fork": x.Fork, "size": 2048, "statistics": map[string]any{"repository_size": 2 << 20}}
			if x.Fork {
				m["forked_from_project"] = map[string]int{"id": 1}
			}
			if x.ID != "gone" && strings.HasPrefix(x.Path, "team/") == strings.Contains(p, "/team/") {
				out = append(out, m)
			}
		}
		answer(out)
	case r.Method == "POST" && (p == "/api/v3/repos/lab/app/forks" || p == "/api/v4/projects/lab/app/fork"):
		over(f.t, f.dir, "clone", "-q", "--bare", filepath.Join(f.dir, "lab/app.git"), filepath.Join(f.dir, "ana/app.git"))
		answer(map[string]any{"full_name": "ana/app", "path_with_namespace": "ana/app"})
	case strings.HasSuffix(p, "/.git-board.toml"):
		for i, x := range repos {
			if strings.Contains(p, "/repos/"+x.Path+"/") || strings.Contains(p, fmt.Sprintf("/projects/%d/", i+1)) {
				text, err := exec.Command("git", "--git-dir", filepath.Join(f.dir, x.Path+".git"), "show", "HEAD:.git-board.toml").Output()
				if err == nil {
					answer(map[string]string{"encoding": "base64", "content": base64.StdEncoding.EncodeToString(text)})
					return
				}
			}
		}
		http.NotFound(w, r)
	default:
		f.serveIssues(w, r)
	}
}

var gitBackend = func() func(testing.TB) string {
	at := sync.OnceValues(func() (string, error) {
		out, err := exec.Command("git", "--exec-path").Output()
		return filepath.Join(strings.TrimSpace(string(out)), "git-http-backend"), err
	})
	return func(t testing.TB) string {
		p, err := at()
		if err != nil {
			t.Error(err)
		}
		return p
	}
}()

// add puts a repository on the forge: with fill, one with a board. It is
// also a person's clone, at the folder it answers.
func (f *lab) add(path string, fill func(*app.Board)) (work string) {
	f.t.Helper()
	work = filepath.Join(f.t.TempDir(), "work")
	board(f.t, work, cycleOn, func(b *app.Board) {
		if fill != nil {
			fill(b)
		}
	})
	bare := filepath.Join(f.dir, path+".git")
	mkdir(f.t, filepath.Dir(bare))
	over(f.t, work, "clone", "-q", "--bare", work, bare)
	git(f.t, work, "remote", "add", "origin", f.url(path))
	if fill != nil {
		f.send(work, path)
	}
	f.list(forge.Repository{Path: path, Branch: "main", Pushed: "1"})
	return work
}

func (f *lab) url(path string) string { return "http://" + f.host + "/" + path + ".git" }

// send is a person's push of their board.
func (f *lab) send(work, path string) {
	f.t.Helper()
	over(f.t, work, "push", "-q", filepath.Join(f.dir, path+".git"), "refs/board/*:refs/board/*")
}

func (f *lab) list(r forge.Repository) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.repos = append(f.repos, r)
}

// change edits the forge's list.
func (f *lab) change(do func(r []forge.Repository)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	do(f.repos)
}

func (f *lab) answer(before func(w http.ResponseWriter, r *http.Request) bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.before = before
}

// homeAt is a home over root for a person whose git knows the logins.
func homeAt(t testing.TB, root string) *Home {
	t.Helper()
	above := t.TempDir() // a repository there, as a home folder in git can be, sends git elsewhere: it doesn't count
	git(t, above, "init", "-q")
	git(t, above, "config", "url.http://127.0.0.1:1/.insteadOf", "http://")
	h, err := New(Options{Folder: root, Cache: filepath.Join(above, "cache")})
	if err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(t.TempDir(), "gitconfig")
	write(t, config, "[credential]\n\thelper = \"!f() { host=$(sed -n s/^host=//p); echo username=ana; echo password=secret-$host; }; f\"\n[user]\n\tname = ana\n\temail = ana@example.com\n")
	h.Before = append(slices.Clip(h.Before), "GIT_CONFIG_GLOBAL="+config, "GIT_ALLOW_PROTOCOL=http:file",
		"GIT_TEST_ASSUME_DIFFERENT_OWNER=0") // another test may have set it when the environment was read
	return h
}

// isHomes says that home still takes the folder of a repository for its own.
func (f *lab) isHomes(h *Home, path string) bool {
	found, err := h.find(f.t.Context())
	return err == nil && slices.ContainsFunc(found.Repos, func(r Repo) bool { return r.made && r.Path == f.host+"/"+path })
}

// addTo adds the forge's organization, as a person does.
func (f *lab) addTo(h *Home, name ...string) *Adding {
	f.t.Helper()
	o, err := ParseOrganization(f.host+"/"+strings.Join(append(name, "lab")[:1], ""), f.kind)
	if err != nil {
		f.t.Fatal(err)
	}
	a, err := h.LookAt(f.t.Context(), o, nil)
	if err != nil {
		f.t.Fatal(err)
	}
	if err := h.Add(f.t.Context(), a, nil); err != nil {
		f.t.Fatal(err)
	}
	return a
}

// repositories are the rows, a line each, with the host as HOST.
func (f *lab) rowsOf(h *Home) string {
	f.t.Helper()
	r, err := h.Look(f.t.Context(), nil)
	if err != nil {
		f.t.Fatal(err)
	}
	var out []string
	for _, x := range r.Repositories {
		out = append(out, strings.TrimSpace(fmt.Sprintf("%s | %s, %d open | %s", x.Path, x.State, x.Open, x.Reason)))
	}
	return strings.ReplaceAll(strings.Join(out, "\n"), f.host, "HOST")
}

// over is git between two folders: this process is sealed (app.SealGit).
func over(t testing.TB, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_ALLOW_PROTOCOL=file")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v, %s", args, err, out)
	}
}

// person makes ana the one who writes in a clone.
func person(ctx context.Context, b *app.Board) error {
	p, err := b.People.New(ctx, "ana", "")
	if err == nil {
		err = b.People.Adopt(ctx, string(p.ID))
		b.Issues.Me, b.People.Me = p.ID, p.ID
	}
	return err
}

func same(t testing.TB, when, got, want string) {
	t.Helper()
	if got = strings.TrimSpace(got); got != strings.TrimSpace(want) {
		t.Errorf("%s:\n%s\nwant:\n%s", when, got, strings.TrimSpace(want))
	}
}

// folders are the repositories under root.
func folders(t testing.TB, root, host string) string {
	t.Helper()
	f, err := Find(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, r := range f.Repos {
		out = append(out, strings.ReplaceAll(r.Path, host, "HOST"))
	}
	return strings.Join(out, "\n")
}

// noLogin fails when a file under dirs has the login of the forge.
func (f *lab) noLogin(dirs ...string) {
	f.t.Helper()
	secret, basic := "secret-"+f.host, base64.StdEncoding.EncodeToString([]byte("oauth2:secret-"+f.host))
	for _, dir := range dirs {
		_ = filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
			if err == nil && e.Type().IsRegular() {
				if data, _ := os.ReadFile(p); strings.Contains(string(data), secret) || strings.Contains(string(data), basic) {
					f.t.Errorf("the login is in %s", p)
				}
			}
			return nil
		})
	}
}

// Adding an organization says first what it will do, and writes nothing
// before; a name from a forge is a folder only when it is safe; what is
// there is left as it is; and taking it out keeps what is the person's.
func TestAddOrganization(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx, root := t.Context(), t.TempDir()
	f := newLab(t, "gitlab")
	f.add("lab/App", func(b *app.Board) { issue(t, b, "Draw the map") })
	f.add("lab/sub/plain", nil)
	mine := f.add("lab/mine", nil)
	if err := os.Rename(mine, filepath.Join(root, "my-clone")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"lab/../up", "lab/.git", "lab/-x", "lab/app", "lab/\x1b[31mred", "other/x", "lab/links/x", "lab/taken", "lab/App/inner", "lab/.github"} {
		f.list(forge.Repository{Path: name, Branch: "main"})
	}
	f.list(forge.Repository{Path: "lab/old", Archived: true})
	f.list(forge.Repository{Path: "lab/fork", Fork: true})
	outside := t.TempDir()
	mkdir(t, root, f.host, "lab")
	write(t, filepath.Join(root, f.host, "lab", "taken"), "mine")
	if err := os.Symlink(outside, filepath.Join(root, f.host, "lab", "links")); err != nil {
		t.Fatal(err)
	}
	h := homeAt(t, root)
	o, err := ParseOrganization("https://"+f.host+"/lab/", "gitlab")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseOrganization(f.host+"/lab", ""); app.Classify(err) != app.Usage {
		t.Errorf("a host of no known kind: %v", err)
	}
	before := snapshot(t, root)
	a, err := h.LookAt(ctx, o, nil)
	if err != nil {
		t.Fatal(err)
	}
	// app and plain; and fork, whose forge does not answer for it. inner is
	// counted too: it is in app, which is not there yet
	if got := fmt.Sprint(a.Total, a.Boards, a.Archived, a.Forks, a.Here, a.Folders, len(a.Refused)); got != "15 1 1 1 1 4 9" {
		t.Errorf("it would do: %s, %q", got, a.Refused)
	}
	sameFiles(t, before, root)
	if _, got, _ := h.organizations(); len(got) > 0 {
		t.Errorf("added before a yes: %v", got)
	}

	// stopped on the way, the next one goes on
	stopped, stop := context.WithCancel(ctx)
	defer stop()
	if err := h.Add(stopped, a, func(int, int) {
		stop()
		// each is known as it is made: a kill forgets none
		if got := h.list(a.l.Organization); !slices.ContainsFunc(got.Repos, func(r *listedRepo) bool { return r.Made != "" }) {
			t.Error("a folder is made, and not known")
		}
	}); !errors.Is(err, context.Canceled) {
		t.Errorf("stopped: %v", err)
	}
	if err := h.Add(ctx, a, nil); app.Classify(err) != app.Usage {
		t.Errorf("an old yes: %v", err)
	}
	if _, err := h.LookAt(ctx, o, nil); app.Classify(err) != app.Usage {
		t.Errorf("added twice: %v", err)
	}
	_, all, _ := h.organizations()
	if err := h.makeFolders(ctx, h.list(all[0]), nil); err != nil {
		t.Fatal(err)
	}
	same(t, "the folders", folders(t, root, f.host), "HOST/lab/App\nHOST/lab/fork\nHOST/lab/sub/plain\nmy-clone")
	same(t, "the rows", f.rowsOf(h), `HOST/lab/-x | listed, 0 open | no folder: its name starts with -, as an option does
HOST/lab/../up | listed, 0 open | no folder: its name is not one that an address can hold
HOST/lab/.git | listed, 0 open | no folder: a folder can't be called .git
HOST/lab/.github | listed, 0 open | no folder: home does not look in a folder called .github
HOST/lab/App | no-board, 0 open | no board on its forge
HOST/lab/App/inner | listed, 0 open | no folder: HOST/lab/App is a repository: home makes no folder in one
HOST/lab/[31mred | listed, 0 open | no folder: its name is not one that an address can hold
HOST/lab/app | listed, 0 open | no folder: its name differs from lab/App by capitals only
HOST/lab/fork | no-board, 0 open | no board on its forge
HOST/lab/links/x | listed, 0 open | no folder: HOST/lab/links is a link: home makes no folder behind one
HOST/lab/old | listed, 0 open |
HOST/lab/sub/plain | no-board, 0 open | no board on its forge
HOST/lab/taken | listed, 0 open | no folder: something else is at HOST/lab/taken: it is left as it is
HOST/other/x | listed, 0 open | no folder: it is not in HOST/lab
my-clone | read, 0 open |`)
	if entries, _ := os.ReadDir(outside); len(entries) > 0 {
		t.Errorf("behind the link: %v", entries)
	}
	if data, _ := os.ReadFile(filepath.Join(root, f.host, "lab", "taken")); string(data) != "mine" {
		t.Errorf("the file in the way: %q", data)
	}
	f.noLogin(root, h.o.Cache, filepath.Dir(app.GlobalPath()))

	// what is the person's stays: a file, code, an issue that was not sent
	lab := filepath.Join(root, f.host, "lab")
	write(t, filepath.Join(lab, "fork", "notes.txt"), "mine")
	b, err := app.Open(ctx, filepath.Join(lab, "App"), app.Options{Who: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := person(ctx, b); err != nil {
		t.Fatal(err)
	}
	b.Close()
	would, err := h.Remove(ctx, o.Place, false, nil)
	if err != nil || would.Folders != 1 || len(would.Kept) != 2 {
		t.Errorf("it would remove %+v, %v", would, err)
	}
	if got := folders(t, root, f.host); !strings.Contains(got, "plain") {
		t.Errorf("removed before a yes: %s", got)
	}
	// home knows what it makes: anything else keeps the folder
	plain := filepath.Join(lab, "sub", "plain")
	head := strings.TrimSpace(gitOut(t, lab, "", "--git-dir="+filepath.Join(f.dir, "lab/sub/plain.git"), "rev-parse", "HEAD"))
	over(t, plain, "fetch", "-q", "--no-write-fetch-head", filepath.Join(f.dir, "lab/sub/plain.git"), "HEAD")
	for name, c := range map[string]struct{ do, undo func() }{
		"a setting":              {func() { git(t, plain, "config", "core.sshCommand", "mine") }, func() { git(t, plain, "config", "--unset", "core.sshCommand") }},
		"a commit on no branch":  {func() { write(t, filepath.Join(plain, ".git/HEAD"), head+"\n") }, func() { write(t, filepath.Join(plain, ".git/HEAD"), "ref: refs/heads/main\n") }},
		"a ref of their own":     {func() { git(t, plain, "update-ref", "refs/wip/mine", head) }, func() { git(t, plain, "update-ref", "-d", "refs/wip/mine") }},
		"a packed one":           {func() { git(t, plain, "update-ref", "refs/wip/mine", head); git(t, plain, "pack-refs", "--all") }, func() { git(t, plain, "update-ref", "-d", "refs/wip/mine") }},
		"a ref beside the board": {func() { git(t, plain, "update-ref", "refs/board/reset", head) }, func() { git(t, plain, "update-ref", "-d", "refs/board/reset") }},
		"a log of a check":       {func() { write(t, filepath.Join(plain, ".git/git-board/ci/log"), "x") }, func() { _ = os.RemoveAll(filepath.Join(plain, ".git/git-board")) }},
		"a board that is open":   {func() { write(t, filepath.Join(plain, ".git/git-board/server.json"), "{}") }, func() { _ = os.RemoveAll(filepath.Join(plain, ".git/git-board")) }},
		"a server.json of theirs": {func() {
			write(t, filepath.Join(plain, ".git/git-board/server.json"), "{}")
			h.o.Runs = func(string) bool { return false }
		}, func() { _ = os.RemoveAll(filepath.Join(plain, ".git/git-board")); h.o.Runs = nil }},
		"an info/refs of theirs": {func() { write(t, filepath.Join(plain, ".git/info/refs"), "mine\n") }, func() { _ = os.RemoveAll(filepath.Join(plain, ".git/info")) }},
	} {
		c.do()
		if got, err := h.Remove(ctx, o.Place, false, nil); err != nil || got.Folders != 0 || len(got.Kept) != 3 || strings.Contains(name, "packed") && !strings.Contains(fmt.Sprint(got.Kept), "refs/wip/mine") {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
		c.undo()
	}
	// a file written after the look that said it is home's
	l := h.list(all[0])
	r := l.Repos[slices.IndexFunc(l.Repos, func(r *listedRepo) bool { return r.Path == "lab/sub/plain" })]
	disk, err := os.OpenRoot(l.Root)
	if err != nil {
		t.Fatal(err)
	}
	defer disk.Close()
	write(t, filepath.Join(plain, "notes.txt"), "mine")
	if why, err := h.drop(ctx, disk, r.Made, r); err != nil || why != "it has files" {
		t.Errorf("a file that came after the look: %q, %v", why, err)
	}
	if err := os.Remove(filepath.Join(plain, "notes.txt")); err != nil {
		t.Errorf("a file that came after the look is gone: %v", err)
	}
	// and one that came in the hidden folder, at the last moment
	gone := filepath.Join(l.Root, filepath.FromSlash(aside(r.Made, "gone", r.ID)))
	write(t, filepath.Join(gone, "notes.txt"), "mine")
	if why, err := h.clear(disk, r.Made, r.ID); err != nil || why == "" {
		t.Errorf("a file at the last moment: %q, %v", why, err)
	}
	if err := os.RemoveAll(gone); err != nil {
		t.Fatal(err)
	}
	// a folder that can't be looked at stays, and its organization too
	config := filepath.Join(plain, ".git", "objects")
	if err := os.Rename(config, config+"-x"); err != nil {
		t.Fatal(err)
	}
	write(t, config, "broken")
	if err := os.Rename(config+"-x", filepath.Join(outside, "objects")); err != nil {
		t.Fatal(err)
	}
	if got, err := h.Remove(ctx, o.Place, true, nil); err != nil || got.Stays == "" || len(got.Kept) != 3 || len(h.Places()) != 1 {
		t.Errorf("one that is broken: %+v, %v, %v", got, err, h.Places())
	}
	if err := errors.Join(os.Remove(config), os.Rename(filepath.Join(outside, "objects"), config)); err != nil {
		t.Fatal(err)
	}
	// what waits for another home reads the organizations after it
	release, err := h.alone(ctx, "refreshes lab")
	if err != nil {
		t.Fatal(err)
	}
	if got := h.busy().Error(); !strings.HasPrefix(got, "another git board home of yours refreshes lab since ") || !strings.Contains(got, "Ctrl-C") {
		t.Errorf("who waits hears: %s", got)
	}
	past, end := context.WithCancel(ctx)
	end()
	if _, err := h.Refresh(past, "github.com/none", nil); !errors.Is(err, context.Canceled) {
		t.Errorf("a refresh reads before its turn: %v", err)
	}
	if _, err := h.Remove(past, "github.com/none", true, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("a removal reads before its turn: %v", err)
	}
	release()
	git(t, plain, "gc", "-q") // whose files are nobody's
	git(t, plain, "update-server-info")
	write(t, filepath.Join(plain, ".git/git-board/server.json"), `{"url":"http://127.0.0.1:1","pid":1}`) // of a server that was killed
	h.o.Runs = func(gitDir string) bool { return gitDir != filepath.Join(plain, ".git") }
	did, err := h.Remove(ctx, o.Place, true, nil)
	if err != nil || fmt.Sprint(did) != fmt.Sprint(would) {
		t.Errorf("it removed %+v, %v", did, err)
	}
	same(t, "after it", folders(t, root, f.host), "HOST/lab/App\nHOST/lab/fork\nmy-clone")
	for _, k := range did.Kept {
		if !strings.Contains(k.Why, "files") && !strings.Contains(k.Why, "not sent") {
			t.Errorf("kept: %+v", k)
		}
	}
	if _, err := os.Stat(filepath.Join(lab, "sub")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a folder that home made on the way: %v", err)
	}
}

// A refresh brings what the forges have: to the folders that home made,
// and to its own copies beside the clones of a person, in which nothing
// changes and nothing runs.
func TestRefresh(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx, root := t.Context(), t.TempDir()
	f := newLab(t, "github")
	var taken string
	app1 := f.add("lab/app", func(b *app.Board) {
		issue(t, b, "Draw the map")
		taken = issue(t, b, "Taken away")
	})
	other := f.add("lab/both", func(b *app.Board) { issue(t, b, "Here and there") })
	f.add("lab/plain", nil)
	clone := filepath.Join(root, "both")
	over(t, root, "clone", "-q", other, clone)
	over(t, other, "push", "-q", clone, "refs/board/*:refs/board/*")
	git(t, clone, "config", "remote.origin.url", f.url("lab/both"))
	h := homeAt(t, root)
	f.addTo(h)
	refresh := func(want string) {
		t.Helper()
		got, err := h.Refresh(ctx, "", nil)
		if err != nil || len(got) != 1 {
			t.Fatalf("refresh: %+v, %v", got, err)
		}
		same(t, "refresh", fmt.Sprintf("%d boards, %d moved, %d failed, %s", got[0].Boards, got[0].Moved, got[0].Failed, strings.ReplaceAll(got[0].Problem, f.host, "HOST")), want)
	}
	refresh("2 boards, 2 moved, 0 failed,")
	same(t, "the rows", f.rowsOf(h), `HOST/lab/app | read, 2 open |
HOST/lab/plain | no-board, 0 open | no board on its forge
both | read, 1 open |`)
	made := filepath.Join(root, f.host, "lab", "app")
	// its settings came without the code: the cycle is on. Git-board itself
	// reads it all there, offline
	b, err := app.Open(ctx, made, app.Options{})
	if err != nil || !b.CycleOn() {
		t.Errorf("the settings of a folder without code: %v", err)
	}
	b.Close()

	// both sides change, in a clone whose config is hostile
	b, err = app.Open(ctx, clone, app.Options{Who: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := person(ctx, b); err != nil {
		t.Fatal(err)
	}
	issue(t, b, "Only here")
	b.Close()
	b, err = app.Open(ctx, other, app.Options{Who: true})
	if err != nil {
		t.Fatal(err)
	}
	issue(t, b, "Only there")
	b.Close()
	f.send(other, "lab/both")
	ran := filepath.Join(t.TempDir(), "ran")
	for _, kv := range [][2]string{{"core.sshCommand", "touch " + ran}, {"core.fsmonitor", "touch " + ran}, {"http.proxy", "http://127.0.0.1:1"},
		{"credential.helper", "!touch " + ran}, {"uploadpack.packObjectsHook", "touch " + ran}, {"url.http://127.0.0.1:1/.insteadOf", "http://" + f.host + "/"}} {
		git(t, clone, "config", kv[0], kv[1])
	}
	write(t, filepath.Join(clone, ".git/hooks/reference-transaction"), "#!/bin/sh\ntouch "+ran+"\n")
	_ = os.Chmod(filepath.Join(clone, ".git/hooks/reference-transaction"), 0o755)
	before := snapshot(t, clone)
	asked := len(f.asked)
	git(t, app1, "update-ref", "-d", "refs/board/issue/"+taken) // on the forge too, as board reset does
	over(t, filepath.Join(f.dir, "lab/app.git"), "update-ref", "-d", "refs/board/issue/"+taken)
	refresh("2 boards, 2 moved, 0 failed,")
	for _, x := range f.asked[asked:] {
		if strings.Contains(x, "plain") {
			t.Errorf("a repository without a board is asked again the same day: %s", x)
		}
	}
	rows := `HOST/lab/app | read, 1 open |
HOST/lab/plain | no-board, 0 open | no board on its forge
both | read, 3 open | 1 issue has news that your clone does not have`
	same(t, "both sides changed", f.rowsOf(h), rows)
	sameFiles(t, before, clone)
	if _, err := os.Stat(ran); err == nil {
		t.Error("something that the clone names ran")
	}

	// a forge that doesn't answer well: what was read stays, and the page
	// says why
	for name, c := range map[string]struct {
		answer func(w http.ResponseWriter, r *http.Request) bool
		why    string
	}{
		"rate limit": {func(w http.ResponseWriter, r *http.Request) bool {
			w.Header().Set("Retry-After", "3600")
			w.WriteHeader(429)
			return true
		}, "GitHub's rate limit: wait until "},
		"login refused": {func(w http.ResponseWriter, r *http.Request) bool { w.WriteHeader(401); return true }, "HOST refuses the login"},
		"not found": {func(w http.ResponseWriter, r *http.Request) bool {
			if strings.HasSuffix(r.URL.Path, "/user") {
				return false
			}
			w.WriteHeader(404)
			return true
		}, "HOST/lab: no organization"},
		"half a page": {func(w http.ResponseWriter, r *http.Request) bool {
			if !strings.HasSuffix(r.URL.Path, "/repos") {
				return false
			}
			fmt.Fprint(w, `[{"id":1,"full_name":"lab/app"},{"id"`)
			return true
		}, "github: GET http://HOST/api/v3/orgs/lab/repos"},
	} {
		f.answer(c.answer)
		got, err := h.Refresh(ctx, "", nil)
		if err != nil || !strings.HasPrefix(strings.ReplaceAll(got[0].Problem, f.host, "HOST"), c.why) || got[0].Since.IsZero() {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
		same(t, name, f.rowsOf(h), rows)
	}
	// git's part alone fails, and a redirect to another host gets no login
	away := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		t.Errorf("asked after a redirect: %s %v", r.URL, r.Header)
	}))
	defer away.Close()
	f.answer(func(w http.ResponseWriter, r *http.Request) bool {
		if !strings.Contains(r.URL.Path, "both.git") {
			return false
		}
		http.Redirect(w, r, away.URL+r.URL.String(), http.StatusFound)
		return true
	})
	refresh("2 boards, 0 moved, 1 failed,")
	if got := f.rowsOf(h); !strings.Contains(got, "both | read, 3 open | 1 issue has news that your clone does not have; not refreshed: ") {
		t.Errorf("one that fails: %s", got)
	}
	f.answer(nil)

	// eight that say no in a row are eight answers; silence is not
	for _, c := range []struct {
		err  error
		want int
	}{{errors.New("not found"), 40}, {fmt.Errorf("%w: x", app.ErrSilent), 40 - 1}} {
		n := 0
		_ = h.eachOf(ctx, 40, nil, func(int) error { h.mu.Lock(); defer h.mu.Unlock(); n++; return c.err })
		if c.want == 40 && n != 40 || c.want < 40 && n >= 40 {
			t.Errorf("%v: %d of 40 were asked", c.err, n)
		}
	}

	// on the forge: one renamed, one gone, one new. A folder that was
	// deleted by hand comes back
	if err := os.RemoveAll(filepath.Join(root, f.host, "lab", "app")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(f.dir, "lab/app.git"), filepath.Join(f.dir, "lab/atlas.git")); err != nil {
		t.Fatal(err)
	}
	f.change(func(r []forge.Repository) { r[0].Path, r[1].Path, r[2].ID = "lab/atlas", "lab/two", "gone" })
	if err := os.Rename(filepath.Join(f.dir, "lab/both.git"), filepath.Join(f.dir, "lab/two.git")); err != nil {
		t.Fatal(err)
	}
	f.add("lab/new", nil)
	refresh("2 boards, 1 moved, 0 failed,")
	same(t, "on the forge", f.rowsOf(h), `HOST/lab/atlas | read, 1 open |
HOST/lab/new | no-board, 0 open | no board on its forge
HOST/lab/plain | no-board, 0 open | no board on its forge; not in the list of HOST any more: deleted, or your login can't read it
both | read, 3 open | 1 issue has news that your clone does not have; it is called HOST/lab/two now: git remote set-url origin http://HOST/lab/two.git`)
	sameFiles(t, before, clone)

	// what is not sent from a folder of home's is not lost, and what comes
	// from the forge is joined
	made = filepath.Join(root, f.host, "lab", "atlas")
	b, err = app.Open(ctx, made, app.Options{Who: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := person(ctx, b); err != nil {
		t.Fatal(err)
	}
	issue(t, b, "Written offline")
	b.Close()
	b, err = app.Open(ctx, app1, app.Options{Who: true})
	if err != nil {
		t.Fatal(err)
	}
	issue(t, b, "Written elsewhere")
	b.Close()
	f.send(app1, "lab/atlas")
	who := gitOut(t, made, "", "config", "--local", "board.me")
	refresh("2 boards, 1 moved, 0 failed,")
	if me := gitOut(t, made, "", "config", "--local", "board.me"); me != who || who == "" {
		t.Errorf("who you are after a refresh: %q, before it %q", me, who)
	}
	if got := f.rowsOf(h); !strings.Contains(got, "HOST/lab/atlas | read, 3 open |") {
		t.Errorf("both joined: %s", got)
	}

	// the code: stopped on the way, then again
	f.answer(func(w http.ResponseWriter, r *http.Request) bool {
		if strings.Contains(r.URL.Path, ".git/") {
			w.WriteHeader(500)
			return true
		}
		return false
	})
	if _, err := h.Get(ctx, f.host+"/lab/atlas"); err == nil {
		t.Error("got the code of a forge that fails")
	}
	f.answer(nil)
	git(t, made, "config", "board.me", "me") // who they said they are stays
	dir, err := h.Get(ctx, f.host+"/lab/atlas")
	if err != nil || dir != made {
		t.Fatalf("get: %s, %v", dir, err)
	}
	if got := gitOut(t, made, "", "status", "--short", "--branch"); strings.TrimSpace(got) != "## main...origin/main" {
		t.Errorf("after get: %s", got)
	}
	if got := f.rowsOf(h); !strings.Contains(got, "HOST/lab/atlas | read, 3 open |") {
		t.Errorf("after get: %s", got)
	}
	if me := strings.TrimSpace(gitOut(t, made, "", "config", "--local", "board.me")); me != "me" {
		t.Errorf("who you are after get: %q", me)
	}
	if _, err := h.Get(ctx, f.host+"/lab/atlas"); app.Classify(err) != app.Usage {
		t.Errorf("got twice: %v", err)
	}

	// a forge that hangs holds no other, and a person can stop it
	g := newLab(t, "gitlab")
	g.add("lab/slow", nil)
	g.addTo(h)
	g.answer(func(_ http.ResponseWriter, r *http.Request) bool { <-r.Context().Done(); return true })
	stopped, stop := context.WithCancel(ctx)
	defer stop()
	_, err = h.Refresh(stopped, "", func(place string, done, total int) {
		if place == f.host+"/lab" && done == total {
			stop()
		}
	})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("stopped: %v", err)
	}
	if got := f.rowsOf(h); !strings.Contains(got, "lab/atlas | read") || !strings.Contains(got, "lab/slow | no-board") {
		t.Errorf("after a stop: %s", got)
	}
	f.noLogin(root, h.o.Cache, filepath.Dir(app.GlobalPath()))
}

// A name that another repository takes on the forge mixes no two boards:
// each folder that home made has the board of its origin and no other,
// and a clone that can be of either is left alone.
func TestReusedNames(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx, root := t.Context(), t.TempDir()
	f := newLab(t, "github")
	for _, name := range []string{"a", "x", "y", "e", "g"} {
		f.add("lab/"+name, func(b *app.Board) { issue(t, b, "Of "+name) })
	}
	clone := func(name, at string) {
		mkdir(t, root, filepath.Dir(at))
		over(t, root, "clone", "-q", filepath.Join(f.dir, "lab", name+".git"), filepath.Join(root, at))
		git(t, filepath.Join(root, at), "config", "remote.origin.url", f.url("lab/"+name))
	}
	clone("e", f.host+"/lab/e") // a person's, in the place that home would use
	h := homeAt(t, root)
	f.addTo(h)
	refresh := func() string {
		t.Helper()
		got, err := h.Refresh(ctx, "", nil)
		if err != nil || got[0].Problem != "" || got[0].Failed > 0 {
			t.Fatalf("refresh: %+v, %v", got, err)
		}
		// the rule that no push sends one's issues to another
		for _, r := range h.list(Organization{Place: f.host + "/lab", Folder: h.o.Folder}).Repos {
			if r.Made == "" {
				continue
			}
			made := filepath.Join(root, filepath.FromSlash(r.Made), ".git")
			origin := originOf(made)
			if origin == "" {
				continue
			}
			ids := func(dir string) string {
				return gitOut(t, root, "", "--git-dir="+dir, "for-each-ref", "--format=%(refname)", "refs/board/issue")
			}
			if a, b := ids(made), ids(filepath.Join(f.dir, strings.TrimPrefix(origin, f.host+"/")+".git")); a != b {
				t.Errorf("%s has the issues\n%sand its origin %s\n%s", r.Made, a, origin, b)
			}
		}
		return f.rowsOf(h)
	}
	refresh()
	// who a person said they are in home's folders, written by git after the
	// origin, outlasts each refresh, a rename and a swap
	for _, name := range []string{"a", "x", "y"} {
		git(t, filepath.Join(root, f.host, "lab", name), "config", "board.me", "me-in-"+name)
	}
	refresh()

	rename := func(from, to string) {
		t.Helper()
		if err := os.Rename(filepath.Join(f.dir, "lab", from+".git"), filepath.Join(f.dir, "lab", to+".git")); err != nil {
			t.Fatal(err)
		}
		f.change(func(all []forge.Repository) {
			for i := range all {
				if all[i].Path == "lab/"+from && all[i].ID != "gone" {
					all[i].Path = "lab/" + to
				}
			}
		})
	}
	rename("a", "c")
	f.add("lab/a", func(b *app.Board) { issue(t, b, "Of the new a"); issue(t, b, "Of it too") })
	rename("x", "z")
	rename("y", "x")
	rename("z", "y")
	rename("e", "f")
	f.add("lab/e", func(b *app.Board) { issue(t, b, "Of the new e"); issue(t, b, "Of it too") })
	f.change(func(all []forge.Repository) { all[4].ID = "gone" })
	if err := os.RemoveAll(filepath.Join(f.dir, "lab/g.git")); err != nil {
		t.Fatal(err)
	}
	f.add("lab/g", func(b *app.Board) { issue(t, b, "Of the new g") })
	clone("a", "later") // home knows it from no time before
	// before a refresh knows of it, a person opens their clone from home
	for _, r := range h.last.found.Repos {
		if err := h.CatchUp(ctx, r); err != nil {
			t.Errorf("%s: %v", r.Path, err)
		}
	}
	issues := func(dir string) string {
		return gitOut(t, root, "", "--git-dir="+dir, "for-each-ref", "--format=%(refname)", "refs/board", "refs/board-remotes/git-board-home")
	}
	if a, b := issues(filepath.Join(root, f.host, "lab/e/.git")), issues(filepath.Join(f.dir, "lab/f.git")); a != b {
		t.Errorf("the clone has\n%sand its repository\n%s", a, b)
	}
	want := `HOST/lab/a | read, 2 open |
HOST/lab/c | read, 1 open |
HOST/lab/e | read, 1 open | it is called HOST/lab/f now, and HOST/lab/e is another repository. Before you push or pull: git remote set-url origin http://HOST/lab/f.git
HOST/lab/e (on HOST) | listed, 0 open | no folder: the one at HOST/lab/e is of another repository. Move or delete that one, then refresh
HOST/lab/g | read, 1 open | not in the list of HOST any more: deleted, or your login can't read it, and HOST/lab/g is another repository now
HOST/lab/g (on HOST) | listed, 0 open | no folder: the one at HOST/lab/g is of another repository. Move or delete that one, then refresh
HOST/lab/x | read, 1 open |
HOST/lab/y | read, 1 open |
later | no-board, 0 open | no board here yet: open it to look on origin; nothing is fetched for it: HOST/lab/a was the name of another repository before, and this clone can be of either. If it is of the one called HOST/lab/c now, set its origin to that: git remote set-url origin http://HOST/lab/c.git`
	same(t, "the names were taken", refresh(), want)
	same(t, "again", refresh(), want)
	if o := originOf(filepath.Join(root, f.host, "lab/g/.git")); o != "" {
		t.Errorf("one that is gone sends to another: %s", o)
	}
	for name, was := range map[string]string{"c": "a", "y": "x", "x": "y"} {
		if me := strings.TrimSpace(gitOut(t, filepath.Join(root, f.host, "lab", name), "", "config", "--local", "board.me")); me != "me-in-"+was {
			t.Errorf("who you are in %s: %q", name, me)
		}
	}
	// stopped between two names of a swap, the next refresh ends it
	l := h.list(Organization{Place: f.host + "/lab", Folder: h.o.Folder})
	r := l.Repos[slices.IndexFunc(l.Repos, func(r *listedRepo) bool { return r.Path == "lab/x" })]
	at := func(p string) string { return filepath.Join(l.Root, filepath.FromSlash(p)) }
	if err := os.Rename(at(r.Made), at(aside(r.Made, "move", r.ID))); err != nil {
		t.Fatal(err)
	}
	same(t, "after a stop", refresh(), want)
	// stopped after it wrote an origin: the folder is home's all the same,
	// as what it was about to write is kept before
	l = h.list(l.Organization)
	r = l.Repos[slices.IndexFunc(l.Repos, func(r *listedRepo) bool { return r.Path == "lab/x" })]
	r.Config, r.Coming = "what it was", r.Config
	if err := h.save(l); err != nil {
		t.Fatal(err)
	}
	if got := refresh(); got != want || !f.isHomes(h, "lab/x") {
		t.Errorf("after a stop in a write: %s", got)
	}
	// stopped with the new config beside the old one: the write is made again
	l = h.list(l.Organization)
	r = l.Repos[slices.IndexFunc(l.Repos, func(r *listedRepo) bool { return r.Path == "lab/x" })]
	next, _ := os.ReadFile(at(r.Made + "/.git/config"))
	git(t, at(r.Made), "config", "remote.origin.url", "http://"+f.host+"/lab/old.git")
	old, _ := os.ReadFile(at(r.Made + "/.git/config"))
	write(t, at(r.Made+"/.git/config.lock"), string(next))
	r.Config, r.Coming = configMark(string(old)), configMark(string(next))
	if err := h.save(l); err != nil {
		t.Fatal(err)
	}
	same(t, "after a stop before the rename", refresh(), want)
	if now, _ := os.ReadFile(at(r.Made + "/.git/config")); string(now) != string(next) {
		t.Errorf("the origin was not set again: %s", now)
	}
	disk, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer disk.Close()
	config, _ := os.ReadFile(at(r.Made + "/.git/config"))
	stopped := errors.New("stopped")
	if err := writeOrigin(disk, r.Made, "https://elsewhere.example/x.git", func(string) error { return stopped }); err != stopped {
		t.Errorf("a write before its mark is kept: %v", err)
	}
	if now, _ := os.ReadFile(at(r.Made + "/.git/config")); string(now) != string(config) {
		t.Errorf("written before its mark is kept: %s", now)
	}
	// two names change hands after the list was read: what came by them is
	// in no board until a list says whose it is
	var once sync.Once
	f.answer(func(_ http.ResponseWriter, r *http.Request) bool {
		if strings.Contains(r.URL.Path, ".git/") {
			once.Do(func() { rename("c", "z"); rename("f", "c"); rename("z", "f") })
		}
		return false
	})
	got, err := h.Refresh(ctx, "", nil)
	if err != nil || got[0].Failed != 2 {
		t.Errorf("names that changed meanwhile: %+v, %v", got, err)
	}
	if rows := f.rowsOf(h); !strings.Contains(rows, "HOST/lab/c | read, 1 open | ") || !strings.Contains(rows, "HOST/lab/e | read, 1 open | ") {
		t.Errorf("one holds the other's: %s", rows)
	}
	// home's copy joins nothing of it later either, when the clone moves
	b, err := app.Open(ctx, filepath.Join(root, f.host, "lab/e"), app.Options{Who: true})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if err := person(ctx, b); err != nil {
		t.Fatal(err)
	}
	issue(t, b, "More")
	if rows := f.rowsOf(h); !strings.Contains(rows, "HOST/lab/e | read, 2 open | ") {
		t.Errorf("home's copy took the other's: %s", rows)
	}
	f.answer(nil)
	refresh()
	// one that moved to another organization of the folder takes its folder
	// with it, and who you are there
	f.add("team/other", nil)
	f.addTo(h, "team")
	if err := os.Rename(filepath.Join(f.dir, "lab/x.git"), filepath.Join(f.dir, "team/x.git")); err != nil {
		t.Fatal(err)
	}
	f.change(func(all []forge.Repository) {
		all[slices.IndexFunc(all, func(r forge.Repository) bool { return r.Path == "lab/x" })].Path = "team/x"
	})
	for range 2 {
		if rows := refresh(); strings.Contains(rows, "HOST/lab/x") || !strings.Contains(rows+"\n", "HOST/team/x | read, 1 open |\n") {
			t.Errorf("moved to another organization: %s", rows)
		}
	}
	if me := strings.TrimSpace(gitOut(t, filepath.Join(root, f.host, "team/x"), "", "config", "--local", "board.me")); me != "me-in-y" {
		t.Errorf("who you are in it: %q", me)
	}
	if left, _ := filepath.Glob(filepath.Join(root, f.host, "lab", ".git-board-*")); len(left) > 0 {
		t.Errorf("left after a stop: %v", left)
	}
}

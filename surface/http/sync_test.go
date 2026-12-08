package httpapi

import (
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/guilbep/git-board/app"
)

// The git remotes at once, a whole sync in the background, its steps as
// progress events, one run at a time; the project's numbers.
func TestSyncAndRemotes(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	dir, _ := newBoard(t)
	origin := filepath.Join(t.TempDir(), "origin.git")
	gitRun(t, "", "init", "-q", "--bare", origin)
	gitRun(t, dir, "remote", "add", "origin", origin)
	a := newAPI(t, dir)

	st := want[syncRes](t, a.do("GET", "/api/sync", nil), 200)
	if len(st.Remotes) != 1 || st.Remotes[0] != "origin" || st.Run != nil {
		t.Fatalf("GET /api/sync = %+v", st)
	}
	r := want[remoteRes](t, a.do("POST", "/api/remotes/origin/push", nil), 200)
	if r.Action != "push" {
		t.Fatalf("push = %+v", r)
	}
	r = want[remoteRes](t, a.do("POST", "/api/remotes/origin/fetch", nil), 200)
	if r.Waiting == nil || r.Issues.Receive != 0 || r.Issues.Send != 0 {
		t.Fatalf("fetch after a push = %+v", r)
	}
	if e := want[apiError](t, a.do("POST", "/api/remotes/nope/pull", nil), 500); e.Message == "" {
		t.Fatalf("a remote that isn't = %+v", e)
	}

	ch := stream(t, a)
	run := want[Run](t, a.do("POST", "/api/sync", map[string]any{"scope": "all"}), 202)
	if run.State != "running" || run.ID == "" {
		t.Fatalf("POST /api/sync = %+v", run)
	}
	if e := next(t, ch, "progress"); e.ID != run.ID || e.Step == nil {
		t.Fatalf("a progress event = %+v", e)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		st = want[syncRes](t, a.do("GET", "/api/sync", nil), 200)
		if st.Run != nil && st.Run.State != "running" || time.Now().After(deadline) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if st.Run == nil || st.Run.State != "done" || len(st.Run.Steps) == 0 {
		t.Fatalf("the run = %+v", st.Run)
	}
	if e := want[apiError](t, a.do("POST", "/api/sync", map[string]any{"scope": "everything"}), 400); e.Field != "scope" {
		t.Fatalf("a scope that isn't = %+v", e)
	}
	if e := want[apiError](t, a.do("POST", "/api/sync", map[string]any{"scope": "forges"}), 202); e.Code != "" {
		t.Fatalf("a forge run = %+v", e)
	}

	n := want[numbersRes](t, a.do("POST", "/api/numbers", map[string]any{"prefix": "T", "start": 1}), 200)
	if n.Where != "on origin" {
		t.Fatalf("numbers init = %+v", n)
	}
	n = want[numbersRes](t, a.do("POST", "/api/numbers", map[string]any{}), 200)
	if n.Numbered != 2 {
		t.Fatalf("numbering = %+v, want the 2 issues", n)
	}
	page := want[issuePage](t, a.do("GET", "/api/issues?filter=T-1", nil), 200)
	if page.Total != 1 {
		t.Fatalf("T-1 = %+v", page)
	}
}

// The page's fetch on open (GB-42): ?quiet=1 says what waits on origin,
// release records too, and a remote that can't be read fails at once.
func TestQuietFetch(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	dir, _ := newBoard(t)
	origin := filepath.Join(t.TempDir(), "origin.git")
	gitRun(t, "", "init", "-q", "--bare", origin)
	gitRun(t, dir, "remote", "add", "origin", origin)
	gitRun(t, dir, "remote", "add", "gone", filepath.Join(t.TempDir(), "nothing-here.git"))
	a := newAPI(t, dir)
	want[remoteRes](t, a.do("POST", "/api/remotes/origin/push", nil), 200)
	// another clone's issue and release record, on origin alone
	empty := strings.TrimSpace(gitRun(t, origin, "hash-object", "-t", "tree", "--stdin"))
	c := strings.TrimSpace(gitRun(t, origin, "commit-tree", empty, "-m", "elsewhere"))
	gitRun(t, origin, "update-ref", "refs/board/issue/"+strings.Repeat("a", 40), c)
	gitRun(t, origin, "update-ref", "refs/board/release/"+strings.Repeat("b", 40), c)

	r := want[remoteRes](t, a.do("POST", "/api/remotes/origin/fetch?quiet=1", nil), 200)
	if r.Waiting == nil || r.Issues.Receive != 1 || r.Releases.Receive != 1 || r.Issues.Send != 0 || r.Releases.Send != 0 {
		t.Fatalf("a quiet fetch = %+v", r.Waiting)
	}
	if e := want[apiError](t, a.do("POST", "/api/remotes/gone/fetch?quiet=1", nil), 500); e.Message == "" {
		t.Fatalf("a remote that can't be read = %+v", e)
	}
}

// One run at a time: a second while one runs is busy.
func TestSyncBusy(t *testing.T) {
	t.Parallel()
	dir, _ := newBoard(t)
	a := newAPI(t, dir)
	a.s.runMu.Lock()
	a.s.run = &Run{ID: "1", State: "running"}
	a.s.runMu.Unlock()
	if e := want[apiError](t, a.do("POST", "/api/sync", map[string]any{}), 409); e.Code != "busy" {
		t.Fatalf("a second run = %+v", e)
	}
}

// A copy into another datastore, on loopback: a Markdown folder.
func TestDatastoreCopy(t *testing.T) {
	t.Parallel()
	dir, _ := newBoard(t)
	a := newAPI(t, dir)
	k := want[keptRes](t, a.do("GET", "/api/datastore", nil), 200)
	if k.Name != "git" || !k.Replica {
		t.Fatalf("GET /api/datastore = %+v", k)
	}
	folder := filepath.Join(t.TempDir(), "board")
	c := want[copiedRes](t, a.do("POST", "/api/datastore/copy", map[string]any{"to": "markdown:" + folder}), 200)
	if c.Entities != 4 { // Ada and three issues, the deleted one too: history keeps it
		t.Fatalf("copy = %+v", c)
	}
	if e := want[apiError](t, a.do("POST", "/api/datastore/copy", map[string]any{}), 400); e.Field != "to" {
		t.Fatalf("a copy into git, from git = %+v", e)
	}
}

// Route 28: the datastore chosen from the page. A value no datastore
// opens is refused, and the clone keeps its board; a good one is kept
// in the clone's git config, and git is its default: the key unset.
func TestDatastoreChoose(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	dir, _ := newBoard(t)
	a := newAPI(t, dir)
	key := func() string {
		out, _ := exec.Command("git", "-C", dir, "config", "--local", "--get", "board.datastore").Output()
		return strings.TrimSpace(string(out))
	}
	if e := want[apiError](t, a.do("PUT", "/api/datastore", map[string]any{"value": "nope:x"}), 400); e.Field != "value" {
		t.Fatalf("a bad value = %+v", e)
	}
	if k := want[keptRes](t, a.do("GET", "/api/datastore", nil), 200); k.Name != "git" || key() != "" {
		t.Fatalf("after a refusal: %+v, key %q", k, key())
	}
	folder := filepath.Join(t.TempDir(), "board")
	want[copiedRes](t, a.do("POST", "/api/datastore/copy", map[string]any{"to": "markdown:" + folder}), 200)
	if k := want[keptRes](t, a.do("PUT", "/api/datastore", map[string]any{"value": " markdown:" + folder + " "}), 200); k.Name != "Markdown files" || key() != "markdown:"+folder {
		t.Fatalf("kept in markdown: %+v, key %q", k, key())
	}
	if k := want[keptRes](t, a.do("PUT", "/api/datastore", map[string]any{"value": "git"}), 200); k.Name != "git" || key() != "" {
		t.Fatalf("back to git: %+v, key %q", k, key())
	}
}

// Route 29 from the page: an issue written only in Markdown comes back
// to git with a copy from "kept", the datastore the clone names, before
// it chooses git again, and from the forges' copy too. From git, "kept"
// into git is refused.
func TestDatastoreCopyBack(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	dir, _ := newBoard(t)
	a := newAPI(t, dir)
	if e := want[apiError](t, a.do("POST", "/api/datastore/copy", map[string]any{"from": "kept", "to": "git"}), 400); e.Field != "to" {
		t.Fatalf("kept in git, copied into git = %+v", e)
	}
	folder := filepath.Join(t.TempDir(), "board")
	want[copiedRes](t, a.do("POST", "/api/datastore/copy", map[string]any{"to": "markdown:" + folder}), 200)
	want[keptRes](t, a.do("PUT", "/api/datastore", map[string]any{"value": "markdown:" + folder}), 200)
	made := want[threadBody](t, a.do("POST", "/api/issues", map[string]any{"title": "Written in Markdown"}), 201)
	c := want[copiedRes](t, a.do("POST", "/api/datastore/copy", map[string]any{"from": "kept", "to": "git"}), 200)
	if c.Entities != 1 { // the new issue alone: git has the rest
		t.Fatalf("copy back = %+v", c)
	}
	want[keptRes](t, a.do("PUT", "/api/datastore", map[string]any{"value": "git"}), 200)
	if got := want[threadBody](t, a.do("GET", "/api/issues/"+made.ID, nil), 200); got.Title != "Written in Markdown" {
		t.Fatalf("in git: %+v", got)
	}
	// the forges' copy is a source too: the page offers it
	want[keptRes](t, a.do("PUT", "/api/datastore", map[string]any{"value": "forge"}), 200)
	want[copiedRes](t, a.do("POST", "/api/datastore/copy", map[string]any{"from": "kept", "to": "git"}), 200)
}

// Route 56: the default file, written once; never over one that is there.
func TestConfigInit(t *testing.T) {
	t.Parallel()
	dir, _ := newBoard(t)
	path := filepath.Join(dir, ".git-board.toml")
	a := newAPI(t, dir)
	before := read(t, path)
	if e := want[apiError](t, a.do("POST", "/api/config/init", map[string]any{}), 409); !strings.Contains(e.Message, "already exists") {
		t.Fatalf("over a file = %+v", e)
	}
	if read(t, path) != before {
		t.Fatal("init overwrote the file")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	got := want[initRes](t, a.do("POST", "/api/config/init", map[string]any{}), 201)
	if !strings.HasSuffix(got.Path, ".git-board.toml") || !strings.Contains(read(t, path), "[") {
		t.Fatalf("init = %+v:\n%s", got, read(t, path))
	}
	want[apiError](t, a.do("POST", "/api/config/init", map[string]any{}), 409)
}

// Route 56's template: none is the default, a built-in name is that
// template, an unknown name is refused and writes nothing.
func TestConfigInitTemplate(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir()) // no global file names a template
	dir, _ := newBoard(t)
	path := filepath.Join(dir, ".git-board.toml")
	a := newAPI(t, dir)
	for _, c := range []struct{ template, has, lacks string }{
		{"", "[fields.status]", "[template]"},
		{"enac", `name = "enac"`, ""},
	} {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		want[initRes](t, a.do("POST", "/api/config/init", map[string]any{"template": c.template}), 201)
		text := read(t, path)
		if !strings.Contains(text, c.has) || c.lacks != "" && strings.Contains(text, c.lacks) {
			t.Errorf("template %q wrote:\n%s", c.template, text)
		}
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if e := want[apiError](t, a.do("POST", "/api/config/init", map[string]any{"template": "nope"}), 400); !strings.Contains(e.Message, `no built-in template "nope"`) {
		t.Errorf("an unknown template = %+v", e)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("an unknown template wrote the file: %v", err)
	}
}

// Route 57: a git remote added from the Sync page; a name there already,
// or a URL with a space, refused.
func TestAddRemote(t *testing.T) {
	t.Parallel()
	dir, _ := newBoard(t)
	a := newAPI(t, dir)
	want[struct{}](t, a.do("POST", "/api/remotes/backup", map[string]any{"url": " https://example.org/o/r.git "}), 204)
	if url := strings.TrimSpace(gitRun(t, dir, "remote", "get-url", "backup")); url != "https://example.org/o/r.git" {
		t.Fatalf("the remote's URL = %q", url)
	}
	for _, bad := range []struct{ name, url string }{{"backup", "https://example.org/o/s.git"}, {"other", "https://example.org/o r.git"}, {"other", ""}} {
		if e := want[apiError](t, a.do("POST", "/api/remotes/"+bad.name, map[string]any{"url": bad.url}), 400); e.Field != "url" {
			t.Errorf("%s %q = %+v", bad.name, bad.url, e)
		}
	}
}

// Route 60: the board's state, named, with its next actions; a way of
// "both", the forge table's word, starts a run as "sync" does.
func TestState(t *testing.T) {
	t.Parallel()
	dir, _ := newBoard(t)
	a := newAPI(t, dir)
	got := want[app.State](t, a.do("GET", "/api/state", nil), 200)
	if got.Phase != "ready" || got.Me.State != "chosen" || got.Issues == 0 || got.Datastore.State != "git" || got.Run.State != "idle" || got.Next == nil {
		t.Fatalf("state = %+v", got)
	}
	for _, x := range got.Next {
		if x.ID == "" || x.Say == "" {
			t.Errorf("action %+v", x)
		}
	}
	if r := want[Run](t, a.do("POST", "/api/sync", map[string]any{"way": "both", "dry_run": true}), 202); r.Way != "sync" {
		t.Fatalf("run = %+v", r)
	}
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if st := want[syncRes](t, a.do("GET", "/api/sync", nil), 200); st.Run != nil && st.Run.State != "running" {
			break
		}
	}
}

// A run's writes and warnings are tallied, not kept as steps: a check of
// 1,000 issues on a forge never synced is a few lines, each with a count
// and its first examples. A warning's ids and quoted values are masked,
// so one reason is one tally.
func TestRunTallies(t *testing.T) {
	t.Parallel()
	s := &Server{log: slog.New(slog.DiscardHandler)}
	run := &Run{ID: "1", Steps: []Step{}, Tallies: []Tally{}}
	for i := range 1000 {
		id := fmt.Sprintf("%040x", i)
		s.step(t.Context(), run, Step{Forge: "gitlab", Way: "push", What: "comment", Issue: id, Line: "create-comment"})
		s.step(t.Context(), run, Step{Forge: "gitlab", What: "warning", Line: fmt.Sprintf(`gitlab.example.org/1 refused assignees "+user%d" of issue %s: no account there`, i, id)})
	}
	s.step(t.Context(), run, Step{Forge: "gitlab", Way: "push", What: "held", Line: "the first sync with this forge"})
	s.step(t.Context(), run, Step{Forge: "gitlab", Way: "push", What: "kept", Line: "3 issues keep something off this project"})
	if len(run.Steps) != 2 {
		t.Errorf("%d steps kept, want the hold and the issues kept off", len(run.Steps))
	}
	if len(run.Tallies) != 2 {
		t.Fatalf("tallies %+v, want the comments and one warning", run.Tallies)
	}
	for _, tl := range run.Tallies {
		if tl.N != 1000 || len(tl.Examples) != maxExamples {
			t.Errorf("tally %s: %d, %d examples", tl.What, tl.N, len(tl.Examples))
		}
	}
	if w := run.Tallies[1].What; w != `warning: gitlab.example.org/1 refused assignees "…" of issue …: no account there` {
		t.Errorf("warning tally %q", w)
	}
}

// A stop that lands before the forge's first request, while git copies the
// refs for a dry run, ends "stopped" too: the killed git is the stop, not a
// failure (seen on GitHub's runner, pull request 179).
func TestSyncStopEarly(t *testing.T) {
	hang := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	t.Cleanup(hang.Close)
	t.Setenv("GITLAB_HOST", strings.TrimPrefix(hang.URL, "http://"))
	t.Setenv("GITLAB_TOKEN", "test")
	dir, _ := newBoard(t)
	toml := "[forges.gl]\nkind = \"gitlab\"\nhost = \"" + strings.TrimPrefix(hang.URL, "http://") + "\"\nproject = \"7\"\nsync = true\n"
	if err := os.WriteFile(filepath.Join(dir, ".git-board.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newAPI(t, dir)
	want[Run](t, a.do("POST", "/api/sync", map[string]any{"scope": "forges", "dry_run": true}), 202)
	want[none](t, a.do("DELETE", "/api/sync", nil), 202)
	var st syncRes
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if st = want[syncRes](t, a.do("GET", "/api/sync", nil), 200); st.Run != nil && st.Run.State != "running" {
			break
		}
	}
	if st.Run == nil || st.Run.State != "stopped" || st.Run.Error != "" {
		t.Fatalf("the run after an early stop = %+v", st.Run)
	}
}

// DELETE /api/sync stops this server's run: a check against a forge that
// never answers ends "stopped" at once, no error, and the next run starts.
// Serial: its token comes from the environment.
func TestSyncStop(t *testing.T) {
	asked := make(chan struct{}, 1) // the forge's first request came
	hang := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case asked <- struct{}{}:
		default:
		}
		<-r.Context().Done()
	}))
	t.Cleanup(hang.Close)
	t.Setenv("GITLAB_HOST", strings.TrimPrefix(hang.URL, "http://"))
	t.Setenv("GITLAB_TOKEN", "test")
	dir, _ := newBoard(t)
	toml := "[forges.gl]\nkind = \"gitlab\"\nhost = \"" + strings.TrimPrefix(hang.URL, "http://") + "\"\nproject = \"7\"\nsync = true\n"
	if err := os.WriteFile(filepath.Join(dir, ".git-board.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newAPI(t, dir)
	if e := want[apiError](t, a.do("DELETE", "/api/sync", nil), 409); e.Code != "busy" {
		t.Fatalf("a stop with no run = %+v", e)
	}
	want[Run](t, a.do("POST", "/api/sync", map[string]any{"scope": "forges", "dry_run": true}), 202)
	select { // in the forge's first request
	case <-asked:
	case <-time.After(10 * time.Second):
		t.Fatal("the run never asked the forge")
	}
	if st := want[syncRes](t, a.do("GET", "/api/sync", nil), 200); st.Run.State != "running" {
		t.Fatalf("the run before its stop = %+v", st.Run)
	}
	want[none](t, a.do("DELETE", "/api/sync", nil), 202)
	var st syncRes
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if st = want[syncRes](t, a.do("GET", "/api/sync", nil), 200); st.Run != nil && st.Run.State != "running" {
			break
		}
	}
	if st.Run == nil || st.Run.State != "stopped" || st.Run.Error != "" {
		t.Fatalf("the run after a stop = %+v", st.Run)
	}
	want[Run](t, a.do("POST", "/api/sync", map[string]any{"scope": "forges", "dry_run": true}), 202)
	want[none](t, a.do("DELETE", "/api/sync", nil), 202)
}

// Starting over from the page (route 75): take makes this clone's board
// origin's, give makes origin's board this clone's, each with the old
// board in a bundle, and each refused where the CLI refuses.
func TestStartOver(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	open := func(dir string) *app.Board {
		b, err := app.Open(ctx, dir, app.Options{})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	refs := func(dir, prefix string) string {
		return strings.TrimSpace(gitRun(t, dir, "for-each-ref", "--format=%(refname)", prefix))
	}
	bundled := func(path string) {
		t.Helper()
		if _, err := os.Stat(path); path == "" || err != nil {
			t.Fatalf("the bundle %q: %v", path, err)
		}
	}

	// take: another clone started over and gave origin its empty board
	dir, _ := newBoard(t)
	origin := filepath.Join(t.TempDir(), "origin.git")
	gitRun(t, "", "init", "-q", "--bare", origin)
	gitRun(t, dir, "remote", "add", "origin", origin)
	a := newAPI(t, dir)
	want[remoteRes](t, a.do("POST", "/api/remotes/origin/push", nil), 200)
	other := filepath.Join(t.TempDir(), "other")
	gitRun(t, "", "clone", "-q", origin, other)
	ob := open(other)
	if _, err := ob.Pull(ctx, "origin"); err != nil {
		t.Fatal(err)
	}
	if _, err := ob.ResetHard(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := ob.PushPrune(ctx, "origin"); err != nil {
		t.Fatal(err)
	}
	ob.Close()
	if e := want[apiError](t, a.do("POST", "/api/remotes/origin/fetch", nil), 500); !strings.Contains(e.Message, "origin's board was started over") {
		t.Fatalf("a fetch after origin started over = %+v", e)
	}
	if e := want[apiError](t, a.do("POST", "/api/remotes/origin/start-over", map[string]any{"way": "both"}), 400); e.Field != "way" {
		t.Fatalf("a way that isn't = %+v", e)
	}
	if e := want[apiError](t, a.do("POST", "/api/remotes/nope/start-over", map[string]any{"way": "take"}), 500); !strings.Contains(e.Message, `no remote "nope"`) {
		t.Fatalf("a remote that isn't = %+v", e)
	}
	before := want[snapshotRes](t, a.do("GET", "/api/snapshot", nil), 200)
	if len(before.Issues) == 0 {
		t.Fatal("no issue in the snapshot before take")
	}
	a.s.runMu.Lock()
	a.s.run = &Run{ID: "1", State: "running"}
	a.s.runMu.Unlock()
	if e := want[apiError](t, a.do("POST", "/api/remotes/origin/start-over", map[string]any{"way": "take"}), 409); e.Code != "busy" {
		t.Fatalf("while a sync runs = %+v", e)
	}
	a.s.runMu.Lock()
	a.s.run.State = "done"
	a.s.runMu.Unlock()
	r := want[startOverRes](t, a.do("POST", "/api/remotes/origin/start-over", map[string]any{"way": "take"}), 200)
	if r.Deleted == 0 || !r.Me || r.Warn != "" {
		t.Fatalf("take = %+v", r)
	}
	bundled(r.Backup)
	if got := refs(dir, "refs/board/issue/"); got != "" {
		t.Fatalf("the issues after take: %s", got)
	}
	if page := want[issuePage](t, a.do("GET", "/api/issues?filter=is:open", nil), 200); page.Total != 0 {
		t.Fatalf("the board served after take = %+v", page)
	}
	// the page's board: the snapshot it takes again on the config event
	if after := want[snapshotRes](t, a.do("GET", "/api/snapshot", nil), 200); len(after.Issues) != 0 || after.Stamp == before.Stamp {
		t.Fatalf("the snapshot after take = %d issues, stamp %q (before %q)", len(after.Issues), after.Stamp, before.Stamp)
	}
	if m := want[meRes](t, a.do("GET", "/api/me", nil), 200); m.Me != nil {
		t.Fatalf("me after take = %+v", m.Me)
	}
	want[remoteRes](t, a.do("POST", "/api/remotes/origin/fetch", nil), 200)
	// origin has this clone's start-over already: nothing to give
	if e := want[apiError](t, a.do("POST", "/api/remotes/origin/start-over", map[string]any{"way": "give"}), 500); !strings.Contains(e.Message, "origin has this clone's start-over already") {
		t.Fatalf("give with origin's mark = %+v", e)
	}

	// give: this clone started over, origin still holds the old board
	dir2, _ := newBoard(t)
	origin2 := filepath.Join(t.TempDir(), "origin.git")
	gitRun(t, "", "init", "-q", "--bare", origin2)
	gitRun(t, dir2, "remote", "add", "origin", origin2)
	a2 := newAPI(t, dir2)
	want[remoteRes](t, a2.do("POST", "/api/remotes/origin/push", nil), 200)
	if e := want[apiError](t, a2.do("POST", "/api/remotes/origin/start-over", map[string]any{"way": "give"}), 500); !strings.Contains(e.Message, "this clone's board didn't start over") {
		t.Fatalf("give on a clone that didn't start over = %+v", e)
	}
	if refs(origin2, "refs/board/issue/") == "" {
		t.Fatal("a refused give changed origin")
	}
	// empty: this clone's board goes to a bundle, origin keeps its own
	originRefs := refs(origin2, "refs/")
	oldIssues := refs(dir2, "refs/board/issue/")
	if e := want[apiError](t, a2.do("POST", "/api/remotes/nope/start-over", map[string]any{"way": "empty"}), 500); !strings.Contains(e.Message, `no remote "nope"`) {
		t.Fatalf("empty with a remote that isn't = %+v", e)
	}
	a2.s.runMu.Lock()
	a2.s.run = &Run{ID: "1", State: "running"}
	a2.s.runMu.Unlock()
	if e := want[apiError](t, a2.do("POST", "/api/remotes/origin/start-over", map[string]any{"way": "empty"}), 409); e.Code != "busy" {
		t.Fatalf("empty while a sync runs = %+v", e)
	}
	a2.s.runMu.Lock()
	a2.s.run.State = "done"
	a2.s.runMu.Unlock()
	if refs(dir2, "refs/board/issue/") != oldIssues {
		t.Fatal("a refused empty changed the board")
	}
	r = want[startOverRes](t, a2.do("POST", "/api/remotes/origin/start-over", map[string]any{"way": "empty"}), 200)
	if r.Deleted == 0 || r.Way != "empty" || r.Remote != "origin" {
		t.Fatalf("empty = %+v", r)
	}
	bundled(r.Backup)
	heads := gitRun(t, dir2, "bundle", "list-heads", r.Backup)
	for _, name := range strings.Fields(oldIssues) {
		if !strings.Contains(heads, name) {
			t.Fatalf("the bundle lacks %s: %s", name, heads)
		}
	}
	if got := refs(dir2, "refs/board/issue/") + refs(dir2, "refs/board/person/"); got != "" {
		t.Fatalf("the board after empty: %s", got)
	}
	if refs(dir2, "refs/board/reset") == "" {
		t.Fatal("no reset's mark after empty")
	}
	if page := want[issuePage](t, a2.do("GET", "/api/issues?filter=is:open", nil), 200); page.Total != 0 {
		t.Fatalf("the board served after empty = %+v", page)
	}
	if got := refs(origin2, "refs/"); got != originRefs {
		t.Fatalf("origin after empty: %s, before: %s", got, originRefs)
	}
	if e := want[apiError](t, a2.do("POST", "/api/remotes/origin/pull", nil), 500); !strings.Contains(e.Message, "this clone's board was started over") {
		t.Fatalf("a pull before the give = %+v", e)
	}
	r = want[startOverRes](t, a2.do("POST", "/api/remotes/origin/start-over", map[string]any{"way": "give"}), 200)
	if r.Deleted == 0 || r.Way != "give" || r.Me {
		t.Fatalf("give = %+v", r)
	}
	bundled(r.Backup)
	if got := refs(origin2, "refs/board/issue/") + refs(origin2, "refs/board/person/"); got != "" {
		t.Fatalf("origin's board after give: %s", got)
	}
	if refs(origin2, "refs/board/reset") == "" {
		t.Fatal("origin has no reset's mark after give")
	}
	want[remoteRes](t, a2.do("POST", "/api/remotes/origin/pull", nil), 200)
}

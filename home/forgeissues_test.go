package home

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/forge"
)

type labIssue struct {
	n                     int
	title, body, by, to   string // to: assigned
	updated               int64
	closed, pull, private bool
	comments              []labComment
}

type labComment struct {
	id   int
	body string
	at   int64
}

// put changes an issue of the repository with that id, or adds it.
func (f *lab) put(repo string, n int, change func(*labIssue)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.issues == nil {
		f.issues = map[string][]*labIssue{}
	}
	i := slices.IndexFunc(f.issues[repo], func(x *labIssue) bool { return x.n == n })
	if i < 0 {
		i = len(f.issues[repo])
		f.issues[repo] = append(f.issues[repo], &labIssue{n: n, title: fmt.Sprintf("Issue %d of %s", n, repo), by: "bob", updated: time.Now().Unix() - 3600})
	}
	change(f.issues[repo][i])
}

// serveIssues answers for issues and comments as GitHub and GitLab do: in
// pages, by the time of the last change, with an ETag and a limit.
func (f *lab) serveIssues(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	q := r.URL.Query()
	gitlab := strings.HasPrefix(r.URL.Path, "/api/v4/")
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")[2:]
	head := map[bool]string{true: "RateLimit-", false: "X-RateLimit-"}[gitlab]
	if f.left > 0 {
		f.left--
		w.Header().Set(head+"Limit", "5000")
		w.Header().Set(head+"Remaining", strconv.Itoa(f.left))
		w.Header().Set(head+"Reset", strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10))
	}
	since, _ := time.Parse(time.RFC3339, q.Get("since")+q.Get("updated_after"))
	type row struct {
		at int64
		v  map[string]any
	}
	var rows []row
	when := func(at int64) string { return time.Unix(at, 0).UTC().Format(time.RFC3339) }
	user := func(name string) map[string]any {
		id := int(name[0])
		if name == "ana" {
			id = 7
		}
		return map[string]any{"id": id, "login": name, "username": name}
	}
	note := func(repo string, x *labIssue, c labComment) row {
		return row{c.at, map[string]any{"id": c.id, "body": c.body, "user": user("bob"), "author": user("bob"), "created_at": when(c.at), "updated_at": when(c.at),
			"issue_url": fmt.Sprintf("https://%s/repos/a/b/issues/%d", f.host, x.n)}}
	}
	add := func(repo string) {
		for _, x := range f.issues[repo] {
			id, _ := strconv.Atoi(repo)
			v := map[string]any{"id": id*1000 + x.n, "number": x.n, "iid": x.n, "title": x.title, "body": x.body, "description": x.body, "user": user(x.by), "author": user(x.by),
				"comments": len(x.comments), "user_notes_count": len(x.comments), "created_at": when(x.updated - 100), "updated_at": when(x.updated), "state": map[bool]string{true: "opened", false: "open"}[gitlab],
				"confidential": x.private, "repository": map[string]int{"id": id}, "project_id": id}
			if x.to != "" {
				v["assignees"] = []any{user(x.to)}
			}
			if x.closed {
				v["state"], v["closed_at"] = "closed", when(x.updated)
			}
			if x.pull {
				v["pull_request"] = map[string]string{}
			}
			path := "gone"
			if id <= len(f.repos) {
				path = f.repos[id-1].Path
			}
			v["html_url"] = fmt.Sprintf("http://%s/%s/issues/%d", f.host, path, x.n)
			v["web_url"] = v["html_url"]
			if x.updated >= since.Unix() {
				rows = append(rows, row{x.updated, v})
			}
		}
	}
	switch {
	case len(parts) == 3 && (parts[0] == "orgs" || parts[0] == "groups"):
		for repo := range f.issues {
			add(repo)
		}
	case len(parts) == 3 && parts[2] == "issues" && (parts[0] == "repositories" || parts[0] == "projects"):
		add(parts[1])
	case len(parts) == 4 && parts[3] == "comments" && parts[0] == "repositories":
		for _, x := range f.issues[parts[1]] {
			for _, c := range x.comments {
				if c.at >= since.Unix() {
					rows = append(rows, note(parts[1], x, c))
				}
			}
		}
	case len(parts) == 5 && (parts[4] == "comments" || parts[4] == "notes"):
		for _, x := range f.issues[parts[1]] {
			if strconv.Itoa(x.n) == parts[3] {
				for _, c := range x.comments {
					rows = append(rows, note(parts[1], x, c))
				}
			}
		}
	default:
		http.NotFound(w, r)
		return
	}
	slices.SortStableFunc(rows, func(a, b row) int { return int(a.at - b.at) })
	page, _ := strconv.Atoi(q.Get("page"))
	out := []map[string]any{}
	for _, x := range rows[min((page-1)*100, len(rows)):min(page*100, len(rows))] {
		out = append(out, x.v)
	}
	if len(rows) > page*100 {
		w.Header().Set("Link", `<https://elsewhere.example/>; rel="next"`) // never asked: lab checks who asks it
		w.Header().Set("X-Next-Page", strconv.Itoa(page+1))
	}
	data, _ := json.Marshal(out)
	tag := fmt.Sprintf(`"%x"`, sha256.Sum256(data))
	if w.Header().Set("ETag", tag); r.Header.Get("If-None-Match") == tag {
		if f.left > 0 {
			f.left++
		}
		f.unchanged++
		w.WriteHeader(http.StatusNotModified)
		return
	}
	_, _ = w.Write(data)
}

// api are the requests since the first n, but for git's.
func (f *lab) api(n int) (out []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, x := range f.asked[n:] {
		if !strings.Contains(x, ".git/") {
			out = append(out, x)
		}
	}
	return out
}

// Home shows, finds and opens the issues of repositories without a board,
// from its own copies. The lab fails the test on any request that is not a
// read, and on a login that is not its own.
func TestIssuesFromTheForge(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	for _, kind := range []string{"github", "gitlab"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			ctx, root := t.Context(), t.TempDir()
			f := newLab(t, kind)
			f.add("lab/board", func(b *app.Board) { issue(t, b, "On the board") }) // 1
			f.add("lab/plain", nil)                                                // 2
			f.add("lab/.github", nil)                                              // 3: no folder
			f.add("lab/closed", nil)                                               // 4
			f.add("lab/old", nil)                                                  // 5
			f.change(func(r []forge.Repository) { r[4].Archived = true })
			now := time.Now().Unix()
			f.put("1", 1, func(x *labIssue) { x.title = "Not read: it has a board" })
			f.put("2", 1, func(x *labIssue) {
				x.title, x.body = "Draw the map", "For @ana"
				x.comments = []labComment{{11, "In metres", now - 7200}}
			})
			f.put("2", 2, func(x *labIssue) { x.title, x.by, x.closed = "Fold it", "ana", true })
			f.put("2", 3, func(x *labIssue) { x.title, x.pull, x.private = "A pull request, or a secret", true, kind == "gitlab" })
			for i := range 230 { // more than two pages in one second
				f.put("2", 100+i, func(x *labIssue) {
					x.updated = now - 9000
					if i < 3 {
						x.comments = []labComment{{200 + i, "Ordinary", now - 8000}}
					}
				})
			}
			f.put("3", 1, func(*labIssue) {})
			f.put("5", 1, func(x *labIssue) { x.title, x.by, x.body = "From long ago", "ana", "For @ana" })
			f.put("5", 2, func(x *labIssue) { x.title, x.to = "To do, long ago", "ana" })
			f.answer(func(w http.ResponseWriter, r *http.Request) bool {
				if strings.Contains(r.URL.Path, "/4/issues") {
					w.WriteHeader(403)
					return true
				}
				return false
			})
			h := homeAt(t, root)
			f.addTo(h)
			refresh := func() Refreshed {
				t.Helper()
				got, err := h.Refresh(ctx, "", nil)
				if err != nil || len(got) != 1 || got[0].Problem != "" {
					t.Fatalf("refresh: %+v, %v", got, err)
				}
				return got[0]
			}
			rows := func() string {
				t.Helper()
				r, err := h.Look(ctx, nil)
				if err != nil {
					t.Fatal(err)
				}
				var out []string
				for _, x := range r.Repositories {
					out = append(out, fmt.Sprintf("%s %s %v %d | %s | %s", x.Path, x.State, x.Issues, x.Open, x.Reason, x.Later))
				}
				return strings.ReplaceAll(strings.Join(out, "\n"), f.host, "HOST")
			}
			find := func(filter string) (out []string) {
				t.Helper()
				r, err := h.Search(ctx, SearchReq{Filter: filter, Wait: true})
				if err != nil {
					t.Fatal(err)
				}
				for _, x := range r.Issues {
					out = append(out, strings.ReplaceAll(x.Address, f.host, "HOST")+" "+x.Title)
				}
				return out
			}
			if got := refresh(); got.Later != "" {
				t.Errorf("left: %s", got.Later)
			}
			want := `HOST/lab/.github listed true 1 | no folder: home does not look in a folder called .github |
HOST/lab/board read false 1 |  |
HOST/lab/closed no-board false 0 | no board on its forge | its issues were not read: HOST does not let your login read them (403)
HOST/lab/old listed true 2 |  |
HOST/lab/plain no-board true 231 | no board on its forge |`
			same(t, "the rows", strings.ReplaceAll(rows(), " \n", "\n"), want)
			same(t, "a comment", strings.Join(find("metres in:comments"), "\n"), "HOST/lab/plain#1 Draw the map")
			same(t, "closed", strings.Join(find("is:closed"), "\n"), "HOST/lab/plain#2 Fold it")
			same(t, "never read", strings.Join(append(find("secret"), find("Not in:title read")...), "\n"), "")
			show := func(name string) (Shown, int) {
				t.Helper()
				x, err := h.Issue(ctx, name)
				if err != nil {
					t.Fatal(err)
				}
				n := 0
				for _, e := range x.Events {
					if e.Kind == "comment" {
						n++
					}
				}
				return x, n
			}
			if x, n := show(f.host + "/lab/plain#1"); !x.Read || n != 1 || x.Title != "Draw the map" || len(x.Forges) != 1 {
				t.Errorf("shown: %d comments, %+v", n, x)
			}
			// one that is archived is found and counted, and waits for nobody:
			// nothing can be done there
			r := h.Now()
			var news []string
			for _, n := range r.News {
				news = append(news, n.Title)
			}
			slices.Sort(news)
			if len(r.Waits) != 1 || r.Waits[0].Title != "On the board" || strings.Join(news, ", ") != "Draw the map, To do, long ago" {
				t.Errorf("waits: %+v, news: %q", r.Waits, news)
			}
			same(t, "archived", strings.Join(find("assignee:@me"), "\n"), "HOST/lab/old#2 To do, long ago")
			if _, ok := h.Repo(f.host + "/lab/old"); ok {
				t.Error("a repository without a folder can be opened")
			}

			// nothing new: one list of issues for all of them, and the list of
			// repositories twice, as a board that was read is checked against it
			refresh()
			before, same304 := len(f.asked), f.unchanged
			refresh()
			if got := f.api(before); len(got) > 4 {
				t.Errorf("a quiet refresh asks %q", got)
			}
			if kind == "github" && f.unchanged == same304 {
				t.Error("a quiet refresh costs a request of GitHub's limit: none of its answers was a 304")
			}

			// what changed comes in, and no comment twice
			f.put("2", 1, func(x *labIssue) {
				x.title, x.updated = "Draw the map again", now
				x.comments = append(x.comments, labComment{12, "And feet", now})
			})
			f.put("2", 4, func(x *labIssue) { // moved here, with a comment from before
				x.title, x.updated, x.comments = "Moved here", now, []labComment{{5, "Long before", now - 90000}}
			})
			refresh()
			if x, n := show(f.host + "/lab/plain#1"); n != 2 || x.Title != "Draw the map again" {
				t.Errorf("changed: %d comments, %s", n, x.Title)
			}
			if _, n := show(f.host + "/lab/plain#4"); n != 1 {
				t.Errorf("an issue moved here has %d comments", n)
			}

			// half of the limit is the person's: home says so, and waits not
			f.put("2", 1, func(x *labIssue) { x.title, x.updated = "Only later", now+1 })
			f.left = 2500
			began := time.Now()
			got := refresh()
			if want := "home leaves half of the limit of " + f.host + " to your syncs: wait until "; !strings.HasPrefix(got.Later, want) || time.Since(began) > 30*time.Second {
				t.Errorf("at the limit: %q", got.Later)
			}
			if f.left < 2490 {
				t.Errorf("%d requests left", f.left)
			}
			f.left = 0
			refresh()
			if x, _ := show(f.host + "/lab/plain#1"); x.Title != "Only later" {
				t.Errorf("after the limit: %s", x.Title)
			}

			// its name goes to another repository: neither has the other's
			f.change(func(r []forge.Repository) { r[1].ID = "gone" })
			other := f.add("lab/new", nil) // 6
			f.change(func(r []forge.Repository) { r[5].Path = "lab/plain" })
			if err := os.Rename(filepath.Join(f.dir, "lab/plain.git"), filepath.Join(f.dir, "lab/was.git")); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(filepath.Join(f.dir, "lab/new.git"), filepath.Join(f.dir, "lab/plain.git")); err != nil {
				t.Fatal(err)
			}
			f.put("6", 1, func(x *labIssue) { x.title = "Of the new one" })
			refresh()
			rows()
			if x, _ := show(f.host + "/lab/plain#1"); x.Title != "Of the new one" {
				t.Errorf("the name is the new one's: %s", x.Title)
			}
			for _, x := range find("Only later") {
				if strings.Contains(x, "HOST/") {
					t.Errorf("the one that is gone has the other's address: %s", x)
				}
			}

			// someone starts a board: it is read alone, and the copy goes
			copied := ""
			_, all, _ := h.organizations()
			l := h.list(all[0])
			for _, r := range l.Repos {
				if r.ID == "6" {
					r.Looked, copied = time.Time{}, h.issuesAt(l.key(r))
				}
			}
			if err := h.save(l); err != nil {
				t.Fatal(err)
			}
			b, err := app.Open(ctx, other, app.Options{Who: true})
			if err != nil {
				t.Fatal(err)
			}
			if err := person(ctx, b); err != nil {
				t.Fatal(err)
			}
			issue(t, b, "On its own board")
			b.Close()
			f.send(other, "lab/plain")
			if _, err := os.Stat(copied); err != nil {
				t.Errorf("no copy before: %v", err)
			}
			refresh()
			rows()
			if got := find("Of the new one"); len(got) > 0 {
				t.Errorf("read from the forge beside its board: %q", got)
			}
			if _, err := os.Stat(copied); err == nil {
				t.Error("the copy of a repository that has a board stays")
			}
			f.noLogin(root, h.o.Cache)
			if _, err := h.Remove(ctx, l.Place, true, nil); err != nil {
				t.Fatal(err)
			}
			if left, _ := os.ReadDir(filepath.Join(h.o.Cache, "issues")); len(left) > 0 {
				t.Errorf("%d copies stay after the organization went", len(left))
			}
		})
	}
}

// A large organization costs a request for each repository once, and then
// one for all. A redirect is not followed, and no silence holds the page.
func TestIssuesOfManyRepositories(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	f := newLab(t, "github")
	h := homeAt(t, t.TempDir())
	o, err := ParseOrganization(f.host+"/lab", "github")
	if err != nil {
		t.Fatal(err)
	}
	l := &listed{Organization: o}
	for i := range 294 {
		r := forge.Repository{ID: strconv.Itoa(i + 1), Path: fmt.Sprintf("lab/r%d", i+1)}
		f.list(r)
		l.Repos = append(l.Repos, &listedRepo{Repository: r, Looked: time.Now()})
	}
	for _, id := range []string{"5", "50", "290"} {
		f.put(id, 1, func(x *labIssue) { x.comments = []labComment{{1, "One", x.updated}} })
	}
	away := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { t.Errorf("asked after a redirect: %v", r.Header) }))
	defer away.Close()
	f.answer(func(w http.ResponseWriter, r *http.Request) bool {
		if strings.Contains(r.URL.Path, "/repositories/9/") {
			http.Redirect(w, r, away.URL, http.StatusMovedPermanently)
			return true
		}
		return false
	})
	read := func(most int) {
		t.Helper()
		before := len(f.asked)
		ctx, org, end, err := h.open(ctx, o)
		if err != nil {
			t.Fatal(err)
		}
		defer end()
		ctx, half := app.HalfOf(ctx, f.host)
		if err := h.readIssues(ctx, org, l, nil, half, nil); err != nil || l.Later != "" {
			t.Errorf("read: %q, %v", l.Later, err)
		}
		if n := len(f.asked) - before; n > most {
			t.Errorf("%d requests, want %d at most: %q", n, most, f.asked[before:][:20])
		}
	}
	read(294 + 3 + 1)
	read(1 + 3 + 3 + 1) // an hour old: the list says that they changed, late
	f.put("50", 1, func(x *labIssue) { x.updated = time.Now().Unix() })
	read(4)
	if s, _ := readIssuesState(h.issuesAt(l.key(l.Repos[8]))); !strings.Contains(s.Problem, "another address") {
		t.Errorf("moved: %+v", s)
	}

	// an organization without any board: a refresh with no board to read
	// reads the issues all the same
	small := newLab(t, "github")
	small.add("lab/plain", nil)
	h = homeAt(t, t.TempDir())
	small.addTo(h)
	for n := 1; n < 3; n++ {
		small.put("1", n, func(x *labIssue) { x.updated = time.Now().Unix() })
		if _, err := h.Refresh(ctx, "", nil); err != nil {
			t.Fatal(err)
		}
		if got, want := small.rowsOf(h), fmt.Sprintf("HOST/lab/plain | no-board, %d open |", n); !strings.HasPrefix(got, want) {
			t.Errorf("no board at all: %s, want %s", got, want)
		}
	}

	// what goes wrong on the way is made good by the next refreshes
	start := func(t *testing.T, repos ...string) (*lab, *Home, func() Refreshed) {
		t.Parallel()
		f, h := newLab(t, "github"), homeAt(t, t.TempDir())
		for _, r := range repos {
			f.add("lab/"+r, nil)
		}
		f.addTo(h)
		return f, h, func() Refreshed {
			t.Helper()
			got, err := h.Refresh(t.Context(), "", nil)
			if err != nil {
				t.Fatal(err)
			}
			return got[0]
		}
	}
	comments := func(t *testing.T, h *Home, name string) (n int) {
		t.Helper()
		x, err := h.Issue(t.Context(), name)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range x.Events {
			if e.Kind == "comment" {
				n++
			}
		}
		return n
	}
	now := time.Now().Unix()
	issuesOf := func(r *http.Request) bool {
		return strings.HasSuffix(r.URL.Path, "/issues") && strings.Contains(r.URL.Path, "/repositories/")
	}
	t.Run("the limit before the second one", func(t *testing.T) {
		f, h, refresh := start(t, "a", "b")
		f.put("1", 1, func(*labIssue) {})
		f.put("2", 1, func(*labIssue) {})
		f.answer(func(_ http.ResponseWriter, r *http.Request) bool {
			if issuesOf(r) {
				f.mu.Lock()
				f.left = 2400
				f.mu.Unlock()
			}
			return false
		})
		if got := refresh(); !strings.Contains(got.Later, "the issues of 1 repository") {
			t.Errorf("at the limit: %+v", got)
		}
		f.answer(nil)
		f.left = 0
		if got := refresh(); got.Later != "" {
			t.Errorf("after it: %+v", got)
		}
		refresh() // the state is kept
		same(t, "both", f.rowsOf(h), "HOST/lab/a | no-board, 1 open | no board on its forge\nHOST/lab/b | no-board, 1 open | no board on its forge")
	})
	t.Run("a time in the future", func(t *testing.T) {
		f, h, refresh := start(t, "a")
		f.put("1", 1, func(x *labIssue) { x.updated = now + 90000 })
		refresh()
		refresh() // the organization's list too
		f.put("1", 2, func(x *labIssue) { x.updated = now })
		refresh()
		same(t, "both", f.rowsOf(h), "HOST/lab/a | no-board, 2 open | no board on its forge")
	})
	t.Run("a change in a second of two pages", func(t *testing.T) {
		f, h, refresh := start(t, "a")
		for n := range 101 {
			f.put("1", n+1, func(x *labIssue) {
				x.updated = now - 9000
				if n == 50 {
					for i := range 101 {
						x.comments = append(x.comments, labComment{i + 1, "One", now - 9000})
					}
				}
			})
		}
		f.answer(func(_ http.ResponseWriter, r *http.Request) bool {
			if issuesOf(r) && r.URL.Query().Get("since") != "" { // in that second
				f.mu.Lock()
				f.left = 2400
				f.mu.Unlock()
			}
			return false
		})
		refresh()
		_, all, _ := h.organizations()
		l := h.list(all[0])
		if s, _ := readIssuesState(h.issuesAt(l.key(l.Repos[0]))); !s.Any || s.Issues.Page > 1 || !s.Issues.Going {
			t.Errorf("cut after a page: %+v", s)
		}
		done := map[string]bool{}
		f.answer(func(_ http.ResponseWriter, r *http.Request) bool {
			if r.URL.Query().Get("page") == "2" && !done[r.URL.Path] && strings.Contains(r.URL.Path, "/repositories/") {
				done[r.URL.Path] = true
				if issuesOf(r) {
					f.put("1", 1, func(x *labIssue) { x.updated = now })
				} else {
					f.put("1", 51, func(x *labIssue) { x.comments[0].at = now })
				}
			}
			return false
		})
		f.left = 0
		refresh()
		same(t, "all", f.rowsOf(h), "HOST/lab/a | no-board, 101 open | no board on its forge")
		if n := comments(t, h, f.host+"/lab/a#51"); n != 101 || len(done) != 2 {
			t.Errorf("%d comments, %v", n, done)
		}
	})
	t.Run("lists of several refreshes", func(t *testing.T) {
		f, h, refresh := start(t, "a")
		h.pages = 1
		for n := range 150 {
			f.put("1", n+1, func(x *labIssue) {
				x.updated = now - 9000 + int64(n)
				if n == 0 {
					for i := range 150 {
						x.comments = append(x.comments, labComment{i + 2, "One", now - 9000 + int64(i)})
					}
				}
				if n == 149 {
					x.comments = []labComment{{1, "The first", now - 9001}}
				}
			})
		}
		for range 5 {
			refresh()
		}
		if n, m := comments(t, h, f.host+"/lab/a#150"), comments(t, h, f.host+"/lab/a#1"); n != 1 || m != 150 {
			t.Errorf("%d and %d comments", n, m)
		}
		h.pages = mostPages
		f.put("1", 151, func(x *labIssue) {
			x.updated, x.comments = now, []labComment{{900, "From before it moved here", now - 90000}}
		})
		f.put("1", 8, func(x *labIssue) { x.updated, x.comments = now, []labComment{{901, "To all", now}} })
		f.answer(func(w http.ResponseWriter, r *http.Request) bool {
			if strings.HasSuffix(r.URL.Path, "/151/comments") {
				w.WriteHeader(404)
				return true
			}
			return false
		})
		if got := refresh(); !strings.Contains(got.Later, "the comments of 1 issue.") {
			t.Errorf("what was not read is not said: %+v", got)
		}
	})
	t.Run("without their git", func(t *testing.T) {
		f, h, refresh := start(t, "a", "b")
		for i := range inARow {
			f.add(fmt.Sprintf("lab/c%d", i), func(*app.Board) {})
		}
		f.put("1", 1, func(*labIssue) {})
		f.put("2", 1, func(*labIssue) {})
		f.answer(func(w http.ResponseWriter, r *http.Request) bool {
			if strings.Contains(r.URL.Path, "/a.git/") {
				w.WriteHeader(403)
				return true
			}
			return false
		})
		refresh()
		if got := f.rowsOf(h); !strings.Contains(got, "lab/a | no-board, 1 open | ") {
			t.Errorf("git says 403: %s", got)
		}
		f.answer(func(w http.ResponseWriter, r *http.Request) bool {
			if strings.Contains(r.URL.Path, ".git/") {
				w.WriteHeader(500)
				return true
			}
			return false
		})
		f.put("2", 2, func(x *labIssue) { x.updated = now })
		if got := refresh(); !strings.Contains(got.Problem, "8 repositories in a row") {
			t.Errorf("git is broken: %+v", got)
		}
		if got := f.rowsOf(h); !strings.Contains(got, "lab/b | no-board, 2 open | ") {
			t.Errorf("git is broken: %s", got)
		}
	})
}

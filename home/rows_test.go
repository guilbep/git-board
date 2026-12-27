package home

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/tools/boardgen"
)

const statusField = `[fields.status]
single = true
options = ["backlog", "ready", "in-progress", "in-review", "qa", "validated"]
[fields.assignee]
single = false
`

const cycleOn = statusField + "[experimental]\nfeatures = [\"cycle\"]\n"

// board makes a clone with a board, as its person did, and closes it.
func board(t testing.TB, dir, toml string, fill func(b *app.Board)) {
	t.Helper()
	git(t, filepath.Dir(dir), "init", "-q", "-b", "main", filepath.Base(dir))
	write(t, filepath.Join(dir, ".git-board.toml"), toml)
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "start")
	b, err := app.Open(t.Context(), dir, app.Options{Who: true})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if _, err := b.People.New(t.Context(), "ana", "ana@example.com"); err != nil {
		t.Fatal(err)
	}
	b.Issues.Me = b.People.Me
	fill(b)
}

// fifo makes a pipe, which no one writes in: a read of it never ends.
func fifo(t testing.TB, path string) {
	t.Helper()
	if out, err := exec.Command("mkfifo", path).CombinedOutput(); err != nil {
		t.Fatalf("mkfifo: %v, %s", err, out)
	}
}

func issue(t testing.TB, b *app.Board, title string, assign ...string) string {
	t.Helper()
	is, err := b.Issues.New(t.Context(), issues.NewReq{Title: title, Assign: assign})
	if err != nil {
		t.Fatal(err)
	}
	return is.ID
}

var ids = regexp.MustCompile(` [0-9a-f]{7} \|`)

// text is the rows, a line each.
func text(r Rows) string {
	var out []string
	add := func(format string, a ...any) { out = append(out, fmt.Sprintf(format, a...)) }
	step := func(s *Step) string {
		if s == nil {
			return "-"
		}
		return fmt.Sprintf("%d/%d", s.Number, s.Of)
	}
	for _, w := range r.Waits {
		add("waits %s | %s | %s | %s | %s | yours %v", w.Repository, w.Address, w.Title, step(w.Step), w.What, w.Yours)
	}
	for _, c := range r.Work {
		subject := "-"
		if c.Commit != nil {
			subject = c.Commit.Subject
		}
		dir, _ := filepath.Rel(r.Folder, c.Dir)
		add("work %s | %s | %s | %s | %s | %s | %s | terminal %v", c.Repository, dir, c.Branch, c.Address, step(c.Step), c.Agent, subject, c.Terminal)
	}
	for _, x := range r.Repositories {
		add("repo %s | %s | %d open, %d, %d | %s", x.Path, x.State, x.Open, x.Yours, x.Anyone, x.Reason)
	}
	return strings.Join(out, "\n")
}

// The rows of a folder: boards with the cycle on and off, one where no one
// is you, two with the same number, and beside them each kind that can't
// be read. Then a look again opens only what changed.
func TestRows(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	// the folder is inside a repository with a board, which is none of its rows
	top := t.TempDir()
	if _, err := boardgen.Git(ctx, top, boardgen.Options{Issues: 1, People: 1}); err != nil {
		t.Fatal(err)
	}
	root := mkdir(t, top, "src")
	at := func(name string) string { return filepath.Join(root, name) }
	numbered := func(b *app.Board) { // its issue is GB-12
		err := b.Issues.InitNumbers(ctx, "GB", 12)
		if err == nil {
			_, err = b.Issues.Number(ctx)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	var fix string
	board(t, at("cycle"), cycleOn, func(b *app.Board) {
		git(t, at("cycle"), "remote", "add", "origin", "https://github.com/o/cycle.git")
		fix = issue(t, b, "Fix the save", "status=in-progress", "assignee=ana")
		numbered(b)
	})
	git(t, at("cycle"), "worktree", "add", "-q", "-b", "fix/gb-12-save", at("cycle-fix"))
	git(t, at("cycle-fix"), "commit", "-q", "--allow-empty", "-m", "half\n\nAgent: coder (some-model)")
	git(t, at("cycle"), "worktree", "add", "-q", "--detach", at("cycle/look"))       // inside the clone
	if err := os.Rename(at("cycle/.git/refs"), at("cycle/.git/moved")); err != nil { // refs may be a link
		t.Fatal(err)
	}
	if err := os.Symlink("moved", at("cycle/.git/refs")); err != nil {
		t.Fatal(err)
	}
	board(t, at("off"), statusField, func(b *app.Board) {
		issue(t, b, "Same number", "assignee=ana")
		numbered(b)
		issue(t, b, "Not yours")
	})
	var whose string
	board(t, at("nobody"), cycleOn, func(b *app.Board) { whose = issue(t, b, "Whose?") })
	// a branch of its issue that shares no commit with main, as in a shallow clone
	git(t, at("nobody"), "worktree", "add", "-q", "--orphan", "-b", "fix/"+whose+"/1-orphan", at("orphan"))
	alone := exec.Command("git", "-C", at("orphan"), "commit", "-q", "--allow-empty", "-m", "alone")
	alone.Env = append(os.Environ(), "GIT_COMMITTER_DATE=2020-01-01T00:00:00Z") // the last at work
	if out, err := alone.CombinedOutput(); err != nil {
		t.Fatalf("%v, %s", err, out)
	}
	// an issue that does not read
	git(t, at("nobody"), "update-ref", "refs/board/issue/"+strings.Repeat("a", 40), "HEAD")
	git(t, at("nobody"), "config", "--unset", "board.me")
	if _, err := boardgen.Git(ctx, at("old"), boardgen.Options{Issues: 4, People: 2, Seed: 1}); err != nil { // of 2023: before all others
		t.Fatal(err)
	}
	board(t, at("notes"), statusField, func(b *app.Board) {})
	if _, err := app.CopyDatastore(ctx, at("notes"), "", "markdown:board"); err != nil {
		t.Fatal(err)
	}
	git(t, at("notes"), "config", app.DatastoreKey, "markdown:board")
	git(t, root, "init", "-q", "bare", "--bare")
	for name, datastore := range map[string]string{"pg": "postgres://ana:secret@127.0.0.1:1/x", "forge": "forge"} {
		git(t, root, "init", "-q", name)
		git(t, at(name), "config", app.DatastoreKey, datastore)
	}
	git(t, root, "init", "-q", "bad")
	write(t, at("bad/.git-board.toml"), "[fields\n")

	git(t, root, "init", "-q", "pipe")
	git(t, at("pipe"), "commit", "-q", "--allow-empty", "-m", "x")
	fifo(t, at("pipe/.git-board.toml"))

	h, err := New(Options{Folder: root, Cache: filepath.Join(t.TempDir(), "cache"),
		Panes: func(context.Context) []string { return []string{at("cycle/look/x"), "/elsewhere"} }})
	if err != nil {
		t.Fatal(err)
	}
	var opened atomic.Int32
	h.opened = func() { opened.Add(1) }
	first := true
	look := func() string {
		t.Helper()
		opened.Store(0)
		// before anything is read, the list: all of it still to read on the
		// first look, the last look's rows on the next ones
		r, err := h.Look(ctx, func() {
			if now := h.Now(); len(now.Repositories) == 0 || first != (now.Left == len(now.Repositories)) || first != (len(now.Waits) == 0) {
				t.Errorf("listed, first look %v: %d repositories, %d left, %d waits", first, len(now.Repositories), now.Left, len(now.Waits))
			}
		})
		first = false
		if err != nil {
			t.Fatal(err)
		}
		return strings.NewReplacer(r.Folder, "<root>", whose, "<whose>").Replace(ids.ReplaceAllString(text(r), " <id> |"))
	}
	got := look()
	const nobody = "no one is you here: git board me <id> in it, or --me <login>"
	want := `waits old | old <id> | admin board missing comment | 1/7 | move the status to ready | yours true
waits cycle | github.com/o/cycle#GB-12 | Fix the save | 4/7 | write the tests | yours true
waits off | off GB-12 | Same number | - | assigned to you | yours true
waits old | old <id> | broken page cache double | 7/7 | sign off qa | yours false
waits nobody | nobody <id> | Whose? | 1/7 | add acceptance criteria | yours false
work cycle | cycle-fix | fix/gb-12-save | github.com/o/cycle#GB-12 | 4/7 | coder | half | terminal false
work cycle | cycle/look |  |  | - |  | start | terminal true
work nobody | orphan | fix/<whose>/1-orphan | nobody <id> | 1/7 |  | alone | terminal false
repo bad | broken | 0 open, 0, 0 | parsing <root>/bad/.git-board.toml: toml: line 2: expected '.' or ']' to end table name, but got '\n' instead
repo bare | no-board | 0 open, 0, 0 | no board here yet: open it to look on origin
repo cycle | read | 1 open, 1, 0 | 
repo forge | not-read | 0 open, 0, 0 | its board is not on this disk: it is on its forge, and was never read here. Open it to read it
repo nobody | read | 1 open, 0, 1 | 1 issue does not read; ` + nobody + `
repo notes | read | 0 open, 0, 0 | 
repo off | read | 2 open, 1, 0 | 
repo old | read | 3 open, 1, 1 | 
repo pg | not-read | 0 open, 0, 0 | its board is not on this disk: it is in a PostgreSQL database. Open it to read it
repo pipe | broken | 0 open, 0, 0 | .git-board.toml is no plain file, or is too large`
	if got != want {
		t.Errorf("rows:\n%s\nwant:\n%s", got, want)
	}

	// a look again reads the marks alone, but for those that did not read
	unread := int32(4)
	if again := look(); again != got || opened.Load() != unread {
		t.Errorf("a look again opened %d, want %d:\n%s", opened.Load(), unread, again)
	}
	opened.Store(0)
	searches(t, h, at)
	if opened.Load() != 0 {
		t.Errorf("searches opened %d boards again", opened.Load())
	}
	for _, c := range []struct {
		what   string
		change func()
	}{
		{"a commit in a worktree", func() { git(t, at("cycle-fix"), "commit", "-q", "--allow-empty", "-m", "more") }},
		{"an issue", func() { git(t, at("cycle"), "update-ref", "-d", "refs/board/issue/"+fix) }},
		{"a branch left", func() { git(t, at("cycle-fix"), "switch", "-q", "--detach") }},
		{"the settings", func() { write(t, at("off/.git-board.toml"), cycleOn) }},
		{"the clone's config", func() { git(t, at("off"), "config", "board.experimental", "none") }},
		{"a worktree's own config", func() { write(t, at("off/.git/config.worktree"), "[board]\n") }},
		{"a shallow clone's edge", func() { write(t, at("off/.git/shallow"), "") }},
		{"an inbox", func() { write(t, at("off/.git/board/git-board/inbox/x.json"), "{}") }},
		{"a security finding", func() { write(t, at("off/.git/board/security/x.json"), "[]") }},
		{"a Markdown pack", func() { write(t, at("notes/board/.board/issue/x.jsonl"), "") }},
	} {
		c.change()
		if look(); opened.Load() != unread+1 {
			t.Errorf("after %s: %d opened, want %d", c.what, opened.Load(), unread+1)
		}
	}

	// a login is you where the clone names no one, and there alone
	before := look()
	git(t, at("old"), "config", "--unset", "board.me")
	if look() == before {
		t.Error("without board.me the rows are the same")
	}
	h.o.Me, h.kept = "dev0", map[string]keptRows{}
	if after, want := look(), strings.Replace(before, "; "+nobody, "", 1); after != want {
		t.Errorf("with --me dev0:\n%s\nwant\n%s", after, want)
	}
}

// searches asks home for each word of the filter, and each board alone, as
// ls does: the same issues. Then what is home's own, and an issue read.
func searches(t *testing.T, h *Home, at func(string) string) {
	t.Helper()
	ctx := t.Context()
	boards := []string{"cycle", "nobody", "notes", "off", "old"}
	find := func(filter string, offset, limit int) Results {
		t.Helper()
		r, err := h.Search(ctx, SearchReq{Filter: filter, Offset: offset, Limit: limit, Wait: true})
		if err != nil {
			t.Fatalf("%s: %v", filter, err)
		}
		return r
	}
	for _, filter := range []string{"is:open", "is:closed", "status:in-progress", "status:ready,qa", "-status:ready", "no:assignee", "assignee:@me", "sprint:@current",
		"author:@me", "involves:@me", "follows:@me", "label:bug", "title:*fix*", "#12", "GB-12", "same number", `"same number"`, "number in:title", "page in:comments", "updated:>2024-01-01", "comments:>1"} {
		var want []string
		for _, name := range boards {
			b, err := app.OpenReader(ctx, at(name), filepath.Join(t.TempDir(), "x"), "")
			if err != nil {
				t.Fatal(err)
			}
			list, err := b.Search(ctx, filter, time.Now())
			if err != nil && !errors.Is(err, issues.ErrNoMe) {
				t.Fatal(err)
			}
			for _, is := range list {
				want = append(want, is.ID)
			}
			b.Close()
		}
		r := find(filter, 0, 0)
		var got []string
		for i, x := range r.Issues {
			got = append(got, x.ID)
			if i > 0 && x.Updated.After(r.Issues[i-1].Updated) {
				t.Errorf("%s: not the last changed first", filter)
			}
		}
		slices.Sort(want)
		slices.Sort(got)
		if !slices.Equal(got, want) || r.Total != len(want) {
			t.Errorf("%s: %d of %d, want %d", filter, len(got), r.Total, len(want))
		}
	}

	all := find("", 0, 0)
	var why []string
	for _, m := range all.Missing {
		why = append(why, m.Path+" "+m.State)
	}
	if got, want := strings.Join(why, ", "), "bad broken, forge not-read, pg not-read, pipe broken"; got != want || all.NoBoard != 1 {
		t.Errorf("not searched: %s, and %d without a board, want %s and 1", got, all.NoBoard, want)
	}
	if page := find("", 2, 3); !slices.Equal(page.Issues, all.Issues[2:5]) || page.Total != all.Total {
		t.Errorf("the second page: %v of %d", page.Issues, page.Total)
	}
	for filter, want := range map[string]string{"repo:OFF": "off", "repo:off,cycle": "cycle off", "-repo:old,cycle": "nobody off", "repo:of": "", "repo:cycle same": ""} {
		in := map[string]bool{}
		for _, x := range find(filter, 0, 0).Issues {
			in[x.Repository] = true
		}
		if got := strings.Join(slices.Sorted(maps.Keys(in)), " "); got != want {
			t.Errorf("%s: %q, want %q", filter, got, want)
		}
	}
	for _, filter := range []string{"repo:", "updated:soon"} {
		if e := (*issues.FilterError)(nil); !func() bool { _, err := h.Search(ctx, SearchReq{Filter: filter}); return errors.As(err, &e) }() {
			t.Errorf("%s: no error of the filter", filter)
		}
	}

	for name, want := range map[string]string{
		"github.com/o/cycle#GB-12": "cycle Fix the save", "https://github.com/o/cycle/issues/12": "", "off#GB-12": "off Same number",
		"github.com/o/other#GB-12": "", "../src/off#GB-12": "", "GB-12": "", "off#nope": "",
	} {
		th, err := h.Issue(ctx, name)
		got := strings.TrimSpace(th.Repository + " " + th.Title)
		if got != want || (err == nil) != (want != "") || err != nil && !errors.Is(err, issues.ErrNotFound) {
			t.Errorf("the issue %s: %q, %v, want %q", name, got, err, want)
		}
	}
}

// A repository that never ends its answer is a row that says so, and the
// cache forgets the repositories not seen for a month, and nothing else.
func TestSlowAndForgotten(t *testing.T) {
	t.Parallel()
	root, cache := t.TempDir(), t.TempDir()
	bareAt(t, filepath.Join(root, "slow", ".git"))
	fifo(t, filepath.Join(root, "slow/.git/packed-refs"))
	h, err := New(Options{Folder: root, Cache: cache})
	if err != nil {
		t.Fatal(err)
	}
	var opened atomic.Int32 // a read left behind still counts
	h.opened = func() { opened.Add(1) }
	h.patience = time.Second // a read by git-board itself, that would wait for ever
	old, recent, other := strings.Repeat("a", 64), strings.Repeat("b", 64), "notes"
	for name, days := range map[string]int{old: 31, recent: 29, other: 400} {
		at := time.Now().AddDate(0, 0, -days)
		if err := os.Chtimes(mkdir(t, cache, name), at, at); err != nil {
			t.Fatal(err)
		}
	}
	r, err := h.Look(t.Context(), nil)
	if want := "repo slow | broken | 0 open, 0, 0 | too slow: not read in 1s"; err != nil || text(r) != want {
		t.Errorf("%v, %s, want %s", err, text(r), want)
	}
	// that read still waits: no second one beside it
	if again, err := h.Look(t.Context(), nil); err != nil || text(again) != text(r) || opened.Load() != 1 {
		t.Errorf("a look again: %v, %s, %d opened, want 1", err, text(again), opened.Load())
	}
	for name, want := range map[string]bool{old: false, recent: true, other: true} {
		if _, err := os.Stat(filepath.Join(cache, name)); (err == nil) != want {
			t.Errorf("the cache has %.8s: %v, want %v", name, err == nil, want)
		}
	}
}

// git's refusal of a repository of another user stands: git-board could
// read its refs without git.
func TestAnotherUser(t *testing.T) { // sets the environment: serial
	root := t.TempDir()
	if _, err := boardgen.Git(t.Context(), filepath.Join(root, "theirs"), boardgen.Options{Issues: 1, People: 1}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_TEST_ASSUME_DIFFERENT_OWNER", "1")
	h, err := New(Options{Folder: root, Cache: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	r, err := h.Look(t.Context(), nil)
	if err != nil || !strings.HasPrefix(text(r), "repo theirs | broken | 0 open, 0, 0 | detected dubious ownership") {
		t.Errorf("%v, %s", err, text(r))
	}
}

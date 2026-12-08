package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/domain/releases"
	"github.com/guilbep/git-board/kernel"
	"github.com/guilbep/git-board/kernel/pack"
	"github.com/guilbep/git-board/store"
	"github.com/guilbep/git-board/store/git"
)

// TestCopyBackFromMarkdown: a board copied from git into a Markdown
// folder, written there, then copied back into git, reads the same:
// back onto the clone's own git, and into a fresh repository. It
// compares every entity of every kind, by id. It compares each entity's
// operations in order, each with its id, clock, kind, author, time and
// data. It compares the counter's bytes, a number handed out in the
// folder included. It compares what the board shows: every issue with
// its fields, each thread (comments, edits, deleted comments, events),
// the people and the release records. Versions are not compared: each
// datastore makes its own. The clone's git keeps its commits under the
// new ones. A hand edit of a file that no write has read in yet is not
// copied: it is in the file, not in the packs (places.md).
func TestCopyBackFromMarkdown(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	toml := []byte("[fields.status]\nsingle = true\noptions = [\"backlog\", \"ready\", \"in-progress\", \"done\"]\n")
	repo := func() string {
		dir := t.TempDir()
		gitT(t, dir, "init", "-q", "-b", "main")
		gitT(t, dir, "commit", "-q", "--allow-empty", "-m", "start")
		if err := os.WriteFile(filepath.Join(dir, ".git-board.toml"), toml, 0o644); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	open := func(dir string) *Board {
		b, err := Open(ctx, dir, Options{})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { b.Close() })
		return b
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	// the board, in git: two people writing
	dir := repo()
	b := open(dir)
	dev, err := b.People.New(ctx, "dev", "dev@example.com")
	must(err)
	ann, err := b.People.New(ctx, "ann", "ann@example.com")
	must(err)
	as := func(who kernel.ID) { b.Issues.Me = who }
	as(dev.ID)
	must(b.Issues.InitNumbers(ctx, "GB", 1))
	one, err := b.Issues.New(ctx, issues.NewReq{Title: "first", Body: "the first body", Assign: []string{"status=backlog"}})
	must(err)
	two, err := b.Issues.New(ctx, issues.NewReq{Title: "second", Body: "the second body"})
	must(err)
	gone, err := b.Issues.New(ctx, issues.NewReq{Title: "to delete", Body: "soon gone"})
	must(err)
	edit := func(name, title, body string) {
		t.Helper()
		th, err := b.Issues.Show(ctx, name)
		must(err)
		_, err = b.Issues.Edit(ctx, name, &title, &body, th)
		must(err)
	}
	edit(one.ID, "first, renamed", "the first body, edited")
	as(ann.ID)
	edit(one.ID, "first, renamed again", "the first body, edited twice")
	_, err = b.Issues.ChangeLabels(ctx, one.ID, []string{"bug", "ui"}, nil)
	must(err)
	_, err = b.Issues.ChangeLabels(ctx, one.ID, []string{"docs"}, []string{"ui"})
	must(err)
	_, err = b.Issues.Set(ctx, issues.SetReq{Name: one.ID, Assign: []string{"status=ready"}})
	must(err)
	c1, _, err := b.Issues.Comment(ctx, one.ID, "ann's comment")
	must(err)
	as(dev.ID)
	_, err = b.Issues.Set(ctx, issues.SetReq{Name: one.ID, Assign: []string{"status=in-progress"}})
	must(err)
	c2, _, err := b.Issues.Comment(ctx, one.ID, "dev's comment, to delete")
	must(err)
	as(ann.ID)
	must(b.Issues.EditText(ctx, one.ID, c1, "ann's comment, edited", ""))
	as(dev.ID)
	must(b.Issues.DeleteComment(ctx, one.ID, c2))
	_, err = b.Issues.Close(ctx, issues.CloseReq{Name: two.ID, Comment: "closing", Reason: "completed"})
	must(err)
	as(ann.ID)
	_, err = b.Issues.Reopen(ctx, two.ID, "not done yet")
	must(err)
	_, err = b.Issues.Close(ctx, issues.CloseReq{Name: one.ID, Reason: "not-planned"})
	must(err)
	_, err = b.Issues.Delete(ctx, gone.ID)
	must(err)
	forgeIssue(t, b, 7, "from a forge") // a sync record
	_, err = b.Book().Create(ctx, releases.Record{Commit: strings.Repeat("a", 40)})
	must(err)
	_, err = b.Issues.Number(ctx)
	must(err)

	// into the folder, then kept there and written there
	if _, err := CopyDatastore(ctx, dir, "", "markdown:issues"); err != nil {
		t.Fatal(err)
	}
	must(b.SetDatastore(ctx, "markdown:issues"))
	m := open(dir)
	m.Issues.Me = ann.ID
	_, _, err = m.Issues.Comment(ctx, two.ID, "written in the folder")
	must(err)
	_, err = m.Issues.ChangeLabels(ctx, two.ID, []string{"md"}, nil)
	must(err)
	_, err = m.Issues.New(ctx, issues.NewReq{Title: "made in the folder", Body: "numbered there"})
	must(err)
	if n, err := m.Issues.Number(ctx); err != nil || n != 1 {
		t.Fatalf("numbered in the folder: %d, %v", n, err)
	}
	from := "markdown:" + filepath.Join(dir, "issues")
	g0, err := git.Open(ctx, dir)
	must(err)
	defer g0.Close()
	src, err := OpenDatastore(ctx, g0, dir, from)
	must(err)
	defer src.Close()

	// a hand edit no write has read in yet: in the file, not in the packs
	files, err := filepath.Glob(filepath.Join(dir, "issues", "*-second.md"))
	if err != nil || len(files) != 1 {
		t.Fatalf("issue two's file: %v, %v", files, err)
	}
	file := files[0]
	text, err := os.ReadFile(file)
	must(err)
	must(os.WriteFile(file, []byte(strings.Replace(string(text), "title: second\n", "title: second, by hand\n", 1)), 0o644))
	// back: onto the clone's git, which holds the first part, and into
	// a fresh repository
	must(m.SetDatastore(ctx, "git"))
	before := gitT(t, dir, "for-each-ref", "--format=%(refname) %(objectname)", "refs/board")
	fresh := repo()
	for _, to := range []string{dir, fresh} {
		c, err := CopyDatastore(ctx, to, from, "git")
		if err != nil || c.Entities == 0 {
			t.Fatalf("copy back into %s: %+v, %v", to, c, err)
		}
		g, err := git.Open(ctx, to)
		must(err)
		sameStores(t, src, g)
		g.Close()
		sameBoards(t, m, open(to))
	}
	// the clone's git keeps its commits: each old head is under the new
	for _, line := range strings.Split(strings.TrimSpace(before), "\n") {
		ref, old, _ := strings.Cut(line, " ")
		if strings.HasSuffix(ref, "/seq") {
			continue
		}
		gitT(t, dir, "merge-base", "--is-ancestor", old, ref)
	}
	// what the board holds is there: a vacuous pass reads nothing
	th, err := open(fresh).Issues.Show(ctx, one.ID)
	must(err)
	deleted, edited := true, false // a deleted comment is not shown
	for _, e := range th.Events {
		deleted = deleted && e.ID != string(c2)
		edited = edited || e.ID == string(c1) && e.Edited
	}
	if th, err := open(fresh).Issues.Show(ctx, two.ID); err != nil || th.Title != "second" {
		t.Fatalf("issue two, back in git: %q, %v; want the title before the hand edit", th.Title, err)
	}
	if !deleted || !edited || th.Comments != 1 || th.Title != "first, renamed again" || th.Status != "closed" || th.Number == "" {
		t.Fatalf("issue one, back in git: %+v", th)
	}
}

// sameStores: the two datastores hold the same entities, each with the
// same operations in the same order, and the same counter.
func sameStores(t *testing.T, a, b store.Datastore) {
	t.Helper()
	ctx := t.Context()
	ha, err := a.Heads(ctx, Kinds...)
	if err != nil {
		t.Fatal(err)
	}
	hb, err := b.Heads(ctx, Kinds...)
	if err != nil {
		t.Fatal(err)
	}
	ids := func(hs []store.Head) (out []string) {
		for _, h := range hs {
			out = append(out, h.Kind+"/"+h.ID)
		}
		return out
	}
	if !slices.Equal(ids(ha), ids(hb)) {
		t.Fatalf("entities:\n%v\nwant\n%v", ids(hb), ids(ha))
	}
	kinds := map[string]int{}
	for _, h := range ha {
		kinds[h.Kind]++
		if x, y := entries(t, a, h), entries(t, b, h); x != y {
			t.Fatalf("%s %s:\n%s\nwant\n%s", h.Kind, h.ID, y, x)
		}
	}
	for _, k := range Kinds {
		if kinds[k] == 0 {
			t.Fatalf("no %s entity: %v", k, kinds)
		}
	}
	ca, _, err := a.Caps().Counter.Count(ctx)
	if err != nil {
		t.Fatal(err)
	}
	cb, _, err := b.Caps().Counter.Count(ctx)
	if err != nil || string(ca) != string(cb) || len(ca) == 0 {
		t.Fatalf("counter %q, %v; want %q", cb, err, ca)
	}
}

// entries is an entity's operations in order, as JSON.
func entries(t *testing.T, ds store.Datastore, h store.Head) string {
	t.Helper()
	var out []byte
	err := ds.Load(t.Context(), []store.Ref{{Kind: h.Kind, ID: h.ID}}, func(_ store.Ref, packs [][]byte, err error) error {
		if err != nil {
			return err
		}
		es, _, err := pack.Order(packs)
		if err != nil {
			return err
		}
		out, err = json.MarshalIndent(es, "", " ")
		return err
	})
	if err != nil {
		t.Fatalf("%s %s: %v", h.Kind, h.ID, err)
	}
	return string(out)
}

// sameBoards: the two boards show the same issues, threads, people and
// release records.
func sameBoards(t *testing.T, a, b *Board) {
	t.Helper()
	ctx := t.Context()
	same := func(what string, read func(*Board) (any, error)) {
		t.Helper()
		x, err := read(a)
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		y, err := read(b)
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		jx, _ := json.MarshalIndent(x, "", " ")
		jy, _ := json.MarshalIndent(y, "", " ")
		if string(jx) != string(jy) {
			t.Fatalf("%s:\n%s\nwant\n%s", what, jy, jx)
		}
	}
	list, err := a.Issues.List(ctx, issues.ListReq{})
	if err != nil || len(list) < 3 {
		t.Fatalf("issues: %d, %v", len(list), err)
	}
	same("issues", func(b *Board) (any, error) { return b.Issues.List(ctx, issues.ListReq{}) })
	for _, is := range list {
		same("issue "+is.ID, func(b *Board) (any, error) { return b.Issues.Show(ctx, is.ID) })
	}
	same("people", func(b *Board) (any, error) { return b.People.List(ctx) })
	same("releases", func(b *Board) (any, error) { return b.Book().Records(ctx) })
}

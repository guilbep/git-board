package app

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/fake"
)

// The matrix's fake mode: each cell of matrixCells on the fake forge, in
// go test, so in make ci. The real run on GitHub and GitLab waits for the
// accounts and their tokens (docs/prd/visibility-matrix.md).

// matrixAuthor opens the source's issue, as a user of the forge does. It
// is not the posting account, so the issue is the forge's own.
var matrixAuthor = forge.Account{ID: "70", Login: "matrix-ann"}

const matrixEdited = "(edited)"

// TestMatrix runs every cell, one with -run TestMatrix/<cell>, and logs
// the report (go test -v).
func TestMatrix(t *testing.T) {
	t.Parallel()
	cells := matrixCells()
	rows := make([]string, len(cells))
	t.Cleanup(func() { t.Log("\n" + matrixReport(rows)) })
	for i, c := range cells {
		t.Run(c.name(), func(t *testing.T) {
			t.Parallel()
			r, fails := matrixRun(t, c)
			rows[i] = r
			for _, f := range fails {
				t.Error(f)
			}
		})
	}
}

// Running the cells again gives the same report (the PRD's acceptance 3):
// a kind alone, and an internal source to a public destination.
func TestMatrixReplays(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	var cells []matrixCell
	for _, c := range matrixCells() {
		if c == (matrixCell{src: glInternal}) || c == (matrixCell{src: glInternal, dst: ghPublic}) {
			cells = append(cells, c)
		}
	}
	rows := [2][]string{make([]string, len(cells)), make([]string, len(cells))}
	t.Run("runs", func(t *testing.T) { // done when every cell of both runs is
		for i := range rows {
			for j, c := range cells {
				t.Run(fmt.Sprintf("%d/%s", i, c.name()), func(t *testing.T) {
					t.Parallel()
					rows[i][j], _ = matrixRun(t, c)
				})
			}
		}
	})
	md := [2]string{matrixReport(rows[0]), matrixReport(rows[1])}
	if md[0] != md[1] {
		t.Errorf("two runs, two reports:\n%s\n---\n%s", md[0], md[1])
	}
}

// matrixReport is a row per cell that ran, under a header.
func matrixReport(rows []string) string {
	return "| Cell | Rule | Forge issue on dst | Git-board issue on src, dst | Kept said | Fresh clone |\n|---|---|---|---|---|---|\n" +
		strings.Join(slices.DeleteFunc(slices.Clone(rows), func(r string) bool { return r == "" }), "\n")
}

// matrixWhat lists what arrived of an issue: all (the issue, its edit,
// its comment, its close), none, or its parts.
func matrixWhat(found, edited, commented, closed bool) string {
	if !found {
		return "none"
	}
	if edited && commented && closed {
		return "all"
	}
	parts := []string{"issue"}
	for p, ok := range map[string]bool{"edit": edited, "comment": commented, "close": closed} {
		if ok {
			parts = append(parts, p)
		}
	}
	slices.Sort(parts[1:])
	return strings.Join(parts, "+")
}

// matrixOnForge is what of the issue titled title arrived on f.
func matrixOnForge(f *fake.Forge, title string) string {
	for _, is := range f.All() {
		if !strings.Contains(is.Title, title) {
			continue
		}
		commented := slices.ContainsFunc(is.Comments, func(c forge.Comment) bool { return strings.Contains(c.Body, "a comment on "+title) })
		return matrixWhat(true, strings.Contains(is.Title, matrixEdited), commented, is.Status == "closed")
	}
	return matrixWhat(false, false, false, false)
}

// matrixInBoard is what of the issue titled title b holds.
func matrixInBoard(ctx context.Context, b *Board, title string) (string, error) {
	list, err := b.Issues.List(ctx, issues.ListReq{})
	if err != nil {
		return "", err
	}
	for _, is := range list {
		if !strings.Contains(is.Title, title) {
			continue
		}
		th, err := b.Issues.Show(ctx, is.ID)
		if err != nil {
			return "", err
		}
		commented := slices.ContainsFunc(th.Events, func(e issues.Event) bool {
			return e.Kind == "comment" && strings.Contains(e.Body, "a comment on "+title)
		})
		return matrixWhat(true, strings.Contains(is.Title, matrixEdited), commented, th.Status == "closed"), nil
	}
	return matrixWhat(false, false, false, false), nil
}

// matrixLeaks lists what of the source's issue a destination holds or was
// sent: its title, body, comment or author, in any issue or write.
func matrixLeaks(f *fake.Forge, title string) []string {
	marks := []string{title, "Opened on the forge by", "a comment on " + title, matrixAuthor.Login}
	var texts []string
	for _, is := range f.All() {
		texts = append(texts, is.Title, is.Body, is.Author.Login)
		for _, c := range is.Comments {
			texts = append(texts, c.Body, c.Author.Login)
		}
	}
	for _, w := range f.Writes() {
		texts = append(texts, w.Args...)
	}
	var out []string
	for _, s := range texts {
		for _, m := range marks {
			if strings.Contains(s, m) {
				out = append(out, fmt.Sprintf("%q holds %q", s, m))
			}
		}
	}
	return out
}

// matrixProject is a cell's fake project for role, src or dst. The hosts
// name no real forge: the fake mode reaches none.
func matrixProject(c matrixCell, role string, k matrixKind) *fake.Forge {
	host := "gitlab.example.com"
	if strings.HasPrefix(string(k), "gh-") {
		host = "github.example.com"
	}
	f := fake.New(host + "/gb-matrix/" + c.name() + "-" + role)
	f.SetVisibility(k.visibility())
	return f
}

// matrixRun is a cell. An issue is opened, edited, commented on and
// closed on the source, as its users do it, and another in git-board. One
// forge sync runs, then the test reads what each side holds. A cell alone
// also pushes the board to its git remote, a local path, and opens a fresh
// clone, whose first open pulls the board (GB-42). It answers the cell's
// report row and what differs from the rule.
func matrixRun(t *testing.T, c matrixCell) (row string, fails []string) {
	ctx := t.Context()
	fail := func(format string, args ...any) { fails = append(fails, fmt.Sprintf(format, args...)) }
	git := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	open := func(dir string) *Board {
		b, err := Open(ctx, dir, Options{})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { b.Close() })
		return b
	}

	tag := "[" + c.name() + "]"
	fromForge, fromBoard := tag+" opened on "+string(c.src), tag+" opened in git-board"

	// the source, as its users do it
	src := matrixProject(c, "src", c.src)
	is := src.Add(forge.Issue{Author: matrixAuthor, Title: fromForge, Body: "Opened on the forge by its user."})
	src.Edit(is.Number, func(is *forge.Issue) {
		is.Title += " " + matrixEdited
		is.Comments = append(is.Comments, forge.Comment{Author: matrixAuthor, Body: "a comment on " + fromForge})
		is.Status = "closed"
	})
	run := ForgeRun{AllowCreate: true, Forges: []NamedForge{{Name: "src", Forge: src}}}
	var dst *fake.Forge
	if c.dst != "" {
		dst = matrixProject(c, "dst", c.dst)
		run.Forges = append(run.Forges, NamedForge{Name: "dst", Forge: dst})
	}

	// the board, and alone, its origin, a local path
	dir, origin := t.TempDir(), filepath.Join(t.TempDir(), "origin.git")
	git("-C", dir, "init", "-q")
	if c.dst == "" {
		git("init", "-q", "--bare", origin)
		git("-C", dir, "remote", "add", BoardRemote, origin)
	}
	b := open(dir)
	b.Config.Forges.PublishPrivate = c.pp
	me, err := b.People.New(ctx, "me", "")
	if err != nil {
		t.Fatal(err)
	}
	b.Issues.Me = me.ID
	mine, err := b.Issues.New(ctx, issues.NewReq{Title: fromBoard, Body: "Opened in git-board."})
	if err != nil {
		t.Fatal(err)
	}
	th, err := b.Issues.Show(ctx, mine.ID)
	if err != nil {
		t.Fatal(err)
	}
	title := fromBoard + " " + matrixEdited
	if _, err := b.Issues.Edit(ctx, mine.ID, &title, nil, th); err != nil {
		t.Fatal(err)
	}
	if _, _, err := b.Issues.Comment(ctx, mine.ID, "a comment on "+fromBoard); err != nil {
		t.Fatal(err)
	}
	if err := b.Issues.SetStatus(ctx, mine.ID, "closed"); err != nil {
		t.Fatal(err)
	}

	kept := map[string]bool{}
	var mu sync.Mutex // ponytail: the run can call See from its goroutines
	run.See = func(e SyncEvent) {
		if e.What == "kept" {
			mu.Lock()
			kept[e.Forge] = true
			mu.Unlock()
		}
	}
	if _, err := b.SyncForges(ctx, WaySync, run); err != nil {
		fail("sync: %v", err)
	}

	// the forges
	rule, toDst, local := "alone", "n/a", matrixOnForge(src, fromBoard)
	if local != "all" {
		fail("%q on the source: %s arrived, want all", fromBoard, local)
	}
	if kept["src"] {
		fail("the run said the source kept something off: nothing is kept off the source")
	}
	if dst != nil {
		want := "none"
		rule = "kept off"
		if c.crosses() {
			want, rule = "all", "crosses"
		}
		if toDst = matrixOnForge(dst, fromForge); toDst != want {
			fail("%q on the destination: %s arrived, want %s", fromForge, toDst, want)
		}
		if want == "none" {
			for _, l := range matrixLeaks(dst, fromForge) {
				fail("the destination got the source's issue: %s", l)
			}
		}
		onDst := matrixOnForge(dst, fromBoard)
		if onDst != "all" {
			fail("%q on the destination: %s arrived, want all", fromBoard, onDst)
		}
		local += ", " + onDst
		if kept["dst"] == c.crosses() {
			fail("the run said kept on the destination: %v, want %v", kept["dst"], !c.crosses())
		}
	}

	cloned := "n/a"
	if dst != nil {
		row = fmt.Sprintf("| %s | %s | %s | %s | %v | %s |", c.name(), rule, toDst, local, kept["dst"], cloned)
		return row, fails
	}

	// alone: a push to origin, then a fresh clone, whose first open pulls
	// origin's board. A local path is pushed with no check, so the
	// result does not depend on a destination: the pairs skip this part,
	// which keeps the matrix in its time budget under -race.
	if _, err := b.Push(ctx, BoardRemote); err != nil {
		fail("push to the git remote: %v", err)
	}
	clone := t.TempDir()
	git("clone", "-q", origin, clone)
	cb := open(clone)
	cloned = "pulled nothing"
	if note := cb.PullIfEmpty(ctx); note == nil || note.Error != "" || note.Issues != 2 {
		fail("the fresh clone's first open: %+v, want 2 issues pulled", note)
	} else {
		cloned = fmt.Sprintf("pulled %d", note.Issues)
	}
	for _, title := range []string{fromForge, fromBoard} {
		got, err := matrixInBoard(ctx, cb, title)
		if err != nil {
			fail("the fresh clone: %v", err)
		} else if got != "all" {
			fail("%q in the fresh clone: %s arrived, want all", title, got)
		}
		cloned += ", " + got
	}
	row = fmt.Sprintf("| %s | %s | %s | %s | %v | %s |", c.name(), rule, toDst, local, kept["dst"], cloned)
	return row, fails
}

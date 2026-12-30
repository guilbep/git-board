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
// go test, so in make ci. The real one is matrix_real_test.go.

// matrixAuthor opens the source's issue, as a user of the forge does. It
// is not the posting account, so the issue is the forge's own.
var matrixAuthor = forge.Account{ID: "70", Login: "matrix-ann"}

const matrixEdited = "(edited)"

// TestMatrix runs every cell, one with -run TestMatrix/<cell>, and logs
// the report (go test -v). Each word of a cell's row is checked, so two
// runs that pass give one report (the PRD's acceptance 3).
func TestMatrix(t *testing.T) {
	t.Parallel()
	cells := matrixCells()
	rows := make([]string, len(cells))
	t.Cleanup(func() { t.Log("\n" + matrixReport(rows)) })
	for i, c := range cells {
		t.Run(c.name(), func(t *testing.T) {
			t.Parallel()
			r, fails := matrixRun(t, c, matrixFake)
			rows[i] = r
			for _, f := range fails {
				t.Error(f)
			}
		})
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

// matrixSide is a cell's project, fake or real. open opens an issue there,
// edits its title, comments on it and closes it, as its users do.
type matrixSide struct {
	forge.Forge
	open func(ctx context.Context, title, comment string) error
	// writes are what was sent there, and author who opens the issues: known
	// on the fake alone, as on a real forge it is the account that posts
	writes func() []string
	author string
}

// all are the project's issues, whole.
func (s matrixSide) all(ctx context.Context) ([]forge.Issue, error) {
	list, err := s.Issues(ctx, 0)
	for i := range list {
		if err == nil {
			list[i], err = s.Complete(ctx, list[i])
		}
	}
	return list, err
}

// matrixOnForge is what of the issue titled title is in list.
func matrixOnForge(list []forge.Issue, title string) string {
	for _, is := range list {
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
func matrixLeaks(s matrixSide, list []forge.Issue, title string) []string {
	marks := []string{title, "Opened on the forge by", "a comment on " + title}
	if s.author != "" {
		marks = append(marks, s.author)
	}
	var texts []string
	for _, is := range list {
		texts = append(texts, is.Title, is.Body, is.Author.Login)
		for _, c := range is.Comments {
			texts = append(texts, c.Body, c.Author.Login)
		}
	}
	if s.writes != nil {
		texts = append(texts, s.writes()...)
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

// matrixFake is a cell's fake project for role, src or dst. The hosts
// name no real forge: the fake mode reaches none.
func matrixFake(_ *testing.T, c matrixCell, role string, k matrixKind) matrixSide {
	host := "gitlab.example.com"
	if strings.HasPrefix(string(k), "gh-") {
		host = "github.example.com"
	}
	f := fake.New(host + "/gb-matrix/" + c.name() + "-" + role)
	f.SetVisibility(k.visibility())
	return matrixSide{Forge: f, author: matrixAuthor.Login,
		open: func(_ context.Context, title, comment string) error {
			is := f.Add(forge.Issue{Author: matrixAuthor, Title: title, Body: "Opened on the forge by its user."})
			f.Edit(is.Number, func(is *forge.Issue) {
				is.Title += " " + matrixEdited
				is.Comments = append(is.Comments, forge.Comment{Author: matrixAuthor, Body: comment})
				is.Status = "closed"
			})
			return nil
		},
		writes: func() (out []string) {
			for _, w := range f.Writes() {
				out = append(out, w.Args...)
			}
			return out
		}}
}

// matrixRun is a cell. An issue is opened, edited, commented on and
// closed on the source, as its users do it, and another in git-board. One
// forge sync runs, then the test reads what each side holds. A cell alone
// also pushes the board to its git remote, a local path, and opens a fresh
// clone, whose first open pulls the board (GB-42). It answers the cell's
// report row and what differs from the rule.
func matrixRun(t *testing.T, c matrixCell, project func(t *testing.T, c matrixCell, role string, k matrixKind) matrixSide) (row string, fails []string) {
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
	src := project(t, c, "src", c.src)
	if err := src.open(ctx, fromForge, "a comment on "+fromForge); err != nil {
		t.Fatal(err)
	}
	run := ForgeRun{AllowCreate: true, Forges: []NamedForge{{Name: "src", Forge: src.Forge}}}
	var dst matrixSide
	if c.dst != "" {
		dst = project(t, c, "dst", c.dst)
		run.Forges = append(run.Forges, NamedForge{Name: "dst", Forge: dst.Forge})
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
	onSrc, err := src.all(ctx)
	if err != nil {
		t.Fatal(err)
	}
	rule, toDst, local := "alone", "n/a", matrixOnForge(onSrc, fromBoard)
	if local != "all" {
		fail("%q on the source: %s arrived, want all", fromBoard, local)
	}
	if kept["src"] {
		fail("the run said the source kept something off: nothing is kept off the source")
	}
	if c.dst != "" {
		there, err := dst.all(ctx)
		if err != nil {
			t.Fatal(err)
		}
		want := "none"
		rule = "kept off"
		if c.crosses() {
			want, rule = "all", "crosses"
		}
		if toDst = matrixOnForge(there, fromForge); toDst != want {
			fail("%q on the destination: %s arrived, want %s", fromForge, toDst, want)
		}
		if want == "none" {
			for _, l := range matrixLeaks(dst, there, fromForge) {
				fail("the destination got the source's issue: %s", l)
			}
		}
		onDst := matrixOnForge(there, fromBoard)
		if onDst != "all" {
			fail("%q on the destination: %s arrived, want all", fromBoard, onDst)
		}
		local += ", " + onDst
		if kept["dst"] == c.crosses() {
			fail("the run said kept on the destination: %v, want %v", kept["dst"], !c.crosses())
		}
	}

	cloned := "n/a"
	if c.dst != "" {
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

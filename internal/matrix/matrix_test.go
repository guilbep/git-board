package matrix

import (
	"context"
	"flag"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/guilbep/git-board/core/forge"
	"github.com/guilbep/git-board/core/forge/fake"
	"github.com/guilbep/git-board/internal/store"
	"github.com/guilbep/git-board/internal/store/storetest"
)

var (
	real   = flag.Bool("matrix.real", false, "run against github.com and gitlab.epfl.ch, with the GB_MATRIX_* tokens")
	keep   = flag.Bool("matrix.keep", false, "real mode: keep the gb-matrix-* projects and the local repositories")
	report = flag.String("matrix.report", "", "write the Markdown report to this file")
)

// env makes a cell's forge projects. unavailable says why one can't be
// made as asked (a forge that refuses that visibility): the cell is then
// reported as such, not failed.
type env interface {
	project(t *testing.T, c Cell, role string, k Kind) (f forge.Forge, unavailable string)
}

// fakeEnv is the fake forge, a project per role and cell.
type fakeEnv struct{}

func (fakeEnv) project(_ *testing.T, c Cell, role string, k Kind) (forge.Forge, string) {
	host := "gitlab.epfl.ch"
	if k.GitHub() {
		host = "github.com"
	}
	f := fake.New(host + "/gb-matrix/" + c.Name() + "-" + role)
	f.SetVisibility(k.Visibility())
	return f, ""
}

// TestMatrix runs every cell, one with -run TestMatrix/<cell>, and writes
// the report once they are all done.
func TestMatrix(t *testing.T) {
	var e env = fakeEnv{}
	if *real {
		e = newRealEnv(t)
	}
	cells := Cells()
	rows := make([]*row, len(cells))
	t.Cleanup(func() { // after every subtest, parallel ones included
		var ran []row
		for _, r := range rows {
			if r != nil {
				ran = append(ran, *r)
			}
		}
		md := scrub(render(ran, *real))
		if *report == "" {
			t.Log("\n" + md)
			return
		}
		if err := os.WriteFile(*report, []byte(md), 0o644); err != nil {
			t.Error(err)
		}
	})
	for i, c := range cells {
		t.Run(c.Name(), func(t *testing.T) {
			if !*real {
				t.Parallel()
			}
			// a cell that stops (t.Fatal) is still in the report
			rows[i] = &row{cell: c, fails: []string{"didn't finish: see the test's log"}}
			r := runCell(t, e, c)
			rows[i] = &r
			for _, f := range r.fails {
				t.Error(scrub(f))
			}
		})
	}
}

// Re-running gives the same report (the PRD's acceptance 3).
func TestMatrixReplays(t *testing.T) {
	t.Parallel()
	var cells []Cell
	for _, c := range Cells() {
		if c.Src == GLInternal || c.Dst == "" {
			cells = append(cells, c)
		}
	}
	var md [2]string
	for i := range md {
		var rows []row
		for _, c := range cells {
			rows = append(rows, runCell(t, fakeEnv{}, c))
		}
		md[i] = render(rows, false)
	}
	if md[0] != md[1] {
		t.Errorf("two runs, two reports:\n%s\n---\n%s", md[0], md[1])
	}
}

// No token reaches the report or a failure (acceptance 4).
func TestScrub(t *testing.T) {
	t.Setenv(ghTokenEnv, "ghp_sentinel")
	t.Setenv(glTokenEnv, "glpat-sentinel")
	if got := scrub("a ghp_sentinel and a glpat-sentinel"); strings.Contains(got, "sentinel") {
		t.Errorf("scrub left a token: %q", got)
	}
}

// scrub hides the tokens, wherever they turn up.
func scrub(s string) string {
	for _, name := range []string{ghTokenEnv, glTokenEnv} {
		if v := os.Getenv(name); len(v) >= 4 {
			s = strings.ReplaceAll(s, v, "<"+name+">")
		}
	}
	return s
}

// row is what a cell did. Each "what arrived" is all, none, or what of the
// issue did: its edit, comment and close.
type row struct {
	cell        Cell
	unavailable string
	forgeToDst  string // the issue opened on the source, on the destination
	withPP      string // the same, after a run with publish-private ("" not run)
	localToSrc  string // the issue opened in git-board, on the source
	localToDst  string
	cloneForge  string // in a fresh clone, after its pull
	cloneLocal  string
	onOpen      int    // issues a fresh clone shows before any pull (#74)
	page        string // what the run said, per project
	fails       []string
}

// the four things of an issue that may cross
const all = "all"

// what lists what arrived of an issue: all, none, or its parts.
func what(found, edited, commented, closed bool) string {
	if !found {
		return "none"
	}
	if edited && commented && closed {
		return all
	}
	parts := []string{"issue"}
	for _, p := range []struct {
		ok   bool
		name string
	}{{edited, "edit"}, {commented, "comment"}, {closed, "close"}} {
		if p.ok {
			parts = append(parts, p.name)
		}
	}
	return strings.Join(parts, "+")
}

// onForge is what of the issue titled title arrived on f.
func onForge(ctx context.Context, f forge.Forge, title, comment string) (string, error) {
	issues, err := f.Issues(ctx, 0)
	if err != nil {
		return "", err
	}
	for _, is := range issues {
		if !strings.Contains(is.Title, title) {
			continue
		}
		if is, err = f.Complete(ctx, is); err != nil {
			return "", err
		}
		commented := slices.ContainsFunc(is.Comments, func(c forge.Comment) bool { return strings.Contains(c.Body, comment) })
		return what(true, strings.Contains(is.Title, edited), commented, is.Status == "closed"), nil
	}
	return what(false, false, false, false), nil
}

// inBoard is what of the issue titled title b holds.
func inBoard(b *store.Backend, title, comment string) (string, error) {
	issues, err := b.ListIssues()
	if err != nil {
		return "", err
	}
	for _, is := range issues {
		if !strings.Contains(is.Title, title) {
			continue
		}
		th, err := b.Thread(is.ID)
		if err != nil {
			return "", err
		}
		commented := slices.ContainsFunc(th.Events, func(e store.Event) bool { return e.Kind == "comment" && strings.Contains(e.Body, comment) })
		return what(true, strings.Contains(is.Title, edited), commented, is.Status == "closed"), nil
	}
	return what(false, false, false, false), nil
}

const edited = "(edited)"

// dir is a new directory: kept with -matrix.keep, and logged as what,
// else the test's.
func dir(t *testing.T, what string) string {
	if !*keep {
		return t.TempDir()
	}
	d, err := os.MkdirTemp("", "gb-matrix-")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("kept, %s: %s", what, d)
	return d
}

// runCell is the scenario: an issue opened, edited, commented on and
// closed on the source, as its users would; another in git-board; a sync
// and a push to the git remote; then what each side holds, and a fresh
// clone's board.
func runCell(t *testing.T, e env, c Cell) (r row) {
	ctx := t.Context()
	r.cell = c
	fail := func(format string, args ...any) { r.fails = append(r.fails, fmt.Sprintf(format, args...)) }
	src, why := e.project(t, c, "src", c.Src)
	run := store.ForgeRun{AllowCreate: true, Forges: []store.NamedForge{{Name: "src", Forge: src}}}
	var dst forge.Forge
	if why == "" && c.Dst != "" {
		dst, why = e.project(t, c, "dst", c.Dst)
		run.Forges = append(run.Forges, store.NamedForge{Name: "dst", Forge: dst})
	}
	if why != "" {
		r.unavailable = why
		return r
	}

	tag := "[" + c.Name() + "]"
	fromForge, fromBoard := tag+" opened on "+string(c.Src), tag+" opened in git-board"
	if err := forgeSide(ctx, src, fromForge); err != nil {
		fail("on %s, as its users would: %v", c.Src, err)
		return r
	}

	origin, here := dir(t, "the git remote"), dir(t, "the board")
	storetest.Git(t, origin, "init", "-q", "--bare")
	storetest.Git(t, here, "init", "-q")
	storetest.Git(t, here, "config", "user.name", "matrix")
	storetest.Git(t, here, "config", "user.email", "matrix@example.com")
	storetest.Git(t, here, "remote", "add", "origin", origin)
	storetest.Init(t, here)
	b := storetest.Open(t, here)
	if err := boardSide(b, fromBoard); err != nil {
		fail("in git-board: %v", err)
		return r
	}

	said := map[string][]string{}
	run.See = func(e store.SyncEvent) { hear(said, e) }
	if _, err := b.SyncForges(ctx, run); err != nil {
		fail("sync: %v", err)
	}
	if _, err := b.Push("origin"); err != nil {
		fail("push to the git remote: %v", err)
	}

	check := func(got *string, want string, f forge.Forge, title, side string) {
		var err error
		if *got, err = onForge(ctx, f, title, "a comment on "+title); err != nil {
			fail("reading %s: %v", side, err)
		} else if *got != want {
			fail("%q on %s: %s arrived, want %s", title, side, *got, want)
		}
	}
	r.page = page(said) // the first run's: the one publish-private's doesn't change
	check(&r.localToSrc, all, src, fromBoard, "the source")
	if dst != nil {
		want := "none"
		if Crosses[c.Src][c.Dst] {
			want = all
		}
		check(&r.forgeToDst, want, dst, fromForge, "the destination")
		check(&r.localToDst, all, dst, fromBoard, "the destination")
		if want != all {
			run.PublishPrivate = true
			if _, err := b.SyncForges(ctx, run); err != nil {
				fail("sync with publish-private: %v", err)
			}
			check(&r.withPP, all, dst, fromForge, "the destination, with publish-private")
		}
	}

	clone := dir(t, "the fresh clone")
	storetest.Git(t, clone, "clone", "-q", origin, ".")
	cb := storetest.Open(t, clone)
	if issues, err := cb.ListIssues(); err != nil {
		fail("the fresh clone: %v", err)
	} else {
		r.onOpen = len(issues)
	}
	if err := cb.Pull("origin"); err != nil {
		fail("the fresh clone's pull: %v", err)
	}
	for _, x := range []struct {
		got   *string
		title string
	}{{&r.cloneForge, fromForge}, {&r.cloneLocal, fromBoard}} {
		var err error
		if *x.got, err = inBoard(cb, x.title, "a comment on "+x.title); err != nil {
			fail("the fresh clone: %v", err)
		} else if *x.got != all {
			fail("%q in a fresh clone: %s arrived, want all", x.title, *x.got)
		}
	}
	return r
}

// forgeSide opens, edits, comments on and closes an issue on f, through
// its posting account, as the forge's users would: with no marker, it is
// the forge's own.
func forgeSide(ctx context.Context, f forge.Forge, title string) error {
	is, err := f.CreateIssue(ctx, title, "Opened on the forge.")
	if err != nil {
		return err
	}
	if err := f.SetTitle(ctx, is.Ref(), title+" "+edited); err != nil {
		return err
	}
	if _, err := f.CreateComment(ctx, is.Ref(), "a comment on "+title); err != nil {
		return err
	}
	return f.SetStatus(ctx, is.Ref(), "closed")
}

// boardSide does the same in git-board.
func boardSide(b *store.Backend, title string) error {
	id, err := b.NewIssue(title, "Opened in git-board.", nil)
	if err != nil {
		return err
	}
	if err := b.SetTitle(id, title+" "+edited); err != nil {
		return err
	}
	if _, err := b.AddComment(id, "a comment on "+title); err != nil {
		return err
	}
	return b.SetStatus(id, "closed")
}

// hear keeps what the run said, per project: its counts, and its lines
// (warnings, left out, held).
func hear(said map[string][]string, e store.SyncEvent) {
	switch e.What {
	case "progress", "waiting":
	case "warning", "left", "held":
		said[e.Forge] = append(said[e.Forge], e.Text(false, ""))
	default:
		if e.Issue != "" && e.Text(false, "x") != "" {
			said[e.Forge] = append(said[e.Forge], e.What)
		}
	}
}

// page says what was heard, counted: "dst: posted 1; src: created 1, posted 1".
func page(said map[string][]string) string {
	var out []string
	for _, f := range slices.Sorted(func(yield func(string) bool) {
		for k := range said {
			if !yield(k) {
				return
			}
		}
	}) {
		n := map[string]int{}
		var order []string
		for _, w := range said[f] {
			if n[w] == 0 {
				order = append(order, w)
			}
			n[w]++
		}
		slices.Sort(order)
		var parts []string
		for _, w := range order {
			parts = append(parts, fmt.Sprintf("%s %d", w, n[w]))
		}
		out = append(out, f+": "+strings.Join(parts, ", "))
	}
	if len(out) == 0 {
		return "nothing"
	}
	return strings.Join(out, "; ")
}

// render is the report: a row per cell, then the failures, then the
// checklist a human walks through on the first real run.
func render(rows []row, real bool) string {
	var b strings.Builder
	mode := "fake forge"
	if real {
		mode = "github.com and gitlab.epfl.ch"
	}
	fmt.Fprintf(&b, "# Visibility matrix (%s)\n\n", mode)
	b.WriteString("Rule: whether the issue opened on the source may reach the destination (docs/spec/sync.md, \"Nothing private published\"). " +
		"What arrived: all (the issue, its edit, its comment, its close), none, or the parts that did.\n\n")
	b.WriteString("| Cell | Rule | Forge issue → dst | With publish-private | Git-board issue → src, dst | Fresh clone, after pull | On open (#74) | The run said | Result |\n")
	b.WriteString("|---|---|---|---|---|---|---|---|---|\n")
	failed := 0
	for _, r := range rows {
		rule, toDst, pp, local := "alone", "n/a", "n/a", r.localToSrc
		if r.cell.Dst != "" {
			rule = "skipped"
			if Crosses[r.cell.Src][r.cell.Dst] {
				rule = "crosses"
			}
			toDst, local = r.forgeToDst, r.localToSrc+", "+r.localToDst
			if r.withPP != "" {
				pp = r.withPP
			}
		}
		result := "pass"
		switch {
		case r.unavailable != "":
			result = "unavailable: " + r.unavailable
		case len(r.fails) > 0:
			result, failed = "**fail**", failed+1
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | forge %s, git-board %s | %d | %s | %s |\n",
			r.cell.Name(), rule, toDst, pp, local, r.cloneForge, r.cloneLocal, r.onOpen, r.page, result)
	}
	fmt.Fprintf(&b, "\n%d cells, %d failed.\n", len(rows), failed)
	if failed > 0 {
		b.WriteString("\n## Failures\n\nEach is an issue to open, not a fix in the matrix's branch.\n\n")
		for _, r := range rows {
			for _, f := range r.fails {
				fmt.Fprintf(&b, "- %s: %s\n", r.cell.Name(), f)
			}
		}
	}
	b.WriteString("\n## What a human looks at\n\n" +
		"Run with `--keep`; the log names each cell's projects and local repositories (the board, the git remote, the fresh clone). " +
		"Open each project in the browser, and the board and the clone with `git board`: they have no forge settings, " +
		"the run gave the projects to sync itself, so the run's words are the report's \"The run said\" column.\n\n")
	for _, r := range rows {
		fmt.Fprintf(&b, "### %s\n\n%s\n", r.cell.Name(), checklist(r.cell))
	}
	return b.String()
}

// checklist is what to look at in the page for a cell.
func checklist(c Cell) string {
	fromForge := "\"[" + c.Name() + "] opened on " + string(c.Src) + "\""
	items := []string{
		"- [ ] The board shows both issues, each with its comment, closed; the one from " + string(c.Src) + " says where it came from.",
		"- [ ] On the " + string(c.Src) + " project, the git-board issue: its header names git-board, its comment is there, it is closed.",
		"- [ ] The fresh clone opens on both issues before any pull (#74), or says where they are.",
	}
	if c.Dst != "" {
		items = append(items, "- [ ] On the "+string(c.Dst)+" project, the git-board issue, as on the source.")
		if Crosses[c.Src][c.Dst] {
			items = append(items, "- [ ] On the "+string(c.Dst)+" project, "+fromForge+", with its comment, closed, its header naming "+string(c.Src)+".")
		} else {
			items = append(items,
				"- [ ] On the "+string(c.Dst)+" project, no "+fromForge+": not its title, not its comment.",
				"- [ ] What the run said (the report's column, the lines the Sync page lists) tells the issue wasn't sent to "+string(c.Dst)+", and why. Is publish-private offered? (Nothing says it today.)",
				"- [ ] With publish-private on, the next sync sends it.")
		}
	}
	return strings.Join(items, "\n") + "\n"
}

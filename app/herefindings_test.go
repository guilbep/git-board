package app

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/guilbep/git-board/domain/cycle"
	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/domain/issues/issuesync"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/fake"
	"github.com/guilbep/git-board/kernel"
)

const securitySteps = "\n[cycle]\nsteps = [\"code\", \"review\", \"security\", \"verify\"]\nvalidation = [\"qa\"]\n"

// secured is an issue in review with a branch, approved and looked at: the
// security step waits for nothing more.
func secured(t *testing.T) (dir string, b *Board, issue, head string) {
	t.Helper()
	root := t.TempDir()
	fixtures.To(t, "secured", root, func(root string) {
		newCycleBoard(t, root, securitySteps)
		newSecured(t, root)
	})
	dir, b, _ = openCycleBoard(t, root)
	branch := gitT(t, dir, "branch", "--show-current")
	list, err := b.Issues.List(t.Context(), issues.ListReq{})
	if err != nil || len(list) != 1 {
		t.Fatalf("%d issues, %v", len(list), err)
	}
	b.PRs.Put(branch, &forge.PR{Number: 1, State: "OPEN"})
	return dir, b, list[0].ID, gitT(t, dir, "rev-parse", "HEAD")
}

func newSecured(t *testing.T, root string) {
	t.Helper()
	ctx := t.Context()
	dir, b, _ := openCycleBoard(t, root)
	is, err := b.Issues.New(ctx, issues.NewReq{Title: "Safe", Assign: []string{"status=in-review", "risk=normal"}, Force: true})
	if err != nil {
		t.Fatal(err)
	}
	gitT(t, dir, "switch", "-q", "-c", "feat/"+is.ID[:7]+"-safe")
	head := commitFile(t, dir, "a.go", "package a\nrun(name)\n")
	if _, err := b.Act(ctx, CycleAct{Name: is.ID, Action: "review", State: "APPROVE", Body: "Read."}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := b.Issues.CommentMeta(ctx, is.ID, "Read a.go.", map[string]string{"security:look": "1", "security:commit": head}); err != nil {
		t.Fatal(err)
	}
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
}

// keepHere keeps an entry of the person who writes in this clone.
func keepHere(t *testing.T, b *Board, issue string, e findingEntry) findingEntry {
	t.Helper()
	e.Author = b.Issues.Me
	if err := b.hereFindings().Add(t.Context(), issue, e); err != nil {
		t.Fatal(err)
	}
	return e
}

// The merge, a status moved by hand and the sign-off wait for a finding
// that is only in this clone, and its answer lets them go; a file that does
// not read stops them too.
func TestHereFindingHoldsTheMerge(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	_, b, id, head := secured(t)
	merge := func(ctx context.Context) error {
		_, err := b.Act(ctx, CycleAct{Name: id, Action: "merge", Number: 1, SHA: head})
		return err
	}
	move := func(ctx context.Context) error {
		_, err := b.Issues.Set(ctx, issues.SetReq{Name: id, Assign: []string{"status=qa"}})
		return err
	}
	if err := merge(ctx); err != nil && strings.Contains(err.Error(), "security") {
		t.Fatalf("held with no finding: %v", err)
	}
	f := keepHere(t, b, id, anEntry("high", "sEcReT"))
	v, err := b.Cycle(ctx, id, "")
	if err != nil {
		t.Fatal(err)
	}
	if w := v.Evidence.Security; v.SecurityLeft != "1 high security finding is open" || len(w.Findings) != 1 || !w.Findings[0].Here || w.Findings[0].ID != f.ID || w.Findings[0].By != "dev" && w.Findings[0].By != "" || w.Looks[0].Here {
		t.Fatalf("the cycle: %q, %+v", v.SecurityLeft, w)
	}
	for name, err := range map[string]error{"merge": merge(ctx), "move": move(ctx)} {
		if err == nil || !strings.Contains(err.Error(), "1 high security finding is open") {
			t.Errorf("%s: %v", name, err)
		}
	}
	// a request from another machine is held as well, and learns nothing
	far := Elsewhere(ctx)
	hidden := func(name string, err error) {
		t.Helper()
		if err == nil || !strings.HasSuffix(err.Error(), "waits for the security step") || strings.Contains(err.Error(), "finding") {
			t.Errorf("%s from another machine: %v", name, err)
		}
	}
	hidden("merge", merge(far))
	hidden("move", move(far))
	if v, err := b.Cycle(far, id, ""); err != nil || v.SecurityLeft != "" || len(v.Evidence.Security.Findings) != 0 {
		t.Errorf("the cycle from another machine: %q, %+v, %v", v.SecurityLeft, v.Evidence.Security, err)
	}

	// broken: never "no findings"
	path := b.hereFindings().Where(id)
	whole, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, whole[:len(whole)-9], 0o600); err != nil {
		t.Fatal(err)
	}
	for name, err := range map[string]error{"merge": merge(ctx), "move": move(ctx)} {
		if err == nil || !strings.Contains(err.Error(), path) || strings.Contains(err.Error(), "sEcReT") {
			t.Errorf("%s with a broken file: %v", name, err)
		}
	}
	hidden("merge with a broken file", merge(far))
	hidden("move with a broken file", move(far))
	if st, err := b.State(ctx); err != nil || len(st.Findings) != 1 || !strings.Contains(st.Findings[0].Problem, path) {
		t.Errorf("the state with a broken file: %+v, %v", st.Findings, err)
	}
	if err := os.WriteFile(path, whole, 0o600); err != nil {
		t.Fatal(err)
	}

	// answered: they go on
	keepHere(t, b, id, findingEntry{ID: newEntryID(), Time: f.Time, Body: "x", Meta: map[string]string{"security:of": f.ID, "security:state": "fixed"}})
	for name, ctx := range map[string]context.Context{"here": ctx, "elsewhere": far} {
		if err := merge(ctx); err != nil && strings.Contains(err.Error(), "security") {
			t.Errorf("answered, %s: %v", name, err)
		}
	}
	if err := move(far); err != nil {
		t.Errorf("answered, the move: %v", err)
	}
}

// The sign-off asks for a reason while a finding is only here, and says
// that the reason goes to the board.
func TestHereFindingHoldsTheSignoff(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	_, b, id, head := secured(t)
	if _, err := b.Issues.Set(ctx, issues.SetReq{Name: id, Assign: []string{"status=qa"}, Force: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Act(ctx, CycleAct{Name: id, Action: "verify", Output: "ok", Commit: head}); err != nil {
		t.Fatal(err)
	}
	keepHere(t, b, id, anEntry("high", "x"))
	for name, c := range map[string]struct {
		ctx  context.Context
		want string
	}{"here": {ctx, "1 high security finding is open; sign off with a reason"}, "elsewhere": {Elsewhere(ctx), "waits for the security step; sign off with a reason"}} {
		if _, err := b.Act(c.ctx, CycleAct{Name: id, Action: "signoff"}); err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), "The reason goes to the board: do not describe the finding") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if v, err := b.Act(ctx, CycleAct{Name: id, Action: "signoff", Why: "A tool of ours."}); err != nil || !v.Done {
		t.Errorf("with a reason: %v", err)
	}
}

// An entry in both places counts once, and the board's is the one; the
// answers and the since of a look follow the id it had here.
func TestHereFindingInBothPlaces(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	dir, b, id, head := secured(t)
	f := keepHere(t, b, id, anEntry("high", "here"))
	answer := keepHere(t, b, id, findingEntry{ID: newEntryID(), Time: f.Time, Body: "Mine.", Meta: map[string]string{"security:of": f.ID, "security:state": "accepted", "security:why": "ok"}})
	for range 2 { // published twice, by a crash between the two writes
		if _, _, err := b.Issues.CommentMeta(ctx, id, f.Body, map[string]string{"security:severity": "high", "security:id": f.ID}); err != nil {
			t.Fatal(err)
		}
	}
	v, err := b.Cycle(ctx, id, "")
	if err != nil {
		t.Fatal(err)
	}
	if fs := v.Evidence.Security.Findings; len(fs) != 1 || fs[0].Text != "here" || fs[0].Here || fs[0].ID != f.ID || fs[0].State != "accepted" {
		t.Errorf("in both places: %+v", fs)
	}
	// its answer published too, then opened again: the old one here is not the last
	for _, m := range []map[string]string{{"security:of": f.ID, "security:state": "accepted", "security:why": "ok", "security:id": answer.ID}, {"security:of": f.ID, "security:state": "open"}} {
		if _, _, err := b.Issues.CommentMeta(ctx, id, "Mine.", m); err != nil {
			t.Fatal(err)
		}
	}
	if v, err := b.Cycle(ctx, id, ""); err != nil || v.Evidence.Security.Findings[0].State != "open" {
		t.Errorf("opened again on the board: %+v, %v", v.Evidence.Security, err)
	}
	th, err := b.Issues.Show(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if n, _, err := b.FindingsOnlyHere(ctx, th); n != 0 || err != nil {
		t.Errorf("%d findings are only here, %v", n, err)
	}

	// what came since a look that is only here
	last := commitFile(t, dir, "b.go", "package a\n")
	commitFile(t, dir, "c.go", "package a\n")
	if _, err := b.CycleChanges(ctx, id, "", last); err == nil {
		t.Fatal("since a commit nobody read")
	}
	keepHere(t, b, id, findingEntry{ID: newEntryID(), Time: f.Time, Body: "Read b.go.", Meta: map[string]string{"security:look": "1", "security:commit": last}})
	if c, err := b.CycleChanges(ctx, id, "", last[:9]); err != nil || c.Since != last || len(c.Files) != 1 {
		t.Errorf("since the look here: %+v, %v", c, err)
	}
	if _, err := b.CycleChanges(Elsewhere(ctx), id, "", last); err == nil {
		t.Error("another machine names a look that is only here")
	}
	if _, err := b.CycleChanges(ctx, id, "", head); err != nil {
		t.Errorf("since the board's look: %v", err)
	}
}

// The Work page's row changes with the clone's file at once, though it is
// kept, and a request from another machine never gets this machine's row.
func TestHereFindingMovesTheWorkRow(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	_, b, id, _ := secured(t)
	row := func(ctx context.Context) string {
		t.Helper()
		g, err := b.Work(ctx, "", true)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range append(g.Needs, g.Waiting...) {
			if r.Issue.ID == id {
				out, _ := json.Marshal(r)
				return string(out)
			}
		}
		t.Fatal("no row")
		return ""
	}
	far, was, stamp := Elsewhere(ctx), row(ctx), b.CodeStamp(ctx)
	if row(ctx) != was || row(far) != was {
		t.Fatal("the row moved by itself")
	}
	farStamp := b.CodeStamp(far)
	keepHere(t, b, id, anEntry("high", "x"))
	if now := row(ctx); !strings.Contains(now, "fix the high security findings") {
		t.Errorf("the row with a finding only here: %s", now)
	}
	if b.CodeStamp(ctx) == stamp || b.CodeStamp(far) != farStamp {
		t.Error("the page's stamp moves here, and there it does not")
	}
	if now := row(far); now != was {
		t.Errorf("the row another machine gets: %s", now)
	}
	if now := row(ctx); now == was {
		t.Error("this machine gets the other's row")
	}
}

// The state counts the findings that are only here, those of an issue the
// board lost too; the board's own findings and the other entries aside.
func TestStateCountsHereFindings(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	_, b, id, _ := secured(t)
	if st, err := b.State(ctx); err != nil || st.Findings != nil {
		t.Fatalf("with none: %+v, %v", st.Findings, err)
	}
	f := keepHere(t, b, id, anEntry("high", "x"))
	keepHere(t, b, id, anEntry("low", "y"))
	keepHere(t, b, id, findingEntry{ID: newEntryID(), Time: f.Time, Body: "x", Meta: map[string]string{"security:of": f.ID, "security:state": "fixed"}})
	keepHere(t, b, entryIssue, anEntry("low", "z"))
	st, err := b.State(ctx)
	if err != nil || len(st.Findings) != 2 {
		t.Fatalf("%+v, %v", st.Findings, err)
	}
	for _, h := range st.Findings {
		if want := map[string]int{id: 2, entryIssue: 1}[h.Issue]; h.Findings != want || h.Gone != (h.Issue == entryIssue) || h.Problem != "" {
			t.Errorf("%+v", h)
		}
	}
	if st, err := b.State(Elsewhere(ctx)); err != nil || st.Findings != nil {
		t.Errorf("another machine is told %+v, %v", st.Findings, err)
	}
}

// A file that does not read stops its own issue: the Work page says it on
// that row, which waits to be repaired, and the others stand. Another
// machine's page is as it was. Repaired, or its rights given back, the row
// is whole again.
func TestABrokenFileIsOneWorkRow(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	_, b, id, _ := secured(t)
	other, err := b.Issues.New(ctx, issues.NewReq{Title: "Other", Assign: []string{"status=in-review"}, Force: true})
	if err != nil {
		t.Fatal(err)
	}
	rows := func(ctx context.Context) map[string]WorkRow {
		t.Helper()
		g, err := b.Work(ctx, "", true)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]WorkRow{}
		for _, r := range append(g.Needs, g.Waiting...) {
			out[r.Issue.ID] = r
		}
		return out
	}
	was, far := rows(ctx), Elsewhere(ctx)
	keepHere(t, b, id, anEntry("high", "x"))
	path := b.hereFindings().Where(id)
	whole, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("sEcReT"), 0o600); err != nil {
		t.Fatal(err)
	}
	for range 2 { // read, then kept
		now := rows(ctx)
		if r := now[id]; !strings.Contains(r.Problem, path) || strings.Contains(r.Problem, "sEcReT") || r.Waits.What != "repair the security findings of this clone" || len(r.Actions) != 0 {
			t.Errorf("the row: %+v", r)
		}
		if r := now[other.ID]; r.Problem != "" || !reflect.DeepEqual(r.Waits, was[other.ID].Waits) {
			t.Errorf("the other row: %+v", r)
		}
	}
	if r := rows(far)[id]; r.Problem != "" || !reflect.DeepEqual(r.Waits, was[id].Waits) {
		t.Errorf("another machine's row: %+v", r)
	}
	if err := os.WriteFile(path, whole, 0o600); err != nil {
		t.Fatal(err)
	}
	if r := rows(ctx)[id]; r.Problem != "" || r.Waits.What != "fix the high security findings" {
		t.Errorf("repaired: %+v", r)
	}
}

// The id of a finding is known to all once it is published. A comment that
// has it and is not the finding itself, by its author, text or severity, or
// that a forge sent, takes nothing away: the one here stands, open, at the
// worse severity. An answer's and a look's id do not stand for a finding's.
func TestAnotherCommentTakesAFindingsID(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	_, b, _, head := secured(t)
	bob, err := b.People.New(ctx, "Bob", "bob@example.com")
	if err != nil {
		t.Fatal(err)
	}
	me := b.Issues.Me
	for name, c := range map[string]struct {
		as     kernel.ID
		forge  bool
		body   string // "": the finding's
		meta   map[string]string
		stands bool
	}{
		"itself":            {me, false, "", map[string]string{"security:severity": "high"}, false},
		"a lower severity":  {me, false, "", map[string]string{"security:severity": "low"}, true},
		"another text":      {me, false, "Nothing.", map[string]string{"security:severity": "high"}, true},
		"someone else's":    {bob.ID, false, "", map[string]string{"security:severity": "high"}, true},
		"a look":            {me, false, "", map[string]string{"security:look": "1"}, true},
		"an answer":         {me, false, "", map[string]string{"security:of": "x", "security:state": "fixed"}, true},
		"no kind":           {me, false, "", map[string]string{}, true},
		"sent by the forge": {me, true, "", map[string]string{"security:severity": "high"}, true},
	} {
		t.Run(name, func(t *testing.T) {
			is, err := b.Issues.New(ctx, issues.NewReq{Title: name, Assign: []string{"status=in-review", "risk=normal"}, Force: true})
			if err != nil {
				t.Fatal(err)
			}
			if _, _, err := b.Issues.CommentMeta(ctx, is.ID, "Read a.go.", map[string]string{"security:look": "1", "security:commit": head}); err != nil {
				t.Fatal(err)
			}
			f := keepHere(t, b, is.ID, anEntry("high", "The name goes to the shell."))
			body := c.body
			if body == "" {
				body = f.Body
			}
			meta := maps.Clone(c.meta)
			meta["security:id"] = f.ID
			op := issuesync.NewCommentMeta(string(c.as), body, meta)
			if c.forge {
				op.Origin = &kernel.Origin{Forge: "github.com/o/r", Event: "comment:1"}
			}
			if _, err := issues.Kind.Do(ctx, b.Kernel, kernel.ID(is.ID), func(kernel.Entity[issues.State]) ([]kernel.Op, error) { return []kernel.Op{op}, nil }); err != nil {
				t.Fatal(err)
			}
			th, err := b.Issues.Show(ctx, is.ID)
			if err != nil {
				t.Fatal(err)
			}
			in, err := b.Evidence(ctx, th, "", nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			i := slices.IndexFunc(in.Security.Findings, func(x cycle.Finding) bool { return x.ID == f.ID })
			if i < 0 || in.Security.Findings[i].Severity != "high" || in.Security.Findings[i].State != "open" || in.Security.Findings[i].Here != c.stands {
				t.Errorf("stands %v, the findings: %+v", c.stands, in.Security.Findings)
			}
			if n, _, err := b.FindingsOnlyHere(ctx, th); err != nil || n != map[bool]int{true: 1}[c.stands] {
				t.Errorf("%d are only here, %v", n, err)
			}
		})
	}
}

// With the whole folder unreadable, the Work page says it once and on each
// row.
func TestAnUnreadableFolderOnTheWorkPage(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	_, b, id, _ := secured(t)
	if err := os.WriteFile(filepath.Dir(b.hereFindings().Where(id)), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	g, err := b.Work(ctx, "", true)
	if err != nil || !strings.Contains(g.Problem, "no plain folder") || len(g.Needs) != 1 || g.Needs[0].Problem == "" || g.Needs[0].Done {
		t.Errorf("%+v, %v", g, err)
	}
	if g, err := b.Work(Elsewhere(ctx), "", true); err != nil || g.Problem != "" || g.Needs[0].Problem != "" {
		t.Errorf("from another machine: %+v, %v", g, err)
	}
}

// A finding that is only in this clone is on no forge that a sync writes,
// though nobody was asked, and in no git object that a push takes. What a
// comment beside it says is in both, so the test can see there.
func TestAFindingHereStaysHere(t *testing.T) {
	t.Parallel()
	const secret, plain = "zqsecretqz", "zqplainqz"
	dir, b, id, _ := secured(t)
	i := importing{t, b, id}
	if v := i.act(CycleAct{Action: "import-findings", Scan: scanOf(t, secret, hit{rule: secret, level: "error", uri: "a.go", line: 2, text: secret})}); v.KeptHere == nil || v.Import.New != 1 {
		t.Fatalf("not kept here: %+v", v.Import)
	}
	if _, _, err := b.Issues.Comment(t.Context(), id, plain); err != nil {
		t.Fatal(err)
	}
	f := fake.New("example.com/p")
	f.SetVisibility(forge.Public)
	syncRun(t, b, ForgeRun{Forges: []NamedForge{{Name: "p", Kind: "github", Project: "o/r", Forge: f}}, AllowCreate: true})
	for place, has := range map[string]string{
		"the forge":   onForge(f),
		"git objects": gitT(t, dir, "for-each-ref") + gitT(t, dir, "cat-file", "--batch-all-objects", "--unordered", "--batch"),
	} {
		if strings.Contains(has, secret) || !strings.Contains(has, plain) {
			t.Errorf("%s: the finding is there (%t), or the comment is not", place, strings.Contains(has, secret))
		}
	}
	if s := fmt.Sprint(entriesOf(t, b.hereFindings(), id)); !strings.Contains(s, secret) {
		t.Error("the clone lost it")
	}
}

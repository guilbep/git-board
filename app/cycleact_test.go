package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/guilbep/git-board/domain/cycle"
	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/fake"
	"github.com/guilbep/git-board/hermetic"
)

// cycleBoard is a repository on dev with an origin (a bare repository),
// the cycle on, statuses through review and one validation, and a person
// writing, with origin's PRs on a fake forge.
func cycleBoard(t *testing.T) (dir string, b *Board, f *fake.Forge) {
	t.Helper()
	return cycleBoardWith(t, "")
}

// cycleBoardWith is cycleBoard with more in its .git-board.toml. The
// repository is made once for a file, and copied.
func cycleBoardWith(t *testing.T, more string) (dir string, b *Board, f *fake.Forge) {
	t.Helper()
	root := t.TempDir()
	fixtures.To(t, "cycle"+more, root, func(root string) { newCycleBoard(t, root, more) })
	return openCycleBoard(t, root)
}

// fixtures are the package's repositories made once.
var fixtures hermetic.Copies

// newCycleBoard makes in root the repository, its origin and the person
// who writes, with no board left open.
func newCycleBoard(t *testing.T, root, more string) {
	t.Helper()
	dir, origin := filepath.Join(root, "work"), filepath.Join(root, "origin.git")
	gitT(t, root, "init", "-q", "--template=", "-b", "dev", dir)
	gitT(t, root, "init", "-q", "--template=", "--bare", origin)
	gitT(t, dir, "remote", "add", "origin", origin)
	toml := `[fields.status]
single = true
options = ["backlog", "ready", "in-progress", "in-review", "qa", "validated"]

[branches]
base = "dev"

[experimental]
features = ["cycle"]
` + more
	if err := os.WriteFile(filepath.Join(dir, ".git-board.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	gitT(t, dir, "add", ".")
	gitT(t, dir, "commit", "-q", "-m", "start")
	gitT(t, dir, "push", "-q", "origin", "dev")
	b, err := Open(t.Context(), dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.People.New(t.Context(), "dev", "dev@example.com"); err != nil {
		t.Fatal(err)
	}
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
}

// openCycleBoard opens a copy of newCycleBoard's, its person writing.
func openCycleBoard(t *testing.T, root string) (dir string, b *Board, f *fake.Forge) {
	t.Helper()
	dir = filepath.Join(root, "work")
	b, err := Open(t.Context(), dir, Options{Who: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { b.Close() })
	f = fake.New("github.com/o/r")
	b.PRs = NewPullCache()
	b.PRs.Open = func(context.Context, *Board) (forge.Puller, error) { return f, nil }
	return dir, b, f
}

// An issue walks the cycle through route 50's actions: the risk, the
// start, its branch's PR opened and edited on the forge, ready for
// review behind the gate, a review, the merge, Verify's check, run and
// sign-off, which closes it. Each refusal says whose turn it is.
func TestCycleActs(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	dir, b, f := cycleBoard(t)
	is, err := b.Issues.New(ctx, issues.NewReq{Title: "Save works", Body: "Saving.\n\n## Done when\n- [ ] it saves\n", Assign: []string{"status=ready"}})
	if err != nil {
		t.Fatal(err)
	}
	id := is.ID
	act := func(a CycleAct) CycleView {
		t.Helper()
		a.Name = id
		v, err := b.Act(ctx, a)
		if err != nil {
			t.Fatalf("%s: %v", a.Action, err)
		}
		return v
	}
	refused := func(a CycleAct, code string) {
		t.Helper()
		a.Name = id
		_, err := b.Act(ctx, a)
		var e *Error
		if !errors.As(err, &e) || Code(err) != code {
			t.Fatalf("%s: %v (%s), want %s", a.Action, err, Code(err), code)
		}
	}

	v, err := b.Cycle(ctx, id, "")
	if err != nil || v.Step != 2 || !slices.Equal(v.Actions, []string{"set-risk"}) || v.ID != id || v.Version == "" {
		t.Fatalf("at Risk: %+v, %v", v, err)
	}
	refused(CycleAct{Action: "set-risk", Risk: "huge"}, "invalid")
	refused(CycleAct{Action: "approve-plan"}, "invalid")
	refused(CycleAct{Action: "nope"}, "not-found")
	refused(CycleAct{Action: "verify", Output: "ok"}, "invalid")
	// normal risk and no plan file: the approval is not offered, and a
	// direct call is refused (6d149512)
	v = act(CycleAct{Action: "set-risk", Risk: "normal"})
	if v.Step != 3 || len(v.Actions) != 0 || v.Waits.What != "write the plan" {
		t.Fatalf("no plan: %+v", v.Cycle)
	}
	refused(CycleAct{Action: "approve-plan"}, "invalid")
	v = act(CycleAct{Action: "set-risk", Risk: "low"})
	if v.Step != 3 || v.Risk != "low" || !slices.Equal(v.Actions, []string{"start"}) {
		t.Fatalf("low risk: %+v", v.Cycle)
	}
	v = act(CycleAct{Action: "start"})
	if v.Step != 4 || v.Evidence.Status != "in-progress" {
		t.Fatalf("started: %+v", v.Cycle)
	}
	refused(CycleAct{Action: "ready-for-review"}, "forbidden")

	// a branch on origin, with its test: Code, and its PR on the forge
	branch := "feat/" + id[:7] + "-save"
	gitT(t, dir, "switch", "-q", "-c", branch)
	commitFile(t, dir, "save_test.go", "package save\n")
	head := commitFile(t, dir, "save.go", "package save\n")
	gitT(t, dir, "push", "-q", "origin", branch)
	gitT(t, dir, "fetch", "-q", "origin")
	gitT(t, dir, "switch", "-q", "dev")
	refused(CycleAct{Action: "open-pull", Branch: "elsewhere"}, "invalid")
	v = act(CycleAct{Action: "open-pull", Branch: branch})
	if v.Step != 5 || v.Evidence.PR == nil || v.Evidence.PR.Number != 1 || v.Evidence.PR.Title != "Save works" || v.Evidence.PR.Body != "Refs: "+id[:7] {
		t.Fatalf("opened: %+v, PR %+v", v.Cycle, v.Evidence.PR)
	}
	f.SetPR(1, func(p *forge.PR) { p.Head, p.Mergeable, p.MergeState = head, "MERGEABLE", "CLEAN" })
	v = act(CycleAct{Action: "edit-pull", Number: 1, Title: "Save, at last", Body: "Refs: it"})
	if v.Evidence.PR.Title != "Save, at last" {
		t.Fatalf("edited: %+v", v.Evidence.PR)
	}
	reads := f.PRReads()
	if _, err := b.Cycle(ctx, id, ""); err != nil || f.PRReads() != reads {
		t.Fatalf("a read within PullsEvery asks the forge again: %d reads, then %d (%v)", reads, f.PRReads(), err)
	}
	if v = act(CycleAct{Action: "refresh"}); f.PRReads() == reads || v.Evidence.PR.Head != head || !v.Evidence.PR.CanMerge {
		t.Fatalf("refresh: %d reads, PR %+v", f.PRReads(), v.Evidence.PR)
	}

	v = act(CycleAct{Action: "ready-for-review"})
	if v.Step != 6 || v.Evidence.Status != "in-review" || !slices.Equal(v.Actions, []string{"review"}) {
		t.Fatalf("in review: %+v", v.Cycle)
	}
	refused(CycleAct{Action: "review", State: "APPROVE"}, "invalid")
	act(CycleAct{Action: "review", State: "APPROVE", Body: "Reads well: the save is one call."})
	act(CycleAct{Action: "review", Path: "save.go", Line: 1, Side: "new", Body: "A doc comment?"})
	th, err := b.Issues.Show(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	var approval, comment *issues.Event
	for i, e := range th.Events {
		switch {
		case e.Meta["review:state"] == "APPROVE":
			approval = &th.Events[i]
		case e.Meta["review:path"] == "save.go":
			comment = &th.Events[i]
		}
	}
	if approval == nil || approval.Meta["review:commit"] != head || approval.Meta["review:pr"] != "github.com/o/r#1" || comment == nil {
		t.Fatalf("the review's comments: %+v, %+v", approval, comment)
	}
	act(CycleAct{Action: "review", ReplyTo: comment.ID, Body: "Added."})
	act(CycleAct{Action: "resolve", Comment: comment.ID, Resolved: true})
	if meta, _ := b.Issues.CommentMetaOf(ctx, id, "x"); meta != nil {
		t.Fatalf("no such comment: %v", meta)
	}

	refused(CycleAct{Action: "merge", Number: 1}, "invalid")
	v = act(CycleAct{Action: "merge", Number: 1, SHA: head})
	if v.Evidence.PR.State != "MERGED" || !slices.Equal(v.Actions, []string{"to-validation"}) {
		t.Fatalf("merged: %+v, %+v", v.Cycle, v.Evidence.PR)
	}
	v = act(CycleAct{Action: "to-validation"})
	if v.Step != 7 || !slices.Equal(v.Actions, []string{"verify", "check", "signoff"}) {
		t.Fatalf("at Verify: %+v", v.Cycle)
	}
	zero := 0
	// a criterion not checked: no sign-off without a reason (6d149512)
	act(CycleAct{Action: "verify", Output: "ok"})
	refused(CycleAct{Action: "signoff"}, "invalid")
	act(CycleAct{Action: "check", Index: &zero})
	if th, _ = b.Issues.Show(ctx, id); !strings.Contains(th.Events[0].Body, "- [x] it saves") {
		t.Fatalf("the criterion isn't ticked: %q", th.Events[0].Body)
	}
	act(CycleAct{Action: "verify", Output: "ok\n```\n"})
	v = act(CycleAct{Action: "signoff"})
	if !v.Done || v.Evidence.Status != "validated" || !v.Evidence.Closed {
		t.Fatalf("signed off: %+v", v.Cycle)
	}
}

// The Intent step's actions: accepted without criteria, and the spec
// role's verdict, on the description's version, moving it to ready.
func TestCycleIntent(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	_, b, _ := cycleBoard(t)
	bare, err := b.Issues.New(ctx, issues.NewReq{Title: "Old one", Assign: []string{"status=backlog"}})
	if err != nil {
		t.Fatal(err)
	}
	v, err := b.Act(ctx, CycleAct{Name: bare.ID, Action: "no-criteria"})
	if err != nil || !v.Evidence.NoCriteria {
		t.Fatalf("no-criteria: %+v, %v", v.Cycle, err)
	}
	v, err = b.Act(ctx, CycleAct{Name: bare.ID, Action: "move-ready"})
	if err != nil || v.Evidence.Status != "ready" {
		t.Fatalf("move-ready: %+v, %v", v.Cycle, err)
	}

	// the description's author doesn't approve it
	is, err := b.Issues.New(ctx, issues.NewReq{Title: "Spec", Body: "## Done when\n- one\n", Assign: []string{"status=backlog"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.Act(ctx, CycleAct{Name: is.ID, Action: "spec-verdict", Verdict: "approve", On: "body@v1"}); Code(err) != "forbidden" {
		t.Fatalf("the author's own verdict: %v", err)
	}
	if _, err := b.Act(ctx, CycleAct{Name: is.ID, Action: "spec-verdict", Verdict: "approve", On: "body@v2"}); Code(err) != "changed" {
		t.Fatalf("a verdict on another version: %v", err)
	}
	if v, err = b.Act(ctx, CycleAct{Name: is.ID, Action: "spec-verdict", Verdict: "request-changes", On: "body@v1", Body: "Say which save."}); err == nil || Code(err) != "forbidden" {
		t.Fatalf("request-changes by the author: %+v, %v", v.Cycle, err)
	}
}

// A direct approve-plan the step doesn't offer is refused: a low-risk
// issue at ready waits for its assignee to start, and the approval moves
// the status as the start does.
func TestApprovePlanNotOffered(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	dir, b, _ := cycleBoard(t)
	is, err := b.Issues.New(ctx, issues.NewReq{Title: "Low", Body: "## Done when\n- one\n", Assign: []string{"status=ready", "risk=low", "assignee=alice"}, Force: true})
	if err != nil {
		t.Fatal(err)
	}
	commitFile(t, dir, "docs/src/implementation-plans/low.md", "---\nissue: "+is.ID[:7]+"\nstatus: draft\n---\n# Plan\n")
	gitT(t, dir, "push", "-q", "origin", "dev")
	v, err := b.Cycle(ctx, is.ID, "bob")
	if err != nil || v.Step != 3 || v.Evidence.Plan == nil || len(v.Actions) != 0 {
		t.Fatalf("waits for alice: %+v, plan %v, %v", v.Cycle, v.Evidence.Plan, err)
	}
	if _, err := b.Act(ctx, CycleAct{Name: is.ID, Me: "bob", Action: "start"}); err == nil || Code(err) != "forbidden" {
		t.Fatalf("start by bob: %v", err)
	}
	if v, err = b.Act(ctx, CycleAct{Name: is.ID, Me: "bob", Action: "approve-plan"}); err == nil || Code(err) != "forbidden" {
		t.Fatalf("approve-plan by bob: status %q, %v", v.Evidence.Status, err)
	}
}

// Off, every action refuses as experimental.
func TestCycleActOff(t *testing.T) {
	t.Parallel()
	_, b := co2Board(t)
	if _, err := b.Act(t.Context(), CycleAct{Name: "x", Action: "start"}); !errors.Is(err, ErrCycleOff) {
		t.Fatalf("off: %v", err)
	}
}

// The issue's read lists its branch's commits with the lines each adds
// and removes, from one git log (8fc4c81e).
func TestCycleCommits(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	dir, b, _ := cycleBoard(t)
	is, err := b.Issues.New(ctx, issues.NewReq{Title: "Lines", Body: "## Done when\n- one\n", Assign: []string{"status=in-progress"}, Force: true})
	if err != nil {
		t.Fatal(err)
	}
	commitFile(t, dir, "a.txt", "one\ntwo\n")
	gitT(t, dir, "push", "-q", "origin", "dev")
	branch := "feat/" + is.ID[:7] + "-lines"
	gitT(t, dir, "switch", "-q", "-c", branch)
	head := commitFile(t, dir, "a.txt", "one\nthree\nfour\n")
	gitT(t, dir, "switch", "-q", "dev")
	v, err := b.Cycle(ctx, is.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	want := []cycle.Commit{{SHA: head, Subject: "add a.txt", Added: 2, Removed: 1}}
	if !slices.Equal(v.Evidence.Commits, want) {
		t.Errorf("commits %+v, want %+v", v.Evidence.Commits, want)
	}
	// Open a pull request needs the branch on origin: the page says so
	if v.Evidence.Branch != branch || v.Pushed {
		t.Errorf("a local branch: branch %q, pushed %v", v.Evidence.Branch, v.Pushed)
	}
	gitT(t, dir, "push", "-q", "origin", branch)
	gitT(t, dir, "fetch", "-q", "origin")
	if v, err = b.Cycle(ctx, is.ID, ""); err != nil || !v.Pushed {
		t.Errorf("pushed: %v, %v", v.Pushed, err)
	}
}

// The plan sent back with a comment (dc39549): by who may approve it, the
// status and the step stay, the Plan record reads the last return, and an
// approval after it works as before.
func TestReturnPlan(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	dir, b, _ := cycleBoardWith(t, "\n[roles]\nlead = \"bob\"\n\n[cycle]\nplan = \"lead\"\n")
	is, err := b.Issues.New(ctx, issues.NewReq{Title: "Sent back", Body: "## Done when\n- one\n", Assign: []string{"status=ready", "risk=normal"}, Force: true})
	if err != nil {
		t.Fatal(err)
	}
	gitT(t, dir, "switch", "-q", "-c", "feat/"+is.ID[:7]+"-back")
	head := commitFile(t, dir, "docs/src/implementation-plans/back.md", "---\nissue: "+is.ID[:7]+"\nstatus: draft\n---\n# Plan\n")
	gitT(t, dir, "switch", "-q", "dev")
	if _, err := b.Act(ctx, CycleAct{Name: is.ID, Me: "carol", Action: "return-plan", Body: "Change line 2"}); Code(err) != "forbidden" {
		t.Fatalf("return-plan by carol: %v", err)
	}
	if _, err := b.Act(ctx, CycleAct{Name: is.ID, Me: "bob", Action: "return-plan", Body: "  "}); Code(err) != "invalid" {
		t.Fatalf("return-plan with no comment: %v", err)
	}
	v, err := b.Act(ctx, CycleAct{Name: is.ID, Me: "bob", Action: "return-plan", Body: "Change line 2"})
	if err != nil {
		t.Fatal(err)
	}
	r := v.Evidence.PlanReturn
	if v.Step != 3 || v.Evidence.Status != "ready" || r == nil || r.By != "bob" || r.Body != "Change line 2" || r.Commit != head {
		t.Fatalf("sent back: step %d status %q return %+v", v.Step, v.Evidence.Status, r)
	}
	if v, err = b.Act(ctx, CycleAct{Name: is.ID, Me: "bob", Action: "approve-plan"}); err != nil || v.Step != 4 || v.Evidence.PlanApproval == nil {
		t.Fatalf("approved after: step %d, %+v, %v", v.Step, v.Evidence.PlanApproval, err)
	}
}

// A role that a team has: any one of its people decides, and nobody else,
// a person with the team's name as a login included.
func TestTeamDecides(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	dir, b, _ := cycleBoardWith(t, "\n[teams]\nleads = [\"bob\", \"dan\"]\n\n[roles]\nlead = \"leads\"\n\n[cycle]\nplan = \"lead\"\nspec = \"lead\"\n")
	is, err := b.Issues.New(ctx, issues.NewReq{Title: "For a team", Body: "## Done when\n- one\n", Assign: []string{"status=ready", "risk=normal"}, Force: true})
	if err != nil {
		t.Fatal(err)
	}
	gitT(t, dir, "switch", "-q", "-c", "feat/"+is.ID[:7]+"-team")
	commitFile(t, dir, "docs/src/implementation-plans/team.md", "---\nissue: "+is.ID[:7]+"\nstatus: draft\n---\n# Plan\n")
	gitT(t, dir, "switch", "-q", "dev")
	for me, mine := range map[string]bool{"bob": true, "DAN": true, "carol": false, "leads": false} {
		v, err := b.Cycle(ctx, is.ID, me)
		if err != nil {
			t.Fatal(err)
		}
		if v.Mine != mine || v.Waits.Login != "leads" || len(v.Waits.Team) != 2 {
			t.Errorf("as %s: mine %v, waits %+v", me, v.Mine, v.Waits)
		}
	}
	if _, err := b.Act(ctx, CycleAct{Name: is.ID, Me: "carol", Action: "approve-plan"}); Code(err) != "forbidden" || !strings.Contains(err.Error(), "leads (bob, dan)") {
		t.Fatalf("approved by carol: %v", err)
	}
	if v, err := b.Act(ctx, CycleAct{Name: is.ID, Me: "dan", Action: "approve-plan"}); err != nil || v.Step != 4 || v.Evidence.PlanApproval == nil || v.Evidence.PlanApproval.By != "dan" {
		t.Fatalf("approved by dan: %+v, %v", v, err)
	}
	if got, err := b.Issues.List(ctx, issues.ListReq{Filter: "lead:bob"}); err != nil || len(got) != 1 {
		t.Errorf("the issues of bob as lead: %d, %v", len(got), err)
	}
}

// A structural plan in a project of one person is approved in the panel,
// and says that nobody else reviewed it; with two people, the forge's
// approval stays the gate (dc39549).
func TestStructuralPlanSolo(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	dir, b, _ := cycleBoard(t)
	is, err := b.Issues.New(ctx, issues.NewReq{Title: "Structural", Body: "## Done when\n- one\n", Assign: []string{"status=ready", "risk=structural"}, Force: true})
	if err != nil {
		t.Fatal(err)
	}
	commitFile(t, dir, "docs/src/implementation-plans/s.md", "---\nissue: "+is.ID[:7]+"\nstatus: draft\n---\n# Plan\n")
	gitT(t, dir, "push", "-q", "origin", "dev")
	v, err := b.Cycle(ctx, is.ID, "")
	if err != nil || !v.Evidence.Solo || v.Waits.What != "approve the plan" || !slices.Equal(v.Actions, []string{"approve-plan"}) {
		t.Fatalf("one person: %+v, %v", v.Cycle, err)
	}
	v, err = b.Act(ctx, CycleAct{Name: is.ID, Action: "approve-plan"})
	if err != nil || v.Evidence.PlanApproval == nil || !v.Evidence.PlanApproval.Solo || v.Step != 4 {
		t.Fatalf("approved alone: %+v, %v", v.Evidence.PlanApproval, err)
	}
	th, err := b.Issues.Show(ctx, is.ID)
	if err != nil || !slices.ContainsFunc(th.Events, func(e issues.Event) bool {
		return e.Body == "Plan approved. Nobody else reviewed it: the project has one person." && e.Meta["plan:solo"] == "1"
	}) {
		t.Errorf("the comment: %v", err)
	}

	// a second person: the forge's approval again
	if _, err := b.People.New(ctx, "Ann", "ann@example.com"); err != nil {
		t.Fatal(err)
	}
	two, err := b.Issues.New(ctx, issues.NewReq{Title: "Structural two", Body: "## Done when\n- one\n", Assign: []string{"status=ready", "risk=structural"}, Force: true})
	if err != nil {
		t.Fatal(err)
	}
	commitFile(t, dir, "docs/src/implementation-plans/t.md", "---\nissue: "+two.ID[:7]+"\nstatus: draft\n---\n# Plan\n")
	gitT(t, dir, "push", "-q", "origin", "dev")
	if v, err = b.Cycle(ctx, two.ID, ""); err != nil || v.Evidence.Solo || v.Waits.What != "approve the plan’s gate on GitHub" || len(v.Actions) != 0 {
		t.Fatalf("two people: %+v, %v", v.Cycle, err)
	}
	if _, err := b.Act(ctx, CycleAct{Name: two.ID, Action: "approve-plan"}); Code(err) != "invalid" || !strings.Contains(err.Error(), "on the forge") {
		t.Fatalf("approve-plan with two people: %v", err)
	}
}

// Verify's way back: who may sign off sends the issue back with a
// comment, and the status is the first in-progress again. Nobody else
// may, nor from another step, nor without saying what is missing.
func TestSendBack(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	_, b, _ := cycleBoardWith(t, "\n[roles]\npm = \"bob\"\n\n[cycle.signoffs]\nqa = \"pm\"\n")
	is, err := b.Issues.New(ctx, issues.NewReq{Title: "Not done", Body: "## Done when\n- one\n", Assign: []string{"status=in-progress", "risk=low"}, Force: true})
	if err != nil {
		t.Fatal(err)
	}
	back := CycleAct{Name: is.ID, Me: "bob", Action: "send-back", Body: "The file is empty."}
	if _, err := b.Act(ctx, back); Code(err) != "invalid" {
		t.Fatalf("not at Verify: %v", err)
	}
	if _, err := b.Issues.Set(issues.Ungated(ctx), issues.SetReq{Name: is.ID, Assign: []string{"status=qa"}}); err != nil {
		t.Fatal(err)
	}
	other, empty := back, back
	other.Me, empty.Body = "carol", "  "
	if _, err := b.Act(ctx, other); Code(err) != "forbidden" {
		t.Fatalf("by carol: %v", err)
	}
	if _, err := b.Act(ctx, empty); Code(err) != "invalid" {
		t.Fatalf("with no comment: %v", err)
	}
	v, err := b.Act(ctx, back)
	if err != nil || v.Evidence.Status != "in-progress" || v.Step != 4 || v.Done {
		t.Fatalf("sent back: step %d status %q, %v", v.Step, v.Evidence.Status, err)
	}
	th, err := b.Issues.Show(ctx, is.ID)
	if err != nil || !slices.ContainsFunc(th.Events, func(e issues.Event) bool {
		return e.Body == "Sent back to in-progress\n\nThe file is empty." && e.Meta["verify:return"] == "qa"
	}) {
		t.Errorf("the comment: %v", err)
	}
}

// A send back starts Verify again: the checks and the run from before
// open no sign-off, with new work or with none, and the boxes are empty.
func TestSendBackStartsVerifyAgain(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	_, b, _ := cycleBoard(t)
	is, err := b.Issues.New(ctx, issues.NewReq{Title: "Not done", Body: "## Done when\n- [ ] one\n", Assign: []string{"status=in-progress", "risk=low"}, Force: true})
	if err != nil {
		t.Fatal(err)
	}
	toQA := func() {
		t.Helper()
		if _, err := b.Issues.Set(issues.Ungated(ctx), issues.SetReq{Name: is.ID, Assign: []string{"status=qa"}}); err != nil {
			t.Fatal(err)
		}
	}
	act := func(a CycleAct) (CycleView, error) { a.Name = is.ID; return b.Act(ctx, a) }
	zero := 0
	check, run := CycleAct{Action: "check", Index: &zero}, CycleAct{Action: "verify", Output: "ok"}
	toQA()
	for _, a := range []CycleAct{check, run, {Action: "send-back", Body: "The file is empty."}} {
		if _, err := act(a); err != nil {
			t.Fatalf("%s: %v", a.Action, err)
		}
	}
	th, err := b.Issues.Show(ctx, is.ID)
	if err != nil || !strings.Contains(th.Events[0].Body, "- [ ] one") || BodyVersion(th) != 1 {
		t.Fatalf("the box: %q, version %d, %v", th.Events[0].Body, BodyVersion(th), err)
	}
	toQA()
	if _, err := act(CycleAct{Action: "signoff"}); Code(err) != "invalid" {
		t.Fatalf("signed off on the run from before: %v", err)
	}
	if _, err := act(run); err != nil {
		t.Fatal(err)
	}
	if _, err := act(CycleAct{Action: "signoff"}); Code(err) != "invalid" {
		t.Fatalf("signed off on the check from before: %v", err)
	}
	if _, err := act(check); err != nil {
		t.Fatal(err)
	}
	if v, err := act(CycleAct{Action: "signoff"}); err != nil || !v.Done {
		t.Fatalf("checked again: done %v, %v", v.Done, err)
	}
}

// An action names the agent that did it for the person: kept in its
// comment and read back as evidence. The agent that wrote the plan does
// not approve it; another one does, and the plan was then reviewed.
func TestAgentActs(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	dir, b, _ := cycleBoard(t)
	is, err := b.Issues.New(ctx, issues.NewReq{Title: "Agents", Body: "## Done when\n- one\n", Assign: []string{"status=ready", "risk=structural"}, Force: true})
	if err != nil {
		t.Fatal(err)
	}
	path := "docs/src/implementation-plans/s.md"
	if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(path)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, path), []byte("---\nissue: "+is.ID[:7]+"\nstatus: draft\n---\n# Plan\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitT(t, dir, "switch", "-q", "-c", "feat/"+is.ID[:7]+"-agents")
	gitT(t, dir, "add", ".")
	gitT(t, dir, "commit", "-q", "-m", "The plan\n\nAgent: planner (m1)")
	act := func(a CycleAct) (CycleView, error) { a.Name = is.ID; return b.Act(ctx, a) }
	if _, err := act(CycleAct{Action: "approve-plan", Agent: "Not a role"}); Code(err) != "invalid" {
		t.Fatalf("a role with spaces: %v", err)
	}
	if _, err := act(CycleAct{Action: "approve-plan", Agent: "planner", Model: "m1"}); Code(err) != "forbidden" {
		t.Fatalf("its own plan: %v", err)
	}
	v, err := act(CycleAct{Action: "approve-plan", Agent: "reviewer", Model: "m2"})
	if err != nil {
		t.Fatal(err)
	}
	p := v.Evidence.PlanApproval
	if p == nil || p.Solo || p.Agent == nil || *p.Agent != (cycle.Agent{Role: "reviewer", Model: "m2"}) || p.By != "dev" {
		t.Fatalf("approved by another agent: %+v", p)
	}
	if c := v.Evidence.Commits; len(c) != 1 || c[0].Agent == nil || c[0].Agent.Role != "planner" {
		t.Errorf("the commit's agent: %+v", c)
	}
	if _, err = act(CycleAct{Action: "review", State: "APPROVE", Body: "Read it.", Agent: "reviewer", Model: "m2"}); err != nil {
		t.Fatal(err)
	}
	th, err := b.Issues.Show(ctx, is.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(th.Events, func(e issues.Event) bool {
		return e.Meta["review:state"] == "APPROVE" && e.Meta["agent:role"] == "reviewer" && e.Meta["agent:model"] == "m2"
	}) {
		t.Error("the review's comment does not name its agent")
	}
}

// A sign-off is a person's, a reason given or not, unless the project
// lets an agent sign off the risk class.
func TestAgentSignoff(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	_, b, _ := cycleBoardWith(t, "\n[cycle]\nagent-signoff = [\"low\"]\n")
	for risk, want := range map[string]string{"low": "", "normal": "forbidden", "": "forbidden"} {
		assign := []string{"status=qa"}
		if risk != "" {
			assign = append(assign, "risk="+risk)
		}
		is, err := b.Issues.New(ctx, issues.NewReq{Title: "Sign off " + risk, Assign: assign, Force: true})
		if err != nil {
			t.Fatal(err)
		}
		// a merge is held the same way, before the forge is asked
		if _, err := b.Act(ctx, CycleAct{Name: is.ID, Action: "merge", Number: 1, SHA: "x", Agent: "qa"}); (Code(err) == "forbidden") != (want != "") {
			t.Errorf("merge, risk %q: %v", risk, err)
		}
		v, err := b.Act(ctx, CycleAct{Name: is.ID, Action: "signoff", Why: "looked at it", Agent: "qa"})
		if want != "" {
			if Code(err) != want {
				t.Errorf("risk %q: %v, want %s", risk, err, want)
			}
			continue
		}
		if err != nil || !v.Done || v.Evidence.Signoffs[0].Agent == nil {
			t.Errorf("risk %q: done %v, %v", risk, v.Done, err)
		}
	}
}

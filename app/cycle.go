package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/guilbep/git-board/domain/cycle"
	"github.com/guilbep/git-board/domain/cycle/work"
	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/domain/releases/proof"
	"github.com/guilbep/git-board/tools/ship"
)

// The development cycle's reads (experimental): an issue's step from its
// evidence, and the Work page's rows, every open issue's.

// ErrCycleOff is the cycle asked for on a board where it is off.
var ErrCycleOff = &Error{Class: Off, Err: errors.New(`the development cycle is experimental, and off on this board: [experimental] features = ["cycle"] in .git-board.toml turns it on`)}

// ErrNoLogin is a viewer without a login: no role and no field can name
// them.
var ErrNoLogin = &Error{Class: NoMe, Code: "no-login", Err: errors.New("your person has neither a name nor a forge login, so no role and no field can name you: give them a name, or pass --me")}

// IssueCycle is an issue's step; WorkGroups the Work page's rows.
type (
	IssueCycle = CycleView
	WorkGroups = work.Groups
)

// CycleOn says the cycle is on: [experimental] features has "cycle".
func (b *Board) CycleOn() bool { return b.Config.On("cycle") }

// viewer is who reads the cycle: me's login, else the person who writes.
func (b *Board) viewer(ctx context.Context, me string) (issues.InboxMe, error) {
	if me != "" && b.Issues.Me == "" { // to look asks for no person on the board
		return issues.InboxMe{Login: me}, nil
	}
	m, err := b.Issues.InboxMe(ctx, me)
	if err == nil && m.Login == "" {
		err = ErrNoLogin
	}
	return m, err
}

// CycleView is an issue's step with what the page shows beside its
// evidence: when its PR was last read from the forge, and the release
// environments its merged work runs in.
type CycleView struct {
	cycle.Cycle
	ID           string     `json:"id"`           // the issue's whole id
	Version      string     `json:"version"`      // the issue's version: an action's If-Match
	BodyVersion  int        `json:"body_version"` // the description's: spec-verdict's on
	PRCheckedAt  time.Time  `json:"pr_checked_at,omitzero"`
	Environments []IssueEnv `json:"environments"`
	// Pushed says origin has the evidence branch: Open a pull request
	// needs it.
	Pushed bool `json:"pushed"`
	// Behind counts the base's commits the evidence branch lacks: Update
	// the branch merges them in.
	Behind int `json:"behind,omitempty"`
	// Ahead counts the evidence branch's commits here that origin lacks:
	// Push the branch sends them.
	Ahead int `json:"ahead,omitempty"`
	// Proof is the base's checks' verdicts at the head, at steps 5 and 6
	// when the base declares checks: what Run the checks runs.
	// At Verify, once the pull request merged, they are the verdicts at
	// the merged commit: what the sign-off asks for. ProofAt is the commit.
	Proof   *proof.GateResult `json:"proof,omitempty"`
	ProofAt string            `json:"proof_at,omitempty"`
	// Suites are the base's [cycle.tests.*] verdicts at the head, beside
	// the checks: they never gate.
	Suites []SuiteStatus `json:"suites,omitempty"`
	// Red is the checks and suites at the commit that added the issue's
	// tests, for a kind whose test must fail before the fix, at steps 4 to 6.
	Red *RedRun `json:"red,omitempty"`
	// Branches are the issue's, as its head shows them: here, so that the
	// page asks once.
	Branches *IssueBranches `json:"branches,omitempty"`
	// NoChecks says why nothing can be proven at Code and Review: "none"
	// (no check declared) or "not-on-base" (declared here, and not on the
	// base yet). "" with a check there.
	NoChecks string `json:"no_checks,omitempty"`
	// Threads are the review's line comments, each where its line is now.
	Threads []CycleThread `json:"threads,omitempty"`
	// Reviews are each reviewer's last verdict on the whole change.
	Reviews []CycleReview `json:"reviews,omitempty"`
	// KeptHere is where the action just done kept what it recorded, and
	// why; none when it went to the board.
	KeptHere *KeptHere `json:"kept_here,omitempty"`
	// Place is the private place where the project's machines share their
	// findings; none without one, or for another machine.
	Place *FindingsPlace `json:"findings_place,omitempty"`
	// Import is what the import just done did.
	Import *Imported `json:"import,omitempty"`
	// Publish is what can be published of the findings that are only in
	// this clone, as a person reads it before: each finding, and all of the
	// issue's when that is more.
	Publish []Publishing `json:"publish,omitempty"`
}

// SuiteStatus is a suite's verdict at the head; CI marks a where = "ci"
// suite: listed, never run here.
type SuiteStatus struct {
	proof.CheckStatus
	CI bool `json:"ci,omitempty"`
}

// RedRun is what a bug's tests said before its fix: every check and suite
// that runs here, at the commit that added the first test.
type RedRun struct {
	Commit string        `json:"commit"`
	Checks []SuiteStatus `json:"checks"`
}

// IssueEnv is a release environment ([release] environments), the
// version it runs, and whether it runs this issue's merged work.
type IssueEnv struct {
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
	In      bool   `json:"in"`
}

// Cycle is the issue's step, as the viewer (me, "" for the person who
// writes) sees it, with its evidence: its PRs from the server's cache
// (b.PRs), each asked again of the forge once stale, and the
// environments.
func (b *Board) Cycle(ctx context.Context, name, me string) (CycleView, error) {
	return b.cycleRead(ctx, name, me, false)
}

type renderKey struct{}

// WithRender is ctx with what a cycle's read renders its plan's Markdown
// with (Plan.HTML): a renderer that cleans it, as a thread's texts are
// (surface/http/markdown.go), since a plan comes from any branch and a
// page shows it as HTML. Without one, the plan's HTML stays "".
func WithRender(ctx context.Context, render func(markdown string) string) context.Context {
	return context.WithValue(ctx, renderKey{}, render)
}

func renderOf(ctx context.Context) func(string) string {
	r, _ := ctx.Value(renderKey{}).(func(string) string)
	return r
}

// cycleRead is Cycle; force asks the forge for each PR now.
func (b *Board) cycleRead(ctx context.Context, name, me string, force bool) (CycleView, error) {
	if !b.CycleOn() {
		return CycleView{}, ErrCycleOff
	}
	th, err := b.Issues.Show(ctx, name)
	if err != nil {
		return CycleView{}, err
	}
	m, err := b.viewer(ctx, me)
	if err != nil {
		return CycleView{}, err
	}
	var pulls cycle.Pulls
	if b.PRs != nil {
		pulls = refreshing{ctx, b, b.PRs, force}
	}
	in, err := b.Evidence(ctx, th, m.Login, pulls, renderOf(ctx))
	if err != nil {
		return CycleView{}, err
	}
	// step 5's commits, on this read alone: the Work page's rows skip them
	if i := slices.IndexFunc(in.Lanes, func(l cycle.Lane) bool { return l.Branch == in.Branch }); i >= 0 && in.Base != "" {
		from := in.Base
		if fork, err := b.forkOf(ctx, in); err == nil && fork != "" { // after the merge too
			from = fork
		}
		if out, err := b.Code().CommitLog(ctx, from, in.Lanes[i].Ref); err == nil {
			in.Commits = cycle.Commits(string(out))
		}
	}
	v := CycleView{Cycle: cycle.Compute(in), ID: string(th.ID), Version: string(th.Version), BodyVersion: BodyVersion(th), PRCheckedAt: in.PRAt}
	if l, err := b.branchesOf(ctx, th); err == nil {
		v.Branches = &l
	}
	b.placeFindings(ctx, v.Evidence)
	if err := b.sharedFindings(ctx, &v); err != nil {
		return CycleView{}, err
	}
	if err := b.waitingFindings(ctx, th, v.Evidence); err != nil {
		return CycleView{}, err
	}
	if v.Publish, err = b.publishable(ctx, th, v.Evidence); err != nil {
		return CycleView{}, err
	}
	v.Threads, v.Reviews = b.cycleThreads(ctx, th, in.Head), cycleReviews(th, in.Commits)
	if i := slices.IndexFunc(in.Lanes, func(l cycle.Lane) bool { return l.Branch == in.Branch }); i >= 0 {
		if !in.Lanes[i].Done { // merged work is not updated
			v.Behind = in.Lanes[i].Behind
		}
		// one git call: origin has the branch (Pushed), and the commits here it lacks
		if out, err := gitRunIn(ctx, b.Dir, "", "rev-list", "--left-right", "--count", "refs/remotes/"+NumbersRemote+"/"+in.Branch+"..."+in.Lanes[i].Ref); err == nil {
			var theirs int
			_, _ = fmt.Sscan(out, &theirs, &v.Ahead)
			v.Pushed = true
		}
	}
	// steps 5 and 6: a status moved by hand skips ready for review's gate,
	// so the step says when the base's checks are not proven at the head
	if v.Step >= 4 && v.Step <= 6 && !v.Done {
		if rules, err := AtBase(ctx, b.Dir, cmp.Or(in.Base, b.BaseRef(ctx, b.Config.Branches.Base))); err == nil {
			if v.Step > 4 {
				b.proofAtHead(ctx, &v, rules)
			} else if v.Evidence.Head != "" { // the tests are written: they run, and gate nothing yet
				if g, err := rules.Gate(ctx, b.Dir, v.Evidence.Head); err == nil && len(g.Checks) > 0 {
					v.Proof, v.ProofAt = &g, v.Evidence.Head
				}
				v.Suites = suites(ctx, b.Dir, rules, v.Evidence.Head)
			}
			v.Red = b.redRun(ctx, in, rules)
		}
	}
	if v.Step == 7 && !v.Done {
		if g, merged := b.mergedGate(ctx, in); len(g.Checks) > 0 {
			v.Proof, v.ProofAt = &g, merged
		}
		b.provedBy(ctx, in, v.Evidence.Marks)
	}
	v.Environments, err = b.issueEnvs(ctx, in)
	return v, err
}

// proofAtHead fills what the base's checks and suites prove at the
// branch's head, or why there is nothing to prove with.
func (b *Board) proofAtHead(ctx context.Context, v *CycleView, rules proof.Base) {
	head := v.Evidence.Head
	switch {
	case len(rules.Checks) > 0:
	case len(b.Config.Cycle.Checks) > 0:
		v.NoChecks = "not-on-base"
	default:
		v.NoChecks = "none"
	}
	if head == "" {
		return
	}
	if g, err := rules.Gate(ctx, b.Dir, head); err == nil {
		v.Note = unprovenNote(v.Note, g, head)
		if len(g.Checks) > 0 {
			v.Proof, v.ProofAt = &g, head
		}
	}
	v.Suites = suites(ctx, b.Dir, rules, head)
}

// provedBy fills each (proved by: <name>) mark's verdict: the base's
// check or suite of that name, signed, at the commit the sign-off reads
// (the merged commit, else the head). Proven is that verdict passed; a
// name the base does not declare is never proven.
func (b *Board) provedBy(ctx context.Context, in cycle.Input, marks []cycle.Mark) {
	if !slices.ContainsFunc(marks, func(m cycle.Mark) bool { return m.ProvedBy != "" }) {
		return
	}
	commit := cmp.Or(mergedAt(in), in.Head)
	rules, err := AtBase(ctx, b.Dir, cmp.Or(in.Base, b.BaseRef(ctx, b.Config.Branches.Base)))
	for i := range marks {
		m := &marks[i]
		s, ok := rules.Checks[m.ProvedBy]
		if !ok {
			s, ok = rules.Tests[m.ProvedBy]
		}
		switch {
		case m.ProvedBy == "":
		case err != nil:
			m.Verdict = "not read: " + err.Error()
		case !ok:
			m.Verdict = "not declared"
		case commit == "" || !b.hasCommit(ctx, commit):
			m.Verdict = "not run"
		default:
			st, err := proof.StatusAt(ctx, b.Dir, commit, m.ProvedBy, s, rules.Signers)
			m.Proven, m.Verdict = err == nil && st.Proven, cmp.Or(st.Verdict, "not run")
		}
	}
}

// statusGate holds a status moved outside the cycle's own actions over
// a gate the cycle defines and not passed (cycle.Held), with the cycle's
// reason; with the cycle off, nothing is held.
func (b *Board) statusGate(ctx context.Context, is issues.Issue, from, to string) error {
	if !b.CycleOn() {
		return nil
	}
	th, err := b.Issues.Show(ctx, is.ID)
	if err != nil {
		return err
	}
	in, err := b.Evidence(ctx, th, "", b.cachedPRs(), nil)
	if err != nil {
		return err
	}
	held := func(in cycle.Input) string {
		return cycle.Held(in, from, to, func() (bool, string) { return b.provenAt(ctx, in) })
	}
	why := held(in)
	if elsewhere(ctx) {
		// this clone's findings decide too, and it is not told more
		if in, err = b.Evidence(withHere(ctx), th, "", b.cachedPRs(), nil); err == nil && held(in) == "" {
			why = ""
		} else {
			why = cmp.Or(why, "it waits for the security step")
		}
	}
	if why == "" {
		return nil
	}
	return &Error{Class: Usage, Code: "gated", Err: fmt.Errorf("the cycle holds the move to %s: %s", to, why)}
}

// provenAt says whether the base's checks are proven at the head, and why
// not.
func (b *Board) provenAt(ctx context.Context, in cycle.Input) (bool, string) {
	g, err := b.gate(ctx, in.Base, in.Head)
	if err != nil {
		return false, err.Error()
	}
	return g.Proven, "checks not proven" + at(in.Head) + ": " + g.Reason
}

// redCommit is the commit that added the issue's first test, "" when its kind
// asks for no test that fails before the fix.
func redCommit(in cycle.Input) string {
	if in.Stages.KindRule(in.Kind) != cycle.FailingTest || len(in.Tests) == 0 {
		return ""
	}
	return in.Tests[0].Commit
}

func (b *Board) redRun(ctx context.Context, in cycle.Input, rules proof.Base) *RedRun {
	commit := redCommit(in)
	if commit == "" || !b.hasCommit(ctx, commit) {
		return nil
	}
	r := &RedRun{Commit: commit}
	both := rules
	both.Tests = maps.Clone(rules.Checks)
	if both.Tests == nil {
		both.Tests = map[string]proof.Suite{}
	}
	maps.Copy(both.Tests, rules.Tests)
	r.Checks = slices.DeleteFunc(suites(ctx, b.Dir, both, commit), func(s SuiteStatus) bool { return s.CI })
	if len(r.Checks) == 0 {
		return nil
	}
	return r
}

// CheckLog is a run's output.
type CheckLog struct {
	Text string `json:"text"`
	Cut  bool   `json:"cut,omitempty"` // its start is left out
}

// maxLog is what a page shows of a run: a failure is at the end.
const maxLog = 100_000

// CheckLog reads the output that a check's result names (Result.Log).
func (b *Board) CheckLog(ctx context.Context, log string) (CheckLog, error) {
	text, cut, err := proof.ReadLog(ctx, b.Dir, log, maxLog)
	if errors.Is(err, proof.ErrNoLog) {
		err = &Error{Class: NotFound, Err: err}
	}
	return CheckLog{Text: text, Cut: cut}, err
}

// suites are the verdicts of the suites the base declares at commit, by
// name; one that does not read is left out.
func suites(ctx context.Context, dir string, rules proof.Base, commit string) []SuiteStatus {
	var out []SuiteStatus
	for _, name := range slices.Sorted(maps.Keys(rules.Tests)) {
		s := rules.Tests[name]
		if st, err := proof.StatusAt(ctx, dir, commit, name, s, rules.Signers); err == nil {
			out = append(out, SuiteStatus{CheckStatus: st, CI: s.Where == "ci"})
		}
	}
	return out
}

// onOrigin says name is one of the issue's lanes and origin has it.
func (b *Board) onOrigin(ctx context.Context, lanes []cycle.Lane, name string) bool {
	if !slices.ContainsFunc(lanes, func(l cycle.Lane) bool { return l.Branch == name }) {
		return false
	}
	_, err := ship.Git(ctx, b.Dir, "rev-parse", "--verify", "-q", "refs/remotes/"+NumbersRemote+"/"+name)
	return err == nil
}

// unprovenNote adds to a step's note that the checks the base declares
// are not proven at head; note as it is when they are, or none is declared.
func unprovenNote(note string, g proof.GateResult, head string) string {
	if g.Proven || len(g.Checks) == 0 {
		return note
	}
	why := "checks not proven" + at(head) + ": " + g.Reason
	if note == "" {
		return why
	}
	return note + "; " + why
}

// issueEnvs are the release environments, each with whether it runs one
// of the issue's merged lanes, as the trunk's records say (no fetch):
// none without [release] environments, or when the trunk isn't there.
func (b *Board) issueEnvs(ctx context.Context, in cycle.Input) ([]IssueEnv, error) {
	out := []IssueEnv{}
	if len(b.Config.Release.Environments) == 0 {
		return out, nil
	}
	run, err := b.Runner(ctx)
	if errors.Is(err, ErrNoRelease) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	run.Offline = true
	st, err := run.Status(ctx)
	if err != nil {
		// a release state that doesn't read (no trunk fetched yet) is no
		// environment to tell: the cycle reads all the same
		return out, nil
	}
	for _, e := range st.Envs {
		env := IssueEnv{Name: e.Name, Version: e.Version}
		for _, l := range in.Lanes {
			if env.In || !l.Done || e.Commit == "" || l.Head == "" {
				continue
			}
			if env.In, err = ship.IsAncestor(ctx, b.Dir, l.Head, e.Commit); err != nil {
				return nil, err
			}
		}
		out = append(out, env)
	}
	return out, nil
}

// Work is the Work page: every open issue's step, what needs the viewer
// and what waits on others; team, what needs anyone and every other open
// issue.
func (b *Board) Work(ctx context.Context, me string, team bool) (work.Groups, error) {
	if !b.CycleOn() {
		return work.Groups{}, ErrCycleOff
	}
	ctx = b.Kernel.Snapshot(ctx) // one listing for the page
	m, err := b.viewer(ctx, me)
	if err != nil {
		return work.Groups{}, err
	}
	return b.workOf(ctx, m, team)
}

// workOf is Work as m sees it; the zero one is no one.
func (b *Board) workOf(ctx context.Context, m issues.InboxMe, team bool) (work.Groups, error) {
	list, err := b.Issues.List(ctx, issues.ListReq{Filter: issues.DefaultFilter, Me: m.Login})
	if err != nil {
		return work.Groups{}, err
	}
	rows, err := b.workRows(ctx, list, m)
	if err != nil {
		return work.Groups{}, err
	}
	g := work.Group(rows, m.Login, team)
	if !elsewhere(ctx) && b.stages().Lists(cycle.Security) {
		if _, err := b.hereFindings().Stamps(ctx); err != nil {
			g.Problem = err.Error()
		}
	}
	return g, nil
}

// cachedPRs are the PRs as last read, asking the forge nothing: the Work
// page's, for every open issue at once; nil without a cache.
func (b *Board) cachedPRs() cycle.Pulls {
	if b.PRs == nil {
		return nil
	}
	return b.PRs
}

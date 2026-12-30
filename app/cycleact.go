package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/guilbep/git-board/domain/cycle"
	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/domain/releases/proof"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/kernel"
	"github.com/guilbep/git-board/tools/branches"
	"github.com/guilbep/git-board/tools/ship"
)

// The cycle's actions (experimental; api.md route 50): what a step's
// person presses, v1's internal/server cycle, pulls and review handlers
// through the app. Each writes what its gate needs as a comment with
// metadata in its step's discussion (cycle:step), moves the status when
// the gate opens the next step, or acts on origin's forge (the pull
// requests); and answers the issue's cycle as it is after.

// CycleActions are the actions, as route 50 names them.
var CycleActions = []string{
	"no-criteria", "set-criteria", "spec-verdict", "set-risk", "move-ready", "approve-plan", "return-plan", "edit-plan", "start",
	"ready-for-review", "review", "resolve", "security-finding", "settle-finding", "security-look", "import-findings", "publish-findings", "to-validation", "verify", "check", "signoff", "send-back",
	"open-pull", "edit-pull", "merge", "refresh", "update-branch", "push-branch", "deliver-plan", "rerun-check",
}

// CycleAgent is the agent an action names, as the surfaces read it.
type CycleAgent = cycle.Agent

// RiskClasses are what set-risk takes, the lowest first.
var RiskClasses = cycle.Risks

// CycleAct is one action on an issue's cycle; each action reads the
// fields it names.
type CycleAct struct {
	Name   string // the issue
	Me     string // the viewer's login; "" for the person who writes
	Action string
	// Agent and Model name the agent that acts for the person (cycle.Agent):
	// kept in the comment the action writes. None for a person.
	Agent, Model string

	Risk     string // set-risk: low, normal or structural
	Verdict  string // spec-verdict: approve or request-changes
	On       string // spec-verdict: the description's version, body@v<n>
	Body     string // spec-verdict, review, return-plan, send-back: the comment; set-criteria: one a line; edit-plan: the plan, below its front matter; edit-pull: the PR's description
	Output   string // verify: a run's output
	Commit   string // verify, check, review, import-findings: the commit (the evidence's head by default); edit-plan: the one its text was read at
	Index    *int   // check: the criterion, from 0
	Why      string // signoff: the override's reason
	Severity string // security-finding: high, medium or low; Path and Line, where
	State    string // settle-finding: fixed, accepted or open; review: APPROVE, REQUEST_CHANGES or COMMENT; none for a line comment
	Path     string // review: a line comment's file
	Line     int    // review: its line
	Side     string // review: old or new
	ReplyTo  string // review: the line comment answered
	Comment  string // resolve: the thread's first comment; settle-finding: the finding; publish-findings: the one, or none for all
	Scan     string // import-findings: the scanner's SARIF file, its text (ReadScan)
	All      bool   // import-findings: what the issue did not change too
	Shown    string // publish-findings: what the person read (Publishing.Shown)
	Resolved bool   // resolve: true resolves, false reopens
	Branch   string // open-pull: the issue's branch on origin
	Number   int    // edit-pull, merge: the PR
	Title    string // edit-pull: its title
	SHA      string // merge: the head the page showed
	Check    string // rerun-check: the failed check's name, on the PR Number
}

// named writes the action's agent in its comment's metadata.
func (a CycleAct) named(meta map[string]string) {
	if a.Agent != "" {
		meta[cycle.AgentRole] = a.Agent
	}
	if a.Model != "" {
		meta[cycle.AgentModel] = a.Model
	}
}

// WaitsWho is who a step waits for, a team with its people.
func WaitsWho(w cycle.Waits) string {
	if len(w.Team) > 0 {
		return w.Login + " (" + strings.Join(w.Team, ", ") + ")"
	}
	return w.Login
}

// ErrNotYours is an action whose step waits for someone else.
func errNotYours(c cycle.Cycle) error {
	return &Error{Class: Forbidden, Err: fmt.Errorf("not yours: step %d waits for %s to %s", c.Step, cmp.Or(WaitsWho(c.Waits), "anyone"), c.Waits.What)}
}

// errUnproven is a gate the signed check results (ADR 0001) don't open.
func errUnproven(format string, args ...any) error {
	return &Error{Class: Usage, Err: fmt.Errorf(format, args...)}
}

// Act does one of the cycle's actions, and answers the cycle after it.
func (b *Board) Act(ctx context.Context, a CycleAct) (CycleView, error) {
	if !b.CycleOn() {
		return CycleView{}, ErrCycleOff
	}
	if !slices.Contains(CycleActions, a.Action) {
		return CycleView{}, &Error{Class: NotFound, Err: fmt.Errorf("no cycle action %q: %s", a.Action, strings.Join(CycleActions, ", "))}
	}
	if _, err := cycle.NewAgent(a.Agent, a.Model); err != nil {
		return CycleView{}, usagef("%v", err)
	}
	if a.Action == "publish-findings" {
		return b.publishFindings(ctx, a)
	}
	if a.Action == "refresh" {
		return b.cycleRead(ctx, a.Name, a.Me, true)
	}
	if a.Action == "import-findings" { // what another machine found is not new
		b.ReadPlace(ctx)
	}
	cur, err := b.Cycle(ctx, a.Name, a.Me)
	if err != nil {
		return CycleView{}, err
	}
	id := cur.ID
	switch a.Action {
	case "update-branch", "push-branch", "deliver-plan":
		update := map[string]func(context.Context, CycleView) error{"update-branch": b.updateBranch, "push-branch": b.pushOwnBranch, "deliver-plan": b.deliverPlan}[a.Action]
		if err := update(ctx, cur); err != nil {
			return CycleView{}, err
		}
		return b.cycleRead(ctx, id, a.Me, true) // the branch moved on origin: its PR asked again
	case "open-pull", "edit-pull", "merge", "rerun-check":
		if a.Action == "merge" {
			if err := personOnly(a, cur.Evidence, "merges"); err != nil {
				return CycleView{}, err
			}
			if cycle.AsksSecurity(cur.Evidence) {
				if err := b.placeAsked(ctx, id); err != nil {
					return CycleView{}, fmt.Errorf("the merge %w", err)
				}
				if cur, err = b.Cycle(ctx, id, a.Me); err != nil { // with what it brought
					return CycleView{}, err
				}
			}
			// at the commit merged: another branch's PR may be the one asked
			if err := b.securityDone(ctx, cur, cmp.Or(a.SHA, cur.Evidence.Head)); err != nil {
				return CycleView{}, fmt.Errorf("the merge %w", err)
			}
		}
		err = b.pullAct(ctx, cur, a)
	case "edit-plan":
		err = b.editPlan(ctx, cur, a)
	case "review", "resolve":
		err = b.review(ctx, cur, a)
	case "import-findings":
		done, kept, err := b.importFindings(ctx, cur, a)
		if err != nil {
			return CycleView{}, err
		}
		v, err := b.Cycle(ctx, id, a.Me)
		v.Import, v.KeptHere = done, kept
		return v, err
	case "security-finding", "settle-finding", "security-look":
		kept, err := b.securityAct(ctx, cur, a)
		if err != nil {
			return CycleView{}, err
		}
		v, err := b.Cycle(ctx, id, a.Me)
		v.KeptHere = kept
		return v, err
	default:
		err = b.gateAct(ctx, cur, a)
	}
	if err != nil {
		return CycleView{}, err
	}
	return b.Cycle(ctx, id, a.Me)
}

// itemMark is what a pasted list has before an item's text.
var itemMark = regexp.MustCompile(`^\s*(?:[-*+]|\d+[.)])\s+(?:\[[ xX]\]\s*)?`)

// setCriteria writes the lines of text as the description's acceptance
// criteria, one each.
func (b *Board) setCriteria(ctx context.Context, id string, headings []string, text string) error {
	var items []string
	for _, l := range strings.Split(text, "\n") {
		if l = strings.TrimSpace(itemMark.ReplaceAllString(l, "")); l != "" {
			items = append(items, l)
		}
	}
	if len(items) == 0 {
		return usagef("write one criterion a line")
	}
	th, err := b.Issues.Show(ctx, id)
	if err != nil {
		return err
	}
	if len(th.Events) == 0 || th.Events[0].Kind != "created" {
		return usagef("this issue has no description to write in")
	}
	d := th.Events[0]
	body, ok := cycle.SetCriteria(d.Body, headings, items)
	if !ok {
		return usagef("these lines do not read back as a list of criteria: write them in the description")
	}
	if body == d.Body {
		return nil
	}
	return b.Issues.EditText(ctx, id, kernel.OpID(d.ID), body, d.Body)
}

// may refuses an action the viewer's step doesn't offer.
func may(c cycle.Cycle, action string) error {
	if slices.Contains(c.Actions, action) {
		return nil
	}
	return errNotYours(c)
}

// personOnly refuses an agent what a person does: a sign-off, a merge,
// unless the project lets agents do it for the issue's risk class.
func personOnly(a CycleAct, ev cycle.Input, does string) error {
	if a.Agent == "" || slices.Contains(ev.Stages.AgentSignoff, ev.Risk) {
		return nil
	}
	return &Error{Class: Forbidden, Err: fmt.Errorf("a person %s: [cycle] agent-signoff does not name the risk class %s", does, cmp.Or(ev.Risk, "(none)"))}
}

// waitsFor refuses when a gate has a person and it isn't the viewer.
func waitsFor(role string, ev cycle.Input, gate, me string) error {
	if ev.May(gate, me) {
		return nil
	}
	who := WaitsWho(cycle.Waits{Login: ev.People[gate], Team: ev.Teams[ev.People[gate]]})
	return &Error{Class: Forbidden, Err: fmt.Errorf("waits for the %s role: %s", role, who)}
}

// gateAct writes a gate's comment, then moves the status when the gate
// opens the next step.
func (b *Board) gateAct(ctx context.Context, cur CycleView, a CycleAct) error {
	ev, stages, me := cur.Evidence, cur.Evidence.Stages, cur.Evidence.Me
	id := cur.ID
	atVerify := cur.Step == 7 && !cur.Done
	commit := cmp.Or(a.Commit, ev.Head)
	meta := map[string]string{}
	if cur.At != "" {
		meta["cycle:step"] = cur.At
	}
	body, status := "", "" // the comment, and the status after it
	switch a.Action {
	case "no-criteria":
		if err := may(cur.Cycle, a.Action); err != nil {
			return err
		}
		body, meta["intent:criteria"], meta["cycle:step"] = "Accepted without acceptance criteria", "none", "intent"
	case "set-criteria":
		return b.setCriteria(ctx, id, stages.Criteria, a.Body)
	case "spec-verdict":
		th, err := b.Issues.Show(ctx, id)
		if err != nil {
			return err
		}
		v := BodyVersion(th)
		if a.Verdict != "approve" && a.Verdict != "request-changes" {
			return usagef("verdict: approve or request-changes")
		}
		if a.On != fmt.Sprintf("body@v%d", v) {
			return &Error{Class: Changed, Code: "changed", Err: fmt.Errorf("v%d is published: give the verdict on it", v)}
		}
		if ev.People["spec"] != "" {
			if err := waitsFor(cmp.Or(stages.Roles["spec"], "spec"), ev, "spec", me); err != nil {
				return err
			}
		}
		// of a team, another one than the author; one person who has the role
		// was chosen by the project
		if who := ev.People["spec"]; (who == "" || len(ev.Teams[who]) > 1) && ev.Author != "" && strings.EqualFold(ev.Author, me) {
			return &Error{Class: Forbidden, Err: errors.New("the description's author does not approve it")}
		}
		text := strings.TrimSpace(a.Body)
		switch {
		case a.Verdict == "request-changes" && text == "":
			return usagef("say which changes")
		case a.Verdict == "approve" && len(ev.Criteria) == 0 && !ev.NoCriteria:
			return usagef("add acceptance criteria first")
		}
		head := fmt.Sprintf("**Approved v%d of the description**", v)
		if a.Verdict == "request-changes" {
			head = fmt.Sprintf("**Changes requested on v%d of the description**", v)
		}
		body = strings.TrimSuffix(head+"\n\n"+text, "\n\n")
		meta["spec:verdict"], meta["spec:on"], meta["cycle:step"] = a.Verdict, a.On, "intent"
		if a.Verdict == "approve" && cur.Step == 1 && stages.Ready != "" {
			status = stages.Ready
		}
	case "set-risk":
		if !slices.Contains(cycle.Risks, a.Risk) {
			return usagef("risk %q: low, normal or structural", a.Risk)
		}
		if err := waitsFor("risk", ev, "risk", me); err != nil {
			return err
		}
		_, err := b.Issues.Set(ctx, issues.SetReq{Name: id, Assign: []string{"risk=" + a.Risk}, Force: true})
		return err
	case "move-ready", "start", "to-validation":
		if err := may(cur.Cycle, a.Action); err != nil {
			return err
		}
		status = map[string]string{"move-ready": stages.Ready, "start": first(stages.InProgress), "to-validation": first(stages.Validation)}[a.Action]
		if status == "" {
			return usagef("no status to move to: [cycle] names none")
		}
	case "approve-plan":
		if err := waitsFor("plan", ev, "plan", me); err != nil {
			return err
		}
		if cur.Step != 3 || cur.Done {
			return usagef("not at Plan")
		}
		if ev.Risk == "structural" && !ev.Solo {
			return usagef("the plan's gate is approved on the forge")
		}
		if ev.Plan == nil {
			return usagef("no plan file names this issue: write the plan first")
		}
		// an agent reads what another one wrote, never its own plan
		if a.Agent != "" && ev.Plan.Agent != nil && *ev.Plan.Agent == (cycle.Agent{Role: a.Agent, Model: a.Model}) {
			return &Error{Class: Forbidden, Err: fmt.Errorf("the agent %s wrote the plan: a person or another agent approves it", ev.Plan.Agent)}
		}
		// low risk or approved already: the step waits for the start
		if err := may(cur.Cycle, a.Action); err != nil {
			return err
		}
		body, meta["plan:approve"], meta["cycle:step"] = "Plan approved", "1", "plan"
		if ev.Risk == "structural" && a.Agent == "" {
			body, meta["plan:solo"] = "Plan approved. Nobody else reviewed it: the project has one person.", "1"
		}
		if c := cmp.Or(ev.Head, ev.PlanHead); c != "" {
			meta["plan:commit"] = c
		}
		if cur.Stage == "ready" {
			status = first(stages.InProgress)
		}
	case "return-plan":
		// the plan sent back with a comment: who may approve it may send it
		// back, and the status and the step stay where they are
		if err := waitsFor("plan", ev, "plan", me); err != nil {
			return err
		}
		if ev.Plan == nil {
			return usagef("no plan file names this issue: write the plan first")
		}
		if err := may(cur.Cycle, "approve-plan"); err != nil {
			return err
		}
		if strings.TrimSpace(a.Body) == "" {
			return usagef("sending the plan back needs a comment")
		}
		body, meta["plan:return"], meta["cycle:step"] = a.Body, "1", "plan"
		if c := cmp.Or(ev.Head, ev.PlanHead); c != "" {
			meta["plan:commit"] = c
		}
	case "ready-for-review":
		if err := may(cur.Cycle, a.Action); err != nil {
			return err
		}
		if len(stages.InReview) == 0 {
			return usagef("no in-review status: [cycle] names none")
		}
		// no branch is no code to prove: the gate is open
		if ev.Head != "" {
			g, err := b.gate(ctx, ev.Base, ev.Head)
			if err != nil {
				return err
			}
			if !g.Proven {
				return errUnproven("%s", g.Reason)
			}
		}
		status = stages.InReview[0]
	case "verify":
		if !atVerify {
			return usagef("not at Verify")
		}
		if strings.TrimSpace(a.Output) == "" {
			return usagef("a run needs its output")
		}
		fence := "```"
		for strings.Contains(a.Output, fence) {
			fence += "`"
		}
		body, meta["verify:run"] = "Run"+at(commit)+"\n\n"+fence+"\n"+strings.TrimRight(a.Output, "\n")+"\n"+fence, "1"
	case "check":
		if !atVerify {
			return usagef("not at Verify")
		}
		if a.Index == nil || *a.Index < 0 || *a.Index >= len(ev.Criteria) {
			return usagef("index: one of the %d acceptance criteria, from 0", len(ev.Criteria))
		}
		body, meta["verify:criterion"] = "Checked: "+ev.Criteria[*a.Index], strconv.Itoa(*a.Index)
	case "signoff":
		if err := waitsFor("signoff", ev, "signoff:"+ev.Status, me); err != nil {
			return err
		}
		if !atVerify {
			return usagef("not at Verify")
		}
		if err := personOnly(a, ev, "signs off"); err != nil {
			return err
		}
		if err := b.signoffProof(ctx, ev, a.Why); err != nil {
			return err
		}
		if strings.TrimSpace(a.Why) == "" {
			if err := b.securityDone(ctx, cur, ev.Head); err != nil {
				return errUnproven("the sign-off %w; sign off with a reason to override. The reason goes to the board: do not describe the finding", err)
			}
		}
		// every criterion checked, or a reason: as a run is asked for
		if n := unchecked(ev); n > 0 && strings.TrimSpace(a.Why) == "" {
			return errUnproven("%d of %d acceptance criteria not checked; sign off with a reason to override", n, len(ev.Criteria))
		}
		body, meta["signoff:status"] = "Signed off "+ev.Status+at(ev.Head), ev.Status
		if ev.Head != "" {
			meta["signoff:commit"] = ev.Head
		}
		if why := strings.TrimSpace(a.Why); why != "" {
			body, meta["signoff:why"] = body+"\n\n"+why, why
		}
		// the next validation status, or after the last one the closing one
		i := slices.Index(stages.Validation, ev.Status)
		status = stages.Closing
		if i >= 0 && i+1 < len(stages.Validation) {
			status = stages.Validation[i+1]
		}
	case "send-back":
		// the way out of a failed sign-off: who may sign off sends the issue
		// back, with what is missing, and the work starts again
		if err := waitsFor("signoff", ev, "signoff:"+ev.Status, me); err != nil {
			return err
		}
		if !atVerify {
			return usagef("not at Verify")
		}
		if status = first(stages.InProgress); status == "" {
			return usagef("no status to move to: [cycle] names none")
		}
		why := strings.TrimSpace(a.Body)
		if why == "" {
			return usagef("sending the issue back needs a comment")
		}
		body, meta["verify:return"] = "Sent back to "+status+"\n\n"+why, ev.Status
	}
	if (a.Action == "verify" || a.Action == "check") && commit != "" {
		meta["verify:commit"] = commit
	}
	a.named(meta)
	if body != "" {
		if _, _, err := b.Issues.CommentMeta(ctx, id, body, meta); err != nil {
			return err
		}
	}
	// a check ticks its box in the description too, and a send back empties
	// those that were checked: a tick, not a version
	if a.Action == "check" || a.Action == "send-back" && len(ev.Checks) > 0 {
		th, err := b.Issues.Show(ctx, id)
		if err != nil {
			return err
		}
		if d := th.Events[0]; d.Kind == "created" {
			text := d.Body
			if a.Action == "check" {
				text, _ = cycle.TickCriterion(text, stages.Criteria, *a.Index)
			} else {
				for _, c := range ev.Checks {
					text, _ = cycle.UntickCriterion(text, stages.Criteria, c.Index)
				}
			}
			if text != d.Body {
				if err := b.Issues.EditText(ctx, id, kernel.OpID(d.ID), text, d.Body); err != nil {
					return err
				}
			}
		}
	}
	if status != "" && status != ev.Status {
		// the cycle's own move: its gate was the action's
		if _, err := b.Issues.Set(issues.Ungated(ctx), issues.SetReq{Name: id, Assign: []string{"status=" + status}}); err != nil {
			return err
		}
	}
	return nil
}

// unchecked counts the acceptance criteria no check names and no proven
// test proves (Mark.Proven, filled at Verify).
func unchecked(ev cycle.Input) int {
	n := 0
	for i := range ev.Criteria {
		proven := i < len(ev.Marks) && ev.Marks[i].Proven
		if !proven && !slices.ContainsFunc(ev.Checks, func(c cycle.Check) bool { return c.Index == i }) {
			n++
		}
	}
	return n
}

// mergedAt is the commit the issue's pull request merged as, "" before
// the merge.
func mergedAt(ev cycle.Input) string {
	if ev.PR != nil && ev.PR.State == "MERGED" {
		return ev.PR.MergeCommit
	}
	return ""
}

// mergedGate is the base's checks' verdict at the merged commit, and
// that commit ("" before the merge). A gate that can't be read is not
// proven, with the error as its reason.
func (b *Board) mergedGate(ctx context.Context, ev cycle.Input) (proof.GateResult, string) {
	merged := mergedAt(ev)
	if merged == "" {
		return proof.GateResult{}, ""
	}
	g, err := b.gate(ctx, ev.Base, merged)
	switch {
	case err != nil && !b.hasCommit(ctx, merged):
		g = proof.GateResult{Checks: []proof.CheckStatus{{}}, Reason: "the merged commit is not in this clone yet: Run the checks now fetches it from " + NumbersRemote}
	case err != nil:
		g = proof.GateResult{Checks: []proof.CheckStatus{{}}, Reason: err.Error()}
	}
	return g, merged
}

// hasCommit says this clone has the commit sha.
func (b *Board) hasCommit(ctx context.Context, sha string) bool {
	_, err := ship.Git(ctx, b.Dir, "rev-parse", "--verify", "-q", "--end-of-options", sha+"^{commit}")
	return err == nil
}

// signoffProof refuses a sign-off nothing proves, unless why says why:
// a run at the branch's head, or at the commit merged on the base; once
// merged on a base that declares checks, their signed results there
// (ADR 0001 §9), and a pasted run no longer counts.
func (b *Board) signoffProof(ctx context.Context, ev cycle.Input, why string) error {
	g, merged := b.mergedGate(ctx, ev)
	ran := slices.ContainsFunc(ev.Runs, func(r cycle.Run) bool {
		return ev.Head == "" || r.Commit == ev.Head || (merged != "" && r.Commit == merged)
	})
	override := strings.TrimSpace(why) != ""
	if len(g.Checks) > 0 {
		if !g.Proven && !override {
			return errUnproven("not proven%s: %s; sign off with a reason to override", at(merged), g.Reason)
		}
		ran = true
	}
	if !ran && !override {
		return errUnproven("no run%s; sign off with a reason to override", at(ev.Head))
	}
	return nil
}

// gate is the signed check results' verdict on commit, against the
// checks and signers committed on base (ADR 0001).
func (b *Board) gate(ctx context.Context, base, commit string) (proof.GateResult, error) {
	rules, err := AtBase(ctx, b.Dir, cmp.Or(base, b.BaseRef(ctx, b.Config.Branches.Base)))
	if err != nil {
		return proof.GateResult{}, err
	}
	return rules.Gate(ctx, b.Dir, commit)
}

// reviewStates are a review's verdicts, GitHub's words.
var reviewStates = []string{"APPROVE", "REQUEST_CHANGES", "COMMENT"}

// review writes a review on the whole change (state), a line comment
// (path, line, side) or a reply to one (reply_to), as comments with
// review:* metadata the sync mirrors; or resolves a thread (resolve).
func (b *Board) review(ctx context.Context, cur CycleView, a CycleAct) error {
	id := cur.ID
	if a.Action == "resolve" {
		meta, err := b.Issues.CommentMetaOf(ctx, id, kernel.OpID(a.Comment))
		if err != nil {
			return err
		}
		if meta["review:path"] == "" || meta["review:reply-to"] != "" {
			return usagef("resolve a thread on its first line comment")
		}
		return b.Issues.SetTextMeta(ctx, id, kernel.OpID(a.Comment), map[string]string{"review:resolved": strconv.FormatBool(a.Resolved)})
	}
	text := strings.TrimSpace(a.Body)
	meta := map[string]string{"cycle:step": cmp.Or(cur.At, "review")}
	commit := cmp.Or(a.Commit, cur.Evidence.Head)
	switch {
	case a.ReplyTo != "":
		parent, err := b.Issues.CommentMetaOf(ctx, id, kernel.OpID(a.ReplyTo))
		if err != nil {
			return err
		}
		if parent["review:path"] == "" {
			return usagef("a reply answers a line comment")
		}
		root := cmp.Or(parent["review:reply-to"], a.ReplyTo) // a reply answers its thread's first comment
		for _, k := range []string{"review:path", "review:line", "review:side", "review:commit", "review:pr"} {
			if parent[k] != "" {
				meta[k] = parent[k]
			}
		}
		meta["review:reply-to"] = root
		commit = ""
	case a.State != "":
		if !slices.Contains(reviewStates, a.State) {
			return usagef("state: APPROVE, REQUEST_CHANGES or COMMENT")
		}
		if a.Path != "" || a.Line != 0 || a.Side != "" {
			return usagef("a review is on the whole change: no path, line or side")
		}
		if text == "" { // the gate is a human who can explain the diff
			return usagef("explain the change in one line to approve it, or say what to change")
		}
		meta["review:state"] = a.State
	case a.Path != "":
		if a.Line < 1 || a.Side != "old" && a.Side != "new" {
			return usagef("a line comment needs a line and a side, old or new")
		}
		meta["review:path"], meta["review:line"], meta["review:side"] = a.Path, strconv.Itoa(a.Line), a.Side
	default:
		return usagef("a review needs a state, a line comment a path, a reply reply_to")
	}
	if text == "" {
		return usagef("an empty comment")
	}
	if commit != "" {
		sha, err := ship.Git(ctx, b.Dir, "rev-parse", "--verify", "--end-of-options", commit+"^{commit}")
		if err != nil {
			return usagef("commit %q: %v", commit, err)
		}
		meta["review:commit"] = sha
	} // no branch: a review of what the issue says, at no commit
	if pr := cur.Evidence.PR; pr != nil && pr.URL != "" && meta["review:pr"] == "" {
		meta["review:pr"] = prKey(pr.URL)
	}
	a.named(meta)
	_, _, err := b.Issues.CommentMeta(ctx, id, a.Body, meta)
	return err
}

// prKey is a PR's URL as review:pr writes it: github.com/o/r#7.
var prURL = regexp.MustCompile(`^https?://([^/]+)/([^/]+)/([^/]+)/(?:pull|-/merge_requests)/([0-9]+)$`)

func prKey(u string) string {
	m := prURL.FindStringSubmatch(u)
	if m == nil {
		return ""
	}
	return m[1] + "/" + m[2] + "/" + m[3] + "#" + m[4]
}

// pullAct opens, edits or merges one of the issue's pull requests on
// origin's forge, as the person who writes; the cache takes the answer.
func (b *Board) pullAct(ctx context.Context, cur CycleView, a CycleAct) error {
	if b.PRs == nil {
		return ErrNoPuller
	}
	f, err := b.PRs.puller(ctx, b)
	if err != nil {
		return err
	}
	lanes := cur.Evidence.Lanes
	switch a.Action {
	case "open-pull":
		if !b.onOrigin(ctx, lanes, a.Branch) {
			return usagef("%q isn't a branch of this issue on origin: push it first", a.Branch)
		}
		th, err := b.Issues.Show(ctx, cur.ID)
		if err != nil {
			return err
		}
		sug, err := branches.Suggest(ctx, b.Code(), b.Config.Branches, th.Issue)
		if err != nil {
			return err
		}
		pr, err := f.OpenPR(ctx, a.Branch, sug.Base, prTitle(th.Issue), prBody(th.Issue))
		if err != nil {
			return forgeErr(err)
		}
		b.PRs.Put(a.Branch, pr)
		return nil
	}
	// edit-pull, merge: one of the issue's lanes' PRs, found again
	for _, l := range lanes {
		pr, err := f.FindPR(ctx, l.Branch)
		if err != nil {
			return forgeErr(err)
		}
		if pr == nil || pr.Number != a.Number {
			continue
		}
		switch a.Action {
		case "edit-pull":
			if strings.TrimSpace(a.Title) == "" {
				return usagef("an edit needs a title")
			}
			if err := f.EditPR(ctx, a.Number, a.Title, a.Body); err != nil {
				return forgeErr(err)
			}
			pr.Title, pr.Body = a.Title, a.Body
		case "merge":
			if a.SHA == "" {
				return usagef("a merge needs the head commit shown (sha)")
			}
			if err := f.MergePR(ctx, a.Number, a.SHA); err != nil {
				return forgeErr(err)
			}
			if pr, err = f.FindPR(ctx, l.Branch); err != nil {
				return forgeErr(err)
			}
		case "rerun-check":
			// the run's URL is the forge's, never the request's
			i := slices.IndexFunc(pr.Checks, func(c forge.Check) bool { return c.Name == a.Check })
			if i < 0 || pr.Checks[i].State != "failure" {
				return usagef("#%d has no failed check %q", a.Number, a.Check)
			}
			r, ok := f.(forge.Rerunner)
			if !ok {
				return usagef("this forge does not run a check again from git-board: open the run")
			}
			if err := r.RerunCheck(ctx, pr.Checks[i].URL); err != nil {
				return forgeErr(err)
			}
			if pr, err = f.FindPR(ctx, l.Branch); err != nil {
				return forgeErr(err)
			}
		}
		b.PRs.Put(l.Branch, pr)
		return nil
	}
	return usagef("#%d isn't the pull request of a branch of this issue", a.Number)
}

// forgeErr is a forge's answer as the app classes it: a refusal is the
// request's, the rest the forge's.
func forgeErr(err error) error {
	if errors.Is(err, forge.ErrRefused) || errors.Is(err, forge.ErrNotFound) {
		return &Error{Class: Usage, Err: err}
	}
	return err
}

// prTitle is the issue as lists show it: CO2-3075 and its title.
func prTitle(is issues.Issue) string { return strings.TrimSpace(is.Number + " " + is.Title) }

// prBody names what the pull request delivers: the issue by its project
// number, else by its id's first 7 characters. Never a closing keyword:
// merging doesn't finish the issue, its criteria do.
func prBody(is issues.Issue) string {
	return "Refs: " + cmp.Or(is.Number, is.ID[:min(7, len(is.ID))])
}

func first(s []string) string {
	if len(s) == 0 {
		return ""
	}
	return s[0]
}

// at is " at " and a commit's first 7 characters; "" for none.
func at(sha string) string {
	if sha == "" {
		return ""
	}
	return " at " + sha[:min(7, len(sha))]
}

// unticked is a text with its task boxes unticked: a tick is no version.
var unticked = regexp.MustCompile(`(?m)^(\s*[-*+]\s+)\[[ xX]\]`)

// BodyVersion is the description's version, as the page counts it: 1 +
// each edit that changes the text past its ticks.
func BodyVersion(th issues.Thread) int {
	v := 1
	if len(th.Events) == 0 || th.Events[0].Kind != "created" {
		return v
	}
	h := th.Events[0].History
	for i := 1; i < len(h); i++ {
		if unticked.ReplaceAllString(h[i].Body, "$1[ ]") != unticked.ReplaceAllString(h[i-1].Body, "$1[ ]") {
			v++
		}
	}
	return v
}

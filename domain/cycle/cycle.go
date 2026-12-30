// Package cycle is an issue's step in the development cycle, computed from
// its status (the floor) and the evidence: the risk field, the plan file,
// the tests in the branch's diff, the PR, and comments with metadata. The
// step is never stored (ADR 0001, section 11). The [cycle] table is its
// Config; Gather makes the evidence from what the app reads (Sources:
// git through Repo, the PRs through Pulls), and fetches nothing itself.
// Experimental (ADR 0001): the app turns it on.
package cycle

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/forge"
)

// NotStarted names a cycle that did not reach its list's first step.
const NotStarted = "Not started"

// Steps names the seven steps, 1 to 7.
var Steps = [...]string{"", "Intent", "Risk", "Plan", "Tests", "Code", "Review", "Verify"}

// Plan is the issue's plan file, found by its front matter's issue:.
type Plan struct {
	Path   string `json:"path,omitempty"`
	Ref    string `json:"ref,omitempty"`    // the branch it was read from
	Status string `json:"status,omitempty"` // its front matter status
	Issue  string `json:"issue,omitempty"`  // its front matter issue
	HTML   string `json:"html,omitempty"`   // rendered, below its front matter
	By     string `json:"by,omitempty"`     // who first committed it on the branch, "" when it came with the base
	Agent  *Agent `json:"agent,omitempty"`  // the agent that commit names, nil for none
}

// Approval is a plan:approve comment.
type Approval struct {
	By     string    `json:"by"`
	Agent  *Agent    `json:"agent,omitempty"`
	Commit string    `json:"commit,omitempty"`
	Solo   bool      `json:"solo,omitempty"` // a structural plan approved in a project of one person: nobody else reviewed it
	At     time.Time `json:"at"`
}

// Return is a plan:return comment: the plan sent back with a comment.
type Return struct {
	By     string    `json:"by"`
	Agent  *Agent    `json:"agent,omitempty"`
	Commit string    `json:"commit,omitempty"` // the plan's head when it was sent back
	At     time.Time `json:"at"`
	Body   string    `json:"body"`
}

// TestFile is a test the branch changed.
type TestFile struct {
	Path   string `json:"path"`
	Commit string `json:"commit,omitempty"` // the commit that first added it
}

// Signoff is a signoff:status comment.
type Signoff struct {
	Status string    `json:"status"`
	By     string    `json:"by"`
	Agent  *Agent    `json:"agent,omitempty"`
	Commit string    `json:"commit,omitempty"`
	Why    string    `json:"why,omitempty"` // an override's reason
	At     time.Time `json:"at"`
}

// Run is a verify:run comment: someone ran it at a commit.
type Run struct {
	By     string    `json:"by"`
	Agent  *Agent    `json:"agent,omitempty"`
	Commit string    `json:"commit"`
	At     time.Time `json:"at"`
}

// Check is a verify:criterion comment: one acceptance criterion checked.
type Check struct {
	Index  int       `json:"index"`
	By     string    `json:"by"`
	Agent  *Agent    `json:"agent,omitempty"`
	Commit string    `json:"commit,omitempty"`
	At     time.Time `json:"at"`
}

// Input is everything Compute needs, gathered once per issue.
type Input struct {
	Stages   Stages   `json:"stages"`
	Status   string   `json:"status"` // the status field's value
	Closed   bool     `json:"closed"` // git-bug's closed
	Criteria []string `json:"criteria,omitempty"`
	// CriteriaProblems are the description's warnings (Criteria)
	CriteriaProblems []string `json:"criteria_problems,omitempty"`
	// Marks are the criteria's markers, one per criterion (Unmark); none
	// when no criterion has one
	Marks []Mark `json:"criteria_marks,omitempty"`
	// NoCriteria: an intent:criteria=none comment accepted the issue as
	// it is (one from before git-board); criteria written later take over
	NoCriteria bool     `json:"no_criteria,omitempty"`
	Risk       string   `json:"risk,omitempty"`
	Kind       string   `json:"kind,omitempty"` // [branches]' kind: step 4's rule (Stages.KindRule)
	Author     string   `json:"author,omitempty"`
	Assignees  []string `json:"assignees,omitempty"`
	// People is the login holding each gate for this issue, "" for
	// nobody: "risk", "plan", "review", and "signoff:<status>". A team by
	// its name, with its people in Teams.
	People map[string]string   `json:"people,omitempty"`
	Teams  map[string][]string `json:"teams,omitempty"`
	Me     string              `json:"-"` // the viewer's login, "" unknown

	Branch       string    `json:"branch,omitempty"` // the evidence branch: the least advanced open lane (PickLane)
	Head         string    `json:"head,omitempty"`
	Base         string    `json:"base,omitempty"`
	PlanBranch   string    `json:"plan_branch,omitempty"`
	PlanHead     string    `json:"plan_head,omitempty"`
	Plan         *Plan     `json:"plan,omitempty"`
	PlanApproval *Approval `json:"plan_approval,omitempty"` // by the plan gate's person
	// Solo: the board has one person, so a structural plan is approved in
	// the panel, not on a pull request its author can't approve
	Solo       bool       `json:"solo,omitempty"`
	PlanReturn *Return    `json:"plan_return,omitempty"` // the last time the plan was sent back, by the plan gate's person
	PlanPR     *forge.PR  `json:"plan_pr,omitempty"`     // the plan branch's PR, structural
	Tests      []TestFile `json:"tests,omitempty"`
	// Structural are the changed files of the issue's branches that
	// match [cycle] structural-files
	Structural []string  `json:"structural,omitempty"`
	PR         *forge.PR `json:"pr,omitempty"`
	PRAt       time.Time `json:"-"`
	Signoffs   []Signoff `json:"signoffs,omitempty"`
	Runs       []Run     `json:"runs,omitempty"`
	Checks     []Check   `json:"checks,omitempty"`
	// Security is the security step's looks and findings, nil without any
	// or without the step
	Security *SecurityWork `json:"security,omitempty"`
	verdict  Verdict       // the last on the whole change
	// Signed says the project counts signed decisions alone; Uncounted are
	// the ones that do not count
	Signed    bool        `json:"signed,omitempty"`
	Uncounted []Uncounted `json:"uncounted,omitempty"`
	// Commits are the evidence branch's commits since the base, newest
	// first, with the lines each adds and removes (step 5's list); only
	// the issue's own read fills them
	Commits []Commit `json:"commits,omitempty"`
	// Lanes are the issue's branches, branched out: each its own Tests,
	// Code and Review between the issue's Plan and Verify (PickLane)
	Lanes []Lane `json:"lanes,omitempty"`
}

// Verdict is a review of the whole change.
type Verdict struct{ State, Commit string }

// Commit is one commit of the evidence branch: the lines it adds and
// removes, a binary file's counting as 0.
type Commit struct {
	SHA     string `json:"sha"`
	Subject string `json:"subject"`
	Agent   *Agent `json:"agent,omitempty"` // its Agent: trailer
	Added   int    `json:"added"`
	Removed int    `json:"removed"`
}

// Commits reads code.Repo's CommitLog: per commit a record separator, the
// hash, a unit separator, the subject, another, the Agent: trailer, then "added<TAB>removed<TAB>path"
// lines, "-" for a binary file.
func Commits(log string) []Commit {
	var out []Commit
	for _, rec := range strings.Split(log, "\x1e")[1:] {
		head, stats, _ := strings.Cut(rec, "\n")
		sha, subject, _ := strings.Cut(head, "\x1f")
		subject, agent, _ := strings.Cut(subject, "\x1f")
		c := Commit{SHA: sha, Subject: subject, Agent: ParseAgent(agent)}
		for _, l := range strings.Split(stats, "\n") {
			if f := strings.SplitN(l, "\t", 3); len(f) == 3 {
				a, _ := strconv.Atoi(f[0]) // "-": binary, 0
				d, _ := strconv.Atoi(f[1])
				c.Added, c.Removed = c.Added+a, c.Removed+d
			}
		}
		out = append(out, c)
	}
	return out
}

// Lane is one branch of the issue in the cycle (ADR 0001, section 11):
// Intent, Risk and Plan are the issue's,
// once; from Tests on, each branch of its folder runs its own Tests, Code
// and Review; the lanes join again at Verify once each is merged or
// closed. The issue's step is its least advanced open lane.
type Lane struct {
	Branch string    `json:"branch"`
	Head   string    `json:"head"`
	Step   int       `json:"step"`   // 4 Tests, 5 Code, 6 Review, 7 merged
	Done   bool      `json:"done"`   // merged: its PR, or its work in the base
	Closed bool      `json:"closed"` // its PR closed unmerged: out of the cycle
	Tests  int       `json:"tests"`  // the tests its diff changed
	Gate   *LanePR   `json:"pr,omitempty"`
	At     time.Time `json:"at"` // its last commit

	InBase bool       `json:"-"` // its work is in the base (branches.Branch's)
	Files  []TestFile `json:"-"`
	PR     *forge.PR  `json:"-"`
	PRAt   time.Time  `json:"-"`
	Ref    string     `json:"-"` // where git reads it: origin/<name> or <name>
	Behind int        `json:"-"` // the base's commits it lacks
}

// LanePR is a lane's gate, as its chip says it.
type LanePR struct {
	Number int    `json:"number"`
	URL    string `json:"url"`
	State  string `json:"state"`
	Draft  bool   `json:"draft"`
}

// laneStep is where a lane is: merged, in review (its PR open and marked
// ready), at Code once its tests are in (or the kind needs none), else at
// Tests.
func laneStep(l Lane, rule string) int {
	switch {
	case l.Done:
		return 7
	case l.PR != nil && l.PR.State == "OPEN" && !l.PR.Draft:
		return 6
	case len(l.Files) > 0 || rule == NoTests:
		return 5
	}
	return 4
}

// PickLane steps each lane and makes the least advanced open one the
// evidence (Branch, Head, Tests, PR): the issue goes no further than its
// slowest branch, and a new branch never hides behind a merged one. Ties
// go to the newest commit. With every lane merged or closed, the newest
// merged one is the evidence, so Verify opens.
func PickLane(in Input) Input {
	if len(in.Lanes) == 0 {
		return in
	}
	rule := in.Stages.KindRule(in.Kind)
	if !slices.ContainsFunc(list(in.Stages), func(s Step) bool { return s.Kind == "tests" }) {
		rule = NoTests
	}
	lanes := slices.Clone(in.Lanes)
	pick := -1
	better := func(i int) bool {
		if pick < 0 {
			return true
		}
		a, b := lanes[i], lanes[pick]
		if a.Step != b.Step {
			return a.Step < b.Step
		}
		return a.At.After(b.At)
	}
	for i := range lanes {
		l := &lanes[i]
		l.Done = l.InBase || l.PR != nil && l.PR.State == "MERGED"
		l.Closed = !l.Done && l.PR != nil && l.PR.State == "CLOSED"
		l.Step = laneStep(*l, rule)
		l.Tests = len(l.Files)
		if l.PR != nil {
			l.Gate = &LanePR{Number: l.PR.Number, URL: l.PR.URL, State: l.PR.State, Draft: l.PR.Draft}
		}
	}
	for _, open := range []func(Lane) bool{
		func(l Lane) bool { return !l.Done && !l.Closed },
		func(l Lane) bool { return l.Done },
		func(Lane) bool { return true },
	} {
		for i, l := range lanes {
			if open(l) && better(i) {
				pick = i
			}
		}
		if pick >= 0 {
			break
		}
	}
	l := lanes[pick]
	in.Lanes = lanes
	in.Branch, in.Head, in.Tests, in.PR, in.PRAt = l.Branch, l.Head, l.Files, l.PR, l.PRAt
	return in
}

// behind is the note when the issue has several lanes and its status is
// ahead of the least advanced open one: that lane holds it back.
func behind(in Input, step int) string {
	open := 0
	var slow *Lane
	for i, l := range in.Lanes {
		if !l.Done && !l.Closed {
			open++
			if l.Branch == in.Branch {
				slow = &in.Lanes[i]
			}
		}
	}
	if len(in.Lanes) < 2 || slow == nil || slow.Step >= step {
		return ""
	}
	return fmt.Sprintf("%s is at %s: the issue moves on when each of its %d open branches does", slow.Branch, Steps[slow.Step], open)
}

// structuralNote says the diff touches structural-files under a class
// below structural, with its first three paths: a flag, never a gate.
func structuralNote(in Input) string {
	if (in.Risk != "low" && in.Risk != "normal") || len(in.Structural) == 0 {
		return ""
	}
	paths := in.Structural
	more := ""
	if len(paths) > 3 {
		paths, more = paths[:3], fmt.Sprintf(" and %d more", len(paths)-3)
	}
	return "declared " + in.Risk + ", but the diff touches structural files: " + strings.Join(paths, ", ") + more
}

// Waits is whose turn it is, and to do what.
type Waits struct {
	Role   string   `json:"role,omitempty"`  // risk, plan, review, security, assignee, author, signoff
	Login  string   `json:"login,omitempty"` // "" with Anyone; a team's name, with Team
	Team   []string `json:"team,omitempty"`  // the people of it: any one of them
	What   string   `json:"what"`
	Anyone bool     `json:"anyone"`
}

// For says that the step waits for login, by name or as one of the team.
func (w Waits) For(login string) bool {
	if len(w.Team) > 0 {
		return issues.Holds(map[string][]string{w.Login: w.Team}, w.Login, login)
	}
	return issues.Holds(nil, w.Login, login)
}

// May says that login can decide at gate, a key of People: nobody holds
// it, or login does, or the team that has it has login.
func (in Input) May(gate, login string) bool {
	who := in.People[gate]
	return who == "" || issues.Holds(in.Teams, who, login)
}

// Cycle is an issue's step.
type Cycle struct {
	Step int `json:"step"` // the kind's, 1 to 7
	// At is the list's entry reached ([cycle] steps), "" before the first
	// one opens; Of is the list's length, Name the entry's name.
	At      string `json:"at"`
	Of      int    `json:"of"`
	Name    string `json:"name"`
	Stage   string `json:"stage"`
	Done    bool   `json:"done"`
	Gate    string `json:"gate"`
	Risk    string `json:"risk,omitempty"`
	Skipped []int  `json:"skipped,omitempty"` // 3 for low risk, 4 for a kind with no tests, SecurityStep for a class it is not asked for
	Note    string `json:"note,omitempty"`    // evidence that disagrees with the status
	Waits   Waits  `json:"waits"`
	// SecurityLeft is what the security step still waits for, "" for nothing.
	SecurityLeft string `json:"security_left,omitempty"`
	Mine         bool   `json:"mine"` // the viewer's turn, or anyone's
	// Actions the viewer can take: set-risk, approve-plan, review, verify,
	// check, signoff, and the status moves move-ready, start,
	// ready-for-review, to-validation.
	Actions  []string `json:"actions,omitempty"`
	Evidence Input    `json:"evidence"`
}

// gate is the step's rule, by the risk and step 4's rule for the kind.
func gate(step int, risk, rule string) string {
	switch {
	case step == 3 && risk == "structural":
		return "Structural: the plan’s gate approved first"
	case step == 3 && risk == "low":
		return "Skipped, low risk"
	case step == 4 && rule == NoTests:
		return "Skipped: no tests for this kind"
	case step == 4 && rule == FailingTest:
		return "A test that fails before the fix"
	case step == 4:
		return "The touched suites green, each criterion names its test"
	case step == 6 && risk == "structural":
		return "Structural: an independent review"
	}
	return [...]string{"", "No issue, no agent", "Class written on the issue", "Plan approved by the plan role",
		"", "A human commits and asks for review", "A human who can explain the diff", "Green codes are not proof"}[step]
}

// ApprovedPlan: the plan file is accepted or past it, the plan role
// approved it in a comment (not structural), or its PR is approved; with
// no plan in the project's list, no approval is asked.
func ApprovedPlan(in Input) bool {
	switch {
	case !slices.ContainsFunc(list(in.Stages), func(s Step) bool { return s.Kind == "plan" }):
		return true
	case in.Plan != nil && slices.Contains([]string{"accepted", "in-progress", "delivered"}, in.Plan.Status):
		return true
	case in.Risk == "structural" && !in.Solo:
		return in.PlanPR != nil && (in.PlanPR.Decision == "APPROVED" && !in.Signed || in.PlanPR.State == "MERGED")
	}
	return in.PlanApproval != nil
}

func first(statuses []string, fallback string) string {
	if len(statuses) > 0 {
		return statuses[0]
	}
	return fallback
}

// list is the project's steps, the default seven when the stages have
// none (an Input built by hand).
func list(s Stages) []Step {
	if len(s.Steps) == 0 {
		return DefaultSteps
	}
	return s.Steps
}

// Position is At's place in the list, from 1; 0 when At is "". The
// ordinal, computed, never stored.
func (c Cycle) Position() int {
	return slices.IndexFunc(list(c.Evidence.Stages), func(s Step) bool { return s.ID == c.At }) + 1
}

// at is the list's entry the issue has reached, the first rule that gives
// one: closed, the last entry; at a validation status, its sign-off, else
// verify; else the last entry whose rank is at most the issue's. A status
// no listed step opens at falls to the last one before it.
func at(steps []Step, c Cycle, in Input) string {
	if c.Done {
		return steps[len(steps)-1].ID
	}
	if slices.Contains(in.Stages.Validation, in.Status) {
		if i := slices.IndexFunc(steps, func(s Step) bool { return s.Kind == "signoff" && s.Status == in.Status }); i >= 0 {
			return steps[i].ID
		}
		if slices.ContainsFunc(steps, func(s Step) bool { return s.ID == "verify" }) {
			return "verify"
		}
	}
	// a rank is the kind's index, then a sign-off's place in validation
	rank := func(s Step) [2]int {
		if s.Kind == Security { // after Review, whose status it shares: Compute says when
			return [2]int{6, 1}
		}
		if s.Kind != "signoff" {
			return [2]int{slices.IndexFunc(DefaultSteps, func(d Step) bool { return d.Kind == s.Kind }) + 1, 0}
		}
		if s.ID == "verify" {
			return [2]int{7, 0}
		}
		return [2]int{7, slices.Index(in.Stages.Validation, s.Status) + 1}
	}
	mine := [2]int{c.Step, slices.Index(in.Stages.Validation, in.Status) + 1}
	id := ""
	for _, s := range steps {
		if r := rank(s); r[0] < mine[0] || r[0] == mine[0] && r[1] <= mine[1] {
			id = s.ID
		}
	}
	return id
}

// Compute is the issue's step: the status's stage is the floor, the
// evidence moves the step within it, and evidence that disagrees is a note.
// A kind of step the project's list leaves out holds nothing back.
func Compute(in Input) Cycle {
	steps := list(in.Stages)
	listed := in.Stages.Lists
	rule := in.Stages.KindRule(in.Kind)
	c := Cycle{Of: len(steps), Risk: in.Risk, Stage: in.Stages.StageOf(in.Status), Evidence: in}
	if in.Risk == "low" && listed("plan") {
		c.Skipped = append(c.Skipped, 3)
	}
	if rule == NoTests && listed("tests") {
		c.Skipped = append(c.Skipped, 4)
	}
	if !listed("tests") {
		rule = NoTests
	}
	security := AsksSecurity(in)
	if listed(Security) && !security {
		c.Skipped = append(c.Skipped, SecurityStep)
	}
	if in.Closed || c.Stage == "done" {
		c.Step, c.Name, c.Done, c.Gate = 7, "Done", true, gate(7, in.Risk, rule)
		c.At = at(steps, c, in)
		return c
	}
	assignee := ""
	if len(in.Assignees) > 0 {
		assignee = in.Assignees[0]
	}
	approved := ApprovedPlan(in)
	noRisk := in.Risk == "" && listed("risk")
	inProgress := first(in.Stages.InProgress, "in-progress")
	merged := in.PR != nil && in.PR.State == "MERGED"
	draft := in.PR != nil && in.PR.State == "OPEN" && in.PR.Draft
	stage := c.Stage
	c.SecurityLeft = SecurityLeft(in, in.Head)
	if stage == "in-review" && merged && c.SecurityLeft == "" && len(in.Stages.Validation) == 0 {
		stage = "validation" // no validation status: Verify happens in in-review once merged
	}
	w := Waits{Role: "author", Login: in.Author, What: "add acceptance criteria"}
	atSecurity := false
	act := "" // what the step's person presses, when it is theirs
	criteria := len(in.Criteria) > 0 || in.NoCriteria || !listed("intent")
	switch stage {
	case "ready":
		switch {
		case !criteria:
			c.Step, act = 1, "no-criteria"
		case noRisk:
			c.Step, w, act = 2, Waits{Role: "risk", Login: in.People["risk"], What: "set the risk class"}, "set-risk"
		case in.Risk == "low" || approved:
			// ponytail: the plan doesn't need anyone; whoever is assigned starts
			c.Step, w, act = 3, Waits{Role: "assignee", Login: assignee, What: "move the status to " + inProgress}, "start"
			c.Note = "plan approved, waits for the status " + inProgress
			switch {
			case in.Risk == "low":
				c.Note = "low risk, waits for the status " + inProgress
			case !listed("plan"):
				c.Note = "waits for the status " + inProgress
			}
		default:
			c.Step, w, act = 3, Waits{Role: "plan", Login: in.People["plan"], What: "approve the plan"}, "approve-plan"
			switch {
			case in.Risk == "structural" && !in.Solo:
				w.What, act = "approve the plan’s gate on GitHub", ""
			case in.Plan == nil:
				// nothing to approve yet: the gate is not offered
				w, act = Waits{Role: "assignee", Login: assignee, What: "write the plan"}, ""
				c.Note = "no plan file"
			}
		}
	case "in-progress":
		c.Step, w = 4, Waits{Role: "assignee", Login: assignee, What: "write the tests"}
		if rule == FailingTest {
			w.What = "write the failing test"
		}
		if len(in.Tests) > 0 || rule == NoTests {
			c.Step, w.What, act = 5, "commit and ask for review", "ready-for-review"
		}
		switch {
		case noRisk:
			c.Note = "risk not set"
		case in.Risk != "low" && !approved:
			c.Note = "plan not approved"
		case draft && c.Step == 4:
			// the draft PR holding the plan: step 4's own state (C4)
		case draft:
			// Review opens when the draft PR is marked ready, not before
			c.Note, act = fmt.Sprintf("GitHub #%d, a draft, waits for it to be marked ready for review", in.PR.Number), ""
		case in.PR != nil && in.PR.State == "OPEN":
			c.Note = fmt.Sprintf("GitHub #%d open, waits for the status %s", in.PR.Number, first(in.Stages.InReview, "in-review"))
		}
	case "in-review":
		c.Step, w, act = 6, Waits{Role: "review", Login: in.People["review"], What: "review the branch"}, "review"
		if draft {
			c.Note, act = fmt.Sprintf("GitHub #%d is still a draft", in.PR.Number), ""
		}
		if security && !draft && (merged || reviewed(in)) {
			atSecurity = true
			switch {
			case openHigh(in) > 0:
				w = Waits{Role: "assignee", Login: assignee, What: "fix the high security findings"}
			case unconfirmed(in) > 0:
				w = Waits{Role: Security, Login: in.People[Security], What: "confirm that the high security findings are fixed"}
			case c.SecurityLeft != "":
				w = Waits{Role: Security, Login: in.People[Security], What: "look for security problems"}
			default:
				w.What = "merge the branch"
			}
			act = Security
			if merged && c.SecurityLeft != "" {
				c.Note = "merged, but " + c.SecurityLeft
			}
		}
		if merged && c.SecurityLeft == "" { // with a validation status: the stage above is false otherwise
			next := in.Stages.Validation[0]
			w, act = Waits{Role: "assignee", Login: assignee, What: "move the status to " + next}, "to-validation"
			c.Note = "merged, waits for the status " + next
		}
	case "validation":
		c.Step, w, act = 7, Waits{Role: "signoff", Login: in.People["signoff:"+in.Status], What: "sign off " + in.Status}, "verify"
		switch {
		case !listed("plan"):
		case in.Plan != nil && in.Plan.Status != "delivered":
			c.Note = "plan not marked delivered"
		case in.Plan == nil && in.Risk != "low":
			c.Note = "no plan file"
		}
		if c.SecurityLeft != "" { // the status was moved past the step
			c.Note = strings.TrimPrefix(c.Note+"; "+c.SecurityLeft, "; ")
		}
	default: // before ready, or a status no option names
		c.Step = 1
		switch {
		case !criteria:
			act = "no-criteria"
		case in.Stages.Ready == "":
		case in.People["spec"] != "" && listed("intent"): // the verdict moves the status (docs/spec/threads.md)
			w, act = Waits{Role: "spec", Login: in.People["spec"], What: "give the verdict on the description"}, "spec-verdict"
		default:
			w.What, act = "move the status to "+in.Stages.Ready, "move-ready"
		}
	}
	if c.Note == "" {
		c.Note = behind(in, c.Step)
	}
	if why := structuralNote(in); why != "" {
		c.Note = strings.TrimPrefix(c.Note+"; "+why, "; ")
	}
	c.Name, c.Gate, c.At = Steps[c.Step], gate(c.Step, in.Risk, rule), at(steps, c, in)
	if atSecurity {
		c.At, c.Gate = Security, "Someone looked for security problems at the head, and no high finding is open"
	}
	if i := c.Position(); i > 0 {
		c.Name = steps[i-1].Name
	} else {
		c.Name = NotStarted
	}
	w.Anyone = w.Login == ""
	if w.Role != "author" && w.Role != "assignee" { // those are people
		w.Team = in.Teams[w.Login]
	}
	c.Waits = w
	c.Mine = w.Anyone || w.For(in.Me)
	// accepting an issue as it is: its author's, the spec role's, or, with
	// no spec role, anyone's (an issue from before has an author who may
	// never open git-board)
	spec := in.People["spec"]
	open := act == "no-criteria" && (spec == "" || issues.Holds(in.Teams, spec, in.Me))
	switch {
	case act == Security:
		// anyone adds a finding, or a scan of them, or says one is fixed; the role looks
		c.Actions = []string{"security-finding", "settle-finding", "import-findings"}
		if in.May(Security, in.Me) {
			c.Actions = append(c.Actions, "security-look")
		}
	case act == "" || !c.Mine && !open:
	case act == "verify":
		c.Actions = []string{"verify", "check", "signoff"}
	default:
		c.Actions = []string{act}
	}
	return c
}

var (
	criteriaItem = regexp.MustCompile(`^(\s*)([-*+]|\d+[.)])\s+(\[[ xX]\]\s*)?(.+)$`)
	anyHeading   = regexp.MustCompile(`^\s*(#{1,6}\s|\*\*.+\*\*:?\s*$)`)
)

// Mark is what a criterion's markers say: (how: …) how a person tests
// it, (proved by: <name>) the check or suite whose signed result proves
// it. The application fills Proven and Verdict at Verify.
type Mark struct {
	How      string `json:"how,omitempty"`
	ProvedBy string `json:"proved_by,omitempty"`
	Proven   bool   `json:"proven,omitempty"`  // the check or suite passed, signed, at the commit the sign-off reads
	Verdict  string `json:"verdict,omitempty"` // its verdict there, or why there is none
}

var marker = regexp.MustCompile(`(?i)\s*\((proved by|how):\s*([^()]*?)\s*\)\s*$`)

// Unmark takes the markers off the end of each criterion: the texts
// without them, and each one's Mark; marks is nil when no text has one.
func Unmark(criteria []string) (items []string, marks []Mark) {
	if criteria == nil {
		return nil, nil
	}
	items, marks = make([]string, len(criteria)), make([]Mark, len(criteria))
	found := false
	for i, text := range criteria {
		for m := marker.FindStringSubmatch(text); m != nil; m = marker.FindStringSubmatch(text) {
			if strings.EqualFold(m[1], "how") {
				marks[i].How = m[2]
			} else {
				marks[i].ProvedBy = m[2]
			}
			text, found = text[:len(text)-len(m[0])], true
		}
		items[i] = text
	}
	if !found {
		return items, nil
	}
	return items, marks
}

// Criteria lists the items of the list under the first of the headings
// ([cycle] criteria) a Markdown description has: a heading of any level,
// or a bold line, in any case, with or without a colon. The list runs to
// its first line that is neither blank nor an item. With none of the
// headings, the description's last list counts when it is a task list
// ("- [ ]" items): it reads as criteria. Problems are the
// warnings Intent shows, each naming its line: where the description
// reads differently from how it looks.
func Criteria(description string, headings []string) (items, problems []string) {
	items, _, problems = criteria(description, headings)
	return items, problems
}

// SetCriteria is the description with items as its criteria, in their order:
// in the place of the list that Criteria reads, else under the first heading,
// which it adds at the end when there is none. An item that was there keeps
// its line, its box and its markers. The rest of the text stays. False when
// the items would not read back as they are.
func SetCriteria(description string, headings, items []string) (string, bool) {
	if len(headings) == 0 || len(items) == 0 {
		return description, false
	}
	was, at, _ := criteria(description, headings)
	lines := strings.Split(strings.TrimRight(description, "\n"), "\n")
	kept := map[string][]string{} // an item -> its lines, in order
	for i, text := range was {
		kept[text] = append(kept[text], lines[at[i]])
	}
	list := make([]string, len(items))
	for i, text := range items {
		if ls := kept[text]; len(ls) > 0 {
			list[i], kept[text] = ls[0], ls[1:]
		} else {
			list[i] = "- [ ] " + text
		}
	}
	var out []string
	switch head := headingAt(lines, headings); {
	case len(at) > 0:
		out = slices.Concat(lines[:at[0]], list, lines[at[len(at)-1]+1:])
	case head >= 0:
		rest := lines[head+1:]
		for len(rest) > 0 && strings.TrimSpace(rest[0]) == "" {
			rest = rest[1:]
		}
		if len(rest) > 0 {
			rest = append([]string{""}, rest...)
		}
		out = slices.Concat(lines[:head+1], []string{""}, list, rest)
	default:
		h := strings.TrimSpace(headings[0])
		out = slices.Concat(lines, []string{"", "## " + strings.ToUpper(h[:1]) + h[1:], ""}, list)
	}
	res := strings.TrimLeft(strings.Join(out, "\n"), "\n")
	if strings.HasSuffix(description, "\n") {
		res += "\n"
	}
	now, _ := Criteria(res, headings)
	return res, slices.Equal(now, items)
}

// headingAt is the line of the first criteria heading, -1 for none.
func headingAt(lines, headings []string) int {
	re := criteriaHeading(headings)
	return slices.IndexFunc(lines, re.MatchString)
}

func criteriaHeading(headings []string) *regexp.Regexp {
	q := make([]string, len(headings))
	for i, h := range headings {
		q[i] = regexp.QuoteMeta(strings.TrimSpace(h))
	}
	return compiled(`(?i)^\s*(#{1,6}\s*|\*\*)(` + strings.Join(q, "|") + `):?(\*\*)?:?\s*$`)
}

// TickCriterion is the description with criterion i's "[ ]" box ticked;
// false when it has no such box (ticked already, an item with no box: a
// box added would be an edit, not a tick, so a version) or no such item.
func TickCriterion(description string, headings []string, i int) (string, bool) {
	return setBox(description, headings, i, "[ ]", "[x]")
}

// UntickCriterion is the description with criterion i's "[x]" box empty
// again; false when it has no such box or no such item.
func UntickCriterion(description string, headings []string, i int) (string, bool) {
	return setBox(description, headings, i, "[x]", "[ ]")
}

// setBox is the description with criterion i's box from now to.
func setBox(description string, headings []string, i int, from, to string) (string, bool) {
	_, at, _ := criteria(description, headings)
	if i < 0 || i >= len(at) {
		return description, false
	}
	lines := strings.Split(description, "\n")
	l := lines[at[i]]
	m := criteriaItem.FindStringSubmatchIndex(l)
	if m[6] < 0 || !strings.EqualFold(l[m[6]:m[6]+3], from) {
		return description, false
	}
	lines[at[i]] = l[:m[6]] + to + l[m[6]+3:]
	return strings.Join(lines, "\n"), true
}

// criteria is Criteria with each item's line, 0-based.
func criteria(description string, headings []string) (items []string, at []int, problems []string) {
	if len(headings) == 0 {
		return nil, nil, nil
	}
	heading := criteriaHeading(headings)
	lines := strings.Split(description, "\n")
	head, ended, indent := -1, false, -1
	for i, l := range lines {
		switch m := criteriaItem.FindStringSubmatch(l); {
		case heading.MatchString(l):
			if head < 0 {
				head = i
			} else {
				problems = append(problems, fmt.Sprintf("line %d: a second criteria heading, ignored: only the first list counts", i+1))
				ended = true
			}
		case head < 0 || ended || strings.TrimSpace(l) == "":
		case m != nil:
			if indent < 0 {
				indent = len(m[1])
			} else if len(m[1]) > indent {
				problems = append(problems, fmt.Sprintf("line %d: a sub-item, counted as a criterion of its own", i+1))
			}
			items, at = append(items, strings.TrimSpace(m[4])), append(at, i)
		default:
			ended = true
			if len(items) > 0 && !anyHeading.MatchString(l) && itemBeforeHeading(lines[i+1:]) {
				problems = append(problems, fmt.Sprintf("line %d is not a list item: the list stops there, and the items after it don't count", i+1))
			}
		}
	}
	if head >= 0 && len(items) == 0 {
		problems = append(problems, fmt.Sprintf("line %d: no list right under “%s”", head+1, strings.Trim(strings.TrimSpace(lines[head]), "#* :")))
	}
	if head < 0 {
		// ponytail: the last list, the likeliest criteria; a list under
		// another heading is that heading's
		l := bareList(lines)
		// a task list is criteria as it looks: no heading asked of it
		if m := criteriaItem.FindStringSubmatch(at0(lines, l)); m != nil && m[3] != "" {
			for i := l; i < len(lines); i++ {
				m := criteriaItem.FindStringSubmatch(lines[i])
				if m == nil && strings.TrimSpace(lines[i]) != "" {
					break
				}
				if m != nil {
					items, at = append(items, strings.TrimSpace(m[4])), append(at, i)
				}
			}
		} else if l >= 0 {
			problems = append(problems, fmt.Sprintf("line %d: a list with no heading above it; if these are the criteria, put “## %s” over it", l+1, strings.TrimSpace(headings[0])))
		}
	}
	return items, at, problems
}

// at0 is lines[i], "" out of range.
func at0(lines []string, i int) string {
	if i < 0 || i >= len(lines) {
		return ""
	}
	return lines[i]
}

// bareList is the line the description's last list starts on when no
// heading is right above it, -1 otherwise.
func bareList(lines []string) int {
	start := -1
	for i := len(lines) - 1; i >= 0; i-- {
		l := lines[i]
		switch {
		case criteriaItem.MatchString(l):
			start = i
		case strings.TrimSpace(l) == "":
		case start >= 0:
			if anyHeading.MatchString(l) {
				return -1
			}
			return start
		}
	}
	return start
}

// itemBeforeHeading: a list item comes before the next heading.
func itemBeforeHeading(lines []string) bool {
	for _, l := range lines {
		if anyHeading.MatchString(l) {
			return false
		}
		if criteriaItem.MatchString(l) {
			return true
		}
	}
	return false
}

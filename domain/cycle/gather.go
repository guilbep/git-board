package cycle

import (
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guilbep/git-board/forge"

	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/domain/people"
)

// Sources is what Gather reads besides the thread: each is the app's to
// read (app/evidence.go), the cycle computes from it and fetches none.
type Sources struct {
	Stages Stages
	Kind   string         // the issue's kind ([branches] kinds): step 4's rule
	Me     issues.InboxMe // the viewer: what its identity wrote is its login's, with or without a login
	// Base is where the issue's branches start: origin/<base>, or <base>
	// when only that exists.
	Base     string
	Branches []Branch // the branches naming the issue, against Base
	Repo     Repo     // their files and the plan file; nil reads none
	Pulls    Pulls    // nil: no PRs
	// Here are the security step's entries kept in this clone, not in the
	// board, as the comments they may become. The step alone reads them.
	Here []issues.Event
	// Roles are the project's people by role, and Teams the people of the
	// teams that a role can name (issues.Schema)
	Roles map[string]string
	Teams map[string][]string
	// Signed says the project asks for signed decisions ([signing] required).
	Signed bool
	// Render is the plan's Markdown as HTML (Plan.HTML); nil leaves it "".
	Render func(markdown string) string
}

// Branch is one of the issue's branches against its base, as git has it.
type Branch struct {
	Name   string
	Remote string    // "" for a local branch
	Head   string    // its last commit
	At     time.Time // its last commit's date
	Ahead  int       // its commits the base hasn't
	Behind int       // the base's commits it hasn't
	Merged bool      // its head is in the base
	InBase bool      // its changes are in the base, merged or squashed or rebased in
}

// Repo is the git the evidence reads, beyond the branches: the files a
// branch changed since the base, the commit that first added one there,
// the files under a directory with a line matching a pattern, a file at
// a ref, and who wrote a commit.
type Repo interface {
	ChangedFiles(base, ref string) ([]string, error)
	FirstCommitAdding(base, ref, path string) string
	GrepFiles(ref, dir, pattern string) ([]string, error)
	ReadFile(ref, path string) ([]byte, error)
	Author(sha string) (string, error)
	// Agent is the agent a commit's Agent: trailer names, nil for none.
	Agent(sha string) *Agent
}

// Pulls is the forge's PRs by head branch, as the app keeps them (the
// server's cache), read-only here.
type Pulls interface {
	// PR is the PR whose head is branch, and when it was read; nil when
	// none or never read.
	PR(branch string) (*forge.PR, time.Time)
}

// Gather is the issue's Input: what its thread says (its fields, its
// people, its criteria, its comments' metadata), its branches as lanes
// with the tests their diffs changed, its plan file, and its PRs.
// PickLane makes one lane the evidence. th.Inherited is the roles it
// inherits, the app's to fill.
func Gather(th issues.Thread, src Sources) (Input, error) {
	stages := src.Stages
	me := src.Me.Login
	in := Input{
		Stages: stages,
		Status: field(th.Issue, "status"),
		Closed: th.Status == "closed",
		Risk:   field(th.Issue, "risk"),
		Kind:   src.Kind,
		Me:     me,
		People: map[string]string{},
		Teams:  src.Teams,
	}
	for _, l := range th.AllLabels() {
		if a, ok := strings.CutPrefix(l, "assignee:"); ok {
			in.Assignees = append(in.Assignees, a)
		}
	}
	var risk string
	if th.Events, in.Uncounted, risk = counted(th, src.Signed); src.Signed {
		in.Signed, in.Risk = true, risk
	}
	login := func(p people.Who) string {
		if me != "" && p.ID != "" && string(p.ID) == src.Me.ID {
			return me
		}
		return p.Login
	}
	in.Author = login(th.Author)
	if len(th.Events) > 0 && th.Events[0].Kind == "created" {
		in.Criteria, in.CriteriaProblems = Criteria(th.Events[0].Body, stages.Criteria)
		in.Criteria, in.Marks = Unmark(in.Criteria)
	}
	// each gate's person: the issue's value of the field its role names, else
	// the project's; a team by its name, not by its people
	holder := func(role string) string {
		if role == "" {
			return ""
		}
		if _, team := src.Teams[src.Roles[role]]; team && !slices.ContainsFunc(th.Labels, func(l string) bool { return strings.HasPrefix(l, role+":") }) {
			return src.Roles[role]
		}
		return field(th.Issue, role)
	}
	for _, gate := range []string{"risk", "plan", "review", Security, "spec"} {
		in.People[gate] = holder(stages.Roles[gate])
	}
	for gate, role := range stages.Roles {
		if strings.HasPrefix(gate, "signoff:") {
			in.People[gate] = holder(role)
		}
	}

	if err := gatherCode(src, th, &in); err != nil {
		return in, err
	}

	security := func(e issues.Event, here bool) {
		if in.Security == nil {
			in.Security = &SecurityWork{}
		}
		by := login(e.Author)
		byRole := in.May(Security, by)
		person := byRole && (AgentOf(e.Meta) == nil || slices.Contains(stages.AgentSignoff, in.Risk))
		in.Security.security(e, by, byRole, person, here)
	}
	for _, e := range th.Events {
		m, by, at := e.Meta, login(e.Author), e.At
		if r := e.Review; r != nil && r.State != "" && r.Path == "" {
			in.verdict = Verdict{State: r.State, Commit: r.Commit}
		}
		switch {
		case e.Kind != "comment" || m == nil:
		case m["plan:approve"] != "":
			if in.May("plan", by) {
				in.PlanApproval = &Approval{By: by, Agent: AgentOf(m), Commit: m["plan:commit"], At: at, Solo: m["plan:solo"] != ""}
			}
		case m["plan:return"] != "":
			if in.May("plan", by) {
				in.PlanReturn = &Return{By: by, Agent: AgentOf(m), Commit: m["plan:commit"], At: at, Body: e.Body}
			}
		case m["signoff:status"] != "":
			if e.Seal != nil && e.Seal.Agent != "" && !slices.Contains(stages.AgentSignoff, in.Risk) {
				in.Uncounted = append(in.Uncounted, Uncounted{ID: e.ID, By: by, What: Decision(m), Why: "it is signed by the agent " + e.Seal.Agent + ", and a person signs off", At: at})
				continue
			}
			in.Signoffs = append(in.Signoffs, Signoff{Status: m["signoff:status"], By: by, Agent: AgentOf(m), Commit: m["signoff:commit"], Why: m["signoff:why"], At: at})
		case m["verify:return"] != "":
			// sent back: what was checked, run and signed off before counts
			// no more, the work that comes is looked at again
			if in.May("signoff:"+m["verify:return"], by) {
				in.Signoffs, in.Runs, in.Checks = nil, nil, nil
			}
		case stages.Lists(Security) && (m["security:look"] != "" || m["security:severity"] != "" || m["security:of"] != ""):
			security(e, false)
		case m["verify:run"] != "":
			in.Runs = append(in.Runs, Run{By: by, Agent: AgentOf(m), Commit: m["verify:commit"], At: at})
		case m["intent:criteria"] == "none":
			in.NoCriteria = true
		case m["verify:criterion"] != "":
			if i, err := strconv.Atoi(m["verify:criterion"]); err == nil {
				in.Checks = append(in.Checks, Check{Index: i, By: by, Agent: AgentOf(m), Commit: m["verify:commit"], At: at})
			}
		}
	}

	if stages.Lists(Security) {
		for _, e := range NotIn(th, src.Here) {
			security(e, true)
		}
	}

	if src.Pulls != nil {
		for i := range in.Lanes {
			in.Lanes[i].PR, in.Lanes[i].PRAt = src.Pulls.PR(in.Lanes[i].Branch)
		}
		if in.PlanBranch != "" {
			in.PlanPR, _ = src.Pulls.PR(in.PlanBranch)
		}
	}
	return PickLane(in), nil
}

// field is the issue's value of a field: its first name:value label, its
// own or inherited; "" for none.
func field(is issues.Issue, name string) string {
	for _, l := range is.AllLabels() {
		if v, ok := strings.CutPrefix(l, name+":"); ok {
			return v
		}
	}
	return ""
}

// gatherCode makes the branches naming the issue lanes, each with the
// tests its diff changed, and finds the plan file. PickLane, once the PRs
// are in, makes one the evidence.
func gatherCode(src Sources, th issues.Thread, in *Input) error {
	in.Base = src.Base
	ref := func(br Branch) string { return strings.TrimPrefix(br.Remote+"/"+br.Name, "/") }
	var plan string
	seen := map[string]int{} // a branch's local and remote copies are one lane: the newer, local on a tie
	shared, work := map[string]bool{}, map[string]bool{}
	for _, br := range src.Branches {
		if strings.HasPrefix(br.Name, "plan/") {
			if in.PlanBranch == "" {
				in.PlanBranch, in.PlanHead, plan = br.Name, br.Head, ref(br)
			}
			continue
		}
		shared[br.Name] = shared[br.Name] || br.Remote != ""
		work[br.Name] = work[br.Name] || br.Ahead > 0
		// in the base: merged and the base moved on, or squashed in (a
		// branch still at the base's commit is a new one, not merged work)
		l := Lane{Branch: br.Name, Head: br.Head, At: br.At, Ref: ref(br), Behind: br.Behind, InBase: br.Merged && br.Behind > 0 || br.InBase && !br.Merged}
		if i, ok := seen[br.Name]; ok {
			if l.At.After(in.Lanes[i].At) {
				in.Lanes[i] = l
			}
			continue
		}
		seen[br.Name] = len(in.Lanes)
		in.Lanes = append(in.Lanes, l)
	}
	// a lane is shared (on origin, made there by Create too) or holds
	// work: a branch only here with nothing in it is no one's lane yet,
	// and holds no issue back
	in.Lanes = slices.DeleteFunc(in.Lanes, func(l Lane) bool { return !shared[l.Branch] && !work[l.Branch] && !l.InBase })
	// newest first: the plan file is looked for in the newest lane first
	slices.SortStableFunc(in.Lanes, func(a, b Lane) int { return b.At.Compare(a.At) })

	r := src.Repo
	if r == nil {
		return nil
	}
	for i := range in.Lanes {
		l := &in.Lanes[i]
		files, err := r.ChangedFiles(in.Base, l.Ref)
		if err != nil {
			return err
		}
		for _, f := range files {
			if slices.ContainsFunc(in.Stages.TestFiles, func(p string) bool { return matchTest(p, f) }) {
				l.Files = append(l.Files, TestFile{Path: f, Commit: r.FirstCommitAdding(in.Base, l.Ref, f)})
			}
			if !slices.Contains(in.Structural, f) && slices.ContainsFunc(in.Stages.StructuralFiles, func(p string) bool { return matchTest(p, f) }) {
				in.Structural = append(in.Structural, f)
			}
		}
	}

	re := planRef(th)
	refs := make([]string, 0, len(in.Lanes)+2)
	for _, l := range in.Lanes {
		refs = append(refs, l.Ref)
	}
	for _, at := range append(refs, plan, in.Base) {
		if at == "" {
			continue
		}
		// a ref git can't read (no plans directory) is no plan there
		files, _ := r.GrepFiles(at, in.Stages.Plans, re)
		if len(files) == 0 {
			continue
		}
		data, _ := r.ReadFile(at, files[0])
		in.Plan = &Plan{Path: files[0], Ref: at, Status: frontMatter(string(data), "status"), Issue: frontMatter(string(data), "issue")}
		if src.Render != nil {
			in.Plan.HTML = src.Render(body(string(data)))
		}
		if sha := r.FirstCommitAdding(in.Base, at, files[0]); sha != "" {
			if by, err := r.Author(sha); err == nil {
				in.Plan.By = by
			}
			in.Plan.Agent = r.Agent(sha)
		}
		break
	}
	return nil
}

// planRef is the line of a plan's front matter that names the issue, as a
// regexp of git grep. The id's first 7 characters, or longer, always count: a
// plan named by the id stays found once a sync numbers the issue. A bare
// number is the issue's own (BareNumber), never another one that a forge has
// for it: #300 is GB-300's plan, not the one of GB-251 that is #300 there.
// That one is named by its address, and a place it is on takes the project's
// number and the id too, as an address had them before the sync.
func planRef(th issues.Thread) string {
	const start, end = `^issue: *["']?`, `["']? *$`
	is := th.Issue
	id := regexp.QuoteMeta(is.ID[:7])
	refs := []string{id}
	if n := is.BareNumber(); n != "" {
		refs = append(refs, `([A-Za-z0-9]+-|#)?`+regexp.QuoteMeta(n)+end)
	}
	for _, a := range th.Addresses() {
		refs = append(refs, anyCase(a)+end)
	}
	for _, p := range th.Places() {
		at := anyCase(p.String() + "#")
		refs = append(refs, at+id+`[0-9a-f]*`+end)
		if is.Number != "" {
			refs = append(refs, at+anyCase(is.Number)+end)
		}
	}
	return start + `(` + strings.Join(refs, "|") + `)`
}

// anyCase is a regexp of an address in small and capital letters, for git
// grep -E too: it has no flag for a part of one.
func anyCase(s string) string {
	var b strings.Builder
	for _, r := range s {
		if l, u := strings.ToLower(string(r)), strings.ToUpper(string(r)); l != u {
			b.WriteString("[" + l + u + "]")
		} else {
			b.WriteString(regexp.QuoteMeta(l))
		}
	}
	return b.String()
}

// PlanIssue is what a plan file's front matter writes as issue: for
// gatherCode to find it: the issue's bare number, else its git-bug id's
// first 7 characters. The agent's prompt names it.
func PlanIssue(is issues.Issue) string {
	if n := is.BareNumber(); n != "" {
		return n
	}
	return is.ID[:7]
}

// body is the document below its front matter.
func body(doc string) string {
	lines := strings.Split(doc, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return doc
	}
	for i, l := range lines[1:] {
		if strings.TrimSpace(l) == "---" {
			return strings.TrimLeft(strings.Join(lines[i+2:], "\n"), "\n")
		}
	}
	return doc
}

// frontMatter is a key's value in a Markdown file's front matter: the
// lines between its first two --- lines.
func frontMatter(doc, key string) string {
	lines := strings.Split(doc, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return ""
	}
	for _, l := range lines[1:] {
		if strings.TrimSpace(l) == "---" {
			break
		}
		if v, ok := strings.CutPrefix(l, key+":"); ok {
			return strings.Trim(strings.TrimSpace(v), `"'`)
		}
	}
	return ""
}

// matchTest tells whether a path is a test by the pattern: the pattern
// matches the path or its base name, or a dir/** pattern holds it.
func matchTest(pat, p string) bool {
	if dir, ok := strings.CutSuffix(pat, "/**"); ok {
		return strings.HasPrefix(p, dir+"/")
	}
	full, _ := path.Match(pat, p)
	base, _ := path.Match(pat, path.Base(p))
	return full || base
}

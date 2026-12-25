package cycle

import (
	"slices"
	"strings"
	"testing"

	"github.com/guilbep/git-board/forge"
)

func withSecurity(in Input, risks ...string) Input {
	c := Config{Steps: []string{"intent", "risk", "plan", "tests", "code", "review", "security", "verify"}, SecurityRisks: risks,
		Ready: "ready", InProgress: []string{"in-progress"}, InReview: []string{"in-review"}, Validation: []string{"qa"}}
	in.Stages = c.Stages([]string{"backlog", "ready", "in-progress", "in-review", "qa", "done"})
	return in
}

// The security step comes once the review approves the head, waits for a
// look there and for the high findings, then for the merge; a project
// that does not list it, or not for the class, sees none of it.
func TestSecurityStep(t *testing.T) {
	t.Parallel()
	const head = "1234567890"
	base := func(mods ...func(*Input)) Input {
		in := input("in-review", approved("normal"))
		in.Head, in.verdict, in.Assignees = head, Verdict{State: "APPROVE", Commit: head}, []string{"alice"}
		in.People = map[string]string{"security": "sue"}
		in.Me = "sue"
		in = withSecurity(in)
		for _, m := range mods {
			m(&in)
		}
		return in
	}
	look := func(sha string, fs ...Finding) func(*Input) {
		return func(in *Input) { in.Security = &SecurityWork{Looks: []Look{{By: "sue", Commit: sha}}, Findings: fs} }
	}
	merged := func(in *Input) { in.PR = &forge.PR{Number: 7, State: "MERGED"} }
	for _, tc := range []struct {
		name          string
		in            Input
		at, what      string
		left, actions string
	}{
		{"not reviewed yet", base(func(in *Input) { in.verdict = Verdict{} }), "review", "review the branch", "nobody looked for security problems at 1234567", "review"},
		{"an old approval", base(func(in *Input) { in.verdict.Commit = "0" }), "review", "review the branch", "nobody looked for security problems at 1234567", "review"},
		{"nobody looked", base(), "security", "look for security problems", "nobody looked for security problems at 1234567", "import-findings security-finding security-look settle-finding"},
		{"someone else's", base(func(in *Input) { in.Me = "bob" }), "security", "look for security problems", "nobody looked for security problems at 1234567", "import-findings security-finding settle-finding"},
		{"looked before a commit", base(look("0")), "security", "look for security problems", "nobody looked for security problems at 1234567", "import-findings security-finding security-look settle-finding"},
		{"a high one open", base(look(head, Finding{Severity: "high", State: "open"})), "security", "fix the high security findings", "1 high security finding is open", "import-findings security-finding security-look settle-finding"},
		{"none left", base(look(head, Finding{Severity: "high", State: "accepted"}, Finding{Severity: "low", State: "open"})), "security", "merge the branch", "", "import-findings security-finding security-look settle-finding"},
		{"merged without a look", base(merged), "security", "look for security problems", "nobody looked for security problems at 1234567", "import-findings security-finding security-look settle-finding"},
		{"merged after it", base(merged, look(head)), "security", "move the status to qa", "", ""},
	} {
		c := Compute(tc.in)
		slices.Sort(c.Actions)
		if c.At != tc.at || c.Waits.What != tc.what || c.SecurityLeft != tc.left || strings.Join(c.Actions, " ") != tc.actions {
			t.Errorf("%s: at %s, to %s, left %q, actions %v", tc.name, c.At, c.Waits.What, c.SecurityLeft, c.Actions)
		}
	}
	// a class it is not asked for passes it; no class does not
	low := withSecurity(base(), "normal", "structural")
	low.Risk = "low"
	if c := Compute(low); c.At != "review" || !slices.Contains(c.Skipped, SecurityStep) || c.SecurityLeft != "" {
		t.Errorf("low risk: %+v", c)
	}
	low.Risk = ""
	if !AsksSecurity(low) {
		t.Error("no class: not asked for")
	}
	// not listed: nothing of it
	none := base()
	none.Stages.Steps = nil
	if c := Compute(none); c.At != "review" || c.SecurityLeft != "" || len(c.Skipped) != 0 {
		t.Errorf("not listed: %+v", c)
	}
	// a status moved by hand is held, and one past it says what it missed
	if got := Held(base(), "in-review", "qa", nil); got != "nobody looked for security problems at 1234567" {
		t.Errorf("held: %q", got)
	}
	if got := Held(base(look(head)), "in-review", "qa", nil); got != "" {
		t.Errorf("held after the look: %q", got)
	}
	if c := Compute(base(func(in *Input) { in.Status = "qa" })); c.Step != 7 || !strings.Contains(c.Note, "nobody looked") {
		t.Errorf("past it: step %d, note %q", c.Step, c.Note)
	}
}

// The list takes security after review alone, and a project whose
// validation status is named security keeps it as its sign-off.
func TestSecurityListed(t *testing.T) {
	t.Parallel()
	if err := checkSteps(Config{Steps: []string{"security", "review"}}, nil); err == nil {
		t.Error("security before review: taken")
	}
	if err := checkSteps(Config{Steps: []string{"review", "security", "verify"}}, nil); err != nil {
		t.Error(err)
	}
	for _, c := range []Config{
		{Steps: []string{"review", "security"}, Validation: []string{"security"}},
		{Steps: []string{"review", "security"}, Signoffs: map[string]string{"security": "sec"}},
	} {
		if err := checkSteps(c, c.Validation); err != nil {
			t.Error(err)
		}
		if s := c.Stages([]string{"review", "security", "done"}).Steps[1]; s.Kind != "signoff" || s.Status != "security" {
			t.Errorf("a status of that name: %+v", s)
		}
	}
	if err := check(Config{SecurityRisks: []string{"huge"}}); err == nil {
		t.Error("security-risks huge: taken")
	}
	if w := (Config{Security: "sec"}).Warnings(nil); len(w) != 1 {
		t.Errorf("a role and no step: %v", w)
	}
}

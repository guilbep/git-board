package app

import (
	"strings"
	"testing"

	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/forge"
)

// The security step through the actions: a finding with its line followed
// to the head, fixed by one agent and accepted by a person alone, a look
// that a new commit makes old, and the merge that waits for it all.
func TestSecurityActs(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	dir, b, _ := cycleBoardWith(t, "\n[cycle]\nsteps = [\"code\", \"review\", \"security\", \"verify\"]\n")
	is, err := b.Issues.New(ctx, issues.NewReq{Title: "Safe", Assign: []string{"status=in-review", "risk=normal"}, Force: true})
	if err != nil {
		t.Fatal(err)
	}
	gitT(t, dir, "switch", "-q", "-c", "feat/"+is.ID[:7]+"-safe")
	commitFile(t, dir, "a.go", "package a\nrun(name)\n")
	act := func(a CycleAct) (CycleView, error) { a.Name = is.ID; return b.Act(ctx, a) }
	ok := func(a CycleAct) CycleView {
		t.Helper()
		v, err := act(a)
		if err != nil {
			t.Fatalf("%s: %v", a.Action, err)
		}
		return v
	}
	refused := func(why, code string, a CycleAct) {
		t.Helper()
		if _, err := act(a); err == nil || Code(err) != code || !strings.Contains(err.Error(), why) {
			t.Errorf("%s: %v, want %s, %q", a.Action, err, code, why)
		}
	}
	if v := ok(CycleAct{Action: "review", State: "APPROVE", Body: "Read."}); v.At != "security" || v.Position() != 3 {
		t.Fatalf("after the approval: at %s", v.At)
	}
	refused("the merge waits for the security step: nobody looked", "invalid", CycleAct{Action: "merge", Number: 1, SHA: gitT(t, dir, "rev-parse", "HEAD")})
	refused("severity", "invalid", CycleAct{Action: "security-finding", Body: "x"})
	refused("needs a text", "invalid", CycleAct{Action: "security-finding", Severity: "high"})
	refused("needs its file", "invalid", CycleAct{Action: "security-finding", Severity: "high", Body: "x", Line: 2})
	refused("what you looked at", "invalid", CycleAct{Action: "security-look"})
	v := ok(CycleAct{Action: "security-finding", Severity: "high", Path: "a.go", Line: 2, Body: "The name goes to the shell.\nAny command runs.", Agent: "security"})
	v = ok(CycleAct{Action: "security-look", Body: "Read a.go.", Agent: "security"})
	if v.SecurityLeft != "1 high security finding is open" || v.Waits.Role != "assignee" {
		t.Fatalf("a high one open: %q, %+v", v.SecurityLeft, v.Waits)
	}
	f := v.Evidence.Security.Findings[0]
	if f.Text != "The name goes to the shell.\nAny command runs." || f.HeadLine != 2 || f.Agent == nil || f.Agent.Role != "security" {
		t.Errorf("the finding: %+v", f)
	}
	refused("a person accepts", "forbidden", CycleAct{Action: "settle-finding", Comment: f.ID, State: "accepted", Body: "ok", Agent: "security"})
	refused("with a reason", "invalid", CycleAct{Action: "settle-finding", Comment: f.ID, State: "accepted"})
	refused("no security finding", "not-found", CycleAct{Action: "settle-finding", Comment: "zz", State: "fixed"})

	gitT(t, dir, "commit", "-q", "--allow-empty", "-m", "Quote the name\n\nAgent: coder (m1)")
	v = ok(CycleAct{Action: "settle-finding", Comment: f.ID, State: "FIXED", Agent: "coder", Model: "m1"})
	if f := v.Evidence.Security.Findings[0]; f.State != "fixed" || f.SettledAgent == nil || !strings.HasPrefix(v.SecurityLeft, "nobody looked") {
		t.Errorf("fixed by a new commit: %+v, left %q", f, v.SecurityLeft)
	}
	refused("wrote code on this branch", "forbidden", CycleAct{Action: "security-look", Body: "Mine.", Agent: "coder", Model: "m1"})
	ok(CycleAct{Action: "review", State: "APPROVE", Body: "Again."})
	if v = ok(CycleAct{Action: "security-look", Body: "Read the fix.", Agent: "security"}); v.SecurityLeft != "" || v.At != "security" || v.Waits.What != "merge the branch" {
		t.Errorf("done: at %s, left %q, %+v", v.At, v.SecurityLeft, v.Waits)
	}
	// what came after the first look is a range of the changes
	if _, err := b.CycleChanges(ctx, is.ID, "", v.Evidence.Security.Looks[0].Commit); err != nil {
		t.Errorf("since the look: %v", err)
	}
	ok(CycleAct{Action: "settle-finding", Comment: f.ID, State: "open", Body: "Still there."})
	if v = ok(CycleAct{Action: "settle-finding", Comment: f.ID, State: "accepted", Body: "Local tool only."}); v.SecurityLeft != "" || v.Evidence.Security.Findings[0].Why != "Local tool only." {
		t.Errorf("accepted: %q, %+v", v.SecurityLeft, v.Evidence.Security)
	}
	b.PRs.Put("feat/"+is.ID[:7]+"-safe", &forge.PR{Number: 1, State: "OPEN"})
	if _, err := act(CycleAct{Action: "merge", Number: 1, SHA: v.Evidence.Head}); err != nil && strings.Contains(err.Error(), "security") {
		t.Errorf("the merge still waits: %v", err)
	}
}

// Without the step in the list, its actions say how to add it.
func TestSecurityNotListed(t *testing.T) {
	t.Parallel()
	_, b, _ := cycleBoard(t)
	is, err := b.Issues.New(t.Context(), issues.NewReq{Title: "None", Assign: []string{"status=in-review"}, Force: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.Act(t.Context(), CycleAct{Name: is.ID, Action: "security-look", Body: "x"}); err == nil || !strings.Contains(err.Error(), "[cycle] steps") {
		t.Errorf("no step: %v", err)
	}
}

package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Three agents hand an issue to each other from a terminal: one approves
// the plan of another, one sends the work back, and none signs off.
func TestCycleCommand(t *testing.T) {
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q", "-b", "main")
	for _, kv := range [][2]string{{"user.name", "ann"}, {"user.email", "ann@example.com"}, {"commit.gpgsign", "false"}} {
		gitIn(t, dir, "config", kv[0], kv[1])
	}
	commitIn(t, dir, map[string]string{".git-board.toml": `[experimental]
features = ["cycle"]
[fields.status]
single = true
options = ["backlog", "ready", "in-progress", "in-review", "qa", "done"]
[fields.risk]
single = true
options = ["low", "normal", "structural"]
[cycle]
plans = "plans"
`})
	t.Chdir(dir)
	t.Setenv("GIT_BOARD_AGENT", "")
	t.Setenv("GIT_BOARD_MODEL", "")
	ok := func(has string, args ...string) string {
		t.Helper()
		out, errs, code := run(t, args...)
		if code != 0 || !strings.Contains(out, has) {
			t.Fatalf("%v: exit %d, want %q in\n%s%s", args, code, has, out, errs)
		}
		return out
	}
	refused := func(has string, args ...string) {
		t.Helper()
		if out, errs, code := run(t, args...); code == 0 || !strings.Contains(errs, has) {
			t.Fatalf("%v: exit %d, want a refusal with %q\n%s%s", args, code, has, out, errs)
		}
	}
	ok("", "me", "--new")
	var made struct{ ID string }
	if err := json.Unmarshal([]byte(ok("", "new", "Save works", "status=ready", "-b", "## Done when\n- [ ] it saves\n- [ ] it loads\n", "--json")), &made); err != nil {
		t.Fatal(err)
	}
	id := made.ID
	ok("actions   set-risk", "cycle", id)
	refused("goes with an action", "cycle", id, "--risk", "low")
	refused("no cycle action", "cycle", id, "dance")
	refused("low, normal or structural", "cycle", id, "set-risk", "--risk", "huge")
	ok("risk normal", "cycle", id, "set-risk", "--risk", "normal")
	commitIn(t, dir, map[string]string{"plans/s.md": "---\nissue: " + id[:7] + "\nstatus: draft\n---\n# Plan\n"})
	ok("actions   approve-plan, return-plan", "cycle", id)

	t.Setenv("GIT_BOARD_AGENT", "reviewer")
	t.Setenv("GIT_BOARD_MODEL", "m2")
	ok("sent back by the reviewer agent (m2), for ann: Say what an empty file does.", "cycle", id, "return-plan", "-b", "Say what an empty file does.")
	ok("status in-progress", "cycle", id, "approve-plan")
	// a line comment, followed as the branch moves, answered and resolved
	gitIn(t, dir, "switch", "-q", "-c", "feat/"+id[:7]+"-save")
	commitIn(t, dir, map[string]string{"save.go": "package x\n\nfunc save() {}\n"})
	got := ok("save.go:3 by the reviewer agent (m2), for ann: It saves nothing.", "cycle", id, "review", "--path", "save.go", "--line", "3", "-b", "It saves nothing.")
	at := strings.Fields(got[strings.Index(got, "comment   "):])[1]
	commitIn(t, dir, map[string]string{"save.go": "package x\n\n// save\n\nfunc save() {}\n"})
	ok("save.go:5 by the reviewer agent (m2), for ann, 1 reply: It saves", "cycle", id, "review", "--reply-to", at, "-b", "Soon.", "--agent", "coder")
	ok("review    changes requested by the reviewer agent (m2), for ann: Not yet.", "cycle", id, "review", "--state", "request-changes", "-b", "Not yet.")
	commitIn(t, dir, map[string]string{"save.go": "package x\n\n// save\n\nfunc save() { write() }\n"})
	ok("since then: git diff ", "cycle", id)
	ok("-save  not pushed, author's move  +3 -0", "branch", id, "--list")
	refused("[create push list]", "branch", id, "--push", "--list")
	ok("save.go:3 by the reviewer agent (m2), for ann, the line changed since, 1 reply", "cycle", id)
	if got := ok("", "cycle", id, "resolve", "--comment", at); strings.Contains(got, "comment   ") {
		t.Errorf("a resolved comment stays in the list:\n%s", got)
	}
	ok("comment   "+at, "cycle", id, "resolve", "--comment", at, "--reopen")
	ok("", "cycle", id, "resolve", "--comment", at)

	// the security step, once the project lists it
	refused("[cycle] steps", "cycle", id, "security-look", "-b", "x")
	toml, err := os.ReadFile(".git-board.toml")
	if err != nil {
		t.Fatal(err)
	}
	with := strings.Replace(string(toml), "[cycle]\n", "[cycle]\nsteps = [\"risk\", \"plan\", \"tests\", \"code\", \"review\", \"security\", \"verify\"]\n", 1)
	if err := os.WriteFile(".git-board.toml", []byte(with), 0o644); err != nil {
		t.Fatal(err)
	}
	got = ok("high, open save.go:5: It writes anywhere.", "cycle", id, "security-finding", "--severity", "high", "--path", "save.go", "--line", "5", "-b", "It writes anywhere.")
	at = strings.Fields(got[strings.Index(got, "finding   "):])[1]
	ok("looked    the reviewer agent (m2), for ann at ", "cycle", id, "security-look", "-b", "Read save.go.")
	refused("a person accepts a finding", "cycle", id, "settle-finding", "--comment", at, "--state", "accepted", "-b", "Fine.")
	ok("high, fixed by the coder agent, for ann save.go:5", "cycle", id, "settle-finding", "--comment", at, "--state", "fixed", "--agent", "coder")
	ok("", "set", id, "status=qa", "--force")
	refused("a person signs off", "cycle", id, "signoff", "--why", "it is fine")
	out := filepath.Join(t.TempDir(), "out.txt")
	if err := os.WriteFile(out, []byte("ok, 12 tests\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ok("send-back", "cycle", id, "verify", "-F", out)
	ok("  2 [x]   it loads, by the qa agent, for ann", "cycle", id, "check", "--criterion", "2", "--agent", "qa")
	refused("from 1", "cycle", id, "check", "--criterion", "0")
	refused("needs a comment", "cycle", id, "send-back")
	if got := ok("status in-progress", "cycle", id, "send-back", "-b", "It does not save."); strings.Contains(got, "[x]") {
		t.Errorf("a criterion stays checked after a send back:\n%s", got)
	}

	var v struct {
		Step     int
		Evidence struct {
			PlanApproval struct {
				By    string
				Agent struct{ Role, Model string }
			} `json:"plan_approval"`
		}
	}
	if err := json.Unmarshal([]byte(ok("", "cycle", id, "--json")), &v); err != nil {
		t.Fatal(err)
	}
	if p := v.Evidence.PlanApproval; v.Step != 4 || p.By != "ann" || p.Agent.Role != "reviewer" || p.Agent.Model != "m2" {
		t.Errorf("--json: %+v", v)
	}
	// the person, for whom the agents ran, signs off
	t.Setenv("GIT_BOARD_AGENT", "")
	t.Setenv("GIT_BOARD_MODEL", "")
	ok("", "set", id, "status=qa", "--force")
	ok("done", "cycle", id, "signoff", "--why", "I looked at it myself")
}

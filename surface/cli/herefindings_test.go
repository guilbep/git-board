package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/domain/issues"
)

// The commands say what is only in this clone: cycle shows each finding
// and finds it by a short id, show and state count them, and nothing else
// of the issue has their text.
func TestFindingsOfThisClone(t *testing.T) {
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q", "-b", "main")
	for _, kv := range [][2]string{{"user.name", "ann"}, {"user.email", "ann@example.com"}, {"commit.gpgsign", "false"}} {
		gitIn(t, dir, "config", kv[0], kv[1])
	}
	commitIn(t, dir, map[string]string{".git-board.toml": `[experimental]
features = ["cycle"]
[fields.status]
single = true
options = ["ready", "in-progress", "in-review", "done"]
[cycle]
steps = ["code", "review", "security"]
`})
	t.Chdir(dir)
	t.Setenv("GIT_BOARD_AGENT", "")
	t.Setenv("GIT_BOARD_MODEL", "")
	ok := func(args ...string) string {
		t.Helper()
		out, errs, code := run(t, args...)
		if code != 0 {
			t.Fatalf("%v: exit %d\n%s%s", args, code, out, errs)
		}
		return out
	}
	ok("me", "--new")
	var made struct{ ID string }
	if err := json.Unmarshal([]byte(ok("new", "Safe", "status=in-review", "--json")), &made); err != nil {
		t.Fatal(err)
	}
	id := made.ID
	if out := ok("show", id) + ok("state"); strings.Contains(out, "only in this clone") {
		t.Fatalf("with none:\n%s", out)
	}
	entry := func(n, sev string) map[string]any {
		return map[string]any{"id": strings.Repeat(n, 40) + ":0", "author": "a1", "time": time.Now(), "body": "sEcReT " + n, "meta": map[string]string{"security:severity": sev}}
	}
	folder := filepath.Join(dir, ".git", "board", "security")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	keep := func(issue string, entries ...map[string]any) {
		t.Helper()
		data, _ := json.Marshal(entries)
		if err := os.WriteFile(filepath.Join(folder, issue+".json"), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	keep(id, entry("a", "high"), entry("b", "low"))
	gone := strings.Repeat("c", 40)
	keep(gone, entry("d", "low"))

	ok("cycle", id, "review", "--state", "approve", "-b", "Read.")
	out := ok("cycle", id)
	for _, has := range []string{"finding   aaaaaaa:0 high, open: sEcReT a\n          Only in this clone. Your team does not see it.\n", "finding   bbbbbbb:0 low", "merge     Others can merge without seeing this."} {
		if !strings.Contains(out, has) {
			t.Errorf("cycle: no %q in\n%s", has, out)
		}
	}
	// a short id finds the entry: the refusal is about its state
	if _, errs, code := run(t, "cycle", id, "settle-finding", "--comment", "bbbbbbb", "--state", "open"); code == 0 || !strings.Contains(errs, "open already") {
		t.Errorf("by a short id: %d %s", code, errs)
	}
	if out := ok("show", id); !strings.Contains(out, "\n2 security findings are only in this clone (git board cycle "+id[:8]+")\n") || strings.Contains(out, "sEcReT") {
		t.Errorf("show:\n%s", out)
	}
	if out := ok("state"); !strings.Contains(out, "findings   3 security findings are only in this clone (cccccccc: an issue the board no longer has, "+id[:8]+")\n") &&
		!strings.Contains(out, "findings   3 security findings are only in this clone ("+id[:8]+", cccccccc: an issue the board no longer has)\n") || strings.Contains(out, "sEcReT") {
		t.Errorf("state:\n%s", out)
	}
	if out := ok("show", id, "--json") + ok("show", id, "--md"); strings.Contains(out, "sEcReT") {
		t.Errorf("show --json, --md:\n%s", out)
	}

	keep(id)
	if _, errs, code := run(t, "cycle", id); code == 0 || !strings.Contains(errs, id+".json do not read") {
		t.Errorf("a broken file: %d %s", code, errs)
	}
	if out, errs, code := run(t, "show", id); code != 0 || !strings.Contains(out, "Safe") || !strings.Contains(errs, "warning: ") || !strings.Contains(errs, id+".json do not read") {
		t.Errorf("show with a broken file: %d %s\n%s", code, out, errs)
	}
	if out := ok("state"); !strings.Contains(out, id+".json do not read") {
		t.Errorf("the state with a broken file:\n%s", out)
	}
}

// publish-findings prints the whole text, and publishes when a person types
// the word in a terminal: not with another word, not for an agent or a
// script, and no flag answers for them.
func TestPublishFindingsCommand(t *testing.T) {
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q", "-b", "main")
	commitIn(t, dir, map[string]string{".git-board.toml": "[experimental]\nfeatures = [\"cycle\"]\n[cycle]\nsteps = [\"code\", \"review\", \"security\"]\n"})
	gitIn(t, dir, "config", "user.name", "ann")
	gitIn(t, dir, "config", "user.email", "ann@example.com")
	t.Chdir(dir)
	t.Setenv("GIT_BOARD_AGENT", "")
	t.Setenv("GIT_BOARD_MODEL", "")
	t.Setenv("GIT_BOARD_NO_PROMPT", "")
	ok := func(args ...string) string {
		t.Helper()
		out, errs, code := run(t, args...)
		if code != 0 {
			t.Fatalf("%v: exit %d\n%s%s", args, code, out, errs)
		}
		return out
	}
	ok("me", "--new")
	var made struct{ ID string }
	if err := json.Unmarshal([]byte(ok("new", "Safe", "--json")), &made); err != nil {
		t.Fatal(err)
	}
	id := made.ID
	const text = "The name goes to the shell.\n\n  run(name)"
	ok("cycle", id, "security-finding", "--severity", "high", "-b", text)
	file := filepath.Join(dir, ".git", "board", "security", id+".json")
	here := func() bool { _, err := os.Stat(file); return err == nil }

	if _, errs, code := run(t, "cycle", id, "publish-findings"); code != 2 || !strings.Contains(errs, "in a terminal") || strings.Contains(errs, "shell") {
		t.Errorf("a script: %d %s", code, errs)
	}
	for _, args := range [][]string{{"--agent", "coder"}, {"--model", "m1"}} {
		args = append([]string{"cycle", id, "publish-findings"}, args...)
		if _, errs, _ := run(t, args...); !strings.Contains(errs, "never an agent") {
			t.Errorf("%v: %s", args, errs)
		}
		if _, asked, code := prompted(t, "publish\n", args...); code == 0 || asked != "" || !here() {
			t.Errorf("%v at a terminal: %d %s", args, code, asked)
		}
	}
	t.Setenv("GIT_BOARD_AGENT", "coder")
	if _, asked, code := prompted(t, "publish\n", "cycle", id, "publish-findings", "--agent", ""); code == 0 || asked != "" || !here() {
		t.Errorf("an agent's session with an empty --agent: %d %s", code, asked)
	}
	t.Setenv("GIT_BOARD_AGENT", "")
	t.Setenv("GIT_BOARD_MODEL", "m1")
	if _, errs, code := run(t, "cycle", id, "publish-findings"); code == 0 || !strings.Contains(errs, "never an agent") || !here() {
		t.Errorf("a session that names a model: %d %s", code, errs)
	}
	t.Setenv("GIT_BOARD_MODEL", "")
	for _, answer := range []string{"", "\n", "y\n", "yes\n", "Publish\n"} {
		if _, _, code := prompted(t, answer, "cycle", id, "publish-findings"); code == 0 || !here() {
			t.Fatalf("%q published it", answer)
		}
	}
	out, asked, code := prompted(t, "publish\n", "cycle", id, "publish-findings")
	if code != 0 || here() || !strings.HasSuffix(out, "Published here. The next push or sync sends it.\n") {
		t.Fatalf("publish: %d\n%s%s", code, out, asked)
	}
	if !strings.HasPrefix(asked, "This problem is not fixed yet. Publishing tells everyone.\n") || !strings.Contains(asked, "**Security finding, high**\n\n"+text+"\n\nPublish this security finding?\nType publish to go on: ") {
		t.Errorf("what is asked:\n%s", asked)
	}
	if show := ok("show", id); !strings.Contains(show, "The name goes to the shell.") || strings.Contains(show, "only in this clone") {
		t.Errorf("show after it:\n%s", show)
	}
}

// A finding in the board that a sync holds back: cycle says that it waits,
// and publish-findings lets it go, as the page does.
func TestPublishABoardFindingCommand(t *testing.T) {
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q", "-b", "main")
	commitIn(t, dir, map[string]string{".git-board.toml": "[experimental]\nfeatures = [\"cycle\"]\n[cycle]\nsteps = [\"code\", \"review\", \"security\"]\n[forges.gh]\nkind = \"github\"\nhost = \"github.com\"\nproject = \"o/r\"\nsync = true\n"})
	gitIn(t, dir, "config", "user.name", "ann")
	gitIn(t, dir, "config", "user.email", "ann@example.com")
	t.Chdir(dir)
	for _, k := range []string{"GIT_BOARD_AGENT", "GIT_BOARD_MODEL", "GIT_BOARD_NO_PROMPT"} {
		t.Setenv(k, "")
	}
	b, err := app.Open(t.Context(), dir, app.Options{})
	if err != nil {
		t.Fatal(err)
	}
	me, err := b.People.New(t.Context(), "ann", "")
	if err != nil {
		t.Fatal(err)
	}
	b.Issues.Me = me.ID
	is, err := b.Issues.New(t.Context(), issues.NewReq{Title: "Safe"})
	if err == nil {
		_, _, err = b.Issues.CommentMeta(t.Context(), is.ID, "**Security finding, high**\n\nAn old hole.", map[string]string{"security:severity": "high"})
	}
	b.Close()
	if err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "config", "board.me", string(me.ID))
	// another one, only here: --comment takes the one it names
	if out, errs, code := run(t, "cycle", is.ID, "security-finding", "--severity", "low", "-b", "A new one."); code != 0 {
		t.Fatalf("security-finding: %d\n%s%s", code, out, errs)
	}
	out, _, _ := run(t, "cycle", is.ID, "--json")
	var v app.CycleView
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatal(err)
	}
	for _, f := range v.Evidence.Security.Findings {
		if !f.Here {
			continue
		}
		if _, asked, code := prompted(t, "publish\n", "cycle", is.ID, "publish-findings", "--comment", f.ID); code != 0 || !strings.Contains(asked, "A new one.") || strings.Contains(asked, "An old hole.") {
			t.Fatalf("one of two: %d\n%s", code, asked)
		}
	}
	const waits = "This finding is in the board. A sync holds it back from gh until you publish it, unless the forge is private. A git push may have sent it already."
	if out, errs, code := run(t, "cycle", is.ID); code != 0 || !strings.Contains(out, waits) || strings.Contains(out, "Only in this clone") {
		t.Fatalf("cycle: %d\n%s%s", code, out, errs)
	}
	out, asked, code := prompted(t, "publish\n", "cycle", is.ID, "publish-findings")
	if code != 0 || !strings.Contains(asked, "in the board already") || !strings.Contains(asked, "An old hole.") || strings.Contains(out, waits) {
		t.Fatalf("publish: %d\n%s%s", code, asked, out)
	}
	if _, errs, code := run(t, "cycle", is.ID, "publish-findings", "--comment", "x"); code == 0 {
		t.Errorf("no such one: %s", errs)
	}
}

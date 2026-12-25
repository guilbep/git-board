package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guilbep/git-board/app"
)

// import-findings reads a file or stdin, prints what it did and what each
// finding is, and refuses what is no scan; --json has the same. A finding
// is named by its short id, before it is published and after.
func TestImportFindingsCommand(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q", "-b", "main")
	commitIn(t, dir, map[string]string{".git-board.toml": "[experimental]\nfeatures = [\"cycle\"]\n[cycle]\nsteps = [\"code\", \"review\", \"security\"]\n"})
	gitIn(t, dir, "config", "user.name", "ann")
	gitIn(t, dir, "config", "user.email", "ann@example.com")
	t.Chdir(dir)
	for _, k := range []string{"GIT_BOARD_AGENT", "GIT_BOARD_MODEL", "GIT_BOARD_NO_PROMPT"} {
		t.Setenv(k, "")
	}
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
	gitIn(t, dir, "switch", "-q", "-c", "feat/"+id[:7]+"-safe")
	commitIn(t, dir, map[string]string{"save.go": "package x\nrun(name)\n"})
	const scan = `{"version": "2.1.0", "runs": [{"tool": {"driver": {"name": "Semgrep"}}, "results": [
		{"ruleId": "shell", "level": "error", "message": {"text": "The name goes\nto the shell."}, "locations": [{"physicalLocation": {"artifactLocation": {"uri": "save.go"}, "region": {"startLine": 2}}}]},
		{"ruleId": "old", "message": {"text": "Old."}, "locations": [{"physicalLocation": {"artifactLocation": {"uri": ".git-board.toml"}, "region": {"startLine": 2}}}]}]}]}`
	if err := os.WriteFile("results.sarif", []byte(scan), 0o600); err != nil {
		t.Fatal(err)
	}
	big := filepath.Join(t.TempDir(), "big.sarif")
	if err := os.WriteFile(big, make([]byte, 10<<20+1), 0o600); err != nil {
		t.Fatal(err)
	}
	for says, args := range map[string][]string{
		"takes the scan's file, or - for stdin": {"import-findings"},
		"no such file":                          {"import-findings", "gone.sarif"},
		"more than 10 MB":                       {"import-findings", big},
		"is not JSON at byte":                   {"import-findings", "save.go"},
		"the scan is its third argument":        {"import-findings", "results.sarif", "-F", "results.sarif"},
		"--all goes with import-findings":       {"security-look", "--all", "-b", "x"},
		"accepts between 1 and 2":               {"security-look", "results.sarif"},
	} {
		if _, errs, code := run(t, append([]string{"cycle", id}, args...)...); code != 2 && says != "no such file" || code == 0 || !strings.Contains(errs, says) || strings.Contains(errs, "package") {
			t.Errorf("%v: %d %s, want %q", args, code, errs, says)
		}
	}
	if _, _, code := prompted(t, scan, "cycle", id, "import-findings", "-"); code != 2 {
		t.Errorf("a terminal for stdin: %d", code)
	}

	root := newRoot()
	var out strings.Builder
	root.SetIn(strings.NewReader(scan))
	root.SetOut(&out)
	root.SetContext(ctx)
	if err := runRoot(root, []string{"cycle", id, "import-findings", "-", "--agent", "scanner"}); err != nil {
		t.Fatal(err)
	}
	for _, has := range []string{" high, open save.go:2: The name goes", "\n          Found by Semgrep, imported by the scanner agent, for ann\n",
		"\n1 new finding (1 high), 1 left out.\n  The high one holds the merge until it is fixed or accepted.\n  Left out: 1 on lines this issue did not change (--all takes it).\nKept only in this clone, because "} {
		if !strings.Contains(out.String(), has) {
			t.Errorf("no %q in\n%s", has, out.String())
		}
	}
	at := strings.Fields(out.String()[strings.Index(out.String(), "finding   "):])[1]
	ok("cycle", id, "settle-finding", "--comment", at, "--state", "fixed", "--agent", "coder")
	var v app.CycleView
	if err := json.Unmarshal([]byte(ok("cycle", id, "import-findings", "results.sarif", "--all", "--json")), &v); err != nil {
		t.Fatal(err)
	}
	if v.Import == nil || v.Import.New != 1 || v.Import.Known != 1 || v.Import.Says[1] != "Marked fixed, and the scan still reports it: "+at+" save.go:2" {
		t.Errorf("--json: %+v", v.Import)
	}
	const still = "\n          An agent marked this fixed, and Semgrep still reports it. A person confirms.\n"
	if out := ok("cycle", id); !strings.Contains(out, still) {
		t.Errorf("no %q in\n%s", still, out)
	}
	if out, asked, code := prompted(t, "publish\n", "cycle", id, "publish-findings"); code != 0 || !strings.Contains(asked, "```\nThe name goes\nto the shell.\n\nSemgrep, rule shell\n```") {
		t.Fatalf("publish: %d\n%s%s", code, out, asked)
	}
	if out := ok("cycle", id, "settle-finding", "--comment", at, "--state", "fixed"); strings.Contains(out, still) || !strings.Contains(out, at+" high, fixed by ann save.go:2") {
		t.Errorf("confirmed by its short id:\n%s", out)
	}
}

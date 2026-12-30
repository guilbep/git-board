package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/renderer/html"

	"github.com/guilbep/git-board/domain/cycle"
	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/tools/code"
	"github.com/guilbep/git-board/tools/sarif"
)

// hit is a result of a scan in a test.
type hit struct {
	rule, level, uri string
	line             int
	text, print      string
	more             string // JSON fields, each after a comma
}

// scanOf is a SARIF file of a tool with these results.
func scanOf(t testing.TB, tool string, hits ...hit) string {
	t.Helper()
	q := func(s string) string { data, _ := json.Marshal(s); return string(data) }
	var rs []string
	for _, h := range hits {
		s := `{"ruleId":` + q(h.rule) + `,"message":{"text":` + q(h.text) + `}` + h.more
		if h.level != "" {
			s += `,"level":` + q(h.level)
		}
		if h.print != "" {
			s += `,"partialFingerprints":{"line/v1":` + q(h.print) + `}`
		}
		if h.uri != "" {
			s += fmt.Sprintf(`,"locations":[{"physicalLocation":{"artifactLocation":{"uri":%s},"region":{"startLine":%d}}}]`, q(h.uri), h.line)
		}
		rs = append(rs, s+"}")
	}
	return `{"version":"2.1.0","runs":[{"tool":{"driver":{"name":` + q(tool) + `}},"results":[` + strings.Join(rs, ",") + `]}]}`
}

// importing does actions on an issue, and fails the test when one that
// must work does not.
type importing struct {
	t  testing.TB
	b  *Board
	id string
}

func (i importing) act(a CycleAct) CycleView {
	i.t.Helper()
	a.Name = i.id
	v, err := i.b.Act(i.t.Context(), a)
	if err != nil {
		i.t.Fatalf("%s: %v", a.Action, err)
	}
	return v
}

func (i importing) refused(a CycleAct, says string) {
	i.t.Helper()
	a.Name = i.id
	if _, err := i.b.Act(i.t.Context(), a); err == nil || !strings.Contains(err.Error(), says) {
		i.t.Errorf("%s: %v, want %q", a.Action, err, says)
	}
}

// says fails the test unless the import answered these lines.
func (i importing) says(v CycleView, want ...string) {
	i.t.Helper()
	if v.Import == nil || !slices.Equal(v.Import.Says, want) {
		i.t.Errorf("the import says:\n%+v\nwant\n%s", v.Import, strings.Join(want, "\n"))
	}
}

func findingAt(t testing.TB, v CycleView, path string, line int) cycle.Finding {
	t.Helper()
	if v.Evidence.Security != nil {
		for _, f := range v.Evidence.Security.Findings {
			if f.Path == path && f.Line == line {
				return f
			}
		}
	}
	t.Fatalf("no finding at %s:%d in %+v", path, line, v.Evidence.Security)
	return cycle.Finding{}
}

// One import after the other on one issue, each what a scan of its branch
// does: what is new and what is left out, twice, after lines moved, after
// an agent's fix and a person's; the merge waits for the person, before
// the entries are published and after.
func TestImportFindings(t *testing.T) {
	// TestAScanHoldsTheMerge is the quick one, in make ci
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	dir, b, id, first := secured(t)
	i := importing{t, b, id}
	shell := hit{rule: "go/shell", level: "error", uri: filepath.ToSlash(filepath.Join(dir, "a.go")), line: 2, text: "The name goes to the shell."}
	scan := scanOf(t, "Semgrep", shell,
		hit{rule: "go/pkg", level: "note", uri: "a.go", line: 1, text: "No package comment."},
		hit{rule: "x", uri: ".git-board.toml", line: 2, text: "Old."},
		hit{rule: "x", uri: "a.go", line: 2, text: "Silent.", more: `,"suppressions":[{"kind":"inSource"}]`},
		hit{rule: "x", uri: "../../etc/passwd", line: 2, text: "Far."},
		hit{rule: "x", text: "Everywhere."})
	v := i.act(CycleAct{Action: "import-findings", Scan: scan, Agent: "scanner"})
	i.says(v, "2 new findings (1 high, 1 low), 4 left out.", "The high one holds the merge until it is fixed or accepted.",
		"Left out: 1 on lines this issue did not change (--all takes it), 1 suppressed in the file, 1 not in this repository (--all takes it), 1 with no file (--all takes it).")
	if v.KeptHere == nil || !strings.HasPrefix(v.KeptHere.Says, "Kept only in this clone, because origin goes to a folder") {
		t.Errorf("kept: %+v", v.KeptHere)
	}
	f := findingAt(t, v, "a.go", 2)
	if !f.Here || f.Severity != "high" || f.State != "open" || f.Tool != "Semgrep" || f.Rule != "go/shell" || f.Commit != first ||
		f.Text != "The name goes to the shell.\n\nSemgrep, rule go/shell" || f.Found != "Found by Semgrep, imported by the scanner agent, for dev" {
		t.Errorf("the finding: %+v", f)
	}
	if n := len(v.Evidence.Security.Looks); n != 1 {
		t.Errorf("an import is no look: %d looks", n)
	}
	if v.SecurityLeft != "1 high security finding is open" {
		t.Errorf("the merge waits for %q", v.SecurityLeft)
	}
	th, err := b.Issues.Show(ctx, id)
	if err != nil || strings.Contains(fmt.Sprint(th.Events), "shell") {
		t.Errorf("the board has the finding, or does not read: %v", err)
	}

	// again: nothing is new
	i.says(i.act(CycleAct{Action: "import-findings", Scan: scan}), "No new finding, 2 already known, 4 left out.",
		"Left out: 1 on lines this issue did not change (--all takes it), 1 suppressed in the file, 1 not in this repository (--all takes it), 1 with no file (--all takes it).")

	// a line above moves it, an equal one below is one more
	second := commitFile(t, dir, "a.go", "package a\n\n  run( name )\nrun(name)\n")
	shell.uri, shell.line = "a.go", 3
	shell2 := shell
	shell2.line = 4
	v = i.act(CycleAct{Action: "import-findings", Scan: scanOf(t, "Semgrep", shell2, shell)})
	i.says(v, "1 new finding (1 high), 1 already known.", "The high one holds the merge until it is fixed or accepted.", "Not in this scan, left as it is: 1 finding of Semgrep.")
	two := findingAt(t, v, "a.go", 3) // the first in the file's order was matched by the count
	i.act(CycleAct{Action: "settle-finding", Comment: two.ID, State: "accepted", Body: "A tool of ours."})

	// an agent fixes it. A scan of the commit before proves nothing; one of
	// the same commit holds the merge
	commitFile(t, dir, "a.go", "package a\n\nrun(name)\n")
	shell.line = 3
	i.act(CycleAct{Action: "settle-finding", Comment: f.ID, State: "fixed", Agent: "coder"})
	i.act(CycleAct{Action: "security-look", Body: "Read a.go."})
	left := func(want string) CycleView {
		t.Helper()
		v, err := b.Cycle(ctx, id, "")
		if err != nil || v.SecurityLeft != want {
			t.Errorf("the merge waits for %q, %v; want %q", v.SecurityLeft, err, want)
		}
		return v
	}
	left("")
	short := f.ID[:7] + ":0"
	pkg := hit{rule: "go/pkg", level: "note", uri: "a.go", line: 1, text: "No package comment."}
	i.says(i.act(CycleAct{Action: "import-findings", Scan: scanOf(t, "Semgrep", shell, shell2, pkg), Commit: second}), "No new finding, 3 already known.",
		"Marked fixed at a later commit than the one scanned, so this scan says nothing of the fix: "+short+" a.go:3")
	left("")
	listed := []string{"No new finding, 2 already known.", "Marked fixed, and the scan still reports it: " + short + " a.go:3", "An agent marked it fixed: it holds the merge until a person confirms."}
	again := CycleAct{Action: "import-findings", Scan: scanOf(t, "Semgrep", shell, pkg), Agent: "scanner"}
	i.says(i.act(again), listed...)
	const waits = "an agent marked 1 high security finding fixed, and a scan still reports it: a person confirms"
	v = left(waits)
	if f := findingAt(t, v, "a.go", 2); f.State != "fixed" || f.Still != "An agent marked this fixed, and Semgrep still reports it. A person confirms." {
		t.Errorf("the finding: %+v", f)
	}
	i.says(i.act(again), listed...) // and it is recorded once
	if n := len(entriesOf(t, b.hereFindings(), id)); n != 7 {
		t.Errorf("%d entries are kept", n)
	}
	i.refused(CycleAct{Action: "merge"}, waits)
	i.refused(CycleAct{Action: "settle-finding", Comment: f.ID, State: "fixed", Agent: "coder"}, "a person confirms that a finding is fixed")
	i.refused(CycleAct{Action: "settle-finding", Comment: f.ID, State: "accepted", Body: "ok", Agent: "coder"}, "a person accepts")
	left(waits)

	// the same once all of it is published, and then a person confirms
	p, err := b.WhatToPublish(ctx, id, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(p.Lines(), "\n"), "Semgrep still reports it") {
		t.Errorf("what is published:\n%s", strings.Join(p.Lines(), "\n"))
	}
	for _, e := range p.Entries {
		if len(e.Also) > 0 {
			t.Errorf("the metadata tells more than the text: %q", e.Also)
		}
	}
	i.act(CycleAct{Action: "publish-findings", Shown: p.Shown})
	if n := len(entriesOf(t, b.hereFindings(), id)); n != 0 {
		t.Errorf("%d entries are still kept", n)
	}
	left(waits)
	i.says(i.act(again), listed...)
	if _, err := b.Issues.Undo(ctx, id, false); !errors.Is(err, issues.ErrCantUndo) {
		t.Errorf("undone: %v", err)
	}
	i.act(CycleAct{Action: "settle-finding", Comment: f.ID, State: "fixed"})
	v = left("")
	if f := findingAt(t, v, "a.go", 2); f.Still != "" || f.SettledAgent != nil {
		t.Errorf("confirmed: %+v", f)
	}
	// a person's word stays, and the answer still says it: one result is the
	// accepted one, the other this
	i.says(i.act(CycleAct{Action: "import-findings", Scan: scanOf(t, "Semgrep", shell, shell, pkg)}), "No new finding, 3 already known.", listed[1])
	left("")
}

// A high finding of a scan holds the merge, and still does when an agent
// marks it fixed and the scan reports it again.
func TestAScanHoldsTheMerge(t *testing.T) {
	t.Parallel()
	_, b, id, _ := secured(t)
	i := importing{t, b, id}
	scan := CycleAct{Action: "import-findings", Scan: scanOf(t, "Semgrep", hit{rule: "go/shell", level: "error", uri: "a.go", line: 2, text: "The name goes to the shell."})}
	v := i.act(scan)
	if v.SecurityLeft != "1 high security finding is open" {
		t.Errorf("the merge waits for %q", v.SecurityLeft)
	}
	i.act(CycleAct{Action: "settle-finding", Comment: findingAt(t, v, "a.go", 2).ID, State: "fixed", Agent: "coder"})
	i.act(scan)
	i.refused(CycleAct{Action: "merge"}, "an agent marked 1 high security finding fixed, and a scan still reports it: a person confirms")
}

// What an import refuses writes nothing, and says it without the file's
// words.
func TestImportRefused(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	dir, b, id, head := secured(t)
	i := importing{t, b, id}
	base := gitT(t, dir, "rev-parse", "dev")
	const secret = "zqsecretqz"
	one := hit{rule: secret, uri: "a.go", line: 2, text: secret}
	at := func(commit string) string {
		return strings.Replace(scanOf(t, "T", one), `"results"`, `"versionControlProvenance":[{"revisionId":"`+commit+`"}],"results"`, 1)
	}
	var many []hit
	for n := range 101 {
		many = append(many, hit{rule: secret + fmt.Sprint(n%2), uri: "a.go", line: 2, text: secret})
	}
	gitT(t, dir, "switch", "-q", "dev")
	other := commitFile(t, dir, "b.go", "package b\n")
	for name, tc := range map[string]struct {
		a    CycleAct
		says string
	}{
		"no file":                    {CycleAct{}, "SARIF"},
		"not JSON":                   {CycleAct{Scan: secret}, "not JSON"},
		"too big":                    {CycleAct{Scan: strings.Repeat(" ", 10<<20+1)}, "more than 10 MB"},
		"too many":                   {CycleAct{Scan: scanOf(t, "T", many...)}, "101 new findings, of 2 rules (51, 50): one import takes 100"},
		"another commit in the file": {CycleAct{Scan: at(other)}, "say which one was scanned with --commit"},
		"the base's commit":          {CycleAct{Scan: at(base)}, "say which one was scanned with --commit"},
		"no commit in the file":      {CycleAct{Scan: at(secret)}, "say which one was scanned with --commit"},
		"another commit":             {CycleAct{Scan: at(head), Commit: other}, "is not on the issue's branch"},
		"an option for a commit":     {CycleAct{Scan: at(head), Commit: "--all"}, "is not on the issue's branch"},
	} {
		tc.a.Action, tc.a.Name = "import-findings", id
		_, err := b.Act(ctx, tc.a)
		if err == nil || !strings.Contains(err.Error(), tc.says) || Code(err) != "invalid" {
			t.Errorf("%s: %v, want %q", name, err, tc.says)
		} else if strings.Contains(err.Error(), secret) {
			t.Errorf("%s: the error has the file's words: %v", name, err)
		}
	}
	if _, err := b.Act(Elsewhere(ctx), CycleAct{Action: "import-findings", Name: id, Scan: at(head)}); Code(err) != "forbidden" || !strings.Contains(err.Error(), "nothing was recorded") {
		t.Errorf("from another machine: %v", err)
	}
	is, err := b.Issues.New(ctx, issues.NewReq{Title: "No branch", Assign: []string{"status=in-review"}, Force: true})
	if err != nil {
		t.Fatal(err)
	}
	importing{t, b, is.ID}.refused(CycleAct{Action: "import-findings", Scan: at(head)}, "no branch names this issue yet")
	if n := len(entriesOf(t, b.hereFindings(), id)); n != 0 {
		t.Errorf("%d entries were written", n)
	}
	// the commit that the file names, and one hundred
	v := i.act(CycleAct{Action: "import-findings", Scan: strings.Replace(scanOf(t, "T", many[:100]...), `"results"`, `"versionControlProvenance":[{"revisionId":"`+head[:12]+`"}],"results"`, 1)})
	if v.Import.New != 100 || len(v.Evidence.Security.Findings) != 100 {
		t.Errorf("one hundred: %+v", v.Import)
	}
	// line 1 is the whole file's, which the branch changed; line 2 is itself
	gitT(t, dir, "switch", "-q", "feat/"+id[:7]+"-safe")
	toml, err := os.ReadFile(filepath.Join(dir, ".git-board.toml"))
	if err != nil {
		t.Fatal(err)
	}
	commitFile(t, dir, ".git-board.toml", string(toml)+"# more\n")
	if v = i.act(CycleAct{Action: "import-findings", Scan: scanOf(t, "T2", hit{uri: ".git-board.toml", line: 1, text: "m"}, hit{uri: ".git-board.toml", line: 2, text: "m"})}); v.Import.New != 1 || v.Import.Left != 1 {
		t.Errorf("a whole file: %+v", v.Import)
	}
}

// What tells two results apart, and what makes them one.
func TestImportIdentity(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	dir, b, id, _ := secured(t)
	i := importing{t, b, id}
	run := func(tool string, hits ...hit) *Imported {
		t.Helper()
		return i.act(CycleAct{Action: "import-findings", Scan: scanOf(t, tool, hits...), All: true}).Import
	}
	const mark, mark2 = "0123456789abcdef", "fedcba9876543210"
	commitFile(t, dir, "eq.go", "x\ny\nrun(a)\nz\nrun(a)\nrun( a )\n")
	eq := func(line int, print string) hit {
		return hit{rule: "r", uri: "eq.go", line: line, text: "m", print: print}
	}
	for _, step := range []struct {
		name       string
		tool       string
		hits       []hit
		fresh, had int
	}{
		{"two equal lines", "T", []hit{eq(3, ""), eq(5, "")}, 2, 0},
		{"three of them", "T", []hit{eq(3, ""), eq(5, ""), eq(6, "")}, 1, 2},
		{"two of them again", "T", []hit{eq(5, ""), eq(6, "")}, 0, 2},
		{"another tool", "T2", []hit{eq(3, "")}, 1, 0},
		{"another rule", "T", []hit{{rule: "r2", uri: "eq.go", line: 3, text: "m"}}, 1, 0},
		{"another file", "T", []hit{{rule: "r", uri: "a.go", line: 2, text: "m"}}, 1, 0},
		{"another line", "T", []hit{eq(1, mark)}, 1, 0},
		{"another line, the same fingerprint", "T", []hit{eq(2, mark)}, 0, 1},
		{"another line, another fingerprint", "T", []hit{eq(2, mark2)}, 1, 0},
		{"a line past the end, by its message, as the first line", "T", []hit{eq(99, "")}, 0, 1},
		{"another message there", "T", []hit{{rule: "r", uri: "eq.go", line: 99, text: "m3"}}, 1, 0},
		{"the same", "T", []hit{{rule: "r", uri: "eq.go", line: 98, text: "m3"}}, 0, 1},
		{"the first line of a lock file", "T", []hit{{rule: "dep", uri: "eq.go", line: 1, text: "left-pad"}}, 1, 0},
		{"another package there", "T", []hit{{rule: "dep", uri: "eq.go", line: 1, text: "openssl"}, {rule: "dep", uri: "eq.go", line: 1, text: "left-pad"}}, 1, 1},
		{"no file, by its message", "T", []hit{{rule: "r", text: "m"}, {rule: "r", text: "m2"}}, 2, 0},
		{"the same with a file that is not here", "T", []hit{{rule: "r", text: "m"}, {rule: "r", uri: "/src/gone.go", line: 3, text: "m"}}, 1, 1},
		{"it again", "T", []hit{{rule: "r", uri: "/src/gone.go", line: 7, text: "m"}}, 0, 1},
	} {
		if got := run(step.tool, step.hits...); got.New != step.fresh || got.Known != step.had {
			t.Errorf("%s: %d new, %d known", step.name, got.New, got.Known)
		}
	}
	v, err := b.Cycle(ctx, id, "")
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, f := range v.Evidence.Security.Findings {
		if ids[f.ID] || !entryID.MatchString(f.ID) {
			t.Errorf("the id %s, twice or odd", f.ID)
		}
		ids[f.ID] = true
		if strings.Contains(f.Text, "gone.go") != (f.Text == "m\n\nIn /src/gone.go, which is not in this repository.\n\nT, rule r") {
			t.Errorf("the file that is not here: %q", f.Text)
		}
	}
	// no name of the scan is here: said first
	if says := run("T3", hit{rule: "r", uri: "/src/gone.go", line: 7, text: "m"}).Says; says[0] != "No file of this scan is in this repository, as /src/gone.go. A scan made in a container has other folders." {
		t.Errorf("nothing matches: %q", says)
	}

	// two at once add each once
	var wg sync.WaitGroup
	before := len(ids) + 1
	scan := scanOf(t, "Both", eq(3, ""), eq(5, ""))
	for range 2 {
		wg.Go(func() {
			if _, err := b.Act(ctx, CycleAct{Name: id, Action: "import-findings", Scan: scan}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if n := len(entriesOf(t, b.hereFindings(), id)); n != before+2 {
		t.Errorf("two imports at once: %d entries, want %d", n, before+2)
	}

	// of two equal lines, one accepted and one an agent marked fixed, the
	// one that is still reported is the one nobody confirmed
	f := v.Evidence.Security.Findings
	i.act(CycleAct{Action: "settle-finding", Comment: f[0].ID, State: "accepted", Body: "ok"})
	i.act(CycleAct{Action: "settle-finding", Comment: f[1].ID, State: "fixed", Agent: "coder"})
	i.act(CycleAct{Action: "settle-finding", Comment: f[2].ID, State: "fixed"})
	if v = i.act(CycleAct{Action: "import-findings", Scan: scanOf(t, "T", eq(3, ""))}); v.Evidence.Security.Findings[1].Still != "An agent marked this fixed, and T still reports it." {
		t.Errorf("one of three: %+v", v.Import)
	}
	// after another commit it is recorded no second time
	was := len(entriesOf(t, b.hereFindings(), id))
	commitFile(t, dir, "b.go", "package b\n")
	i.act(CycleAct{Action: "import-findings", Scan: scanOf(t, "T", eq(3, ""))})
	if n := len(entriesOf(t, b.hereFindings(), id)); n != was {
		t.Errorf("recorded again: %d entries, %d before", n, was)
	}
	// a commit that is on no branch does not make the scan an older one
	tree := gitT(t, dir, "rev-parse", "HEAD^{tree}")
	loose := gitT(t, dir, "commit-tree", "-p", "HEAD", "-m", "x", tree)
	i.act(CycleAct{Action: "settle-finding", Comment: f[3].ID, State: "fixed", Agent: "coder", Commit: loose})
	if v = i.act(CycleAct{Action: "import-findings", Scan: scanOf(t, f[3].Tool, eq(3, ""))}); findingOf(v, f[3].ID).Still == "" {
		t.Errorf("fixed at a loose commit: %+v", v.Import)
	}
	// and what does not read says so
	if err := os.WriteFile(b.hereFindings().Where(id), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	i.refused(CycleAct{Action: "import-findings", Scan: scan}, "do not read")
}

func findingOf(v CycleView, id string) cycle.Finding {
	for _, f := range v.Evidence.Security.Findings {
		if f.ID == id {
			return f
		}
	}
	return cycle.Finding{}
}

// An agent that tells the scanner to ignore a finding, and marks it fixed,
// did not fix it: the scan's file still has it, and a high one waits for a
// person. The comment that says so can change the line itself.
func TestImportOfAnIgnoredResult(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	dir, b, id, _ := secured(t)
	i := importing{t, b, id}
	const in, out = `,"suppressions":[{"kind":"inSource"}]`, `,"suppressions":[{"kind":"external","status":"accepted"}]`
	at := func(rule string, line int, more string) hit {
		return hit{rule: rule, level: "error", uri: "ig.go", line: line, text: "m", more: more}
	}
	commitFile(t, dir, "ig.go", "run(a)\nrun(b)\nrun(c)\nrun(d)\n")
	v := i.act(CycleAct{Action: "import-findings", Scan: scanOf(t, "Semgrep", at("r", 1, ""), at("r", 2, ""), at("r", 3, ""), at("r", 4, ""))})
	var ids []string
	for n := range 4 {
		ids = append(ids, findingAt(t, v, "ig.go", n+1).ID)
	}
	settle := func(n int, state, agent string) {
		i.act(CycleAct{Action: "settle-finding", Comment: ids[n], State: state, Agent: agent, Body: "ok"})
	}
	settle(0, "fixed", "coder")
	settle(1, "fixed", "coder")
	settle(2, "fixed", "")
	head := commitFile(t, dir, "ig.go", "run(a) // nosemgrep\nrun(b)\nrun(c)  # nosemgrep\nrun(d) // nosemgrep\nrun(e) // nosemgrep\n")
	scan := scanOf(t, "Semgrep", at("r", 1, in), at("r", 2, out), at("r", 3, in), at("r", 4, in), at("r", 5, in), at("r2", 1, in))
	i.act(CycleAct{Action: "security-look", Body: "Read."})
	short := func(n int) string { return ids[n][:7] + ":0" }
	v = i.act(CycleAct{Action: "import-findings", Scan: scan, Agent: "scanner"})
	i.says(v, "No new finding, 2 already known, 4 left out.", "Left out: 4 suppressed in the file.",
		"Marked fixed, and the scan still finds it: "+short(0)+" ig.go:1. The code tells the scanner to ignore it.", "An agent marked it fixed: it holds the merge until a person confirms.",
		"Marked fixed, and the scan still finds it: "+short(1)+" ig.go:2. The scanner was told to ignore it.", "An agent marked it fixed: it holds the merge until a person confirms.")
	for n, want := range []string{
		"An agent marked this fixed, and Semgrep still finds it: the code tells the scanner to ignore it. A person confirms.",
		"An agent marked this fixed, and Semgrep still finds it: the scanner was told to ignore it. A person confirms.", "", ""} {
		if f := findingOf(v, ids[n]); f.Still != want || f.State != []string{"fixed", "fixed", "fixed", "open"}[n] {
			t.Errorf("finding %d: %s, %q", n, f.State, f.Still)
		}
	}
	settle(3, "accepted", "")
	if v, err := b.Cycle(ctx, id, ""); err != nil || v.SecurityLeft != "agents marked 2 high security findings fixed, and a scan still finds them: a person confirms" || v.Evidence.Head != head {
		t.Errorf("the merge waits for %q, %v", v.SecurityLeft, err)
	}
	settle(0, "fixed", "")
	settle(1, "fixed", "")
	if v, err := b.Cycle(ctx, id, ""); err != nil || v.SecurityLeft != "" {
		t.Errorf("confirmed, the merge waits for %q, %v", v.SecurityLeft, err)
	}
}

// scans are the runs of several files' texts in one.
func scans(files ...string) string {
	var runs []string
	for _, f := range files {
		_, r, _ := strings.Cut(f, `"runs":[`)
		runs = append(runs, r[:strings.LastIndex(r, "]")])
	}
	return `{"version":"2.1.0","runs":[` + strings.Join(runs, ",") + `]}`
}

// A result worse than what is known of it is a new finding, which holds the
// merge, whatever was said of the other; one less bad changes nothing.
func TestImportOfAWorseResult(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	_, b, id, _ := secured(t)
	i := importing{t, b, id}
	at := func(level string) string {
		return scanOf(t, "Semgrep", hit{rule: "r", level: level, uri: "a.go", line: 2, text: "m"})
	}
	i.act(CycleAct{Action: "security-look", Body: "Read."})
	const again = "1 of them was known as less bad. This scan says it is worse, so it is a new finding."
	v := i.act(CycleAct{Action: "import-findings", Scan: at("note")})
	low := findingAt(t, v, "a.go", 2).ID
	i.act(CycleAct{Action: "settle-finding", Comment: low, State: "accepted", Body: "ok"})
	v = i.act(CycleAct{Action: "import-findings", Scan: at("warning")})
	i.says(v, "1 new finding (1 medium).", again)
	v = i.act(CycleAct{Action: "import-findings", Scan: at("error")})
	i.says(v, "1 new finding (1 high).", "The high one holds the merge until it is fixed or accepted.", again)
	if v.SecurityLeft != "1 high security finding is open" || findingOf(v, low).State != "accepted" {
		t.Errorf("the merge waits for %q", v.SecurityLeft)
	}
	for _, level := range []string{"error", "note"} {
		if v = i.act(CycleAct{Action: "import-findings", Scan: at(level)}); v.Import.New != 0 || v.Import.Known != 1 || v.SecurityLeft != "1 high security finding is open" {
			t.Errorf("%s again: %+v, %q", level, v.Import, v.SecurityLeft)
		}
	}
}

// What a run says is told once, though two runs of the file say it; and a
// file that .gitattributes keeps out of diffs has its lines all the same.
func TestImportOfTwoRunsAndAHiddenFile(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	dir, b, id, _ := secured(t)
	i := importing{t, b, id}
	const odd = "a\u202eog.b"
	commitFile(t, dir, ".gitattributes", "*.go -diff\n")
	commitFile(t, dir, odd, "x\nrun(b)\n")
	one := scanOf(t, "T", hit{rule: "r", level: "error", uri: "a.go", line: 2, text: "m"}, hit{rule: "r", uri: url.PathEscape(odd), line: 2, text: "m"})
	v := i.act(CycleAct{Action: "import-findings", Scan: scans(one, one)})
	i.says(v, "2 new findings (1 high, 1 medium), 2 left out.", "The high one holds the merge until it is fixed or accepted.", "Left out: 2 said by two scans of the file.")
	f := findingAt(t, v, "", 0)
	if strings.Contains(fmt.Sprintf("%+v", f), "\u202e") || !strings.Contains(f.Text, "whose name has characters that are not shown here") {
		t.Errorf("the odd name: %+v", f)
	}
	if v = i.act(CycleAct{Action: "import-findings", Scan: scans(one, one)}); v.Import.New != 0 || v.Import.Known != 2 {
		t.Errorf("again: %+v", v.Import)
	}
}

// A result that the scanner calls no problem is still found; one of a check
// that passed is not.
func TestImportOfASkippedResult(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	dir, b, id, _ := secured(t)
	i := importing{t, b, id}
	commitFile(t, dir, "k.go", "x\nrun(a)\nrun(b)\nrun(c)\nrun(d)\n")
	more := []string{`,"kind":"informational"`, "", `,"kind":"pass"`, `,"kind":"notApplicable"`}
	hits := func(skipped bool) (out []hit) {
		for n, m := range more {
			h := hit{rule: "r", level: "error", uri: "k.go", line: n + 2, text: "m"}
			if skipped {
				if h.more = m; m == "" {
					h.level = "none"
				}
			}
			out = append(out, h)
		}
		return out
	}
	v := i.act(CycleAct{Action: "import-findings", Scan: scanOf(t, "T", hits(false)...)})
	var ids []string
	for n := range more {
		ids = append(ids, findingAt(t, v, "k.go", n+2).ID)
		i.act(CycleAct{Action: "settle-finding", Comment: ids[n], State: "fixed", Agent: "coder"})
	}
	v = i.act(CycleAct{Action: "import-findings", Scan: scanOf(t, "T", hits(true)...)})
	if v.Import.Known != 2 || v.Import.Left != 2 || !slices.Contains(v.Import.Says, "Left out: 2 checks that passed.") {
		t.Errorf("%+v", v.Import)
	}
	for n, id := range ids {
		want := ""
		if n < 2 {
			want = "An agent marked this fixed, and T still finds it, and calls it no problem now. A person confirms."
		}
		if f := findingOf(v, id); f.Still != want {
			t.Errorf("%s: %q", hits(true)[n].more, f.Still)
		}
	}
}

// Of two equal lines, one passed and one suppressed, the finding is the
// suppressed one's, whichever the file says first.
func TestImportOfAPassAndASuppressedResult(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	dir, b, id, _ := secured(t)
	i := importing{t, b, id}
	commitFile(t, dir, "k.go", "x\nrun(a)\nrun(a)\n")
	at := func(line int, more string) hit {
		return hit{rule: "r", level: "error", uri: "k.go", line: line, text: "m", more: more}
	}
	f := findingAt(t, i.act(CycleAct{Action: "import-findings", Scan: scanOf(t, "T", at(2, ""))}), "k.go", 2)
	i.act(CycleAct{Action: "settle-finding", Comment: f.ID, State: "fixed", Agent: "coder"})
	v := i.act(CycleAct{Action: "import-findings", Scan: scanOf(t, "T", at(2, `,"kind":"pass"`), at(3, `,"suppressions":[{"kind":"inSource"}]`))})
	if findingOf(v, f.ID).Still == "" || v.Import.Says[1] != "Left out: 1 check that passed." {
		t.Errorf("%+v", v.Import)
	}
}

// The key of the clone's hashes is kept as the findings are: a link in its
// place is refused, and the rights others have on it are taken.
func TestScanKeyIsPrivate(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	if runtime.GOOS == "windows" {
		t.Skip("no rights there")
	}
	t.Parallel()
	ctx := t.Context()
	_, b, _, _ := secured(t)
	if key, err := b.securityFolder().scanKey(ctx, false); key != nil || err != nil {
		t.Fatalf("none was made yet: %x, %v", key, err)
	}
	made, err := b.securityFolder().scanKey(ctx, true)
	if err != nil || len(made) != 32 {
		t.Fatalf("%x, %v", made, err)
	}
	path := filepath.Join(b.securityFolder().dir, "scan.key")
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if key, err := b.securityFolder().scanKey(ctx, true); err != nil || !slices.Equal(key, made) {
		t.Errorf("read again: %x, %v", key, err)
	}
	if st, err := os.Stat(path); err != nil || st.Mode().Perm() != 0o600 {
		t.Errorf("its rights: %v, %v", st.Mode(), err)
	}
	other := filepath.Join(t.TempDir(), "k")
	if err := os.Rename(path, other); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, path); err != nil {
		t.Fatal(err)
	}
	if key, err := b.securityFolder().scanKey(ctx, true); err == nil {
		t.Errorf("a link was followed: %x", key)
	}
}

// 3,000 results on one line of 2 MB: its text is worked out once, which
// the memory it takes says: 36 MB, not a few for each result. A file too
// large to read keeps the scan's line. Serial: the count is the process's.
func TestImportOfALongLine(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	dir, b, _, _ := secured(t)
	commitFile(t, dir, "big.bin", strings.Repeat("0123456789abcde\n", code.MaxText/16+1))
	commit := commitFile(t, dir, "min.js", "x\n"+strings.Repeat("run( a );//", 2<<20/11)+"\n")
	run := sarif.Run{Tool: "T"}
	for n := range 3000 {
		run.Results = append(run.Results, sarif.Result{Rule: fmt.Sprint(n % 7), Message: "m", Severity: "high", Skip: sarif.Suppressed, Files: []string{"min.js"}, Line: 2, End: 2})
	}
	run.Results = append(run.Results, sarif.Result{Rule: "r", Message: "m", Severity: "high", Files: []string{"big.bin"}, Line: 7, End: 7})
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	got, err := b.placeResults(t.Context(), commit, []sarif.Run{run})
	runtime.ReadMemStats(&after)
	if err != nil {
		t.Fatal(err)
	}
	if mb := (after.TotalAlloc - before.TotalAlloc) >> 20; mb > 400 {
		t.Errorf("%d MB allocated for a line of 2: its text is worked out for each result", mb)
	}
	if x := got[0]; len(x.starts) != 10 || x.prints[0] != got[7].prints[0] || x.prints[0] == got[1].prints[0] {
		t.Errorf("the long line: %+v", x)
	}
	if x := got[3000]; x.path != "big.bin" || x.Line != 7 || x.prints[0] != hashed("message", "T", "r", "big.bin", hashed("m"))[:32] {
		t.Errorf("the large file: %+v", x)
	}
}

// What is published has no hash that a guess of the line would give, and
// this clone still knows the finding. An import cut between its two places
// is repaired by the next one.
func TestImportAfterPublishing(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	dir, b, id, _ := secured(t)
	i := importing{t, b, id}
	hits := []hit{{rule: "r", level: "error", uri: "a.go", line: 2, text: "m", print: "0123456789abcdef"}}
	v := i.act(CycleAct{Action: "import-findings", Scan: scanOf(t, "T", hits...)})
	f := findingAt(t, v, "a.go", 2)
	plain := hashed("text", "T", "r", "a.go", hashed("run(name)"))[:32]
	print := hashed("print", "T", "r", "a.go", "line/v1", "0123456789abcdef")[:32]
	noGuess := func(where, text string) {
		t.Helper()
		for _, g := range []string{plain, print, importID(id, plain, 0)[:40]} {
			if strings.Contains(text, g) {
				t.Errorf("%s has a hash of the line", where)
			}
		}
	}
	noGuess("this clone's file", fmt.Sprintf("%+v", entriesOf(t, b.hereFindings(), id)))
	p, err := b.WhatToPublish(ctx, id, "")
	if err != nil {
		t.Fatal(err)
	}
	i.act(CycleAct{Action: "publish-findings", Shown: p.Shown})
	th, err := b.Issues.Show(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	board := fmt.Sprintf("%+v", th)
	noGuess("the board", board)
	if !strings.Contains(board, "security:tool") || strings.Contains(board, "security:prints") {
		t.Error("the board has the prints, or not the finding")
	}
	i.act(CycleAct{Action: "settle-finding", Comment: f.ID, State: "fixed", Agent: "coder"})

	// the finding here is written, the word on the published one is not
	commitFile(t, dir, "c.go", "x\nrun(c)\n")
	hits = append(hits, hit{rule: "r", uri: "c.go", line: 2, text: "m"})
	scan := CycleAct{Name: id, Action: "import-findings", Scan: scanOf(t, "T", hits...)}
	lock := filepath.Join(dir, ".git", "refs", "board", "issue", id+".lock")
	if err := os.MkdirAll(filepath.Dir(lock), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lock, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Act(ctx, scan); err == nil {
		t.Fatal("the board took a write")
	}
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	if n := len(entriesOf(t, b.hereFindings(), id)); n != 1 {
		t.Fatalf("%d entries are kept here", n)
	}
	for range 2 {
		v = i.act(scan)
		if v.Import.New != 0 || v.Import.Known != 2 || findingOf(v, f.ID).Still == "" {
			t.Errorf("repaired: %+v, %+v", v.Import, findingOf(v, f.ID))
		}
	}
}

// hostile is a text that tries to leave its block of code.
const hostile = "ok\r\n```\n````\n![p](https://evil.example/x.png)\n<img src=x onerror=alert(1)>\n@everyone closes #1 [a](javascript:x)\n~~~\n</code></pre>\n\x1b[2J\u202etxt"

// Where the team alone reads the board, the findings go there, each a
// comment whose text stays in its block of code; and what a scan still
// reports holds the merge from there too.
func TestImportIntoAPrivateBoard(t *testing.T) { // swaps OpenForge: serial
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	ctx := t.Context()
	dir, b, id, _ := secured(t)
	asked := placesOf(t, map[string]forge.Visibility{"o/private": forge.Private})
	gitT(t, dir, "remote", "set-url", "origin", "https://github.com/o/private.git")
	i := importing{t, b, id}
	bad := hit{rule: "r\n```\n@all", level: "error", uri: "a.go", line: 2, text: hostile, more: `,"properties":{"security-severity":"8"}`}
	scan := scanOf(t, "T `x`", bad, hit{rule: "r2", uri: "a.go", line: 2, text: "m"})
	v := i.act(CycleAct{Action: "import-findings", Scan: scan})
	if v.KeptHere != nil || v.Import.New != 2 || len(entriesOf(t, b.hereFindings(), id)) != 0 {
		t.Fatalf("kept here: %+v, %+v", v.KeptHere, v.Import)
	}
	if n := asked.Load(); n != 1 {
		t.Errorf("the forge was asked %d times", n)
	}
	f := findingAt(t, v, "a.go", 2)
	if f.Here || !entryID.MatchString(f.ID) || strings.ContainsAny(f.Text, "\x1b\u202e\r") || !strings.Contains(f.Text, "\n```\n````\n![p]") || !strings.HasSuffix(f.Text, "T `x`, rule r ``` @all") {
		t.Errorf("the finding: %+v", f)
	}
	fenced := func() {
		t.Helper()
		th, err := b.Issues.Show(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, e := range th.Events {
			if !strings.Contains(e.Meta["security:tool"]+e.Body, "T `x`") && !strings.Contains(e.Body, "ok") {
				continue
			}
			n++
			if out := outsideCode(e.Body); regexp.MustCompile(`[@!#\[]|<[^>]*(img|script|href|h\d)|ok|evil`).MatchString(out) {
				t.Errorf("out of its block:\n%s\nis in\n%s", out, e.Body)
			}
		}
		if n < 2 {
			t.Errorf("%d comments", n)
		}
	}
	fenced()
	if v = i.act(CycleAct{Action: "import-findings", Scan: scan}); v.Import.New != 0 || v.Import.Known != 2 {
		t.Errorf("again: %+v", v.Import)
	}
	i.act(CycleAct{Action: "settle-finding", Comment: f.ID, State: "fixed", Agent: "coder"})
	v = i.act(CycleAct{Action: "import-findings", Scan: scan, Agent: "scanner"})
	if !strings.HasPrefix(v.SecurityLeft, "an agent marked 1 high") || len(entriesOf(t, b.hereFindings(), id)) != 0 {
		t.Errorf("still reported: %q", v.SecurityLeft)
	}
	fenced()
	if _, err := b.Issues.Undo(ctx, id, true); !errors.Is(err, issues.ErrCantUndo) || !strings.Contains(err.Error(), "still reports") {
		t.Errorf("undone: %v", err)
	}
	// from another machine too, and on the Work page
	far, err := b.Cycle(Elsewhere(ctx), id, "")
	if err != nil || far.SecurityLeft != v.SecurityLeft {
		t.Errorf("from another machine: %q, %v", far.SecurityLeft, err)
	}
	g, err := b.Work(ctx, "", true)
	if err != nil || !strings.Contains(fmt.Sprintf("%+v", g), "confirm that the high security findings are fixed") {
		t.Errorf("the Work page: %+v, %v", g, err)
	}
	i.act(CycleAct{Action: "settle-finding", Comment: f.ID, State: "fixed"})
	if v, err = b.Cycle(ctx, id, ""); err != nil || v.SecurityLeft != "" {
		t.Errorf("confirmed: %q, %v", v.SecurityLeft, err)
	}
	fenced()
}

// outsideCode is what a comment shows besides its code, as HTML: written
// with links for what looks like one, and with the HTML of the text left in.
func outsideCode(md string) string {
	var b strings.Builder
	if err := goldmark.New(goldmark.WithExtensions(extension.GFM), goldmark.WithRendererOptions(html.WithUnsafe())).Convert([]byte(md), &b); err != nil {
		return err.Error()
	}
	return regexp.MustCompile(`(?s)<code>.*?</code>`).ReplaceAllString(b.String(), "")
}

package cli

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/domain/issues"
)

// beside are the actions a step takes besides the one it waits for: the
// ways back, and the review's threads.
var beside = map[string][]string{"approve-plan": {"return-plan"}, "review": {"resolve"}, "signoff": {"send-back"}}

func newCycle() *cobra.Command {
	var a app.CycleAct
	var text textFlags
	var criterion int
	var reopen bool
	var js *jsonOut
	cmd := &cobra.Command{
		Use:   "cycle <id> [action] [file]",
		Short: "Print an issue's step in the development cycle, or do one of its actions",
		Long: `Prints the step an issue is at, what it waits for and from whom, and the
actions open now. With an action, does it as the issue's page does, with
the same rules, then prints the step after it.

The actions: ` + strings.Join(app.CycleActions, ", ") + `.

import-findings takes a file: what a scanner wrote in the SARIF format, or
- for stdin. Each result on lines the issue changed becomes a security
finding, kept where a typed one is.

An agent names itself with --agent, its role, and --model; for a whole
session, with GIT_BOARD_AGENT and GIT_BOARD_MODEL. The person it runs for
stays the author. An agent does not sign off, nor merge, unless [cycle]
agent-signoff names the issue's risk class.
The development cycle is experimental, on with [experimental] features =
["cycle"] in .git-board.toml.`,
		Example: `  git board cycle 624a
  git board cycle 624a set-risk --risk normal
  git board cycle 624a approve-plan --agent reviewer --model my-model
  git board cycle 624a return-plan -b "Step 2 forgets the empty file."
  git board cycle 624a review --state request-changes -F review.md
  git board cycle 624a review --path app/save.go --line 42 -b "This can be nil."
  git board cycle 624a review --reply-to 1a2b3c4:0 -b "Fixed in 4e5f6a7."
  git board cycle 624a resolve --comment 1a2b3c4:0
  git board cycle 624a security-finding --severity high --path app/save.go --line 42 -b "The name goes to the shell."
  git board cycle 624a settle-finding --comment 5d6e7f8:0 --state fixed
  git board cycle 624a import-findings results.sarif
  semgrep scan --sarif | git board cycle 624a import-findings -
  git board cycle 624a publish-findings --comment 5d6e7f8:0
  git board cycle 624a security-look --agent security -b "Read the parser and the routes."
  make ci 2>&1 | git board cycle 624a verify -F -
  git board cycle 624a check --criterion 1
  git board cycle 624a send-back -b "An empty file is lost."`,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 1 && args[1] == "import-findings" {
				if len(args) != 3 {
					return errors.New("import-findings takes the scan's file, or - for stdin: git board cycle <id> import-findings results.sarif")
				}
				return nil
			}
			return cobra.RangeArgs(1, 2)(cmd, args)
		},
		Hidden: true, // the cycle is experimental
		ValidArgsFunction: func(_ *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
			if len(args) == 1 {
				return app.CycleActions, cobra.ShellCompDirectiveNoFileComp
			}
			if len(args) == 2 && args[1] == "import-findings" {
				return nil, cobra.ShellCompDirectiveDefault // a file
			}
			return nil, cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			f := cmd.Flags()
			a.Name = args[0]
			if len(args) == 1 {
				var given []string
				for _, name := range actFlags {
					if f.Changed(name) {
						given = append(given, "--"+name)
					}
				}
				if len(given) > 0 {
					return usageError{fmt.Errorf("%s goes with an action: git board cycle %s <action>", strings.Join(given, ", "), args[0])}
				}
			} else {
				a.Action = args[1]
			}
			if len(args) == 3 {
				if text.given(cmd) {
					return usageError{errors.New("import-findings takes no text: the scan is its third argument")}
				}
				var err error
				if a.Scan, err = readScan(cmd, args[2]); err != nil {
					return err
				}
			} else if f.Changed("all") {
				return usageError{errors.New("--all goes with import-findings")}
			}
			if text.editor {
				return usageError{errors.New("a text comes from -b or -F here")}
			}
			body, err := text.read(cmd.InOrStdin())
			if err != nil {
				return err
			}
			if a.Action == "verify" {
				a.Output = body
			} else {
				a.Body = body
			}
			if f.Changed("criterion") {
				if criterion < 1 {
					return usageError{fmt.Errorf("--criterion %d: they count from 1", criterion)}
				}
				i := criterion - 1
				a.Index = &i
			}
			a.State = strings.ToUpper(strings.ReplaceAll(a.State, "-", "_"))
			a.Resolved = !reopen
			if a.Path != "" && a.Side == "" {
				a.Side = "new"
			}
			if !f.Changed("agent") && !f.Changed("model") {
				a.Agent, a.Model = os.Getenv("GIT_BOARD_AGENT"), os.Getenv("GIT_BOARD_MODEL")
			}
			b, err := open(cmd, true) // whose turn it is, too, depends on who reads
			if err != nil {
				return err
			}
			defer b.Close()
			b.PRs = app.NewPullCache()
			ctx := cmd.Context()
			b.ReadPlace(ctx) // what the other machines found
			v, err := b.Cycle(ctx, a.Name, "")
			if err != nil {
				return err
			}
			if a.Action != "" {
				a.Name = v.ID
				if a.Action == "spec-verdict" && a.On == "" {
					a.On = fmt.Sprintf("body@v%d", v.BodyVersion)
				}
				if err := b.wholeComments(ctx, v.ID, &a.ReplyTo, &a.Comment); err != nil {
					return err
				}
				if a.Action == "publish-findings" {
					if a.Shown, err = askPublish(cmd, b, a); err != nil {
						return err
					}
				}
				if v, err = b.Act(ctx, a); err != nil {
					return err
				}
			}
			if js.on() {
				return js.write(cmd.OutOrStdout(), v)
			}
			printCycle(cmd.OutOrStdout(), v)
			if v.Import != nil {
				fmt.Fprintf(cmd.OutOrStdout(), "\n%s\n", strings.Join(v.Import.Says, "\n  "))
			}
			if a.Action == "publish-findings" {
				fmt.Fprintln(cmd.OutOrStdout(), "Published here. The next push or sync sends it.")
			}
			if v.KeptHere != nil {
				fmt.Fprintf(cmd.OutOrStdout(), "%s\n  %s\n", v.KeptHere.Says, v.KeptHere.Path)
				if v.KeptHere.NotSent != "" { // last: a machine that goes away takes it along
					fmt.Fprintf(cmd.OutOrStdout(), "%s\nNOT SENT: this finding is only on this machine.\n", v.KeptHere.NotSent)
				}
			}
			return nil
		},
	}
	text.add(cmd, "action's text: a comment, a review, a run's output")
	f := cmd.Flags()
	f.StringVar(&a.Agent, "agent", "", "the agent that acts for you, by its role: reviewer (env GIT_BOARD_AGENT)")
	f.StringVar(&a.Model, "model", "", "the agent's model (env GIT_BOARD_MODEL)")
	f.StringVar(&a.Risk, "risk", "", "set-risk: "+strings.Join(app.RiskClasses, ", "))
	f.StringVar(&a.Verdict, "verdict", "", "spec-verdict: approve or request-changes")
	f.StringVar(&a.On, "on", "", "spec-verdict: the description's version read, body@v2 (default: the latest)")
	f.StringVar(&a.State, "state", "", "review: approve, request-changes or comment; settle-finding: fixed, accepted or open")
	f.StringVar(&a.Severity, "severity", "", "security-finding: "+strings.Join(app.SecuritySeverities, ", "))
	f.StringVar(&a.Path, "path", "", "review, security-finding: the file")
	f.IntVar(&a.Line, "line", 0, "review, security-finding: the line, as the branch has it")
	f.StringVar(&a.Side, "side", "", "review: its side of the diff, old or new (default new)")
	f.StringVar(&a.ReplyTo, "reply-to", "", "review: the id of the line comment answered")
	f.StringVar(&a.Comment, "comment", "", "resolve: the id of the thread's first comment; settle-finding: the finding's id; publish-findings: the one to publish (default: all of the issue's)")
	f.BoolVar(&reopen, "reopen", false, "resolve: open the thread again")
	f.IntVar(&criterion, "criterion", 0, "check: the criterion's number, as printed")
	f.StringVar(&a.Why, "why", "", "signoff: the reason to sign off with something missing")
	f.StringVar(&a.Commit, "commit", "", "review, security-look, verify, check: the commit looked at (default: the branch's head); import-findings: the one scanned (default: the one the scan names, else the head)")
	f.BoolVar(&a.All, "all", false, "import-findings: also what is on lines the issue did not change")
	f.StringVar(&a.Branch, "branch", "", "open-pull: the issue's branch on origin")
	f.IntVar(&a.Number, "number", 0, "edit-pull, merge, rerun-check: the pull request")
	f.StringVar(&a.Title, "title", "", "edit-pull: its title")
	f.StringVar(&a.SHA, "sha", "", "merge: the head commit you read")
	f.StringVar(&a.Check, "check", "", "rerun-check: the failed check's name")
	cmd.AddCommand(newCycleSetup(), newCycleSigners())
	js = addJSON(cmd, "print the step and its evidence as JSON, as the page reads it", jsonFields(app.CycleView{}), true)
	return cmd
}

// askPublish prints all that publishing makes public, and asks a person to
// type the word. No flag answers it: an agent and a script are refused.
func askPublish(cmd *cobra.Command, b *board, a app.CycleAct) (shown string, err error) {
	if a.Agent+a.Model+os.Getenv("GIT_BOARD_AGENT")+os.Getenv("GIT_BOARD_MODEL") != "" {
		return "", app.ErrAgentPublishes
	}
	if !canAsk(cmd) {
		return "", usageError{errors.New("nothing published: a person reads the text and types " + app.PublishWord + ", in a terminal")}
	}
	p, err := b.WhatToPublish(cmd.Context(), a.Name, a.Comment)
	if err != nil {
		return "", err
	}
	for _, l := range p.Lines() {
		fmt.Fprintln(cmd.ErrOrStderr(), l)
	}
	fmt.Fprintf(cmd.ErrOrStderr(), "Type %s to go on: ", app.PublishWord)
	line, err := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
	if err != nil && line == "" || strings.TrimSpace(line) != app.PublishWord {
		return "", errNotConfirmed
	}
	return p.Shown, nil
}

// readScan is the text of a scan's file, - for stdin.
func readScan(cmd *cobra.Command, file string) (string, error) {
	in := cmd.InOrStdin()
	if file != "-" {
		f, err := os.Open(file)
		if err != nil {
			return "", err
		}
		defer f.Close()
		in = f
	} else if isTerminal(in) {
		return "", usageError{errors.New("- reads the scan from a pipe: semgrep scan --sarif | git board cycle <id> import-findings -")}
	}
	return app.ReadScan(in)
}

// wholeComments makes each short comment id (cycle's 1a2b3c4:0) whole.
func (b *board) wholeComments(ctx context.Context, id string, refs ...*string) error {
	if !slices.ContainsFunc(refs, func(r *string) bool { return *r != "" }) {
		return nil
	}
	th, err := b.issues.Show(ctx, id)
	if err != nil {
		return err
	}
	here, err := b.OnlyHere(ctx, th) // a finding kept in this clone has an id too
	if err != nil {
		return err
	}
	th.Events = append(slices.Clip(th.Events), here...)
	for _, e := range th.Events { // a finding goes by the id it had first too, which cycle prints
		first := e.Meta["security:id"]
		if first != "" && !e.Pulled && !slices.ContainsFunc(th.Events, func(o issues.Event) bool { return o.ID == first }) {
			e.ID = first
			th.Events = append(th.Events, e)
		}
	}
	for _, r := range refs {
		if *r == "" {
			continue
		}
		e, err := findComment(th, *r, "")
		if err != nil {
			return err
		}
		*r = e.ID
	}
	return nil
}

// actFlags are the flags an action reads: without one, they are a
// mistake, never dropped in silence.
var actFlags = []string{"body", "body-file", "risk", "verdict", "on", "severity", "state", "path", "line", "side", "reply-to", "comment", "reopen", "criterion", "why", "commit", "branch", "number", "title", "sha", "check", "all"}

// printCycle is the step in words: where the issue is, what it waits
// for, and what an agent needs to act on it.
func printCycle(out io.Writer, v app.CycleView) {
	ev := v.Evidence
	line := func(format string, args ...any) { fmt.Fprintf(out, format+"\n", args...) }
	if v.Done {
		line("%s  done", shortID(v.ID))
	} else {
		at := v.Name
		if n := v.Position(); n > 0 {
			at = fmt.Sprintf("step %d of %d, %s", n, v.Of, v.Name)
		}
		if ev.Status != "" {
			at += ", status " + ev.Status
		}
		if v.Risk != "" {
			at += ", risk " + v.Risk
		}
		line("%s  %s", shortID(v.ID), at)
		who := "anyone"
		if v.Waits.Login != "" {
			who = app.WaitsWho(v.Waits)
			if v.Mine {
				who += " (you)"
			}
		}
		line("waits     %s, to %s", who, v.Waits.What)
	}
	if v.Note != "" {
		line("note      %s", v.Note)
	}
	acts := slices.Clone(v.Actions)
	for _, act := range v.Actions {
		acts = append(acts, beside[act]...)
	}
	if len(acts) > 0 && !v.Done {
		line("actions   %s", strings.Join(acts, ", "))
	}
	if p := ev.Plan; p != nil {
		s := p.Path + " on " + p.Ref
		if p.Status != "" {
			s += ", " + p.Status
		}
		line("plan      %s", s)
	}
	if r := ev.PlanReturn; r != nil && ev.PlanApproval == nil {
		line("sent back by %s: %s", byWhom(r.By, r.Agent), indented(r.Body))
	}
	if ev.Branch != "" {
		s := ev.Branch
		if ev.Head != "" {
			s += " at " + ev.Head[:min(7, len(ev.Head))]
		}
		line("branch    %s", s)
	}
	if pr := ev.PR; pr != nil {
		line("pull      #%d %s %s", pr.Number, strings.ToLower(pr.State), pr.URL)
	}
	if v.Proof != nil {
		for _, c := range v.Proof.Checks {
			if c.Name != "" {
				verdict := "not run"
				if c.Result != nil {
					verdict = c.Verdict
				}
				line("check     %s: %s", c.Name, verdict)
			}
		}
	}
	switch v.NoChecks {
	case "none":
		line("check     none is set up, so nothing can be proven: git board cycle setup")
	case "not-on-base":
		line("check     those of .git-board.toml are not on the base branch yet: commit them there")
	}
	for _, r := range v.Reviews {
		s := map[string]string{"APPROVE": "approved", "REQUEST_CHANGES": "changes requested", "COMMENT": "comment"}[r.State]
		line("review    %s by %s: %s", s, byWhom(r.By, r.Agent), indented(r.Body))
		if r.Commit != "" && ev.Head != "" && r.Commit != ev.Head {
			line("          since then: git diff %s %s", r.Commit[:min(12, len(r.Commit))], ev.Head[:min(12, len(ev.Head))])
		}
	}
	for _, t := range v.Threads {
		if t.Resolved {
			continue
		}
		at, more := t.Line, ""
		switch {
		case t.Changed:
			more = ", the line changed since"
		case t.HeadLine > 0:
			at = t.HeadLine
		}
		if t.Replies > 0 {
			more += fmt.Sprintf(", %d repl%s", t.Replies, map[bool]string{true: "y", false: "ies"}[t.Replies == 1])
		}
		line("comment   %s %s:%d by %s%s: %s", commentRef(t.ID), t.Path, at, byWhom(t.By, t.Agent), more, indented(t.Body))
	}
	if w := ev.Security; w != nil {
		for _, l := range w.Looks {
			s := ""
			if l.Commit != "" {
				s = " at " + l.Commit[:min(7, len(l.Commit))]
			}
			line("looked    %s%s: %s", byWhom(l.By, l.Agent), s, indented(l.Body))
		}
		here := false
		for _, x := range w.Findings {
			in, more := "", ""
			if x.Path != "" {
				in = " " + x.Path
			}
			if n := cmp.Or(x.HeadLine, x.Line); n > 0 {
				in += fmt.Sprintf(":%d", n)
			}
			if x.Changed {
				more = ", the line changed since"
			}
			if x.State != "open" {
				more = " by " + byWhom(x.SettledBy, x.SettledAgent)
				if x.Why != "" {
					more += " (" + indented(x.Why) + ")"
				}
			}
			line("finding   %s %s, %s%s%s: %s", commentRef(x.ID), x.Severity, x.State, more, in, indented(x.Text))
			if x.Found != "" {
				line("          %s", x.Found)
			}
			if x.Still != "" {
				line("          %s", x.Still)
			}
			if x.Here {
				here = here || !x.Shared
				line("          %s", v.WhereItIs(x.Shared))
			}
			if x.AnswerHere {
				line("          What became of it is only in this clone. Your team does not see it.")
			}
			if x.Waits != "" {
				line("          %s", x.Waits)
			}
		}
		if here && v.At == "security" { // where the merge is
			line("merge     Others can merge without seeing this.")
		}
	}
	for i, text := range ev.Criteria {
		box, by := "[ ]", ""
		for _, c := range ev.Checks {
			if c.Index == i {
				box, by = "[x]", ", by "+byWhom(c.By, c.Agent)
			}
		}
		if i < len(ev.Marks) && ev.Marks[i].Proven {
			box, by = "[x]", ", proved by "+ev.Marks[i].ProvedBy
		}
		line("%3d %s   %s%s", i+1, box, text, by)
	}
}

// byWhom is who did an action: a person, or an agent for one.
func byWhom(by string, agent *app.CycleAgent) string {
	if agent == nil {
		return by
	}
	return "the " + agent.Role + " agent" + strings.TrimPrefix(agent.String(), agent.Role) + ", for " + by
}

// indented keeps a text's lines after the first under it.
func indented(s string) string {
	return strings.ReplaceAll(strings.TrimSpace(s), "\n", "\n          ")
}

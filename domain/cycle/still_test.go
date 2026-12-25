package cycle

import (
	"strings"
	"testing"
	"time"

	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/domain/people"
)

// A high finding that an agent marked fixed and a scan still reports holds
// the merge until a person confirms, wherever its entries are kept: all in
// the board, all in this clone, or the last of them there.
func TestStillReportedHoldsTheMerge(t *testing.T) {
	t.Parallel()
	const head, id = "1234567890", "f:0"
	at := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	entry := func(by string, meta map[string]string) issues.Event {
		at = at.Add(time.Minute)
		return issues.Event{Kind: "comment", ID: "c" + at.Format("0405") + ":0", Author: people.Who{Login: by}, At: at, Body: "x", Meta: meta}
	}
	finding := func(severity string) issues.Event {
		e := entry("bob", map[string]string{"security:severity": severity, "security:tool": "Semgrep", "security:id": id})
		e.Body = FindingText(severity, "", 0, Quoted("The name goes to the shell."))
		return e
	}
	answer := func(by, agent, state string) issues.Event {
		m := map[string]string{"security:of": id, "security:state": state}
		if agent != "" {
			m[AgentRole] = agent
		}
		return entry(by, m)
	}
	still := func() issues.Event {
		return entry("bob", map[string]string{"security:of": id, "security:still": "1", "security:tool": "Semgrep", AgentRole: "scanner"})
	}
	const waits = "an agent marked 1 high security finding fixed, and a scan still reports it: a person confirms"
	for _, tc := range []struct {
		name    string
		entries []issues.Event
		left    string
		says    string
	}{
		{"fixed by an agent", []issues.Event{finding("high"), answer("bob", "coder", "fixed")}, "", ""},
		{"and still reported", []issues.Event{finding("high"), answer("bob", "coder", "fixed"), still()}, waits, "An agent marked this fixed, and Semgrep still reports it. A person confirms."},
		{"another agent says so again", []issues.Event{finding("high"), answer("bob", "coder", "fixed"), still(), answer("bob", "tester", "fixed")}, waits, "An agent marked this fixed, and Semgrep still reports it. A person confirms."},
		{"an agent opens it", []issues.Event{finding("high"), answer("bob", "coder", "fixed"), still(), answer("bob", "coder", "open")}, "1 high security finding is open", ""},
		{"an agent opens it and closes it", []issues.Event{finding("high"), answer("bob", "coder", "fixed"), still(), answer("bob", "coder", "open"), answer("bob", "coder", "fixed")}, waits, "An agent marked this fixed, and Semgrep still reports it. A person confirms."},
		{"a person opens it, an agent closes it", []issues.Event{finding("high"), answer("bob", "coder", "fixed"), still(), answer("sue", "", "open"), answer("bob", "coder", "fixed")}, waits, "An agent marked this fixed, and Semgrep still reports it. A person confirms."},
		{"a person confirms", []issues.Event{finding("high"), answer("bob", "coder", "fixed"), still(), answer("sue", "", "fixed")}, "", ""},
		{"a person without the role confirms", []issues.Event{finding("high"), answer("bob", "coder", "fixed"), still(), answer("bob", "", "fixed")}, waits, "An agent marked this fixed, and Semgrep still reports it. A person confirms."},
		{"a person accepts", []issues.Event{finding("high"), answer("bob", "coder", "fixed"), still(), answer("sue", "", "accepted")}, "", ""},
		{"a person confirmed, a scan of an older copy", []issues.Event{finding("high"), answer("bob", "coder", "fixed"), answer("sue", "", "open"), answer("sue", "", "fixed"), still()}, "", ""},
		{"a medium one", []issues.Event{finding("medium"), answer("bob", "coder", "fixed"), still()}, "", "An agent marked this fixed, and Semgrep still reports it."},
	} {
		for here := range len(tc.entries) + 1 { // the last ones are in this clone
			th := issues.Thread{Issue: issues.Issue{ID: strings.Repeat("a", 40), Labels: []string{"status:in-review", "risk:normal", "sec:sue"}}, Events: []issues.Event{{Kind: "created"}}}
			th.Events = append(th.Events, tc.entries[:len(tc.entries)-here]...)
			look := entry("sue", map[string]string{"security:look": "1", "security:commit": head})
			th.Events = append(th.Events, look)
			stages := withSecurity(Input{}).Stages
			stages.Roles = map[string]string{Security: "sec"}
			var kept []issues.Event
			for _, e := range tc.entries[len(tc.entries)-here:] {
				if e.Meta["security:id"] != "" {
					e.ID = id
				}
				kept = append(kept, e)
			}
			in, err := Gather(th, Sources{Stages: stages, Here: kept})
			if err != nil {
				t.Fatal(err)
			}
			f := in.Security.Findings[0]
			if got := SecurityLeft(in, head); got != tc.left || f.Still != tc.says || f.Text != "The name goes to the shell." {
				t.Errorf("%s, %d in the clone: left %q, says %q, text %q", tc.name, here, got, f.Still, f.Text)
			}
			if held := Held(in, "in-review", "qa", nil); held != tc.left {
				t.Errorf("%s, %d in the clone: the status is held for %q", tc.name, here, held)
			}
		}
	}

	// where an agent does what a person does, one confirms
	stages := withSecurity(Input{}).Stages
	stages.AgentSignoff = []string{"low"}
	for risk, want := range map[string]string{"low": "", "normal": waits} {
		th := issues.Thread{Issue: issues.Issue{ID: strings.Repeat("a", 40), Labels: []string{"status:in-review", "risk:" + risk}}, Events: []issues.Event{{Kind: "created"},
			finding("high"), answer("bob", "coder", "fixed"), still(), answer("bob", "tester", "fixed"), entry("sue", map[string]string{"security:look": "1", "security:commit": head})}}
		in, err := Gather(th, Sources{Stages: stages})
		if err != nil || SecurityLeft(in, head) != want {
			t.Errorf("risk %s: %q, %v", risk, SecurityLeft(in, head), err)
		}
	}
	// the step says whom it waits for
	in := withSecurity(input("in-review", approved("normal")))
	in.Head, in.verdict, in.People = head, Verdict{State: "APPROVE", Commit: head}, map[string]string{"security": "sue"}
	in.Security = &SecurityWork{Looks: []Look{{By: "sue", Commit: head}}, Findings: []Finding{{Severity: "high", State: "fixed", Still: "x"}, {Severity: "high", State: "fixed", Still: "x"}}}
	if c := Compute(in); c.At != "security" || c.Waits.Login != "sue" || c.Waits.What != "confirm that the high security findings are fixed" || !strings.HasPrefix(c.SecurityLeft, "agents marked 2 high") {
		t.Errorf("the step: %+v", c)
	}
}

// A text of a file stays in its block of code, whatever fences it has, and
// reads back as it was; a file's name stays in its own.
func TestQuoted(t *testing.T) {
	t.Parallel()
	for text, fence := range map[string]string{"a": "```", "```\n![x](y)\n```": "````", "a ````` b ``": "``````", "": "```"} {
		q := Quoted(text)
		if !strings.HasPrefix(q, fence+"\n") || !strings.HasSuffix(q, "\n"+fence) || strings.HasPrefix(q, fence+"`") || unquoted(q) != text {
			t.Errorf("%q: %q, back %q", text, q, unquoted(q))
		}
	}
	for _, plain := range []string{"a", "```\na", "```go\na\n```", "``\na\n``"} {
		if unquoted(plain) != plain {
			t.Errorf("%q: %q", plain, unquoted(plain))
		}
	}
	if got := FindingText("low", "a`![x](y)", 3, "t"); got != "**Security finding, low in `` a`![x](y):3 ``**\n\nt" {
		t.Errorf("a name with a backtick: %q", got)
	}
}

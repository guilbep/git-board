package cycle

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/guilbep/git-board/domain/issues"
)

// The security step: optional ([cycle] steps lists "security"), between
// Review and the sign-offs. Someone, a person or an agent, looks for
// security problems at the head, and keeps each as a finding. The step
// waits while a high one is open, or while nobody looked at the head.

// Security is the step's id and kind; SecurityStep its number where the
// kinds are numbers (Skipped): 1 to 7 are the default seven's.
const (
	Security     = "security"
	SecurityStep = 8
)

// Severities are a finding's, the worst first; Settled its states.
var (
	Severities = []string{"high", "medium", "low"}
	Settled    = []string{"open", "fixed", "accepted"}
)

// Look is a security:look comment: someone looked for security problems.
type Look struct {
	By     string    `json:"by"`
	Agent  *Agent    `json:"agent,omitempty"`
	Commit string    `json:"commit,omitempty"`
	At     time.Time `json:"at"`
	Body   string    `json:"body"`
	Here   bool      `json:"only_here,omitempty"` // kept in this clone, not in the board (Sources.Here)
}

// Finding is a security:severity comment, with what the security:of ones
// say became of it.
type Finding struct {
	ID       string    `json:"id"`
	Severity string    `json:"severity"`
	State    string    `json:"state"` // open, fixed, accepted
	Text     string    `json:"text"`
	Path     string    `json:"path,omitempty"`
	Line     int       `json:"line,omitempty"` // at Commit
	Commit   string    `json:"commit,omitempty"`
	By       string    `json:"by"`
	Agent    *Agent    `json:"agent,omitempty"`
	At       time.Time `json:"at"`
	// HeadLine is the line at the head, 0 when it is not known; Changed, a
	// commit since changed it. The app fills both.
	HeadLine int  `json:"head_line,omitempty"`
	Changed  bool `json:"changed,omitempty"`

	SettledBy    string    `json:"settled_by,omitempty"` // who gave it its state
	SettledAgent *Agent    `json:"settled_agent,omitempty"`
	SettledAt    time.Time `json:"settled_at,omitzero"`
	Why          string    `json:"why,omitempty"`
	// SettledCommit is the commit the answer names: where it was fixed.
	SettledCommit string `json:"-"`

	// Tool and Rule are the scanner's that found it, for one that came from
	// a scan (import-findings); Prints names it for the next scan.
	Tool string `json:"tool,omitempty"`
	// Found says who found it and who imported it. The app fills it.
	Found  string   `json:"found,omitempty"`
	Rule   string   `json:"rule,omitempty"`
	Prints []string `json:"-"`
	// Still says, in a sentence, that a scan reported it after an agent
	// marked it fixed. A high one holds the merge until a person confirms.
	Still   string `json:"still,omitempty"`
	ignored bool   // the scan was told to ignore it, or calls it no problem
	again   string // that sentence's end, from the tool's name; "" once a person answered

	Here bool `json:"only_here,omitempty"` // kept in this clone, not in the board (Sources.Here)
	// Shared says that the project's private place has it too. The app fills it.
	Shared bool `json:"shared,omitempty"`
	// AnswerHere says that this one is in the board, and what became of it
	// is kept in this clone alone.
	AnswerHere bool `json:"answer_here,omitempty"`
	// Waits says, in a sentence, that a sync holds it back until a person
	// publishes it. The app fills it.
	Waits string `json:"waits,omitempty"`
}

// SecurityWork is the step's evidence.
type SecurityWork struct {
	Looks    []Look    `json:"looks,omitempty"`
	Findings []Finding `json:"findings,omitempty"`
}

// FindingText is a finding's comment: readable where git-board is not.
func FindingText(severity, path string, line int, text string) string {
	in := ""
	if path != "" {
		if line > 0 {
			path += fmt.Sprintf(":%d", line)
		}
		ticks := ticksFor(path, 1)
		if len(ticks) > 1 {
			path = " " + path + " " // Markdown takes one space off each end
		}
		in = " in " + ticks + path + ticks
	}
	return "**Security finding, " + severity + in + "**\n\n" + text
}

// Quoted is a text that others wrote as a block of code: a comment is
// Markdown, and none of theirs may show a picture, name a person or link
// an issue there. Its fence is longer than any in the text.
func Quoted(text string) string {
	fence := ticksFor(text, 3)
	return fence + "\n" + text + "\n" + fence
}

// unquoted is a Quoted text again; another one as it is.
func unquoted(text string) string {
	fence, rest, _ := strings.Cut(text, "\n")
	if in, ok := strings.CutSuffix(rest, "\n"+fence); ok && len(fence) >= 3 && strings.Trim(fence, "`") == "" {
		return in
	}
	return text
}

// ticksFor are backticks, n or more, that no run in the text is as long as.
func ticksFor(text string, n int) string {
	run := 0
	for _, r := range text {
		if r != '`' {
			run = 0
			continue
		}
		run++
		n = max(n, run+1)
	}
	return strings.Repeat("`", n)
}

// security reads one comment of the step into w. byRole says its author
// holds the step's role, or nobody does: only their looks count, and
// their acceptances. person says besides that no agent wrote it, or one
// that does a person's work here ([cycle] agent-signoff): only they end what
// a scan still reports. here says it is kept in this clone alone.
func (w *SecurityWork) security(e issues.Event, by string, byRole, person, here bool) {
	m := e.Meta
	id := SecurityID(e)
	switch {
	case m["security:look"] != "":
		if byRole {
			w.Looks = append(w.Looks, Look{By: by, Agent: AgentOf(m), Commit: m["security:commit"], At: e.At, Body: e.Body, Here: here})
		}
	case slices.Contains(Severities, m["security:severity"]):
		same := slices.IndexFunc(w.Findings, func(f Finding) bool { return f.ID == id })
		f := Finding{ID: id, Here: here, Severity: m["security:severity"], State: "open", Path: m["security:path"], Commit: m["security:commit"], By: by, Agent: AgentOf(m), At: e.At, Text: e.Body}
		if _, text, ok := strings.Cut(e.Body, "\n\n"); ok && strings.HasPrefix(e.Body, "**Security finding") {
			f.Text = text
		}
		if f.Tool, f.Rule = m["security:tool"], m["security:rule"]; f.Tool != "" {
			f.Text = unquoted(f.Text)
			if !e.Pulled { // what a forge says must not pass for a known one
				f.Prints = strings.Fields(m["security:prints"])
			}
		}
		_, _ = fmt.Sscan(m["security:line"], &f.Line)
		if same >= 0 && !here {
			if was := w.Findings[same]; was.Severity == f.Severity && was.Text == f.Text && was.Path == f.Path && was.Tool == f.Tool && (was.By == f.By || f.Tool != "") {
				return // published twice, or imported twice, by two people
			}
			f.ID = e.ID // another finding that took the id: it is one more, and hides none
			w.Findings = append(w.Findings, f)
			return
		}
		if same >= 0 {
			// another comment took the id of the one kept here: this one
			// stands, open until its own answers, at the worse severity
			if slices.Index(Severities, w.Findings[same].Severity) < slices.Index(Severities, f.Severity) {
				f.Severity = w.Findings[same].Severity
			}
			w.Findings[same] = f
			return
		}
		w.Findings = append(w.Findings, f)
	case slices.Contains(Settled, m["security:state"]):
		i := slices.IndexFunc(w.Findings, func(f Finding) bool { return f.ID == m["security:of"] })
		if i < 0 || m["security:state"] == "accepted" && !byRole {
			return
		}
		f := &w.Findings[i]
		f.State, f.SettledBy, f.SettledAgent, f.SettledAt, f.Why = m["security:state"], by, AgentOf(m), e.At, m["security:why"]
		f.SettledCommit = m["security:commit"]
		if person && f.State != "open" {
			f.again = ""
		}
		f.AnswerHere = f.AnswerHere || here && !f.Here
		f.still()
	case m["security:still"] != "":
		i := slices.IndexFunc(w.Findings, func(f Finding) bool { return f.ID == m["security:of"] })
		if i < 0 {
			return
		}
		f := &w.Findings[i]
		if f.State != "open" && f.SettledAgent == nil {
			return // a person answered already
		}
		f.again = cmp.Or(m["security:tool"], "a scan") + StillWords(m["security:still"])
		f.ignored = m["security:still"] != Reported
		f.AnswerHere = f.AnswerHere || here && !f.Here
		f.still()
	}
}

// The ways a scan can have a finding again (security:still): as a problem,
// or marked as one to ignore, by the code or elsewhere.
const (
	Reported      = "1"
	IgnoredInCode = "ignored-in-code"
	Ignored       = "ignored"
	Harmless      = "no-problem"
)

// StillWords are what a tool does in that way, after its name.
func StillWords(way string) string {
	switch way {
	case IgnoredInCode:
		return " still finds it: the code tells the scanner to ignore it."
	case Ignored:
		return " still finds it: the scanner was told to ignore it."
	case Harmless:
		return " still finds it, and calls it no problem now."
	}
	return " still reports it."
}

// still says what a scan reports again, while the finding is marked fixed.
func (f *Finding) still() {
	f.Still = ""
	if f.again != "" && f.State == "fixed" {
		f.Still = "An agent marked this fixed, and " + f.again
		if f.Severity == "high" {
			f.Still += " A person confirms."
		}
	}
}

// SecurityID is an entry's id: the one it was given before it became a
// comment of the board (security:id), else the comment's. A forge gives
// none: what it says of ids is not taken.
func SecurityID(e issues.Event) string {
	if e.Pulled {
		return e.ID
	}
	return cmp.Or(e.Meta["security:id"], e.ID)
}

// SamePublished says the board's comment c is the entry of this clone made
// public: its id alone, which everyone reads once it is published, is no
// proof. It has the same kind, author, text and marks, and no forge sent
// it.
func SamePublished(c, entry issues.Event) bool {
	if c.Pulled || c.Meta["security:id"] != entry.ID || c.Author.ID != entry.Author.ID || c.Body != entry.Body {
		return false
	}
	for _, k := range []string{"security:severity", "security:path", "security:line", "security:commit", "security:of", "security:state", "security:why", "security:look", "security:tool", "security:rule", "security:still"} {
		if c.Meta[k] != entry.Meta[k] {
			return false
		}
	}
	return true
}

// NotIn is here without the entries th's comments hold: the board wins.
func NotIn(th issues.Thread, here []issues.Event) []issues.Event {
	return slices.DeleteFunc(slices.Clone(here), func(e issues.Event) bool {
		return slices.ContainsFunc(th.Events, func(c issues.Event) bool { return SamePublished(c, e) })
	})
}

// Unpublished are, by id, the comments of an issue that tell of a security
// finding nobody published: the finding itself, without the
// security:published mark; an answer, unless each finding it names has the
// mark; a look, while the issue has such a finding, as its text often says
// what the finding does; and a reply to one of them.
func Unpublished(comments []issues.Event) map[string]bool {
	out := map[string]bool{}
	findings, marked := map[string]bool{}, map[string]bool{} // by the id answers name
	for _, e := range comments {
		if e.Kind != "comment" || e.Meta["security:severity"] == "" {
			continue
		}
		id := SecurityID(e)
		if e.Meta["security:published"] != "" {
			marked[id], marked[e.ID] = true, true
			continue
		}
		out[e.ID], findings[id], findings[e.ID] = true, true, true
	}
	open := len(out) > 0
	for _, e := range comments {
		m := e.Meta
		if e.Kind != "comment" || m["security:published"] != "" {
			continue
		}
		of := m["security:of"]
		if of != "" && (findings[of] || !marked[of]) || m["security:look"] != "" && open || m["thread:reply-to"] != "" && out[m["thread:reply-to"]] {
			out[e.ID] = true
		}
	}
	return out
}

// AsksSecurity says the project's list has the step, and asks for it at
// this risk class: any, without [cycle] security-risks. No class is
// asked for: nobody said that the risk is low.
func AsksSecurity(in Input) bool {
	return in.Stages.Lists(Security) && (len(in.Stages.SecurityRisks) == 0 || in.Risk == "" || slices.Contains(in.Stages.SecurityRisks, in.Risk))
}

// Lists says the project's list has a step of this kind.
func (s Stages) Lists(kind string) bool {
	return slices.ContainsFunc(list(s), func(x Step) bool { return x.Kind == kind })
}

// SecurityLeft is what the security step still waits for at commit, ""
// for nothing: nothing asked, or done.
func SecurityLeft(in Input, commit string) string {
	if !AsksSecurity(in) {
		return ""
	}
	if n := openHigh(in); n == 1 {
		return "1 high security finding is open"
	} else if n > 1 {
		return fmt.Sprintf("%d high security findings are open", n)
	}
	// the tool's name comes from a file: the finding says it, an error does not
	if n := unconfirmed(in); n > 0 {
		does := "reports"
		if countHigh(in, func(f Finding) bool { return f.Still != "" && f.ignored }) > 0 {
			does = "finds" // it does not report one that it was told to ignore
		}
		if n == 1 {
			return "an agent marked 1 high security finding fixed, and a scan still " + does + " it: a person confirms"
		}
		return fmt.Sprintf("agents marked %d high security findings fixed, and a scan still %s them: a person confirms", n, does)
	}
	if in.Security != nil && slices.ContainsFunc(in.Security.Looks, func(l Look) bool { return commit == "" || l.Commit == commit }) {
		return ""
	}
	if commit == "" {
		return "nobody looked for security problems"
	}
	return "nobody looked for security problems at " + commit[:min(7, len(commit))]
}

func openHigh(in Input) int {
	return countHigh(in, func(f Finding) bool { return f.State == "open" })
}

// unconfirmed counts the high findings that an agent marked fixed and a
// scan still reports: each waits for a person.
func unconfirmed(in Input) int {
	return countHigh(in, func(f Finding) bool { return f.Still != "" })
}

func countHigh(in Input, is func(Finding) bool) int {
	n := 0
	if in.Security != nil {
		for _, f := range in.Security.Findings {
			if f.Severity == "high" && is(f) {
				n++
			}
		}
	}
	return n
}

// reviewed says the review's last verdict approves the head, here or on
// the forge: the security step opens then.
func reviewed(in Input) bool {
	return in.PR != nil && in.PR.Decision == "APPROVED" && !in.Signed ||
		in.verdict.State == "APPROVE" && (in.Head == "" || in.verdict.Commit == in.Head)
}

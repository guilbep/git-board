package app

import (
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/guilbep/git-board/domain/issues/issuesync"
	"github.com/guilbep/git-board/forge"
)

// The summary in words, one source for every surface: a command prints
// Lines and Details, which the terminal UI's ":" shows too, and the page
// reads Words.

// SendingWords is the summary as a person reads it: where it goes, who may
// read it there, how much, and each write.
type SendingWords struct {
	Places   []SendingPlace `json:"places"`
	Left     []string       `json:"left"`          // a line for each that couldn't be read
	Git      *SendingPlace  `json:"git,omitempty"` // the push that comes last
	Question string         `json:"question"`      // what to ask, without the answers
}

// SendingPlace is one place the run writes to: a forge, the GitHub Project
// or the git remote.
type SendingPlace struct {
	Where   string   `json:"where"`
	Readers string   `json:"readers"` // who may read it there; "" for the Project
	Says    []string `json:"says"`    // how much, and what waits
	Writes  []string `json:"writes"`  // the first maxSendingWrites, each in a line
	More    int      `json:"more"`    // how many writes come after them
	Note    string   `json:"note,omitempty"`
}

// Words are the summary in words.
func (s *Sending) Words() SendingWords {
	out := SendingWords{Places: []SendingPlace{}, Left: []string{}, Question: s.Question()}
	for _, f := range s.Forges {
		p := SendingPlace{Where: f.where(), Readers: audience(f.Visibility), Says: []string{}, Writes: []string{}, More: f.writes - len(f.Writes)}
		if n := f.Counts.words(); n != "" {
			p.Says = append(p.Says, n)
		}
		if f.findings > 0 && f.Visibility != forge.Private {
			p.Says = append(p.Says, findingsAmong(f.findings))
		}
		if f.names != "" {
			p.Says = append(p.Says, f.names)
		}
		if f.unsaid != "" {
			p.Says = append(p.Says, f.unsaid+": this does not send them")
		}
		if f.Held > 0 {
			p.Says = append(p.Says, count(f.Held, "issue", "issues")+" to create wait for --allow-create")
		}
		for _, w := range f.Writes {
			p.Writes = append(p.Writes, w.words())
		}
		out.Places = append(out.Places, p)
	}
	if s.Project != nil {
		out.Places = append(out.Places, SendingPlace{Where: "The GitHub Project " + PlainLine(s.Project.Name), Says: []string{count(s.Project.Edits, "value", "values") + " changed"}, Writes: []string{},
			Note: "git board project push --check lists its values"})
	}
	for _, l := range s.Left {
		out.Left = append(out.Left, fmt.Sprintf("%s can't be read, so nothing goes there (%s)", l.named(), PlainLine(l.Why)))
	}
	if s.Git != nil {
		out.Git = &SendingPlace{Where: "Then git push to " + PlainLine(s.Git.Remote), Readers: audience(s.Git.Visibility), Says: []string{count(s.Git.Issues, "issue, with its comments and any change made since", "issues, with their comments and any change made since")}, Writes: []string{}}
		if s.Git.copies != "" {
			out.Git.Says = append(out.Git.Says, "the board and the code go to the copies too: "+s.Git.copies)
		}
		if s.Git.findings > 0 && s.Git.Visibility != forge.Private {
			out.Git.Says = append(out.Git.Says, findingsAmong(s.Git.findings))
		}
	}
	return out
}

// findingsAmong warns of the security findings among what is sent.
func findingsAmong(n int) string {
	return count(n, "security finding", "security findings") + " among them: everyone who can read it there will read what is wrong"
}

// theProject is the GitHub Project in a SendingLeft: words, not a name.
const theProject = "the GitHub Project"

// named is what was left out, a forge by its name in quotes.
func (l SendingLeft) named() string {
	if l.Name == theProject {
		return theProject
	}
	return `"` + PlainLine(l.Name) + `"`
}

// line is a place in one line: "gh · GitHub · o/r · private".
func (p SendingPlace) line() string {
	if p.Readers == "" {
		return p.Where
	}
	return p.Where + " · " + p.Readers
}

// Lines are the summary, a line for each thing it says: where, who may read
// it, and how much.
func (s *Sending) Lines() []string {
	w := s.Words()
	if len(w.Places)+len(w.Left) == 0 && w.Git == nil { // a board that can't be checked: its question says all
		return nil
	}
	out := []string{"this sends:"}
	place := func(p SendingPlace) {
		out = append(out, "  "+p.line())
		for _, l := range p.Says {
			out = append(out, "    "+l)
		}
	}
	for _, p := range w.Places {
		place(p)
	}
	for _, l := range w.Left {
		out = append(out, "  "+l)
	}
	if w.Git != nil {
		place(*w.Git)
	}
	return out
}

// Question is what to ask under the summary, without the answers.
func (s *Sending) Question() string {
	if s.Unknown != "" {
		return "git-board can't list what this sends: " + s.Unknown + ". Send anyway?"
	}
	return "Send?"
}

// Details are the writes, each in a line, by forge.
func (s *Sending) Details() []string {
	var out []string
	for _, p := range s.Words().Places {
		switch {
		case p.Note != "":
			out = append(out, "  "+p.line()+": "+p.Note)
		case len(p.Writes) > 0:
			out = append(out, "  "+p.line())
			for _, w := range p.Writes {
				out = append(out, "    "+w)
			}
			if p.More > 0 {
				out = append(out, fmt.Sprintf("    and %d more", p.More))
			}
		}
	}
	if len(out) == 0 {
		out = append(out, "  no more to say than this")
	}
	return out
}

// EndWords say what a run that ended didn't send, and left out: s is its
// summary, nil for a run without one; left, the forges it left out.
func EndWords(s *Sending, left []SendingLeft) []string {
	var out []string
	for _, l := range left {
		out = append(out, fmt.Sprintf("%s was left out, its issues neither read nor written (%s)", l.named(), PlainLine(l.Why)))
	}
	if s == nil {
		return out
	}
	for _, l := range s.Left {
		if !slices.ContainsFunc(left, func(x SendingLeft) bool { return x.Name == l.Name }) {
			out = append(out, fmt.Sprintf("%s couldn't be read before the send, so nothing went there (%s)", l.named(), PlainLine(l.Why)))
		}
	}
	for _, f := range s.Forges {
		if v, read := s.now[f.key]; read && s.wider(f.key) {
			out = append(out, fmt.Sprintf(`"%s" has more readers than you were told (now %s): nothing went there`, PlainLine(f.Name), audience(v)))
		}
	}
	switch s.waiting {
	case 0:
	case 1:
		out = append(out, "1 newer change waits: the next sync asks about it")
	default:
		out = append(out, fmt.Sprintf("%d newer changes wait: the next sync asks about them", s.waiting))
	}
	return out
}

// where is a forge: "gh · GitHub · owner/repo".
func (f *SendingForge) where() string {
	kind := forge.KindName(f.Kind)
	parts := slices.DeleteFunc([]string{f.Name, kind, f.Project}, func(p string) bool { return p == "" })
	return PlainLine(strings.Join(parts, " · "))
}

// audience is who may read a project.
func audience(v forge.Visibility) string {
	switch v {
	case forge.Public:
		return "public, everyone can read it"
	case forge.Internal:
		return "internal, everyone signed in there can read it"
	case forge.Private:
		return "private"
	}
	return "who can read it isn't known"
}

func (c SendingCounts) words() string {
	var out []string
	for _, x := range []struct {
		n               int
		one, many, done string
	}{
		{c.IssuesCreated, "issue", "issues", "created"}, {c.IssuesChanged, "issue", "issues", "changed"},
		{c.CommentsPosted, "comment", "comments", "posted"}, {c.CommentsEdited, "comment", "comments", "edited"},
		{c.ReleasesCreated, "release", "releases", "published"}, {c.ReleasesEdited, "release", "releases", "edited"},
	} {
		if x.n > 0 {
			out = append(out, count(x.n, x.one, x.many)+" "+x.done)
		}
	}
	return strings.Join(out, ", ")
}

// words is one write in a line: `"Save works": status "open" → "closed"`.
func (w SendingWrite) words() string {
	quote := func(s string) string { return `"` + PlainLine(s) + `"` }
	on := quote(w.Title) + ": "
	switch {
	case w.What == issuesync.WriteCreate:
		return on + "create it, with the text " + quote(w.New)
	case w.What == issuesync.WriteComment, w.What == issuesync.WriteNote:
		return on + "comment " + quote(w.New)
	case w.What == issuesync.WriteEdit && w.Old == w.New:
		return on + "update what the comment " + quote(w.New) + " carries"
	case w.What == issuesync.WriteEdit:
		return on + "edit a comment, " + quote(w.Old) + " → " + quote(w.New)
	case w.What == issuesync.WriteClose:
		return on + "close it, as it is deleted here, with the note " + quote(w.New)
	case w.What == "release" && w.Field == "created":
		return "release " + quote(w.Title) + ": publish it, with the text " + quote(w.New)
	case w.What == "release":
		return "release " + quote(w.Title) + ": " + quote(w.Old) + " → " + quote(w.New)
	case w.Field == "label" || w.Field == "assignee":
		if w.New == "" {
			return on + "remove the " + w.Field + " " + quote(w.Old)
		}
		return on + "add the " + w.Field + " " + quote(w.New)
	}
	return on + w.Field + " " + quote(w.Old) + " → " + quote(w.New)
}

func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// PlainLine is a text on one line, without what could move a terminal's
// cursor or turn its text around: a forge's text must not redraw the
// question a person answers.
func PlainLine(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsControl(r) && !unicode.IsSpace(r), unicode.Is(unicode.Bidi_Control, r):
			return -1
		}
		return r
	}, s)
	return strings.Join(strings.Fields(s), " ")
}

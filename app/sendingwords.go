package app

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/guilbep/git-board/domain/issues/issuesync"
	"github.com/guilbep/git-board/forge"
)

// The summary in words: what a command prints before it asks, and so what
// the terminal UI shows, whose ":" runs the commands.

// Lines are the summary, a line for each thing it says: where, who may read
// it, and how much.
func (s *Sending) Lines() []string {
	out := []string{"this sends:"}
	for _, f := range s.Forges {
		out = append(out, "  "+f.where())
		if n := f.Counts.words(); n != "" {
			out = append(out, "    "+n)
		}
		if f.Held > 0 {
			out = append(out, "    "+count(f.Held, "issue", "issues")+" to create wait for --allow-create")
		}
	}
	if s.Project != nil {
		out = append(out, "  the GitHub Project "+PlainLine(s.Project.Name), "    "+count(s.Project.Edits, "value", "values")+" changed")
	}
	for _, l := range s.Left {
		out = append(out, fmt.Sprintf("  %s: can't be read, so nothing goes there: %s", PlainLine(l.Name), PlainLine(l.Why)))
	}
	if s.Git != nil {
		out = append(out, "  then the git push to "+PlainLine(s.Git.Remote)+" · "+audience(s.Git.Visibility), "    "+count(s.Git.Issues, "issue", "issues"))
	}
	if len(out) == 1 { // a board that can't be checked: its question says all
		return nil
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
	for _, f := range s.Forges {
		if len(f.Writes) == 0 {
			continue
		}
		out = append(out, "  "+f.where())
		for _, w := range f.Writes {
			out = append(out, "    "+w.words())
		}
		if more := f.writes - len(f.Writes); more > 0 {
			out = append(out, fmt.Sprintf("    and %d more", more))
		}
	}
	if s.Project != nil {
		out = append(out, "  the GitHub Project "+PlainLine(s.Project.Name)+": git board project push --check lists its values")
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
		out = append(out, fmt.Sprintf("%s was left out, its issues neither read nor written: %s", PlainLine(l.Name), PlainLine(l.Why)))
	}
	if s == nil {
		return out
	}
	for _, l := range s.Left {
		if !slices.ContainsFunc(left, func(x SendingLeft) bool { return x.Name == l.Name }) {
			out = append(out, fmt.Sprintf("%s couldn't be read before the send, so nothing went there: %s", PlainLine(l.Name), PlainLine(l.Why)))
		}
	}
	for _, f := range s.Forges {
		if v, read := s.now[f.key]; read && s.wider(f.key) {
			out = append(out, fmt.Sprintf("%s has more readers than you were told (now %s): nothing went there", PlainLine(f.Name), audience(v)))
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

// where is a forge, and who reads it: "gh · GitHub · owner/repo · public,
// everyone can read it".
func (f *SendingForge) where() string {
	kind := cmp.Or(map[string]string{"github": "GitHub", "gitlab": "GitLab"}[f.Kind], f.Kind)
	parts := slices.DeleteFunc([]string{f.Name, kind, f.Project}, func(p string) bool { return p == "" })
	return PlainLine(strings.Join(append(parts, audience(f.Visibility)), " · "))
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

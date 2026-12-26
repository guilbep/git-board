package ship

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/forge"
)

// What a commit's message says of the issues it is for: a group at the end
// of its first line, "(#222)" or "(#222, GB-12)", and a line of its own,
// "Refs: #222" or "Closes #222". A number anywhere else is only mentioned.
const issueRef = `(?:#\d+|[A-Z][A-Z0-9]*-\d+)`
const issueRefs = issueRef + `(?:(?:\s*,\s*|\s+and\s+|\s+)` + issueRef + `)*`

var (
	anIssue   = regexp.MustCompile(issueRef)
	endGroups = regexp.MustCompile(`(?:\s*\(` + issueRefs + `\))+$`)
	refsLine  = regexp.MustCompile(`^(?i:refs?|references|close[sd]?|fix(?:es|ed)?|resolve[sd]?|implements)(?i::\s*|\s+)` + issueRefs + `\.?$`)
	revert    = regexp.MustCompile(`^This reverts commit ([0-9a-f]{40,64})\b`)
	breaks    = regexp.MustCompile(`^BREAKING[ -]CHANGE:\s*`)
)

// message is what one commit's message says.
type message struct {
	refs  []string // #222, GB-12
	what  string   // its BREAKING CHANGE texts, on one line
	title string   // a merge's first line after its subject, "" for none
	// undoes are the commits it reverts, as git writes it: a whole hash
	undoes []string
	undone bool // a later commit of the range reverts it, and none that one
}

func readMessage(text string, merge bool) message {
	var m message
	name := func(s string) {
		for _, ref := range anIssue.FindAllString(s, -1) {
			if !slices.Contains(m.refs, ref) {
				m.refs = append(m.refs, ref)
			}
		}
	}
	lines := strings.Split(text, "\n")
	first := strings.TrimSpace(lines[0])
	name(endGroups.FindString(first))
	if refsLine.MatchString(first) {
		name(first)
	}
	in := false // in the BREAKING CHANGE text, which goes on to an empty line
	for _, l := range lines[1:] {
		l = strings.TrimSpace(l)
		if merge && m.title == "" && l != "" && !refsLine.MatchString(l) {
			// a forge puts the request's title there
			m.title = l
			name(endGroups.FindString(l))
		}
		switch at := breaks.FindString(l); {
		case at != "":
			in, m.what = true, m.what+" "+l[len(at):]
		case l == "" || refsLine.MatchString(l) || trailer.MatchString(l):
			in = false
		case in:
			m.what += " " + l
		}
		if refsLine.MatchString(l) {
			name(l)
		}
		if g := revert.FindStringSubmatch(l); g != nil {
			m.undoes = append(m.undoes, g[1])
		}
	}
	m.what, m.title = oneLine(m.what), oneLine(m.title)
	return m
}

var trailer = regexp.MustCompile(`^[A-Z][A-Za-z]*(?:-[A-Za-z]+)*: \S`)

// oneLine is a commit's text on one line, without what could move a
// terminal's cursor or turn the text around.
func oneLine(s string) string {
	return strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && !unicode.IsSpace(r) || unicode.Is(unicode.Bidi_Control, r) {
			return -1
		}
		return r
	}, s)), " ")
}

var (
	ticks   = regexp.MustCompile("`+")
	mention = regexp.MustCompile(`(^|[^A-Za-z0-9])(@\w[\w.-]*(?:/\w[\w.-]*)*\w|@\w)`)
	acts    = strings.NewReplacer(`\`, `\\`, "<", `\<`, "[", `\[`, "`", "\\`")
)

// inert is a commit's text as Markdown for the notes, which are published:
// it is anyone's who can commit, so it calls nobody, and its HTML and links
// are text. What it has in backquotes stays so, and a mention goes there.
func inert(s string) string {
	var b strings.Builder
	plain := func(s string) {
		for s != "" {
			at := mention.FindStringSubmatchIndex(s)
			if at == nil {
				b.WriteString(acts.Replace(s))
				return
			}
			b.WriteString(acts.Replace(s[:at[4]]) + "`" + s[at[4]:at[5]] + "`")
			s = s[at[5]:]
		}
	}
	for {
		// a code span ends at as many backquotes as began it
		from := 0
		var span []int
		for span == nil {
			open := ticks.FindStringIndex(s[from:])
			if open == nil {
				plain(s)
				return b.String()
			}
			open[0], open[1] = open[0]+from, open[1]+from
			for _, end := range ticks.FindAllStringIndex(s[open[1]:], -1) {
				if end[1]-end[0] == open[1]-open[0] {
					span = []int{open[0], open[1] + end[1]}
					break
				}
			}
			from = open[1]
		}
		plain(s[:span[0]])
		b.WriteString(s[span[0]:span[1]])
		s = s[span[1]:]
	}
}

// brought is what the commits of a release say.
type brought struct {
	of     map[string][]message // of each merge, by its commit: the merge itself first
	direct int                  // the commits made on the trunk without a merge, less the reverts
}

// messages are what the commits on to since from ("": all) say: ms are the
// first-parent merges among them, oldest first. A commit is of the merge
// that brought it on to the trunk. One that a later commit reverts is said
// undone, a merge with all it brought; so is a merge whose one commit is.
func messages(ctx context.Context, dir, from, to string, ms []Merge) (brought, error) {
	out := brought{of: map[string][]message{}}
	revs := []string{"log", "--topo-order", "--format=%H%x00%P%x00%B%x00%x01", to}
	if from != "" {
		revs = append(revs, "^"+from)
	}
	text, err := Git(ctx, dir, append(revs, "--")...)
	if err != nil {
		return out, err
	}
	type commit struct {
		parents []string
		says    message
		holds   []string // a merge's: what it brought, newest first
	}
	all := map[string]*commit{}
	var order []string // newest first
	for rec := range strings.SplitSeq(text, "\x00\x01") {
		if f := strings.SplitN(strings.TrimLeft(rec, "\n"), "\x00", 3); len(f) == 3 {
			parents := strings.Fields(f[1])
			all[f[0]] = &commit{parents: parents, says: readMessage(f[2], len(parents) > 1)}
			order = append(order, f[0])
		}
	}
	// the trunk itself is no merge's: oldest merge first, what is reached
	// and not taken yet came with it
	taken := map[string]bool{}
	head, err := Git(ctx, dir, "rev-parse", "--verify", to+"^{commit}")
	if err != nil {
		return out, err
	}
	for c := all[head]; c != nil; c = all[head] {
		taken[head] = true
		if len(c.parents) < 2 && len(c.says.undoes) == 0 {
			out.direct++
		}
		if len(c.parents) == 0 {
			break
		}
		head = c.parents[0]
	}
	alone := map[string]string{} // a merge's one commit -> the merge
	for _, m := range ms {
		c := all[m.Commit]
		if c == nil || len(c.parents) == 0 {
			continue
		}
		todo := slices.Clone(c.parents[1:])
		for len(todo) > 0 {
			id := todo[len(todo)-1]
			todo = todo[:len(todo)-1]
			if x := all[id]; x != nil && !taken[id] {
				taken[id] = true
				c.holds = append(c.holds, id)
				todo = append(todo, x.parents...)
			}
		}
		if len(c.holds) == 1 {
			alone[c.holds[0]] = m.Commit
		}
	}
	// the newest first: a revert that is reverted itself undoes nothing
	for _, id := range order {
		c := all[id]
		if c.says.undone {
			continue
		}
		for _, was := range c.says.undoes {
			if m := alone[was]; m != "" {
				was = m
			}
			if x := all[was]; x != nil {
				x.says.undone = true
				for _, h := range x.holds {
					all[h].says.undone = true
				}
			}
		}
	}
	for _, m := range ms {
		if c := all[m.Commit]; c != nil {
			says := []message{c.says}
			for _, h := range slices.Backward(c.holds) {
				says = append(says, all[h].says)
			}
			out.of[m.Commit] = says
		}
	}
	return out, nil
}

// refersTo says how a commit's "#222" names an issue: it is a number of the
// forge, never the board's own. Two forges can both have a #222: it is the
// one of the releases' repository, once an issue is linked there.
func (r *Runner) refersTo(ctx context.Context, all []issues.Issue) func(ref string, is issues.Issue) bool {
	home := ""
	if url, err := Git(ctx, r.Dir, "remote", "get-url", r.Cfg.RemoteName()); err == nil {
		if t, _ := forge.FromRemote(url); t.Project != "" {
			home = strings.ToLower("//" + t.Host + "/" + t.Project + "/")
		}
	}
	at := func(f issues.Forge) bool { return strings.Contains(strings.ToLower(f.URL), home) }
	if home == "" || !slices.ContainsFunc(all, func(is issues.Issue) bool { return slices.ContainsFunc(is.Forges, at) }) {
		at = func(issues.Forge) bool { return true }
	}
	return func(ref string, is issues.Issue) bool {
		n, onForge := strings.CutPrefix(ref, "#")
		if !onForge {
			return is.Number == ref
		}
		return slices.ContainsFunc(is.Forges, func(f issues.Forge) bool { return f.Number == n && at(f) })
	}
}

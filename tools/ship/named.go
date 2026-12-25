package ship

import (
	"context"
	"regexp"
	"slices"
	"strings"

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
	breaks    = regexp.MustCompile(`^BREAKING[ -]CHANGE:\s*`)
)

// message is what one commit's message says.
type message struct {
	refs  []string // #222, GB-12
	what  string   // its BREAKING CHANGE text, on one line
	title string   // a merge's first line after its subject, "" for none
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
		case at != "" && m.what == "":
			in, m.what = true, l[len(at):]
		case l == "" || refsLine.MatchString(l) || trailer.MatchString(l):
			in = false
		case in:
			m.what = strings.TrimSpace(m.what + " " + l)
		}
		if refsLine.MatchString(l) {
			name(l)
		}
	}
	return m
}

var trailer = regexp.MustCompile(`^[A-Z][A-Za-z]*(?:-[A-Za-z]+)*: \S`)

// messages are what the commits of each merge of ms say, the merge itself
// first: ms are the first-parent merges on to since from ("": all), oldest
// first. A commit is of the merge that brought it on to the trunk.
func messages(ctx context.Context, dir, from, to string, ms []Merge) (map[string][]message, error) {
	revs := []string{"log", "--topo-order", "--format=%H%x00%P%x00%B%x00%x01", to}
	if from != "" {
		revs = append(revs, "^"+from)
	}
	out, err := Git(ctx, dir, append(revs, "--")...)
	if err != nil {
		return nil, err
	}
	type commit struct {
		parents []string
		text    string
	}
	all := map[string]commit{}
	for rec := range strings.SplitSeq(out, "\x00\x01") {
		if f := strings.SplitN(strings.TrimLeft(rec, "\n"), "\x00", 3); len(f) == 3 {
			all[f[0]] = commit{strings.Fields(f[1]), f[2]}
		}
	}
	// the trunk itself is no merge's: oldest merge first, what is reached
	// and not taken yet came with it
	taken := map[string]bool{}
	head, err := Git(ctx, dir, "rev-parse", "--verify", to+"^{commit}")
	if err != nil {
		return nil, err
	}
	for c, ok := all[head]; ok; c, ok = all[head] {
		if taken[head] = true; len(c.parents) == 0 {
			break
		}
		head = c.parents[0]
	}
	of := map[string][]message{}
	for _, m := range ms {
		c, ok := all[m.Commit]
		if !ok || len(c.parents) == 0 {
			continue
		}
		of[m.Commit] = append(of[m.Commit], readMessage(c.text, true))
		var came []message
		todo := slices.Clone(c.parents[1:])
		for len(todo) > 0 {
			id := todo[len(todo)-1]
			todo = todo[:len(todo)-1]
			if c, ok := all[id]; ok && !taken[id] {
				taken[id] = true
				came = append(came, readMessage(c.text, len(c.parents) > 1))
				todo = append(todo, c.parents...)
			}
		}
		slices.Reverse(came) // the oldest first
		of[m.Commit] = append(of[m.Commit], came...)
	}
	return of, nil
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

package issues

import (
	"html"
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

// PlacesIn are the projects a text names, for what must not miss one: a send
// to a forge that others can read (app/privatenames.go). It is wide on
// purpose. A page's links (web/src/richtext.ts) and an issue's name
// (ParseAddress) are read strictly; here a place read by mistake costs a
// person one yes, and one missed is public. It reads an address whatever
// surrounds it, the page of an issue or of a pull request, and what git
// clones, behind the escapes that Markdown, HTML and a URL have. A place with
// no Host is the short form that a forge links itself, owner/repo#12: a
// project on the host that shows the text, or no project at all.
func PlacesIn(text string) []Place {
	text = unescaped(text)
	var out []Place
	for _, m := range placeWord.FindAllStringIndex(text, -1) {
		word, after := text[m[0]:m[1]], text[m[1]:]
		p, ok := placeIn(word, after)
		if !ok || !strings.Contains(p.Path, "/") { // node.js/express#12 has no host: a forge's project has an owner
			if s, short := shortIn(word, after); short {
				p, ok = s, true
			}
		}
		if ok {
			out = append(out, p)
		}
	}
	return out
}

var (
	placeWord = regexp.MustCompile(`[A-Za-z0-9_.~+:/@-]+`)
	// a host at the end of a word: parent:gitlab.epfl.ch, see...gitlab.epfl.ch
	hostEnd = regexp.MustCompile(`((?:[A-Za-z0-9](?:[A-Za-z0-9-]*[A-Za-z0-9])?\.)+[A-Za-z0-9](?:[A-Za-z0-9-]*[A-Za-z0-9])?(?::[0-9]{1,5})?|[A-Za-z0-9](?:[A-Za-z0-9-]*[A-Za-z0-9])?:[0-9]{1,5}|localhost)\.?$`)
	gitAt   = regexp.MustCompile(`@?([A-Za-z0-9.-]+):(.+)$`)
	// what follows a project's path on a forge's page
	pageEnd = regexp.MustCompile(`(?i)/(?:-/)?(?:issues(?:/incident)?|work_items|pull|merge_requests|discussions)/[0-9].*$`)
	// on a web page's address, #section-2 is a heading, and #GB-12 a number
	webNumber   = regexp.MustCompile(`^#(?:[0-9]|[A-Z][A-Z0-9]*-[0-9]|(?i:git-board-[0-9a-f]))`)
	forgeNumber = regexp.MustCompile(`^[#!][0-9]`)
	anyNumber   = regexp.MustCompile(`(?i)^(?:![0-9]|#(?:[0-9]|[a-z][a-z0-9]*-[0-9]|[0-9a-f]{7}|git-board-[0-9a-f]))`)
	percent     = regexp.MustCompile(`%[0-9A-Fa-f]{2}`)
	slashed     = regexp.MustCompile(`\\([[:punct:]])`)
)

// unescaped is a text with its escapes read, and without the characters
// nobody sees. An escape can hold another: three times at most.
func unescaped(s string) string {
	for range 3 {
		was := s
		s = html.UnescapeString(s)
		s = percent.ReplaceAllStringFunc(s, func(e string) string {
			if d, err := url.PathUnescape(e); err == nil && d[0] < 0x80 {
				return d
			}
			return e
		})
		s = slashed.ReplaceAllString(s, "$1")
		if s == was {
			break
		}
	}
	return strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s)
}

// shortIn is the owner/repo of owner/repo#12, whatever surrounds it.
func shortIn(word, after string) (Place, bool) {
	if strings.Contains(word, "://") || !forgeNumber.MatchString(after) {
		return Place{}, false
	}
	word = word[strings.LastIndex(word, ":")+1:]
	if i := strings.LastIndex(word, ".."); i >= 0 {
		word = word[i+2:]
	}
	p, ok := NewPlace("localhost", strings.TrimLeft(word, "._~+/@-")) // any host: the path is what it checks
	return Place{Path: p.Path}, ok && strings.Contains(p.Path, "/")
}

// placeIn is the project a word names, when what it is or what follows it
// says that it names one.
func placeIn(word, after string) (Place, bool) {
	scheme, rest, web := "", word, false
	if i := strings.LastIndex(word, "://"); i >= 0 {
		scheme, rest = strings.ToLower(word[:i]), word[i+3:]
		web = strings.HasSuffix(scheme, "http") || strings.HasSuffix(scheme, "https")
	}
	clone := scheme != "" && !web
	first, path, ok := strings.Cut(rest, "/")
	if at := strings.LastIndex(first, "@"); at >= 0 && scheme != "" {
		first = first[at+1:]
	}
	if scheme == "" && (!ok || hostEnd.FindString(first) == "") {
		// git@host:path, host:path.git, or host:path#12
		if m := gitAt.FindStringSubmatch(rest); m != nil && (strings.Contains(first, "@") || strings.Contains(m[2], ".git") || strings.Contains(m[1], ".") && anyNumber.MatchString(after)) {
			first, path, clone = m[1], m[2], true
		}
	}
	host := hostEnd.FindString(first)
	for host == "" && path != "" { // a/gitlab.epfl.ch/lab/secret
		first, path, _ = strings.Cut(path, "/")
		host = hostEnd.FindString(first)
	}
	host = strings.TrimSuffix(host, ".")
	if host == "" {
		return Place{}, false
	}
	path = "/" + path
	switch {
	case pageEnd.MatchString(path):
		path = pageEnd.ReplaceAllString(path, "")
	case web && webNumber.MatchString(after), !web && anyNumber.MatchString(after):
		path, _, _ = strings.Cut(path, "/-/")
	default:
		path = strings.TrimRight(path, "/.-_~+:")
		if !clone && !strings.HasSuffix(path, ".git") {
			return Place{}, false
		}
	}
	if clone || strings.HasSuffix(path, ".git") {
		path = strings.TrimSuffix(path, ".git")
	}
	if h, port, ok := strings.Cut(host, ":"); ok && (clone || web && (port == "443" || port == "80")) {
		host = h // no web page's port
	}
	parts := strings.FieldsFunc(path, func(r rune) bool { return r == '/' })
	return NewPlace(host, strings.Join(parts, "/"))
}

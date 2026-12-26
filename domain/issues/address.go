package issues

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

// The full address of an issue (docs/plans/256-full-issue-addresses.md):
// github.com/guilbep/git-board#222, an issue's page on its forge, or a link
// that holds its id. It is read here from the text alone: no git, no board,
// no network. What it names in this repository is names.go's to say.

// maxAddress is the most an address holds: the text can come from anyone.
// A number has 10 digits at most, a longer one is read as an id.
const maxAddress = 500

// Place is a project on a forge, or on any host origin names: its web host,
// with a port when the page has one, and its path. Small and capital letters
// are the same in both.
type Place struct{ Host, Path string }

// Same says two places are one, letters' case aside.
func (p Place) Same(q Place) bool {
	return strings.EqualFold(p.Host, q.Host) && strings.EqualFold(p.Path, q.Path)
}

func (p Place) String() string { return p.Host + "/" + p.Path }

// Address is an issue as an address names it.
type Address struct {
	Place
	// Name is what follows the #: a forge's number (222), a project number
	// (GB-121), or an id's first 7 characters or more. "" for a project's
	// page, in a link whose ID alone says the issue.
	Name string
	ID   string // the whole id, in a link git-board made; else ""
}

// String is the address as a person reads and writes it.
func (a Address) String() string {
	if a.Name == "" {
		return a.Place.String()
	}
	return a.Place.String() + "#" + a.Name
}

var (
	// a host without a dot or a port is a word: guilbep/git-board#222 has
	// no host, and is no address
	addressHost = regexp.MustCompile(`^(([A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?\.)+[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?(:[0-9]{1,5})?|[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?:[0-9]{1,5}|localhost)$`)
	addressPart = regexp.MustCompile(`^[A-Za-z0-9_.~+-]+$`)
	forgeDigits = regexp.MustCompile(`^[1-9][0-9]{0,9}$`)
	projectName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]*-[1-9][0-9]{0,9}$`)
	idName      = regexp.MustCompile(`^[0-9a-f]{7,40}$`)
	wholeID     = regexp.MustCompile(`^[0-9a-f]{40}$`)
	request     = regexp.MustCompile(`^![0-9]+$`)
	inText      = regexp.MustCompile(`https?://[^\s<>()\[\]"'` + "`" + `]+#` + linkMark + `[0-9a-f]{40}|[A-Za-z0-9.-]+(?::[0-9]{1,5})?(?:/[A-Za-z0-9_.~+-]+)+#[A-Za-z0-9-]+`)
)

// linkMark comes before the id, after the last # of a link git-board made.
// GitHub and GitLab ignore it.
const linkMark = "git-board-"

// ErrRequest is a name of a merge request or a pull request.
var ErrRequest = errors.New("a merge request or a pull request, not an issue")

// IsAddress says a name is to be read as an address: nothing else that
// names an issue has a slash. !12 is here too, for its refusal.
func IsAddress(name string) bool { return strings.Contains(name, "/") || request.MatchString(name) }

// NewPlace is the project at path on host, when both are ones an address can
// hold: a path with .., an empty part or a control character has none.
func NewPlace(host, path string) (Place, bool) {
	if !addressHost.MatchString(host) || path == "" {
		return Place{}, false
	}
	for part := range strings.SplitSeq(path, "/") {
		if !addressPart.MatchString(part) || part == "." || part == ".." || part == "-" {
			return Place{}, false
		}
	}
	return Place{Host: host, Path: path}, len(host)+len(path) < maxAddress
}

// ParseAddress reads host/path#222, host/path#GB-121, host/path#1f3c222, an
// issue's page on a forge, and a link git-board made.
func ParseAddress(s string) (Address, error) {
	if len(s) > maxAddress {
		return Address{}, fmt.Errorf("an address has %d characters at most", maxAddress)
	}
	if request.MatchString(s) {
		return Address{}, ErrRequest
	}
	if low := strings.ToLower(s); strings.HasPrefix(low, "https://") || strings.HasPrefix(low, "http://") {
		a, _, err := parsePage(s)
		return a, err
	}
	bad := errors.New("not an issue's address: write host/path#number, or the link of its page")
	where, name, ok := strings.Cut(s, "#")
	if !ok {
		if at, _, found := strings.Cut(s, "!"); found && strings.Contains(at, "/") {
			return Address{}, ErrRequest
		}
		return Address{}, bad
	}
	host, path, _ := strings.Cut(where, "/")
	p, ok := NewPlace(host, path)
	if !ok || !forgeDigits.MatchString(name) && !projectName.MatchString(name) && !idName.MatchString(name) {
		return Address{}, bad
	}
	return Address{Place: p, Name: name}, nil
}

// parsePage reads the URL of an issue's page, or of a project's when it
// carries an issue's id. page is the URL without what follows the path.
func parsePage(s string) (a Address, page string, err error) {
	bad := errors.New("not the page of an issue on a forge")
	u, err := url.Parse(s)
	if err != nil || u.User != nil || u.Opaque != "" || strings.Contains(u.EscapedPath(), "%") {
		return Address{}, "", bad
	}
	if id, ok := strings.CutPrefix(u.Fragment, linkMark); ok && wholeID.MatchString(id) {
		a.ID = id
	}
	host, scheme := u.Host, strings.ToLower(u.Scheme)
	if h, ok := strings.CutSuffix(host, map[string]string{"https": ":443", "http": ":80"}[scheme]); ok {
		host = h
	}
	parts := strings.Split(strings.TrimSuffix(strings.TrimPrefix(u.Path, "/"), "/"), "/")
	page = scheme + "://" + host + "/" + strings.Join(parts, "/")
	if n := len(parts); n > 2 {
		switch parts[n-2] {
		case "pull", "merge_requests":
			return Address{}, "", ErrRequest
		case "issues", "work_items": // GitLab's page of an issue has both names
			if !forgeDigits.MatchString(parts[n-1]) {
				return Address{}, "", bad
			}
			a.Name, parts = parts[n-1], parts[:n-2]
			if len(parts) > 1 && parts[len(parts)-1] == "-" {
				parts = parts[:len(parts)-1]
			}
		}
	}
	p, ok := NewPlace(host, strings.Join(parts, "/"))
	if !ok || a.Name == "" && a.ID == "" {
		return Address{}, "", bad
	}
	a.Place = p
	return a, page, nil
}

// AddressesIn are the addresses a text holds, in the forms git-board gives:
// host/path#name, and a link that holds an id. A forge's link that a person
// pasted is none of them. web/src/richtext.ts reads the first form the same.
func AddressesIn(text string) []Address {
	var out []Address
	for _, m := range inText.FindAllStringIndex(text, -1) {
		s := text[m[0]:m[1]]
		if m[0] > 0 && !strings.Contains(s, "://") && strings.ContainsRune("/@#_~+", rune(text[m[0]-1])) {
			continue // the end of a longer word: a URL, a path
		}
		if m[1] < len(text) && text[m[1]] == '_' {
			continue
		}
		if a, err := ParseAddress(s); err == nil {
			out = append(out, a)
		}
	}
	return out
}

// markdownLink is a link to an issue that holds its id: the address and the
// title, on the issue's page, or its project's.
func markdownLink(a Address, title, page, id string) string {
	title = strings.Map(func(r rune) rune {
		switch {
		case unicode.Is(unicode.Bidi_Control, r):
			return -1
		case unicode.IsControl(r):
			return ' '
		}
		return r
	}, title)
	var b strings.Builder
	for _, r := range strings.Join(strings.Fields(title), " ") {
		if strings.ContainsRune("\\[]<>*_`&", r) { // they could end the link, or format it
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return "[" + strings.TrimSpace(a.String()+" "+b.String()) + "](" + page + "#" + linkMark + id + ")"
}

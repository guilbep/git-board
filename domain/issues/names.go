package issues

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/guilbep/git-board/kernel"
)

// The one reader of an issue's name (docs/plans/256-full-issue-addresses.md,
// decision 1): an id, a project number, a forge's number, bare digits, an
// address. It never picks one of two issues: it names them (AmbiguousError).

// Site is a project this repository answers to: origin, or one of its
// forges.
type Site struct {
	Place            // zero when the settings give its number alone
	Sync   kernel.ID // its links' sync entity, "" for no known forge
	Origin bool
	Backup bool // its table's way is push: it gives no address to share
}

// Found is the issue a name gives.
type Found struct {
	ID kernel.ID
	// Note is what the person should know, "" for nothing: the link's id
	// is another one than the issue's.
	Note string
}

// ElsewhereError is an address of another repository: a not found, and an
// answer of its own.
type ElsewhereError struct{ Address Address }

func (e *ElsewhereError) Error() string {
	return e.Address.String() + " is in another repository, not in this one"
}
func (e *ElsewhereError) Unwrap() error { return ErrNotFound }

// AmbiguousError is a name of several issues. It names each of them, and
// what to write instead.
type AmbiguousError struct {
	Name string
	Can  []Meaning
}

// Meaning is one issue a name can mean.
type Meaning struct {
	ID    kernel.ID
	Title string
	Use   string // the name that means this one alone
	Where string // the forge's project, for a forge's number
}

// maxMeanings is how many issues a refusal names.
const maxMeanings = 5

func (e *AmbiguousError) Error() string {
	var can, use []string
	for i, m := range e.Can {
		if i == maxMeanings {
			rest := fmt.Sprintf("%d more", len(e.Can)-i)
			can, use = append(can, rest), append(use, "a longer name")
			break
		}
		says := m.Use
		if m.Where != "" {
			says += " on " + m.Where
		}
		can, use = append(can, says+" ("+shortTitle(m.Title)+")"), append(use, m.Use)
	}
	or := func(l []string) string {
		return strings.Join(l[:len(l)-1], ", ") + " or " + l[len(l)-1]
	}
	return e.Name + " can mean " + or(can) + ". Use " + or(use) + "."
}
func (e *AmbiguousError) Unwrap() error { return kernel.ErrAmbiguous }

// shortTitle is a title in a sentence: one line of 60 characters, without
// what could redraw a terminal.
func shortTitle(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && !unicode.IsSpace(r) || unicode.Is(unicode.Bidi_Control, r) {
			return -1
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 60 {
		return string(r[:59]) + "…"
	}
	return s
}

// shortDigits is a name that can be a number or an id: 7 digits and more
// are an id's.
var shortDigits = regexp.MustCompile(`^[0-9]{1,6}$`)

// Resolve is the whole id an issue's name gives (Find). What the person
// should know is told to Notice.
func (s *Service) Resolve(ctx context.Context, name string) (kernel.ID, error) {
	f, err := s.Find(ctx, name)
	if f.Note != "" {
		s.notice("%s", f.Note)
	}
	return f.ID, err
}

// Find reads an issue's name. A prefix of an id is asked of the view; the
// others read the list.
func (s *Service) Find(ctx context.Context, name string) (Found, error) {
	if !numberName.MatchString(name) && !shortDigits.MatchString(name) && !IsAddress(name) {
		id, err := Kind.Resolve(ctx, s.Board, name)
		return Found{ID: id}, err
	}
	all, err := s.List(ctx, ListReq{})
	if err != nil {
		return Found{}, err
	}
	is, note, err := FindIn(all, s.sites(ctx), name, 1)
	return Found{kernel.ID(is.ID), note}, err
}

func (s *Service) sites(ctx context.Context) []Site {
	if s.Sites == nil {
		return nil
	}
	return s.Sites(ctx)
}

// FindIn is the issue of all that name gives, in a repository that answers
// to sites. A prefix of an id has minID characters at least. note is
// Found's.
func FindIn(all []Issue, sites []Site, name string, minID int) (is Issue, note string, err error) {
	if IsAddress(name) {
		return findAddress(all, sites, name)
	}
	var ms []match
	number, forge := strings.CutPrefix(name, "#")
	digits := shortDigits.MatchString(name)
	id := strings.ToLower(name)
	for i := range all {
		is := &all[i]
		switch {
		case !forge && is.Number != "" && (strings.EqualFold(is.Number, name) || digits && strings.HasSuffix(is.Number, "-"+name)):
			ms = append(ms, match{is, byNumber})
		case (forge || digits) && is.HasForgeNumber(number):
			ms = append(ms, match{is, byForge})
		case !forge && len(name) >= minID && strings.HasPrefix(is.ID, id):
			ms = append(ms, match{is, byID})
		}
	}
	if len(ms) == 0 && forge {
		for _, is := range all {
			if strings.HasSuffix(is.Number, "-"+number) {
				return Issue{}, "", fmt.Errorf("%w: no issue is %s on a forge. %s is %s: use that name", ErrNotFound, name, is.Number, shortTitle(is.Title))
			}
		}
	}
	is, err = one(name, number, ms)
	return is, "", err
}

// match is an issue a name can mean, and how.
type match struct {
	is *Issue
	by int
}

const (
	byNumber = iota
	byForge
	byID
)

// one is the issue of the matches, refused when there are several: named by
// what tells each from the others.
func one(name, number string, ms []match) (Issue, error) {
	switch len(ms) {
	case 0:
		return Issue{}, fmt.Errorf("%w: issue %s", ErrNotFound, name)
	case 1:
		return *ms[0].is, nil
	}
	e := &AmbiguousError{Name: name}
	forges := 0
	for _, m := range ms {
		if m.by == byForge {
			forges++
		}
	}
	for _, m := range ms {
		c := Meaning{ID: kernel.ID(m.is.ID), Title: m.is.Title, Use: shortID(m.is.ID)}
		switch m.by {
		case byNumber:
			c.Use = m.is.Number
		case byForge:
			i := slices.IndexFunc(m.is.Forges, func(f Forge) bool { return f.Number == number })
			if a, _, err := parsePage(m.is.Forges[i].URL); err == nil && a.Name == number {
				c.Use, c.Where = "#"+number, a.Place.String()
				if forges > 1 {
					c.Use, c.Where = a.String(), ""
				}
			}
		}
		e.Can = append(e.Can, c)
	}
	for i, c := range e.Can { // two copies on one place: only the id tells them apart
		if slices.ContainsFunc(e.Can[i+1:], func(d Meaning) bool { return d.Use == c.Use }) {
			for j := range e.Can {
				if e.Can[j].Use == c.Use {
					e.Can[j].Use = shortID(string(e.Can[j].ID))
				}
			}
		}
	}
	return Issue{}, e
}

// shortID is an id as a person writes it: its first 7 characters, and more
// up to a letter, as digits alone could be a number.
func shortID(id string) string {
	n := min(7, len(id))
	for n < len(id) && strings.Trim(id[:n], "0123456789") == "" {
		n++
	}
	return id[:n]
}

// findAddress reads an address: the id of a link first, as it holds when the
// project has another name, then the place and the name.
func findAddress(all []Issue, sites []Site, name string) (Issue, string, error) {
	a, err := ParseAddress(name)
	if errors.Is(err, ErrRequest) {
		return Issue{}, "", fmt.Errorf("%w: %s is %w", ErrNotFound, shortTitle(name), err)
	}
	if err != nil {
		return Issue{}, "", fmt.Errorf("%w: %s: %w", ErrNotFound, shortTitle(name), err)
	}
	if a.ID != "" {
		if i := slices.IndexFunc(all, func(is Issue) bool { return is.ID == a.ID }); i >= 0 {
			return all[i], "", nil
		}
	}
	// the project's links: by the name each kept, and by the sync entity,
	// one for a project whatever its name was
	syncs := map[kernel.ID]bool{}
	here := false
	for _, s := range sites {
		if s.Same(a.Place) {
			here = true
			if s.Sync != "" {
				syncs[s.Sync] = true
			}
		}
	}
	for _, is := range all {
		for _, f := range is.Forges {
			if !syncs[f.Sync] && onPlace(f.URL, a.Place) {
				here = true
				if f.Sync != "" {
					syncs[f.Sync] = true
				}
			}
		}
	}
	if !here {
		return Issue{}, "", &ElsewhereError{a}
	}
	if a.Name == "" {
		return Issue{}, "", fmt.Errorf("%w: the issue of this link, %s on %s", ErrNotFound, shortID(a.ID), a.Place)
	}
	var ms []match
	for i := range all {
		is := &all[i]
		switch {
		case strings.EqualFold(is.Number, a.Name):
			ms = append(ms, match{is, byNumber})
		case slices.ContainsFunc(is.Forges, func(f Forge) bool {
			return f.Number == a.Name && (syncs[f.Sync] || onPlace(f.URL, a.Place))
		}):
			ms = append(ms, match{is, byForge})
		case len(a.Name) >= 7 && strings.HasPrefix(is.ID, a.Name):
			ms = append(ms, match{is, byID})
		}
	}
	is, err := one(a.String(), a.Name, ms)
	if err == nil && a.ID != "" {
		return is, fmt.Sprintf("the link's id, %s, is not here: %s is %s now", shortID(a.ID), a, shortID(is.ID)), nil
	}
	return is, "", err
}

// onPlace says an issue's page is on a project: parsePage's answer, for the
// many links of a list.
func onPlace(page string, p Place) bool {
	_, rest, ok := strings.Cut(page, "://")
	n := len(p.Host)
	if !ok || len(rest) < n || !strings.EqualFold(rest[:n], p.Host) {
		return false
	}
	a, _, err := parsePage(page)
	return err == nil && a.Name != "" && a.Place.Same(p)
}

// addressOf is the issue's own address, the page a link to it opens, and
// ok false when it has none: its number on origin's project, else on its
// first forge that is no backup, else origin's place with its project number
// or its id.
func (is Issue) addressOf(sites []Site) (a Address, page string, ok bool) {
	type copied struct {
		a    Address
		page string
		sync kernel.ID
	}
	var on []copied
	for _, f := range is.Forges {
		if a, page, err := parsePage(f.URL); err == nil && a.Name != "" && a.Name == f.Number {
			on = append(on, copied{Address{Place: a.Place, Name: a.Name}, page, f.Sync})
		}
	}
	var origin []Place
	backups := map[kernel.ID]bool{}
	for _, s := range sites {
		if s.Backup && s.Sync != "" {
			backups[s.Sync] = true
		}
		if !s.Origin {
			continue
		}
		origin = append(origin, s.Place)
		for _, c := range on {
			if c.a.Same(s.Place) || s.Sync != "" && c.sync == s.Sync {
				return Address{Place: s.Place, Name: c.a.Name}, c.page, true
			}
		}
	}
	for _, c := range on {
		if !backups[c.sync] {
			return c.a, c.page, true
		}
	}
	if len(origin) == 0 {
		return Address{}, "", false
	}
	a = Address{Place: origin[0], Name: shortID(is.ID)}
	if projectName.MatchString(is.Number) {
		a.Name = is.Number
	}
	return a, "https://" + origin[0].String(), true
}

// Addresses are the full addresses that name the issue: its own, and the one
// of each forge it is on.
func (th Thread) Addresses() []string {
	var out []string
	if th.Address != "" {
		out = append(out, th.Address)
	}
	for _, f := range th.Forges {
		if a, _, err := parsePage(f.URL); err == nil && a.Name != "" && a.Name == f.Number && !slices.Contains(out, a.String()) {
			out = append(out, a.String())
		}
	}
	return out
}

// WithAddress are the issues whose own address starts with prefix, each with
// that address: a shell's completion.
func (s *Service) WithAddress(ctx context.Context, all []Issue, prefix string) (out []Thread) {
	sites := s.sites(ctx)
	for _, is := range all {
		if a, _, ok := is.addressOf(sites); ok && len(a.String()) >= len(prefix) && strings.EqualFold(a.String()[:len(prefix)], prefix) {
			out = append(out, Thread{Issue: is, Address: a.String()})
		}
	}
	return out
}

// addressed gives the thread its address, and the link to copy.
func (th *Thread) addressed(sites []Site) {
	if a, page, ok := th.addressOf(sites); ok {
		th.Address, th.Link = a.String(), markdownLink(a, th.ShownTitle(), page, th.ID)
	}
}

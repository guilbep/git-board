package issues

import (
	"errors"
	"strings"
	"testing"

	"github.com/guilbep/git-board/kernel"
	bsync "github.com/guilbep/git-board/sync"
)

// on is an issue: its id's start, its project number, the pages it is on.
func on(id, number, title string, pages ...string) Issue {
	is := Issue{ID: id + strings.Repeat("a", 40-len(id)), Number: number, Title: title, Counted: number != ""}
	for _, p := range pages {
		a, _, _ := parsePage(p)
		is.Forges = append(is.Forges, Forge{Name: ForgeName(p), URL: p, Number: a.Name, Sync: bsync.StateID(a.Place.String())})
	}
	return is
}

func site(host, path string, set ...func(*Site)) Site {
	s := Site{Place: Place{host, path}, Sync: bsync.StateID(host + "/" + path)}
	for _, f := range set {
		f(&s)
	}
	return s
}

func isOrigin(s *Site) { s.Origin = true }
func isBackup(s *Site) { s.Backup = true }

// Every name an issue has, and those that can mean two: never one of the
// two. want is the start of the id, else a part of the refusal.
func TestFindIn(t *testing.T) {
	t.Parallel()
	const gh, gl = "https://github.com/o/r/issues/", "https://gitlab.lab.ch:8443/a/b/c/-/issues/"
	renamed := on("e5", "GB-9", "Renamed", "https://github.com/o/old/issues/40")
	renamed.Forges[0].Sync = bsync.StateID("github.com/o/r")
	strayed := on("9a", "GB-14", "Its link is on another project", "https://github.com/o/other/issues/8") // in o/r's records
	strayed.Forges[0].Sync = bsync.StateID("github.com/o/r")
	board := []Issue{
		on("a1b2c3d", "GB-222", "Export\x1b CSV", gh+"7"),
		on("b1", "GB-5", "Say what a send writes", gh+"222"),
		on("c1", "GB-6", "Two forges", gh+"30", gl+"31"),
		on("d1", "GB-7", "The other 31", gh+"31"),
		on("333444e", "GB-8", "Digits"),
		renamed,
		on("333555e", "", "No number yet"),
		on("f1", "GB-12", "Its own number twice", gh+"12"),
		strayed,
		on("d7", "GB-13", "Ours", gh+"70"),
	}
	sites := []Site{site("github.com", "me/r", isOrigin), site("github.com", "o/r"), site("git.lab.ch", "x")}
	id := func(n int) string { return board[n].ID }
	for _, c := range []struct{ name, want string }{
		{"GB-222", "a1b2c3d"}, {"gb-222", "a1b2c3d"}, {"#222", "b1"},
		{"222", "222 can mean GB-222 (Export CSV) or #222 on github.com/o/r (Say what a send writes). Use GB-222 or #222."},
		{"5", "b1"}, {"30", "c1"}, {"3334", "no issue has number 3334; 333444e (Digits) starts with it: use that name"}, {"9", "e5"}, {"12", "f1"},
		{"333", "no issue has number 333; 333444e (Digits), 333555e (No number yet) start with it: use one of those names"},
		{"333444e", "333444e"}, {"a1b2", "a1b2c3d"},
		{"#31", "Use gitlab.lab.ch:8443/a/b/c#31 or github.com/o/r#31."},
		{"#5", "no issue is #5 on a forge. GB-5 is Say what a send writes"},
		{"99", "not found: issue 99"},

		{"github.com/o/r#222", "b1"}, {"GitHub.com/O/R#222", "b1"}, {gh + "222#issuecomment-1", "b1"},
		{"gitlab.lab.ch:8443/a/b/c#31", "c1"}, {gl + "31", "c1"},
		{"gitlab.lab.ch/a/b/c#31", "elsewhere"}, // another port, another host
		{"github.com/o/r#GB-222", "a1b2c3d"}, {"github.com/o/r#a1b2c3d", "a1b2c3d"},
		{"github.com/me/r#gb-222", "a1b2c3d"}, {"git.lab.ch/x#GB-222", "a1b2c3d"}, // a fork, an unknown host
		{"github.com/me/r#222", "not found"},                       // the fork has no such issue: not the original's
		{"github.com/o/old#40", "e5"}, {"github.com/o/r#40", "e5"}, // its old name and its new one
		{"github.com/o/other#70", "not found"}, {"github.com/o/other#8", "9"}, // one link there lends no other
		{"github.com/o/r#99", "not found: issue github.com/o/r#99"},
		{"github.com/o/rr#222", "elsewhere"}, {"gitlab.epfl.ch/lab-a/project#12", "elsewhere"},
		{"https://gitlab.epfl.ch/lab-a/project/-/issues/222", "elsewhere"},
		{"https://github.com/o/r/pull/222", "not an issue"}, {"!222", "not an issue"},
		{"o/r#222", "not an issue's address"},

		// a link: its id first, whatever its address says now
		{gh + "222#git-board-" + id(1), "b1"}, {gh + "7#git-board-" + id(1), "b1 the link shows github.com/o/r#7, its id is GB-5, refused"},
		{gh + "99#git-board-" + id(1), "b1 the link shows github.com/o/r#99, its id is GB-5, refused"},                              // not pulled yet
		{"https://github.com/o/old/issues/40#git-board-" + id(1), "b1 the link shows github.com/o/old#40, its id is GB-5, refused"}, // GB-9's own link
		{"https://github.com/o/old/issues/41#git-board-" + id(1), "b1 the link shows github.com/o/old#41, its id is GB-5"},          // a project's old name
		{"https://moved.ch/x/y/issues/222#git-board-" + id(1), "b1 the link shows moved.ch/x/y#222, its id is GB-5"},
		{"https://moved.ch/x/y#git-board-" + id(1), "b1"},
		{gh + "7#git-board-" + anID, "a1b2c3d the link's id, 1f3c222, is not here: github.com/o/r#7 is a1b2c3d now"},
		{"https://github.com/o/r#git-board-" + anID, "not found"},
		{"https://moved.ch/x/y/issues/7#git-board-" + anID, "elsewhere"},
	} {
		is, f, err := FindIn(board, sites, c.name, 1)
		got := strings.TrimSpace(strings.TrimRight(is.ID, "a") + " " + f.Note)
		if f.Mismatch {
			got += ", refused"
		}
		var other *ElsewhereError
		switch {
		case errors.As(err, &other):
			got = "elsewhere"
		case err != nil:
			got = err.Error()
		}
		if err == nil && got != c.want || err != nil && (len(c.want) < 5 || !strings.Contains(got, c.want)) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
		if err != nil && !errors.Is(err, kernel.ErrNotFound) && !errors.Is(err, kernel.ErrAmbiguous) {
			t.Errorf("%s: %v is no not-found and no ambiguous name", c.name, err)
		}
	}
	// no issue has any number: digits start an id
	bare := []Issue{on("333444e", "", "One"), on("333555e", "", "Two")}
	if is, _, err := FindIn(bare, nil, "3334", 1); err != nil || is.ID != bare[0].ID {
		t.Errorf("3334 with no numbers: %q, %v", is.ID, err)
	}
	if _, _, err := FindIn(bare, nil, "333", 1); !errors.Is(err, kernel.ErrAmbiguous) {
		t.Errorf("333 with no numbers: %v, want both named", err)
	}
	// a field's value: an id by 4 characters at least
	if is, _, err := FindIn(board, sites, "a1b", 4); err == nil {
		t.Errorf("a1b names %s", is.ID)
	}
}

// The address an issue's page copies opens the issue, and says where it is.
func TestAddressOf(t *testing.T) {
	t.Parallel()
	const gh, gl = "https://github.com/o/r/issues/", "https://gitlab.epfl.ch/a/b/-/issues/"
	origin, fork := site("github.com", "o/r", isOrigin), site("github.com", "me/r", isOrigin)
	for _, c := range []struct {
		what  string
		is    Issue
		sites []Site
		want  string
		page  string
	}{
		{"origin's number first", on("a1", "GB-1", "T", gl+"3", gh+"2"), []Site{origin}, "github.com/o/r#2", gh + "2"},
		{"a fork: the original's", on("a1", "GB-1", "T", gh+"2"), []Site{fork}, "github.com/o/r#2", gh + "2"},
		{"a backup gives none", on("a1", "GB-1", "T", gl+"3"), []Site{fork, site("gitlab.epfl.ch", "a/b", isBackup)}, "github.com/me/r#GB-1", "https://github.com/me/r"},
		{"no forge", on("1f3c222", "", "T"), []Site{origin}, "github.com/o/r#1f3c222", "https://github.com/o/r"},
		{"an id of digits", on("1234567", "", "T"), []Site{origin}, "github.com/o/r#1234567a", "https://github.com/o/r"},
		{"nothing", on("a1", "GB-1", "T"), nil, "", ""},
		{"a page that is none", on("a1", "", "T", "https://x.ch/a b/issues/1"), nil, "", ""},
	} {
		a, page, ok := c.is.addressOf(c.sites)
		if !ok {
			a, page = Address{}, ""
		}
		if got := strings.TrimPrefix(a.String(), "/"); got != c.want || page != c.page {
			t.Errorf("%s: %q on %q, want %q on %q", c.what, got, page, c.want, c.page)
		}
		if ok {
			if is, _, err := FindIn([]Issue{c.is}, c.sites, a.String(), 4); err != nil || is.ID != c.is.ID {
				t.Errorf("%s: %s doesn't open the issue: %v", c.what, a, err)
			}
		}
	}
}

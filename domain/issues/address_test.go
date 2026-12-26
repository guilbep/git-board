package issues

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

const anID = "1f3c222222222222222222222222222222222222"

// addressForms are texts an address can be read from, or not: "" is refused.
var addressForms = map[string]string{
	"github.com/guilbep/git-board#222":                              "github.com/guilbep/git-board#222",
	"gitlab.epfl.ch/a/b/c/d#GB-121":                                 "gitlab.epfl.ch/a/b/c/d#GB-121",
	"gitlab.lab.ch:8443/a/b#1f3c222":                                "gitlab.lab.ch:8443/a/b#1f3c222",
	"https://github.com/guilbep/git-board/issues/222":               "github.com/guilbep/git-board#222",
	"HTTPS://GitHub.com/guilbep/git-board/issues/222/?a=b#issuec-1": "GitHub.com/guilbep/git-board#222",
	"https://gitlab.lab.ch:8443/a/b/c/-/issues/7":                   "gitlab.lab.ch:8443/a/b/c#7",
	"https://gitlab.epfl.ch:443/a/b/-/work_items/7#note_1":          "gitlab.epfl.ch/a/b#7",
	"https://github.com/o/r/issues/222#git-board-" + anID:           "github.com/o/r#222 " + anID,
	"https://github.com/o/r#git-board-" + anID:                      "github.com/o/r " + anID,
	"https://github.com/o/r/issues/222#git-board-1f3c":              "github.com/o/r#222", // no whole id: none

	"guilbep/git-board#222":                                        "", // no host
	"github.com#222":                                               "",
	"github.com/o/r":                                               "",
	"github.com/o/r#":                                              "",
	"github.com/o/r#0222":                                          "",
	"github.com/o/r#1f3c":                                          "", // an id of 4
	"github.com/o/r#" + strings.Repeat("1", 41):                    "",
	"github.com/" + strings.Repeat("a", 500) + "#1":                "",
	"github.com/o/../r#1":                                          "",
	"github.com/o//r#1":                                            "",
	"github.com/o/r/#1":                                            "",
	"github.com/o/r\x00#1":                                         "",
	"github.com/o/r\n#1":                                           "",
	"github.com/o/r x#1":                                           "",
	"github.com/o/r#1\n":                                           "",
	"github.com:22x/o/r#1":                                         "",
	"-oProxyCommand=x/o/r#1":                                       "",
	"gіthub.com/o/r#1":                                             "", // a Cyrillic і
	"https://github.com@evil.example/o/r/issues/1":                 "",
	"https://github.com/o/%2e%2e/r/issues/1":                       "",
	"https://github.com/o/r/issues/new":                            "",
	"https://github.com/o/r":                                       "",
	"javascript://github.com/o/r/issues/1":                         "",
	"ssh://git@github.com/o/r/issues/1":                            "",
	"https://github.com/o/r/pull/12":                               "request",
	"https://gitlab.epfl.ch/a/b/-/merge_requests/12#note_1":        "request",
	"gitlab.epfl.ch/a/b!12":                                        "request",
	"!12":                                                          "request",
	"https://github.com/o/r/pull/12#git-board-" + anID:             "request",
	"https://github.com/o/r/issues/1/../../../x#git-board-" + anID: "",
	"https://github.com/o/r/issues/99999999999#git-board-" + anID:  "",
	"https://" + strings.Repeat("a.", 250) + "ch/o/r/issues/1":     "",
}

func TestParseAddress(t *testing.T) {
	t.Parallel()
	for in, want := range addressForms {
		a, err := ParseAddress(in)
		got := strings.TrimSpace(a.String() + " " + a.ID)
		switch {
		case errors.Is(err, ErrRequest):
			got = "request"
		case err != nil:
			got = ""
		}
		if got != want {
			t.Errorf("%q: %q, %v; want %q", in, got, err, want)
		}
	}
	if (Place{"GitHub.com", "O/r"}).Same(Place{"github.com", "o/R"}) == false || (Place{"a.ch:1", "o/r"}).Same(Place{"a.ch", "o/r"}) {
		t.Error("a place is the same in any case, and not on another port")
	}
}

// A title is anyone's: it can't end the link it is in, nor turn it around.
func TestMarkdownLink(t *testing.T) {
	t.Parallel()
	a := Address{Place: Place{"github.com", "o/r"}, Name: "2"}
	got := markdownLink(a, "x](https://evil.example)\n\u202e<b>", "https://github.com/o/r/issues/2", anID)
	want := `[github.com/o/r#2 x\](https://evil.example) \<b\>](https://github.com/o/r/issues/2#git-board-` + anID + ")"
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestAddressesIn(t *testing.T) {
	t.Parallel()
	link := "https://github.com/o/r/issues/2#git-board-" + anID
	for text, want := range map[string][]string{
		"see gitlab.epfl.ch/a/b#12, (gitlab.epfl.ch/a/c#GB-1) and `x.ch/a/d#3`.": {"gitlab.epfl.ch/a/b#12", "gitlab.epfl.ch/a/c#GB-1", "x.ch/a/d#3"},
		"parent:gitlab.epfl.ch/a/b#12":                                           {"gitlab.epfl.ch/a/b#12"},
		"[gitlab.epfl.ch/a/b#12 T](" + link + ")":                                {"gitlab.epfl.ch/a/b#12", "github.com/o/r#2"},
		// a link a person pasted, a path, a word
		"https://github.com/o/r/issues/2 https://x.ch/a/b#3 #12 a/b#3 x.ch/a/b#12_a x.ch/a/b#12-a": nil,
	} {
		var got []string
		for _, a := range AddressesIn(text) {
			got = append(got, a.String())
		}
		if !slices.Equal(got, want) {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
}

// Whatever is read is written, and reads back as itself, within its bounds.
func FuzzParseAddress(f *testing.F) {
	for in := range addressForms {
		f.Add(in)
	}
	f.Fuzz(func(t *testing.T, in string) {
		a, err := ParseAddress(in)
		if err != nil {
			return
		}
		if strings.Contains(a.Path, "..") && slices.Contains(strings.Split(a.Path, "/"), "..") ||
			strings.ContainsFunc(a.String(), func(r rune) bool { return r <= ' ' || r > '~' }) {
			t.Fatalf("%q read as %q", in, a)
		}
		if a.Name == "" {
			return
		}
		if b, err := ParseAddress(a.String()); len(a.String()) <= maxAddress && (err != nil || b.String() != a.String()) {
			t.Fatalf("%q reads %q, which reads %q, %v", in, a, b, err)
		}
	})
}

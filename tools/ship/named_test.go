package ship

import (
	"context"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	ghtml "github.com/yuin/goldmark/renderer/html"

	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/domain/releases"
)

func TestReadMessage(t *testing.T) {
	t.Parallel()
	for text, want := range map[string][]string{
		"sync: x (#222)":                           {"#222"},
		"sync: x (#222) (#243)":                    {"#222", "#243"},
		"sync: x (#1, GB-12 and #3)":               {"#1", "GB-12", "#3"},
		"Closes #5":                                {"#5"},
		"x\n\nRefs: #1, #2\nCloses: GB-3.":         {"#1", "#2", "GB-3"},
		"x\n\ncloses #1":                           {"#1"},
		"x\n\nFixes #1 and #2":                     {"#1", "#2"},
		"x (#1) again":                             nil,
		"x #1":                                     nil,
		"#1 x":                                     nil,
		"x\n\nas in (#1)":                          nil,
		"x\n\nCloses the gap of #1":                nil,
		"x\n\nThis closes #1":                      nil,
		"x\n\nCloses #1 when it lands":             nil,
		"x\n\nCloses org/other#1":                  nil,
		"x\n\nRefs: https://x.test/o/r/issues/1#2": nil,
	} {
		if got := readMessage(text, false).refs; !slices.Equal(got, want) {
			t.Errorf("%q names %q, want %q", text, got, want)
		}
	}
	m := readMessage("Merge branch 'x'\n\nCloses #4\n\nTitle (#3)\n\nmore (#9)", true)
	if m.title != "Title (#3)" || !slices.Equal(m.refs, []string{"#4", "#3"}) {
		t.Errorf("a merge: %+v", m)
	}
	if got := readMessage("x\n\nBREAKING-CHANGE: a\nb\nReviewed-by: c\nd", false).what; got != "a b" {
		t.Errorf("what to do: %q", got)
	}
}

// #12 is the number of the releases' forge, not the board's own 12, nor
// another forge's while that one has issues.
func TestARefersToTheForgesNumber(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"remote", "add", "origin", "git@github.com:Org/app.git"}} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	r := &Runner{Dir: dir, Cfg: releases.Config{}}
	hub := func(n string) issues.Forge {
		return issues.Forge{URL: "https://github.com/org/app/issues/" + n, Number: n}
	}
	lab := func(n string) issues.Forge {
		return issues.Forge{URL: "https://gitlab.test/org/app/-/issues/" + n, Number: n}
	}
	own := issues.Issue{Number: "GB-12", Counted: true}
	first := issues.Issue{Number: "GB-3", Counted: true, Forges: []issues.Forge{lab("7"), hub("12")}}
	second := issues.Issue{Number: "GB-4", Counted: true, Forges: []issues.Forge{lab("12")}}
	names := r.refersTo(context.Background(), []issues.Issue{own, first, second})
	if names("#12", own) || !names("#12", first) || names("#12", second) || names("#7", first) || !names("GB-12", own) || names("GB-1", own) {
		t.Error("with the releases' forge")
	}
	if names = r.refersTo(context.Background(), []issues.Issue{own, second}); names("#12", own) || !names("#12", second) {
		t.Error("with another forge alone")
	}
}

// A commit's text in a published release: what would call someone, be HTML
// or begin a block does nothing, and the rest reads as it was written.
func TestInert(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{
		"add --yes in your scripts, e.g. `a <b> @c`": "add --yes in your scripts, e.g. `a <b> @c`",
		"write to me@x.test; 2 > 1, a_b, x & y":      "write to me@x.test; 2 > 1, a_b, x & y",
		"see https://x.test/?a=1&b=2, **now**":       "see https://x.test/?a=1&b=2, **now**",
		"-x is gone, #12 too":                        "-x is gone, #12 too",
		"@bob and (@org/team)":                       "`@bob` and (`@org/team`)",
		"use @scope/pkg.":                            "use `@scope/pkg`.",
		"<b>x</b> [a](https://x.test) ![p](q)":       `\<b>x\</b> \[a](https://x.test) !\[p](q)`,
		"a ` @bob":                                   "a \\` `@bob`",
		"@org/all``x``":                              "`@org/all` ``x``",
		"``x``@org/all":                              "``x`` `@org/all`",
		"&#64;org/all &amp;":                         `\&#64;org/all \&amp;`,
		"# big":                                      `\# big`,
		"~~~ x":                                      `\~~~ x`,
		"1. x":                                       `1\. x`,
	} {
		if got := inert(text); got != want {
			t.Errorf("%q is %q, want %q", text, got, want)
		}
	}
	md := goldmark.New(goldmark.WithExtensions(extension.GFM), goldmark.WithRendererOptions(ghtml.WithUnsafe()))
	hidden := regexp.MustCompile(`(?s)<code>.*?</code>|<a href="(?:https?://|mailto:)[^"]*">[^<]*</a>|</?(?:em|strong|del)>`)
	bad := regexp.MustCompile(`(^|[^A-Za-z0-9])@\w|<`)
	check := func(text string) {
		var html strings.Builder
		if err := md.Convert([]byte("- "+inert(text)+"\n- next"), &html); err != nil {
			t.Fatal(err)
		}
		in, ok := strings.CutPrefix(html.String(), "<ul>\n<li>")
		in, end := strings.CutSuffix(in, "</li>\n<li>next</li>\n</ul>\n")
		if !ok || !end || bad.MatchString(hidden.ReplaceAllString(in, "\x00")) {
			t.Errorf("%q, as %q, still acts: %s", text, inert(text), html.String())
		}
	}
	for _, text := range []string{"www.x.test/a`b c`@bob", "https://x.test/<img src=x>", "x `a``@bob``", "me@x.test@bob", "a@bob@eve", "# # @bob", "``@bob` x", "\\`@bob\\`"} {
		check(text)
	}
	// each two of these in a row, and each three in make ci-full
	parts := []string{"", "@bob", "@org/all", "`", "``", "``x``", "`x`", " ", "a", "\\", "<img src=x>", "<!--", "&#64;org", "&commat;org", "&lt;b&gt;",
		"https://x.test/", "www.x.test/a", "me@x.test", "[x](y)", "[ ] ", "# ", "#", "~~~", "~~", "> ", "- ", "---", "***", "* * *", "+ ", "1. ", "2) ", "===", "|", "_", "*", "(", "."}
	for _, a := range parts {
		for _, b := range parts {
			for _, c := range parts {
				if c != "" && testing.Short() {
					break
				}
				if check(oneLine(a + b + c)); t.Failed() {
					return
				}
			}
		}
	}
}

package ship

import (
	"context"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/yuin/goldmark"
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

// A commit's text in a published release: what would call someone, or be
// HTML or a link, does nothing, and the rest reads as it was written.
func TestInert(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{
		"add --yes in your scripts, e.g. `a <b> @c`": "add --yes in your scripts, e.g. `a <b> @c`",
		"write to me@x.test; 2 > 1, a_b, x & y":      "write to me@x.test; 2 > 1, a_b, x & y",
		"@bob and (@org/team)":                       "`@bob` and (`@org/team`)",
		"use @scope/pkg.":                            "use `@scope/pkg`.",
		"<b>x</b> [a](https://x.test) ![p](q)":       `\<b>x\</b> \[a](https://x.test) !\[p](q)`,
		"a ` @bob":                                   "a \\` `@bob`",
		`\<b> \` + "`@bob\\`":                        `\\\<b> \\` + "`@bob\\`",
		"``a`@b`` `@c":                               "``a`@b`` \\``@c`",
	} {
		if got := inert(text); got != want {
			t.Errorf("%q is %q, want %q", text, got, want)
		}
		var html strings.Builder
		if err := goldmark.New(goldmark.WithRendererOptions(ghtml.WithUnsafe())).Convert([]byte("- x: "+inert(text)), &html); err != nil {
			t.Fatal(err)
		}
		out := regexp.MustCompile(`(?s)<code>.*?</code>`).ReplaceAllString(html.String(), "")
		if regexp.MustCompile(`<(b|a|img)\b|(^|[^a-z])@`).MatchString(out) {
			t.Errorf("%q still acts: %s", text, html.String())
		}
	}
}

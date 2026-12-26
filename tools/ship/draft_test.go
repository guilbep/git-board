package ship_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/guilbep/git-board/domain/releases"
	"github.com/guilbep/git-board/tools/ship"
	"github.com/guilbep/git-board/tools/ship/shiptest"
)

// issue makes the forge's issue #n, with labels.
func issue(t *testing.T, r *ship.Runner, n int, title string, labels ...string) {
	t.Helper()
	shiptest.Issue(t, r.B, n, title, labels...)
}

// released tags the app's first commit v1.0.0, makes stage and prod run it,
// and returns it.
func released(t *testing.T, fx *shiptest.Fixture) string {
	t.Helper()
	first := shiptest.Git(t, fx.App, "rev-list", "--max-parents=0", "HEAD")
	fx.Tag(t, first, "v1.0.0")
	both(t, fx, "stage", releases.Deployed{Commit: first, Version: "v1.0.0"})
	both(t, fx, "prod", releases.Deployed{Commit: first, Version: "v1.0.0"})
	return first
}

// onDev makes dev run c.
func onDev(t *testing.T, fx *shiptest.Fixture, c string) {
	t.Helper()
	both(t, fx, "dev", releases.Deployed{Commit: c, Version: "1.0.1-dev.1.g" + c[:7]})
}

func draft(t *testing.T, r *ship.Runner, final bool) ship.Draft {
	t.Helper()
	d, err := r.Draft(ctx, final)
	if err != nil {
		t.Fatalf("Draft: %v", err)
	}
	return d
}

func TestDraftProposesPatchAndRC(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	r, _, fx := shiptest.NewRunner(t)
	first := released(t, fx)
	issue(t, r, 12, "a", "kind:fix")
	issue(t, r, 13, "b (#13)", "kind:chore")
	issue(t, r, 14, "c", "kind:feat")
	m1 := fx.Merge(t, "fix/12-a", "")
	m2 := fx.Merge(t, "chore/13-b", "Merge pull request #7 from org/chore/13-b")
	onDev(t, fx, m2)
	fx.Merge(t, "feat/14-c", "") // on the trunk, not in dev yet
	fx.Commit(t, "no branch")

	d := draft(t, r, false)
	if d.From != m2 || d.FromVersion != "1.0.1-dev.1.g"+m2[:7] {
		t.Errorf("from %.7s %s, want dev's", d.From, d.FromVersion)
	}
	if d.Previous == nil || d.Previous.Name != "v1.0.0" {
		t.Errorf("previous = %+v", d.Previous)
	}
	if d.Proposed != (releases.Version{Major: 1, Minor: 0, Patch: 1}) || d.Tag != "v1.0.1-rc.1" {
		t.Errorf("proposed %v, tag %s; want 1.0.1, v1.0.1-rc.1", d.Proposed, d.Tag)
	}
	want := []ship.DraftIssue{{Number: "#12", Title: "a", Kind: "fix", Merge: m1, Open: true}, {Number: "#13", Title: "b", Kind: "chore", Merge: m2, Open: true}}
	if !slices.Equal(d.Issues, want) || !strings.Contains(d.Notes, "#12") {
		t.Errorf("issues %+v, notes %q", d.Issues, d.Notes)
	}
	if notes := "### fix\n\n- #12 a\n\n### chore\n\n- #13 b"; d.Notes != notes {
		t.Errorf("notes = %q, want %q", d.Notes, notes)
	}
	if got := d.Undeployed; !slices.Equal(got, []string{"Merge branch 'feat/14-c' into dev"}) {
		t.Errorf("undeployed = %q", got)
	}
	checks := []ship.Check{
		{OK: true, Text: "It contains what runs in prod, v1.0.0 (" + first[:7] + ")"},
		{OK: false, Text: "Images for " + m2[:7] + " exist on ghcr.test/app, quay.test/app: frontend, backend"},
		{OK: true, Text: "stage moves forward"},
		{OK: true, Text: "origin takes a push from here"},
	}
	if len(d.Checks) != len(checks) {
		t.Fatalf("checks = %+v", d.Checks)
	}
	for i, c := range checks {
		if got := d.Checks[i]; got.OK != c.OK || got.Text != c.Text || got.OK != (got.Detail == "") {
			t.Errorf("check %d = %+v, want %+v, a detail when not ok", i, got, c)
		}
	}
}

func TestDraftFeatIsMinor(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	r, tools, fx := shiptest.NewRunner(t)
	released(t, fx)
	r.Branches.Kinds = map[string]string{"enhancement": "feat"} // a flat label, as the branch says it
	issue(t, r, 12, "a", "kind:fix")
	issue(t, r, 14, "c", "enhancement")
	fx.Merge(t, "fix/12-a", "")
	m := fx.Merge(t, "feat/14-c", "")
	onDev(t, fx, m)
	if d := draft(t, r, false); d.Proposed != (releases.Version{Major: 1, Minor: 1}) || d.Tag != "v1.1.0-rc.1" {
		t.Errorf("proposed %v, tag %s; want 1.1.0, v1.1.0-rc.1", d.Proposed, d.Tag)
	} else if !strings.HasPrefix(d.Notes, "### enhancement\n\n- #14 c") {
		t.Errorf("notes = %q, want the feature first", d.Notes)
	}
	fx.Tag(t, m, "v1.1.0-rc.1")
	for _, reg := range []string{"ghcr.test/app", "quay.test/app"} {
		for _, img := range []string{"frontend", "backend"} {
			tools.Images[reg+"/"+img+":"+m] = shiptest.FakeImage{Digest: "sha256:" + img, Revision: m}
		}
	}
	d := draft(t, r, false)
	if d.Tag != "v1.1.0-rc.2" || !d.Checks[1].OK {
		t.Errorf("tag %s, images %+v; want rc.2, the images found", d.Tag, d.Checks[1])
	}
	if d := draft(t, r, true); d.Tag != "v1.1.0" || d.Checks[2].Text != "prod moves forward" {
		t.Errorf("final: tag %s, checks %+v", d.Tag, d.Checks)
	}
	issue(t, r, 15, "d", "breaking")
	onDev(t, fx, fx.Merge(t, "15-d", ""))
	if d := draft(t, r, false); d.Proposed != (releases.Version{Major: 2}) {
		t.Errorf("breaking: proposed %v, want 2.0.0", d.Proposed)
	}
}

// Apps with no environment between dev and the last skip the rc.
func TestDraftWithoutCandidatesIsFinal(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	r, _, fx := shiptest.NewRunner(t, "dev", "prod")
	first := shiptest.Git(t, fx.App, "rev-list", "--max-parents=0", "HEAD")
	fx.Tag(t, first, "v1.0.0")
	both(t, fx, "prod", releases.Deployed{Commit: first, Version: "v1.0.0"})
	onDev(t, fx, fx.Commit(t, "fix"))
	if d := draft(t, r, false); d.Tag != "v1.0.1" || d.Checks[2].Text != "prod moves forward" {
		t.Errorf("tag %s, checks %+v; want the final, for prod", d.Tag, d.Checks)
	}
}

// A release carries the issues merged since the final before its version:
// a final on its candidate's commit carries the candidate's, not none.
func TestIssuesOfARelease(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	r, _, fx := shiptest.NewRunner(t)
	m := shipped(t, r, fx)
	rc := cut(t, r, ship.Cut{Deploy: true})
	final, err := r.Promote(ctx, rc.Name)
	if err != nil {
		t.Fatal(err)
	}
	want := []ship.DraftIssue{{Number: "#12", Title: "a", Kind: "fix", Merge: m, Open: true}}
	for _, tag := range []releases.Tag{rc, final} {
		if got, err := r.Issues(ctx, tag); err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: %+v, %v; want %+v", tag.Name, got, err, want)
		}
	}
	first := shiptest.Git(t, fx.App, "rev-list", "--max-parents=0", "HEAD")
	if got, err := r.Issues(ctx, releases.Tag{Name: "v1.0.0", Commit: first, Version: releases.Version{Major: 1}}); err != nil || len(got) != 0 {
		t.Errorf("v1.0.0: %+v, %v; want none", got, err)
	}
}

// A branch whose name a machine made names no issue: its commits do, and
// the merge's own message. A number that a text only mentions names none.
func TestDraftReadsTheCommitsOfAMerge(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	r, _, fx := shiptest.NewRunner(t)
	released(t, fx)
	issue(t, r, 12, "first", "kind:fix")
	issue(t, r, 13, "second", "kind:fix")
	issue(t, r, 14, "third", "kind:fix")
	issue(t, r, 15, "fourth", "breaking")
	for n := 90; n < 99; n++ {
		issue(t, r, n, "only mentioned", "breaking")
	}
	const machine = "claude/dazzling-franklin-6k3c8d"
	var numbers []string
	read := func(want ...string) ship.Draft {
		t.Helper()
		onDev(t, fx, shiptest.Git(t, fx.App, "rev-parse", "dev"))
		d := draft(t, r, false)
		numbers = nil
		for _, is := range d.Issues {
			numbers = append(numbers, is.Number)
		}
		if !slices.Equal(numbers, want) {
			t.Errorf("the draft names %q, want %q", numbers, want)
		}
		return d
	}
	a := fx.MergeOf(t, machine, "Merge pull request #91 from org/"+machine+"\n\nTitle of the pull request",
		"sync: it asks (#12)\n\nAs #92 said. See (#93)\nFixes the crash of #94, closes #95 too.",
		"undo #96 (as before)", `Revert "x (#97)"`, "docs: more\n\n(#98)")
	if d := read("#12"); !d.Issues[0].Open || len(d.Nameless) != 0 || d.Issues[0].Merge != a || d.Proposed != (releases.Version{Major: 1, Minor: 0, Patch: 1}) {
		t.Errorf("by its commit: %+v, proposed %v", d.Issues, d.Proposed)
	}
	// several merges name one: it is the first's
	fx.MergeOf(t, machine, "Merge pull request #7 from org/"+machine+"\n\nMore of it (#13)", "sync: more (#12)", "docs: x\n\nRefs: #14, #12")
	if d := read("#12", "#13", "#14"); d.Issues[0].Merge != a {
		t.Errorf("not the first merge's: %+v", d.Issues)
	}
	fx.MergeOf(t, machine, "Merge branch 'x'\n\nCloses #15.", "nothing here", "BREAKING CHANGE: of no issue")
	d := read("#12", "#13", "#14", "#15")
	if d.Proposed != (releases.Version{Major: 2}) || d.Tag != "v2.0.0-rc.1" {
		t.Errorf("breaking: proposed %v, tag %s", d.Proposed, d.Tag)
	}
	const others = "\n\n### fix\n\n- #12 first\n- #13 second\n- #14 third\n\n### other\n\n- #15 fourth"
	if want := "### Breaking changes\n\n- #15 fourth: see the issue for what to do" + others; d.Notes != want {
		t.Errorf("notes = %q\nwant %q", d.Notes, want)
	}
	// what to do, from a later merge; and one that names nothing is said
	fx.MergeOf(t, machine, "Merge branch 'x'", "sync!: x (#15)\n\nBREAKING CHANGE: add --yes\nin your scripts.\nRefs: #15\n\nNot this.")
	b := fx.MergeOf(t, machine, "Merge pull request #8 from org/"+machine+"\n\nA title", "no issue, but #90")
	d = read("#12", "#13", "#14", "#15")
	if want := "### Breaking changes\n\n- #15 fourth: add --yes in your scripts." + others; d.Notes != want {
		t.Errorf("notes = %q\nwant %q", d.Notes, want)
	}
	if want := []ship.Merge{{Commit: b, Subject: "Merge pull request #8 from org/" + machine, Branch: machine, Title: "A title"}}; !slices.Equal(d.Nameless, want) {
		t.Errorf("nameless: %+v, want %+v", d.Nameless, want)
	}
	// a direct commit on the trunk is no merge's, nor is the trunk merged into a branch
	fx.Commit(t, "direct (#90)")
	fx.MergeOf(t, machine, "Merge branch 'x'", "nothing")
	read("#12", "#13", "#14", "#15")

	if d := read("#12", "#13", "#14", "#15"); d.Direct != 1 {
		t.Errorf("%d commits on the trunk are said, want 1", d.Direct)
	}
	// closed ones are not said open; one merge's come as its commits say them
	shiptest.Close(t, r.B, shiptest.Issue(t, r.B, 80, "done"))
	fx.MergeOf(t, machine, "Merge branch 'x'", "a (#98, #97)", "b (#96)", "c (#95, #94, #80)")
	d = read("#12", "#13", "#14", "#15", "#98", "#97", "#96", "#95", "#94", "#80")
	if last := d.Issues[len(d.Issues)-1]; last.Open || !d.Issues[4].Open {
		t.Errorf("still open: %+v", d.Issues)
	}
}

// What a commit says is breaking is said, though no label counts it: the
// version stays, and the notes have it, without the mentions and the HTML
// of the text at work.
func TestDraftSaysABreakingChangeWithoutItsLabel(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	r, _, fx := shiptest.NewRunner(t)
	released(t, fx)
	issue(t, r, 12, "first")
	issue(t, r, 13, "labelled", "breaking")
	a := fx.MergeOf(t, "claude/a", "Merge branch 'a'", "x (#12)\n\nBREAKING CHANGE: ask \x1b[2J @bob, <img src=x>\n\nBREAKING CHANGE: and this")
	b := fx.MergeOf(t, "claude/b", "Merge branch 'b'\n\nA \u202etitle", "y\n\nBREAKING CHANGE: of no issue")
	onDev(t, fx, b)
	d := draft(t, r, false)
	want := []ship.Unlabelled{{Number: "#12", Title: "first", Text: "ask [2J @bob, <img src=x> and this", Merge: a}, {Text: "of no issue", Merge: b}}
	if !slices.Equal(d.Unlabelled, want) || d.Proposed != (releases.Version{Major: 1, Patch: 1}) {
		t.Errorf("%+v, proposed %v", d.Unlabelled, d.Proposed)
	}
	if notes := "### Breaking changes\n\n- #12 first: ask \\[2J `@bob`, \\<img src=x> and this\n- of no issue\n\n### other\n\n- #12 first"; d.Notes != notes {
		t.Errorf("notes = %q\nwant %q", d.Notes, notes)
	}
	if len(d.Nameless) != 1 || d.Nameless[0].Title != "A title" {
		t.Errorf("nameless: %+v", d.Nameless)
	}
	// the branch names the issue, and its commit the change: a labelled one
	// takes the text, each once
	fx.MergeOf(t, "13-c", "Merge branch '13-c'", "z\n\nBREAKING CHANGE: one", "z2\n\nBREAKING CHANGE: @two", "z3\n\nBREAKING CHANGE: one")
	onDev(t, fx, shiptest.Git(t, fx.App, "rev-parse", "dev"))
	d = draft(t, r, false)
	if i := slices.IndexFunc(d.Issues, func(is ship.DraftIssue) bool { return is.Breaking }); i < 0 || d.Issues[i].ToDo != "one @two" || !strings.Contains(d.Notes, "labelled: one `@two`\n") || len(d.Unlabelled) != 2 || d.Proposed.Major != 2 {
		t.Errorf("a labelled one: %+v, %+v", d.Issues, d.Unlabelled)
	}
}

// An issue whose work was taken out again is not in the notes, nor in the
// version; it comes back when the revert is reverted.
func TestDraftLeavesOutWhatWasReverted(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	r, _, fx := shiptest.NewRunner(t)
	released(t, fx)
	issue(t, r, 12, "whole", "breaking")
	issue(t, r, 13, "alone", "kind:feat")
	issue(t, r, 14, "half")
	issue(t, r, 15, "other half")
	issue(t, r, 16, "twice")
	head := func(rev string) string { return shiptest.Git(t, fx.App, "rev-parse", rev) }
	whole := fx.MergeOf(t, "12-a", "Merge branch '12-a'", "a", "b\n\nBREAKING CHANGE: no")
	fx.MergeOf(t, "13-b", "Merge branch '13-b'", "b")
	alone := head("dev^2")
	fx.MergeOf(t, "c", "Merge branch 'c'", "c (#14)", "c (#15)")
	half := head("dev^2")
	fx.MergeOf(t, "16-d", "Merge branch '16-d'", "d")
	twice := head("dev")
	fx.MergeOf(t, "again", "Merge branch 'again'", "more (#16)")
	check := func(when string, reverted []string, issues ...string) ship.Draft {
		t.Helper()
		onDev(t, fx, head("dev"))
		d := draft(t, r, false)
		numbers := func(list []ship.DraftIssue) (out []string) {
			for _, is := range list {
				out = append(out, is.Number)
			}
			return out
		}
		if got := numbers(d.Issues); !slices.Equal(got, issues) {
			t.Errorf("%s: %q, want %q", when, got, issues)
		}
		if got := numbers(d.Reverted); !slices.Equal(got, reverted) {
			t.Errorf("%s: reverted %q, want %q", when, got, reverted)
		}
		return d
	}
	check("before", nil, "#12", "#13", "#14", "#15", "#16")
	undo := fx.Commit(t, "Revert \"Merge branch '12-a'\"\n\nThis reverts commit "+whole+", reversing\nchanges made to "+head(whole+"^1")+".")
	fx.MergeOf(t, "revert-12-a", "Merge branch 'revert-12-a'", "Revert \"b\"\n\nThis reverts commit "+alone+".", "Revert \"c\"\n\nThis reverts commit "+half+".", "Revert\n\nThis reverts commit "+twice+".")
	d := check("reverted", []string{"#12", "#13", "#15"}, "#14", "#16")
	if d.Proposed.Major != 1 || d.Proposed.Minor != 0 || strings.Contains(d.Notes, "whole") || len(d.Unlabelled)+len(d.Nameless)+d.Direct != 0 {
		t.Errorf("proposed %v, notes %q, %+v", d.Proposed, d.Notes, d)
	}
	fx.Commit(t, "Reapply\n\nThis reverts commit "+undo+".")
	if d = check("reapplied", []string{"#13", "#15"}, "#12", "#14", "#16"); d.Proposed.Major != 2 {
		t.Errorf("proposed %v", d.Proposed)
	}
}

// A revert is left unsaid only when all it does is take out what this range
// brought: one of an earlier release's work, or with other commits beside
// it, is a change that the notes miss.
func TestDraftSaysARevertOfAnEarlierRelease(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	r, _, fx := shiptest.NewRunner(t)
	head := func(rev string) string { return shiptest.Git(t, fx.App, "rev-parse", rev) }
	old := released(t, fx)
	issue(t, r, 12, "whole")
	undo := func(commits ...string) string {
		text := "Revert"
		for _, c := range commits {
			text += "\n\nThis reverts commit " + c + "."
		}
		return text
	}
	fx.MergeOf(t, "a", "Merge branch 'a'", "a")
	a := head("dev^2")
	fx.MergeOf(t, "b", "Merge branch 'b'", "b")
	b := head("dev^2")
	earlier := fx.MergeOf(t, "revert-12-x", "Merge branch 'revert-12-x'", undo(old))
	mixed := fx.MergeOf(t, "mixed", "Merge branch 'mixed'", undo(a), "and more")
	both := fx.MergeOf(t, "both", "Merge branch 'both'", undo(b, old))
	own := fx.MergeOf(t, "own", "Merge branch 'own'\n\nThis reverts commit "+a+".", "other work")
	fx.MergeOf(t, "only", "Merge branch 'only'", undo(b))
	fx.Commit(t, undo(old))
	fx.Commit(t, undo(a))
	onDev(t, fx, head("dev"))
	d := draft(t, r, false)
	var got []string
	for _, m := range d.Nameless {
		got = append(got, m.Commit)
	}
	if want := []string{earlier, mixed, both, own}; !slices.Equal(got, want) || d.Direct != 1 || len(d.Issues) != 0 {
		t.Errorf("nameless %+v, want %q; direct %d, want 1; issues %+v", d.Nameless, want, d.Direct, d.Issues)
	}
}

package cli

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/domain/people"
	"github.com/guilbep/git-board/domain/releases"
	"github.com/guilbep/git-board/tools/ship"
	"github.com/guilbep/git-board/tools/ship/shiptest"
)

// releaseRepo points the CLI at a shiptest fixture: its app repo as the
// working directory, its config as .git-board.toml, its fake tools. The
// fixture's board stays open beside the CLI's: v2's boards take no lock.
func releaseRepo(t *testing.T) (*shiptest.Tools, *shiptest.Fixture) {
	t.Helper()
	_, tools, fx := releaseRunner(t)
	return tools, fx
}

// releaseRunner is releaseRepo, with the fixture's runner: its B takes
// shiptest.Issue's issues.
func releaseRunner(t *testing.T) (*ship.Runner, *shiptest.Tools, *shiptest.Fixture) {
	t.Helper()
	r, tools, fx := shiptest.NewRunner(t)
	pointAt(t, tools, fx)
	return r, tools, fx
}

// shippedRepo is releaseRepo with v1.0.0, the first commit, in stage and
// prod, and a merge after it on dev.
func shippedRepo(t *testing.T) (*shiptest.Tools, *shiptest.Fixture) {
	t.Helper()
	_, tools, fx := shiptest.NewRunnerAfter(t, "shipped", func(_ *ship.Runner, fx *shiptest.Fixture) {
		c := first(t, fx)
		fx.Tag(t, c, "v1.0.0")
		both(t, fx, "stage", releases.Deployed{Commit: c, Version: "v1.0.0"})
		both(t, fx, "prod", releases.Deployed{Commit: c, Version: "v1.0.0"})
		m := fx.Merge(t, "fix/12-a", "")
		both(t, fx, "dev", releases.Deployed{Commit: m, Version: "1.0.1-dev.1.g" + m[:7]})
	})
	pointAt(t, tools, fx)
	return tools, fx
}

// pointAt points the CLI at a fixture.
func pointAt(t *testing.T, tools *shiptest.Tools, fx *shiptest.Fixture) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(fx.App, ".git-board.toml"), []byte(fx.Config(t)), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(fx.App)
	old := app.ShipTools
	app.ShipTools = func(ship.Publisher) ship.Tools { return tools }
	t.Cleanup(func() { app.ShipTools = old })
}

func both(t *testing.T, fx *shiptest.Fixture, env string, d releases.Deployed) {
	t.Helper()
	for i := range fx.ConfigBare {
		fx.SetOverlay(t, i, env, d)
	}
}

func first(t *testing.T, fx *shiptest.Fixture) string {
	return shiptest.Git(t, fx.App, "rev-list", "--max-parents=0", "HEAD")
}

// squash collapses runs of spaces, so a layout isn't what a test pins.
func squash(s string) string { return strings.Join(strings.Fields(s), " ") }

// execute runs the command line, and gives its error as it says it.
func execute(t *testing.T, args []string) (string, error) {
	t.Helper()
	out, errs, code := run(t, args...)
	if code != 0 {
		return out, errors.New(strings.TrimPrefix(strings.TrimSpace(errs), "error: "))
	}
	return out, nil
}

func runOK(t *testing.T, args ...string) string {
	t.Helper()
	out, err := execute(t, args)
	if err != nil {
		t.Fatalf("git-board %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return out
}

func heads(t *testing.T, fx *shiptest.Fixture) []string {
	var hs []string
	for _, b := range fx.ConfigBare {
		hs = append(hs, shiptest.Git(t, b, "rev-parse", "main"))
	}
	return hs
}

func TestReleaseStatusPrints(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	_, fx := releaseRepo(t)
	c := first(t, fx)
	fx.Tag(t, c, "v1.0.0")
	both(t, fx, "stage", releases.Deployed{Commit: c, Version: "v1.0.0-rc.2"})
	fx.SetOverlay(t, 0, "prod", releases.Deployed{Commit: c, Version: "v1.0.0"})
	fx.SetOverlay(t, 1, "prod", releases.Deployed{Commit: fx.Commit(t, "older"), Version: "v0.9.0"})
	both(t, fx, "dev", releases.Deployed{Commit: c, Version: "1.0.0-dev.0.g" + c[:7]})
	fx.Merge(t, "a", "")
	fx.Merge(t, "b", "")

	got := squash(runOK(t, "release"))
	for _, want := range []string{
		"dev 1.0.0-dev.0.g" + c[:7] + " " + c[:7] + " 2 merges behind dev",
		"stage v1.0.0-rc.2 " + c[:7],
		"prod v1.0.0 " + c[:7] + " split: " + "config (quay.test)" + " on v0.9.0",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("status lacks %q:\n%s", want, got)
		}
	}
	if got != squash(runOK(t, "release", "status")) {
		t.Error("release and release status differ")
	}
}

func TestDeployDev(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	_, fx := releaseRepo(t)
	c := first(t, fx)
	fx.Tag(t, c, "v1.0.0")
	both(t, fx, "dev", releases.Deployed{Commit: c, Version: "v1.0.0"})
	head := fx.Commit(t, "feat")

	out := runOK(t, "deploy", "dev")
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if len(lines) < 2 || !strings.HasPrefix(lines[0], "  ") {
		t.Errorf("want step lines, got:\n%s", out)
	}
	if last := lines[len(lines)-1]; last != "dev runs 1.0.1-dev.1.g"+head[:7] {
		t.Errorf("last line = %q", last)
	}
	if _, err := execute(t, []string{"deploy", "stage"}); err == nil || !strings.Contains(err.Error(), "--release") {
		t.Errorf("deploy stage without --release: %v", err)
	}
}

// --dry-run prints the draft that the page's dialog shows, and tags nothing.
func TestCutDryRun(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	r, _, fx := releaseRunner(t)
	c := first(t, fx)
	fx.Tag(t, c, "v1.0.0")
	both(t, fx, "stage", releases.Deployed{Commit: c, Version: "v1.0.0"})
	both(t, fx, "prod", releases.Deployed{Commit: c, Version: "v1.0.0"})
	id := shiptest.Issue(t, r.B, 12, "A flag goes", "breaking")
	fx.Merge(t, "fix/"+id[:7]+"-x", "")
	shiptest.Issue(t, r.B, 13, "Plain")
	shiptest.Issue(t, r.B, 14, "Undone")
	b := fx.MergeOf(t, "claude/b", "Merge branch 'b'", "y (#13)\n\nBREAKING CHANGE: ask first")
	u := fx.MergeOf(t, "claude/u", "Merge branch 'u'", "z (#14)")
	fx.Commit(t, "Revert \"Merge branch 'u'\"\n\nThis reverts commit "+u+", reversing\nchanges made to "+b+".")
	fx.Commit(t, "squashed (#12)")
	m := fx.MergeOf(t, "claude/x", "Merge pull request #8 from org/claude/x\n\nA title", "x")
	both(t, fx, "dev", releases.Deployed{Commit: m, Version: "1.0.1-dev.1.g" + m[:7]})
	tags := shiptest.Git(t, fx.App, "tag", "-l")
	out := runOK(t, "release", "cut", "--dry-run")
	for _, want := range []string{"v2.0.0-rc.1 on " + m[:7] + ", since v1.0.0\n", "A flag goes  breaking  still open\n",
		"merges that name no issue\n  " + m[:7] + "  A title\n",
		"\nbreaking, but its issue has no `breaking` label, so the version does not count it\n  " + b[:7] + "  #13 Plain: ask first\n",
		"\nreverted since, so not in the notes\n  " + u[:7] + "  #14 Undone\n",
		"\n1 commit made on the trunk without a merge (a squash, say) is not read: look at it, and add to the notes what they miss\n",
		"\n### Breaking changes\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
	if got := shiptest.Git(t, fx.App, "tag", "-l"); got != tags {
		t.Errorf("tags %q, had %q", got, tags)
	}
	if _, err := execute(t, []string{"release", "cut", "--dry-run", "--version", "1.2.3"}); err == nil {
		t.Error("--dry-run with --version")
	}
}

// A cut without its deploy tags and pushes, moves no overlay, and its
// candidate is in the notes with --all alone.
func TestCutNoDeploy(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	_, fx := shippedRepo(t)
	before := heads(t, fx)

	out := runOK(t, "release", "cut", "--no-deploy")
	if !strings.Contains(out, "v1.0.1-rc.1") {
		t.Errorf("no tag in:\n%s", out)
	}
	if !slices.Equal(heads(t, fx), before) {
		t.Error("an overlay moved with --no-deploy")
	}
	if got := shiptest.Git(t, fx.AppBare, "tag", "-l", "v1.0.1-rc.1"); got == "" {
		t.Error("tag not pushed")
	}

	if out := runOK(t, "release", "notes"); strings.Contains(out, "rc.1") {
		t.Errorf("notes without --all lists a candidate:\n%s", out)
	}
	if out := runOK(t, "release", "notes", "--all"); !strings.Contains(out, "## v1.0.1-rc.1 (") {
		t.Errorf("notes --all:\n%s", out)
	}
	if _, err := execute(t, []string{"release", "cut", "--version", "1.0.1-rc.2"}); err == nil || !strings.Contains(err.Error(), "final version") {
		t.Errorf("cut --version rc: %v", err)
	}
}

// With no one to write the record as, a cut says so before it pushes a tag:
// v0.20.0 was tagged and published first, and had no record.
func TestCutAsksWhoWritesFirst(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	_, fx := shippedRepo(t)
	shiptest.Git(t, fx.App, "config", "--unset", "board.me")
	before := shiptest.Git(t, fx.AppBare, "tag", "-l")
	for _, args := range [][]string{{"release", "cut", "--no-deploy"}, {"release", "cut", "v1.0.0"}} {
		if _, err := execute(t, args); err == nil || !strings.Contains(err.Error(), people.ErrNoMe.Error()) {
			t.Errorf("%v: %v", args, err)
		}
	}
	if got := shiptest.Git(t, fx.AppBare, "tag", "-l"); got != before {
		t.Errorf("tags are now %q", got)
	}
}

// release cut <tag> finishes a tag that exists: no tag made, no overlay
// moved, its record made; another flag with it is refused, and a tag that
// doesn't exist too.
func TestCutExistingTag(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	_, fx := releaseRepo(t)
	c := first(t, fx)
	fx.Tag(t, c, "v1.0.0")
	both(t, fx, "stage", releases.Deployed{Commit: c, Version: "v1.0.0"})
	before := heads(t, fx)
	if _, err := execute(t, []string{"release", "cut", "v1.0.0", "--final"}); err == nil || !strings.Contains(err.Error(), "no other flag") {
		t.Errorf("a tag and --final: err = %v", err)
	}
	if out := runOK(t, "release", "cut", "v1.0.0"); !strings.Contains(out, "finished v1.0.0") {
		t.Errorf("said:\n%s", out)
	}
	if !slices.Equal(heads(t, fx), before) {
		t.Error("an overlay moved")
	}
	if got := shiptest.Git(t, fx.AppBare, "tag", "-l"); strings.TrimSpace(got) != "v1.0.0" {
		t.Errorf("tags %q", got)
	}
	if _, err := execute(t, []string{"release", "cut", "v9.9.9"}); err == nil {
		t.Error("a cut of no tag was taken")
	}
}

// Offline, a cut keeps its tag pending, status says so, and the next
// online cut pushes and finishes it.
func TestCutOffline(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	_, fx := shippedRepo(t)
	m := shiptest.Git(t, fx.App, "rev-parse", "dev")
	runOK(t, "release", "status") // the config repos' caches
	away := append([]string{fx.AppBare}, fx.ConfigBare...)
	for _, d := range away {
		if err := os.Rename(d, d+".away"); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := execute(t, []string{"release", "cut", "--offline"}); err == nil || !strings.Contains(err.Error(), "--no-deploy") {
		t.Errorf("--offline without --no-deploy: err = %v", err)
	}
	if _, err := execute(t, []string{"release", "cut", "--no-deploy"}); err == nil || !strings.Contains(err.Error(), "--offline --no-deploy") {
		t.Errorf("unplugged cut: err = %v, want the --offline hint", err)
	}
	if out := runOK(t, "release", "cut", "--offline", "--no-deploy"); !strings.Contains(out, "kept v1.0.1-rc.1") {
		t.Errorf("offline cut said:\n%s", out)
	}
	for _, d := range away {
		if err := os.Rename(d+".away", d); err != nil {
			t.Fatal(err)
		}
	}
	if out := runOK(t, "release", "status"); !strings.Contains(out, "pending v1.0.1-rc.1 on "+m[:7]) {
		t.Errorf("status said:\n%s", out)
	}
	if out := runOK(t, "release", "cut", "--no-deploy"); !strings.Contains(out, "pushed v1.0.1-rc.1, cut offline") || !strings.Contains(out, "cut v1.0.1-rc.1") {
		t.Errorf("online cut said:\n%s", out)
	}
	if got := shiptest.Git(t, fx.AppBare, "tag", "-l"); got != "v1.0.0\nv1.0.1-rc.1" {
		t.Errorf("tags %q", got)
	}
	if out := runOK(t, "release", "status"); strings.Contains(out, "pending") {
		t.Errorf("status once pushed said:\n%s", out)
	}
}

func TestRollbackNeedsReason(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	releaseRepo(t)
	_, err := execute(t, []string{"release", "rollback", "prod", "v1.0.0"})
	if err == nil || err.Error() != "--reason is required" {
		t.Errorf("err = %v", err)
	}
	_, err = execute(t, []string{"release", "yank", "v1.0.0"})
	if err == nil || err.Error() != "--reason is required" {
		t.Errorf("yank err = %v", err)
	}
}

func TestAdoptNeedsYes(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	_, fx := releaseRepo(t)
	c := first(t, fx)
	fx.Tag(t, c, "v1.0.0")
	for i, reg := range []string{"ghcr.test/app", "quay.test/app"} { // runs v1.0.0, not adopted
		fx.SetOverlay(t, i, "prod", releases.Deployed{Version: "v1.0.0", Images: map[string]releases.Pin{reg + "/frontend": {Tag: "v1.0.0"}}})
	}
	before := heads(t, fx)

	out := runOK(t, "release", "adopt")
	if !strings.Contains(out, "prod") || !strings.Contains(out, "v1.0.0") || !strings.Contains(out, c[:7]) || !strings.Contains(out, "--yes") {
		t.Errorf("proposals:\n%s", out)
	}
	if !slices.Equal(heads(t, fx), before) {
		t.Error("adopt without --yes wrote")
	}
	runOK(t, "release", "adopt", "--yes")
	if slices.Equal(heads(t, fx), before) {
		t.Error("adopt --yes wrote nothing")
	}
	if !strings.Contains(squash(runOK(t, "release")), "prod v1.0.0 "+c[:7]) {
		t.Error("prod not adopted")
	}
}

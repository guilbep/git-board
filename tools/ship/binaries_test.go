package ship_test

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/guilbep/git-board/domain/releases"
	"github.com/guilbep/git-board/tools/ship"
	"github.com/guilbep/git-board/tools/ship/shiptest"
)

// binariesApp is a binaries-only app: no environments, a Go main package
// at cmd/app, the authority on GitHub as acme/app (through the Runner's
// seam: origin stays the local bare, for the push).
func binariesApp(t *testing.T) (*ship.Runner, *shiptest.Tools, *shiptest.Fixture, string) {
	t.Helper()
	r, tools, fx := shiptest.NewRunner(t)
	r.Cfg = releases.Config{Binaries: []string{"./cmd/app"}, Platforms: []string{runtime.GOOS + "/" + runtime.GOARCH}} // ponytail: the host only, a cross-compile per platform is slow
	return r, tools, fx, fx.GoMain(t, "cmd/app")
}

// stepNames collects the names of the steps r reports as done.
func stepNames(r *ship.Runner) *[]string {
	var names []string
	r.Step = func(s ship.Step) {
		if s.State == "done" {
			names = append(names, s.Name)
		}
	}
	return &names
}

func ext() string {
	if runtime.GOOS == "windows" {
		return ".zip"
	}
	return ".tar.gz"
}

func base(files []string) []string {
	var b []string
	for _, f := range files {
		b = append(b, filepath.Base(f))
	}
	return b
}

func TestBinariesCutBuildsPublishesRecords(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	r, tools, _, c := binariesApp(t)
	names := stepNames(r)
	tg := cut(t, r, ship.Cut{Version: releases.Version{Major: 1}, Final: true, Deploy: true})
	if tg.Commit != c || tg.Version.RC != 0 {
		t.Fatalf("cut %s on %.7s, want a final on %.7s", tg.Name, tg.Commit, c)
	}
	want := "app_v1.0.0_" + runtime.GOOS + "_" + runtime.GOARCH + ext()
	if len(tools.Published) != 1 || tools.Published[0].Tag != "v1.0.0" ||
		!slices.Equal(base(tools.Published[0].Files), []string{want, "checksums.txt"}) {
		t.Errorf("published %+v, want %s and checksums.txt for v1.0.0 on acme/app", tools.Published, want)
	}
	rec, ok, err := r.B.For(ctx, c)
	if err != nil || !ok || len(rec.Assets) != 1 || rec.Assets[0].Name != want || len(rec.Assets[0].SHA256) != 64 {
		t.Errorf("record %+v, %v, %v", rec, ok, err)
	}
	if !slices.Equal(*names, []string{"tag", "build", "publish", "record"}) { // Deploy on a binaries-only app deploys nowhere
		t.Errorf("steps %v", *names)
	}
}

// The archive holds a directory named like it with the binary and LICENSE
// (no README.md: the fixture has none), and checksums.txt names it.
func TestBinariesArchiveLayout(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("tar.gz only")
	}
	r, tools, _, _ := binariesApp(t)
	tools.CopyPublished = t.TempDir()
	cut(t, r, ship.Cut{Version: releases.Version{Major: 1}, Final: true})
	name := "app_v1.0.0_" + runtime.GOOS + "_" + runtime.GOARCH
	f, err := os.Open(filepath.Join(tools.CopyPublished, name+".tar.gz"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	var entries []string
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		entries = append(entries, fmt.Sprintf("%s %o", h.Name, h.Mode&0o777))
	}
	if want := []string{name + "/LICENSE 644", name + "/app 755"}; !slices.Equal(entries, want) {
		t.Errorf("entries %v, want %v", entries, want)
	}
	raw, _ := os.ReadFile(filepath.Join(tools.CopyPublished, "checksums.txt"))
	sum, _ := os.ReadFile(filepath.Join(tools.CopyPublished, name+".tar.gz"))
	if want := fmt.Sprintf("%x  %s.tar.gz\n", sha256.Sum256(sum), name); string(raw) != want {
		t.Errorf("checksums.txt %q, want %q", raw, want)
	}
}

// A build command replaces the Go builds: whatever it leaves in dist/
// ships, VERSION being the tag and SOURCE_DATE_EPOCH the commit's date.
func TestBinariesBuildCommand(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	r, tools, _, c := binariesApp(t)
	r.Cfg.Build = `mkdir -p dist && echo "$VERSION $SOURCE_DATE_EPOCH" > dist/app.txt`
	tools.CopyPublished = t.TempDir()
	cut(t, r, ship.Cut{Version: releases.Version{Major: 1}, Final: true})
	if got := base(tools.Published[0].Files); !slices.Equal(got, []string{"app.txt", "checksums.txt"}) {
		t.Errorf("files %v", got)
	}
	if raw, _ := os.ReadFile(filepath.Join(tools.CopyPublished, "app.txt")); string(raw) != "v1.0.0 "+shiptest.Git(t, r.Dir, "log", "-1", "--format=%ct", c)+"\n" {
		t.Errorf("app.txt %q", raw)
	}
	if rec, _, _ := r.B.For(ctx, c); len(rec.Assets) != 1 || rec.Assets[0].Name != "app.txt" {
		t.Errorf("assets %+v", rec.Assets)
	}
}

func TestBuildCommandMustFillDist(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	r, tools, _, _ := binariesApp(t)
	r.Cfg.Build = "true"
	_, err := r.Cut(context.Background(), ship.Cut{Version: releases.Version{Major: 1}, Final: true})
	if err == nil || !strings.Contains(err.Error(), "dist/") || len(tools.Published) != 0 {
		t.Errorf("err %v, published %v", err, tools.Published)
	}
}

func TestInfer(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	_, _, fx := shiptest.NewRunner(t)
	fx.GoMain(t, "cmd/app")
	shiptest.Git(t, fx.App, "remote", "set-url", "origin", "git@github.com:acme/app.git") // after the push
	for p, c := range map[string]string{"cmd/zed/main.go": "package main\n\nfunc main() {}\n", "Makefile": "all:\n\techo\n\ndist: all\n\techo\n"} {
		os.MkdirAll(filepath.Dir(filepath.Join(fx.App, p)), 0o755)
		if err := os.WriteFile(filepath.Join(fx.App, p), []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s, err := ship.Infer(context.Background(), fx.App)
	// cmd/app is the program (the repo is acme/app): cmd/zed is one of its tools
	if err != nil || !slices.Equal(s.Binaries, []string{"./cmd/app"}) || s.Build != "make dist" ||
		!slices.Equal(s.Platforms, releases.DefaultPlatforms) || s.Remote != "origin" || s.Forge != "github" || s.Repo != "acme/app" || s.Note != "" {
		t.Errorf("%+v, %v", s, err)
	}
}

// A GitLab remote publishes there too (design.md: releases reach GitLab);
// a remote on neither, nowhere.
func TestInferNonGitHubRemote(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	_, _, fx := shiptest.NewRunner(t)
	fx.GoMain(t, "cmd/app")
	shiptest.Git(t, fx.App, "remote", "set-url", "origin", "https://gitlab.com/acme/app.git")
	s, _ := ship.Infer(context.Background(), fx.App)
	if s.Forge != "gitlab" || s.Repo != "acme/app" || s.Note != "" {
		t.Errorf("%+v", s)
	}
	shiptest.Git(t, fx.App, "remote", "set-url", "origin", "https://example.com/acme/app.git")
	s, _ = ship.Infer(context.Background(), fx.App)
	if s.Forge != "" || s.Note != "https://example.com/acme/app.git isn't on github.com nor a GitLab or Forgejo host: git-board publishes releases there only." {
		t.Errorf("%+v", s)
	}
}

func TestInferNoMain(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	_, _, fx := shiptest.NewRunner(t)
	s, _ := ship.Infer(context.Background(), fx.App)
	if len(s.Binaries) != 0 || s.Note != "No main package found: no cmd/*/main.go and no main.go." {
		t.Errorf("%+v", s)
	}
}

// git-board's own repo infers its own release: the Done-when of GB-19.
func TestInferGitBoard(t *testing.T) {
	t.Parallel()
	s, err := ship.Infer(context.Background(), "../..") // cmd/boardgen is a tool: the repo's name picks cmd/git-board
	if err != nil || !slices.Equal(s.Binaries, []string{"./cmd/git-board"}) || s.Build != "make dist" {
		t.Errorf("%+v, %v", s, err)
	}
}

// With no [branches] base, the trunk is the remote's default branch, the
// way branches.Suggest reads it: a program on main releases from main.
func TestBaseIsTheRemoteDefaultBranch(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	r, _, fx := shiptest.NewRunner(t)
	r.Base, r.Branches.Base = "", ""
	if got := r.BaseBranch(); got != "dev" {
		t.Errorf("no remote HEAD: %q, want dev", got)
	}
	head := filepath.Join(fx.App, ".git", "refs", "remotes", "origin", "HEAD")
	if err := os.WriteFile(head, []byte("ref: refs/remotes/origin/main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := r.BaseBranch(); got != "main" {
		t.Errorf("remote HEAD on main: %q", got)
	}
}

// A binaries-only draft has no environment checks: nothing runs anywhere.
// Its one check is that the remote takes the tag's push (GB-31).
func TestBinariesDraftHasNoChecks(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	r, _, _, _ := binariesApp(t)
	d, err := r.Draft(context.Background(), true)
	if err != nil || len(d.Checks) != 1 || !d.Checks[0].OK || d.Checks[0].Text != "origin takes a push from here" {
		t.Errorf("checks %+v, %v", d.Checks, err)
	}
}

// A build that fails after the tag is pushed fails the cut with the tag
// returned and nothing published: the release lacks everything, and
// Finish, once the build is fixed, publishes and records it.
func TestFailedBuildAfterTagThenFinish(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	r, tools, fx, c := binariesApp(t)
	r.Cfg.Build = "echo no node_modules >&2; exit 1"
	tg, err := r.Cut(ctx, ship.Cut{Version: releases.Version{Major: 1}, Final: true})
	if err == nil || !strings.Contains(err.Error(), "no node_modules") || tg.Name != "v1.0.0" || len(tools.Published) != 0 {
		t.Fatalf("cut = %+v, %v, published %v", tg, err, tools.Published)
	}
	if tags, _ := ship.ReleaseTags(ctx, fx.App); len(tags) != 1 || tags[0].Name != "v1.0.0" {
		t.Fatalf("tags %+v: the tag is pushed before the build", tags)
	}
	if st, err := r.Status(ctx); err != nil || len(st.Releases) != 1 || len(st.Releases[0].Missing) == 0 {
		t.Fatalf("status %+v, %v: the release lacks what the build makes", st.Releases, err)
	}
	r.Cfg.Build = `mkdir -p dist && echo "$VERSION" > dist/app.txt`
	if _, err := r.Finish(ctx, "v1.0.0"); err != nil {
		t.Fatal(err)
	}
	if len(tools.Published) != 1 || !slices.Equal(base(tools.Published[0].Files), []string{"app.txt", "checksums.txt"}) {
		t.Errorf("published %+v", tools.Published)
	}
	if st, err := r.Status(ctx); err != nil || len(st.Releases) != 1 || len(st.Releases[0].Missing) != 0 {
		t.Errorf("status %+v, %v: nothing missing once finished", st.Releases, err)
	}
	if rec, ok, _ := r.B.For(ctx, c); !ok || len(rec.Published) != 1 || rec.Published[0].Name != "app.txt" {
		t.Errorf("record %+v", rec)
	}
}

// A cut that stopped after its tag left no record: the release says what
// it lacks, so the page offers Finish. A tag from before git-board with no
// record says nothing.
func TestCutTagWithNoRecordLacksEverything(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	r, _, fx, c := binariesApp(t)
	for _, args := range [][]string{{"tag", "-a", "-m", "v0.2.0 (git-board)", "v0.2.0", c}, {"tag", "v0.1.0", c + "~0"}, {"push", "-q", "origin", "v0.2.0", "v0.1.0"}} {
		if _, err := ship.Git(ctx, fx.App, args...); err != nil {
			t.Fatal(err)
		}
	}
	st, err := r.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range st.Releases {
		if cut := row.Tag.Name == "v0.2.0"; cut != (len(row.Missing) > 0) {
			t.Errorf("%s: missing %v", row.Tag.Name, row.Missing)
		}
	}
	if len(st.Releases) == 0 {
		t.Error("no release listed")
	}
}

// A tag made without git-board (on the forge's page, say) is finished by
// `release cut <tag>`: no tag pushed, the archives built, the one the
// forge's release had already kept and recorded with no digest, the
// others published and recorded by sha256, and the record not named a
// cut. A second run finds the work done.
func TestFinishAnExistingTag(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	r, tools, fx, c := binariesApp(t)
	for _, args := range [][]string{{"tag", "v0.13.0", c}, {"push", "-q", "origin", "v0.13.0"}} {
		if _, err := ship.Git(ctx, fx.App, args...); err != nil {
			t.Fatal(err)
		}
	}
	name := "app_v0.13.0_" + runtime.GOOS + "_" + runtime.GOARCH + ext()
	tools.OnForge = map[string][]releases.Asset{"v0.13.0": {{Name: "checksums.txt"}}}
	tg, err := r.Finish(ctx, "v0.13.0")
	if err != nil || tg.Commit != c {
		t.Fatalf("Finish = %+v, %v", tg, err)
	}
	rec, ok, err := r.B.For(ctx, c)
	if err != nil || !ok {
		t.Fatalf("record %+v, %v, %v", rec, ok, err)
	}
	if len(rec.Published) != 1 || rec.Published[0].Name != name || !rec.Published[0].Built || !strings.HasPrefix(rec.Published[0].Digest, "sha256:") {
		t.Errorf("published %+v, want %s built", rec.Published, name)
	}
	if len(rec.Named) != 0 {
		t.Errorf("named %+v: a tag git-board didn't cut is no cut", rec.Named)
	}
	if st, err := r.Status(ctx); err != nil || len(st.Releases) != 1 || len(st.Releases[0].Missing) != 0 {
		t.Errorf("status %+v, %v: nothing missing once finished", st.Releases, err)
	}
	if tags, _ := ship.ReleaseTags(ctx, fx.App); len(tags) != 1 {
		t.Errorf("tags %+v: Finish makes none", tags)
	}

	// the forge's release has the archive now, built by someone else: kept,
	// recorded with the digest read from the forge, beside ours
	tools.OnForge["v0.13.0"] = []releases.Asset{{Name: name, SHA256: "ff"}, {Name: "checksums.txt"}}
	if _, err := r.Finish(ctx, "v0.13.0"); err != nil {
		t.Fatal(err)
	}
	rec, _, _ = r.B.For(ctx, c)
	if len(rec.Published) != 2 || rec.Published[1].Name != name || rec.Published[1].Digest != "sha256:ff" || rec.Published[1].Built {
		t.Errorf("published %+v, want ours and the forge's", rec.Published)
	}
	if _, err := r.Finish(ctx, "v0.13.0"); err != nil {
		t.Fatal(err)
	}
	if again, _, _ := r.B.For(ctx, c); len(again.Published) != 2 {
		t.Errorf("a third run added %+v", again.Published)
	}
	if _, err := r.Finish(ctx, "v9.9.9"); !errors.Is(err, ship.ErrNoTag) {
		t.Errorf("Finish of no tag = %v", err)
	}
}

// fixedPlace is a place that holds one file already: another one.
type fixedPlace struct{}

func (fixedPlace) Name() string { return "mirror" }
func (fixedPlace) Deliver(_ context.Context, _, tag, file, _ string) (string, string, string, error) {
	return "https://mirror.example/" + tag + "/" + filepath.Base(file), "0000", "a different file is there already, kept", nil
}

// A cut delivers each archive to each place: the deliver command, run in
// the clean checkout with FILE, NAME, TAG and SHA256, prints the address;
// a place that holds another file keeps it, and the record says both.
func TestCutDeliversToPlaces(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	r, _, fx, c := binariesApp(t)
	out := t.TempDir()
	r.Places = []ship.Place{
		ship.Command{Run: `test -f go.mod && cp "$FILE" ` + out + `/ && echo "delivering $NAME for $TAG" >&2 && echo "file://` + out + `/$NAME#$SHA256"`},
		fixedPlace{},
	}
	var steps []string
	r.Step = func(s ship.Step) {
		if s.State == "done" && strings.HasPrefix(s.Name, "deliver") {
			steps = append(steps, s.Name+": "+s.Detail)
		}
	}
	tg, err := r.Cut(ctx, ship.Cut{Final: true, Commit: c, Version: releases.Version{Major: 1}})
	if err != nil {
		t.Fatal(err)
	}
	name := "app_" + tg.Name + "_" + runtime.GOOS + "_" + runtime.GOARCH + ext()
	if _, err := os.Stat(filepath.Join(out, name)); err != nil {
		t.Errorf("the command delivered nothing: %v", err)
	}
	rec, _, _ := r.B.For(ctx, c)
	var deliver, mirror []releases.Published
	for _, p := range rec.Published {
		switch p.Place {
		case "deliver":
			deliver = append(deliver, p)
		case "mirror":
			mirror = append(mirror, p)
		}
	}
	if len(deliver) != 1 || !deliver[0].Built || !strings.HasPrefix(deliver[0].URL, "file://"+out+"/"+name+"#") || deliver[0].Digest != "sha256:"+strings.TrimPrefix(deliver[0].URL, "file://"+out+"/"+name+"#") {
		t.Errorf("deliver lines %+v", deliver)
	}
	if len(mirror) != 1 || mirror[0].Built || mirror[0].Digest != "sha256:0000" {
		t.Errorf("mirror lines %+v", mirror)
	}
	if len(steps) != 2 || !strings.Contains(steps[0], "delivering "+name+" for "+tg.Name) || !strings.Contains(steps[1], "kept") {
		t.Errorf("steps %q", steps)
	}
	_ = fx
}

// A cut signs each line it makes sure of, and a release is never held
// for a signature: with no key the lines are written unsigned and the
// step says why, a later run signs them, the create's line too, and a
// key that fails leaves the release as it is. A run that builds the file
// the forge has signs that it built it.
func TestFinishSigns(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	r, tools, fx, c := binariesApp(t)
	for _, args := range [][]string{{"tag", "v0.13.0", c}, {"push", "-q", "origin", "v0.13.0"}} {
		if _, err := ship.Git(ctx, fx.App, args...); err != nil {
			t.Fatal(err)
		}
	}
	record := ""
	r.Step = func(s ship.Step) {
		if s.Name == "record" && s.State == "done" {
			record = s.Detail
		}
	}
	finish := func() releases.Published {
		t.Helper()
		if _, err := r.Finish(ctx, "v0.13.0"); err != nil {
			t.Fatal(err)
		}
		rec, _, err := r.B.For(ctx, c)
		if err != nil || len(rec.Published) != 1 {
			t.Fatalf("record %+v, %v", rec, err)
		}
		return rec.Published[0]
	}
	r.Sign = func(context.Context, []byte) (string, error) { return "", errors.New("no key") }
	if p := finish(); len(p.Sigs) != 0 || !strings.Contains(record, "not signed: no key") {
		t.Errorf("with no key: %+v, step %q", p, record)
	}
	// the forge's release has the file now, and this run builds the very
	// same: it signs that it built it, not that it read it there
	first := finish()
	tools.OnForge = map[string][]releases.Asset{"v0.13.0": {{Name: first.Name, SHA256: strings.TrimPrefix(first.Digest, "sha256:")}}}
	var payloads []string
	r.Sign = func(_ context.Context, payload []byte) (string, error) {
		payloads = append(payloads, string(payload))
		return "sig", nil
	}
	p := finish()
	want, _ := p.Payload(c, true)
	if len(p.Sigs) != 1 || p.Sigs[0].Sig != "sig" || !p.Sigs[0].Built || !slices.Equal(payloads, []string{string(want)}) || !strings.Contains(record, "1 signed") {
		t.Errorf("signed: %+v, payloads %q, step %q", p, payloads, record)
	}
	r.Sign = func(context.Context, []byte) (string, error) { return "", errors.New("no touch") }
	if p := finish(); len(p.Sigs) != 1 || !strings.Contains(record, "not signed: no touch") || !strings.Contains(record, "0 signed") {
		t.Errorf("a key that fails: %+v, step %q", p, record)
	}
}

package ship_test

import (
	"strings"
	"testing"

	"github.com/guilbep/git-board/domain/releases"
	"github.com/guilbep/git-board/tools/ship"
	"github.com/guilbep/git-board/tools/ship/shiptest"
)

// runs makes target's overlay of env run tag (a first image tagged tag at digest "").
func runs(t *testing.T, fx *shiptest.Fixture, target int, env, tag, digest string) {
	t.Helper()
	reg := []string{"ghcr.test/app", "quay.test/app"}[target]
	fx.SetOverlay(t, target, env, releases.Deployed{Version: tag, Images: map[string]releases.Pin{reg + "/frontend": {Tag: tag, Digest: digest}}})
}

func TestProposalsFromTagAndLabel(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	r, tools, fx := shiptest.NewRunner(t)
	c := fx.Commit(t, "feat")
	fx.Tag(t, c, "v1.0.0")
	runs(t, fx, 0, "prod", "v1.0.0", "")
	runs(t, fx, 1, "prod", "v1.0.0", "")
	d := "sha256:aaaaaaaaaaaaaaaaaaaa"
	tools.Images["ghcr.test/app/frontend@"+d] = shiptest.FakeImage{Digest: d, Revision: c}
	runs(t, fx, 0, "dev", "dev", d)
	runs(t, fx, 1, "dev", "dev", "sha256:bbbbbbbbbbbbbbbbbbbb") // not in the registry
	runs(t, fx, 0, "stage", "stage", "")
	both(t, fx, "stage", releases.Deployed{Commit: c, Version: "v1.0.0"}) // adopted: left out

	ps, err := r.Proposals(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]ship.Proposal{}
	for _, p := range ps {
		got[p.Env+" "+p.Path+" "+p.Repo] = p
	}
	if len(ps) != 4 {
		t.Fatalf("proposals = %+v, want dev and prod on both targets", ps)
	}
	p := got["prod app/overlays/prod "+fx.ConfigBare[0]]
	if p.Commit != c || p.From != "tag" || p.Runs != "v1.0.0" {
		t.Errorf("prod = %+v", p)
	}
	p = got["dev app/overlays/dev "+fx.ConfigBare[0]]
	if p.Commit != c || p.From != "label" || p.Runs != "dev · sha256:aaaaaa" {
		t.Errorf("dev labelled = %+v", p)
	}
	p = got["dev app/overlays/dev "+fx.ConfigBare[1]]
	// no label: dev is a branch, and its head when the overlay was written is the guess
	if p.Commit != c || p.From != "branch" {
		t.Errorf("dev unlabelled = %+v, want the head of dev (%s) as a guess", p, c)
	}
}

func TestAdoptWritesOnlyAnnotations(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	r, _, fx := shiptest.NewRunner(t)
	c := fx.Commit(t, "feat")
	fx.Tag(t, c, "v1.0.0")
	runs(t, fx, 0, "prod", "v1.0.0", "")
	before := cloneOf(t, fx.ConfigBare[0])
	ps, err := r.Proposals(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var mine []ship.Proposal
	for _, p := range ps {
		if p.Env == "prod" && p.Repo == fx.ConfigBare[0] {
			mine = append(mine, p)
		}
	}
	if err := r.Adopt(ctx, mine); err != nil {
		t.Fatal(err)
	}
	after := cloneOf(t, fx.ConfigBare[0])
	if shiptest.Git(t, after, "log", "-1", "--format=%s") != "chore(manifest): adopt app (prod) [by dev via git-board]" {
		t.Errorf("message = %s", shiptest.Git(t, after, "log", "-1", "--format=%s"))
	}
	diff := shiptest.Git(t, after, "diff", "-U0", shiptest.Git(t, before, "rev-parse", "HEAD"), "HEAD")
	var changed []string
	for _, l := range strings.Split(diff, "\n") {
		if (strings.HasPrefix(l, "+") || strings.HasPrefix(l, "-")) && !strings.HasPrefix(l, "+++") && !strings.HasPrefix(l, "---") {
			changed = append(changed, l)
		}
	}
	want := "+commonAnnotations:|+  git-board/commit: " + c + "|+  git-board/version: v1.0.0"
	if strings.Join(changed, "|") != want {
		t.Errorf("changed lines = %q, want %q", changed, want)
	}
	if e := envOf(t, status(t, r), "prod"); e.Targets[0].Deployed.Commit != c || e.Targets[1].Deployed.Commit != "" {
		t.Errorf("prod = %+v", e)
	}
}

func TestAdoptRefusesUnknownCommit(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	r, _, fx := shiptest.NewRunner(t)
	c := fx.Commit(t, "feat")
	runs(t, fx, 0, "prod", "v1.0.0", "")
	before := heads(t, fx)
	ps := []ship.Proposal{
		{Env: "prod", Repo: fx.ConfigBare[0], Path: "app/overlays/prod", Commit: c},
		{Env: "prod", Repo: fx.ConfigBare[1], Path: "app/overlays/prod", Commit: "deadbeef"},
	}
	if err := r.Adopt(ctx, ps); err == nil || !strings.Contains(err.Error(), "prod") {
		t.Fatalf("Adopt = %v, want an error naming the proposal", err)
	}
	if got := heads(t, fx); got[0] != before[0] || got[1] != before[1] {
		t.Errorf("heads moved: %v -> %v", before, got)
	}
}

func TestAdoptValidatesBeforeWriting(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	r, _, fx := shiptest.NewRunner(t)
	c := fx.Commit(t, "feat")
	before := heads(t, fx)
	good := ship.Proposal{Env: "prod", Repo: fx.ConfigBare[0], Path: "app/overlays/prod", Commit: c}
	for name, bad := range map[string]ship.Proposal{
		"unknown repo": {Env: "prod", Repo: "/nowhere", Path: "app/overlays/prod", Commit: c},
		"unknown path": {Env: "prod", Repo: fx.ConfigBare[1], Path: "other/overlays/prod", Commit: c},
		"empty commit": {Env: "prod", Repo: fx.ConfigBare[1], Path: "app/overlays/prod"},
	} {
		if err := r.Adopt(ctx, []ship.Proposal{good, bad}); err == nil {
			t.Errorf("%s: Adopt succeeded", name)
		}
		if got := heads(t, fx); got[0] != before[0] || got[1] != before[1] {
			t.Errorf("%s: heads moved", name)
		}
	}
	r.Offline = true
	if err := r.Adopt(ctx, []ship.Proposal{good}); err == nil || !strings.Contains(err.Error(), "offline") {
		t.Errorf("offline Adopt = %v", err)
	}
}

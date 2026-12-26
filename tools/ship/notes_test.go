package ship_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/guilbep/git-board/domain/releases"
	"github.com/guilbep/git-board/tools/ship"
	"github.com/guilbep/git-board/tools/ship/shiptest"
)

// What a promoted candidate's releases say: their notes, the finals alone
// or all, newest first; their issues, a final's the ones merged since the
// final before, not none because its candidate has them; and which tags
// git-board made.
func TestReleasesOfAPromotedCandidate(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	r, _, fx, m := shipped(t)
	rc := cut(t, r, ship.Cut{Deploy: true})
	final, err := r.Promote(ctx, rc.Name)
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.Notes(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got, "## v1.0.1 (") || strings.Contains(got, "rc.1") || !strings.Contains(got, "#12") {
		t.Errorf("finals:\n%s", got)
	}
	all, err := r.Notes(ctx, true)
	if i, j := strings.Index(all, "## v1.0.1 ("), strings.Index(all, "## v1.0.1-rc.1 ("); err != nil || i < 0 || j < i {
		t.Errorf("all: %v\n%s", err, all)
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

	byHand := map[string]bool{}
	for _, row := range status(t, r).Releases {
		byHand[row.Tag.Name] = row.BeforeGitBoard
		if !row.BeforeGitBoard && row.Tag.Message != row.Tag.Name+" (git-board)" {
			t.Errorf("%s says %q", row.Tag.Name, row.Tag.Message)
		}
	}
	if want := map[string]bool{"v1.0.0": true, rc.Name: false, final.Name: false}; !maps.Equal(byHand, want) {
		t.Errorf("made before git-board: %v, want %v", byHand, want)
	}
}

// A comment, notes and a yank are written on the release's record and
// pushed, each.
func TestWhatIsSaidOfAReleaseIsPushed(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	r, _, fx, _ := shipped(t)
	rc := cut(t, r, ship.Cut{Deploy: true})
	const notes = "### fix\n\n- #12 better"
	for _, say := range []struct {
		what string
		do   func() error
		ok   func(releases.Record) bool
	}{
		{"a comment", func() error { return r.Comment(ctx, rc.Name, "looks good in stage") },
			func(rec releases.Record) bool {
				return len(rec.Comments) == 1 && rec.Comments[0].Message == "looks good in stage"
			}},
		{"notes", func() error { return r.SetNotes(ctx, rc.Name, notes) }, func(rec releases.Record) bool { return rec.Notes == notes }},
		{"a yank", func() error { return r.Yank(ctx, rc.Name, "bad") }, func(rec releases.Record) bool { return rec.Yanked == "bad" }},
	} {
		before := records(t, fx.AppBare)
		if err := say.do(); err != nil {
			t.Fatalf("%s: %v", say.what, err)
		}
		if rec, _, err := r.B.For(ctx, rc.Commit); err != nil || !say.ok(rec) {
			t.Errorf("%s: record = %+v, %v", say.what, rec, err)
		}
		if slices.Equal(records(t, fx.AppBare), before) {
			t.Errorf("%s: the remote's records didn't move", say.what)
		}
	}
	if got, _ := r.Notes(ctx, true); !strings.Contains(got, "yanked: bad") {
		t.Errorf("notes lack the yank:\n%s", got)
	}
	if err := r.Yank(ctx, "v9.9.9", "x"); err == nil {
		t.Error("yank of an unknown tag succeeded")
	}
	if err := r.SetNotes(ctx, "v1.0.0", "x"); err == nil || err.Error() != "v1.0.0 has no release record" {
		t.Errorf("notes of a tag without a record: %v", err)
	}
	r.Offline = true
	if err := r.Comment(ctx, rc.Name, "x"); err == nil || !strings.HasPrefix(err.Error(), "offline") {
		t.Errorf("offline comment: %v", err)
	}
}

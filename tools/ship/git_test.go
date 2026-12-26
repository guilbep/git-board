package ship_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guilbep/git-board/domain/releases"
	"github.com/guilbep/git-board/tools/ship"
	"github.com/guilbep/git-board/tools/ship/shiptest"
)

var ctx = context.Background()

const devOverlay = "images:\n  - name: app\n    newTag: old\n"

func identity(t *testing.T) {
	t.Helper()
	for k, v := range map[string]string{
		"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_SYSTEM": os.DevNull,
		"GIT_AUTHOR_NAME": "bot", "GIT_AUTHOR_EMAIL": "bot@example.com",
		"GIT_COMMITTER_NAME": "bot", "GIT_COMMITTER_EMAIL": "bot@example.com",
	} {
		t.Setenv(k, v)
	}
}

func cloneOf(t *testing.T, bare string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "clone")
	shiptest.Git(t, filepath.Dir(dir), "clone", bare, dir)
	return dir
}

func pushOtherCommit(t *testing.T, bare, file string) {
	t.Helper()
	dir := cloneOf(t, bare)
	if err := os.WriteFile(filepath.Join(dir, file), []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	shiptest.Git(t, dir, "commit", "-am", "other app")
	shiptest.Git(t, dir, "push", "origin", "HEAD")
}

func TestPushTagTaken(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	identity(t)
	work, bare := shiptest.NewRemote(t)
	other := cloneOf(t, bare)
	c := shiptest.Commit(t, work, "a")
	shiptest.Git(t, work, "push", "origin", "HEAD:dev")
	shiptest.Git(t, other, "fetch", "origin")
	taken, err := ship.PushTag(ctx, other, "origin", releases.Tag{Name: "v1.0.0-rc.1", Commit: c, Message: "x"})
	if err != nil || taken {
		t.Fatalf("first push: taken=%v err=%v", taken, err)
	}
	taken, err = ship.PushTag(ctx, work, "origin", releases.Tag{Name: "v1.0.0-rc.1", Commit: c, Message: "y"})
	if err != nil || !taken {
		t.Fatalf("second push: taken=%v err=%v", taken, err)
	}
	if got := shiptest.Git(t, work, "tag", "-l"); got != "" {
		t.Errorf("local tag left: %q", got)
	}
	if got := shiptest.Git(t, bare, "tag", "-l", "-n1"); !strings.Contains(got, "x") {
		t.Errorf("remote tag moved: %q", got)
	}
}

// A clone is renamed in whole: two opening the same repo at once both
// read it.
func TestOpenConfigRepoClonesWhole(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	identity(t)
	bare := shiptest.NewConfigRepo(t, map[string]string{"epfl/app/overlays/dev/kustomization.yaml": devOverlay})
	cache := t.TempDir()
	errs := make(chan error, 2)
	for range 2 {
		go func() {
			c, err := ship.OpenConfigRepo(ctx, cache, bare)
			if err == nil {
				_, err = c.Read(ctx, "epfl/app/overlays/dev")
			}
			errs <- err
		}()
	}
	for range 2 {
		if err := <-errs; err != nil {
			t.Error(err)
		}
	}
}

func TestUpdateReplaysOnRejectedPush(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	identity(t)
	bare := shiptest.NewConfigRepo(t, map[string]string{
		"epfl/app/overlays/dev/kustomization.yaml": devOverlay,
		"epfl/other/README":                        "x",
	})
	c, err := ship.OpenConfigRepo(ctx, t.TempDir(), bare)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	commit, err := c.Update(ctx, "epfl/app/overlays/dev", "msg", func(o *releases.Overlay) (bool, error) {
		calls++
		if calls == 1 {
			pushOtherCommit(t, bare, "epfl/other/README")
		}
		return o.Set(releases.Deployed{Commit: "abc", Version: "1.0.0"}, "", nil)
	})
	if err != nil || commit == "" || calls != 2 {
		t.Fatalf("commit=%q calls=%d err=%v", commit, calls, err)
	}
	if got := shiptest.Git(t, bare, "log", "--format=%s", "main"); got != "msg\nother app\ninit" {
		t.Errorf("log = %q", got)
	}
	if got := shiptest.Git(t, bare, "rev-parse", "main"); got != commit {
		t.Errorf("main %s != commit %s", got, commit)
	}
}

func TestUpdateNothingToCommit(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	identity(t)
	bare := shiptest.NewConfigRepo(t, map[string]string{"a/kustomization.yaml": devOverlay})
	c, _ := ship.OpenConfigRepo(ctx, t.TempDir(), bare)
	commit, err := c.Update(ctx, "a", "msg", func(*releases.Overlay) (bool, error) { return false, nil })
	if err != nil || commit != "" {
		t.Fatalf("commit=%q err=%v", commit, err)
	}
}

func TestHistory(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	identity(t)
	bare := shiptest.NewConfigRepo(t, map[string]string{"a/kustomization.yaml": devOverlay})
	c, _ := ship.OpenConfigRepo(ctx, t.TempDir(), bare)
	_, err := c.Update(ctx, "a", "chore(manifest): update app (dev) v1.2.3 [by me]", func(o *releases.Overlay) (bool, error) {
		return o.Set(releases.Deployed{Commit: "abc", Version: "1.2.3"}, "", nil)
	})
	if err != nil {
		t.Fatal(err)
	}
	h, err := c.History(ctx, "a", 5)
	if err != nil || len(h) != 2 {
		t.Fatalf("history = %+v err=%v", h, err)
	}
	if h[0].Version != "v1.2.3" || h[0].Author != "bot" || h[1].Version != "" || h[0].Date.IsZero() {
		t.Errorf("history = %+v", h)
	}
}

func TestIsAncestorEqual(t *testing.T) {
	t.Parallel()
	work, _ := shiptest.NewRemote(t)
	a := shiptest.Git(t, work, "rev-parse", "HEAD")
	b := shiptest.Commit(t, work, "b")
	for _, c := range []struct {
		x, y string
		want bool
	}{{a, a, true}, {a, b, true}, {b, a, false}} {
		got, err := ship.IsAncestor(ctx, work, c.x, c.y)
		if err != nil || got != c.want {
			t.Errorf("IsAncestor(%.7s, %.7s) = %v, %v", c.x, c.y, got, err)
		}
	}
}

func TestReleaseTagsSkipsOthers(t *testing.T) {
	identity(t)
	work, _ := shiptest.NewRemote(t)
	c := shiptest.Git(t, work, "rev-parse", "HEAD")
	for _, n := range []string{"v1.0.0", "v1.1.0-rc.1", "docs"} {
		shiptest.Git(t, work, "tag", "-a", n, "-m", "m "+n)
	}
	tags, err := ship.ReleaseTags(ctx, work)
	if err != nil || len(tags) != 2 || tags[0].Name != "v1.1.0-rc.1" || tags[1].Name != "v1.0.0" {
		t.Fatalf("tags = %+v err=%v", tags, err)
	}
	if tags[0].Commit != c || tags[0].Message != "m v1.1.0-rc.1" || tags[0].Date.IsZero() {
		t.Errorf("tag = %+v", tags[0])
	}
	if at := releases.TagsAt(tags, c); len(at) != 2 {
		t.Errorf("TagsAt = %+v", at)
	}
}

func TestReadSeesRemoteOnlyAfterFetch(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	identity(t)
	bare := shiptest.NewConfigRepo(t, map[string]string{"a/kustomization.yaml": devOverlay})
	c1, _ := ship.OpenConfigRepo(ctx, t.TempDir(), bare)
	c2, _ := ship.OpenConfigRepo(ctx, t.TempDir(), bare)
	if _, err := c2.Update(ctx, "a", "msg", func(o *releases.Overlay) (bool, error) {
		return o.Set(releases.Deployed{Commit: "abc", Version: "9.9.9"}, "", nil)
	}); err != nil {
		t.Fatal(err)
	}
	o, err := c1.Read(ctx, "a")
	if err != nil || o.Deployed("").Version != "" {
		t.Fatalf("before Fetch: %+v err=%v", o, err)
	}
	if h, _ := c1.History(ctx, "a", 5); len(h) != 1 {
		t.Errorf("history before Fetch = %+v", h)
	}
	if err := c1.Fetch(ctx); err != nil {
		t.Fatal(err)
	}
	o, err = c1.Read(ctx, "a")
	if err != nil || o.Deployed("").Version != "9.9.9" {
		t.Fatalf("after Fetch: %+v err=%v", o, err)
	}
}

func TestPushTagFailureLeavesNoLocalTag(t *testing.T) {
	identity(t)
	work, _ := shiptest.NewRemote(t)
	c := shiptest.Git(t, work, "rev-parse", "HEAD")
	taken, err := ship.PushTag(ctx, work, filepath.Join(t.TempDir(), "nope.git"), releases.Tag{Name: "v1.0.0", Commit: c, Message: "x"})
	if err == nil || taken {
		t.Fatalf("taken=%v err=%v", taken, err)
	}
	if got := shiptest.Git(t, work, "tag", "-l"); got != "" {
		t.Errorf("local tag left: %q", got)
	}
}

func TestMergesParsesBothSubjects(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	_, _, fx := shiptest.NewRunner(t)
	from := fx.Commit(t, "not a merge")
	a := fx.Merge(t, "fix/1-a", "")
	b := fx.Merge(t, "feat/2-b", "Merge pull request #9 from org/feat/2-b")
	c := fx.Merge(t, "chore/3-c", "Release the hounds")
	want := []ship.Merge{
		{Commit: a, Subject: "Merge branch 'fix/1-a' into dev", Branch: "fix/1-a"},
		{Commit: b, Subject: "Merge pull request #9 from org/feat/2-b", Branch: "feat/2-b"},
		{Commit: c, Subject: "Release the hounds"},
	}
	if ms, err := ship.Merges(ctx, fx.App, from, "dev"); err != nil || !slices.Equal(ms, want) {
		t.Errorf("Merges since %.7s = %+v, %v\nwant %+v", from, ms, err, want)
	}
	if ms, err := ship.Merges(ctx, fx.App, "", "dev"); err != nil || !slices.Equal(ms, want) {
		t.Errorf("all Merges = %+v, %v", ms, err)
	}
	if ms, err := ship.Merges(ctx, fx.App, c, "dev"); err != nil || ms != nil {
		t.Errorf("Merges since the head = %+v, %v", ms, err)
	}
}

// A clone that signs with an SSH key signs the tag it cuts, and the tag
// still reads as its commit's.
func TestPushTagSigned(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	identity(t)
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("no ssh-keygen")
	}
	work, _ := shiptest.NewRemote(t)
	key := filepath.Join(t.TempDir(), "key")
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", key).CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen: %v\n%s", err, out)
	}
	shiptest.Git(t, work, "config", "gpg.format", "ssh")
	shiptest.Git(t, work, "config", "user.signingkey", key)
	c := shiptest.Git(t, work, "rev-parse", "HEAD")
	if taken, err := ship.PushTag(ctx, work, "origin", releases.Tag{Name: "v1.0.0", Commit: c, Message: "v1.0.0 (git-board)"}); err != nil || taken {
		t.Fatalf("taken=%v err=%v", taken, err)
	}
	if got := shiptest.Git(t, work, "cat-file", "tag", "v1.0.0"); !strings.Contains(got, "-----BEGIN SSH SIGNATURE-----") {
		t.Errorf("the tag isn't signed:\n%s", got)
	}
	tags, err := ship.ReleaseTags(ctx, work)
	if err != nil || len(tags) != 1 || tags[0].Commit != c || tags[0].Message != "v1.0.0 (git-board)" {
		t.Errorf("tags %+v, %v", tags, err)
	}
}

// A key that never answers holds no release: the tag gives up, says to
// unlock the key, and leaves no tag.
func TestPushTagSigningKeyNeverAnswers(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	identity(t)
	work, _ := shiptest.NewRemote(t)
	slow, answered := filepath.Join(t.TempDir(), "slow"), filepath.Join(t.TempDir(), "answered")
	if err := os.WriteFile(slow, []byte("#!/bin/sh\nsleep 30\n: > '"+answered+"'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	shiptest.Git(t, work, "config", "gpg.format", "ssh")
	shiptest.Git(t, work, "config", "user.signingkey", "/nowhere/key")
	shiptest.Git(t, work, "config", "gpg.ssh.program", slow)
	old := ship.TagSignTimeout
	ship.TagSignTimeout = 300 * time.Millisecond
	t.Cleanup(func() { ship.TagSignTimeout = old })
	_, err := ship.PushTag(ctx, work, "origin", releases.Tag{Name: "v1.0.0", Commit: shiptest.Git(t, work, "rev-parse", "HEAD"), Message: "x"})
	if err == nil || !strings.Contains(err.Error(), "didn't answer") {
		t.Fatalf("err %v", err)
	}
	if _, err := os.Stat(answered); err == nil {
		t.Error("it waited for the key's answer")
	}
	if got := shiptest.Git(t, work, "tag", "-l"); got != "" {
		t.Errorf("a tag was left: %q", got)
	}
}

func TestReleaseTagsListsOtherLabels(t *testing.T) {
	identity(t)
	work, _ := shiptest.NewRemote(t)
	for _, n := range []string{"v1.0.0", "v1.1.0-rc.1", "v1.1.0-sync.8", "v1.1.0-beta", "v1.1.0"} {
		shiptest.Git(t, work, "tag", "-a", n, "-m", "m "+n)
	}
	tags, err := ship.ReleaseTags(ctx, work)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, x := range tags {
		names = append(names, x.Name)
	}
	if got := strings.Join(names, " "); got != "v1.1.0 v1.1.0-sync.8 v1.1.0-rc.1 v1.0.0" {
		t.Errorf("tags = %s", got)
	}
	if v := tags[1].Version; v.Pre != "sync" || v.RC != 8 {
		t.Errorf("v1.1.0-sync.8 = %+v", v)
	}
}

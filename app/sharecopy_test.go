package app

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/fake"
)

// A copy is offered to the team by a pull request whose one change is its
// address: the files here, with what is not committed, stay as they are.
func TestShareCopy(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	seed, origin := t.TempDir(), emptyBare(t, "maps.git")
	gitT(t, seed, "init", "-q", "-b", "main")
	commitFile(t, seed, "src/main.go", "package main\n")
	commitFile(t, seed, ".git-board.toml", "# ours\n[copies]\nplaces = [\"git@old.example.org:lab/maps.git\"]\n")
	gitT(t, seed, "push", "-q", origin, "main")
	b := cloned(t, origin)
	gitT(t, b.Dir, "checkout", "-q", "-b", "mine")
	commitFile(t, b.Dir, "src/main.go", "package mine\n")
	before := gitT(t, b.Dir, "status", "--porcelain", "-b") + gitT(t, b.Dir, "rev-parse", "HEAD")
	const place = "https://gitlab.com/ana/maps.git"
	disk := filepath.Join(t.TempDir(), "maps.git")
	for _, p := range []string{place, disk} {
		if err := b.AddCopy(ctx, p, false); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := b.ShareCopy(ctx, place); !errors.Is(err, ErrNoPuller) {
		t.Errorf("origin on no forge: %v", err)
	}
	f := fake.New("github.com/o/maps")
	b.PRs = NewPullCache()
	b.PRs.Open = func(context.Context, *Board) (forge.Puller, error) { return f, nil }
	for _, p := range []string{disk, "https://gitlab.com/ana/other.git", "git@old.example.org:lab/maps.git"} {
		if url, err := b.ShareCopy(ctx, p); err == nil {
			t.Errorf("%s: offered at %s", p, url)
		}
	}
	url, err := b.ShareCopy(ctx, place)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := b.ShareCopy(ctx, place); again != url || err != nil {
		t.Errorf("again: %q, %v; it was %q", again, err, url)
	}
	if now := gitT(t, b.Dir, "status", "--porcelain", "-b") + gitT(t, b.Dir, "rev-parse", "HEAD"); now != before {
		t.Errorf("the checkout changed: %s, it was %s", now, before)
	}
	branch := shareBranch(place)
	if got := strings.TrimSpace(gitT(t, origin, "diff", "--name-only", "main..."+branch)); got != ".git-board.toml" {
		t.Errorf("it changes %q", got)
	}
	if got := gitT(t, origin, "show", branch+":.git-board.toml"); !strings.HasPrefix(got, "# ours\n") || !strings.Contains(got, place) || !strings.Contains(got, "git@old.example.org") {
		t.Errorf("the file: %s", got)
	}
	pr, err := f.FindPR(ctx, branch)
	if err != nil || pr == nil || pr.Base != "main" || !strings.Contains(pr.Body, place) || pr.URL != url {
		t.Errorf("the pull request: %+v, %v", pr, err)
	}
	at := func() CopyPlace {
		all, err := b.ListCopies(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range all {
			if c.Address == place {
				return c
			}
		}
		return CopyPlace{}
	}
	if c := at(); c.Pull != url || c.Team {
		t.Errorf("offered: %+v", c)
	}
	// merged: it is the team's
	gitT(t, origin, "update-ref", "refs/heads/main", "refs/heads/"+branch)
	gitT(t, b.Dir, "fetch", "-q")
	if c := at(); !c.Team || c.Pull != "" {
		t.Errorf("merged: %+v", c)
	}
}

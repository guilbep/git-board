package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/guilbep/git-board/domain/issues"
)

// copied is a project at origin with a copy, and two people's clones of it.
type copied struct {
	origin, copy string
	a, b         *Board
}

func emptyBare(t *testing.T, name string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), name)
	gitT(t, t.TempDir(), "init", "-q", "--bare", "-b", "main", dir)
	return dir
}

func cloned(t *testing.T, from string) *Board {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "work")
	gitT(t, t.TempDir(), "clone", "-q", from, dir)
	b, err := Open(t.Context(), dir, Options{Who: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.People.New(t.Context(), filepath.Base(filepath.Dir(dir)), ""); err != nil {
		t.Fatal(err)
	}
	b.Close()
	if b, err = Open(t.Context(), dir, Options{Who: true}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { b.Close() })
	return b
}

func twoWithACopy(t *testing.T) copied {
	t.Helper()
	c := copied{origin: emptyBare(t, "origin.git"), copy: emptyBare(t, "copy.git")}
	seed := t.TempDir()
	gitT(t, seed, "init", "-q", "-b", "main")
	commitFile(t, seed, "main.go", "package main\n")
	gitT(t, seed, "tag", "v1.0.0")
	gitT(t, seed, "push", "-q", c.origin, "main", "v1.0.0")
	c.a, c.b = cloned(t, c.origin), cloned(t, c.origin)
	for _, b := range []*Board{c.a, c.b} {
		if err := b.AddCopy(t.Context(), c.copy, false); err != nil {
			t.Fatal(err)
		}
	}
	return c
}

func syncT(t *testing.T, b *Board) map[string]string {
	t.Helper()
	said := map[string]string{}
	if err := b.SyncWhole(t.Context(), Whole{Remote: BoardRemote, Step: func(name, state, note string) { said[name] = state + " " + note }}); err != nil {
		t.Fatalf("sync: %v (%v)", err, said)
	}
	return said
}

func writeT(t *testing.T, b *Board, title string) {
	t.Helper()
	if _, err := b.Issues.New(t.Context(), issues.NewReq{Title: title}); err != nil {
		t.Fatal(err)
	}
}

func titles(t *testing.T, b *Board) []string {
	t.Helper()
	list, err := b.Issues.List(t.Context(), issuesListAll)
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, is := range list {
		out = append(out, is.Title)
	}
	slices.Sort(out)
	return out
}

func wantTitles(t *testing.T, who string, b *Board, want ...string) {
	t.Helper()
	if got := titles(t, b); !slices.Equal(got, want) {
		t.Errorf("%s has %q, want %q", who, got, want)
	}
}

func goesAway(t *testing.T, place string) (back func()) {
	t.Helper()
	if err := os.Rename(place, place+".away"); err != nil {
		t.Fatal(err)
	}
	return func() {
		if err := os.Rename(place+".away", place); err != nil {
			t.Fatal(err)
		}
	}
}

// Origin goes away: two people go on through the copy, and origin has all of
// it once it is back, each issue once.
func TestOriginGoesAway(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	c := twoWithACopy(t)
	writeT(t, c.a, "one")
	if said := syncT(t, c.a); !strings.Contains(said[StepCopies], "the board, 1 branch and 1 tag") {
		t.Errorf("the first copy: %v", said)
	}
	if got, want := gitT(t, c.copy, "rev-parse", "main", "v1.0.0"), gitT(t, c.origin, "rev-parse", "main", "v1.0.0"); got != want {
		t.Errorf("the copy's code is %s, origin's %s", got, want)
	}

	back := goesAway(t, c.origin)
	writeT(t, c.a, "two")
	if said := syncT(t, c.a); !strings.HasPrefix(said[StepPull], "done") || !strings.Contains(said[StepPull], "does not answer") || !strings.HasPrefix(said[StepPush], "skipped") || !strings.HasPrefix(said[StepCopies], "done") {
		t.Errorf("with origin away: %v", said)
	}
	writeT(t, c.b, "three")
	syncT(t, c.b)
	syncT(t, c.a)
	wantTitles(t, "a, origin away,", c.a, "one", "three", "two")
	wantTitles(t, "b, origin away,", c.b, "one", "three", "two")

	back()
	syncT(t, c.b)
	syncT(t, c.a)
	wantTitles(t, "a", c.a, "one", "three", "two")
	third := cloned(t, c.origin)
	if _, err := third.Pull(t.Context(), BoardRemote); err != nil {
		t.Fatal(err)
	}
	wantTitles(t, "a new clone of origin", third, "one", "three", "two")
	all, err := c.a.Copies(t.Context())
	if err != nil || len(all) != 1 || all[0].SentAt.IsZero() || all[0].Problem != "" || all[0].Team {
		t.Errorf("the copies: %+v, %v", all, err)
	}
}

// Origin is lost: the copy becomes it, the old place is brought up to date
// when it comes back, and nobody loses or doubles an issue.
func TestACopyBecomesOrigin(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	c := twoWithACopy(t)
	writeT(t, c.a, "one")
	if _, err := c.a.UseCopy(ctx, c.copy); err == nil || !strings.Contains(err.Error(), "no board yet") {
		t.Errorf("a copy with no board was used: %v", err)
	}
	syncT(t, c.a)
	back := goesAway(t, c.origin)
	writeT(t, c.a, "two")
	for _, b := range []*Board{c.a, c.b} {
		if note, err := b.UseCopy(ctx, c.copy); err != nil || !strings.HasPrefix(note, "origin is "+c.copy) {
			t.Fatalf("use: %q, %v", note, err)
		}
	}
	if got := gitT(t, c.a.Dir, "remote"); got != "origin" {
		t.Errorf("the remotes are %q", got)
	}
	syncT(t, c.a)
	syncT(t, c.b)
	wantTitles(t, "b", c.b, "one", "two")
	all, err := c.b.Copies(ctx)
	if err != nil || len(all) != 1 || all[0].Address != c.origin || all[0].Problem == "" {
		t.Errorf("the old place: %+v, %v", all, err)
	}
	back()
	syncT(t, c.b)
	old := cloned(t, c.origin)
	if _, err := old.Pull(ctx, BoardRemote); err != nil {
		t.Fatal(err)
	}
	wantTitles(t, "the old place", old, "one", "two")
	if err := c.b.RemoveCopy(ctx, c.origin); err != nil {
		t.Fatal(err)
	}
	if all, err := c.b.Copies(ctx); err != nil || len(all) != 0 {
		t.Errorf("a copy taken away is still there: %+v, %v", all, err)
	}
}

// A branch rewritten at origin keeps its old commits in the copy, and a copy
// that does not answer holds nothing up.
func TestACopyLosesNothing(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	c := twoWithACopy(t)
	was := gitT(t, c.origin, "rev-parse", "main")
	syncT(t, c.a)
	tree := gitT(t, c.a.Dir, "rev-parse", "HEAD^{tree}")
	other := gitT(t, c.a.Dir, "commit-tree", tree, "-m", "rewritten")
	gitT(t, c.a.Dir, "push", "-q", "--force", "origin", other+":refs/heads/main")
	if said := syncT(t, c.a); !strings.Contains(said[StepCopies], "kept as there: main") {
		t.Errorf("the rewritten branch: %v", said)
	}
	if got := gitT(t, c.copy, "rev-parse", "main"); got != was {
		t.Errorf("the copy's main is %s, was %s", got, was)
	}
	goesAway(t, c.copy)
	writeT(t, c.a, "one")
	if said := syncT(t, c.a); !strings.Contains(said[StepCopies], "is behind") || !strings.HasPrefix(said[StepPush], "done") {
		t.Errorf("with the copy away: %v", said)
	}
}

// The team's copies are those of the base branch, and an address with a login
// in it is refused.
func TestTheTeamsCopies(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	c := twoWithACopy(t)
	for _, bad := range []string{"", "https://me:secret@example.org/x.git", "postgres://db/x", "../x", c.origin} {
		if err := c.a.AddCopy(ctx, bad, true); err == nil || strings.Contains(err.Error(), "secret") {
			t.Errorf("%q: %v", bad, err)
		}
	}
	team := emptyBare(t, "team.git")
	commitFile(t, c.a.Dir, ".git-board.toml", "[copies]\nplaces = [\""+team+"\"]\n")
	if all, err := c.a.Copies(ctx); err != nil || len(all) != 1 {
		t.Errorf("before it is on the base branch: %+v, %v", all, err)
	}
	here, err := Open(ctx, c.a.Dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer here.Close()
	if all, err := here.ListCopies(ctx); err != nil || len(all) != 2 || !all[1].Waits {
		t.Errorf("it is not told that it waits: %+v, %v", all, err)
	}
	gitT(t, c.a.Dir, "push", "-q", "origin", "HEAD:main")
	gitT(t, c.a.Dir, "fetch", "-q")
	all, err := c.a.Copies(ctx)
	if err != nil || len(all) != 2 || !all[0].Team || all[0].Address != team {
		t.Errorf("once it is there: %+v, %v", all, err)
	}
}

package issuesync

import (
	"fmt"
	"os/exec"
	"slices"
	"testing"

	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/domain/people"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/fake"
	"github.com/guilbep/git-board/kernel"
	bsync "github.com/guilbep/git-board/sync"
)

// Five people each read the same new forge issue on their own computer, the
// forge editing it in between, and each writes on it before they exchange the
// board. It is one issue, with all they wrote, once on the forge.
func TestFiveClonesPullOneIssue(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	hub := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init", "-q", "--bare", hub)
	f := fake.New(key)
	fi := sample()
	fi.Status = "open"
	f.Add(fi)
	kinds := []string{issues.Kind.Name(), people.Kind.Name(), bsync.Kind.Name()}
	const n = 5
	var all []*kernel.Board
	for i := range n {
		dir := newRepo(t)
		run("-C", dir, "remote", "add", "hub", hub)
		s := open(t, dir)
		all = append(all, s)
		if i == 3 {
			f.Edit("1", func(fi *forge.Issue) { fi.Title, fi.Body, fi.Updated = "T2", "B2", 1200 })
		}
		if _, err := Pull(ctx, s, Options{}, f); err != nil {
			t.Fatal(err)
		}
		ids, err := ListIssues(s)
		if err != nil || len(ids) != 1 {
			t.Fatalf("clone %d has %d issues, %v", i, len(ids), err)
		}
		me, err := CreatePerson(ctx, s, NewPerson("", fmt.Sprint("p", i), ""))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := DoIssue(ctx, s, ids[0], NewComment(me.ID, fmt.Sprint("from ", i))); err != nil {
			t.Fatal(err)
		}
		if i == 4 { // its own create's id is the body's, here and after the exchange
			is, err := LoadIssue(s, ids[0])
			if err != nil {
				t.Fatal(err)
			}
			if _, err := DoIssue(ctx, s, ids[0], SetMeta(me.ID, is.BodyOp, map[string]string{"k": "v"})); err != nil {
				t.Fatal(err)
			}
		}
	}
	for range 2 {
		for _, s := range all { // as a whole sync does: the board in, the forge, the board out
			r := s.Store().Caps().Remote
			if _, err := r.Fetch(ctx, "hub", kinds...); err != nil {
				t.Fatal(err)
			}
			if _, err := r.Merge(ctx, "hub", kinds...); err != nil {
				t.Fatal(err)
			}
			if _, err := Sync(ctx, s, Options{}, f); err != nil {
				t.Fatal(err)
			}
			if err := r.Push(ctx, "hub", kinds...); err != nil {
				t.Fatal(err)
			}
		}
	}
	if list, err := f.Issues(ctx, 0); err != nil || len(list) != 1 {
		t.Errorf("the forge has %d issues, %v", len(list), err)
	}
	there, _ := f.Get("1")
	if there.Title != "T2" || bsync.Unwrap(there.Body).Body != "B2" || len(there.Comments) != 1+n {
		t.Errorf("the forge has %q, %q, %d comments", there.Title, there.Body, len(there.Comments))
	}
	for i, s := range all[:n-1] { // the last push was the last clone's: the others take it in
		if _, err := s.Store().Caps().Remote.Fetch(ctx, "hub", kinds...); err != nil {
			t.Fatal(i, err)
		}
		if _, err := s.Store().Caps().Remote.Merge(ctx, "hub", kinds...); err != nil {
			t.Fatal(i, err)
		}
	}
	for i, s := range all {
		ids, err := ListIssues(s)
		if err != nil || len(ids) != 1 {
			t.Errorf("clone %d has %d issues, %v", i, len(ids), err)
			continue
		}
		is, err := LoadIssue(s, ids[0])
		if err != nil {
			t.Fatal(err)
		}
		var said []string
		for _, c := range is.Comments {
			said = append(said, c.Body)
		}
		slices.Sort(said)
		if is.Title != "T2" || is.Body != "B2" || is.Meta["k"] != "v" || !slices.Equal(said, []string{"from 0", "from 1", "from 2", "from 3", "from 4", "hi"}) {
			t.Errorf("clone %d has %q, %q, %v, %q", i, is.Title, is.Body, is.Meta, said)
		}
	}
}

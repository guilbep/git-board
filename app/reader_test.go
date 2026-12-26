package app

import (
	"errors"
	"strings"
	"testing"

	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/tools/boardgen"
)

// A board opened to be read refuses each write that a read's neighbours
// make: to the board, to the clone's own files, to its code.
func TestReaderRefusesWrites(t *testing.T) {
	t.Parallel()
	ctx, dir := t.Context(), t.TempDir()
	g, err := boardgen.Git(ctx, dir, boardgen.Options{Issues: 1, People: 1})
	if err != nil {
		t.Fatal(err)
	}
	b, err := Open(ctx, dir, Options{Who: true, cache: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	id := string(g.Issues[0])
	for name, write := range map[string]func() error{
		"new issue": func() error { _, err := b.Issues.New(ctx, issues.NewReq{Title: "x"}); return err },
		"comment":   func() error { _, _, err := b.Issues.Comment(ctx, id, "x"); return err },
		"person":    func() error { _, err := b.People.New(ctx, "x", "x@example.com"); return err },
		"numbers":   func() error { return b.Issues.InitNumbers(ctx, "GB", 1) },
		"me":        func() error { return b.People.Adopt(ctx, string(g.People[0])) },
		"follow":    func() error { yes := true; _, _, err := b.Issues.Follow(ctx, id, &yes, ""); return err },
		"seen":      func() error { return b.Issues.Seen(ctx, []string{id}, "") },
		"views":     func() error { return b.Issues.FollowViews(ctx, nil, true, "") },
		"finding":   func() error { return b.hereFindings().Add(ctx, id, anEntry("high", "x")) },
	} {
		if err := write(); !errors.Is(err, ErrReadOnly) {
			t.Errorf("%s: %v, want refused", name, err)
		}
	}
	if err := b.Code().CreateBranch(ctx, "x", "HEAD"); err == nil {
		t.Error("a branch made")
	}
	if _, err := gitRun(ctx, dir, "config", "remote.origin.partialCloneFilter", "blob:none"); err != nil || !settings(ctx, dir, false).partial {
		t.Errorf("a partial clone is not known by its filter, %v", err)
	}
	// a git that answers more than a read should hold is an error, not a page
	if _, err := gitRun(ctx, dir, "-c", "user.name=x", "-c", "user.email=x@example.com", "commit", "-q", "--allow-empty", "-m", "x"); err != nil {
		t.Fatal(err)
	}
	b.limit.Max = 10
	if _, err := (&Reader{b: b}).Work(ctx); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Errorf("a git that answers too much: %v", err)
	}
	if _, err := OpenReader(ctx, dir, t.TempDir(), ""); err == nil {
		t.Error("a Reader in a process whose git was not told to write nothing")
	}
}

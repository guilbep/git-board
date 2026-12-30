package app

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/domain/issues/issuesync"
)

// A board is new to the forges until it met one, started over, or was said to
// be another one on purpose.
func TestNewHere(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	dir := t.TempDir()
	gitT(t, dir, "init", "-q")
	h := commitFile(t, dir, "a", "a")
	b, err := Open(ctx, dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { b.Close() })
	if !b.newHere(ctx) {
		t.Error("a new board is not new")
	}
	gitT(t, dir, "config", ApartKey, "yes")
	if b.newHere(ctx) {
		t.Error("said to be another board, and still stopped")
	}
	gitT(t, dir, "config", "--unset", ApartKey)
	gitT(t, dir, "update-ref", resetRef, h)
	if b.newHere(ctx) {
		t.Error("started over, and still stopped")
	}
	err = otherBoard(issuesync.OtherBoard{Key: "github.com/o/r", Issues: 2})
	if Classify(err) != Usage || !strings.Contains(err.Error(), "git board copy add") || !strings.Contains(err.Error(), ApartKey+" true") {
		t.Errorf("it says %v", err)
	}
	if other := errors.New("x"); otherBoard(other) != other || otherBoard(nil) != nil {
		t.Error("another error is changed")
	}
}

// What a sync kept off a forge is on the issue until a sync sends it, or the
// forge syncs no more.
func TestKeptOffIsOnTheIssue(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	dir := t.TempDir()
	gitT(t, dir, "init", "-q")
	gitT(t, dir, "remote", "add", "origin", "https://github.com/o/r")
	b, err := Open(ctx, dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { b.Close() })
	me, err := issuesync.CreatePerson(ctx, b.Kernel, issuesync.NewPerson("", "me", ""))
	if err != nil {
		t.Fatal(err)
	}
	is, err := issuesync.CreateIssue(ctx, b.Kernel, issuesync.NewCreate(me.ID, "One", ""))
	if err != nil {
		t.Fatal(err)
	}
	off := func() issues.Thread {
		t.Helper()
		th, err := b.Issues.Show(ctx, is.ID)
		if err != nil {
			t.Fatal(err)
		}
		return th
	}
	if th := off(); th.KeptOffWords() != "" {
		t.Errorf("before a sync: %q", th.KeptOff)
	}
	for _, key := range []string{"github.com/o/r", "gitlab.com/7"} { // the second syncs no more
		if err := b.noteKept(key, []string{is.ID}, nil); err != nil {
			t.Fatal(err)
		}
	}
	if th := off(); !slices.Equal(th.KeptOff, []string{"github.com/o/r"}) || !strings.HasPrefix(th.KeptOffWords(), "kept off github.com/o/r, all or in part") {
		t.Errorf("kept off: %q", th.KeptOff)
	}
	if err := b.noteKept("github.com/o/r", nil, nil); err != nil {
		t.Fatal(err)
	}
	if th := off(); len(th.KeptOff) != 0 {
		t.Errorf("once it went: %q", th.KeptOff)
	}
}

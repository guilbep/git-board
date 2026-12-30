package issuesync

import (
	"errors"
	"testing"

	"github.com/guilbep/git-board/forge/fake"
)

// A new board that meets a forge holding another board's issues writes
// nothing, here and there; with the other board's issues here, it goes on.
func TestAnotherBoardsForgeStopsTheSync(t *testing.T) {
	t.Parallel()
	f := fake.New(key)
	first := newStore(t)
	p, err := CreatePerson(t.Context(), first, NewPerson("", "dev", ""))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CreateIssue(t.Context(), first, NewCreate(p.ID, "made here", "its body")); err != nil {
		t.Fatal(err)
	}
	if _, err := Sync(t.Context(), first, Options{NewHere: true}, f); err != nil {
		t.Fatalf("a new board and an empty forge: %v", err)
	}
	if _, err := Sync(t.Context(), first, Options{NewHere: true}, f); err != nil {
		t.Fatalf("the board that made them: %v", err)
	}
	before := len(f.Writes())

	other := newStore(t)
	q, err := CreatePerson(t.Context(), other, NewPerson("", "dev", ""))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CreateIssue(t.Context(), other, NewCreate(q.ID, "another", "")); err != nil {
		t.Fatal(err)
	}
	for _, sync := range []Options{{NewHere: true}, {NewHere: true, Check: true}} {
		_, err := Sync(t.Context(), other, sync, f)
		var o OtherBoard
		if !errors.As(err, &o) || o.Key != key || o.Issues != 1 {
			t.Fatalf("another board: %v", err)
		}
	}
	if ids, _ := ListIssues(other); len(ids) != 1 {
		t.Errorf("it took %d issues", len(ids)-1)
	}
	if n := len(f.Writes()) - before; n != 0 {
		t.Errorf("it wrote %d times on the forge", n)
	}
	if _, err := Sync(t.Context(), other, Options{}, f); err != nil { // told to go on
		t.Fatal(err)
	}
}

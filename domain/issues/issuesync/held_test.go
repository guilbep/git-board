package issuesync

import (
	"context"
	"testing"
	"time"

	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/fake"
	"github.com/guilbep/git-board/kernel"
	bsync "github.com/guilbep/git-board/sync"
)

// unlisted is a forge whose listing is empty, as when nothing changed there
// since the last run. The fake alone lists what a run wrote in the same
// second.
type unlisted struct{ *fake.Forge }

func (unlisted) Issues(context.Context, int64) ([]forge.Issue, error) { return nil, nil }

// dated is a forge whose issues last changed at a time a test sets, and
// whose listing leaves out those older than since.
type dated struct {
	*fake.Forge
	at int64
}

func (d *dated) Issues(ctx context.Context, since int64) ([]forge.Issue, error) {
	if d.at < since {
		return nil, nil
	}
	list, err := d.Forge.Issues(ctx, 0)
	for i := range list {
		list[i].Updated = d.at
	}
	return list, err
}

// holdAll holds every write.
func holdAll(Write) bool { return false }

// What waits is counted from the forge issue as it is: one deleted or made
// confidential there takes nothing, so nothing waits for it.
func TestNothingWaitsForAGoneIssue(t *testing.T) {
	t.Parallel()
	for name, lose := range map[string]func(*fake.Forge){
		"deleted":      func(f *fake.Forge) { f.Delete("1") },
		"confidential": func(f *fake.Forge) { f.SetConfidential("1", true) },
	} {
		for what, op := range map[string]func(*Issue) kernel.Op{
			"title":  func(*Issue) kernel.Op { return SetTitle("a", "T2") },
			"delete": func(is *Issue) kernel.Op { return Delete("a", is.BodyOp) },
		} {
			t.Run(name+", "+what, func(t *testing.T) {
				t.Parallel()
				s, f := newStore(t), fake.New(key)
				is, err := CreateIssue(t.Context(), s, NewCreate("a", "T", "B"))
				if err != nil {
					t.Fatal(err)
				}
				syncAll(t, s, f)
				lose(f)
				if _, err := DoIssue(t.Context(), s, is.ID, op(is)); err != nil {
					t.Fatal(err)
				}
				r, err := Sync(t.Context(), s, Options{May: holdAll}, f)
				if err != nil {
					t.Fatal(err)
				}
				if r.Waiting != 0 {
					t.Errorf("%d waiting, want none", r.Waiting)
				}
				st, err := loadState(s, key)
				if err != nil {
					t.Fatal(err)
				}
				if got := st.seen[is.ID]["deleted"]; what == "delete" && got != "gone" {
					t.Errorf("the copy is recorded %q, want gone", got)
				}
			})
		}
	}
}

// A comment that landed before its record, the push cut, is on the forge:
// a push that holds everything records it, and counts nothing waiting.
func TestNothingWaitsForACommentThatLanded(t *testing.T) {
	t.Parallel()
	s, f := newStore(t), fake.New(key)
	is, err := CreateIssue(t.Context(), s, NewCreate("a", "T", "B"))
	if err != nil {
		t.Fatal(err)
	}
	syncAll(t, s, f)
	if _, err := DoIssue(t.Context(), s, is.ID, NewComment("a", "hello")); err != nil {
		t.Fatal(err)
	}
	f.After(func(fake.Write) error { return fake.ErrCrash })
	if _, err := Sync(t.Context(), s, Options{}, f); err == nil {
		t.Fatal("no crash")
	}
	f.After(nil)
	for range 2 {
		r, err := Push(t.Context(), s, Options{May: holdAll}, f)
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := f.Get("1"); r.Waiting != 0 || len(got.Comments) != 1 {
			t.Fatalf("%d waiting, %d comments on the forge, want none and one", r.Waiting, len(got.Comments))
		}
	}
}

// Both sides changed, git-board later, its value held; then git-board goes
// back to what both had agreed on. The forge's edit is then the only
// change, and the next run pulls it, though the forge made it before the
// held run and a run lists only what is newer than the last recorded.
func TestAHeldConflictUndoneTakesTheForges(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		label bool
		held  Options
		edit  func(*forge.Issue, int64)
		ours  func(*Issue) kernel.Op
		undo  func(*Issue) kernel.Op
		taken func(*Issue) string
	}{
		"title, nothing else": {held: Options{May: holdAll},
			edit:  func(fi *forge.Issue, at int64) { fi.Title, fi.Changed["title"] = "theirs", at },
			ours:  func(*Issue) kernel.Op { return SetTitle("a", "ours") },
			undo:  func(*Issue) kernel.Op { return SetTitle("a", "T") },
			taken: func(is *Issue) string { return is.Title }},
		"title, and a label sent": {label: true, held: Options{May: func(w Write) bool { return w.Field == "label" }},
			edit:  func(fi *forge.Issue, at int64) { fi.Title, fi.Changed["title"] = "theirs", at },
			ours:  func(*Issue) kernel.Op { return SetTitle("a", "ours") },
			undo:  func(*Issue) kernel.Op { return SetTitle("a", "T") },
			taken: func(is *Issue) string { return is.Title }},
		"comment": {held: Options{May: holdAll},
			edit: func(fi *forge.Issue, at int64) {
				w := bsync.Unwrap(fi.Comments[0].Body)
				w.Body = "theirs"
				fi.Comments[0].Body, fi.Comments[0].Edited = w.String(), at
			},
			ours:  func(is *Issue) kernel.Op { return EditText("a", is.Comments[0].ID, "ours") },
			undo:  func(is *Issue) kernel.Op { return EditText("a", is.Comments[0].ID, "hello") },
			taken: func(is *Issue) string { return is.Comments[0].Body }},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, f := newStore(t), &dated{Forge: fake.New(key)}
			is, err := CreateIssue(t.Context(), s, NewCreate("a", "T", "B"))
			if err != nil {
				t.Fatal(err)
			}
			if _, err = DoIssue(t.Context(), s, is.ID, NewComment("a", "hello")); err != nil {
				t.Fatal(err)
			}
			longAgo(t, s, f)
			f.Edit("1", func(fi *forge.Issue) { c.edit(fi, f.at) })
			do := func(ops ...kernel.Op) {
				t.Helper()
				if _, err := DoIssue(t.Context(), s, is.ID, ops...); err != nil {
					t.Fatal(err)
				}
			}
			do(c.ours(only(t, s)))
			if c.label { // it goes out, so the run writes and would be recorded
				do(ChangeLabels("a", []string{"sent"}, nil))
			}
			for range 2 {
				if r, err := Sync(t.Context(), s, c.held, f); err != nil || r.Waiting == 0 {
					t.Fatalf("report %+v, %v", r, err)
				}
			}
			do(c.undo(only(t, s)))
			syncAll(t, s, f)
			if got := c.taken(only(t, s)); got != "theirs" {
				t.Fatalf("git-board has %q, want the forge's", got)
			}
		})
	}
}

// longAgo sends the board to f, then records its last run as one of 1000
// seconds ago, and dates the forge's changes 600 seconds back: after that
// run, and long enough before the next that its journal would let it skip
// them (bsync.GoOnMargin).
func longAgo(t *testing.T, s *kernel.Board, f *dated) {
	t.Helper()
	if _, err := Push(t.Context(), s, Options{}, f); err != nil { // records no run of its own
		t.Fatal(err)
	}
	st, err := loadState(s, key)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().Unix()
	if err := st.write(t.Context(), s, key, []kernel.Op{runOp("a", now, now-1000)}); err != nil {
		t.Fatal(err)
	}
	f.at = now - 600
}

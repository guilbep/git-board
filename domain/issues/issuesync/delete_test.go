package issuesync

import (
	"reflect"
	"strings"
	"testing"

	"github.com/guilbep/git-board/kernel"
	bsync "github.com/guilbep/git-board/sync"

	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/fake"
)

// An issue pulled, then deleted here, stays deleted: the next sync pulls
// none of the forge's changes into it, and makes no new issue of it. Its
// forge copy, closed already, gets the one note and nothing else.
func TestDeletedIssueStaysDeleted(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	s, f := newStore(t), fake.New(key)
	f.Add(sample())
	pull(t, s, f)
	is := only(t, s)
	if _, err := DoIssue(t.Context(), s, is.ID, Delete(is.Author, is.BodyOp)); err != nil {
		t.Fatal(err)
	}
	f.Edit("1", func(i *forge.Issue) {
		i.Title = "T2"
		i.Comments = append(i.Comments, forge.Comment{ID: "c2", Body: "new", Author: ann(), Time: 1200})
	})
	before := refs(t, s)
	syncAll(t, s, f)
	got := only(t, s) // still one issue
	if !got.Deleted || got.Title != "T" || len(got.Comments) != 1 {
		t.Fatalf("issue = %+v", got)
	}
	if after := refs(t, s); after[issueRef(is.ID)] != before[issueRef(is.ID)] {
		t.Errorf("the deleted issue moved")
	}
	if w := f.Writes(); len(w) != 1 || w[0].Op != "create-comment" || w[0].Args[0] != DeletedNote {
		t.Errorf("forge writes = %+v, want the note alone", w)
	}
}

// An issue deleted here closes its open forge copy one time, with one
// note, and the next sync writes nothing. A pull-only forge is left as it
// is. A copy already closed gets the note alone. A copy gone is recorded,
// and not asked again.
func TestDeletedIssueClosesItsCopy(t *testing.T) {
	t.Parallel()
	open := func() forge.Issue { fi := sample(); fi.Status = "open"; return fi }
	deleted := func(t *testing.T, s *kernel.Board) {
		t.Helper()
		is := only(t, s)
		if _, err := DoIssue(t.Context(), s, is.ID, Delete(is.Author, is.BodyOp)); err != nil {
			t.Fatal(err)
		}
	}
	ops := func(w []fake.Write) (out []string) {
		for _, x := range w {
			out = append(out, x.Op+" "+strings.Join(x.Args, " "))
		}
		return out
	}
	t.Run("open", func(t *testing.T) {
		t.Parallel()
		s, f := newStore(t), fake.New(key)
		f.Add(open())
		pull(t, s, f)
		deleted(t, s)
		syncAll(t, s, f)
		if got, want := ops(f.Writes()), []string{"set-status closed", "create-comment " + DeletedNote}; !reflect.DeepEqual(got, want) {
			t.Fatalf("writes = %q, want %q", got, want)
		}
		if got, _ := f.Get("1"); got.Status != "closed" {
			t.Fatalf("status = %q", got.Status)
		}
		f.Edit("1", func(i *forge.Issue) { i.Status = "open" }) // reopened there: left open
		syncAll(t, s, f)
		if w := f.Writes(); len(w) != 2 {
			t.Fatalf("the second sync wrote: %q", ops(w[2:]))
		}
	})
	t.Run("pull-only", func(t *testing.T) {
		t.Parallel()
		s, f := newStore(t), fake.New(key)
		f.Add(open())
		pull(t, s, f)
		deleted(t, s)
		if _, err := Sync(t.Context(), s, ways(f, bsync.Pull), f); err != nil {
			t.Fatal(err)
		}
		if w := f.Writes(); len(w) != 0 {
			t.Fatalf("writes = %q", ops(w))
		}
	})
	t.Run("refused", func(t *testing.T) {
		t.Parallel()
		s, f := newStore(t), fake.New(key)
		f.Add(open())
		pull(t, s, f)
		deleted(t, s)
		tries := 0
		f.Before(func(w fake.Write) error {
			if w.Op == "set-status" {
				tries++
				return forge.ErrRefused
			}
			return nil
		})
		var warned []string
		o := Options{Warn: func(w string) { warned = append(warned, w) }}
		for range 2 {
			if _, err := Sync(t.Context(), s, o, f); err != nil {
				t.Fatal(err)
			}
		}
		if tries != 1 || len(warned) != 1 || len(f.Writes()) != 0 {
			t.Fatalf("tries %d, warnings %q, writes %q", tries, warned, ops(f.Writes()))
		}
	})
	t.Run("gone", func(t *testing.T) {
		t.Parallel()
		s, f := newStore(t), fake.New(key)
		f.Add(open())
		pull(t, s, f)
		deleted(t, s)
		f.Delete("1")
		syncAll(t, s, f)
		syncAll(t, s, f)
		if w := f.Writes(); len(w) != 0 {
			t.Fatalf("writes = %q", ops(w))
		}
		rs, err := Records(s)
		if err != nil {
			t.Fatal(err)
		}
		if got := rs[only(t, s).ID][0].Seen["deleted"]; got != "gone" {
			t.Fatalf("seen deleted = %q, want gone", got)
		}
	})
}

// A comment pulled, then deleted here, isn't pulled again, even edited on
// the forge; nor is its text pushed back.
func TestDeletedCommentStaysDeleted(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	s, f := newStore(t), fake.New(key)
	f.Add(sample())
	pull(t, s, f)
	is := only(t, s)
	if _, err := DoIssue(t.Context(), s, is.ID, Delete(is.Author, is.Comments[0].ID)); err != nil {
		t.Fatal(err)
	}
	f.Edit("1", func(i *forge.Issue) { i.Comments[0].Body = "hi, edited" })
	before := refs(t, s)
	syncAll(t, s, f)
	if got := only(t, s); len(got.Comments) != 0 || len(got.Removed) != 1 {
		t.Fatalf("comments %+v, removed %+v", got.Comments, got.Removed)
	}
	if after := refs(t, s); after[issueRef(is.ID)] != before[issueRef(is.ID)] {
		t.Errorf("the issue moved")
	}
	if w := f.Writes(); len(w) != 0 {
		t.Errorf("forge writes = %+v", w)
	}
}

// An issue and a comment made here and deleted before a push never go to
// the forge.
func TestDeletedBeforePushNeverSent(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	s, f := newStore(t), fake.New(key)
	gone, err := CreateIssue(t.Context(), s, NewCreate("a", "Secret", "token=x"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DoIssue(t.Context(), s, gone.ID, Delete("a", gone.BodyOp)); err != nil {
		t.Fatal(err)
	}
	kept, err := CreateIssue(t.Context(), s, NewCreate("a", "Kept", ""), NewComment("a", "token=y"), NewComment("a", "fine"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DoIssue(t.Context(), s, kept.ID, Delete("a", kept.Comments[0].ID)); err != nil {
		t.Fatal(err)
	}
	syncAll(t, s, f)
	all := f.All()
	if len(all) != 1 || all[0].Title != "Kept" {
		t.Fatalf("forge issues = %+v", all)
	}
	var bodies []string
	for _, c := range all[0].Comments {
		bodies = append(bodies, bsync.Unwrap(c.Body).Body)
	}
	if !reflect.DeepEqual(bodies, []string{"fine"}) {
		t.Errorf("forge comments = %q", bodies)
	}
}

func issueRef(id string) string { return "refs/board/issue/" + id }

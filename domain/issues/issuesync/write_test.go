package issuesync

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/fake"
	"github.com/guilbep/git-board/kernel"
	bsync "github.com/guilbep/git-board/sync"
)

// said is a write in one line: what, its field, old -> new.
func said(w Write) string {
	return strings.Join(strings.Fields(w.What+" "+w.Field+" "+w.Old+" -> "+w.New), " ")
}

// ops are the forge's writes from the nth on, by name.
func opsFrom(f *fake.Forge, n int) (out []string) {
	for _, w := range f.Writes()[n:] {
		out = append(out, w.Op)
	}
	return out
}

// Each kind of write a push makes: held by May, it isn't sent, and nothing
// of it is recorded, neither as sent nor as refused; the next run sends it,
// one time, and tells it; the run after that writes nothing.
func TestAHeldWriteWaitsForTheNextRun(t *testing.T) {
	t.Parallel()
	reply := func(m map[string]string) string { return m["reply-to"] }
	do := func(t *testing.T, s *kernel.Board, ops ...kernel.Op) *Issue {
		t.Helper()
		is, err := DoIssue(t.Context(), s, only(t, s).ID, ops...)
		if err != nil {
			t.Fatal(err)
		}
		return is
	}
	comment := func(t *testing.T, s *kernel.Board) { do(t, s, NewComment("a", "hello")) }
	labels := func(add, remove []string) func(*testing.T, *kernel.Board, *fake.Forge) {
		return func(t *testing.T, s *kernel.Board, _ *fake.Forge) { do(t, s, ChangeLabels("a", add, remove)) }
	}
	edit := func(change func(*forge.Issue)) func(*testing.T, *kernel.Board, *fake.Forge) {
		return func(_ *testing.T, _ *kernel.Board, f *fake.Forge) { f.Edit("1", change) }
	}
	for _, c := range []struct {
		name    string
		unsent  bool                                         // no first sync: the issue isn't on the forge
		opt     Options                                      // besides May and Wrote
		backup  bool                                         // the forge's way is push
		before  func(*testing.T, *kernel.Board)              // before the first sync
		act     func(*testing.T, *kernel.Board, *fake.Forge) // what makes the write
		waiting int                                          // how many the held run counts, 1 for 0
		ops     []string                                     // the forge's writes, once let through
		says    []string                                     // what Wrote hears of them
	}{
		{name: "create issue", unsent: true, ops: []string{"create-issue"}, says: []string{"create -> B"}},
		{name: "title", act: func(t *testing.T, s *kernel.Board, _ *fake.Forge) { do(t, s, SetTitle("a", "T2")) },
			ops: []string{"set-title"}, says: []string{"change title T -> T2"}},
		{name: "body", act: func(t *testing.T, s *kernel.Board, _ *fake.Forge) { do(t, s, EditText("a", only(t, s).BodyOp, "B2")) },
			ops: []string{"set-body"}, says: []string{"change body B -> B2"}},
		{name: "body and its version's note", opt: published(),
			act: func(t *testing.T, s *kernel.Board, _ *fake.Forge) { do(t, s, EditText("a", only(t, s).BodyOp, "B2")) },
			ops: []string{"set-body", "create-comment"}, says: []string{"change body B -> B2", "note -> " + noted}},
		{name: "status", act: func(t *testing.T, s *kernel.Board, _ *fake.Forge) { do(t, s, SetStatus("a", Closed)) },
			ops: []string{"set-status"}, says: []string{"change status open -> closed"}},
		{name: "labels", before: func(t *testing.T, s *kernel.Board) { do(t, s, ChangeLabels("a", []string{"old"}, nil)) },
			act: labels([]string{"new"}, []string{"old"}), waiting: 2,
			ops: []string{"change-labels"}, says: []string{"change label -> new", "change label old ->"}},
		{name: "assignee added", act: labels([]string{"assignee:bob"}, nil),
			ops: []string{"set-assignees"}, says: []string{"change assignee -> bob"}},
		{name: "assignee removed", before: func(t *testing.T, s *kernel.Board) { do(t, s, ChangeLabels("a", []string{"assignee:bob"}, nil)) },
			act: labels(nil, []string{"assignee:bob"}),
			ops: []string{"set-assignees"}, says: []string{"change assignee bob ->"}},
		{name: "comment", act: func(t *testing.T, s *kernel.Board, _ *fake.Forge) { comment(t, s) },
			ops: []string{"create-comment"}, says: []string{"comment -> hello"}},
		{name: "comment edit", before: comment,
			act: func(t *testing.T, s *kernel.Board, _ *fake.Forge) {
				do(t, s, EditText("a", only(t, s).Comments[0].ID, "hello 2"))
			},
			ops: []string{"edit-comment"}, says: []string{"edit hello -> hello 2"}},
		{name: "comment marker", opt: Options{Carry: Carry}, before: comment,
			act: func(t *testing.T, s *kernel.Board, _ *fake.Forge) {
				do(t, s, SetMeta("a", only(t, s).Comments[0].ID, map[string]string{"thread:resolved": "yes"}))
			},
			ops: []string{"edit-comment"}, says: []string{"edit hello -> hello"}},
		{name: "review reply", opt: Options{ReplyTo: reply}, before: comment,
			act: func(t *testing.T, s *kernel.Board, _ *fake.Forge) {
				do(t, s, NewCommentMeta("a", "answer", map[string]string{"reply-to": only(t, s).Comments[0].ID}))
			},
			ops: []string{"reply"}, says: []string{"comment -> answer"}},
		{name: "close a deleted issue", act: func(t *testing.T, s *kernel.Board, _ *fake.Forge) { do(t, s, Delete("a", only(t, s).BodyOp)) },
			ops: []string{"set-status", "create-comment"}, says: []string{"close -> " + DeletedNote}},
		{name: "put back: title", backup: true, act: edit(func(fi *forge.Issue) { fi.Title = "theirs" }),
			ops: []string{"set-title"}, says: []string{"change title theirs -> T"}},
		{name: "put back: body", backup: true, act: edit(func(fi *forge.Issue) { fi.Body = "theirs" }),
			ops: []string{"set-body"}, says: []string{"change body theirs -> B"}},
		{name: "put back: status", backup: true, act: edit(func(fi *forge.Issue) { fi.Status = "closed" }),
			ops: []string{"set-status"}, says: []string{"change status closed -> open"}},
		{name: "put back: label", backup: true, act: edit(func(fi *forge.Issue) { fi.Labels = []string{"stray"} }),
			ops: []string{"change-labels"}, says: []string{"change label stray ->"}},
		{name: "put back: assignee", backup: true, act: edit(func(fi *forge.Issue) { fi.Assignees = []forge.Account{{ID: "8", Login: "bob"}} }),
			ops: []string{"set-assignees"}, says: []string{"change assignee bob ->"}},
		{name: "put back: comment", backup: true, before: comment, act: edit(func(fi *forge.Issue) { fi.Comments[0].Body = "theirs" }),
			ops: []string{"edit-comment"}, says: []string{"edit theirs -> hello"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s, f := newStore(t), fake.New(key)
			opt := c.opt
			if c.backup {
				opt.Ways = map[string]bsync.Way{key: bsync.Push}
			}
			run := func(opt Options) Report {
				t.Helper()
				r, err := Sync(t.Context(), s, opt, f)
				if err != nil {
					t.Fatal(err)
				}
				return r
			}
			if _, err := CreatePerson(t.Context(), s, NewPerson("", "Bob", ""), AddAccount("", Account{Server: "example.com", ID: "8", Login: "bob"})); err != nil {
				t.Fatal(err)
			}
			if _, err := CreateIssue(t.Context(), s, NewCreate("a", "T", "B")); err != nil {
				t.Fatal(err)
			}
			if c.before != nil {
				c.before(t, s)
			}
			if !c.unsent {
				run(opt)
			}
			if c.act != nil {
				c.act(t, s, f)
			}
			was, sent := refs(t, s), len(f.Writes())

			held := opt
			var asked []string
			held.May = func(w Write) bool { asked = append(asked, said(w)); return false }
			held.Wrote = func(w Write) { t.Errorf("the held run wrote %s", said(w)) }
			held.Warn = func(m string) { t.Errorf("the held run warned: %s", m) }
			for range 2 { // held two times running, it still waits
				r := run(held)
				if want := max(c.waiting, 1); r.Waiting != want || r.Pushed+r.Posted+r.Restored != 0 {
					t.Fatalf("the held run's report = %+v, want %d waiting", r, want)
				}
			}
			if got := opsFrom(f, sent); len(got) != 0 {
				t.Fatalf("the held run sent %q", got)
			}
			if now := refs(t, s); !maps.Equal(now, was) {
				t.Fatalf("the held run recorded something: %v, was %v", now, was)
			}
			for _, w := range c.says {
				if !slices.Contains(asked, w) && !strings.HasPrefix(w, WriteNote) { // the note goes with the body
					t.Errorf("May was asked %q, not %q", asked, w)
				}
			}

			let := opt
			var told []string
			let.May = func(Write) bool { return true }
			let.Wrote = func(w Write) { told = append(told, said(w)) }
			if r := run(let); r.Waiting != 0 || r.Pushed+r.Posted+r.Restored != 1 {
				t.Errorf("the next run's report = %+v, want one issue written", r)
			}
			if got := opsFrom(f, sent); !slices.Equal(got, c.ops) {
				t.Fatalf("the next run sent %q, want %q", got, c.ops)
			}
			if !slices.Equal(told, c.says) {
				t.Errorf("Wrote heard %q, want %q", told, c.says)
			}
			if r := run(opt); len(opsFrom(f, sent)) != len(c.ops) || r.Pushed+r.Posted+r.Restored != 0 {
				t.Fatalf("the run after sent it again: %q", opsFrom(f, sent)[len(c.ops):])
			}
		})
	}
}

// A backup's own edit is seen in its listing alone. When it waits and the
// issue's other writes go out, those are recorded, and the run isn't: the
// next one lists the edit again.
func TestAHeldPutBackIsListedAgain(t *testing.T) {
	t.Parallel()
	for name, waits := range map[string]func(Write) bool{
		"title":    func(w Write) bool { return w.Field == "title" },
		"label":    func(w Write) bool { return w.Field == "label" },
		"assignee": func(w Write) bool { return w.Field == "assignee" },
		"comment":  func(w Write) bool { return w.What == WriteEdit },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, f := newStore(t), fake.New(key)
			is, err := CreateIssue(t.Context(), s, NewCreate("a", "T", "B"))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := DoIssue(t.Context(), s, is.ID, NewComment("a", "hello")); err != nil {
				t.Fatal(err)
			}
			opt := ways(f, bsync.Push)
			runs := func() (n int) {
				for _, e := range stateLog(t, s, key) {
					if e.Kind == "run" {
						n++
					}
				}
				return n
			}
			sync := func(opt Options) Report {
				t.Helper()
				r, err := Sync(t.Context(), s, opt, f)
				if err != nil {
					t.Fatal(err)
				}
				return r
			}
			sync(opt)
			was, before := runs(), len(f.Writes())
			f.Edit("1", func(fi *forge.Issue) {
				fi.Title, fi.Status, fi.Labels, fi.Assignees = "theirs", "closed", []string{"stray"}, []forge.Account{{ID: "8", Login: "bob"}}
				fi.Comments[0].Body = "theirs"
			})
			held := opt
			held.May = func(w Write) bool { return !waits(w) }
			if r := sync(held); r.Waiting != 1 || r.Restored != 0 || r.Pushed != 1 {
				t.Fatalf("report %+v: want one waiting, and the issue not said put back", r)
			}
			if n := len(opsFrom(f, before)); n != 4 {
				t.Fatalf("the held run made %d writes, want 4 of 5", n)
			}
			if n := runs(); n != was {
				t.Fatalf("%d runs recorded, want %d: the next one would list past the edit", n, was)
			}
			sync(opt)
			sync(opt)
			if n := len(opsFrom(f, before)); n != 5 || runs() != was+1 {
				t.Fatalf("%d writes in all, want 5; %d runs recorded, want %d", n, runs(), was+1)
			}
			got, _ := f.Get("1")
			if got.Title != "T" || got.Status != "open" || len(got.Labels)+len(got.Assignees) != 0 || strings.Contains(got.Comments[0].Body, "theirs") {
				t.Fatalf("the backup is left at %+v", got)
			}
		})
	}
}

// Both sides changed, git-board later: held, the run is recorded all the
// same, and git-board's value still goes out, with no listing to show it.
func TestAHeldConflictStillGoesOut(t *testing.T) {
	t.Parallel()
	s, f := newStore(t), fake.New(key)
	is, err := CreateIssue(t.Context(), s, NewCreate("a", "T", "B"))
	if err != nil {
		t.Fatal(err)
	}
	syncAll(t, s, f)
	f.Edit("1", func(fi *forge.Issue) {
		fi.Title, fi.Labels = "theirs", []string{"pulled"}
		fi.Changed["title"] = 1000 // long before ours
	})
	if _, err := DoIssue(t.Context(), s, is.ID, SetTitle("a", "ours")); err != nil {
		t.Fatal(err)
	}
	r, err := Sync(t.Context(), s, Options{May: func(Write) bool { return false }}, f)
	if err != nil {
		t.Fatal(err)
	}
	if got := only(t, s); got.Title != "ours" || !slices.Equal(got.Labels, []string{"pulled"}) || r.Waiting != 1 {
		t.Fatalf("board = %q %q, report %+v", got.Title, got.Labels, r)
	}
	if _, err := Push(t.Context(), s, Options{}, f); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.Get("1"); got.Title != "ours" {
		t.Fatalf("the forge has %q, want ours", got.Title)
	}
}

// Some of an issue's writes held: the others go, each on its own, and what
// waits goes next.
func TestSomeWritesHeld(t *testing.T) {
	t.Parallel()
	s, f := newStore(t), fake.New(key)
	for id, login := range map[string]string{"8": "bob", "9": "cy"} {
		if _, err := CreatePerson(t.Context(), s, NewPerson("", login, ""), AddAccount("", Account{Server: "example.com", ID: id, Login: login})); err != nil {
			t.Fatal(err)
		}
	}
	is, err := CreateIssue(t.Context(), s, NewCreate("a", "T", "B"))
	if err != nil {
		t.Fatal(err)
	}
	syncAll(t, s, f)
	if is, err = DoIssue(t.Context(), s, is.ID, SetTitle("a", "T2"), ChangeLabels("a", []string{"shown", "newer", "assignee:bob", "assignee:cy"}, nil),
		NewComment("a", "root")); err != nil {
		t.Fatal(err)
	}
	if _, err = DoIssue(t.Context(), s, is.ID, NewCommentMeta("a", "answer", map[string]string{"reply-to": is.Comments[0].ID})); err != nil {
		t.Fatal(err)
	}
	opt := Options{ReplyTo: func(m map[string]string) string { return m["reply-to"] },
		May: func(w Write) bool { return !slices.Contains([]string{"newer", "cy", "root"}, w.New) }}
	r, err := Sync(t.Context(), s, opt, f)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := f.Get("1")
	if got.Title != "T2" || !slices.Equal(got.Labels, []string{"shown"}) || len(got.Assignees) != 1 || got.Assignees[0].ID != "8" {
		t.Fatalf("the forge has %q %q %+v", got.Title, got.Labels, got.Assignees)
	}
	// the reply was let through, and waits with the comment it answers
	if len(got.Comments) != 0 || r.Waiting != 4 {
		t.Fatalf("%d comments posted, report %+v: want none, 4 waiting", len(got.Comments), r)
	}
	n := len(f.Writes())
	opt.May = nil
	for range 2 {
		if _, err := Sync(t.Context(), s, opt, f); err != nil {
			t.Fatal(err)
		}
	}
	if ops, want := opsFrom(f, n), []string{"create-comment", "reply", "change-labels", "set-assignees"}; !slices.Equal(ops, want) {
		t.Fatalf("the next runs sent %q, want %q", ops, want)
	}
}

// A creation held takes no part in the count consent is asked for, and
// what isn't sent anyway, refused or private, is not asked about.
func TestMayIsAskedLast(t *testing.T) {
	t.Parallel()
	s, f, from := newStore(t), fake.New(key), fake.New("example.com/private")
	from.Add(forge.Issue{Author: ann(), Title: "private"})
	f.SetVisibility(forge.Public)
	for _, title := range []string{"one", "two", "refused"} {
		if _, err := CreateIssue(t.Context(), s, NewCreate("a", title, "")); err != nil {
			t.Fatal(err)
		}
	}
	f.Before(func(w fake.Write) error {
		if w.Op == "create-issue" && w.Args[0] == "refused" {
			return forge.ErrRefused
		}
		return nil
	})
	if _, err := Sync(t.Context(), s, Options{May: func(w Write) bool { return w.Title == "refused" }}, from, f); err != nil {
		t.Fatal(err)
	}
	asked, n := map[string]bool{}, 0
	r, err := Sync(t.Context(), s, Options{
		May:    func(w Write) bool { asked[w.Forge+" "+w.Title] = true; return w.Title != "two" },
		Create: func(_ string, k int, _ bool) bool { n += k; return true },
	}, f)
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]bool{key + " one": true, key + " two": true}; !maps.Equal(asked, want) || n != 1 || r.Posted != 1 || r.Waiting != 1 {
		t.Fatalf("asked %v, consent for %d, report %+v", asked, n, r)
	}
}

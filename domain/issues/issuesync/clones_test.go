package issuesync

import (
	"context"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/domain/people"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/fake"
	"github.com/guilbep/git-board/kernel"
	bsync "github.com/guilbep/git-board/sync"
)

// clones are two clones of one board, a and b, each the other's remote,
// that sync with the same forge. They run in a synctest bubble: each step
// is a minute after the one before, so what a listing leaves out is what a
// real one would.
type clones struct {
	t    *testing.T
	a, b *kernel.Board
	f    *counted
	opt  Options
	more []forge.Forge // the run's other forges
}

// remote is the name each clone has for the other.
const remote = "other"

// inClones runs do on two clones that hold one issue, "T", in sync with the
// forge.
func inClones(t *testing.T, do func(c *clones)) {
	t.Helper()
	t.Parallel()
	t.Context().Done() // made here: one that the bubble made couldn't be closed out of it
	synctest.Test(t, func(t *testing.T) { do(newClones(t)) })
}

func newClones(t *testing.T, more ...forge.Forge) *clones {
	da, db := newRepo(t), newRepo(t)
	for _, d := range [][2]string{{da, db}, {db, da}} {
		if out, err := exec.Command("git", "-C", d[0], "remote", "add", remote, d[1]).CombinedOutput(); err != nil {
			t.Fatalf("git remote add: %v\n%s", err, out)
		}
	}
	c := &clones{t: t, a: open(t, da), b: open(t, db), f: &counted{dated: &dated{Forge: fake.New(key)}}, more: more}
	c.create(c.a, "T")
	c.sync(c.a)
	c.exchange()
	c.sync(c.a)
	c.sync(c.b)
	return c
}

func (c *clones) later() { c.pass(time.Minute) }

// pass lets d pass. The git processes that the stores keep for the next read
// end first: waiting for one holds the bubble's time still.
func (c *clones) pass(d time.Duration) {
	c.a.Store().Close()
	c.b.Store().Close()
	time.Sleep(d)
}

func (c *clones) create(s *kernel.Board, title string) string {
	c.t.Helper()
	c.later()
	is, err := CreateIssue(c.t.Context(), s, NewCreate("a", title, "B"))
	if err != nil {
		c.t.Fatal(err)
	}
	return is.ID
}

// sync is a whole run on s.
func (c *clones) sync(s *kernel.Board) Report {
	c.t.Helper()
	c.later()
	r, err := Sync(c.t.Context(), s, c.opt, append([]forge.Forge{clock{c.f}}, c.more...)...)
	if err != nil {
		c.t.Fatal(err)
	}
	return r
}

// clock is counted without dated's own times: the bubble's are right.
type clock struct{ *counted }

func (c clock) Issues(ctx context.Context, since int64) ([]forge.Issue, error) {
	list, err := c.Forge.Issues(ctx, since)
	c.listed += len(list)
	return list, err
}

func (c *clones) do(s *kernel.Board, id string, ops ...kernel.Op) {
	c.t.Helper()
	if _, err := DoIssue(c.t.Context(), s, id, ops...); err != nil {
		c.t.Fatal(err)
	}
}

// title sets the issue's title on s.
func (c *clones) title(s *kernel.Board, id, v string) {
	c.t.Helper()
	c.later()
	c.do(s, id, SetTitle("a", v))
}

// edit is an edit made on the forge.
func (c *clones) edit(number string, change func(*forge.Issue)) {
	c.t.Helper()
	c.later()
	if !c.f.Edit(number, change) {
		c.t.Fatalf("no issue #%s on the forge", number)
	}
}

func retitle(v string) func(*forge.Issue) { return func(fi *forge.Issue) { fi.Title = v } }

// take merges the other clone's board into s, as git board fetch does.
func (c *clones) take(s *kernel.Board) {
	c.t.Helper()
	kinds := []string{issues.Kind.Name(), people.Kind.Name(), bsync.Kind.Name()}
	r := s.Store().Caps().Remote
	if _, err := r.Fetch(c.t.Context(), remote, kinds...); err != nil {
		c.t.Fatal(err)
	}
	if _, err := r.Merge(c.t.Context(), remote, kinds...); err != nil {
		c.t.Fatal(err)
	}
}

// exchange leaves both clones with the same board.
func (c *clones) exchange() {
	c.t.Helper()
	c.later()
	c.take(c.a)
	c.take(c.b)
	c.take(c.a)
}

// settled checks that each clone, and the forge, have the title want, once
// each clone synced, and that a sync after that is quiet: it reads no issue
// and writes nothing.
func (c *clones) settled(id, number, want string) {
	c.t.Helper()
	for _, s := range []*kernel.Board{c.a, c.b} {
		c.sync(s)
		c.exchange()
	}
	for name, s := range map[string]*kernel.Board{"a": c.a, "b": c.b} {
		if is, err := LoadIssue(s, id); err != nil || is.Title != want {
			c.t.Errorf("clone %s has %q (%v), want %q", name, is.Title, err, want)
		}
	}
	if fi, _ := c.f.Get(number); fi.Title != want {
		c.t.Errorf("the forge has %q, want %q", fi.Title, want)
	}
	c.sync(c.a)
	c.exchange()
	c.sync(c.b)
	writes, records := len(c.f.Writes()), len(stateLog(c.t, c.b, key))
	c.f.alone, c.f.listed = 0, 0
	c.sync(c.b)
	c.f.reads(c.t, "a quiet sync", 0, 0)
	if len(c.f.Writes()) != writes || len(stateLog(c.t, c.b, key)) != records {
		c.t.Error("a quiet sync wrote")
	}
}

// once checks that no title went to the forge twice.
func (c *clones) once() {
	c.t.Helper()
	var sent []string
	for _, w := range c.f.Writes() {
		if w.Op == "set-title" {
			if slices.Contains(sent, w.Args[0]) {
				c.t.Errorf("the title %q was sent twice", w.Args[0])
			}
			sent = append(sent, w.Args[0])
		}
	}
}

// Two clones sync before they exchange the board: b sends "y", the forge's
// users make it "x2", and a takes that. The merged records hold b's last
// seen, older, as b's log is the longer one, and a's last run, newer: a
// listing from there leaves the forge's edit out, for good (#260).
func TestTwoClonesMissNoForgeEdit(t *testing.T) {
	inClones(t, func(c *clones) {
		id := only(t, c.a).ID
		for _, l := range []string{"l1", "l2", "l3"} {
			c.later()
			c.do(c.b, id, ChangeLabels("a", []string{l}, nil))
			c.sync(c.b)
		}
		c.title(c.b, id, "y")
		c.sync(c.b)
		c.edit("1", retitle("x2"))
		c.sync(c.a)
		c.exchange()
		c.settled(id, "1", "x2")
		c.once()
	})
}

// Once a sync saw what two clones wrote apart, all is as if they never had:
// the next sync, on either, lists nothing again, and a change made here goes
// out, by a clone whose clock is slow too.
func TestTwoClonesOnceSettled(t *testing.T) {
	inClones(t, func(c *clones) {
		id := only(t, c.a).ID
		c.create(c.a, "a's")
		c.sync(c.a)
		c.create(c.b, "b's")
		c.sync(c.b)
		c.exchange()
		c.sync(c.a) // nothing to write but that it saw both
		c.exchange()
		c.f.alone, c.f.listed = 0, 0
		c.sync(c.b)
		c.f.reads(t, "the other clone, after the sync that saw both", 0, 0)

		label := func(slow int64) {
			c.later()
			op := ChangeLabels("a", []string{"bug"}, nil)
			op.Time -= slow
			c.do(c.a, id, op)
			c.sync(c.a)
		}
		label(0)
		c.edit("1", func(fi *forge.Issue) { fi.Labels = nil })
		c.sync(c.a)
		label(3600)
		if fi, _ := c.f.Get("1"); !slices.Contains(fi.Labels, "bug") || !slices.Contains(must(LoadIssue(c.a, id)).Labels, "bug") {
			t.Errorf("the label added again did not go out: %v on the forge", fi.Labels)
		}
	})
}

// The two logs are ordered apart: the issue's puts b's changes last, and the
// records' put a's last. The forge then looks unchanged, and b's changes new:
// sent again, they would undo what the forge's users did after them.
func TestTwoClonesSendNothingAgain(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	inClones(t, func(c *clones) {
		id := only(t, c.a).ID
		for _, v := range []string{"1", "2", "3"} { // a's records grow
			c.create(c.a, v)
			c.sync(c.a)
		}
		for _, v := range []string{"w1", "w2", "y"} { // b's log of the issue does
			c.title(c.b, id, v)
		}
		c.do(c.b, id, ChangeLabels("a", []string{"gone"}, nil))
		c.sync(c.b)
		c.edit("1", func(fi *forge.Issue) { fi.Title, fi.Labels = "x2", []string{"new"} })
		c.sync(c.a)
		c.exchange()
		c.settled(id, "1", "x2")
		c.once()
		if fi, _ := c.f.Get("1"); !slices.Equal(fi.Labels, []string{"new"}) {
			t.Errorf("the label removed on the forge is back: %v", fi.Labels)
		}
	})
}

// The clone that takes the other's records had a quiet sync last: its own
// journal must not say that the edit was seen.
func TestTwoClonesAfterAQuietSync(t *testing.T) {
	inClones(t, func(c *clones) {
		id := only(t, c.a).ID
		c.title(c.b, id, "y")
		c.sync(c.b)
		c.edit("1", retitle("T")) // back to what a has: nothing for a to write
		c.sync(c.a)
		c.exchange()
		c.sync(c.a) // a alone: b's own records would show it to b
		if got := only(t, c.a).Title; got != "T" {
			t.Errorf("clone a has %q, want the forge's", got)
		}
		c.settled(id, "1", "T")
	})
}

// The other clone's records come in while a run is on: what the run writes
// after that, from what it read before, must not hide a later
// edit, nor go out a second time.
func TestTwoClonesAFetchMidRun(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	inClones(t, func(c *clones) {
		id := only(t, c.a).ID
		c.create(c.a, "another")
		c.sync(c.a)
		c.exchange()
		c.edit("1", retitle("x1"))
		c.later()
		mid := &onComplete{clock: clock{c.f}, do: func() {
			c.edit("1", retitle("x2"))
			c.sync(c.b)
			c.later()
			c.take(c.a)
		}}
		if _, err := Sync(t.Context(), c.a, Options{Readers: 1}, mid); err != nil {
			t.Fatal(err)
		}
		c.exchange()
		c.settled(id, "1", "x2")

		c.do(c.a, id, NewComment("a", "a word"))
		c.exchange()
		c.later()
		mid = &onComplete{clock: clock{c.f}, do: func() {
			c.sync(c.b)
			c.later()
			c.take(c.a)
		}}
		if _, err := Sync(t.Context(), c.a, Options{Readers: 1}, mid); err != nil {
			t.Fatal(err)
		}
		c.exchange()
		c.settled(id, "1", "x2")
		// and an issue that the other clone made meanwhile is made once
		c.create(c.a, "new")
		c.exchange()
		c.later()
		opt := Options{Create: func(string, int, bool) bool {
			c.sync(c.b)
			c.later()
			c.take(c.a)
			return true
		}}
		if _, err := Sync(t.Context(), c.a, opt, clock{c.f}); err != nil {
			t.Fatal(err)
		}
		if got := c.f.All(); len(got) != 3 {
			t.Errorf("the forge has %d issues, want 3", len(got))
		}
		if fi, _ := c.f.Get("1"); len(fi.Comments) != 1 {
			t.Errorf("the forge has %d copies of the comment, want one", len(fi.Comments))
		}
		// nor is a comment that each clone pulled under an id of its own
		// posted by both on a second forge
		second := fake.New(other)
		c.more = []forge.Forge{second}
		c.sync(c.a)
		c.exchange()
		c.sync(c.b)
		c.exchange()
		c.more = nil
		c.edit("1", func(fi *forge.Issue) {
			fi.Comments = append(fi.Comments, forge.Comment{ID: "90", Author: forge.Account{ID: "9", Login: "bob"}, Body: "hi"})
		})
		c.do(c.b, id, ChangeLabels("a", []string{"l"}, nil)) // else the two pulls are one pack, and one id
		c.sync(c.a)
		c.sync(c.b)
		c.more = []forge.Forge{second}
		c.opt.May = func(Write) bool {
			if c.opt.May != nil {
				c.opt.May = nil
				c.sync(c.b)
				c.later()
				c.take(c.a)
			}
			return true
		}
		c.sync(c.a)
		if fi, _ := second.Get("1"); c.opt.May != nil || len(fi.Comments) != 2 {
			t.Errorf("the second forge has %d comments, want 2", len(fi.Comments))
		}
	})
}

// onComplete is a forge that calls do once, after an issue is read whole or
// alone, and before the run has it.
type onComplete struct {
	clock
	do func()
}

func (o *onComplete) Complete(ctx context.Context, fi forge.Issue) (forge.Issue, error) {
	got, err := o.clock.Complete(ctx, fi)
	if do := o.do; do != nil {
		o.do = nil
		do()
	}
	return got, err
}

// Two clones each bring a comment of one forge to the second before they
// exchange the board: it is there once (#261). Words alone never pair two
// comments: an edit of one would change the other.
func TestTwoClonesWriteACommentOnce(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	inClones(t, func(c *clones) {
		id := only(t, c.a).ID
		second := fake.New(other)
		c.more = []forge.Forge{second}
		c.sync(c.a)
		c.exchange()
		var warned []string
		c.opt.Warn = func(msg string) {
			if strings.Contains(msg, "twice") {
				warned = append(warned, msg)
			}
		}
		words := func(fi forge.Issue, _ bool) []string {
			return texts(fi.Comments, func(fc forge.Comment) string { return bsync.Unwrap(fc.Body).Body })
		}
		// says has both clones sync on one board, and reads the three places
		says := func(when string, there []string, want ...string) {
			t.Helper()
			for _, s := range []*kernel.Board{c.a, c.b, c.a} {
				c.exchange()
				c.sync(s)
			}
			c.exchange()
			is := must(LoadIssue(c.a, id))
			here := texts(is.Comments, func(k Comment) string { return k.Body })
			fi, _ := second.Get("1")
			for _, fc := range fi.Comments { // each copy has the words of the comment that its marker names
				w := bsync.Unwrap(fc.Body)
				i := slices.IndexFunc(is.Comments, func(k Comment) bool { return k.ID == is.commentID(w.ID) })
				if there == nil && (i < 0 || is.Comments[i].Body != w.Body) {
					t.Errorf("%s: the second forge's copy %q is another comment's words: %+v", when, w.Body, is.Comments)
				}
			}
			if there == nil {
				there = want
			}
			if one, two := words(c.f.Get("1")), words(second.Get("1")); !slices.Equal(here, want) || !slices.Equal(one, want) || !slices.Equal(two, there) {
				t.Errorf("%s: here %q, on the forge %q, want %q; on the second %q, want %q", when, here, one, want, two, there)
			}
		}
		post := func(comment string, by forge.Account, body string) {
			c.edit("1", func(fi *forge.Issue) {
				fi.Comments = append(fi.Comments, forge.Comment{ID: comment, Author: by, Body: body})
			})
		}
		edit := func(comment, body string) {
			c.edit("1", func(fi *forge.Issue) {
				fi.Comments[slices.IndexFunc(fi.Comments, func(fc forge.Comment) bool { return fc.ID == comment })].Body = body
			})
		}
		bob, own := forge.Account{ID: "9", Login: "bob"}, forge.Account{ID: "1", Login: "board"}

		// grow makes a clone's records the longer log, so the last once merged
		grow := func(s *kernel.Board) {
			for range 2 {
				c.create(s, "more")
				c.sync(s)
			}
		}

		// a's copy comes first in the issue's log, and b's in the records:
		// they are one comment under either id
		for _, l := range []string{"l1", "l2", "l3"} {
			c.do(c.b, id, ChangeLabels("a", []string{l}, nil))
		}
		grow(c.a)
		post("76", bob, "hi")
		c.sync(c.a)
		c.sync(c.b)
		says("brought by both", nil, "hi")
		if slices.ContainsFunc(second.Writes(), func(w fake.Write) bool { return w.Op == "edit-comment" }) {
			t.Error("a copy was written over, with the text it had")
		}

		// edited between the two syncs, and its first words written again
		grow(c.b)
		post("77", bob, "+1")
		c.sync(c.a)
		edit("77", "e5")
		post("78", bob, "+1")
		c.sync(c.b)
		says("written again", nil, "+1", "e5", "hi")
		edit("77", "e6")
		says("the first edited", nil, "+1", "e6", "hi")

		// the same word here and on the forge's page, by one account
		grow(c.a)
		c.later()
		c.do(c.a, id, NewComment(personOfAccount(t, c.a, "1").ID, "done"))
		c.sync(c.a)
		post("79", own, "done")
		c.sync(c.b)
		edit("79", "undone")
		says("the page's edited", nil, "+1", "done", "e6", "hi", "undone")

		// what b does of a's copy before a's records come, which may be never
		there := func(when, from, want string) {
			t.Helper()
			c.sync(c.b)
			fi, _ := second.Get("1")
			is := must(LoadIssue(c.b, id))
			i := slices.IndexFunc(is.Comments, func(k Comment) bool { return k.Origin != nil && k.Origin.Event == "comment:"+from })
			one, _ := c.f.Get("1")
			j := slices.IndexFunc(one.Comments, func(fc forge.Comment) bool { return fc.ID == from })
			if got := []string{is.Comments[i].Body, one.Comments[j].Body, bsync.Unwrap(fi.Comments[len(fi.Comments)-1].Body).Body}; !slices.Equal(got, []string{want, want, want}) {
				t.Errorf("%s: clone b, the forge and the second have %q, want %q", when, got, want)
			}
		}
		rewrite := func(change func(w *bsync.Wrapped)) { // the last copy's text
			c.later()
			second.Edit("1", func(fi *forge.Issue) {
				fc := &fi.Comments[len(fi.Comments)-1]
				w := bsync.Unwrap(fc.Body)
				change(&w)
				fc.Body = w.String()
			})
		}
		c.do(c.b, id, ChangeLabels("a", []string{"l5"}, nil)) // else the two pulls are one pack, and one id
		post("81", bob, "f1")
		c.more = nil
		c.sync(c.b)
		c.more = []forge.Forge{second}
		c.sync(c.a)
		edit("81", "f2")
		there("a later text here", "81", "f2")
		rewrite(func(w *bsync.Wrapped) { w.Body = "f3" })
		there("edited there", "81", "f3")
		says("both", nil, "+1", "done", "e6", "f3", "hi", "undone")
		post("82", bob, "g1")
		c.sync(c.a)
		rewrite(func(w *bsync.Wrapped) { w.Body = "g2" })
		there("edited there before b saw it", "82", "g2")
		edit("82", "g3")
		there("then edited on the first", "82", "g3")
		says("both again", nil, "+1", "done", "e6", "f3", "g3", "hi", "undone")

		// a posts words that bob changed meanwhile, and an older git-board
		// takes the key out: no edit, and bob's words stay
		post("83", bob, "h1")
		c.later()
		mid := &onComplete{clock: clock{c.f}, do: func() { edit("83", "h2"); c.later() }}
		if _, err := Sync(t.Context(), c.a, c.opt, mid, second); err != nil {
			t.Fatal(err)
		}
		c.sync(c.b)
		rewrite(func(w *bsync.Wrapped) { w.Mark("") })
		c.sync(c.b)
		says("the key taken out of an older text", nil, "+1", "done", "e6", "f3", "g3", "h2", "hi", "undone")

		// a copy that an older git-board wrote says not of what: written
		// twice, one is kept in step, the other left, and the sync says so
		c.do(c.b, id, ChangeLabels("a", []string{"l4"}, nil)) // else the two pulls are one pack, and one id
		post("80", bob, "old")
		c.sync(c.a)
		second.Edit("1", func(fi *forge.Issue) {
			fc := &fi.Comments[len(fi.Comments)-1]
			w := bsync.Unwrap(fc.Body)
			w.Mark("")
			fc.Body = w.String()
		})
		c.sync(c.a)
		if is := must(LoadIssue(c.a, id)); is.Comments[len(is.Comments)-1].Edited != 0 {
			t.Error("the key taken out counts as an edit")
		}
		c.sync(c.b)
		if len(warned) > 0 {
			t.Errorf("warned before there was a second copy: %q", warned)
		}
		edit("80", "new")
		says("an old copy", []string{"+1", "done", "e6", "f3", "g3", "h2", "hi", "new", "old", "undone"}, "+1", "done", "e6", "f3", "g3", "h2", "hi", "new", "undone")
		if !slices.ContainsFunc(warned, func(m string) bool { return strings.Contains(m, "has a comment twice on issue #1") }) {
			t.Errorf("not told: %q", warned)
		}
	})
}

// What a sync wrote late is no later word than a person's: the text on a copy
// has the time it was made, not the time it was sent (#261). bob's last text
// is on the first forge, and clone a, which did not see it, sends the one
// before to the second.
func TestTwoClonesAnOlderTextSentLate(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	inClones(t, func(c *clones) {
		id := only(t, c.a).ID
		second := fake.New(other)
		both := []forge.Forge{clock{c.f}, second}
		sync := func(s *kernel.Board, on ...forge.Forge) {
			t.Helper()
			c.later()
			if _, err := Sync(t.Context(), s, c.opt, on...); err != nil {
				t.Fatal(err)
			}
		}
		sync(c.a, both...)
		c.exchange()
		sync(c.b, both...)
		c.exchange()
		n := 100
		var here string // the comment bob's text is on
		bob := func(body string) {
			c.edit("1", func(fi *forge.Issue) {
				if i := slices.IndexFunc(fi.Comments, func(fc forge.Comment) bool { return fc.ID == here }); i >= 0 {
					fi.Comments[i].Body = body
					return
				}
				fi.Comments = append(fi.Comments, forge.Comment{ID: here, Author: forge.Account{ID: "9", Login: "bob"}, Body: body})
			})
		}
		// has checks bob's comment everywhere: here once a clone synced, and on
		// both forges
		has := func(when, want string, on ...*kernel.Board) {
			t.Helper()
			var got []string
			for _, s := range on {
				is := must(LoadIssue(s, id))
				for _, k := range is.Comments {
					if k.Origin != nil && k.Origin.Event == "comment:"+here {
						got = append(got, k.Body)
					}
				}
			}
			for _, f := range []*fake.Forge{c.f.Forge, second} {
				fi, _ := f.Get("1")
				got = append(got, bsync.Unwrap(fi.Comments[len(fi.Comments)-1].Body).Body)
			}
			if !slices.Equal(got, slices.Repeat([]string{want}, len(on)+2)) {
				t.Errorf("%s: %q, want %q in each", when, got, want)
			}
		}
		rewrite := func(change func(w *bsync.Wrapped)) { // the last copy
			c.later()
			second.Edit("1", func(fi *forge.Issue) {
				fc := &fi.Comments[len(fi.Comments)-1]
				w := bsync.Unwrap(fc.Body)
				change(&w)
				fc.Body = w.String()
			})
		}
		for _, row := range []struct {
			name string
			do   func(first forge.Forge, b func())
			want string
		}{
			{"the first forge out of a's reach", func(first forge.Forge, b func()) {
				bob("v3")
				sync(c.a, second)
			}, "v3"},
			{"an edit while a runs", func(first forge.Forge, b func()) {
				c.later()
				sync(c.a, &onComplete{clock: clock{c.f}, do: func() { bob("v3"); c.later() }}, second)
			}, "v3"},
			{"b had recorded the copy", func(first forge.Forge, b func()) {
				b()
				bob("v3")
				sync(c.a, second)
			}, "v3"},
			{"the boards exchanged before", func(first forge.Forge, b func()) {
				c.exchange()
				bob("v3")
				sync(c.a, second)
			}, "v3"},
			{"a person's text on a copy that an older git-board wrote", func(first forge.Forge, b func()) {
				c.exchange()
				rewrite(func(w *bsync.Wrapped) { w.Mark("") })
				bob("x")
				rewrite(func(w *bsync.Wrapped) { w.Body = "y" })
			}, "y"},
			{"a's text is the later", func(first forge.Forge, b func()) {
				bob("x")
				c.later()
				is := must(LoadIssue(c.a, id))
				c.do(c.a, id, EditText("a", is.Comments[len(is.Comments)-1].ID, "w"))
				sync(c.a, second)
			}, "w"},
		} {
			for order, on := range [][]forge.Forge{both, {second, clock{c.f}}} {
				n++
				here = fmt.Sprint(n)
				when := fmt.Sprintf("%s, order %d", row.name, order)
				c.do(c.b, id, ChangeLabels("a", []string{here}, nil)) // else the two pulls are one pack, and one id
				bob("v1")
				sync(c.a, both...)
				bob("v2")
				if row.name != "an edit while a runs" {
					sync(c.a, clock{c.f})
				}
				row.do(clock{c.f}, func() { bob("v1b"); sync(c.b, on...); bob("v2"); sync(c.a, clock{c.f}) })
				sync(c.b, on...)
				sync(c.b, on...)
				if row.want != "w" { // clone b waits for a's records with that one
					has(when+", before the exchange", row.want, c.b)
				}
				for range 2 {
					c.exchange()
					sync(c.a, on...)
					c.exchange()
					sync(c.b, on...)
				}
				c.exchange()
				has(when+", after it", row.want, c.a, c.b)
				writes := len(second.Writes()) + len(c.f.Writes())
				sync(c.a, on...)
				sync(c.b, on...)
				if got := len(second.Writes()) + len(c.f.Writes()); got != writes {
					t.Errorf("%s: a quiet sync wrote", when)
				}
			}
		}
		there := func(when, want string) {
			t.Helper()
			fi, _ := second.Get("1")
			if got := bsync.Unwrap(fi.Comments[len(fi.Comments)-1].Body).Body; got != want {
				t.Errorf("%s: the second forge has %q, want %q", when, got, want)
			}
		}

		// the two pulls are one pack, and one id: b's older text stays here
		here = "200"
		bob("v1")
		sync(c.a, clock{c.f})
		sync(c.b, clock{c.f})
		if a, b := must(LoadIssue(c.a, id)).Comments, must(LoadIssue(c.b, id)).Comments; a[len(a)-1].ID != b[len(b)-1].ID {
			t.Fatal("the two pulls have an id each")
		}
		bob("v2")
		sync(c.a, both...)
		sync(c.b, second)
		sync(c.b, second)
		there("one id in both clones", "v2")

		// the same words written in each clone are sent once
		c.exchange()
		sync(c.b, both...)
		c.exchange()
		writes := len(second.Writes())
		for _, s := range []*kernel.Board{c.a, c.b} {
			c.later()
			is := must(LoadIssue(s, id))
			c.do(s, id, EditText("a", is.Comments[len(is.Comments)-1].ID, "same"))
		}
		sync(c.a, both...)
		sync(c.b, both...)
		there("the same words", "same")
		if got := len(second.Writes()) - writes; got != 1 {
			t.Errorf("the same words were sent %d times", got)
		}

		// a time after the forge's own is none
		c.exchange()
		rewrite(func(w *bsync.Wrapped) {
			w.Body = "ahead"
			w.Mark(joined(markerKey(w.Keys, "of"), stampOf(w.ID, w.Body, time.Now().AddDate(9, 0, 0).Unix())))
		})
		sync(c.b, second)
		bob("v9")
		sync(c.b, both...)
		has("a time that is still to come", "v9", c.b)
	})
}

func (o *onComplete) Issue(ctx context.Context, ref forge.Ref) (forge.Issue, error) {
	got, err := o.clock.Issue(ctx, ref)
	if do := o.do; do != nil {
		o.do = nil
		do()
	}
	return got, err
}

// One clone makes the issue on a second forge, and the other finds it there
// by its marker before they exchange the board. A title that the forge's
// users set back is theirs, not what the create sent: the board takes it
// (#261).
func TestTwoClonesATitleSetBack(t *testing.T) {
	inClones(t, func(c *clones) {
		id := only(t, c.a).ID
		c.title(c.a, id, "T2")
		c.sync(c.a)
		c.exchange()
		second := fake.New(other)
		c.more = []forge.Forge{second}
		c.sync(c.b)
		c.later()
		second.Edit("1", func(fi *forge.Issue) {
			w := bsync.Unwrap(fi.Body)
			w.Body = "" // emptied, which is an edit too
			fi.Title, fi.Body = "T", w.String()
		})
		c.sync(c.a)
		c.exchange()
		c.settled(id, "1", "T")
		if fi, _ := second.Get("1"); fi.Title != "T" {
			t.Errorf("the second forge has %q, want what its users set", fi.Title)
		}
		if is := must(LoadIssue(c.a, id)); is.Body != "" {
			t.Errorf("the body emptied there is %q here", is.Body)
		}

		// a title that only the other clone knows is no edit made there: an
		// older one does not come back over the one here
		id = c.create(c.a, "first")
		c.exchange()
		c.title(c.b, id, "older")
		c.sync(c.b)
		c.title(c.a, id, "newer")
		c.sync(c.a)
		for _, f := range []*fake.Forge{c.f.Forge, second} {
			if fi, _ := f.Get("2"); fi.Title != "newer" {
				t.Errorf("%s has %q, want the later title", f.Key(), fi.Title)
			}
		}
	})
}

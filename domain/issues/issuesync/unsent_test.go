package issuesync

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/fake"
	"github.com/guilbep/git-board/kernel"
	bsync "github.com/guilbep/git-board/sync"
)

// counted is a dated forge that counts what is read there: the issues read
// alone, and the ones a listing gave.
type counted struct {
	*dated
	alone, listed int
}

func (c *counted) Issue(ctx context.Context, ref forge.Ref) (forge.Issue, error) {
	c.alone++
	return c.dated.Issue(ctx, ref)
}

func (c *counted) Issues(ctx context.Context, since int64) ([]forge.Issue, error) {
	list, err := c.dated.Issues(ctx, since)
	c.listed += len(list)
	return list, err
}

func (c *counted) reads(t *testing.T, when string, alone, listed int) {
	t.Helper()
	if c.alone != alone || c.listed != listed {
		t.Errorf("%s: %d issues read alone and %d listed, want %d and %d", when, c.alone, c.listed, alone, listed)
	}
	c.alone, c.listed = 0, 0
}

const other = "example.com/other"

// conflict is an issue that both sides changed since they agreed on it,
// git-board later, on a forge that does not take git-board's value.
type conflict struct {
	t     *testing.T
	s     *kernel.Board
	f     *counted
	id    string
	opt   Options
	other forge.Forge // a second forge of the run, nil for none
}

func (c *conflict) sync() Report {
	c.t.Helper()
	fs := []forge.Forge{c.f}
	if c.other != nil {
		fs = append(fs, c.other)
	}
	r, err := Sync(c.t.Context(), c.s, c.opt, fs...)
	if err != nil {
		c.t.Fatal(err)
	}
	return r
}

func (c *conflict) do(ops ...kernel.Op) {
	c.t.Helper()
	if _, err := DoIssue(c.t.Context(), c.s, c.id, ops...); err != nil {
		c.t.Fatal(err)
	}
}

func (c *conflict) title(want string) {
	c.t.Helper()
	if got := only(c.t, c.s).Title; got != want {
		c.t.Fatalf("the title here is %q, want %q", got, want)
	}
}

// conflicts are the ways a forge does not take git-board's title: each
// makes one, "ours" here and "theirs" there, "T" agreed on before.
var conflicts = map[string]func(t *testing.T) *conflict{
	"refused": func(t *testing.T) *conflict {
		c := newConflict(t)
		c.f.Before(func(w fake.Write) error {
			if w.Op == "set-title" {
				return forge.ErrRefused
			}
			return nil
		})
		c.do(SetTitle("a", "ours"))
		return c
	},
	"read-only": func(t *testing.T) *conflict {
		c := newConflict(t)
		c.opt.Ways = map[string]bsync.Way{key: bsync.Pull}
		c.do(SetTitle("a", "ours"))
		return c
	},
	"from a private forge": func(t *testing.T) *conflict {
		c := newConflict(t)
		c.f.SetVisibility(forge.Public)
		p := fake.New(other)
		p.SetVisibility(forge.Private)
		c.other = p
		c.do(from(SetTitle("a", "ours"), other, "issue:9", time.Now().Unix()))
		return c
	},
}

func newConflict(t *testing.T) *conflict {
	c := &conflict{t: t, s: newStore(t), f: &counted{dated: &dated{Forge: fake.New(key)}}}
	is, err := CreateIssue(t.Context(), c.s, NewCreate("a", "T", "B"))
	if err != nil {
		t.Fatal(err)
	}
	c.id = is.ID
	longAgo(t, c.s, c.f.dated)
	c.f.Edit("1", func(fi *forge.Issue) { fi.Title, fi.Changed["title"] = "theirs", c.f.at })
	return c
}

// A forge does not take git-board's title, and git-board then goes back to
// the one both had agreed on: the forge's edit is the only change, and the
// next sync takes it, though no listing shows it any more. While the title
// waits, no sync reads more than a quiet one, nor writes.
func TestAnUnsentConflictUndoneTakesTheForges(t *testing.T) {
	t.Parallel()
	for name, start := range conflicts {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := start(t)
			c.sync()
			c.title("ours")
			c.f.alone, c.f.listed = 0, 0
			c.sync() // what the first recorded may show once
			c.f.alone, c.f.listed = 0, 0
			n := len(stateLog(t, c.s, key))
			for range 3 {
				c.sync()
			}
			c.f.reads(t, "while it waits", 0, 0)
			if now := len(stateLog(t, c.s, key)); now != n {
				t.Errorf("a quiet sync wrote %d records", now-n)
			}
			// a change elsewhere on the issue reads it once, and no more
			c.do(ChangeLabels("a", []string{"x"}, nil))
			c.sync()
			c.title("ours")
			c.f.alone, c.f.listed = 0, 0
			c.sync()
			c.sync()
			c.f.reads(t, "after another change", 0, 0)

			c.do(SetTitle("a", "T"))
			c.sync()
			c.title("theirs")
			if fi, _ := c.f.Get("1"); fi.Title != "theirs" {
				t.Errorf("the forge has %q", fi.Title)
			}
			c.f.reads(t, "to take it", 1, 0)
			c.sync()
			c.sync()
			c.f.reads(t, "once taken", 0, 0)
		})
	}
}

// An issue that the listing has already is not read a second time.
func TestAnUnsentConflictThatIsListed(t *testing.T) {
	t.Parallel()
	c := conflicts["read-only"](t)
	c.sync()
	c.sync()
	c.f.at = time.Now().Unix() + 60
	c.f.Edit("1", func(fi *forge.Issue) { fi.Status = "closed" })
	c.do(SetTitle("a", "T"))
	c.f.alone, c.f.listed = 0, 0
	c.sync()
	c.title("theirs")
	c.f.reads(t, "listed", 0, 1)
}

// The second forge takes its own way: its title is sent there, and the
// first one's edit, taken later, goes there too.
func TestAnUnsentConflictOnOneOfTwoForges(t *testing.T) {
	t.Parallel()
	c := conflicts["refused"](t)
	second := fake.New(other)
	c.other = second
	c.sync()
	c.sync()
	if fi, _ := second.Get("1"); fi.Title != "ours" {
		t.Fatalf("the second forge has %q", fi.Title)
	}
	// the undo is made on the second forge, and pulled from it: the first
	// was read before that
	second.Edit("1", func(fi *forge.Issue) { fi.Title, fi.Changed["title"] = "T", time.Now().Unix()+5 })
	c.sync()
	c.sync()
	c.title("theirs")
	c.sync()
	if fi, _ := second.Get("1"); fi.Title != "theirs" {
		t.Errorf("the second forge has %q", fi.Title)
	}
}

// Another clone takes the undo, or a run that is cut before its end: what
// waits is in the board's records, not in this clone's journal.
func TestAnUnsentConflictIsNotLost(t *testing.T) {
	t.Parallel()
	t.Run("in another clone", func(t *testing.T) {
		t.Parallel()
		c := conflicts["read-only"](t)
		c.sync()
		if err := bsync.Forget(c.s.Store()); err != nil { // a clone has the records, and no journal
			t.Fatal(err)
		}
		c.do(SetTitle("a", "T"))
		c.sync()
		c.title("theirs")
	})
	t.Run("after a cut", func(t *testing.T) {
		t.Parallel()
		c := conflicts["refused"](t)
		cut := func() {
			t.Helper()
			if _, err := Sync(t.Context(), c.s, c.opt, c.f, &failing{fake.New(other)}); err == nil {
				t.Fatal("not cut")
			}
		}
		cut() // the title is refused, and what waits is not recorded
		c.do(SetTitle("a", "T"))
		c.sync()
		c.title("theirs")

		c = conflicts["refused"](t)
		c.sync()
		c.do(ChangeLabels("a", []string{"x"}, nil))
		cut() // read again, and that is not recorded
		c.title("ours")
		c.do(SetTitle("a", "T"))
		cut()
		c.sync()
		c.title("theirs")
		c.f.alone, c.f.listed = 0, 0
		c.sync()
		c.sync()
		c.f.reads(t, "once taken", 0, 0)
	})
}

// failing is a forge whose issues can't be made: the run stops there.
type failing struct{ *fake.Forge }

func (failing) CreateIssue(context.Context, string, string) (forge.Issue, error) {
	return forge.Issue{}, errors.New("cut")
}

// What is gone from the forge, or deleted here, is not asked again at each
// sync.
func TestAnUnsentConflictThatIsGone(t *testing.T) {
	t.Parallel()
	for name, lose := range map[string]func(c *conflict){
		"on the forge": func(c *conflict) { c.f.Delete("1"); c.do(SetTitle("a", "T")) },
		"here":         func(c *conflict) { c.do(Delete("a", only(c.t, c.s).BodyOp)) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := conflicts["read-only"](t)
			c.sync()
			lose(c)
			c.sync()
			c.f.alone, c.f.listed = 0, 0
			c.sync()
			c.sync()
			c.f.reads(t, "gone", 0, 0)
		})
	}
}

// A comment's edit waits as a title does.
func TestAnUnsentCommentUndoneTakesTheForges(t *testing.T) {
	t.Parallel()
	c := newConflict(t)
	c.f.Edit("1", func(fi *forge.Issue) {
		fi.Title = "T"
		fi.Comments = append(fi.Comments, forge.Comment{ID: "77", Author: forge.Account{ID: "9", Login: "bob"}, Body: "hello", Time: c.f.at})
	})
	c.sync()
	st, err := loadState(c.s, key)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.write(t.Context(), c.s, key, []kernel.Op{runOp("a", time.Now().Unix(), c.f.at-1)}); err != nil {
		t.Fatal(err)
	}
	_ = bsync.Forget(c.s.Store())
	c.f.Edit("1", func(fi *forge.Issue) { fi.Comments[0].Body, fi.Comments[0].Edited = "theirs", c.f.at })
	c.f.Before(func(fake.Write) error { return forge.ErrRefused })
	cid := only(t, c.s).Comments[0].ID
	c.do(EditText("a", cid, "ours"))
	c.sync()
	c.sync()
	c.do(EditText("a", cid, "hello"))
	c.sync()
	if got := only(t, c.s).Comments[0].Body; got != "theirs" {
		t.Errorf("the comment here is %q", got)
	}
}

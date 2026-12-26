package issuesync

import (
	"cmp"
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/fake"
	"github.com/guilbep/git-board/kernel"
	bsync "github.com/guilbep/git-board/sync"
)

// Two clones and the forge's users change one issue at random; the clones
// sync, are cut, and exchange the board at random. Once they exchanged it and
// synced, both and the forge must agree, with no edit of the forge's lost and
// nothing sent twice. GIT_BOARD_CLONE_SEEDS="<first> <count>" runs others; a
// failure names its seed and its steps.
func TestTwoClonesAtRandom(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	seeds := []int{26, 49, 54, 59} // each fails when a listing goes from the latest run
	if v := os.Getenv("GIT_BOARD_CLONE_SEEDS"); v != "" {
		var first, n int
		if _, err := fmt.Sscan(v, &first, &n); err != nil {
			t.Fatal(err)
		}
		seeds = nil
		for i := range n {
			seeds = append(seeds, first+i)
		}
	}
	for _, seed := range seeds {
		t.Run(strconv.Itoa(seed), func(t *testing.T) {
			t.Parallel()
			t.Context().Done() // as inClones
			synctest.Test(t, func(t *testing.T) { atRandom(t, uint64(seed)) })
		})
	}
}

func atRandom(t *testing.T, seed uint64) {
	rnd := rand.New(rand.NewPCG(seed, 260))
	var more []forge.Forge
	var second *fake.Forge
	late := false // the second forge comes once the clones are at work
	if rnd.IntN(2) == 0 {
		second = fake.New(other)
		if late = rnd.IntN(2) == 0; !late {
			more = append(more, second)
		}
	}
	twice := false // a clone said that a comment is there twice
	c := newClones(t, more...)
	c.opt.Warn = func(msg string) { twice = twice || strings.Contains(msg, "has a comment twice") }
	id := only(t, c.a).ID
	var did []string
	say := func(f string, a ...any) { did = append(did, fmt.Sprintf(f, a...)) }
	defer func() {
		if t.Failed() {
			t.Logf("seed %d:\n%s", seed, strings.Join(did, "\n"))
		}
	}()
	labelNames := []string{"l1", "l2"}
	type edit struct {
		title string
		at    int64
	}
	var last edit   // the forge's last title edit made by its users
	var local int64 // the last title edit made in a clone
	for n := range 25 {
		if late && n == 8 {
			say("-- the second forge from here")
			c.more = []forge.Forge{second}
		}
		s, name := c.a, "a"
		if rnd.IntN(2) == 0 {
			s, name = c.b, "b"
		}
		l := labelNames[rnd.IntN(len(labelNames))]
		c.later()
		switch rnd.IntN(12) {
		case 0, 1:
			v := fmt.Sprintf("%s%d", name, n)
			say("%s: title %s", name, v)
			c.do(s, id, SetTitle("a", v))
			local = time.Now().Unix()
		case 2:
			say("%s: turn label %s", name, l)
			if slices.Contains(must(LoadIssue(s, id)).Labels, l) {
				c.do(s, id, ChangeLabels("a", nil, []string{l}))
			} else {
				c.do(s, id, ChangeLabels("a", []string{l}, nil))
			}
		case 3:
			if cs := must(LoadIssue(s, id)).Comments; len(cs) > 0 && rnd.IntN(2) == 0 {
				say("%s: edit a comment %s%d", name, name, n)
				c.do(s, id, EditText("a", cs[rnd.IntN(len(cs))].ID, fmt.Sprintf("%s%d", name, n)))
			} else {
				say("%s: comment %s%d", name, name, n)
				c.do(s, id, NewComment("a", fmt.Sprintf("%s%d", name, n)))
			}
		case 4, 5:
			last = edit{fmt.Sprintf("forge%d", n), time.Now().Unix()}
			say("forge: title %s", last.title)
			c.f.Edit("1", retitle(last.title))
		case 6:
			say("forge: turn label %s", l)
			c.f.Edit("1", func(fi *forge.Issue) {
				if i := slices.Index(fi.Labels, l); i >= 0 {
					fi.Labels = slices.Delete(fi.Labels, i, i+1)
				} else {
					fi.Labels = append(fi.Labels, l)
				}
			})
		case 7:
			if rnd.IntN(2) == 0 {
				say("forge: comment forge%d", n)
				c.f.Edit("1", func(fi *forge.Issue) {
					fi.Comments = append(fi.Comments, forge.Comment{ID: fmt.Sprint(5000 + n), Author: forge.Account{ID: "9", Login: "bob"}, Body: fmt.Sprintf("forge%d", n)})
				})
				break
			}
			say("forge: edit a comment, or the status")
			c.f.Edit("1", func(fi *forge.Issue) {
				if len(fi.Comments) > 0 {
					fc := &fi.Comments[rnd.IntN(len(fi.Comments))]
					w := bsync.Unwrap(fc.Body)
					w.Body = fmt.Sprintf("forge%d", n)
					fc.Body = w.String()
				} else if fi.Status = "closed"; rnd.IntN(2) == 0 {
					fi.Status = "open"
				}
			})
		case 8, 9:
			say("%s: sync", name)
			c.sync(s)
		case 10:
			if rnd.IntN(2) == 0 {
				say("%s: sync the issue alone", name)
				c.opt.Issue = id
				c.sync(s)
				c.opt.Issue = ""
			} else {
				say("%s: a sync that is cut", name)
				_, _ = Sync(t.Context(), s, c.opt, &cutAt{clock{c.f}, rnd.IntN(3)})
			}
		case 11:
			say("%s: fetch", name)
			c.take(s)
		}
	}
	// the last steps are often those that a merge can hide: one clone sends a
	// title, the forge's users change it, and the other clone syncs
	if s, o := c.a, c.b; rnd.IntN(4) > 0 {
		if rnd.IntN(2) == 0 {
			s, o = o, s
		}
		say("-- one clone sends a title, the forge changes it, the other syncs")
		c.title(s, id, "sent")
		local = time.Now().Unix()
		c.sync(s)
		c.later()
		last = edit{"changed", time.Now().Unix()}
		c.f.Edit("1", retitle(last.title))
		c.sync(o)
	}
	say("-- both exchange, and sync")
	c.exchange()
	for range 2 {
		c.sync(c.a)
		c.exchange()
		c.sync(c.b)
		c.exchange()
	}
	fi, _ := c.f.Get("1")
	want := shown(fi.Title, fi.Status, fi.Labels, texts(fi.Comments, func(fc forge.Comment) string { return bsync.Unwrap(fc.Body).Body }))
	for name, s := range map[string]*kernel.Board{"a": c.a, "b": c.b} {
		is := must(LoadIssue(s, id))
		if got := shown(is.Title, string(is.Status), is.Labels, texts(is.Comments, func(c Comment) string { return c.Body })); got != want {
			t.Errorf("clone %s has %s\nthe forge has %s", name, got, want)
		}
	}
	if second != nil {
		si, _ := second.Get("1")
		there := texts(si.Comments, func(fc forge.Comment) string { return bsync.Unwrap(fc.Body).Body })
		if twice { // its text moved between the two clones' syncs: the other copy stays, in the text it had
			ours := texts(fi.Comments, func(fc forge.Comment) string { return bsync.Unwrap(fc.Body).Body })
			if missing := slices.DeleteFunc(slices.Clone(ours), func(v string) bool { return slices.Contains(there, v) }); len(missing) == 0 {
				there = ours
			}
		}
		if got := shown(si.Title, si.Status, si.Labels, there); got != want {
			t.Errorf("the second forge has %s\nthe first has %s", got, want)
		}
	}
	taken := slices.ContainsFunc(must(loadIssueLog(t, c.a, id)), func(e kernel.Entry) bool { return strings.Contains(string(e.Data), `"`+last.title+`"`) })
	if last.title != "" && !taken && local <= last.at {
		t.Errorf("the forge's title %s was lost: no clone took it, and none changed the title after", last.title)
	}
	c.once()
	records := len(stateLog(t, c.a, key))
	writes := len(c.f.Writes())
	c.f.alone, c.f.listed = 0, 0
	c.sync(c.a)
	c.f.reads(t, "a quiet sync", 0, 0)
	if len(c.f.Writes()) != writes || len(stateLog(t, c.a, key)) != records {
		t.Error("a quiet sync wrote")
	}
}

// cutAt is a forge whose connection breaks after some writes landed, or
// after one read when none does.
type cutAt struct {
	clock
	after int
}

func (f *cutAt) Complete(ctx context.Context, fi forge.Issue) (forge.Issue, error) {
	if f.after == 0 {
		return forge.Issue{}, fake.ErrCrash
	}
	return f.clock.Complete(ctx, fi)
}

func (f *cutAt) SetTitle(ctx context.Context, is forge.Ref, v string) error {
	if f.after--; f.after < 0 {
		return fake.ErrCrash
	}
	return f.clock.SetTitle(ctx, is, v)
}

func (f *cutAt) CreateComment(ctx context.Context, is forge.Ref, v string) (forge.Comment, error) {
	if f.after--; f.after < 0 {
		return forge.Comment{}, fake.ErrCrash
	}
	return f.clock.CreateComment(ctx, is, v)
}

func (f *cutAt) ChangeLabels(ctx context.Context, is forge.Ref, add, remove []string) error {
	if f.after--; f.after < 0 {
		return fake.ErrCrash
	}
	return f.clock.ChangeLabels(ctx, is, add, remove)
}

func texts[C any](cs []C, text func(C) string) []string {
	var out []string
	for _, c := range cs {
		out = append(out, text(c))
	}
	slices.Sort(out)
	return out
}

func shown(title, status string, labels, comments []string) string {
	labels = slices.SortedFunc(slices.Values(labels), cmp.Compare[string])
	return fmt.Sprintf("%q, %s, labels %v, comments %v", title, status, labels, comments)
}

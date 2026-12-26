package sync_test

import (
	"cmp"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/guilbep/git-board/kernel"
	bsync "github.com/guilbep/git-board/sync"
)

// commit is one of an entity's commits, as two clones and more write them.
type commit struct {
	id      string
	clock   uint64
	ops     []kernel.Op
	parents []*commit
	knows   map[*commit]bool // itself and its ancestors
}

func write(ops []kernel.Op, id string, parents ...*commit) *commit {
	c := &commit{id: id, clock: 1, ops: ops, parents: parents, knows: map[*commit]bool{}}
	for _, p := range parents {
		c.clock = max(c.clock, p.clock+1)
		for k := range p.knows {
			c.knows[k] = true
		}
	}
	c.knows[c] = true
	return c
}

// read is what a clone whose head is c reads.
func (c *commit) read() (log []kernel.Entry, merges []uint64) {
	var all []*commit
	for k := range c.knows {
		all = append(all, k)
	}
	slices.SortFunc(all, func(a, b *commit) int { return cmp.Or(cmp.Compare(a.clock, b.clock), strings.Compare(a.id, b.id)) })
	for _, k := range all {
		if len(k.ops) == 0 {
			merges = append(merges, k.clock)
		}
		for i, op := range k.ops {
			log = append(log, kernel.Entry{ID: kernel.OpID(fmt.Sprintf("%s:%d", k.id, i)), Clock: k.clock, Op: op})
		}
	}
	return log, merges
}

func seen() kernel.Op { return op("seen", bsync.SeenData{Issue: one, Field: "title", Value: "v"}) }

// run is a run's record written on c, with the count of what c holds.
func run(c *commit, started int64) kernel.Op {
	log, _ := c.read()
	return op("run", bsync.RunData{Started: started, Ops: len(log)})
}

// A run counts while nothing in the log was written apart from it.
func TestSinceLeavesOutARunThatMissedSome(t *testing.T) {
	t.Parallel()
	root := write([]kernel.Op{seen()}, "r")
	first := write([]kernel.Op{run(root, 10)}, "f", root)
	a := write([]kernel.Op{run(first, 20)}, "a", first)
	b := write([]kernel.Op{seen()}, "b", first)
	b2 := write([]kernel.Op{run(b, 30)}, "c", b)
	joined := write(nil, "m", a, b2)
	after := write([]kernel.Op{run(joined, 40)}, "n", joined)
	old := write([]kernel.Op{op("run", bsync.RunData{Started: 50})}, "o", joined)
	marked := write([]kernel.Op{op("run", bsync.RunData{Since: 15}), seen()}, "p", a)
	for name, tc := range map[string]struct {
		c      *commit
		since  int64
		forked bool
	}{
		"none yet":                              {root, 0, false},
		"one clone":                             {a, 20, false},
		"the other":                             {b2, 30, false},
		"both, merged":                          {joined, 10, true},
		"a run on the merge":                    {after, 40, true},
		"an older git-board's run on the merge": {old, 10, true},
		"a run whose records moved":             {marked, 15, false},
	} {
		log, merges := tc.c.read()
		if since, forked := bsync.Since(log, merges); since != tc.since || forked != tc.forked {
			t.Errorf("%s: %d %t, want %d %t", name, since, forked, tc.since, tc.forked)
		}
	}
}

// Whatever clones wrote and merged, and in which order, no run counts that
// did not know an operation of the log, nor was known by its writer.
func TestSinceOnRandomLogs(t *testing.T) {
	t.Parallel()
	counted := 0
	for seed := range uint64(3000) {
		rnd := rand.New(rand.NewPCG(seed, 1))
		root := write([]kernel.Op{seen()}, "0")
		heads := []*commit{root, root, root}
		var runs []*commit
		started := map[*commit]int64{}
		for n := range 14 {
			i := rnd.IntN(len(heads))
			id := fmt.Sprintf("%x-%d", rnd.Uint32(), n)
			h := heads[i]
			switch rnd.IntN(3) {
			case 0:
				heads[i] = write([]kernel.Op{seen()}, id, h)
			case 1:
				at := int64(100 + n)
				heads[i] = write([]kernel.Op{run(h, at)}, id, h)
				started[heads[i]] = at
				runs = append(runs, heads[i])
			case 2:
				o := heads[rnd.IntN(len(heads))]
				switch {
				case h.knows[o]:
				case o.knows[h]:
					heads[i] = o
				default:
					heads[i] = write(nil, id, h, o)
				}
			}
		}
		for _, h := range heads {
			var want int64
			for _, r := range runs {
				whole := h.knows[r]
				for k := range h.knows {
					whole = whole && (len(k.ops) == 0 || r.knows[k] || k.knows[r])
				}
				if whole {
					want = max(want, started[r])
				}
			}
			log, merges := h.read()
			got, _ := bsync.Since(log, merges)
			if got > want {
				t.Fatalf("seed %d: lists from %d, and what clones wrote apart is only whole from %d", seed, got, want)
			}
			if got == want && got > 0 {
				counted++
			}
		}
	}
	if counted < 3000 {
		t.Errorf("only %d logs had a run that counts: every listing would start over", counted)
	}
}

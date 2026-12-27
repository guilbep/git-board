package home

import (
	"context"
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/domain/issues"
)

// What is new for you comes from each board's own inbox rules, and what you
// have read is kept beside your settings (app.AddSeen): never in a clone,
// in a board or on a forge.

// full says the address is one, not a label.
func (n News) full() bool { return issues.IsAddress(n.Address) }

// marks are what was read, read again when the file moved.
func (h *Home) marks() app.Seen {
	stamp := app.SeenStamp()
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.seen.marks == nil || h.seen.stamp != stamp {
		h.seen.stamp, h.seen.marks = stamp, app.ReadSeen()
	}
	return h.seen.marks
}

// readOf is what of a repository's news was read, for its mark: the rows
// are computed again when it moves, and those of no other repository.
func readOf(seen app.Seen, r rows) string {
	if len(r.news) == 0 {
		return ""
	}
	m := seen.Of(r.by)
	sum := sha256.New()
	for _, n := range r.news {
		fmt.Fprintf(sum, "%s %v %v\n", n.ID, m.Events[n.ID], m.Same[strings.ToLower(n.Address)])
	}
	return string(sum.Sum(nil))
}

// ReadItem is an issue that a person has read.
type ReadItem struct {
	Repository string   `json:"repository"`
	ID         string   `json:"id"`     // an address, for an item of a forge's own list
	Events     []string `json:"events"` // the ids of what they saw; nil: all there is now
}

// MarkRead notes that issues were read: here, and in the inbox of each
// board on this computer. An event that Events lacks stays new. On another board
// that mirrors the issue, only what the one read has too is read: an event
// that can't be matched stays new, as shown twice is better than lost.
func (h *Home) MarkRead(ctx context.Context, items []ReadItem) error {
	repos, _, err := h.repos(ctx)
	if err != nil {
		return err
	}
	by := map[string]Repo{}
	for _, r := range repos {
		by[r.Path] = r
	}
	// the same issue on another board that mirrors it, under another id
	h.mu.Lock()
	var all []News
	if h.last != nil {
		for _, r := range h.last.all {
			all = append(all, r.news...)
		}
	}
	h.mu.Unlock()
	mirrors := func(id string) (out []News) {
		i := slices.IndexFunc(all, func(n News) bool { return n.ID == id && n.full() })
		for _, m := range all {
			if i >= 0 && m.ID != id && strings.EqualFold(m.Address, all[i].Address) {
				out = append(out, m)
			}
		}
		return out
	}
	var mu sync.Mutex
	var marks []app.SeenMark
	errs := make([]error, len(items))
	now := time.Now()
	until := map[string]int64{} // by address: when the last event that they read was
	mark := func(r Repo, id string, read func(*app.Reader, issues.Thread) func(i int) bool) error {
		return h.with(ctx, r, now, func(ctx context.Context, b *app.Reader, _ keptRows) error {
			if b.Anonymous() {
				return nil // no one, so nothing is new
			}
			th, err := b.Show(ctx, id)
			if err != nil {
				return err
			}
			if m := b.Mark(th, read(b, th)); len(m.Events) > 0 {
				mu.Lock()
				defer mu.Unlock()
				marks = append(marks, m)
				if at := strings.ToLower(th.Address); at != "" {
					until[at] = max(until[at], m.Until)
				}
			}
			return nil
		})
	}
	h.each(len(items), func(i int) {
		x := items[i]
		if strings.Contains(x.ID, "/") {
			return // listMarks'
		}
		r, ok := by[x.Repository]
		if !ok || !isCommit.MatchString(x.ID) {
			errs[i] = fmt.Errorf("%w: %s in %s", issues.ErrNotFound, app.PlainLine(x.ID), app.PlainLine(x.Repository))
			return
		}
		saw := map[string]bool{}
		for _, id := range x.Events {
			saw[id] = true
		}
		login, had := "", map[string]bool{}
		errs[i] = mark(r, x.ID, func(b *app.Reader, th issues.Thread) func(int) bool {
			login = b.Login()
			keys := issues.EventKeys(th)
			return func(i int) bool {
				read := x.Events == nil || saw[th.Events[i].ID]
				if read {
					had[keys[i]] = true
				}
				return read
			}
		})
		if errs[i] != nil || len(had) == 0 {
			return
		}
		for _, n := range mirrors(x.ID) {
			// one that doesn't read keeps its news: no error of this issue
			_ = mark(by[n.Repository], n.ID, func(b *app.Reader, th issues.Thread) func(int) bool {
				keys := issues.EventKeys(th)
				return func(i int) bool { return strings.EqualFold(b.Login(), login) && had[keys[i]] }
			})
		}
	})
	if err := app.AddSeen(ctx, append(marks, h.listMarks(items, until)...)); err != nil {
		return err
	}
	for _, err := range errs { // the others are read all the same
		if err != nil {
			return err
		}
	}
	return nil
}

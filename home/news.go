package home

import (
	"context"
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"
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
func (h *Home) marks() issues.Marks {
	stamp := app.SeenStamp()
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.seen.marks.Events == nil || h.seen.stamp != stamp {
		h.seen.stamp, h.seen.marks = stamp, app.ReadSeen()
	}
	return h.seen.marks
}

// readOf is what of a repository's news was read, for its mark: the rows
// are computed again when it moves, and those of no other repository.
func readOf(m issues.Marks, news []News) string {
	if len(news) == 0 {
		return ""
	}
	sum := sha256.New()
	for _, n := range news {
		fmt.Fprintf(sum, "%s %v %d\n", n.ID, m.Events[n.ID], m.Until[strings.ToLower(n.Address)])
	}
	return string(sum.Sum(nil))
}

// ReadItem is an issue that a person has read.
type ReadItem struct {
	Repository string    `json:"repository"`
	ID         string    `json:"id"`
	Until      time.Time `json:"until"` // the last thing they saw; zero: all there is
}

// MarkRead notes that issues were read: here, and in the inbox of each
// board on this computer. What came after Until stays new.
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
	for _, x := range items {
		for _, n := range all {
			if n.ID != x.ID || !n.full() {
				continue
			}
			for _, m := range all {
				if m.ID != x.ID && strings.EqualFold(m.Address, n.Address) {
					items = append(items[:len(items):len(items)], ReadItem{m.Repository, m.ID, x.Until})
				}
			}
			break
		}
	}
	marks := make([]app.SeenMark, len(items))
	errs := make([]error, len(items))
	now := time.Now()
	h.each(len(items), func(i int) {
		x := items[i]
		r, ok := by[x.Repository]
		if !ok || !isCommit.MatchString(x.ID) {
			errs[i] = fmt.Errorf("%w: %s in %s", issues.ErrNotFound, app.PlainLine(x.ID), app.PlainLine(x.Repository))
			return
		}
		errs[i] = h.with(ctx, r, now, func(ctx context.Context, b *app.Reader, _ keptRows) error {
			th, err := b.Show(ctx, x.ID)
			if err != nil {
				return err
			}
			m := app.SeenMark{Issue: th.ID}
			for _, e := range th.Events {
				if x.Until.IsZero() || !e.At.After(x.Until) {
					m.Events = append(m.Events, e.ID)
					m.Until = max(m.Until, e.At.Unix())
				}
			}
			if b.Copied() && th.Address != "" {
				m.Issue, m.Events, m.Address = "", nil, th.Address
			} else {
				m.Until = 0
			}
			marks[i] = m
			return nil
		})
	})
	marks = slices.DeleteFunc(marks, func(m app.SeenMark) bool { return m.Issue == "" && m.Address == "" })
	if err := app.AddSeen(marks); err != nil {
		return err
	}
	for _, err := range errs { // the others are read all the same
		if err != nil {
			return err
		}
	}
	return nil
}

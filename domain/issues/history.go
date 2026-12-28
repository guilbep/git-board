package issues

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/guilbep/git-board/kernel"
)

// Moved is one operation of an issue's history that changed its labels
// or its status: the labels added and removed, as git-board reads them
// (Shown), or the status set.
type Moved struct {
	At             time.Time
	Added, Removed []string
	Status         string // "open" or "closed" when the operation sets it
}

// History is an issue's label and status changes, in time order: what
// Insights replays (v1's store.History).
type History struct {
	ID      string
	Created time.Time
	Changes []Moved
}

// History is the label and status changes of the issues with these ids
// (every issue when nil), by id. A deleted or broken issue is left out,
// as a list leaves it, and told to Notice.
//
// Each issue's is kept while the issue stays at its version (Kept): the
// next one reads those that moved.
func (s *Service) History(ctx context.Context, ids map[string]bool) ([]History, error) {
	listing, err := s.Board.Store().Heads(ctx, Kind.Name())
	if err != nil {
		return nil, fmt.Errorf("listing the issues: %w", err)
	}
	had := s.Kept.histories()
	kept := make(map[kernel.ID]keptHistory, len(listing))
	var miss []kernel.Head
	for _, h := range listing {
		id, v := kernel.ID(h.ID), kernel.Version(h.Version)
		if k, ok := had[id]; ok && k.v == v {
			kept[id] = k
		} else if ids == nil || ids[h.ID] {
			miss = append(miss, kernel.Head{ID: id, Version: v})
		}
	}
	var mu sync.Mutex
	if err := Kind.LogsOf(ctx, s.Board, miss, func(id kernel.ID, v kernel.Version, log []kernel.Entry, err error) {
		k := keptHistory{v: v}
		var st State
		if err == nil {
			st, err = Kind.Fold(id, log)
		}
		if k.gone = st.Deleted; err == nil && !k.gone {
			k.h = s.historyOf(id, log)
		}
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			s.notice("issue %s: %v", id, err)
			return
		}
		kept[id] = k
	}); err != nil {
		return nil, fmt.Errorf("listing the issues: %w", err)
	}
	s.Kept.keepHistories(kept)
	var out []History
	for id, k := range kept {
		if !k.gone && (ids == nil || ids[string(id)]) {
			out = append(out, k.h)
		}
	}
	slices.SortFunc(out, func(a, b History) int { return strings.Compare(a.ID, b.ID) })
	return out, nil
}

// keptHistory is an issue's history at a version.
type keptHistory struct {
	v    kernel.Version
	h    History
	gone bool // deleted
}

func (k *KeptList) histories() map[kernel.ID]keptHistory {
	if k == nil {
		return nil
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.history
}

// keepHistories takes the place of what was kept: no one changes it after.
func (k *KeptList) keepHistories(by map[kernel.ID]keptHistory) {
	if k == nil {
		return
	}
	k.mu.Lock()
	k.history = by
	k.mu.Unlock()
}

// historyOf replays the labels and the status as the state folds them: a
// change that changes nothing isn't one.
func (s *Service) historyOf(id kernel.ID, log []kernel.Entry) History {
	h := History{ID: string(id), Created: time.Unix(log[0].Time, 0)}
	labels, status := map[string]bool{}, string(Open)
	for _, e := range log {
		switch e.Kind {
		case "change-labels", "set-status":
		default:
			continue
		}
		d, err := decode(e.Data)
		if err != nil {
			continue
		}
		if e.Kind == "set-status" {
			if string(d.Status) != status {
				status = string(d.Status)
				h.Changes = append(h.Changes, Moved{At: time.Unix(e.Time, 0), Status: status})
			}
			continue
		}
		added, removed := applyLabels(labels, d.Add, d.Remove)
		if len(added)+len(removed) > 0 {
			h.Changes = append(h.Changes, Moved{At: time.Unix(e.Time, 0), Added: s.Schema.Shown(added), Removed: s.Schema.Shown(removed)})
		}
	}
	// the operations come in the log's order; the replay wants time
	sort.SliceStable(h.Changes, func(i, j int) bool { return h.Changes[i].At.Before(h.Changes[j].At) })
	return h
}

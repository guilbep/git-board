package app

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/kernel"
	bsync "github.com/guilbep/git-board/sync"
)

// The changes that came in with the last sync: an issue says how many, from
// each forge, on the page, in the terminal and to scripts, with no request to
// the forge. A file of this clone's folder, as the last sync is the clone's
// own (docs/spec/sync.md, What came in).

// cameFrom is what the last whole sync brought in from a forge.
type cameFrom struct {
	Key     string `json:"key"` // as leftOut's
	Project string `json:"project,omitempty"`
	// Cut says that the sync stopped before the end of this forge's pull: the
	// next goes on from it, and adds to it
	Cut    bool           `json:"cut,omitempty"`
	Issues map[string]int `json:"issues"` // issue id -> changes
}

func (b *Board) cameFile() string {
	return filepath.Join(b.Kernel.Store().Folder(), "came-in.json")
}

// readCame is the note, read once a change, and its stamp. One that doesn't
// read says nothing, and the next sync writes it again.
func (b *Board) readCame() (map[kernel.ID]cameFrom, string) {
	st, err := os.Stat(b.cameFile())
	if err != nil {
		return nil, ""
	}
	stamp := fmt.Sprintf("%d %d", st.Size(), st.ModTime().UnixNano())
	came, _ := b.came.get(stamp, func() (map[kernel.ID]cameFrom, error) {
		out := map[kernel.ID]cameFrom{}
		if data, err := os.ReadFile(b.cameFile()); err != nil || json.Unmarshal(data, &out) != nil {
			return nil, nil
		}
		return out, nil
	})
	return came, stamp
}

// noteCame keeps what a whole sync brought in from the forges it pulled
// from, by key, in place of what the one before did; whole says which it pulled
// to the end. A forge it did not get to keeps its own. A read that nobody asked for
// (alone) adds to it: what came in is what came since the person's last sync.
// ponytail: no lock, as noteLeft.
func (b *Board) noteCame(came map[string]map[string]int, whole map[string]bool, forges []NamedForge, alone bool) error {
	had, _ := b.readCame()
	now := maps.Clone(had) // had is kept, for the readers
	if now == nil {
		now = map[kernel.ID]cameFrom{}
	}
	changed := false
	for _, f := range forges {
		got, pulled := came[f.Key()]
		if !pulled {
			continue
		}
		id := bsync.StateID(f.Key())
		was, noted := now[id]
		next := cameFrom{Key: f.Key(), Project: f.Project, Cut: !whole[f.Key()], Issues: map[string]int{}}
		if was.Cut || alone {
			maps.Copy(next.Issues, was.Issues)
		}
		for issue, n := range got {
			next.Issues[issue] += n
		}
		if len(next.Issues) > 0 {
			now[id], changed = next, true
		} else if noted {
			delete(now, id)
			changed = true
		}
	}
	if !changed {
		return nil
	}
	if err := writeNote(b.cameFile(), now); err != nil {
		return fmt.Errorf("noting what came in: %w", err)
	}
	return nil
}

// cameIn is what the last sync brought in (issues.Service.CameIn), from the
// forges that still sync, as leftForges.
func (b *Board) cameIn(ctx context.Context) issues.CameIn {
	came, stamp := b.readCame()
	if len(came) == 0 {
		return issues.CameIn{}
	}
	tables, err := b.FoundForges(ctx, func(string) {})
	out := issues.CameIn{Mark: stamp, Of: map[kernel.ID]map[string]int{}}
	for _, id := range slices.Sorted(maps.Keys(came)) {
		c := came[id]
		l := leftOut{Key: c.Key, Project: c.Project}
		if err != nil || slices.ContainsFunc(tables, func(t forge.Table) bool { return t.Sync && l.is(t) }) {
			out.Of[id] = c.Issues
		} else {
			out.Mark += " without " + string(id)
		}
	}
	return out
}

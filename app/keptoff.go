package app

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/kernel"
	bsync "github.com/guilbep/git-board/sync"
)

// The issues that a sync kept off a forge, all or in part, as something of
// them came from a project that is not public: the issue says so, else a
// person who looks for it there does not know why it is missing. A file of
// this clone's folder, as came-in.json (docs/spec/sync.md, Nothing private
// published).

// keptFrom is what the last whole sync kept off a forge.
type keptFrom struct {
	Key     string   `json:"key"` // as leftOut's
	Project string   `json:"project,omitempty"`
	Issues  []string `json:"issues"`
}

func (b *Board) keptFile() string {
	return filepath.Join(b.Kernel.Store().Folder(), "kept-off.json")
}

func (b *Board) readKept() map[kernel.ID]keptFrom {
	out := map[kernel.ID]keptFrom{}
	if data, err := os.ReadFile(b.keptFile()); err == nil && json.Unmarshal(data, &out) != nil {
		return map[kernel.ID]keptFrom{}
	}
	return out
}

// noteKept keeps which issues a whole push kept something of off a forge, in
// place of what the one before did.
// ponytail: no lock, as noteLeft.
func (b *Board) noteKept(key string, ids []string, forges []NamedForge) error {
	had, id := b.readKept(), bsync.StateID(key)
	if slices.Equal(had[id].Issues, ids) {
		return nil
	}
	if len(ids) == 0 {
		delete(had, id)
	} else {
		k := keptFrom{Key: key, Issues: ids}
		if i := slices.IndexFunc(forges, func(f NamedForge) bool { return f.Key() == key }); i >= 0 {
			k.Project = forges[i].Project
		}
		had[id] = k
	}
	if err := writeNote(b.keptFile(), had); err != nil {
		return fmt.Errorf("noting what was kept off: %w", err)
	}
	return nil
}

// keptOff is, by issue, the forges that still sync and did not get all of it
// (issues.Service.KeptOff): the host and the project, as two can be of one host.
func (b *Board) keptOff(ctx context.Context) map[string][]string {
	had := b.readKept()
	if len(had) == 0 {
		return nil
	}
	tables, err := b.FoundForges(ctx, func(string) {})
	out := map[string][]string{}
	for _, id := range slices.Sorted(maps.Keys(had)) {
		k := had[id]
		l := leftOut{Key: k.Key, Project: k.Project}
		i := slices.IndexFunc(tables, func(t forge.Table) bool { return t.Sync && l.is(t) })
		if err == nil && i < 0 {
			continue
		}
		name := k.Key
		if i >= 0 {
			name = tables[i].Host + "/" + tables[i].Project
		}
		for _, issue := range k.Issues {
			out[issue] = append(out[issue], PlainLine(name))
		}
	}
	return out
}

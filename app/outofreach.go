package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/kernel"
	bsync "github.com/guilbep/git-board/sync"
)

// The forges that a sync left out, as the last run with each found it: an
// issue there says "out of reach" on the page, in the terminal and to
// scripts. A file of this clone's folder, as another clone can reach a
// forge that this one can't; the run that left it out can be a command's,
// long ended.

// leftOut is a forge that the last run left out.
type leftOut struct {
	Key string `json:"key"` // the forge's own (forge.Forge.Key)
	// Project is as the settings or the remotes name it: a GitLab one's
	// path, where the key has its number
	Project string    `json:"project,omitempty"`
	Why     string    `json:"why"`
	At      time.Time `json:"at"`
}

// is says that a table names this forge, whatever the case: by its key, or
// by the project as the table had it when the run left it out.
func (l leftOut) is(t forge.Table) bool {
	host, _, _ := strings.Cut(l.Key, "/")
	return strings.EqualFold(tableKey(t), l.Key) ||
		l.Project != "" && strings.EqualFold(tableKey(t), host+"/"+strings.Trim(l.Project, "/"))
}

func (b *Board) leftFile() string {
	return filepath.Join(b.Kernel.Store().Folder(), "left-out.json")
}

// readLeft are the forges left out, by the id of their sync entity. The file
// is a note of the last run: one that doesn't read says nothing, and the
// next run writes it again.
func (b *Board) readLeft() map[kernel.ID]leftOut {
	out := map[kernel.ID]leftOut{}
	if data, err := os.ReadFile(b.leftFile()); err == nil && json.Unmarshal(data, &out) != nil {
		return map[kernel.ID]leftOut{}
	}
	return out
}

// noteLeft keeps what a run found: the forges it left out, by key, with
// why, and those it reached, which are out of reach no more. A forge the
// run did not get to stays as it was.
// ponytail: no lock: two runs that end at once can lose one's note, and the
// next run writes it again.
func (b *Board) noteLeft(left map[string]error, reached map[string]bool, forges []NamedForge) error {
	had := b.readLeft()
	changed := false
	for key := range reached {
		id := bsync.StateID(key)
		if _, ok := had[id]; ok && left[key] == nil {
			delete(had, id)
			changed = true
		}
	}
	for key, why := range left {
		project := ""
		if i := slices.IndexFunc(forges, func(f NamedForge) bool { return f.Key() == key }); i >= 0 {
			project = forges[i].Project
		}
		had[bsync.StateID(key)] = leftOut{Key: key, Project: project, Why: cut(PlainLine(NoCredentials(why.Error())), 300), At: time.Now().UTC().Truncate(time.Second)}
		changed = true
	}
	if !changed {
		return nil
	}
	if err := writeNote(b.leftFile(), had); err != nil {
		return fmt.Errorf("noting the forges left out: %w", err)
	}
	return nil
}

// writeNote writes v at path, a note of the last sync in the clone's folder,
// in one move: a reader has the old one or the new one.
func writeNote(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), strings.TrimSuffix(filepath.Base(path), ".json")+"-*")
	if err != nil {
		return err
	}
	_, err = f.Write(append(data, '\n'))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		_ = os.Remove(f.Name())
	}
	return err
}

// leftForges is why each forge is out of reach (issues.Service.Left). One
// whose sync is off, or that the settings name no more, isn't said: no run
// will reach it again.
func (b *Board) leftForges(ctx context.Context) map[kernel.ID]string {
	had := b.readLeft()
	if len(had) == 0 {
		return nil
	}
	tables, err := b.FoundForges(ctx, func(string) {})
	out := map[kernel.ID]string{}
	for id, l := range had {
		if err != nil || slices.ContainsFunc(tables, func(t forge.Table) bool { return t.Sync && l.is(t) }) {
			out[id] = l.Why
		}
	}
	return out
}

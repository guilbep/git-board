package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/guilbep/git-board/domain/issues/issuesync"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/kernel"
	"github.com/guilbep/git-board/store/forgecopy"
	bsync "github.com/guilbep/git-board/sync"
)

// How old the board is: when this clone last read each forge's issues, in a
// file of the clone, as the last sync is the clone's own. And the read that the
// page and the TUI do by themselves, so that it does not get old: it takes in
// what changed on the forges, and sends nothing (docs/spec/sync.md, Read by
// itself).

// ReadAloneKey is the git config key that turns that read off for a clone.
const ReadAloneKey = "board.read-alone"

const (
	readEvery = 15 * time.Minute // as home refreshes its organizations
	readLimit = 20 * time.Second // of one read: the next goes on from it
)

// ForgeRead is the last time this clone read a forge.
type ForgeRead struct {
	Key     string    `json:"key"` // as leftOut's
	Project string    `json:"project,omitempty"`
	At      time.Time `json:"at"`
}

func (b *Board) readFile() string {
	return filepath.Join(b.Kernel.Store().Folder(), "forge-read.json")
}

// reads is the note, by the id of a forge's sync entity. One that doesn't read
// says nothing, and the next sync writes it again.
func (b *Board) reads() map[kernel.ID]ForgeRead {
	out := map[kernel.ID]ForgeRead{}
	if data, err := os.ReadFile(b.readFile()); err != nil || json.Unmarshal(data, &out) != nil {
		return map[kernel.ID]ForgeRead{}
	}
	return out
}

// noteRead keeps when a run read each forge, by key: at, its start, as what
// changed there since is not in it.
// ponytail: no lock, as noteLeft.
func (b *Board) noteRead(at time.Time, whole map[string]bool, forges []NamedForge) error {
	if len(whole) == 0 {
		return nil
	}
	now := b.reads()
	for _, f := range forges {
		if whole[f.Key()] {
			now[bsync.StateID(f.Key())] = ForgeRead{Key: f.Key(), Project: f.Project, At: at.UTC().Truncate(time.Second)}
		}
	}
	if err := writeNote(b.readFile(), now); err != nil {
		return fmt.Errorf("noting when the forges were read: %w", err)
	}
	return nil
}

func readIn(notes map[kernel.ID]ForgeRead, t forge.Table) (ForgeRead, bool) {
	for _, r := range notes {
		if (leftOut{Key: r.Key, Project: r.Project}).is(t) {
			return r, true
		}
	}
	return ForgeRead{}, false
}

// ReadAt is when this clone last read a forge. With no note, as before the
// first run that writes one, it is the last two-way run that the board knows.
// Zero: never, as far as the board knows.
func (b *Board) ReadAt(ctx context.Context, t forge.Table) time.Time {
	if r, ok := readIn(b.reads(), t); ok {
		return r.At
	}
	_, last, _, err := forgeLastRun(ctx, b, ForgeStatus{Kind: t.Kind, Host: t.Host, Project: cmp.Or(t.Path, t.Project)})
	if err != nil || last == 0 {
		return time.Time{}
	}
	return time.Unix(last, 0).UTC()
}

// readable says that a read takes a forge's issues in: its sync is on, and it
// is no backup, which is only written to.
func readable(t forge.Table) bool { return t.Sync && t.Direction() != forge.WayPush }

// ReadWords says how old the board is, from the notes alone: "GitHub was read 3
// days ago". "" where no forge was last read before the time given.
func (b *Board) ReadWords(ctx context.Context, before time.Time) string {
	notes := b.reads()
	if len(notes) == 0 {
		return ""
	}
	tables, err := b.FoundForges(ctx, func(string) {})
	if err != nil {
		return ""
	}
	var out []string
	for _, t := range tables {
		r, ok := readIn(notes, t)
		if !ok || !readable(t) || !r.At.Before(before) {
			continue
		}
		if line := forge.KindName(t.Kind) + " was read " + agoWords(time.Since(r.At)); !slices.Contains(out, line) {
			out = append(out, line)
		}
	}
	return strings.Join(out, ", ")
}

// ReadsAlone says that this clone reads the forges by itself. Not on a board
// kept in a folder of files, where it would change files that are in someone's
// commit, nor on one that is the forges' own.
func (b *Board) ReadsAlone(ctx context.Context) bool {
	if _, own := b.Kernel.Store().(*forgecopy.Store); own || b.Files != nil {
		return false
	}
	return !strings.EqualFold(b.GitConfig(ctx, ReadAloneKey), "false")
}

// ReadAlone turns that on or off, for this clone.
func (b *Board) ReadAlone(ctx context.Context, on bool) error {
	_, err := gitRun(ctx, b.Dir, "config", "--local", ReadAloneKey, fmt.Sprint(on))
	return err
}

// ReadDue reads the forges that were last read more than 15 minutes ago, when
// this clone does so by itself. It says if it read one, and what came. One that
// was never read waits for a person: its first sync can bring thousands of
// issues. A run that someone asked for goes first, and one that asks for the
// board meanwhile waits a moment (WaitReading).
func (b *Board) ReadDue(ctx context.Context) (rep issuesync.Report, read bool, err error) {
	if !b.ReadsAlone(ctx) {
		return rep, false, nil
	}
	due := func(t forge.Table) bool {
		at := b.ReadAt(ctx, t)
		return readable(t) && !at.IsZero() && time.Since(at) > readEvery
	}
	found, err := b.FoundForges(ctx, func(string) {}) // asks no forge
	if err != nil || !slices.ContainsFunc(found, due) || b.Syncing() {
		return rep, false, err
	}
	ctx, cancel := context.WithTimeout(ctx, readLimit)
	defer cancel()
	tables, err := b.Forges(ctx, func(string) {})
	if err != nil {
		return rep, false, err
	}
	open, err := b.OpenForges(ctx, slices.DeleteFunc(slices.Clone(tables), func(t forge.Table) bool { return !due(t) }))
	if err != nil || len(open) == 0 {
		return rep, false, err
	}
	if err := os.WriteFile(b.readingFile(), nil, 0o600); err != nil {
		return rep, false, err
	}
	defer os.Remove(b.readingFile())
	var left error
	rep, err = b.SyncForges(ctx, WayPull, ForgeRun{Forges: open, Alone: true, See: func(e SyncEvent) {
		if e.What == "left" {
			left = errors.New(e.Line)
		}
	}})
	return rep, err == nil, cmp.Or(err, left)
}

func (b *Board) readingFile() string {
	return filepath.Join(b.Kernel.Store().Folder(), "reading")
}

// WaitReading waits for the end of a read that nobody asked for, so that a sync
// that someone did ask for is not refused because of it.
func (b *Board) WaitReading(ctx context.Context) {
	for {
		st, err := os.Stat(b.readingFile())
		if err != nil || time.Since(st.ModTime()) > readLimit+5*time.Second || !b.Syncing() {
			return // none, or one that was killed
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// agoWords is a time that passed, in the largest unit that has one: "just now",
// "12 minutes ago", "3 days ago".
func agoWords(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return count(int(d/time.Minute), "minute", "minutes") + " ago"
	case d < 24*time.Hour:
		return count(int(d/time.Hour), "hour", "hours") + " ago"
	}
	return count(int(d/(24*time.Hour)), "day", "days") + " ago"
}

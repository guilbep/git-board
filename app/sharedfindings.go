package app

import (
	"cmp"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/guilbep/git-board/kernel/pack"
	"github.com/guilbep/git-board/store"
	"github.com/guilbep/git-board/store/git"
	"github.com/guilbep/git-board/store/pg"
	bsync "github.com/guilbep/git-board/sync"
)

// The private place where a project's machines share their security findings
// (docs/plans/252-a-private-place-for-findings.md). The clone's own files
// stay, and every read uses them: the place is a second copy, and entries
// are only added to it.

// The kinds of the place's entities: an issue's entries, by the issue's id,
// and the keys of the imports (scanKeys), under one id.
const (
	findingKind    = "finding"
	findingKeyKind = "findingkey"
	findingKeyID   = "0000000000000000000000000000000000000001"
)

// findingPlace is the place, open.
type findingPlace struct {
	store store.Datastore
	// remote is the place's name in a store that is this machine's copy of
	// it (git); "" for a store that every machine shares.
	remote string
	gitDir string // git's own folder of that copy
	// address is what the settings name it by: what the clone has sent to
	// another one counts for nothing here.
	address string
}

// openPlace opens the place that address names, a git repository or a
// PostgreSQL database; login is the whole database URL. Git's is reached
// through a repository of this clone's own, beside its findings: it is no
// remote of the project's, so no push there sends it. Another address has
// another one, and what the old one holds never goes there.
func (s findingFiles) openPlace(ctx context.Context, address, login string) (findingPlace, error) {
	p := findingPlace{address: address}
	if pg.IsURL(address) {
		db, err := pg.Open(ctx, cmp.Or(login, address), s.dir)
		if err != nil {
			return p, errors.New(pg.Redact(err.Error()))
		}
		p.store = db
		return p, nil
	}
	release, err := s.hold(ctx) // makes the folder, for this user alone
	if err != nil {
		return p, err
	}
	defer release()
	dir := filepath.Join(s.dir, "place-"+hashed(address)[:12]+".git")
	p.remote = "place"
	if _, err := os.Stat(filepath.Join(dir, "config")); errors.Is(err, fs.ErrNotExist) {
		if _, err := gitRun(ctx, s.dir, "init", "-q", "--bare", "--template=", dir); err != nil {
			return p, err
		}
	}
	// no hook of the machine's (core.hooksPath) runs on what goes there
	for key, v := range map[string]string{"remote." + p.remote + ".url": address, "core.hooksPath": os.DevNull} {
		if _, err := gitRun(ctx, s.dir, "--git-dir", dir, "config", key, v); err != nil {
			return p, err
		}
	}
	g, err := git.OpenGitDir(dir)
	if err != nil {
		return p, err
	}
	g.Quiet()
	p.store, p.gitDir = g, dir
	return p, nil
}

// placeNote is what this clone knows of the place, in place.json beside its
// findings.
type placeNote struct {
	Address string               `json:"address"`
	ReadAt  time.Time            `json:"read_at,omitzero"`  // the last whole exchange
	TriedAt time.Time            `json:"tried_at,omitzero"` // the last one, whatever came of it
	Problem string               `json:"problem,omitempty"` // what came of it, "" for good
	Issues  map[string]placeHead `json:"issues,omitempty"`
	Keys    []string             `json:"keys,omitempty"` // the place's scan keys, in hex
}

// placeHead is an issue as the place had it: Seen are its entries' ids. One
// that is seen and no longer in this clone was published, or taken out by
// hand: it does not come back.
type placeHead struct {
	Version string   `json:"version"`
	Seen    []string `json:"seen"`
}

func (s findingFiles) notePath() string { return filepath.Join(s.dir, "place.json") }

// note reads what is known of the place at address: nothing yet for another
// one, but for its keys, which old findings were made with.
func (s findingFiles) note(address string) (placeNote, error) {
	n := placeNote{Address: address, Issues: map[string]placeHead{}}
	if there, err := s.there(); !there {
		return n, err
	}
	data, err := os.ReadFile(s.notePath())
	if errors.Is(err, fs.ErrNotExist) {
		return n, nil
	}
	var had placeNote
	if err != nil {
		return n, fmt.Errorf("reading %s: %w", s.notePath(), err)
	}
	if json.Unmarshal(data, &had) != nil {
		return n, nil // it is made again from the place
	}
	n.Keys = had.Keys
	if had.Address == address && had.Issues != nil {
		return had, nil
	}
	return n, nil
}

// tried notes what came of an exchange, for the answers that follow.
func (s findingFiles) tried(ctx context.Context, address, problem string) error {
	n, err := s.note(address)
	if err != nil {
		return err
	}
	n.TriedAt, n.Problem = time.Now().UTC().Truncate(time.Second), problem
	return s.putNote(ctx, n)
}

func (s findingFiles) putNote(ctx context.Context, n placeNote) error {
	data, err := json.MarshalIndent(n, "", "  ")
	if err != nil {
		return err
	}
	release, err := s.hold(ctx)
	if err != nil {
		return err
	}
	defer release()
	return s.put(s.notePath(), append(data, '\n'))
}

// findingExchange brings a clone's findings and the place's to the same.
type findingExchange struct {
	files findingFiles
	place findingPlace
	// issues are the board's: the place may hold those of other boards
	issues func(ctx context.Context) (map[string]bool, error)
	// published says the board has the entry as a comment: it is not taken
	// back into the clone
	published func(ctx context.Context, issue string, e findingEntry) (bool, error)
	noSend    bool // take what the place has, and send nothing
}

// Exchanged is what an exchange did.
type Exchanged struct{ Got, Sent int }

// moves is how often an exchange starts again when another machine was
// faster.
const moves = 3

// run takes what the place has and this clone lacks, then sends what only
// the clone has: for one issue, or all of the board's with "". What it sent
// is noted only once the place has it.
func (x findingExchange) run(ctx context.Context, only string) (Exchanged, error) {
	var did Exchanged
	if x.files.readOnly {
		return did, ErrReadOnly
	}
	release, err := x.files.hold(ctx) // makes the folder
	if err != nil {
		return did, err
	}
	release()
	if release, err = bsync.HoldFile(ctx, filepath.Join(x.files.dir, "place.lock")); err != nil {
		return did, err
	}
	defer release()
	for try := 1; ; try++ {
		once, err := x.once(ctx, only)
		did.Got, did.Sent = did.Got+once.Got, did.Sent+once.Sent
		if !errors.Is(err, store.ErrMoved) || try == moves {
			return did, err
		}
	}
}

// placeIssue is an issue in the place, or in this machine's copy of it.
type placeIssue struct {
	entries []findingEntry
	ids     map[string]bool
	clock   uint64
}

func (x findingExchange) once(ctx context.Context, only string) (did Exchanged, err error) {
	note, err := x.files.note(x.place.address)
	if err != nil {
		return did, err
	}
	kinds := []string{findingKind, findingKeyKind}
	var place, copied []store.Head // what the place has; what our copy of it has
	if r := x.place.store.Caps().Remote; x.place.remote != "" {
		if place, err = r.Fetch(ctx, x.place.remote, kinds...); err != nil {
			return did, err
		}
		if _, err = r.Merge(ctx, x.place.remote, kinds...); err != nil {
			return did, err
		}
	}
	if copied, err = x.place.store.Heads(ctx, kinds...); err != nil {
		return did, err
	}
	if x.place.remote == "" {
		place = copied
	}
	theirs, ours := versions(place), versions(copied)
	board, err := x.issues(ctx)
	if err != nil {
		return did, err
	}
	here, err := x.files.Stamps(ctx)
	if err != nil {
		return did, err
	}
	ids := map[string]bool{}
	for id := range here {
		ids[id] = true
	}
	for _, h := range place {
		if h.Kind == findingKind && board[h.ID] {
			ids[h.ID] = true
		}
	}
	var errs []error
	sending := map[string]placeHead{} // what the note says once the place has it
	added := 0
	for _, id := range slices.Sorted(maps.Keys(ids)) {
		if only != "" && id != only {
			continue
		}
		had := note.Issues[id]
		head, n, got, err := x.issue(ctx, id, had, theirs[findingKind+id], ours[findingKind+id])
		did.Got += got
		if errors.Is(err, store.ErrMoved) || ctx.Err() != nil {
			return did, cmp.Or(ctx.Err(), err)
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		note.Issues[id] = head.has
		if head.next.Version != head.has.Version {
			sending[id] = head.next
			added += n
		}
	}
	keys, err := x.keys(ctx, &note, theirs[findingKeyKind+findingKeyID], ours[findingKeyKind+findingKeyID])
	if err != nil {
		return did, err
	}
	// what it took is noted before anything is sent: a send that is cut
	// leaves the entries "not sent"
	if err := x.files.putNote(ctx, note); err != nil {
		return did, err
	}
	if len(sending) > 0 || keys {
		if x.place.remote != "" {
			if err := x.push(ctx, kinds); err != nil {
				return did, errors.Join(append(errs, err)...)
			}
		}
		maps.Copy(note.Issues, sending)
		did.Sent += added
	}
	if only == "" && len(errs) == 0 {
		note.ReadAt = time.Now().UTC().Truncate(time.Second)
	}
	return did, errors.Join(append(errs, x.files.putNote(ctx, note))...)
}

func versions(heads []store.Head) map[string]string {
	out := make(map[string]string, len(heads))
	for _, h := range heads {
		out[h.Kind+h.ID] = h.Version
	}
	return out
}

// push sends this machine's copy; ErrMoved when another machine was faster.
func (x findingExchange) push(ctx context.Context, kinds []string) error {
	r := x.place.store.Caps().Remote
	send := r.Push
	if c, ok := r.(interface {
		PushChanged(context.Context, string, ...string) error
	}); ok {
		send = c.PushChanged
	}
	err := send(ctx, x.place.remote, kinds...)
	if err != nil && strings.Contains(err.Error(), "rejected") {
		return errors.Join(store.ErrMoved, err)
	}
	return err
}

// heads are an issue as the place has it now, and as it has it once what
// this clone adds is there.
type heads struct{ has, next placeHead }

// issue brings one issue to the same in the clone's file and in our copy of
// the place. had is what the note says; there and ours the versions of the
// place and of the copy.
func (x findingExchange) issue(ctx context.Context, id string, had placeHead, there, ours string) (h heads, added, got int, err error) {
	file, err := x.files.Read(ctx, id)
	if err != nil {
		return h, 0, 0, err
	}
	h.has = placeHead{Version: there, Seen: had.Seen}
	if there == "" { // the place was emptied, or is new
		h.has.Seen = nil
	}
	if there != "" && there != had.Version {
		p, err := x.load(ctx, store.Ref{Kind: findingKind, ID: id, Version: there})
		if err != nil {
			return h, 0, 0, err
		}
		var fresh []findingEntry
		for _, e := range p.entries {
			if slices.Contains(had.Seen, e.ID) || slices.ContainsFunc(file, func(f findingEntry) bool { return f.ID == e.ID }) {
				continue
			}
			yes, err := x.published(ctx, id, e)
			if err != nil {
				return h, 0, 0, err
			}
			if !yes {
				fresh = append(fresh, e)
			}
		}
		if len(fresh) > 0 {
			if err := x.files.Add(ctx, id, fresh...); err != nil {
				return h, 0, 0, err
			}
			file, got = append(file, fresh...), len(fresh)
		}
		h.has.Seen = slices.Sorted(maps.Keys(p.ids))
	}
	h.next = h.has
	var unsent []findingEntry
	for _, e := range file {
		if !slices.Contains(h.has.Seen, e.ID) {
			unsent = append(unsent, e)
		}
	}
	if len(unsent) == 0 || x.noSend {
		return h, 0, got, nil
	}
	// a send that was cut left them in our copy: they are not added twice
	c := placeIssue{}
	if ours != "" {
		if c, err = x.load(ctx, store.Ref{Kind: findingKind, ID: id, Version: ours}); err != nil {
			return h, 0, got, err
		}
	}
	h.next = placeHead{Version: ours, Seen: slices.Clone(h.has.Seen)}
	p := pack.Pack{Clock: c.clock + 1}
	for _, e := range unsent {
		h.next.Seen = append(h.next.Seen, e.ID)
		if c.ids[e.ID] {
			continue
		}
		data, err := json.Marshal(e)
		if err != nil {
			return h, 0, got, err
		}
		p.Ops = append(p.Ops, pack.Op{Kind: "entry", Author: string(e.Author), Time: e.Time.Unix(), Data: data})
	}
	slices.Sort(h.next.Seen)
	if len(p.Ops) > 0 {
		data, err := pack.Encode(p)
		if err != nil {
			return h, 0, got, err
		}
		if h.next.Version, err = x.place.store.Add(ctx, findingKind, id, data, ours); err != nil {
			return h, 0, got, err
		}
	}
	return h, len(unsent), got, nil
}

// load reads an entity of the place: its entries, or for the keys none. An
// entry that the cycle does not read is an error: the merge would go on
// without its finding.
func (x findingExchange) load(ctx context.Context, ref store.Ref) (placeIssue, error) {
	out := placeIssue{ids: map[string]bool{}}
	err := x.each(ctx, ref, func(clock uint64, op pack.Op) error {
		out.clock = max(out.clock, clock)
		if op.Kind != "entry" { // a later git-board's
			return nil
		}
		var e findingEntry
		if json.Unmarshal(op.Data, &e) != nil || !e.valid() {
			return errFindings{fmt.Errorf("a security finding of the issue %s in the private place does not read: update git-board", ref.ID[:7])}
		}
		if !out.ids[e.ID] {
			out.ids[e.ID], out.entries = true, append(out.entries, e)
		}
		return nil
	})
	return out, err
}

func (x findingExchange) each(ctx context.Context, ref store.Ref, do func(clock uint64, op pack.Op) error) error {
	return x.place.store.Load(ctx, []store.Ref{ref}, func(_ store.Ref, packs [][]byte, err error) error {
		if err != nil {
			return err
		}
		for _, data := range packs {
			p, err := pack.Decode(data)
			if err != nil {
				return errFindings{fmt.Errorf("the private place does not read: %w", err)}
			}
			if len(p.Ops) == 0 { // a merge
				if err := do(p.Clock, pack.Op{}); err != nil {
					return err
				}
			}
			for _, op := range p.Ops {
				if err := do(p.Clock, op); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// keys shares the keys that the imports are made with, so that the same
// scan on two machines gives the same findings. changed says the copy has
// one more to send.
func (x findingExchange) keys(ctx context.Context, note *placeNote, there, ours string) (changed bool, err error) {
	own, err := x.files.scanKey(ctx, false)
	if err != nil {
		return false, err
	}
	have := map[string]bool{}
	var clock uint64
	if ours != "" {
		err := x.each(ctx, store.Ref{Kind: findingKeyKind, ID: findingKeyID, Version: ours}, func(c uint64, op pack.Op) error {
			clock = max(clock, c)
			var k string
			if op.Kind == "key" && json.Unmarshal(op.Data, &k) == nil {
				if raw, err := hex.DecodeString(k); err == nil && len(raw) == 32 {
					have[k] = true
				}
			}
			return nil
		})
		if err != nil {
			return false, err
		}
	}
	for _, k := range note.Keys {
		have[k] = have[k] || false // known, and not in the place yet
	}
	if k := hex.EncodeToString(own); own != nil && !have[k] && !x.noSend {
		quoted, err := json.Marshal(k)
		if err != nil {
			return false, err
		}
		data, err := pack.Encode(pack.Pack{Clock: clock + 1, Ops: []pack.Op{{Kind: "key", Time: time.Now().Unix(), Data: quoted}}})
		if err != nil {
			return false, err
		}
		if ours, err = x.place.store.Add(ctx, findingKeyKind, findingKeyID, data, ours); err != nil {
			return false, err
		}
		have[k] = true
	}
	note.Keys = slices.Sorted(maps.Keys(have))
	return ours != there && !x.noSend, nil
}

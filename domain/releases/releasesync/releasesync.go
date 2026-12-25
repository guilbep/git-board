// Package releasesync is the releases' mapper on the sync engine
// (docs/rewrite/design.md, Sync).
//
// A push publishes ours to the forge. Each release tag whose commit has a
// record is the forge's release of that tag: made when missing, its notes
// and its yank kept the same, the files a cut built attached. A record
// with no notes leaves the forge's text as it is.
//
// A pull takes in (ADR 0024). Each release tag gets a named line on its
// commit's record, made when missing: cut when git-board cut it, forge
// when a forge has a release of it, tag otherwise. A forge's release
// brings its link, its account, its date, and its text when the record has
// no notes. A draft is taken in as nothing. After that the record wins:
// the forge never edits it.
//
// It reads git's tags as given. A forge release is found by its tag, so no
// sync record is kept: a second run finds what the first made.
package releasesync

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/guilbep/git-board/domain/releases"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/kernel"
	bsync "github.com/guilbep/git-board/sync"
)

// Book is where a pull takes the releases in: the release records.
type Book interface {
	For(ctx context.Context, commit string) (releases.Record, bool, error)
	Create(ctx context.Context, r releases.Record) (releases.Record, error)
	TakeNotes(ctx context.Context, id, notes string, from kernel.Origin) error
	Name(ctx context.Context, id string, n releases.Named) error
}

// Mapper publishes the release records on the forges that carry releases,
// and takes in the releases made there.
type Mapper struct {
	// Book takes the releases in on a pull. Nil takes nothing in.
	Book Book
	// PushTo tells whether a push publishes on the forge with this key.
	// Nil publishes on every forge.
	PushTo func(key string) bool
	// NoPush and NoPull leave that way out: a run of some parts only.
	NoPush, NoPull bool
	// Records are the release records, one per commit.
	Records func(ctx context.Context) ([]releases.Record, error)
	// Tags are the repository's release tags, newest first.
	Tags func(ctx context.Context) ([]releases.Tag, error)
	// Dry plans, and writes nothing: each write is heard as it would be.
	Dry bool
	// Did hears each write, by the forge's key: created, edited or
	// attached, and the tag. Nil hears nothing.
	Did func(key, what, tag string)
	// May is asked before a release is made or edited on a forge. False holds
	// it: nothing is written, and the next run finds it again, as each run
	// compares the two sides. Nil holds none.
	May func(Write) bool
	// Wrote hears each release made or edited, or that would be (Dry). Nil
	// hears nothing.
	Wrote func(Write)
	// Report counts the last run's writes.
	Report Report
	kept   []string // Publish's: the files the release had already
}

// Report is what a run wrote: on the forges, and here, the records named.
// Waiting counts the writes May held for a later run.
type Report struct{ Created, Edited, Attached, Named, Waiting int }

// Write is one write on a forge, as May and Wrote hear it: What is created
// or edited, Old and New the release's text.
type Write struct{ Forge, What, Tag, Old, New string }

var _ bsync.Mapper = (*Mapper)(nil)

func (m *Mapper) Kind() string { return releases.Kind.Name() }

// Carries tells whether the forge has releases.
func (m *Mapper) Carries(f forge.Forge) bool {
	_, ok := f.(forge.Releaser)
	return ok
}

// Run takes in when the way pulls, then publishes when it pushes.
func (m *Mapper) Run(ctx context.Context, _ *kernel.Board, way bsync.Way, fs []forge.Forge) error {
	m.Report = Report{}
	pulls, pushes := way.Pulls() && !m.NoPull && m.Book != nil, way.Pushes() && !m.NoPush
	if !pulls && !pushes {
		return nil
	}
	tags, err := m.Tags(ctx)
	if err != nil {
		return err
	}
	theirs := map[string][]forge.Release{} // by forge key
	for _, f := range fs {
		if theirs[f.Key()], err = f.(forge.Releaser).Releases(ctx); err != nil {
			return fmt.Errorf("%s: %w", f.Key(), err)
		}
	}
	if pulls {
		if err := m.takeIn(ctx, tags, fs, theirs); err != nil {
			return err
		}
	}
	if !pushes {
		return nil
	}
	recs, err := m.Records(ctx)
	if err != nil {
		return err
	}
	byCommit := map[string]releases.Record{}
	for _, r := range recs {
		byCommit[r.Commit] = r
	}
	for _, f := range fs {
		if m.PushTo != nil && !m.PushTo(f.Key()) {
			continue
		}
		rel := f.(forge.Releaser)
		theirs := theirs[f.Key()]
		for i := len(tags) - 1; i >= 0; i-- { // oldest first: the forge lists its newest first
			t := tags[i]
			r, ok := byCommit[t.Commit]
			if !ok {
				continue // a tag with no record yet: the runner's Reconcile makes it
			}
			if strings.TrimSpace(r.Notes) == "" { // the forge's text stands in, its yank line apart
				if j := slices.IndexFunc(theirs, func(x forge.Release) bool { return x.Tag == t.Name }); j >= 0 {
					r.Notes = strings.TrimSpace(theirs[j].Body)
					if r.Yanked != "" {
						r.Notes = strings.TrimSpace(strings.TrimPrefix(r.Notes, "**Yanked:** "+r.Yanked))
					}
				}
			}
			if err := m.publish(ctx, f.Key(), rel, theirs, Want(t, r), nil); err != nil {
				return fmt.Errorf("%s %s: %w", f.Key(), t.Name, err)
			}
		}
	}
	return nil
}

// Want is the forge release a tag and its record make: titled by the tag,
// a candidate a prerelease, its body the record's notes, a yank said
// first.
func Want(t releases.Tag, r releases.Record) forge.Release {
	body := strings.TrimSpace(r.Notes)
	if r.Yanked != "" {
		body = strings.TrimSpace("**Yanked:** " + r.Yanked + "\n\n" + body)
	}
	return forge.Release{Tag: t.Name, Name: t.Name, Body: body, Prerelease: t.Version.RC != 0}
}

// Publish makes, or brings up to date, the forge's release of want.Tag,
// and attaches the files it lacks, by their base names: what a cut does
// once its binaries are built. Kept are the files the release had
// already, left as they were there: not the ones given. A forge that
// serves its files has each read once, its sha256 kept (ADR 0024); one
// that can't be read keeps "".
func Publish(ctx context.Context, f forge.Releaser, want forge.Release, files []string) (kept []releases.Asset, err error) {
	theirs, err := f.Releases(ctx)
	if err != nil {
		return nil, err
	}
	m := &Mapper{}
	if err = m.publish(ctx, "", f, theirs, want, files); err != nil {
		return nil, err
	}
	i := slices.IndexFunc(theirs, func(r forge.Release) bool { return r.Tag == want.Tag })
	for _, name := range m.kept {
		a := releases.Asset{Name: name}
		if d, ok := f.(forge.Downloader); ok && i >= 0 {
			if j := slices.IndexFunc(theirs[i].Files, func(x forge.ReleaseFile) bool { return x.Name == name }); j >= 0 {
				if data, err := d.Download(ctx, theirs[i].Files[j]); err == nil {
					sum := sha256.Sum256(data)
					a.SHA256 = hex.EncodeToString(sum[:])
				}
			}
		}
		kept = append(kept, a)
	}
	return kept, nil
}

// publish makes or edits want on f, given its releases there, and
// attaches files.
func (m *Mapper) publish(ctx context.Context, key string, f forge.Releaser, theirs []forge.Release, want forge.Release, files []string) error {
	did := func(what string) {
		if m.Did != nil {
			m.Did(key, what, want.Tag)
		}
	}
	i := slices.IndexFunc(theirs, func(r forge.Release) bool { return r.Tag == want.Tag })
	if i >= 0 && want.Body == "" { // a record with no notes never erases the forge's text (ADR 0024)
		want.Body = strings.TrimSpace(theirs[i].Body)
	}
	w := Write{Forge: key, What: "created", Tag: want.Tag, New: want.Body}
	if i >= 0 {
		w.What, w.Old = "edited", strings.TrimSpace(theirs[i].Body)
	}
	if m.May != nil && (i < 0 || !same(theirs[i], want)) && !m.May(w) {
		m.Report.Waiting++
		return nil
	}
	wrote := func() {
		if m.Wrote != nil {
			m.Wrote(w)
		}
	}
	var got forge.Release
	switch {
	case i < 0:
		m.Report.Created++
		did("created")
		if m.Dry {
			wrote()
			return nil
		}
		var err error
		if got, err = f.CreateRelease(ctx, want); err != nil {
			return err
		}
		wrote()
	case same(theirs[i], want):
		got = theirs[i]
	default:
		got = theirs[i]
		m.Report.Edited++
		did("edited")
		if !m.Dry {
			if err := f.EditRelease(ctx, got.ID, want); err != nil {
				return err
			}
		}
		wrote()
	}
	for _, file := range files {
		name := filepath.Base(file)
		if slices.Contains(got.Assets, name) {
			m.kept = append(m.kept, name)
			continue
		}
		m.Report.Attached++
		did("attached")
		if m.Dry {
			continue
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		if err := f.Attach(ctx, got.ID, name, data); err != nil {
			return err
		}
	}
	return nil
}

// same tells whether a forge release says what want does: GitLab keeps no
// prerelease, so a release there that isn't one says the same.
func same(have, want forge.Release) bool {
	return cmp.Or(have.Name, have.Tag) == want.Name && strings.TrimSpace(have.Body) == want.Body &&
		(have.Prerelease == want.Prerelease || !have.Prerelease && have.ID == have.Tag)
}

// takeIn names each release tag on its commit's record, oldest first,
// making the record when missing (see the package's doc).
func (m *Mapper) takeIn(ctx context.Context, tags []releases.Tag, fs []forge.Forge, theirs map[string][]forge.Release) error {
	for i := len(tags) - 1; i >= 0; i-- {
		t := tags[i]
		n, body := releases.Named{Tag: t.Name, Source: releases.SourceTag}, ""
		if t.Cut() {
			n.Source = releases.SourceCut
		} else {
			for _, f := range fs {
				j := slices.IndexFunc(theirs[f.Key()], func(r forge.Release) bool { return r.Tag == t.Name && !r.Draft })
				if j < 0 {
					continue
				}
				r := theirs[f.Key()][j]
				n = releases.Named{Tag: t.Name, Source: releases.SourceForge, Forge: f.Key(), URL: r.URL, Author: r.Author}
				if !r.Date.IsZero() {
					n.Date = r.Date.Unix()
				}
				body = strings.TrimSpace(r.Body)
				break
			}
		}
		rec, ok, err := m.Book.For(ctx, t.Commit)
		if err != nil {
			return err
		}
		if ok && slices.ContainsFunc(rec.Named, func(x releases.Named) bool {
			return x.Tag == t.Name && (x.Source != releases.SourceTag || n.Source == releases.SourceTag)
		}) {
			continue // named: only a forge's release made later adds to a plain tag's line
		}
		m.Report.Named++
		if m.Did != nil {
			m.Did("", "named "+n.Source, t.Name)
		}
		if m.Dry {
			continue
		}
		if !ok {
			if rec, err = m.Book.Create(ctx, releases.Record{Commit: t.Commit, Previous: releases.Previous(tags, t)}); err != nil {
				return fmt.Errorf("%s: %w", t.Name, err)
			}
		}
		if err := m.Book.Name(ctx, rec.ID, n); err != nil {
			return fmt.Errorf("%s: %w", t.Name, err)
		}
		if body != "" && strings.TrimSpace(rec.Notes) == "" {
			if err := m.Book.TakeNotes(ctx, rec.ID, body, kernel.Origin{Forge: n.Forge, Event: "release:" + t.Name}); err != nil {
				return fmt.Errorf("%s: %w", t.Name, err)
			}
		}
	}
	return nil
}

package releases

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/guilbep/git-board/domain/people"
	"github.com/guilbep/git-board/kernel"
)

// A release's page, kept as an entity of the release kind, in
// refs/board/release/<id>: one record per released commit, frozen at
// creation but for its notes, comments and yank. Its names are the tags
// on its commit, read from git, never stored (data-model.md, Releases).

// Artifact is an image a release shipped, by digest.
type Artifact struct {
	Image    string `json:"image"`
	Registry string `json:"registry"`
	Digest   string `json:"digest"`
}

// ChartArtifact is the Helm chart a release shipped.
type ChartArtifact struct {
	Version string `json:"version"`
	Digest  string `json:"digest"`
}

// Comment is a comment on a release.
type Comment struct {
	Author  string    `json:"author"`
	Message string    `json:"message"`
	Date    time.Time `json:"date"`
}

// Asset is an archive published with a release: its name and sha256, as
// checksums.txt has them.
type Asset struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
}

// Named says how a tag on the record's commit came to exist (ADR 0024):
// Source is SourceCut, SourceForge or SourceTag. A forge's release adds
// where it is, and its author and date there.
type Named struct {
	Tag    string `json:"tag"`
	Source string `json:"source"`
	Forge  string `json:"forge,omitempty"`  // the forge's project key
	URL    string `json:"url,omitempty"`    // the forge's release page
	Author string `json:"author,omitempty"` // the forge account, by login
	Date   int64  `json:"date,omitempty"`   // unix seconds, as the forge has it
}

// How a tag came to exist.
const (
	SourceCut   = "cut"   // git-board cut it
	SourceForge = "forge" // a person made its release on a forge's page
	SourceTag   = "tag"   // a tag pushed, nothing more
)

// Published says that one artifact is at one place (ADR 0024).
type Published struct {
	Type    string `json:"type"` // image, chart, archive, npm, pypi, ...
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
	Digest  string `json:"digest,omitempty"`
	Place   string `json:"place"` // a registry, "forge", "chart"
	URL     string `json:"url,omitempty"`
	Built   bool   `json:"built,omitempty"` // git-board built it from the commit
	// Sigs are the signatures of the line, one per writer: the latest of each.
	Sigs []Signature `json:"sigs,omitempty"`
}

// Signature is one writer's signature of a published line (ADR 0024,
// section 7), over Payload: nothing in it names its signer, the signers
// file does (proof.VerifyAs).
type Signature struct {
	By    string `json:"by"` // the operation's author, a person's id
	Sig   string `json:"sig"`
	Built bool   `json:"built,omitempty"` // the signer built the artifact from the commit
	// Signer is who signed, as the signers file names it: never stored,
	// set by who verifies (app's Vouched), "" while no one has.
	Signer string `json:"signer,omitempty"`
}

// Payload is what a signature of the line signs: the record's commit, the
// line's type, name, version, digest and place, and whether the signer
// built it. A line with no digest says nothing a signature can vouch for,
// and a field holding a newline could read as another line: both are
// refused.
func (p Published) Payload(commit string, built bool) ([]byte, error) {
	if p.Digest == "" {
		return nil, fmt.Errorf("%s at %s has no digest to sign", p.Name, p.Place)
	}
	fields := []string{"commit " + commit, "type " + p.Type, "name " + p.Name, "version " + p.Version, "digest " + p.Digest, "place " + p.Place, fmt.Sprintf("built %t", built)}
	for _, f := range fields {
		if strings.ContainsAny(f, "\n\r") {
			return nil, fmt.Errorf("%s at %s: a line break in %q", p.Name, p.Place, f)
		}
	}
	return []byte("git-board-release/v1\n" + strings.Join(fields, "\n") + "\n"), nil
}

// Scan is what a scanner found in an image of the release, counted by
// severity (ADR 0024, section 8): the findings that have a fix. A cut
// scans each image by digest, built or reused, so the counts are of the
// day of the cut, and a later scan of the digest replaces them.
type Scan struct {
	Image  string         `json:"image"`
	Digest string         `json:"digest"`
	Tool   string         `json:"tool"` // trivy
	Counts map[string]int `json:"counts"`
	At     int64          `json:"at"` // unix seconds, as the scanning clone's clock had it
}

// Record is a release's page, as surfaces show it: its people by name.
type Record struct {
	ID        string        `json:"id"`
	Commit    string        `json:"commit"`
	Previous  string        `json:"previous"` // the previous final's tag
	Artifacts []Artifact    `json:"artifacts"`
	Chart     ChartArtifact `json:"chart"`
	Assets    []Asset       `json:"assets"` // the archives published with its tag
	Notes     string        `json:"notes"`
	Comments  []Comment     `json:"comments"`
	Yanked    string        `json:"yanked"`  // the reason, "" when not
	Author    string        `json:"author"`  // the creating person's name
	Created   time.Time     `json:"created"` // as its author's clock had it
	Named     []Named       `json:"named"`
	Published []Published   `json:"published"` // the create's artifacts, chart and assets first
	Scans     []Scan        `json:"scans"`     // the latest of each image's digest
}

// State is a release's state, and its row: few, small, read whole from
// the datastore (Records), not through the view. Its
// people are ids, named when read (Record).
type State struct {
	ID        kernel.ID     `json:"id"`
	Commit    string        `json:"commit"`
	Previous  string        `json:"previous,omitempty"`
	Artifacts []Artifact    `json:"artifacts,omitempty"`
	Chart     ChartArtifact `json:"chart,omitzero"`
	Assets    []Asset       `json:"assets,omitempty"`
	Notes     string        `json:"notes,omitempty"`
	Comments  []Said        `json:"comments,omitempty"`
	Yanked    string        `json:"yanked,omitempty"`
	Author    kernel.ID     `json:"author,omitempty"`
	Created   int64         `json:"created"`
	Named     []Named       `json:"named,omitempty"`
	Published []Published   `json:"published,omitempty"` // the operations', not the create's
	Scans     []Scan        `json:"scans,omitempty"`
	made      bool
}

// Said is a comment as the state keeps it.
type Said struct {
	Author  kernel.ID `json:"author"`
	Message string    `json:"message"`
	Time    int64     `json:"time"`
}

// Data is the union of the record operations' fields: an operation's
// payload, as the spec's data model writes it.
type Data struct {
	Commit    string        `json:"commit,omitempty"`
	Previous  string        `json:"previous,omitempty"`
	Artifacts []Artifact    `json:"artifacts,omitempty"`
	Chart     ChartArtifact `json:"chart,omitzero"`
	Assets    []Asset       `json:"assets,omitempty"`
	Notes     string        `json:"notes,omitempty"`
	Message   string        `json:"message,omitempty"`
	Reason    string        `json:"reason,omitempty"`
	// named
	Tag    string `json:"tag,omitempty"`
	Source string `json:"source,omitempty"`
	Forge  string `json:"forge,omitempty"`
	URL    string `json:"url,omitempty"`
	By     string `json:"author,omitempty"` // the forge account
	Date   int64  `json:"date,omitempty"`
	// published
	Type    string `json:"type,omitempty"`
	Name    string `json:"name,omitempty"`
	Version string `json:"version,omitempty"`
	Digest  string `json:"digest,omitempty"`
	Place   string `json:"place,omitempty"`
	Built   bool   `json:"built,omitempty"`
	Sig     string `json:"sig,omitempty"` // the author's signature of the line
	// scanned: of the image name at digest
	Tool   string         `json:"tool,omitempty"`
	Counts map[string]int `json:"counts,omitempty"`
}

// Kind is the release kind.
var Kind = kernel.Define(kernel.Spec[State, State]{
	Name:  "release",
	Rev:   4, // 2: an unknown operation is skipped; 3: named and published; 4: a published line's signatures, and scanned (ADR 0024)
	New:   func(id kernel.ID) State { return State{ID: id} },
	Apply: apply,
	Index: func(s *State) kernel.Doc[State] {
		return kernel.Doc[State]{Row: *s, Terms: []string{"commit:" + s.Commit}, Created: s.Created, Updated: s.Created}
	},
})

// ErrBad is an operation no release folds.
var ErrBad = errors.New("releases: bad operation")

// known are the operations this git-board writes and folds.
var known = map[string]bool{"create": true, "set-notes": true, "comment": true, "yank": true, "named": true, "published": true, "scanned": true}

// apply folds one operation (data-model.md, Releases). An operation it
// doesn't know, after the create, is skipped: a newer git-board wrote it,
// and this one still reads the release (ADR 0024). Service never writes
// one.
func apply(s *State, e kernel.Entry) error {
	if s.made && !known[e.Kind] {
		return nil
	}
	if !s.made != (e.Kind == "create") {
		return fmt.Errorf("%w: release %s: operation %s is %q, and only the first is a create", ErrBad, s.ID, e.ID, e.Kind)
	}
	var d Data
	if len(e.Data) > 0 {
		if err := json.Unmarshal(e.Data, &d); err != nil {
			return fmt.Errorf("release %s, operation %s: %w", s.ID, e.ID, err)
		}
	}
	switch e.Kind {
	case "create":
		if d.Commit == "" {
			return fmt.Errorf("%w: release %s: a record needs its commit", ErrBad, s.ID)
		}
		s.made = true
		s.Commit, s.Previous, s.Artifacts, s.Chart, s.Assets = d.Commit, d.Previous, d.Artifacts, d.Chart, d.Assets
		s.Author, s.Created = kernel.ID(e.Author), e.Time
	case "set-notes":
		s.Notes = d.Notes
	case "comment":
		if d.Message == "" {
			return fmt.Errorf("%w: release %s, operation %s: an empty comment", ErrBad, s.ID, e.ID)
		}
		s.Comments = append(s.Comments, Said{Author: kernel.ID(e.Author), Message: d.Message, Time: e.Time})
	case "yank":
		if d.Reason == "" {
			return fmt.Errorf("%w: release %s, operation %s: a yank needs its reason", ErrBad, s.ID, e.ID)
		}
		s.Yanked = d.Reason
	case "named":
		n := Named{Tag: d.Tag, Source: d.Source, Forge: d.Forge, URL: d.URL, Author: d.By, Date: d.Date}
		switch {
		case n.Tag == "" || n.Source != SourceCut && n.Source != SourceForge && n.Source != SourceTag:
			return fmt.Errorf("%w: release %s, operation %s: named needs a tag and a source of cut, forge or tag", ErrBad, s.ID, e.ID)
		case n.Source == SourceForge && n.Forge == "":
			return fmt.Errorf("%w: release %s, operation %s: a forge's release names its forge", ErrBad, s.ID, e.ID)
		case !slices.ContainsFunc(s.Named, func(x Named) bool { return x.Tag == n.Tag && x.Source == n.Source }):
			s.Named = append(s.Named, n)
		}
	case "published":
		p := Published{Type: d.Type, Name: d.Name, Version: d.Version, Digest: d.Digest, Place: d.Place, URL: d.URL, Built: d.Built}
		switch {
		case p.Type == "" || p.Name == "" || p.Place == "":
			return fmt.Errorf("%w: release %s, operation %s: published needs a type, a name and a place", ErrBad, s.ID, e.ID)
		default:
			i := slices.IndexFunc(s.Published, p.same)
			if i < 0 {
				s.Published, i = append(s.Published, p), len(s.Published)
			}
			if d.Sig != "" { // a second writer of one line adds its signature
				sig := Signature{By: e.Author, Sig: d.Sig, Built: d.Built}
				sigs := slices.DeleteFunc(slices.Clone(s.Published[i].Sigs), func(x Signature) bool { return x.By == sig.By })
				s.Published[i].Sigs = append(sigs, sig)
			}
		}
	case "scanned":
		sc := Scan{Image: d.Name, Digest: d.Digest, Tool: d.Tool, Counts: d.Counts, At: e.Time}
		if sc.Image == "" || sc.Digest == "" || sc.Tool == "" {
			return fmt.Errorf("%w: release %s, operation %s: scanned needs an image, its digest and a tool", ErrBad, s.ID, e.ID)
		}
		scans := slices.DeleteFunc(slices.Clone(s.Scans), func(x Scan) bool { return x.Image == sc.Image && x.Digest == sc.Digest })
		s.Scans = append(scans, sc)
	}
	return nil
}

// same tells whether p and x say one artifact is at one place with one
// digest: two digests of one artifact are two lines, both kept.
func (p Published) same(x Published) bool {
	return p.Type == x.Type && p.Name == x.Name && p.Version == x.Version && p.Digest == x.Digest && p.Place == x.Place
}

// published is the create's artifacts, chart and assets as published
// lines, signed as the operations sign them, then the operations'.
func (s State) published() []Published {
	var out []Published
	for _, a := range s.Artifacts {
		out = append(out, Published{Type: "image", Name: a.Image, Digest: a.Digest, Place: a.Registry})
	}
	if s.Chart.Digest != "" {
		out = append(out, Published{Type: "chart", Name: "chart", Version: s.Chart.Version, Digest: s.Chart.Digest, Place: "chart"})
	}
	for _, a := range s.Assets {
		d := ""
		if a.SHA256 != "" {
			d = "sha256:" + a.SHA256
		}
		out = append(out, Published{Type: "archive", Name: a.Name, Digest: d, Place: "forge", Built: true}) // only a cut writes assets
	}
	for _, p := range s.Published {
		if i := slices.IndexFunc(out, p.same); i >= 0 {
			out[i].Sigs = p.Sigs
		} else {
			out = append(out, p)
		}
	}
	return out
}

// Service reads and writes the release records.
type Service struct {
	Board *kernel.Board
	Me    kernel.ID // who writes; "" refuses every write (people.ErrNoMe)
}

// Records is the records, one per commit, newest first. A second record
// for a commit, made on another clone before the two met, never shows: the
// one whose id sorts first is the commit's.
func (s *Service) Records(ctx context.Context) ([]Record, error) {
	type folded struct {
		id  kernel.ID
		st  State
		err error
	}
	var mu sync.Mutex
	var all []folded
	err := Kind.Logs(ctx, s.Board, func(id kernel.ID, log []kernel.Entry, err error) {
		var st State
		if err == nil {
			st, err = Kind.Fold(id, log)
		}
		mu.Lock()
		all = append(all, folded{id, st, err})
		mu.Unlock()
	})
	if err != nil {
		return nil, fmt.Errorf("reading the releases: %w", err)
	}
	slices.SortFunc(all, func(x, y folded) int { return cmp.Compare(x.id, y.id) })
	for _, f := range all {
		if f.err != nil {
			return nil, fmt.Errorf("reading the releases: %w", f.err)
		}
	}
	dir, err := people.Read(ctx, s.Board, people.None)
	if err != nil {
		return nil, fmt.Errorf("reading the releases: %w", err)
	}
	byCommit := map[string]Record{}
	for _, f := range all { // sorted: the first of a commit counts
		if _, ok := byCommit[f.st.Commit]; !ok {
			byCommit[f.st.Commit] = record(f.st, dir)
		}
	}
	return slices.SortedFunc(maps.Values(byCommit), func(x, y Record) int {
		return cmp.Or(y.Created.Compare(x.Created), cmp.Compare(x.ID, y.ID))
	}), nil
}

// record is a state as surfaces show it.
func record(s State, dir people.Directory) Record {
	r := Record{ID: string(s.ID), Commit: s.Commit, Previous: s.Previous, Artifacts: s.Artifacts, Chart: s.Chart,
		Assets: s.Assets, Notes: s.Notes, Yanked: s.Yanked, Created: time.Unix(s.Created, 0),
		Named: slices.Clone(s.Named), Published: s.published(), Scans: slices.Clone(s.Scans)}
	if s.Author != "" {
		r.Author = dir.Who(s.Author).Name
	}
	for _, c := range s.Comments {
		r.Comments = append(r.Comments, Comment{Author: dir.Who(c.Author).Name, Message: c.Message, Date: time.Unix(c.Time, 0)})
	}
	return r
}

// For is commit's record; ok is false while it has none.
func (s *Service) For(ctx context.Context, commit string) (r Record, ok bool, err error) {
	rs, err := s.Records(ctx)
	if i := slices.IndexFunc(rs, func(x Record) bool { return x.Commit == commit }); i >= 0 {
		return rs[i], true, nil
	}
	return Record{}, false, err
}

// Create records r's commit, previous, artifacts, chart and assets, by
// Me; the rest is the other operations'. A commit that has a record
// already keeps it, and it is returned.
func (s *Service) Create(ctx context.Context, r Record) (Record, error) {
	if r.Commit == "" {
		return Record{}, errors.New("a release record needs its commit")
	}
	if got, ok, err := s.For(ctx, r.Commit); ok || err != nil {
		return got, err
	}
	if s.Me == "" {
		return Record{}, people.ErrNoMe
	}
	if _, err := Kind.Create(ctx, s.Board, "", s.op("create", Data{Commit: r.Commit, Previous: r.Previous, Artifacts: r.Artifacts, Chart: r.Chart, Assets: r.Assets})); err != nil {
		return Record{}, fmt.Errorf("recording the release of %s: %w", r.Commit, err)
	}
	got, _, err := s.For(ctx, r.Commit)
	return got, err
}

// SetNotes replaces the notes of the record with this id.
func (s *Service) SetNotes(ctx context.Context, id, notes string) error {
	return s.edit(ctx, id, s.op("set-notes", Data{Notes: notes}))
}

// TakeNotes replaces the notes of the record with this id with the text of
// a forge's release: the operation's origin says which, so a push of the
// board publishes nothing private (sync.md, Nothing private published).
func (s *Service) TakeNotes(ctx context.Context, id, notes string, from kernel.Origin) error {
	op := s.op("set-notes", Data{Notes: notes})
	op.Origin = &from
	return s.edit(ctx, id, op)
}

// Comment comments on the record with this id.
func (s *Service) Comment(ctx context.Context, id, message string) error {
	if message == "" {
		return errors.New("an empty comment")
	}
	return s.edit(ctx, id, s.op("comment", Data{Message: message}))
}

// Name records how a tag on the commit of the record with this id came to
// exist. A line the record has already writes nothing.
func (s *Service) Name(ctx context.Context, id string, n Named) error {
	r, err := s.byID(ctx, id)
	if err != nil || slices.ContainsFunc(r.Named, func(x Named) bool { return x.Tag == n.Tag && x.Source == n.Source }) {
		return err
	}
	op := s.op("named", Data{Tag: n.Tag, Source: n.Source, Forge: n.Forge, URL: n.URL, By: n.Author, Date: n.Date})
	if n.Source == SourceForge {
		op.Origin = &kernel.Origin{Forge: n.Forge, Event: "release:" + n.Tag}
	}
	return s.edit(ctx, id, op)
}

// Publish records that one artifact of the record with this id is at one
// place, with p's first signature when it has one: Me's. A line the
// record has already writes nothing, unless it brings Me's signature to a
// line Me hasn't signed: a signature differs at each signing, so it is
// never what tells two apart.
func (s *Service) Publish(ctx context.Context, id string, p Published) error {
	r, err := s.byID(ctx, id)
	if err != nil {
		return err
	}
	sig := ""
	if len(p.Sigs) > 0 {
		sig = p.Sigs[0].Sig
	}
	if i := slices.IndexFunc(r.Published, p.same); i >= 0 &&
		(sig == "" || slices.ContainsFunc(r.Published[i].Sigs, func(x Signature) bool { return x.By == string(s.Me) })) {
		return nil
	}
	return s.edit(ctx, id, s.op("published", Data{Type: p.Type, Name: p.Name, Version: p.Version, Digest: p.Digest, Place: p.Place, URL: p.URL, Built: p.Built, Sig: sig}))
}

// Scanned records what a scan of an image of the record with this id
// found. The counts the record has already for that digest write nothing.
func (s *Service) Scanned(ctx context.Context, id string, sc Scan) error {
	r, err := s.byID(ctx, id)
	if err != nil || slices.ContainsFunc(r.Scans, func(x Scan) bool {
		return x.Image == sc.Image && x.Digest == sc.Digest && x.Tool == sc.Tool && maps.Equal(x.Counts, sc.Counts)
	}) {
		return err
	}
	return s.edit(ctx, id, s.op("scanned", Data{Name: sc.Image, Digest: sc.Digest, Tool: sc.Tool, Counts: sc.Counts}))
}

// byID is the record with this id, as shown: an error if none is.
func (s *Service) byID(ctx context.Context, id string) (Record, error) {
	rs, err := s.Records(ctx)
	if err != nil {
		return Record{}, err
	}
	if i := slices.IndexFunc(rs, func(r Record) bool { return r.ID == id }); i >= 0 {
		return rs[i], nil
	}
	return Record{}, fmt.Errorf("no release record %s", id)
}

// Yank marks the record with this id yanked, for reason.
func (s *Service) Yank(ctx context.Context, id, reason string) error {
	if reason == "" {
		return errors.New("a yank needs its reason")
	}
	return s.edit(ctx, id, s.op("yank", Data{Reason: reason}))
}

func (s *Service) op(kind string, d Data) kernel.Op {
	raw, _ := json.Marshal(d)
	return kernel.Op{Kind: kind, Author: string(s.Me), Time: time.Now().Unix(), Data: raw}
}

// edit appends op to the record with this id, as Me.
func (s *Service) edit(ctx context.Context, id string, op kernel.Op) error {
	if s.Me == "" {
		return people.ErrNoMe
	}
	if !known[op.Kind] {
		return fmt.Errorf("%w: release %s: unknown operation %q", ErrBad, id, op.Kind)
	}
	_, err := Kind.Do(ctx, s.Board, kernel.ID(id), func(kernel.Entity[State]) ([]kernel.Op, error) { return []kernel.Op{op}, nil })
	if err != nil {
		return fmt.Errorf("editing release %s: %w", id, err)
	}
	return nil
}

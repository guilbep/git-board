package releasesync

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"crypto/sha256"
	"encoding/hex"
	"github.com/guilbep/git-board/domain/releases"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/fake"
	"github.com/guilbep/git-board/kernel"
	bsync "github.com/guilbep/git-board/sync"
)

// flat is a forge without releases.
type flat struct{ forge.Forge }

func tag(name, commit string) releases.Tag {
	v, _ := releases.ParseTag(name)
	return releases.Tag{Name: name, Commit: commit, Version: v}
}

// A push publishes each recorded tag, once: a second run writes nothing,
// a notes edit or a yank is an edit, a tag without a record waits, and a
// forge without releases is never asked. A pull writes nothing.
func TestPublishesTheRecords(t *testing.T) {
	t.Parallel()
	f := fake.New("example.com/p")
	recs := []releases.Record{{ID: "r1", Commit: "c1", Notes: "First.\n"}, {ID: "r2", Commit: "c2", Notes: "Second."}}
	tags := []releases.Tag{tag("v0.3.0", "c3"), tag("v0.2.0", "c2"), tag("v0.2.0-rc.1", "c2"), tag("v0.1.0", "c1")}
	var heard []string
	m := &Mapper{
		Records: func(context.Context) ([]releases.Record, error) { return recs, nil },
		Tags:    func(context.Context) ([]releases.Tag, error) { return tags, nil },
		Did:     func(key, what, tag string) { heard = append(heard, what+" "+tag) },
	}
	run := func(way bsync.Way) {
		t.Helper()
		if err := bsync.Run(t.Context(), nil, way, []forge.Forge{flat{f}, f}, m); err != nil {
			t.Fatal(err)
		}
	}
	run(bsync.Pull)
	if len(heard) != 0 {
		t.Fatalf("a pull wrote %v", heard)
	}
	run(bsync.Push)
	if want := []string{"created v0.1.0", "created v0.2.0-rc.1", "created v0.2.0"}; !slices.Equal(heard, want) {
		t.Fatalf("heard %v, want %v", heard, want)
	}
	rs, _ := f.Releases(t.Context())
	if len(rs) != 3 || rs[0].Tag != "v0.2.0" || rs[0].Body != "Second." || rs[0].Prerelease || !rs[1].Prerelease || rs[2].Body != "First." {
		t.Errorf("releases = %+v", rs)
	}
	heard = nil
	run(bsync.Both)
	if len(heard) != 0 {
		t.Fatalf("a second run wrote %v", heard)
	}
	recs[0].Yanked = "breaks the export"
	run(bsync.Push)
	if want := []string{"edited v0.1.0"}; !slices.Equal(heard, want) {
		t.Fatalf("heard %v, want %v", heard, want)
	}
	rs, _ = f.Releases(t.Context())
	if rs[2].Body != "**Yanked:** breaks the export\n\nFirst." {
		t.Errorf("yanked body %q", rs[2].Body)
	}
}

// A dry run hears what it would write, and writes nothing.
func TestDry(t *testing.T) {
	t.Parallel()
	f := fake.New("example.com/p")
	var heard []string
	m := &Mapper{Dry: true,
		Records: func(context.Context) ([]releases.Record, error) { return []releases.Record{{Commit: "c1"}}, nil },
		Tags:    func(context.Context) ([]releases.Tag, error) { return []releases.Tag{tag("v1.0.0", "c1")}, nil },
		Did:     func(key, what, tag string) { heard = append(heard, what) },
	}
	if err := m.Run(t.Context(), nil, bsync.Push, []forge.Forge{f}); err != nil {
		t.Fatal(err)
	}
	if rs, _ := f.Releases(t.Context()); len(rs) != 0 || !slices.Equal(heard, []string{"created"}) || m.Report.Created != 1 {
		t.Errorf("releases %+v, heard %v, report %+v", rs, heard, m.Report)
	}
}

// Publish makes the release and attaches the files it lacks; again, it
// attaches none twice.
func TestPublishAttaches(t *testing.T) {
	t.Parallel()
	f := fake.New("example.com/p")
	dir := t.TempDir()
	var files []string
	for _, n := range []string{"app_linux_amd64.tar.gz", "checksums.txt"} {
		p := filepath.Join(dir, n)
		if err := os.WriteFile(p, []byte(n), 0o644); err != nil {
			t.Fatal(err)
		}
		files = append(files, p)
	}
	want := forge.Release{Tag: "v1.0.0", Name: "v1.0.0", Body: "notes"}
	for i := range 2 { // the second keeps what the first attached
		kept, err := Publish(t.Context(), f, want, files)
		if err != nil {
			t.Fatal(err)
		}
		if i == 1 && !slices.Equal(kept, []releases.Asset{{Name: "app_linux_amd64.tar.gz", SHA256: sha(t, files[0])}, {Name: "checksums.txt", SHA256: sha(t, files[1])}}) || i == 0 && kept != nil {
			t.Errorf("run %d kept %v", i, kept)
		}
	}
	rs, _ := f.Releases(t.Context())
	if len(rs) != 1 || !slices.Equal(rs[0].Assets, []string{"app_linux_amd64.tar.gz", "checksums.txt"}) {
		t.Errorf("releases %+v", rs)
	}
	if b, _ := f.File("v1.0.0", "checksums.txt"); string(b) != "checksums.txt" {
		t.Errorf("file %q", b)
	}
}

// A record with no notes never erases the text of the forge's release: a
// release made on the forge's page keeps it. A yank is said above that text,
// once, and notes the record gains replace the text.
func TestEmptyNotesKeepTheForgeText(t *testing.T) {
	t.Parallel()
	f := fake.New("example.com/p")
	if _, err := f.CreateRelease(t.Context(), forge.Release{Tag: "v0.13.0", Name: "v0.13.0", Body: "Written on the forge."}); err != nil {
		t.Fatal(err)
	}
	recs := []releases.Record{{ID: "r1", Commit: "c1"}}
	var heard []string
	m := &Mapper{
		Records: func(context.Context) ([]releases.Record, error) { return recs, nil },
		Tags:    func(context.Context) ([]releases.Tag, error) { return []releases.Tag{tag("v0.13.0", "c1")}, nil },
		Did:     func(key, what, tag string) { heard = append(heard, what) },
	}
	body := func() string {
		t.Helper()
		if err := m.Run(t.Context(), nil, bsync.Push, []forge.Forge{f}); err != nil {
			t.Fatal(err)
		}
		rs, _ := f.Releases(t.Context())
		return rs[0].Body
	}
	if got := body(); got != "Written on the forge." || len(heard) != 0 {
		t.Fatalf("body %q, heard %v", got, heard)
	}
	recs[0].Yanked = "no archives"
	for range 2 { // said once, however many runs
		if got := body(); got != "**Yanked:** no archives\n\nWritten on the forge." {
			t.Errorf("yanked body %q", got)
		}
	}
	recs[0].Yanked, recs[0].Notes = "", "From the record."
	if got := body(); got != "From the record." {
		t.Errorf("body %q", got)
	}
}

// book is a Book in memory.
type book struct {
	recs   []releases.Record
	writes int
}

func (b *book) For(_ context.Context, commit string) (releases.Record, bool, error) {
	for _, r := range b.recs {
		if r.Commit == commit {
			return r, true, nil
		}
	}
	return releases.Record{}, false, nil
}

func (b *book) Create(_ context.Context, r releases.Record) (releases.Record, error) {
	b.writes++
	r.ID = "r" + r.Commit
	b.recs = append(b.recs, r)
	return r, nil
}

func (b *book) at(id string) *releases.Record {
	for i := range b.recs {
		if b.recs[i].ID == id {
			return &b.recs[i]
		}
	}
	panic("no record " + id)
}

func (b *book) TakeNotes(_ context.Context, id, notes string, from kernel.Origin) error {
	if from.Forge == "" {
		panic("text from no forge")
	}
	b.writes++
	b.at(id).Notes = notes
	return nil
}

func (b *book) Name(_ context.Context, id string, n releases.Named) error {
	b.writes++
	r := b.at(id)
	r.Named = append(r.Named, n)
	return nil
}

func (b *book) Records(context.Context) ([]releases.Record, error) { return b.recs, nil }

// A pull names each release tag on its commit's record: a cut's tag cut,
// a release made on the forge's page forge, with its link, account, date
// and text, and a plain tag tag. A draft is no release. A record's own
// notes stay. A second pull writes nothing; a release made later on the
// forge's page is still taken in.
func TestPullTakesIn(t *testing.T) {
	t.Parallel()
	f := fake.New("example.com/p")
	when := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	for _, r := range []forge.Release{
		{Tag: "v0.13.0", Name: "v0.13.0", Body: "Written on the forge.\n", Author: "guilbep", Date: when},
		{Tag: "v0.12.0", Name: "v0.12.0", Body: "Published by the cut."},
		{Tag: "v0.11.0", Name: "v0.11.0", Body: "Not out yet.", Draft: true},
		{Tag: "v0.10.0", Name: "v0.10.0", Body: "Forge text."},
	} {
		if _, err := f.CreateRelease(t.Context(), r); err != nil {
			t.Fatal(err)
		}
	}
	cut := tag("v0.12.0", "c12")
	cut.Message = "v0.12.0" + releases.Mark
	tags := []releases.Tag{tag("v0.14.0", "c14"), tag("v0.13.0", "c13"), cut, tag("v0.11.0", "c11"), tag("v0.10.0", "c10")}
	b := &book{recs: []releases.Record{{ID: "r10", Commit: "c10", Notes: "Our notes."}}}
	m := &Mapper{Book: b, Records: b.Records, Tags: func(context.Context) ([]releases.Tag, error) { return tags, nil }}
	pull := func() {
		t.Helper()
		if err := m.Run(t.Context(), nil, bsync.Pull, []forge.Forge{f}); err != nil {
			t.Fatal(err)
		}
	}
	pull()
	rel13, _ := f.Releases(t.Context())
	want := map[string]releases.Record{
		"c14": {Previous: "v0.13.0", Named: []releases.Named{{Tag: "v0.14.0", Source: releases.SourceTag}}},
		"c13": {Previous: "v0.12.0", Notes: "Written on the forge.", Named: []releases.Named{{Tag: "v0.13.0", Source: releases.SourceForge,
			Forge: "example.com/p", URL: rel13[3].URL, Author: "guilbep", Date: when.Unix()}}},
		"c12": {Previous: "v0.11.0", Named: []releases.Named{{Tag: "v0.12.0", Source: releases.SourceCut}}},
		"c11": {Previous: "v0.10.0", Named: []releases.Named{{Tag: "v0.11.0", Source: releases.SourceTag}}},
		"c10": {Notes: "Our notes.", Named: []releases.Named{{Tag: "v0.10.0", Source: releases.SourceForge, Forge: "example.com/p", URL: rel13[0].URL}}},
	}
	for _, r := range b.recs {
		w := want[r.Commit]
		if r.Previous != w.Previous || r.Notes != w.Notes || !slices.Equal(r.Named, w.Named) {
			t.Errorf("%s: %+v, want %+v", r.Commit, r, w)
		}
	}
	if len(b.recs) != 5 || m.Report.Named != 5 {
		t.Fatalf("%d records, report %+v", len(b.recs), m.Report)
	}
	writes := b.writes
	pull()
	if b.writes != writes || m.Report.Named != 0 {
		t.Errorf("a second pull wrote %d, report %+v", b.writes-writes, m.Report)
	}
	if _, err := f.CreateRelease(t.Context(), forge.Release{Tag: "v0.14.0", Name: "v0.14.0", Body: "Late."}); err != nil {
		t.Fatal(err)
	}
	pull()
	if r, _, _ := b.For(t.Context(), "c14"); len(r.Named) != 2 || r.Named[1].Source != releases.SourceForge || r.Notes != "Late." {
		t.Errorf("a release made later: %+v", r)
	}
}

// A dry pull hears what it would name, and writes nothing.
func TestDryPull(t *testing.T) {
	t.Parallel()
	b := &book{}
	var heard []string
	m := &Mapper{Book: b, Dry: true, Records: b.Records,
		Tags: func(context.Context) ([]releases.Tag, error) { return []releases.Tag{tag("v1.0.0", "c1")}, nil },
		Did:  func(key, what, tag string) { heard = append(heard, what+" "+tag) },
	}
	if err := m.Run(t.Context(), nil, bsync.Pull, []forge.Forge{fake.New("example.com/p")}); err != nil {
		t.Fatal(err)
	}
	if b.writes != 0 || !slices.Equal(heard, []string{"named tag v1.0.0"}) || m.Report.Named != 1 {
		t.Errorf("writes %d, heard %v, report %+v", b.writes, heard, m.Report)
	}
}

// sha is a file's sha256 in hex.
func sha(t *testing.T, file string) string {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

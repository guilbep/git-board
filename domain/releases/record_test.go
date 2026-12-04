package releases

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/guilbep/git-board/domain/people"
	"github.com/guilbep/git-board/kernel"
	"github.com/guilbep/git-board/store/mem"
	"github.com/guilbep/git-board/view"
)

const commit = "5e09a71c3d2b8f1e4a6b9c0d7e2f3a4b5c6d7e8f"

// board is a board in memory with two persons, alice and bob: a service
// writing as each.
func board(t *testing.T) (alice, bob *Service) {
	t.Helper()
	dir := t.TempDir()
	v, err := view.Open(t.Context(), filepath.Join(dir, "view.db"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := kernel.Open(t.Context(), mem.New(dir), v, people.Kind)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { b.Close() })
	person := func(name string) kernel.ID {
		raw, _ := json.Marshal(map[string]string{"name": name})
		e, err := people.Kind.Create(t.Context(), b, "", kernel.Op{Kind: "create", Time: 1, Data: raw})
		if err != nil {
			t.Fatal(err)
		}
		return e.ID
	}
	return &Service{Board: b, Me: person("Alice")}, &Service{Board: b, Me: person("Bob")}
}

func TestRecordRoundTrip(t *testing.T) {
	t.Parallel()
	s, bob := board(t)
	r, err := s.Create(t.Context(), Record{Commit: commit, Previous: "v1.4.19",
		Artifacts: []Artifact{{Image: "frontend", Registry: "ghcr.io/x", Digest: "sha256:aa"}},
		Chart:     ChartArtifact{Version: "v1.4.20", Digest: "sha256:cc"},
		Assets:    []Asset{{Name: "git-board_v1.4.20_linux_amd64.tar.gz", SHA256: "ab"}}})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := s.SetNotes(t.Context(), r.ID, "A fix release."); err != nil {
		t.Fatalf("SetNotes: %v", err)
	}
	if err := bob.Comment(t.Context(), r.ID, "Looks good on stage."); err != nil {
		t.Fatalf("Comment: %v", err)
	}
	got, ok, err := s.For(t.Context(), commit)
	if err != nil || !ok {
		t.Fatalf("For = %v, %v", ok, err)
	}
	if got.ID != r.ID || got.Previous != "v1.4.19" || got.Notes != "A fix release." || got.Author != "Alice" ||
		len(got.Artifacts) != 1 || got.Chart.Digest != "sha256:cc" || len(got.Assets) != 1 || got.Created.IsZero() || got.Yanked != "" {
		t.Errorf("record = %+v", got)
	}
	if len(got.Comments) != 1 || got.Comments[0].Message != "Looks good on stage." || got.Comments[0].Author != "Bob" {
		t.Errorf("comments = %+v", got.Comments)
	}
	if _, ok, _ := s.For(t.Context(), "another"); ok {
		t.Error("For found a record for a commit without one")
	}
}

// Two records for one commit, as two clones make them before they meet:
// the one whose id sorts first counts.
func TestOneRecordPerCommit(t *testing.T) {
	t.Parallel()
	s, _ := board(t)
	var ids []string
	for i := range 4 {
		op := s.op("create", Data{Commit: commit})
		op.Time = int64(i + 1) // packs of their own
		e, err := Kind.Create(t.Context(), s.Board, "", op)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, string(e.ID))
	}
	if _, err := s.Create(t.Context(), Record{Commit: "other"}); err != nil {
		t.Fatal(err)
	}
	rs, err := s.Records(t.Context())
	if err != nil || len(rs) != 2 {
		t.Fatalf("Records = %+v, %v; want one per commit", rs, err)
	}
	got, _, _ := s.For(t.Context(), commit)
	if want := slices.Min(ids); got.ID != want {
		t.Errorf("%s counts %s, want %s", commit, got.ID, want)
	}
}

func TestCreateReturnsExisting(t *testing.T) {
	t.Parallel()
	s, bob := board(t)
	first, err := s.Create(t.Context(), Record{Commit: commit, Previous: "v1.4.19"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	second, err := bob.Create(t.Context(), Record{Commit: commit, Previous: "v1.4.18"})
	if err != nil || second.ID != first.ID || second.Previous != "v1.4.19" {
		t.Fatalf("second Create = %+v, %v; want the first, %s", second, err, first.ID)
	}
	if rs, err := s.Records(t.Context()); err != nil || len(rs) != 1 {
		t.Errorf("Records = %+v, %v; want one", rs, err)
	}
	if _, err := s.Create(t.Context(), Record{}); err == nil {
		t.Error("a record without a commit was created")
	}
}

func TestYank(t *testing.T) {
	t.Parallel()
	s, _ := board(t)
	r, err := s.Create(t.Context(), Record{Commit: commit})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := s.Yank(t.Context(), r.ID, ""); err == nil {
		t.Error("a yank without a reason was taken")
	}
	if err := s.Comment(t.Context(), r.ID, ""); err == nil {
		t.Error("an empty comment was taken")
	}
	if err := s.Yank(t.Context(), r.ID, "breaks the login"); err != nil {
		t.Fatalf("Yank: %v", err)
	}
	if got, _, err := s.For(t.Context(), commit); err != nil || got.Yanked != "breaks the login" {
		t.Errorf("For = %+v, %v; want yanked for its reason", got, err)
	}
	if err := s.Yank(t.Context(), strings.Repeat("0", 40), "why"); err == nil {
		t.Error("a yank of no record was taken")
	}
}

// No one to write as: no write.
func TestNoMe(t *testing.T) {
	t.Parallel()
	s, _ := board(t)
	s.Me = ""
	if _, err := s.Create(t.Context(), Record{Commit: commit}); !errors.Is(err, people.ErrNoMe) {
		t.Errorf("Create = %v, want ErrNoMe", err)
	}
}

// An operation this git-board doesn't know is never written, and a newer
// one's is skipped when read: the release still reads. A log that doesn't
// start with a create is still an error.
func TestUnknownOp(t *testing.T) {
	t.Parallel()
	s, _ := board(t)
	r, err := s.Create(t.Context(), Record{Commit: commit, Previous: "v1.4.19"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := s.edit(t.Context(), r.ID, s.op("shiny", Data{})); !errors.Is(err, ErrBad) {
		t.Fatalf("adding the unknown operation = %v, want ErrBad", err)
	}
	shiny := s.op("shiny", Data{})
	shiny.Data = json.RawMessage(`{"notes":["not","a","string"]}`) // its data is never read
	log := []kernel.Entry{{ID: "a:0", Op: s.op("create", Data{Commit: commit})}, {ID: "a:1", Op: shiny}, {ID: "a:2", Op: s.op("set-notes", Data{Notes: "After."})}}
	if st, err := Kind.Fold("a", log); err != nil || st.Commit != commit || st.Notes != "After." {
		t.Errorf("Fold = %+v, %v; want the create and the notes", st, err)
	}
	if _, err := Kind.Fold("a", log[1:]); !errors.Is(err, ErrBad) {
		t.Errorf("Fold without a create = %v, want ErrBad", err)
	}
}

// A record without assets serializes as before this field: the records
// made before keep their ids.
func TestCreateWithoutAssetsIsUnchanged(t *testing.T) {
	t.Parallel()
	raw, err := json.Marshal(Data{Commit: "c", Previous: "v1"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "assets") || strings.Contains(string(raw), "chart") {
		t.Errorf("a record without assets serializes them: %s", raw)
	}
}

// named folds once for a tag and its source; a second tag is a second
// line. A named with no tag, an unknown source or a forge's with no forge
// is an error.
func TestNamed(t *testing.T) {
	t.Parallel()
	s, _ := board(t)
	r, err := s.Create(t.Context(), Record{Commit: commit})
	if err != nil {
		t.Fatal(err)
	}
	gh := Named{Tag: "v0.13.0", Source: SourceForge, Forge: "github.com/guilbep/git-board", URL: "https://github.com/guilbep/git-board/releases/tag/v0.13.0", Author: "guilbep", Date: 1796200000}
	for _, n := range []Named{gh, gh, {Tag: "v0.13.0-rc.1", Source: SourceCut}} {
		if err := s.Name(t.Context(), r.ID, n); err != nil {
			t.Fatalf("Name %+v: %v", n, err)
		}
	}
	got, _, err := s.For(t.Context(), commit)
	if err != nil || !slices.Equal(got.Named, []Named{gh, {Tag: "v0.13.0-rc.1", Source: SourceCut}}) {
		t.Fatalf("Named = %+v, %v", got.Named, err)
	}
	log := func(d Data) []kernel.Entry {
		return []kernel.Entry{{ID: "a:0", Op: s.op("create", Data{Commit: commit})}, {ID: "a:1", Op: s.op("named", d)}}
	}
	for name, d := range map[string]Data{
		"no tag":              {Source: SourceTag},
		"an unknown source":   {Tag: "v1.0.0", Source: "magic"},
		"a forge's, no forge": {Tag: "v1.0.0", Source: SourceForge},
	} {
		if _, err := Kind.Fold("a", log(d)); !errors.Is(err, ErrBad) {
			t.Errorf("%s: Fold = %v, want ErrBad", name, err)
		}
	}
}

// published folds once for one artifact at one place with one digest: a
// second digest is a second line, both kept. The create's artifacts,
// chart and assets read as published lines, first.
func TestPublished(t *testing.T) {
	t.Parallel()
	s, _ := board(t)
	r, err := s.Create(t.Context(), Record{Commit: commit,
		Artifacts: []Artifact{{Image: "frontend", Registry: "ghcr.io/x", Digest: "sha256:aa"}},
		Chart:     ChartArtifact{Version: "v1.4.20", Digest: "sha256:cc"},
		Assets:    []Asset{{Name: "app.tar.gz", SHA256: "ab"}}})
	if err != nil {
		t.Fatal(err)
	}
	npm := Published{Type: "npm", Name: "@epfl/x", Version: "1.4.20", Digest: "sha512:ee", Place: "registry.npmjs.org"}
	again := npm
	again.Digest = "sha512:ff"
	same := Published{Type: "image", Name: "frontend", Digest: "sha256:aa", Place: "ghcr.io/x"} // the create's
	for _, p := range []Published{npm, npm, again, same} {
		if err := s.Publish(t.Context(), r.ID, p); err != nil {
			t.Fatalf("Publish %+v: %v", p, err)
		}
	}
	got, _, err := s.For(t.Context(), commit)
	want := []Published{same,
		{Type: "chart", Name: "chart", Version: "v1.4.20", Digest: "sha256:cc", Place: "chart"},
		{Type: "archive", Name: "app.tar.gz", Digest: "sha256:ab", Place: "forge", Built: true},
		npm, again}
	if err != nil || !reflect.DeepEqual(got.Published, want) {
		t.Fatalf("Published = %+v, %v", got.Published, err)
	}
	bad := []kernel.Entry{{ID: "a:0", Op: s.op("create", Data{Commit: commit})}, {ID: "a:1", Op: s.op("published", Data{Name: "x"})}}
	if _, err := Kind.Fold("a", bad); !errors.Is(err, ErrBad) {
		t.Errorf("a published with no type or place: Fold = %v, want ErrBad", err)
	}
	if err := s.Publish(t.Context(), strings.Repeat("0", 40), npm); err == nil {
		t.Error("a publish on no record was taken")
	}
}

// A published line keeps one signature per writer: a second writer of a
// line the record has adds its own, on a create's line too, and a writer
// who signed it writes nothing more.
func TestPublishedSignatures(t *testing.T) {
	t.Parallel()
	alice, bob := board(t)
	ctx := t.Context()
	r, err := alice.Create(ctx, Record{Commit: commit, Assets: []Asset{{Name: "app.tar.gz", SHA256: "ab"}}})
	if err != nil {
		t.Fatal(err)
	}
	line := Published{Type: "archive", Name: "app.tar.gz", Digest: "sha256:ab", Place: "forge", Built: true}
	signed := func(sig string) Published {
		p := line
		p.Sigs = []Signature{{Sig: sig}}
		return p
	}
	ops := func() int {
		t.Helper()
		e, err := Kind.Get(ctx, alice.Board, kernel.ID(r.ID))
		if err != nil {
			t.Fatal(err)
		}
		return int(e.Clock)
	}
	for _, step := range []struct {
		who  *Service
		p    Published
		want int // the record's writes after it, its create one
	}{
		{alice, line, 1},         // the create's line, unsigned: nothing to add
		{alice, signed("a1"), 2}, // her signature of the create's line
		{alice, signed("a2"), 2}, // signed by her already: another signing is no news
		{bob, signed("b1"), 3},   // a second writer
		{bob, line, 3},
	} {
		if err := step.who.Publish(ctx, r.ID, step.p); err != nil {
			t.Fatal(err)
		}
		if got := ops(); got != step.want {
			t.Fatalf("after %+v: %d writes, want %d", step.p, got, step.want)
		}
	}
	got, _, err := alice.For(ctx, commit)
	want := []Signature{{By: string(alice.Me), Sig: "a1", Built: true}, {By: string(bob.Me), Sig: "b1", Built: true}}
	if err != nil || len(got.Published) != 1 || !reflect.DeepEqual(got.Published[0].Sigs, want) {
		t.Fatalf("Published = %+v, %v", got.Published, err)
	}
}

// What a signature signs names the commit and every field that tells a
// line from another, and whether the signer built it.
func TestPublishedPayload(t *testing.T) {
	t.Parallel()
	p := Published{Type: "image", Name: "frontend", Version: "v1", Digest: "sha256:aa", Place: "ghcr.io/x", URL: "https://x"}
	got, err := p.Payload(commit, true)
	want := "git-board-release/v1\ncommit " + commit + "\ntype image\nname frontend\nversion v1\ndigest sha256:aa\nplace ghcr.io/x\nbuilt true\n"
	if err != nil || string(got) != want {
		t.Errorf("Payload = %q, %v", got, err)
	}
	if other, _ := p.Payload(commit, false); string(other) == want {
		t.Error("built or not sign the same")
	}
	noDigest, broken := p, p
	noDigest.Digest, broken.Name = "", "a\ndigest sha256:bb"
	for _, bad := range []Published{noDigest, broken} {
		if _, err := bad.Payload(commit, true); err == nil {
			t.Errorf("%+v was signed", bad)
		}
	}
}

// A scan's counts are kept per image and digest, the latest: the same
// counts again write nothing, new ones replace them.
func TestScanned(t *testing.T) {
	t.Parallel()
	s, _ := board(t)
	ctx := t.Context()
	r, err := s.Create(ctx, Record{Commit: commit})
	if err != nil {
		t.Fatal(err)
	}
	scan := func(digest string, high int) Scan {
		return Scan{Image: "frontend", Digest: digest, Tool: "trivy", Counts: map[string]int{"HIGH": high, "LOW": 2}}
	}
	for _, sc := range []Scan{scan("sha256:aa", 0), scan("sha256:aa", 0), scan("sha256:bb", 0), scan("sha256:aa", 1)} {
		if err := s.Scanned(ctx, r.ID, sc); err != nil {
			t.Fatal(err)
		}
	}
	e, err := Kind.Get(ctx, s.Board, kernel.ID(r.ID))
	if err != nil || e.Clock != 4 { // the create and three scans
		t.Fatalf("clock %d, %v: the same counts wrote again", e.Clock, err)
	}
	got, _, err := s.For(ctx, commit)
	if err != nil || len(got.Scans) != 2 || got.Scans[0].Digest != "sha256:bb" || got.Scans[1].Counts["HIGH"] != 1 || got.Scans[1].At == 0 {
		t.Fatalf("Scans = %+v, %v", got.Scans, err)
	}
	if err := s.Scanned(ctx, r.ID, Scan{Image: "frontend"}); !errors.Is(err, ErrBad) {
		t.Errorf("a scan of no digest: %v, want ErrBad", err)
	}
}

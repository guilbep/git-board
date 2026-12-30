package issuesync

import (
	"context"
	"errors"
	"fmt"
	bsync "github.com/guilbep/git-board/sync"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/fake"
	"github.com/guilbep/git-board/kernel"
)

// reads is a fake whose reads of an issue the pull reaches are told, by
// title, and one of which fails as a dropped connection would; and the
// since of its last listing.
type reads struct {
	*fake.Forge
	mu     sync.Mutex
	read   []string
	failOn string
	since  int64
}

func (r *reads) Issues(ctx context.Context, since int64) ([]forge.Issue, error) {
	r.mu.Lock()
	r.since = since
	r.mu.Unlock()
	return r.Forge.Issues(ctx, since)
}

// listedSince is the since its last listing asked for.
func (r *reads) listedSince() int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.since
}

func (r *reads) Complete(ctx context.Context, is forge.Issue) (forge.Issue, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if is.Title == r.failOn {
		return is, errors.New("the connection dropped")
	}
	r.read = append(r.read, is.Title)
	return r.Forge.Complete(ctx, is)
}

// then is the reads since the last, which it forgets, with the next to fail.
func (r *reads) then(failOn string) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	got := r.read
	r.read, r.failOn = nil, failOn
	return got
}

// tenOld is a forge of ten issues, i0 to i9, not updated for long.
func tenOld(t *testing.T) (*kernel.Board, *reads, []forge.Issue) {
	t.Helper()
	f := fake.New(key)
	var added []forge.Issue
	for i := range 10 {
		added = append(added, f.Add(forge.Issue{Author: ann(), Title: fmt.Sprint("i", i), Status: "open", Created: int64(1000 + i)}))
	}
	return newStore(t), &reads{Forge: f}, added
}

// cut runs a sync that stops at the issue failOn, as a lost connection
// stops it.
func cut(t *testing.T, s *kernel.Board, r *reads, failOn string) {
	t.Helper()
	r.then(failOn)
	if _, err := Sync(t.Context(), s, Options{Readers: 1}, r); err == nil || !strings.Contains(err.Error(), "the connection dropped") {
		t.Fatalf("the cut run: %v", err)
	}
}

func titles(l []string) string { return strings.Join(l, " ") }

// syncInOrder is syncAll reading one issue at a time: the journal's tests
// hold the reads' order, which reading ahead (Options.Readers) mixes.
func syncInOrder(t *testing.T, s *kernel.Board, fs ...forge.Forge) Report {
	t.Helper()
	r, err := Sync(t.Context(), s, Options{Readers: 1}, fs...)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// A sync cut mid-pull leaves what it read; the next reads only the rest.
func TestACutPullGoesOn(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	s, r, _ := tenOld(t)
	cut(t, s, r, "i6")
	if n := len(allIssues(t, s)); n != 6 {
		t.Fatalf("the cut run pulled %d issues, want 6", n)
	}
	r.then("")
	var bar []string
	opt := Options{Readers: 1, Progress: func(_, way string, done, total int, _ string) {
		if way == "pull" {
			bar = append(bar, fmt.Sprint(done, "/", total))
		}
	}}
	if _, err := Sync(t.Context(), s, opt, r); err != nil {
		t.Fatal(err)
	}
	if got := r.then(""); titles(got) != "i6 i7 i8 i9" {
		t.Fatalf("going on read %q, want i6 to i9", got)
	}
	if n := len(allIssues(t, s)); n != 10 {
		t.Fatalf("%d issues, want 10", n)
	}
	if bar[0] != "7/10" || bar[len(bar)-1] != "10/10" || len(bar) != 4 {
		t.Fatalf("the bar = %v: what was read counts as done, the first step being the first issue read", bar)
	}
}

// An issue read by the cut run, and changed on the forge since, is read
// again.
func TestGoingOnReadsWhatChanged(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	s, r, added := tenOld(t)
	cut(t, s, r, "i6")
	if err := r.SetTitle(t.Context(), added[2].Ref(), "i2, renamed"); err != nil {
		t.Fatal(err)
	}
	r.then("")
	syncInOrder(t, s, r)
	if got := r.then(""); titles(got) != "i2, renamed i6 i7 i8 i9" {
		t.Fatalf("going on read %q", got)
	}
	var renamed bool
	for _, is := range allIssues(t, s) {
		renamed = renamed || is.Title == "i2, renamed"
	}
	if !renamed {
		t.Fatal("the rename wasn't pulled")
	}
}

// An issue linked by an earlier, complete run, changed since, and not
// reached by the cut run, is read: the journal says nothing of it. (i1,
// reached, changed a moment before: within the margin, it's read again.)
func TestGoingOnReadsWhatItDidntReach(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	s, r, added := tenOld(t)
	syncInOrder(t, s, r)
	for _, i := range []int{1, 5} {
		if err := r.SetTitle(t.Context(), added[i].Ref(), fmt.Sprint("i", i, ", renamed")); err != nil {
			t.Fatal(err)
		}
	}
	cut(t, s, r, "i5, renamed")
	r.then("")
	syncInOrder(t, s, r)
	if got := r.then(""); !slices.Contains(got, "i5, renamed") {
		t.Fatalf("going on read %q, without i5", got)
	}
}

// A second cut keeps what the first read, and adds its own.
func TestTwoCutsInARow(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	s, r, _ := tenOld(t)
	cut(t, s, r, "i4")
	cut(t, s, r, "i8")
	if got := r.then(""); titles(got) != "i4 i5 i6 i7" {
		t.Fatalf("the second cut run read %q", got)
	}
	syncInOrder(t, s, r)
	if got := r.then(""); titles(got) != "i8 i9" {
		t.Fatalf("going on read %q", got)
	}
}

// A sync of one issue neither reads the journal nor changes it.
func TestOneIssueLeavesTheJournal(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	s, r, _ := tenOld(t)
	cut(t, s, r, "i6")
	r.then("")
	if _, err := Sync(t.Context(), s, Options{Readers: 1, Issue: allIssues(t, s)[0].ID}, r); err != nil {
		t.Fatal(err)
	}
	r.then("")
	syncInOrder(t, s, r)
	if got := r.then(""); titles(got) != "i6 i7 i8 i9" {
		t.Fatalf("going on read %q", got)
	}
}

// A run that records its run leaves the journal empty: the next lists from
// that run's start.
func TestACompleteRunEmptiesTheJournal(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	s, r, _ := tenOld(t)
	cut(t, s, r, "i6")
	r.then("")
	syncInOrder(t, s, r)
	data, err := os.ReadFile(filepath.Join(s.Store().Folder(), "sync.lock"))
	if err != nil {
		t.Fatal(err)
	}
	if lines := strings.Split(strings.TrimSpace(string(data)), "\n"); len(lines) != 1 {
		t.Fatalf("the journal holds %d lines past the run's:\n%s", len(lines)-1, data)
	}
}

// A mirror the fork posted, waiting for its original when the run is cut,
// isn't journaled: the next run reads it, and it joins.
func TestAWaitingMirrorIsntReached(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	s := newStore(t)
	a, b := forkPair()
	ra, rb := &reads{Forge: a, failOn: "T"}, &reads{Forge: b}
	if _, err := Pull(t.Context(), s, Options{Readers: 1}, rb, ra); err == nil { // b first: its mirror waits for a's original
		t.Fatal("the cut run didn't stop")
	}
	rb.then("")
	ra.then("")
	if _, err := Pull(t.Context(), s, Options{Readers: 1}, rb, ra); err != nil {
		t.Fatal(err)
	}
	if got := rb.then(""); titles(got) != "T" {
		t.Fatalf("going on read %q of b, want its mirror", got)
	}
	if all := allIssues(t, s); len(all) != 1 {
		t.Fatalf("%d issues: the mirror didn't join", len(all))
	}
}

// Cut says how far a cut run got, per forge, and nothing once a run went
// through, or while one holds the lock.
func TestCutSaysWhereARunStopped(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	s, r, _ := tenOld(t)
	if c, err := bsync.Cut(s.Store()); err != nil || c != nil {
		t.Fatalf("before any run: %+v, %v", c, err)
	}
	cut(t, s, r, "i6")
	c, err := bsync.Cut(s.Store())
	if err != nil || c == nil || len(c.Forges) != 1 || c.Forges[0] != (bsync.CutForge{Key: key, Read: 6, Total: 10}) || c.At.IsZero() {
		t.Fatalf("after the cut: %+v, %v", c, err)
	}
	j, err := bsync.Lock(s.Store(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if c, _ := bsync.Cut(s.Store()); c != nil {
		t.Fatalf("while a run holds the lock: %+v", c)
	}
	j.Unlock()
	r.then("")
	syncInOrder(t, s, r)
	if c, err := bsync.Cut(s.Store()); err != nil || c != nil {
		t.Fatalf("after a run went through: %+v, %v", c, err)
	}
}

// An issue gone, or made confidential, between the listing and its read is
// as if not listed: the run goes on.
func TestAnIssueGoneMidPull(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	s, r, _ := tenOld(t)
	g := &gone{reads: r, title: "i4"}
	if _, err := Sync(t.Context(), s, Options{Readers: 1}, g); err != nil {
		t.Fatal(err)
	}
	if n := len(allIssues(t, s)); n != 9 {
		t.Fatalf("%d issues, want the 9 not gone", n)
	}
}

// gone is a forge whose issue title vanished after the listing.
type gone struct {
	*reads
	title string
}

func (g *gone) Complete(ctx context.Context, is forge.Issue) (forge.Issue, error) {
	if is.Title == g.title {
		return forge.Issue{}, forge.ErrNotFound
	}
	return g.reads.Complete(ctx, is)
}

// A pull that walked its listing to the end isn't cut, though it reached
// fewer issues than listed: one linked to an issue not here is left.
func TestAPullThatWentThroughIsntCut(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	s, r, added := tenOld(t)
	st, err := loadState(s, key)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.write(t.Context(), s, key, []kernel.Op{linkOp("a", 1, "nothere", added[3].ID, added[3].Number, "")}); err != nil {
		t.Fatal(err)
	}
	if _, err := Pull(t.Context(), s, Options{Readers: 1}, r); err != nil {
		t.Fatal(err)
	}
	if c, err := bsync.Cut(s.Store()); err != nil || c != nil {
		t.Fatalf("a pull that went through: %+v, %v", c, err)
	}
}

// The cut's time is when the journal last gained a line: a run after it
// that reads nothing, as a sync of one issue, doesn't move it.
func TestTheCutKeepsItsTime(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	s, r, _ := tenOld(t)
	cut(t, s, r, "i6")
	then := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(filepath.Join(s.Store().Folder(), "sync.lock"), then, then); err != nil {
		t.Fatal(err)
	}
	r.then("")
	if _, err := Sync(t.Context(), s, Options{Readers: 1, Issue: allIssues(t, s)[0].ID}, r); err != nil {
		t.Fatal(err)
	}
	if c, err := bsync.Cut(s.Store()); err != nil || c == nil || !c.At.Equal(then) {
		t.Fatalf("after a sync of one issue: %+v, %v, want the cut at %v", c, err, then)
	}
}

// A forge out of the sync, taken out or turned off, takes its journal with
// it: no notice says where it stopped.
func TestAForgeOutOfTheSyncTakesItsJournal(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	s, r, _ := tenOld(t)
	cut(t, s, r, "i6")
	if _, err := Pull(t.Context(), s, Options{Readers: 1}, fake.New("example.com/other")); err != nil {
		t.Fatal(err)
	}
	if c, err := bsync.Cut(s.Store()); err != nil || c != nil {
		t.Fatalf("after a pull without it: %+v, %v", c, err)
	}
}

// An original a run skips, read by one before, is still the issue its
// mirror joins: a pull of a, then of a and b, makes one issue.
func TestASkippedOriginalJoinsItsMirror(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	s := newStore(t)
	a, b := fake.New("example.com/a"), fake.New("example.com/b")
	board := forge.Account{ID: "1", Login: "board"}
	for _, f := range []*fake.Forge{a, b} {
		f.Add(forge.Issue{Author: board, Created: 1000, Title: "T", Body: forkMarker('5') + "\nB", Status: "open"})
	}
	if _, err := Pull(t.Context(), s, Options{Readers: 1}, a); err != nil {
		t.Fatal(err)
	}
	if _, err := Pull(t.Context(), s, Options{Readers: 1}, a, b); err != nil {
		t.Fatal(err)
	}
	if all := allIssues(t, s); len(all) != 1 {
		t.Fatalf("%d issues: b's copy didn't join the one pulled from a", len(all))
	}
}

// pulledAlready is tenOld's forge pulled once by a pull alone, which
// records no run, and the journal emptied: the next sync lists all ten,
// and finds each as the board holds it.
func pulledAlready(t *testing.T) (*kernel.Board, *reads, []forge.Issue) {
	t.Helper()
	s, r, added := tenOld(t)
	if _, err := Pull(t.Context(), s, Options{Readers: 1}, r); err != nil {
		t.Fatal(err)
	}
	if err := bsync.Forget(s.Store()); err != nil {
		t.Fatal(err)
	}
	r.then("")
	return s, r, added
}

// A run that writes nothing records no run in the sync entity, which
// doesn't grow; the journal keeps its start, and the next run lists from
// there: a quiet board isn't read whole again each run.
func TestAQuietRunIsRemembered(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	s, r, added := pulledAlready(t)
	if rep := syncInOrder(t, s, r); rep != (Report{Unchanged: 10}) {
		t.Fatalf("the first sync: %+v, want the ten unchanged", rep)
	}
	if got := r.then(""); len(got) != 10 || r.listedSince() != 0 {
		t.Fatalf("the first sync listed since %d, read %q, want all ten", r.listedSince(), got)
	}
	syncInOrder(t, s, r)
	if got := r.then(""); len(got) != 0 || r.listedSince() == 0 {
		t.Fatalf("the sync after a quiet one listed since %d, read %q: want from the quiet run's start, nothing read", r.listedSince(), got)
	}
	if err := r.SetTitle(t.Context(), added[3].Ref(), "i3, renamed"); err != nil {
		t.Fatal(err)
	}
	syncInOrder(t, s, r)
	if got := r.then(""); titles(got) != "i3, renamed" {
		t.Fatalf("after a change on the forge, the sync read %q, want it alone", got)
	}
}

// A run cut before its end leaves no quiet start: the next lists what the
// last recorded run would.
func TestACutRunIsntQuiet(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	s, r, _ := pulledAlready(t)
	cut(t, s, r, "i6")
	if q := quietSince(t, s); q != 0 {
		t.Fatalf("a cut run left a quiet start: %d", q)
	}
}

// A first run, no sync entity yet, records no quiet start: a first pull
// may have held back what it read.
func TestAFirstRunIsntQuiet(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	syncInOrder(t, s, fake.New(key))
	if q := quietSince(t, s); q != 0 {
		t.Fatalf("a first run left a quiet start: %d", q)
	}
}

func quietSince(t *testing.T, s *kernel.Board) int64 {
	t.Helper()
	j, err := bsync.Lock(s.Store(), 1)
	if err != nil {
		t.Fatal(err)
	}
	defer j.Unlock()
	return j.QuietSince(key)
}

// A read that only receives lists from the last one that took everything, not
// again and again from the last sync that sent. The next sync that sends lists
// from where it always did: what an edit here has to be compared with is there.
func TestPullAloneGoesOn(t *testing.T) {
	t.Parallel()
	s, r, _ := tenOld(t)
	pull := func(o Options, wantAll bool, when string) {
		t.Helper()
		if _, err := Pull(t.Context(), s, o, r); err != nil {
			t.Fatal(err)
		}
		if since := r.listedSince(); wantAll != (since == 0) {
			t.Errorf("%s: listed since %d", when, since)
		}
	}
	pull(Options{}, true, "the first read")
	pull(Options{}, true, "after the first read, which can hold back")
	pull(Options{Only: []Part{PullChanges}}, false, "after a whole one")
	pull(Options{}, false, "after a part")
	r.Edit("1", func(fi *forge.Issue) { fi.Title = "Theirs" })
	r.then("")
	pull(Options{}, false, "an edit there")
	if got := r.then(""); titles(got) != "Theirs" {
		t.Errorf("after an edit, it read %q", got)
	}
	if _, err := Sync(t.Context(), s, Options{}, r); err != nil {
		t.Fatal(err)
	}
	if since := r.listedSince(); since != 0 {
		t.Errorf("a sync that sends listed since %d, not from the last that sent", since)
	}
}

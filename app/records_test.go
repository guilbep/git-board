package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/kernel"
	bsync "github.com/guilbep/git-board/sync"
	"github.com/guilbep/git-board/tools/boardgen"
)

// A CLI process starts cold: the sync entities' records it read are kept
// in the view's database, by their heads' sum, so the next process on an
// unchanged board reads no sync entity; a changed one, or a kept file
// that doesn't read, reads them again.
func TestRecordsKeptAcrossProcesses(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "board")
	_, err := boardgen.Git(t.Context(), dir, boardgen.Options{Issues: 20, Seed: 1, Forge: true, Synced: true})
	if err != nil {
		t.Fatal(err)
	}
	kept := filepath.Join(dir, ".git", "board", "v2", "view.db")
	// sql runs q on the view's database, between processes
	sqlOn := func(q string) error {
		db, err := sql.Open("sqlite", "file:"+kept+"?_pragma=busy_timeout(5000)")
		if err != nil {
			return err
		}
		defer db.Close()
		_, err = db.Exec(q)
		return err
	}
	// ls in a fresh process: what it did, and each issue's forges' URLs
	process := func(check func(*did)) map[string][]string {
		t.Helper()
		b, err := Open(t.Context(), dir, Options{Who: true})
		if err != nil {
			t.Fatal(err)
		}
		defer b.Close()
		var got []issues.Issue
		check(counting(t, func(ctx context.Context) error {
			got, err = b.Issues.List(ctx, issues.ListReq{Filter: issues.DefaultFilter})
			return err
		}))
		urls := map[string][]string{}
		for _, is := range got {
			for _, f := range is.Forges {
				urls[is.ID] = append(urls[is.ID], f.URL)
			}
		}
		return urls
	}
	all := process(func(*did) {})
	if len(all) == 0 {
		t.Fatal("first: no issue listed with its forge")
	}
	var one string
	for id := range all {
		one = id
	}
	first := all[one]

	// (1) unchanged: no entity loaded, the same records
	got := process(func(w *did) { w.within(t, "ls in a fresh process", limits{"loads": 0, "entities": 0}) })[one]
	if !slices.Equal(got, first) {
		t.Errorf("unchanged: forges %v, want %v", got, first)
	}

	// (2) a sync entity changed: read again, the new link shows
	b, err := Open(t.Context(), dir, Options{Who: true})
	if err != nil {
		t.Fatal(err)
	}
	u := "https://github.com/o/r/issues/99"
	data, _ := json.Marshal(map[string]string{"issue": one, "forge_id": u, "number": "99", "url": u})
	_, err = bsync.Kind.Create(t.Context(), b.Kernel, bsync.StateID("github.com/o/r"), kernel.Op{Kind: "link", Author: string(b.Issues.Me), Time: time.Now().Unix(), Data: data})
	b.Close()
	if err != nil {
		t.Fatal(err)
	}
	got = process(func(w *did) {
		if w.Loads.Load() == 0 {
			t.Errorf("changed: the kept records were read, not the entities (%v)", w)
		}
	})[one]
	if !slices.Contains(got, u) || len(got) != 2 {
		t.Errorf("changed: forges %v, want %v and %s", got, first, u)
	}

	// (3) a corrupt view, missing records, another binary's or another
	// sum's: read again, kept again
	for _, broke := range []func() error{
		func() error {
			for _, f := range []string{kept, kept + "-wal", kept + "-shm"} {
				os.Remove(f)
			}
			return os.WriteFile(kept, []byte("{not a database"), 0o644)
		},
		func() error { return sqlOn("DROP TABLE rec_meta") },
		func() error { return sqlOn("UPDATE rec_meta SET version = 0") },
		func() error { return sqlOn("UPDATE rec_meta SET sum = 'another'") },
	} {
		if err := broke(); err != nil {
			t.Fatal(err)
		}
		again := process(func(w *did) {
			if w.Loads.Load() == 0 {
				t.Errorf("broken file: no entity read (%v)", w)
			}
		})[one]
		if len(again) != 2 {
			t.Errorf("broken file: forges %v, want 2", again)
		}
		var n int
		db, _ := sql.Open("sqlite", "file:"+kept)
		err := db.QueryRow("SELECT count(*) FROM rec_meta WHERE version = 1 AND EXISTS (SELECT 1 FROM rec_links)").Scan(&n)
		db.Close()
		if err != nil || n != 1 {
			t.Errorf("broken file: not kept again (%d, %v)", n, err)
		}
	}
}

// countRows counts the reads of the records kept in the view.
type countRows struct {
	kernel.Records
	reads atomic.Int64
}

func (c *countRows) RecordRepo(ctx context.Context, v int, sum string) (string, bool) {
	c.reads.Add(1)
	return c.Records.RecordRepo(ctx, v, sum)
}

func (c *countRows) RecordLinks(ctx context.Context, v int, sum string) ([]kernel.RecordRow, bool) {
	c.reads.Add(1)
	return c.Records.RecordLinks(ctx, v, sum)
}

func (c *countRows) RecordsOf(ctx context.Context, v int, sum, issue string) ([]kernel.RecordRow, bool) {
	c.reads.Add(1)
	return c.Records.RecordsOf(ctx, v, sum, issue)
}

func (c *countRows) RecordsAll(ctx context.Context, v int, sum string) ([]kernel.RecordRow, bool) {
	c.reads.Add(1)
	return c.Records.RecordsAll(ctx, v, sum)
}

// The server reads the kept records whole once for a sum and keeps them
// in memory: its list, heads and threads read no row again. Keeping the
// rows removes an older binary's records.json.
func TestServerKeepsRecordsWhole(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "board")
	if _, err := boardgen.Git(t.Context(), dir, boardgen.Options{Issues: 20, Seed: 1, Forge: true, Synced: true}); err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(dir, ".git", "board", "v2", "records.json")
	if err := os.MkdirAll(filepath.Dir(old), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(old, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	b, err := Open(t.Context(), dir, Options{Who: true}) // a command keeps the rows
	if err != nil {
		t.Fatal(err)
	}
	_, err = b.Issues.List(t.Context(), issues.ListReq{})
	b.Close()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Errorf("records.json: %v, want removed", err)
	}

	b, err = Open(t.Context(), dir, Options{Who: true, Server: true})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	c := &countRows{Records: b.Issues.RecordRows}
	b.Issues.RecordRows = c
	list, err := b.Issues.List(t.Context(), issues.ListReq{})
	if err != nil {
		t.Fatal(err)
	}
	var ids []kernel.ID
	forged := 0
	for _, is := range list {
		ids = append(ids, kernel.ID(is.ID))
		forged += len(is.Forges)
	}
	if forged == 0 {
		t.Fatal("no issue listed with its forge")
	}
	if _, _, err := b.Issues.Heads(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Issues.Threads(t.Context(), ids); err != nil {
		t.Fatal(err)
	}
	if n := c.reads.Load(); n != 1 {
		t.Errorf("row reads %d, want 1: the set read whole once, then kept", n)
	}
}

// A command's list whose filter reads no forge reads no kept record; its
// forges, given after to the issues it prints, are what List gives them.
// A filter that reads forges (free text) reads them first.
func TestListLateReadsNoLinks(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "board")
	if _, err := boardgen.Git(t.Context(), dir, boardgen.Options{Issues: 20, Seed: 1, Forge: true, Synced: true}); err != nil {
		t.Fatal(err)
	}
	b, err := Open(t.Context(), dir, Options{Who: true}) // keeps the rows
	if err != nil {
		t.Fatal(err)
	}
	want, err := b.Issues.List(t.Context(), issues.ListReq{Filter: issues.DefaultFilter})
	b.Close()
	if err != nil {
		t.Fatal(err)
	}

	late := func(filter string) ([]issues.Issue, func([]issues.Issue), *countRows) {
		t.Helper()
		b, err := Open(t.Context(), dir, Options{Who: true})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { b.Close() })
		c := &countRows{Records: b.Issues.RecordRows}
		b.Issues.RecordRows = c
		list, forge, err := b.Issues.ListLate(t.Context(), issues.ListReq{Filter: filter})
		if err != nil {
			t.Fatal(err)
		}
		return list, forge, c
	}
	list, forge, c := late(issues.DefaultFilter)
	if n := c.reads.Load(); n != 0 {
		t.Errorf("plain list: %d row reads, want 0", n)
	}
	if slices.ContainsFunc(list, func(is issues.Issue) bool { return len(is.Forges) > 0 }) {
		t.Error("plain list: forges before forge")
	}
	if len(list) != len(want) || len(list) < 3 {
		t.Fatalf("plain list: %d issues, want %d (3 at least)", len(list), len(want))
	}
	forge(list[:3])
	if n := c.reads.Load(); n != 1 {
		t.Errorf("forge: %d row reads, want 1", n)
	}
	for i := range 3 {
		if !reflect.DeepEqual(list[i], want[i]) {
			t.Errorf("forged %s:\n%+v\nwant\n%+v", want[i].ID, list[i], want[i])
		}
	}

	word := strings.Fields(want[0].Title)[0]
	list, _, c = late(word)
	if c.reads.Load() == 0 {
		t.Errorf("free text %q: no row read before the filter", word)
	}
	if !slices.ContainsFunc(list, func(is issues.Issue) bool { return len(is.Forges) > 0 }) {
		t.Errorf("free text %q: no issue with its forges", word)
	}
}

package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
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

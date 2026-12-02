package app

import (
	"bytes"
	"context"
	"encoding/gob"
	"encoding/json"
	"errors"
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
// in the view's folder, by their heads' sum, so the next process on an
// unchanged board reads no sync entity; a changed one, or a kept file
// that doesn't read, reads them again.
func TestRecordsKeptAcrossProcesses(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "board")
	_, err := boardgen.Git(t.Context(), dir, boardgen.Options{Issues: 20, Seed: 1, Forge: true, Synced: true})
	if err != nil {
		t.Fatal(err)
	}
	kept := filepath.Join(dir, ".git", "board", "v2", "links.gob")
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

	// (3) a corrupt kept file, then a missing one: read again, kept again
	for _, broke := range []func() error{
		func() error { return os.WriteFile(kept, []byte("{not json"), 0o644) },
		func() error { return os.Remove(kept) },
		func() error { return older[map[string][]bsync.Record](kept) }, // another binary's file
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
		if h, err := keptHeadOf(kept); err != nil || h.Sum == "" {
			t.Errorf("broken file: not kept again (%v)", err)
		}
	}

	// (4) an older texts file beside good links: ls reads no entity, a
	// thread reads them again and keeps the texts again
	texts := filepath.Join(filepath.Dir(kept), "texts.gob")
	want, err := keptHeadOf(texts)
	if err != nil {
		t.Fatal(err)
	}
	if err := older[map[string][]struct{ Seen, Posted map[string]string }](texts); err != nil {
		t.Fatal(err)
	}
	process(func(w *did) { w.within(t, "ls with an older texts file", limits{"loads": 0, "entities": 0}) })
	b, err = Open(t.Context(), dir, Options{Who: true})
	if err != nil {
		t.Fatal(err)
	}
	w := counting(t, func(ctx context.Context) error {
		_, err := b.Issues.Threads(ctx, []kernel.ID{kernel.ID(one)})
		return err
	})
	b.Close()
	if w.Loads.Load() == 0 {
		t.Errorf("older texts file: a thread read no entity (%v)", w)
	}
	if h, err := keptHeadOf(texts); err != nil || h != want {
		t.Errorf("older texts file: kept again as %+v (%v), want %+v", h, err, want)
	}
}

// keptHead is a kept file's head: its version and sum.
type keptHead struct {
	Version int
	Sum     string
}

func keptHeadOf(path string) (h keptHead, err error) {
	f, err := os.Open(path)
	if err != nil {
		return h, err
	}
	defer f.Close()
	return h, gob.NewDecoder(f).Decode(&h)
}

// older writes the kept file at path again, its records whole, as an
// older binary's: its version one less.
func older[T any](path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	var h keptHead
	var v T
	d := gob.NewDecoder(f)
	err = errors.Join(d.Decode(&h), d.Decode(&v), f.Close())
	if err != nil {
		return err
	}
	h.Version--
	var b bytes.Buffer
	e := gob.NewEncoder(&b)
	if err := errors.Join(e.Encode(h), e.Encode(v)); err != nil {
		return err
	}
	return os.WriteFile(path, b.Bytes(), 0o644)
}

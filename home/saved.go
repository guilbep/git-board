package home

import (
	"cmp"
	"context"
	"encoding/gob"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	"github.com/guilbep/git-board/app"
)

// The rows of each repository are kept beside its cache too, with their
// mark: home starts with them, and reads again what moved since. A board
// is opened when something asks it (Rouse).
//
// Rows of a day before, or of another git-board, are old: a page shows them
// at once (Home.ShowOld), and Rouse reads each again behind it.

// saved is a repository's rows in a file.
type saved struct {
	By        string // savedBy
	Exe       string // the git-board that wrote them
	Mark      string
	More      []string
	Waits     []Waiting
	News      []News
	Seen      string // rows.by
	Work      []Checkout
	Repo      Repository
	Addresses map[string]string
}

// savedBy names what the rows depend on that no mark has: the person, and
// git's own settings. Its number is the file's format. A file that those include is not in
// it: a change there shows the next day, which every mark has.
func (h *Home) savedBy(login string) string {
	h.byOnce.Do(func() {
		home, _ := os.UserHomeDir()
		out := fmt.Sprintf("2 %q", os.Getenv("GIT_BOARD_ME"))
		for _, p := range []string{os.Getenv("GIT_CONFIG_GLOBAL"), filepath.Join(home, ".gitconfig"),
			filepath.Join(cmp.Or(os.Getenv("XDG_CONFIG_HOME"), filepath.Join(home, ".config")), "git", "config")} {
			if st, err := os.Stat(p); err == nil {
				out += fmt.Sprintf(" %q %d %d", p, st.Size(), st.ModTime().UnixNano())
			}
		}
		h.by = out
	})
	return fmt.Sprintf("%s %q %q", h.by, h.o.Me, login)
}

// exe is this git-board's file: another may make other rows.
var exe = sync.OnceValue(func() string {
	p, _ := os.Executable()
	st, err := os.Stat(p)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%q %d %d", p, st.Size(), st.ModTime().UnixNano())
})

func (h *Home) savedAt(r Repo) string { return filepath.Join(h.cacheOf(r.Common), "home-rows") }

// saveRows writes the rows; without them a start reads the repository again.
func (h *Home) saveRows(r Repo, k keptRows) {
	at := h.savedAt(r)
	f, err := os.CreateTemp(filepath.Dir(at), "home-rows-*") // no folder: no board
	if err != nil {
		return
	}
	err = gob.NewEncoder(f).Encode(saved{h.savedBy(r.login), exe(), k.mark, k.more, k.rows.waits, k.rows.news, k.rows.by, k.rows.work, k.rows.repo, k.addresses})
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.Rename(f.Name(), at)
	}
	if err != nil {
		_ = os.Remove(f.Name())
	}
}

// loadRows reads them back. Whether they hold is the mark's to say.
func (h *Home) loadRows(r Repo) (keptRows, bool) {
	f, err := os.Open(h.savedAt(r))
	if err != nil {
		return keptRows{}, false
	}
	defer f.Close()
	var s saved
	if gob.NewDecoder(f).Decode(&s) != nil || s.By != h.savedBy(r.login) {
		return keptRows{}, false
	}
	k := keptRows{old: s.Exe != exe(), mark: s.Mark, more: s.More, addresses: s.Addresses, rows: rows{waits: s.Waits, news: s.News, by: s.Seen, work: s.Work, repo: s.Repo}}
	k.asleep = k.rows.repo.lists()
	return k, true
}

// Rouse opens the boards whose rows came from a file, on half the cores, so
// that a search finds them open, and reads the old ones again. Then it has
// each make its index of words, where a person would wait for it.
func (h *Home) Rouse(ctx context.Context) {
	h.mu.Lock()
	var repos []Repo
	if h.last != nil {
		repos = h.last.found.Repos
	}
	h.mu.Unlock()
	var next, read atomic.Int64
	var wg sync.WaitGroup
	for range max(1, runtime.GOMAXPROCS(0)/2) {
		wg.Go(func() {
			for i := int(next.Add(1)) - 1; i < len(repos) && ctx.Err() == nil; i = int(next.Add(1)) - 1 {
				if asleep, old := h.asleep(repos[i]); asleep || old {
					read.Add(1)
					h.slots <- struct{}{}
					h.rowsOf(ctx, repos[i], time.Now(), old)
					<-h.slots
				}
				if h.unready(repos[i]) {
					h.slots <- struct{}{}
					h.ready(ctx, repos[i])
					<-h.slots
				}
			}
		})
	}
	wg.Wait()
	if read.Load() > manyRead { // what that took is twice what stays, and Go gives it back slowly
		debug.FreeOSMemory()
	}
}

// manyRead boards leave enough behind to be worth a collection.
const manyRead = 20

// unready says that a repository's open board has not looked for a word yet.
func (h *Home) unready(r Repo) bool {
	h.mu.Lock()
	b := h.kept[r.Common].board
	h.mu.Unlock()
	if b == nil {
		return false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.r != nil && !b.ready
}

// ready has a board look for a word: the first time it makes the index, and
// each time it learns the words. One that fails is a search's to tell.
func (h *Home) ready(ctx context.Context, r Repo) {
	h.mu.Lock()
	b := h.kept[r.Common].board
	h.mu.Unlock()
	if b == nil {
		return
	}
	_, _ = b.ask(ctx, h.patience, func(ctx context.Context, rd *app.Reader) error {
		b.ready = true
		_, err := rd.Search(ctx, "word", time.Now())
		return err
	})
}

// asleep says that a repository's board is not open yet, and has issues, and
// whether its rows are old: they hold no longer then, for the next to ask.
func (h *Home) asleep(r Repo) (asleep, old bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	k := h.kept[r.Common]
	asleep, old = k.asleep, k.old
	if old {
		k.asleep, k.old, k.mark = false, false, ""
		h.kept[r.Common] = k
	}
	return asleep, old
}

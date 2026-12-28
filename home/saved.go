package home

import (
	"cmp"
	"context"
	"encoding/gob"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// The rows of each repository are kept beside its cache too, with their
// mark: home starts with them, and reads again what moved since. A board
// is opened when something asks it (Rouse).

// saved is a repository's rows in a file.
type saved struct {
	By        string // savedBy
	Mark      string
	More      []string
	Waits     []Waiting
	News      []News
	Seen      string // rows.by
	Work      []Checkout
	Repo      Repository
	Addresses map[string]string
}

// savedBy names what the rows depend on that no mark has: this git-board,
// the person, and git's own settings. A file that those include is not in
// it: a change there shows the next day, which every mark has.
func (h *Home) savedBy(login string) string {
	h.byOnce.Do(func() {
		home, _ := os.UserHomeDir()
		exe, _ := os.Executable()
		out := fmt.Sprintf("1 %q", os.Getenv("GIT_BOARD_ME"))
		for _, p := range []string{exe, os.Getenv("GIT_CONFIG_GLOBAL"), filepath.Join(home, ".gitconfig"),
			filepath.Join(cmp.Or(os.Getenv("XDG_CONFIG_HOME"), filepath.Join(home, ".config")), "git", "config")} {
			if st, err := os.Stat(p); err == nil {
				out += fmt.Sprintf(" %q %d %d", p, st.Size(), st.ModTime().UnixNano())
			}
		}
		h.by = out
	})
	return fmt.Sprintf("%s %q %q", h.by, h.o.Me, login)
}

func (h *Home) savedAt(r Repo) string { return filepath.Join(h.cacheOf(r.Common), "home-rows") }

// saveRows writes the rows; without them a start reads the repository again.
func (h *Home) saveRows(r Repo, k keptRows) {
	at := h.savedAt(r)
	f, err := os.CreateTemp(filepath.Dir(at), "home-rows-*") // no folder: no board
	if err != nil {
		return
	}
	err = gob.NewEncoder(f).Encode(saved{h.savedBy(r.login), k.mark, k.more, k.rows.waits, k.rows.news, k.rows.by, k.rows.work, k.rows.repo, k.addresses})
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
	k := keptRows{mark: s.Mark, more: s.More, addresses: s.Addresses, rows: rows{waits: s.Waits, news: s.News, by: s.Seen, work: s.Work, repo: s.Repo}}
	k.asleep = k.rows.repo.lists()
	return k, true
}

// Rouse opens the boards whose rows came from a file, one at a time, so
// that a search finds them open.
func (h *Home) Rouse(ctx context.Context) {
	h.mu.Lock()
	var repos []Repo
	if h.last != nil {
		repos = h.last.found.Repos
	}
	h.mu.Unlock()
	for _, r := range repos {
		if ctx.Err() != nil {
			return
		}
		if h.asleep(r) {
			h.slots <- struct{}{}
			h.rowsOf(ctx, r, time.Now(), false)
			<-h.slots
		}
	}
}

// asleep says that a repository's board is not open yet, and has issues.
func (h *Home) asleep(r Repo) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.kept[r.Common].asleep
}

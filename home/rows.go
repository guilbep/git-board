package home

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/domain/issues"
)

const (
	// atOnce is how many boards are open at most: memory and file handles
	// do not grow with the folder.
	atOnce = 8
	// patience is what a repository gets before its row says "too slow".
	patience = 30 * time.Second
	// forget is how long the cache of a repository not seen is kept.
	forget = 30 * 24 * time.Hour
)

// Options say what a Home reads.
type Options struct {
	Folder string
	// Cache is where each repository gets a folder of its own; "" is
	// git-board/home in the user's cache folder.
	Cache string
	// Me is the login that is you in a clone without a board.me.
	Me string
	// Panes answers the folders open in a terminal (TmuxPanes); nil: none.
	Panes func(context.Context) []string
	// Runs says that the board of a git directory is served now; nil: the
	// server's file alone says it, one that a killed server left too.
	Runs func(gitDir string) bool
	// Program is git-board itself, which syncs a board (syncall.go).
	Program string
}

// Home reads the repositories under a folder. It keeps their rows, and
// their boards at rest: the issues' lists in memory, no file open.
type Home struct {
	// Before is the environment for a program that a person asks for, as it
	// was before every git was told to only read (app.SealGit).
	Before []string
	// ShowOld has a look answer with old rows (saved.go): its caller calls
	// Rouse after, which reads them again.
	ShowOld bool

	o        Options
	finder   finder
	patience time.Duration
	listing  time.Duration // what a forge gets for its login and its list of repositories
	pages    int           // mostPages
	opened   func()        // told each board opened, for the tests

	mu     sync.Mutex
	kept   map[string]keptRows // by common git directory
	last   *look
	reads  map[string]reading // those that have not ended, by common git directory
	pruned time.Time
	seen   struct { // what was read here before (app.ReadSeen), and its file's stamp
		stamp string
		marks app.Seen
	}
	abouts map[string]keptAbout // by common git directory (about.go)
	sorted []Waiting            // all that waits in order, as Now last put it, of
	of     [][]Waiting          // these, a repository each
	byOnce sync.Once
	by     string        // savedBy's
	slots  chan struct{} // one for each board at work
}

// reading is a read going on, or one that hangs.
type reading struct {
	since time.Time
	done  chan struct{}
}

type keptRows struct {
	mark      string
	more      []string // markOf's
	rows      rows
	partly    bool              // it did not read, or a search read it, which needs no rows: a look reads it again
	board     *resting          // nil without one
	asleep    bool              // the rows are from a file, and the board is not open: a search opens it (saved.go)
	old       bool              // of a day before, or of another git-board (saved.go)
	addresses map[string]string // the issues' full ones, by id
}

// resting is a repository's board, at rest but for who holds it.
type resting struct {
	mu sync.Mutex
	r  *app.Reader // nil once a newer read took its place

	ready bool // it knows its words (Rouse)
	up    bool // its files stay open for a while (awake.go)
	asked time.Time
	timer *time.Timer
}

func (b *resting) close() {
	if b != nil {
		b.mu.Lock()
		defer b.mu.Unlock()
		if b.r != nil {
			b.r.Close()
			b.r = nil
			b.slept()
		}
	}
}

// Rows are what home shows: a page, or git board home ls.
type Rows struct {
	Folder        string            `json:"folder"`
	Waits         []Waiting         `json:"waits"`          // yours, then anyone's, each the oldest first
	News          []News            `json:"news"`           // the newest first
	Work          []Checkout        `json:"work"`           // the last commit first
	Repositories  []Repository      `json:"repositories"`   // by path
	Left          int               `json:"left,omitempty"` // how many of them are not read yet
	Cut           string            `json:"cut,omitempty"`
	Organizations []OrganizationRow `json:"organizations"`
	OnForges      []News            `json:"on_forges"` // what the forges' own lists have beside that, the newest first
	ForgeLists    []ForgeList       `json:"forge_lists"`
}

// Waiting is an issue that waits for you, or for anyone.
type Waiting struct {
	Repository string    `json:"repository"` // its path
	ID         string    `json:"id"`
	Address    string    `json:"address"` // the full one, else a label: what a person calls it
	Title      string    `json:"title"`
	Step       *Step     `json:"step,omitempty"` // none with the cycle off
	What       string    `json:"what"`
	Yours      bool      `json:"yours"`
	Since      time.Time `json:"since"`
	New        *News     `json:"new,omitempty"` // what is new on one of yours: its row of News
}

// Step is where an issue is in its board's cycle.
type Step struct {
	Number int    `json:"number"`
	Of     int    `json:"of"`
	Name   string `json:"name"`
}

// News is an issue with something new for you, as the inbox tells it.
type News struct {
	Repository string    `json:"repository"`
	ID         string    `json:"id"`
	Address    string    `json:"address"` // as Waiting's
	Title      string    `json:"title"`
	What       string    `json:"what"`
	Who        []string  `json:"who"` // who did it, by name
	At         time.Time `json:"at"`  // the last of it
	// Events are the ids of what is new: a page sends them back as read, so
	// that what came after it was drawn stays new
	Events []string `json:"events"`
	// Waits: it waits for you too, where New has this row: a page shows it there
	Waits bool `json:"waits"`
	// URL is where to read it, for an item of a forge's own list alone: its
	// ID is then its address, and Repository host/path
	URL string `json:"url,omitempty"`
}

// Checkout is a worktree, or a main checkout on an issue's branch.
type Checkout struct {
	Repository string   `json:"repository"`
	Dir        string   `json:"dir"`
	Branch     string   `json:"branch,omitempty"` // "" for a detached HEAD
	ID         string   `json:"id,omitempty"`     // the issue its branch names
	Address    string   `json:"address,omitempty"`
	Title      string   `json:"title,omitempty"`
	Step       *Step    `json:"step,omitempty"`
	Agent      string   `json:"agent,omitempty"` // the last commit's Agent: line
	Commit     *app.Tip `json:"commit,omitempty"`
	Terminal   bool     `json:"terminal"` // a tmux pane is in it
}

// The states of a Repository.
const (
	Reading = "reading" // not read yet
	Read    = "read"
	NoBoard = "no-board"
	NotRead = "not-read" // its board can't be read from this disk
	Broken  = "broken"
	Listed  = "listed" // on its forge, with no folder here
)

// Repository is a clone, with its counts, or why it has none.
type Repository struct {
	Path   string `json:"path"`
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"` // for a person; also what of a Read one is missing
	Open   int    `json:"open"`
	Yours  int    `json:"yours"`
	Anyone int    `json:"anyone"`
	// of an organization that the person added:
	Address  string `json:"address,omitempty"` // host/path
	Made     bool   `json:"made,omitempty"`    // home made its folder: it has no code
	Archived bool   `json:"archived,omitempty"`
	Fork     bool   `json:"fork,omitempty"`
	// Issues: it has no board, and the counts are of the issues that home
	// read on its forge
	Issues bool   `json:"issues,omitempty"`
	Later  string `json:"later,omitempty"` // what of those is not read, and why
	// what a person looks for one by (about.go)
	Level   string    `json:"level"` // how much of it is on this computer
	Changed time.Time `json:"changed,omitzero"`
	Origin  string    `json:"origin,omitempty"` // host/path of a clone's origin
	About   *About    `json:"about,omitempty"`  // nil until Describe has read it
	Copied  *Copied   `json:"copied,omitempty"` // of a clone: nil without a copy
}

// lists says that home has a list of its issues.
func (r Repository) lists() bool { return r.State == Read || r.Issues }

// rows are one repository's.
type rows struct {
	waits []Waiting
	news  []News
	by    string // who reads them (app.SeenBy)
	work  []Checkout
	repo  Repository
}

// New makes this process one that only reads: every git it starts from now
// on writes nothing and runs no program of a repository.
func New(o Options) (*Home, error) {
	if o.Cache == "" {
		dir, err := os.UserCacheDir()
		if err != nil {
			return nil, err
		}
		o.Cache = filepath.Join(dir, "git-board", "home")
	}
	if abs, err := filepath.Abs(o.Folder); err == nil { // whatever happens to the folder that it was started in
		o.Folder = abs
	}
	return &Home{Before: app.SealGit(), o: o, patience: patience, listing: time.Minute, pages: mostPages, kept: map[string]keptRows{}, reads: map[string]reading{}, abouts: map[string]keptAbout{}, slots: make(chan struct{}, atOnce),
		finder: finder{readDir: os.ReadDir, levels: maxLevels, folders: maxFolders}}, nil
}

// Look finds the repositories and reads those that changed since the last
// look. One that can't be read is a row that says so. One look at a time:
// Now answers meanwhile. found, when set, is told once the list is known.
func (h *Home) Look(ctx context.Context, found func()) (Rows, error) {
	f, err := h.all(ctx)
	if err != nil {
		return Rows{}, err
	}
	now := time.Now()
	l := &look{found: f, all: make([]rows, len(f.Repos))}
	if h.o.Panes != nil {
		l.panes = h.o.Panes(ctx)
	}
	h.mu.Lock()
	had := map[string]rows{}
	if h.last != nil {
		for i, r := range h.last.found.Repos {
			had[r.Common+"\n"+r.Path] = h.last.all[i]
		}
	}
	for i, r := range f.Repos { // what the last look read, until this one has read it
		var ok bool
		if l.all[i], ok = had[r.Common+"\n"+r.Path]; !ok {
			l.all[i].repo = Repository{Path: r.Path, State: Reading}
		}
	}
	h.last = l
	h.mu.Unlock()
	if found != nil {
		found()
	}

	h.each(len(f.Repos), func(i int) {
		r := h.rowsOf(ctx, f.Repos[i], now, true)
		h.mu.Lock()
		l.all[i] = r
		h.mu.Unlock()
	})
	if err := ctx.Err(); err != nil {
		return Rows{}, err
	}
	h.forget(f.Repos, now)
	return h.Now(), nil
}

// each runs f for 0 to n-1, atOnce at a time for all who ask.
func (h *Home) each(n int, f func(i int)) {
	next := make(chan int)
	var wg sync.WaitGroup
	for range min(atOnce, n) {
		wg.Go(func() {
			for i := range next {
				h.slots <- struct{}{}
				f(i)
				<-h.slots
			}
		})
	}
	for i := range n {
		next <- i
	}
	close(next)
	wg.Wait()
}

// look is what a look found, and the rows read so far, in the same order.
type look struct {
	found Found
	all   []rows
	panes []string
}

// Now are the rows as far as they are read; none before the first list.
func (h *Home) Now() Rows {
	out := Rows{Waits: []Waiting{}, News: []News{}, Work: []Checkout{}, Repositories: []Repository{}, Organizations: []OrganizationRow{}, OnForges: []News{}, ForgeLists: []ForgeList{}}
	h.mu.Lock()
	l := h.last
	var all []rows
	if l != nil {
		all = slices.Clone(l.all)
	}
	h.mu.Unlock()
	if l == nil {
		return out
	}
	out.Folder, out.Cut = l.found.Root, l.found.Cut
	for _, r := range all {
		out.News = append(out.News, r.news...)
		out.Work = append(out.Work, r.work...)
		out.Repositories = append(out.Repositories, r.repo)
		if r.repo.State == Reading {
			out.Left++
		}
	}
	out.Waits = h.waiting(all)
	slices.SortStableFunc(out.News, func(a, b News) int { return b.At.Compare(a.At) })
	seen := map[string]bool{} // two clones, or two boards of one mirror: once
	out.News = slices.DeleteFunc(out.News, func(n News) bool {
		again := seen[n.ID] || n.full() && seen[strings.ToLower(n.Address)]
		seen[n.ID], seen[strings.ToLower(n.Address)] = true, true
		return again
	})
	joinNews(out.Waits, out.News)
	at := func(c Checkout) time.Time {
		if c.Commit == nil {
			return time.Time{}
		}
		return c.Commit.At
	}
	slices.SortStableFunc(out.Work, func(a, b Checkout) int { return at(b).Compare(at(a)) })
	terminals(out.Work, l.found.Repos, l.panes)
	h.withOrganizations(&out, l.found.Repos)
	h.withLists(&out)
	h.withAbout(&out, l.found.Repos)
	return out
}

// waiting is what waits in all, yours first, each the oldest first: a page
// asks again and again, and most times nothing moved.
func (h *Home) waiting(all []rows) []Waiting {
	h.mu.Lock()
	defer h.mu.Unlock()
	same := slices.EqualFunc(h.of, all, func(a []Waiting, b rows) bool {
		return len(a) == len(b.waits) && (len(a) == 0 || &a[0] == &b.waits[0])
	})
	if !same {
		h.of, h.sorted = make([][]Waiting, len(all)), nil
		for i, r := range all {
			h.of[i], h.sorted = r.waits, append(h.sorted, r.waits...)
		}
		slices.SortStableFunc(h.sorted, func(a, b Waiting) int {
			if a.Yours != b.Yours {
				if a.Yours {
					return -1
				}
				return 1
			}
			return cmp.Or(a.Since.Compare(b.Since), cmp.Compare(a.Repository, b.Repository), cmp.Compare(a.ID, b.ID))
		})
	}
	return append([]Waiting{}, h.sorted...)
}

// joinNews gives each issue that waits for you what is new on it.
func joinNews(waits []Waiting, news []News) {
	at := map[string]*News{}
	for i := range news {
		n := &news[i]
		at[n.ID] = n
		if n.full() {
			at[strings.ToLower(n.Address)] = n
		}
	}
	for i := range waits {
		w := &waits[i]
		if !w.Yours {
			break // yours are first
		}
		if n := cmp.Or(at[w.ID], at[strings.ToLower(w.Address)]); n != nil {
			n.Waits = true
			w.New = n
		}
	}
}

// Repo is the repository of the last look at that path, as a row names it.
func (h *Home) Repo(path string) (Repo, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.last == nil {
		return Repo{}, false
	}
	i := slices.IndexFunc(h.last.found.Repos, func(r Repo) bool { return r.Path == path && r.Problem == "" && !r.only })
	if i < 0 {
		return Repo{}, false
	}
	return h.last.found.Repos[i], true
}

// WithoutBoard says that the issues of the repository at that path are its
// forge's: a board opened there has none of them.
func (h *Home) WithoutBoard(path string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.last != nil && slices.ContainsFunc(h.last.all, func(r rows) bool { return r.repo.Path == path && r.repo.Issues })
}

// Server is the folder read, its real path, and the file where the page's
// server for it says where it runs.
func (h *Home) Server() (folder, file string, err error) {
	folder, err = real(h.o.Folder)
	sum := sha256.Sum256([]byte(folder))
	return folder, filepath.Join(h.o.Cache, "servers", hex.EncodeToString(sum[:8])+".json"), err
}

// cacheOf is the repository's folder in the cache.
func (h *Home) cacheOf(common string) string {
	sum := sha256.Sum256([]byte(common))
	return filepath.Join(h.o.Cache, hex.EncodeToString(sum[:]))
}

// rowsOf are a repository's rows: the kept ones while nothing they were
// read from moved. Without look the board alone is asked for: rows may be
// missing.
func (h *Home) rowsOf(ctx context.Context, r Repo, now time.Time, look bool) rows {
	out := rows{repo: Repository{Path: r.Path, State: Broken, Reason: r.Problem}}
	if r.Problem != "" {
		return out
	}
	day := now.Format(time.DateOnly) // an inbox looks some days back
	slow := "too slow: not read in " + h.patience.String()
	marks := h.marks()
	mine := reading{time.Now(), make(chan struct{})}
	var had keptRows
	for looked := false; ; {
		h.mu.Lock()
		var ok bool
		had, ok = h.kept[r.Common]
		other, reads := h.reads[r.Common]
		h.mu.Unlock()
		if !ok && !reads && !looked {
			looked = true
			if k, found := h.loadRows(r); found {
				h.mu.Lock()
				if _, ok := h.kept[r.Common]; !ok {
					h.kept[r.Common] = k
				}
				h.mu.Unlock()
				continue
			}
		}
		if reads { // a second read would wait beside the first
			select {
			case <-other.done:
				continue
			case <-ctx.Done():
			case <-time.After(h.patience - time.Since(other.since)):
			}
			out.repo.Reason = slow
			return out
		}
		if ok && !(look && had.partly) && !(!look && had.asleep) && had.rows.repo.Path == r.Path && len(had.mark) >= len(day) {
			switch at := markOf(r, had.more) + readOf(marks, had.rows); {
			case had.mark[len(day):] != at:
			case had.mark[:len(day)] == day && !had.old:
				return had.rows
			case h.ShowOld: // nothing of it moved but the day
				h.mu.Lock()
				if k := h.kept[r.Common]; k.mark == had.mark {
					k.old = true
					h.kept[r.Common] = k
				}
				h.mu.Unlock()
				return had.rows
			}
		}
		h.mu.Lock()
		if _, reads = h.reads[r.Common]; !reads {
			h.reads[r.Common] = mine
		}
		h.mu.Unlock()
		if !reads {
			break
		}
	}

	ctx, cancel := context.WithTimeout(ctx, h.patience)
	defer cancel()
	type answer struct {
		keptRows
		err error
	}
	done := make(chan answer, 1)
	// on its own: a read of a file that never ends hears no cancel. It is
	// left behind then, and the others go on.
	go func() {
		a := func() (a answer) {
			defer func() { // a board made to break git-board hides no other
				if p := recover(); p != nil {
					a = answer{err: fmt.Errorf("git-board broke on it: %v", p)}
				}
			}()
			a.keptRows, a.err = h.read(ctx, r, now, look)
			if a.mark != "" {
				a.mark = day + a.mark + readOf(marks, a.rows)
			}
			if at := day + markOf(r, a.more) + readOf(marks, had.rows); a.err == nil && a.partly && had.asleep && !had.old && had.mark == at {
				a.rows, a.partly, a.mark = had.rows, false, at // it was opened for a search: the rows still hold
			}
			if a.err == nil {
				a.err = ctx.Err() // too late: no one took its rows
			}
			return a
		}()
		h.mu.Lock()
		var old *resting
		if a.err == nil {
			old, h.kept[r.Common] = h.kept[r.Common].board, a.keptRows
		}
		delete(h.reads, r.Common)
		h.mu.Unlock()
		close(mine.done)
		if a.err == nil && a.mark != "" && !a.partly && !(had.asleep && !had.old && had.mark == a.mark) {
			h.saveRows(r, a.keptRows)
		}
		done <- a
		old.close()
	}()
	var a answer
	select {
	case a = <-done:
	case <-ctx.Done():
		a.err = ctx.Err()
	}
	switch err := a.err; {
	case err == nil:
		return a.rows
	case ctx.Err() != nil:
		out.repo.Reason = slow
	case errors.Is(err, app.ErrNotHere):
		out.repo.State, out.repo.Reason = NotRead, err.Error()+". Open it to read it"
	default:
		out.repo.Reason = app.PlainLine(app.NoCredentials(err.Error()))
	}
	if a.mark != "" && ctx.Err() == nil {
		h.mu.Lock()
		old := h.kept[r.Common]
		h.kept[r.Common] = keptRows{mark: a.mark, rows: out, partly: true}
		h.mu.Unlock()
		old.board.close()
	}
	return out
}

// read opens the board, computes its rows, and puts it to rest.
func (h *Home) read(ctx context.Context, r Repo, now time.Time, look bool) (k keptRows, err error) {
	k = keptRows{rows: rows{repo: Repository{Path: r.Path, State: Read}}}
	none := r.only || r.made && !hasBoard(r.Common)
	if none { // most of an organization's: no git is asked
		k.rows.repo.State, k.rows.repo.Reason = NoBoard, "no board on its forge"
		if r.only {
			k.rows.repo.State, k.rows.repo.Reason = Listed, ""
		}
		if k.rows.repo.Later = r.later(); r.issues == "" {
			k.mark = markOf(r, nil)
			return k, nil
		}
	}
	copied, news := r.copy, 0
	if copied != "" {
		if news, err = h.caughtUp(ctx, r); err != nil {
			copied, err = "", nil // its own board is read
		}
	}
	k.mark = markOf(r, nil) // before the read: what moves meanwhile is read again
	if h.opened != nil {
		h.opened()
	}
	b, err := (*app.Reader)(nil), app.ErrNoBoard
	if !none {
		b, err = app.OpenCopy(ctx, r.Dir, h.cacheOf(r.Common), cmp.Or(h.o.Me, r.login), copied)
	}
	if errors.Is(err, app.ErrNoBoard) {
		if !none {
			k.rows.repo.State, k.rows.repo.Reason, k.rows.repo.Later = NoBoard, "no board here yet: open it to look on origin", r.later()
		}
		if r.issues != "" {
			b, err = app.OpenCopy(ctx, r.issues, app.IssuesView(r.issues), cmp.Or(h.o.Me, r.login), "")
			k.rows.repo.Issues = err == nil
		}
	}
	if errors.Is(err, app.ErrNoBoard) {
		k.rows.work, err = checkouts(ctx, r, nil, nil, nil)
		return k, err
	}
	if err != nil {
		return k, err
	}
	k.board = &resting{r: b}
	defer func() {
		if b.Rest(); err != nil || ctx.Err() != nil { // no one waits for it
			k.board.close()
		}
	}()
	if k.more = b.Files(); len(k.more) > 0 {
		k.mark = markOf(r, k.more)
	}
	list, err := b.Issues(ctx)
	if err != nil {
		return k, err
	}
	if !k.rows.repo.Issues || !r.unnamed { // its addresses are another one's now
		k.addresses = b.Addresses(ctx, list)
	}
	if k.partly = !look; k.partly {
		return k, nil
	}
	name := func(is issues.Issue) string { return k.name(r, is) }
	steps := map[string]*Step{}
	repo := &k.rows.repo
	for _, is := range list {
		if is.Status == "open" {
			repo.Open++
		}
	}
	wait := func(is issues.Issue, step *Step, what string, yours bool, since time.Time) {
		if !r.archived { // nobody can do it
			k.rows.waits = append(k.rows.waits, Waiting{Repository: r.Path, ID: is.ID, Address: name(is), Title: is.Shown, Step: step, What: what, Yours: yours, Since: since})
		}
		if yours {
			repo.Yours++
		} else {
			repo.Anyone++
		}
	}
	k.rows.by = b.SeenBy()
	st, err := b.Status(ctx, now)
	if err != nil {
		return k, err
	}
	for _, n := range append(slices.Clone(st.Opened), st.Follows...) {
		x := News{Repository: r.Path, ID: n.Issue.ID, Address: name(n.Issue), Title: n.Issue.Shown, What: strings.Join(n.News, ", "), Who: []string{}, At: n.Latest, Events: n.Events}
		for _, p := range n.Who {
			x.Who = append(x.Who, p.Name)
		}
		k.rows.news = append(k.rows.news, x)
	}
	if b.CycleOn() {
		g, err := b.Work(ctx)
		if err != nil {
			return k, err
		}
		for _, w := range append(slices.Clone(g.Needs), g.Waiting...) {
			steps[w.Issue.ID] = &Step{Number: w.Step, Of: w.Of, Name: w.Name}
		}
		for _, w := range g.Needs {
			what := w.Waits.What
			if w.Question != nil {
				what = "a question: " + short(w.Question.Body)
			}
			wait(w.Issue, steps[w.Issue.ID], what, w.Question != nil || !w.Waits.Anyone, w.Since)
		}
		repo.Reason = g.Problem
	} else {
		for _, is := range st.Assigned {
			wait(is, nil, "assigned to you", true, is.UpdatedAt)
		}
	}
	why := func(s string) { repo.Reason = strings.TrimPrefix(repo.Reason+"; "+s, "; ") }
	switch n, err := b.Unread(ctx); {
	case err != nil:
		return k, err
	case n == 1:
		why("1 issue does not read")
	case n > 1:
		why(fmt.Sprintf("%d issues do not read", n))
	}
	switch {
	case news == 1:
		why("1 issue has news that your clone does not have")
	case news > 1:
		why(fmt.Sprintf("%d issues have news that your clone does not have", news))
	}
	if b.Anonymous() {
		why(nobody)
	}
	k.rows.work, err = checkouts(ctx, r, list, steps, name)
	return k, err
}

// later is what of its forge's issues is not read.
func (r Repo) later() string {
	if r.lacks == "" && r.comments > 0 {
		return "the comments of " + counted(r.comments, "issue is", "issues are") + " not read yet"
	}
	return r.lacks
}

// hasBoard says that a git directory has refs of a board, without git.
func hasBoard(common string) bool {
	if some, _ := os.ReadDir(filepath.Join(common, "refs", "board")); len(some) > 0 {
		return true
	}
	packed, _ := os.ReadFile(filepath.Join(common, "packed-refs"))
	return bytes.Contains(packed, []byte(" refs/board/"))
}

const nobody = "no one is you here: git board me <id> in it, or --me <login>"

// checkouts are the repository's worktrees, and its main checkout when its
// branch names an issue.
func checkouts(ctx context.Context, r Repo, list []issues.Issue, steps map[string]*Step, name func(issues.Issue) string) ([]Checkout, error) {
	var out []Checkout
	var heads, branches, commits []string
	for _, w := range r.Worktrees {
		c := Checkout{Repository: r.Path, Dir: w.Dir, Branch: w.Branch}
		if is, ok := app.OfBranch(list, w.Branch); ok {
			c.ID, c.Address, c.Title, c.Step = is.ID, name(is), is.Shown, steps[is.ID]
		}
		switch {
		case w.Main && c.ID == "":
			continue
		case w.Branch != "":
			branches = append(branches, w.Branch)
		case isCommit.MatchString(w.Head):
			commits = append(commits, w.Head)
		}
		out, heads = append(out, c), append(heads, cmp.Or(w.Branch, w.Head))
	}
	tips, err := app.Tips(ctx, r.Dir, branches, commits)
	for i := range out {
		if t, ok := tips[heads[i]]; ok {
			out[i].Commit, out[i].Agent = &t, t.Agent
		}
	}
	return out, err
}

var isCommit = regexp.MustCompile(`^[0-9a-f]{40}$`)

// name is what a person calls an issue: its full address, else a label.
func (k keptRows) name(r Repo, is issues.Issue) string {
	if a := k.addresses[is.ID]; a != "" {
		return a
	}
	return label(r, is)
}

// label names an issue that has no full address: its repository's folder,
// and its number or id. No address: nothing reads it back.
func label(r Repo, is issues.Issue) string {
	repo := path.Base(r.Path)
	if repo == "." {
		repo = filepath.Base(r.Dir)
	}
	return strings.TrimSuffix(repo, ".git") + " " + cmp.Or(is.Number, is.ID[:min(7, len(is.ID))])
}

// short is a text's start, on one line.
func short(s string) string {
	r := []rune(app.PlainLine(s))
	if len(r) > 80 {
		return string(r[:79]) + "…"
	}
	return string(r)
}

// terminals marks the checkouts that a pane is in: the deepest one, when a
// worktree is inside another.
func terminals(work []Checkout, repos []Repo, panes []string) {
	open := map[string]bool{}
	for _, p := range panes {
		best := ""
		for _, r := range repos {
			for _, w := range r.Worktrees {
				if len(w.Dir) > len(best) && (p == w.Dir || strings.HasPrefix(p, w.Dir+string(filepath.Separator))) {
					best = w.Dir
				}
			}
		}
		open[best] = true
	}
	for i := range work {
		work[i].Terminal = open[work[i].Dir]
	}
}

// forget drops what is kept of the repositories gone, and once a day, the
// cache of those not seen for long.
func (h *Home) forget(repos []Repo, now time.Time) {
	here := map[string]bool{}
	for _, r := range repos {
		if r.Common != "" {
			here[r.Common] = true
			_ = os.Chtimes(h.cacheOf(r.Common), now, now) // seen; none without a board
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for common, k := range h.kept {
		if !here[common] {
			go k.board.close() // who holds it may wait for h.mu
			delete(h.kept, common)
		}
	}
	if now.Sub(h.pruned) < 24*time.Hour {
		return
	}
	h.pruned = now
	entries, _ := os.ReadDir(h.o.Cache)
	for _, e := range entries {
		st, err := e.Info()
		if err == nil && e.IsDir() && isCache.MatchString(e.Name()) && now.Sub(st.ModTime()) > forget {
			_ = os.RemoveAll(filepath.Join(h.o.Cache, e.Name()))
		}
	}
}

var isCache = regexp.MustCompile(`^[0-9a-f]{64}$`)

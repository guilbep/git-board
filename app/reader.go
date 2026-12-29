package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/guilbep/git-board/conf"
	"github.com/guilbep/git-board/domain/cycle"
	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/domain/people"
	"github.com/guilbep/git-board/kernel"
	"github.com/guilbep/git-board/store"
	"github.com/guilbep/git-board/store/forgecopy"
	"github.com/guilbep/git-board/store/git"
	"github.com/guilbep/git-board/store/md"
	"github.com/guilbep/git-board/tools/branches"
)

// Reading a board without writing (ADR 0026):
// what git-board home opens, in clones that a person made and that may
// be hostile. Nothing changes in the clone, no command or hook that it
// names runs, and nothing asks the network.

// Reader is a board opened to be read. It has no way to write: the board
// itself stays in here, and refuses too.
type Reader struct {
	b  *Board
	me issues.InboxMe // who reads: the zero one is no one
}

var (
	// ErrReadOnly is a write to a board opened by OpenReader.
	ErrReadOnly = issues.ErrReadOnly
	// ErrNotHere is a board that can't be read from this computer's files
	// alone: a PostgreSQL one, or a forge's without its copy.
	ErrNotHere = errors.New("its board is not on this disk")
	// ErrNoBoard is a repository with no issue and no person: git does not
	// fetch a board with a clone.
	ErrNoBoard = errors.New("no board here yet")
)

// sealed says SealGit ran.
var sealed atomic.Bool

// quietConfig is what each git of a sealed process is told over the
// repository's config, which may name programs of its own.
var quietConfig = [][2]string{
	{"core.hooksPath", os.DevNull},
	{"core.fsmonitor", "false"},
	{"credential.helper", ""},      // empty: the helpers named before are dropped
	{"log.showSignature", "false"}, // git log would run gpg.program
	{"merge.renormalize", "false"}, // git merge-tree would run the clean filters
}

// SealGit makes every git that this process starts from now on read only
// what is in the repository: no hook, no program its config names, no lock
// it can do without, no protocol, so no network, a partial clone's missing
// objects included. It is the process's environment: call it before any
// board is opened; a second call changes nothing. It answers the
// environment as it was, but for the variables that name one repository or
// one board: for a child that a person asked for.
func SealGit() (before []string) { return sealGit() }

var sealGit = sync.OnceValue(func() (before []string) {
	for _, k := range []string{
		// a repository named for one command (git board run by an alias)
		"GIT_DIR", "GIT_COMMON_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY",
		"GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_NAMESPACE", "GIT_PREFIX", "GIT_CEILING_DIRECTORIES",
		DatastoreEnv, // one board, for every repository
	} {
		os.Unsetenv(k)
	}
	before = os.Environ()
	os.Unsetenv("GIT_EXTERNAL_DIFF")
	os.Unsetenv("GIT_CONFIG_PARAMETERS")                // git -c's, read after ours
	n, _ := strconv.Atoi(os.Getenv("GIT_CONFIG_COUNT")) // the person's own stay, as safe.directory
	for i, kv := range quietConfig {
		os.Setenv(fmt.Sprintf("GIT_CONFIG_KEY_%d", n+i), kv[0])
		os.Setenv(fmt.Sprintf("GIT_CONFIG_VALUE_%d", n+i), kv[1])
	}
	os.Setenv("GIT_CONFIG_COUNT", strconv.Itoa(n+len(quietConfig)))
	for k, v := range map[string]string{
		"GIT_OPTIONAL_LOCKS": "0", "GIT_ALLOW_PROTOCOL": "none", "GIT_NO_LAZY_FETCH": "1", "GIT_TERMINAL_PROMPT": "0",
	} {
		os.Setenv(k, v)
	}
	sealed.Store(true)
	return before
})

// OpenReader opens the board of the repository at dir, a checkout or a
// bare clone's git directory, to read it alone. What git-board would write
// beside the board (the view) goes in cache, a folder of this repository's
// own that only the user reads. The reader is the person that the clone's
// board.me names, else who has the login me. GIT_BOARD_DATASTORE is
// ignored: it would give every repository the same board.
func OpenReader(ctx context.Context, dir, cache, me string) (*Reader, error) {
	return OpenCopy(ctx, dir, cache, me, "")
}

// OpenCopy is OpenReader of the repository at dir, with the board that the
// git directory board holds in place of its own: home's copy, which has
// what the forge has too. "" is its own.
func OpenCopy(ctx context.Context, dir, cache, me, board string) (*Reader, error) {
	if !sealed.Load() {
		return nil, errors.New("OpenReader before SealGit")
	}
	// git's own word first: it refuses a repository of another user, whose
	// refs git-board could read by itself
	if _, err := gitRun(ctx, dir, "rev-parse", "--git-dir"); err != nil {
		return nil, fatal(err)
	}
	// before anything is kept there: the rest makes what is missing with
	// rights for others
	if err := os.MkdirAll(cache, 0o700); err != nil {
		return nil, err
	}
	b, err := Open(ctx, dir, Options{Who: true, cache: cache, board: board})
	if err != nil {
		return nil, err
	}
	r := &Reader{b: b}
	if err := r.as(ctx, me); err != nil {
		b.Close()
		return nil, err
	}
	return r, nil
}

// as finds who reads.
func (r *Reader) as(ctx context.Context, login string) error {
	b := r.b
	m, err := b.viewer(ctx, "")
	if err == nil {
		r.me = m
		return nil
	}
	if !errors.Is(err, people.ErrNoMe) && !errors.Is(err, ErrNoLogin) {
		return err
	}
	b.Issues.Me, b.People.Me, r.me.Login = "", "", login
	if login == "" {
		return nil
	}
	dir, err := people.Read(ctx, b.Kernel, b.Issues.Avatars)
	if err != nil {
		return err
	}
	for _, id := range slices.Sorted(maps.Keys(dir.ByID)) {
		if slices.ContainsFunc(dir.ByID[id].Accounts, func(a people.Account) bool { return strings.EqualFold(a.Login, login) }) {
			id = dir.First(id)
			b.Issues.Me, b.People.Me, r.me.ID = id, id, string(id)
			return nil
		}
	}
	return nil
}

// Close lets the board go.
func (r *Reader) Close() error { return r.b.Close() }

// Rest lets go of the view's file, of the gits that wait for the next read
// and of what Work computed: a Reader kept for later costs its lists in
// memory, and no handle.
func (r *Reader) Rest() {
	r.b.work.mu.Lock()
	r.b.work.mark, r.b.work.by = "", nil
	r.b.work.mu.Unlock()
	r.b.view.Rest()
	r.b.Kernel.Rest()
	_ = r.b.Kernel.Store().Close() // its idle gits; the store reads on
}

// Wake is Rest undone, for more than one read.
func (r *Reader) Wake() { r.b.view.Wake() }

// Search is the issues a filter matches, as ls answers it, of a board that
// has not moved since Issues read it: nothing asks git again. They are
// shared: to read, not to change.
func (r *Reader) Search(ctx context.Context, filter string, now time.Time) ([]*issues.Issue, error) {
	return r.b.Issues.Refs(r.b.Issues.Still(ctx), issues.ListReq{Filter: filter, Me: r.me.Login, Today: now})
}

// Show is an issue with its history, by any name that show takes.
func (r *Reader) Show(ctx context.Context, name string) (issues.Thread, error) {
	return r.b.Issues.Show(issues.Reading(ctx), name)
}

// Has says that this repository answers to a place, host/path.
func (r *Reader) Has(ctx context.Context, p issues.Place) bool {
	return slices.ContainsFunc(r.b.Issues.Sites(ctx), func(s issues.Site) bool { return s.Same(p) })
}

// Schema is what the board's settings say of its fields.
func (r *Reader) Schema() *issues.Schema { return r.b.Issues.Schema }

// BranchName is Board.BranchName.
func (r *Reader) BranchName(is issues.Issue) string { return r.b.BranchName(is) }

// Anonymous says that no one reads: the clone has no board.me, and no
// login was given.
func (r *Reader) Anonymous() bool { return r.me == issues.InboxMe{} }

// CycleOn says the board's cycle is on: Work answers.
func (r *Reader) CycleOn() bool { return r.b.CycleOn() }

// Work is every open issue's step but the finished ones: what waits for
// the reader or for anyone, and what waits for others.
func (r *Reader) Work(ctx context.Context) (WorkGroups, error) {
	if !r.CycleOn() {
		return WorkGroups{}, ErrCycleOff
	}
	g, err := r.b.workOf(r.b.Kernel.Snapshot(ctx), r.me, true)
	if over := r.b.limit.Over(); over != nil {
		return WorkGroups{}, over
	}
	return g, err
}

// Status is what the reader has to do: the open issues assigned to them,
// and their inbox. No one has none.
func (r *Reader) Status(ctx context.Context, now time.Time) (issues.StatusReport, error) {
	if r.Anonymous() {
		return issues.StatusReport{}, nil
	}
	return r.b.Issues.StatusOf(ctx, r.me, false, now)
}

// Copied says the board is a copy of a forge's issues, whose events get
// new ids when it is made again.
func (r *Reader) Copied() bool {
	return isCopy(r.b.Kernel.Store())
}

func isCopy(ds store.Datastore) bool {
	if ro, ok := ds.(readOnly); ok {
		ds = ro.Datastore
	}
	_, ok := ds.(*forgecopy.Store)
	return ok
}

// Login is who reads, by the name that forges and boards share.
func (r *Reader) Login() string { return r.me.Login }

// SeenBy is who reads, as a mark names them.
func (r *Reader) SeenBy() string { return SeenBy(r.me, r.Copied()) }

// Mark is the mark of the events of th that read answers true for, by
// their place.
func (r *Reader) Mark(th issues.Thread, read func(i int) bool) SeenMark {
	m := SeenMark{By: r.SeenBy(), Issue: th.ID}
	keys := issues.EventKeys(th)
	copied := r.Copied() && th.Address != ""
	if copied {
		m.Address = th.Address
	}
	for i, e := range th.Events {
		if !read(i) {
			continue
		}
		m.Events, m.Until = append(m.Events, e.ID), max(m.Until, e.At.Unix())
		if copied {
			m.Same = append(m.Same, keys[i])
		}
	}
	return m
}

// Issues are all the board's.
func (r *Reader) Issues(ctx context.Context) ([]issues.Issue, error) {
	return r.b.Issues.List(ctx, issues.ListReq{Me: r.me.Login})
}

// Unread is how many issues do not read: no list has them.
func (r *Reader) Unread(ctx context.Context) (int, error) {
	broken, err := r.b.Kernel.Broken(ctx)
	n := 0
	for _, b := range broken {
		if b.Kind == issues.Kind.Name() {
			n++
		}
	}
	return n, err
}

// Addresses are the full addresses of those issues that have one, by id.
func (r *Reader) Addresses(ctx context.Context, list []issues.Issue) map[string]string {
	out := map[string]string{}
	for _, th := range r.b.Issues.WithAddress(ctx, list, "") {
		out[th.ID] = th.Address
	}
	return out
}

// OfBranch is the issue of list that a branch's name names, an open one
// first.
func OfBranch(list []issues.Issue, branch string) (issues.Issue, bool) {
	var closed *issues.Issue
	for i := range list {
		if !branches.Names(branch, list[i]) {
			continue
		}
		if list[i].Status == "open" {
			return list[i], true
		}
		if closed == nil {
			closed = &list[i]
		}
	}
	if closed == nil {
		return issues.Issue{}, false
	}
	return *closed, true
}

// Files are the folders that keep the board outside the git directory of
// the clone, whose files change with it: a Markdown board's.
func (r *Reader) Files() []string {
	if ro, ok := r.b.Kernel.Store().(readOnly); ok {
		if m, ok := ro.Datastore.(*md.Store); ok {
			return []string{filepath.Join(m.Dir(), md.Board)}
		}
	}
	return nil
}

// Tip is the last commit of a checkout.
type Tip struct {
	SHA     string    `json:"sha"`
	Subject string    `json:"subject"`
	At      time.Time `json:"at"`
	Agent   string    `json:"-"` // its Agent: line's role
}

// Tips are the commits that heads name in the repository at dir, by head:
// a branch, else a commit. One git for the branches of all its checkouts.
// A branch without a commit has none.
func Tips(ctx context.Context, dir string, branches, commits []string) (map[string]Tip, error) {
	out := map[string]Tip{}
	const agent = "trailers:key=Agent,valueonly,separator=%x2C"
	read := func(text string) {
		for line := range strings.Lines(text) {
			f := strings.SplitN(strings.TrimSuffix(line, "\n"), "\x1f", 5)
			if len(f) != 5 {
				continue
			}
			at, _ := time.Parse(time.RFC3339, f[2])
			t := Tip{SHA: f[1], At: at, Agent: f[3], Subject: f[4]}
			if a := cycle.ParseAgent(t.Agent); a != nil {
				t.Agent = a.Role
			} else {
				t.Agent = ""
			}
			out[strings.TrimPrefix(f[0], "refs/heads/")] = t
		}
	}
	if len(branches) > 0 {
		args := []string{"for-each-ref", "--format=%(refname)%1f%(objectname)%1f%(committerdate:iso-strict)%1f%(contents:" + agent + ")%1f%(subject)"}
		for _, b := range branches {
			args = append(args, "refs/heads/"+b)
		}
		text, err := gitRun(ctx, dir, args...)
		if err != nil {
			return nil, fatal(err)
		}
		read(text)
	}
	if len(commits) > 0 {
		args := append([]string{"log", "--no-walk", "--format=%H%x1f%H%x1f%cI%x1f%(" + agent + ")%x1f%s", "--end-of-options"}, commits...)
		text, err := gitRun(ctx, dir, append(args, "--")...)
		if err != nil {
			return nil, fatal(err)
		}
		read(text)
	}
	return out, nil
}

// readerGit is the git store of a Reader's dir, and its settings' file. A
// bare clone is that folder itself: Open would look for a repository, and
// for settings, in the folders above it.
func readerGit(ctx context.Context, dir string) (*git.Store, string, error) {
	path := filepath.Join(dir, conf.FileName)
	var g *git.Store
	var err error
	if _, serr := os.Stat(filepath.Join(dir, ".git")); errors.Is(serr, fs.ErrNotExist) {
		g, err = git.OpenGitDir(dir)
	} else {
		g, err = git.Open(ctx, dir)
	}
	if err != nil {
		return nil, "", err
	}
	// a copied repository may have a pipe or a device there: a read of it
	// never ends
	if st, err := os.Stat(path); err == nil && (!st.Mode().IsRegular() || st.Size() > 1<<20) {
		return nil, "", fmt.Errorf("%s is no plain file, or is too large", conf.FileName)
	}
	return g, path, nil
}

// lazyFetchOff says that this git heeds GIT_NO_LAZY_FETCH (2.45, or an
// older one with its security fixes): another writes in the config of a
// partial clone before it finds that no protocol is allowed. Tried on a
// repository of our own in cache, which is removed.
func lazyFetchOff(ctx context.Context, cache string) bool {
	lazyFetch.Lock()
	defer lazyFetch.Unlock()
	if lazyFetch.known {
		return lazyFetch.off
	}
	dir, err := os.MkdirTemp(cache, "lazy-")
	if err != nil {
		return false
	}
	defer os.RemoveAll(dir)
	for _, args := range [][]string{{"init", "-q", "--bare"}, {"config", "extensions.partialClone", "origin"}, {"config", "remote.origin.url", "none"}} {
		if _, err := gitRun(ctx, dir, args...); err != nil {
			return false
		}
	}
	path := filepath.Join(dir, "config")
	before, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	_, _ = gitRun(ctx, dir, "cat-file", "-e", strings.Repeat("1", 40)) // it is not there
	after, err := os.ReadFile(path)
	if err != nil || ctx.Err() != nil {
		return false
	}
	lazyFetch.known, lazyFetch.off = true, string(before) == string(after)
	return lazyFetch.off
}

// lazyFetch is what lazyFetchOff found, once for the process.
var lazyFetch struct {
	sync.Mutex
	known, off bool
}

// readOnly is a datastore that refuses each write. Its folder is the
// cache, not the clone's: what is written there without a thought (the
// view, a lock) lands outside the clone.
type readOnly struct {
	store.Datastore
	cache string
}

func (r readOnly) Add(context.Context, string, string, []byte, string) (string, error) {
	return "", ErrReadOnly
}

func (r readOnly) Folder() string { return r.cache }

func (r readOnly) Caps() store.Caps {
	c := r.Datastore.Caps()
	c.Put, c.Remote, c.Locker = nil, nil, nil
	if c.Counter != nil {
		c.Counter = readOnlyCounter{c.Counter}
	}
	return c
}

type readOnlyCounter struct{ store.Counter }

func (readOnlyCounter) SetCount(context.Context, []byte, string) (string, error) {
	return "", ErrReadOnly
}

// refuseMe is a Reader's people.Service.SetMe.
func refuseMe(context.Context, kernel.ID) error { return ErrReadOnly }

// fatal is git's reason alone, on one line, without its advice.
func fatal(err error) error {
	_, why, ok := strings.Cut(err.Error(), "fatal: ")
	if !ok {
		return err
	}
	why, _, _ = strings.Cut(why, "\n")
	return errors.New(why)
}

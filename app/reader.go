package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/guilbep/git-board/conf"
	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/kernel"
	"github.com/guilbep/git-board/store"
	"github.com/guilbep/git-board/store/git"
)

// Reading a board without writing (docs/plans/257-home.md, decisions 3 and
// 4): what git-board home opens, in clones that a person made and that may
// be hostile. Nothing changes in the clone, no command or hook that it
// names runs, and nothing asks the network.

// Reader is a board opened to be read. It has no way to write: the board
// itself stays in here, and refuses too.
type Reader struct{ b *Board }

var (
	// ErrReadOnly is a write to a board opened by OpenReader.
	ErrReadOnly = issues.ErrReadOnly
	// ErrNotHere is a board that can't be read from this computer's files
	// alone: a PostgreSQL one, or a forge's without its copy.
	ErrNotHere = errors.New("its board is not on this disk")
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
// objects included. It is the process's environment: call it once, before
// any board is opened. It answers the environment as it was, for a child
// that a person asked for.
func SealGit() (before []string) {
	before = os.Environ()
	for _, k := range []string{
		// a repository named for one command (git board run by an alias)
		"GIT_DIR", "GIT_COMMON_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY",
		"GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_NAMESPACE", "GIT_PREFIX", "GIT_CEILING_DIRECTORIES",
		"GIT_EXTERNAL_DIFF",
		"GIT_CONFIG_PARAMETERS", // git -c's, read after ours
	} {
		os.Unsetenv(k)
	}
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
}

// OpenReader opens the board of the repository at dir, a checkout or a
// bare clone's git directory, to read it alone. What git-board would write
// beside the board (the view) goes in cache, a folder of this repository's
// own that only the user reads. GIT_BOARD_DATASTORE is ignored: it would
// give every repository the same board.
func OpenReader(ctx context.Context, dir, cache string) (*Reader, error) {
	if !sealed.Load() {
		return nil, errors.New("OpenReader before SealGit")
	}
	// git's own word first: it refuses a repository of another user, whose
	// refs git-board could read by itself
	if _, err := gitRun(ctx, dir, "rev-parse", "--git-dir"); err != nil {
		return nil, fatal(err)
	}
	if err := os.MkdirAll(cache, 0o700); err != nil {
		return nil, err
	}
	b, err := Open(ctx, dir, Options{Who: true, cache: cache})
	if err != nil {
		return nil, err
	}
	return &Reader{b}, nil
}

// Close lets the board go.
func (r *Reader) Close() error { return r.b.Close() }

// CycleOn says the board's cycle is on: Work answers.
func (r *Reader) CycleOn() bool { return r.b.CycleOn() }

// Work is Board.Work.
func (r *Reader) Work(ctx context.Context, me string, team bool) (WorkGroups, error) {
	return r.b.Work(ctx, me, team)
}

// Status is what the person's board.me names has to do, the cycle off.
func (r *Reader) Status(ctx context.Context, me string, now time.Time) (issues.StatusReport, error) {
	return r.b.Issues.Status(ctx, me, false, now)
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

// Package app opens a board and wires its domains: the one API every
// surface calls (docs/rewrite/design.md, The application). A surface
// decodes a request, calls a service here, and encodes the answer; it
// holds no rule. Errors carry their class: the exit code and the HTTP
// status, decided once.
package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/guilbep/git-board/conf"
	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/domain/issues/mdfiles"
	"github.com/guilbep/git-board/domain/people"
	"github.com/guilbep/git-board/kernel"
	"github.com/guilbep/git-board/store"
	"github.com/guilbep/git-board/store/forgecopy"
	"github.com/guilbep/git-board/store/git"
	"github.com/guilbep/git-board/store/md"
	"github.com/guilbep/git-board/store/pg"
	"github.com/guilbep/git-board/tools/code"
	"github.com/guilbep/git-board/view"

	"github.com/guilbep/git-board/obs"
)

// Board is an open board and its services.
type Board struct {
	Issues *issues.Service
	People *people.Service
	Config *Config
	Views  map[string]issues.View
	Kernel *kernel.Board
	Dir    string // the repository's working directory, or the folder opened
	// Files are a Markdown folder's rendered files; nil on another
	// datastore.
	Files *mdfiles.Folder
	// PRs are the pull requests the cycle reads, the server's cache for
	// its life; nil reads none (the CLI).
	PRs      *PullCache
	clone    *clone
	folder   string // the clone's own, <common dir>/board: a Reader's datastore names another
	readOnly bool   // a Reader's
	signs    bool   // this is the person's own computer: what they write is signed (signing.go)
	limit    *code.Limit
	view     *view.View // a Reader's, which rests between two reads
	*keeps
}

// keeps is what a board has read, for its life: the board as another person
// (As) shares it, as none of it is one person's, or it says whose.
type keeps struct {
	work workKept // what the Work page computed (work.go)
	// forges keeps the remotes and the forges found in them (forges.go)
	forges forgeCache
	runs   lastRuns
	came   kept[map[kernel.ID]cameFrom] // what the last sync brought in (camein.go)
	code   codeKept                     // the code's reads an issue's cycle makes (evidence.go)
	links  linkRefs                     // the issues a link's value names (links.go)
	seals  kept[*seals]                 // the base's signers file (signing.go)
	silent keySilent                    // a key that did not answer (signing.go)
	asked  asked                        // what waits for a passkey (passkey.go)
	place  placeKept                    // the private place's setting (findingsplace.go)
}

// Options say how to open a board.
type Options struct {
	// Who reads the clone's board.me and board.avatars: what show and log
	// print of people, @me, and every write.
	Who bool
	// Warm starts reading an entity's packs at once: show and log read
	// one.
	Warm bool
	// Notice is told what a read leaves aside (an entity broken, a
	// counter that doesn't read), as v1 logs it.
	Notice issues.Notice
	// Server is a long-lived process: it keeps the forges' records whole
	// in memory (issues.Service.Long), where a command reads what it asks.
	Server bool
	// cache makes the board one to read (OpenReader): every write is
	// refused, and what is written beside a board goes in this folder.
	cache string
	// board is a git directory whose board is read in place of a git
	// board's own (OpenCopy).
	board string
}

// Open opens the board of the repository holding dir: the datastore the
// clone names (GIT_BOARD_DATASTORE, else its board.datastore: git, a
// markdown:<dir> folder, a postgres:// URL), its view (in
// <common dir>/board/v2/view.db, or in the board's PostgreSQL database;
// v1's index is v1's), .git-board.toml, and with o.Who who writes.
func Open(ctx context.Context, dir string, o Options) (*Board, error) {
	settled := make(chan set, 1)
	go func() { settled <- settings(ctx, dir, o.cache == "") }() // git config runs while the rest opens
	var g *git.Store
	var path string
	var err error
	if o.cache != "" {
		g, path, err = readerGit(ctx, dir)
	} else if g, err = git.Open(ctx, dir); err == nil {
		path = configPath(dir)
	}
	if err != nil {
		return nil, err
	}
	f, err := conf.Load(settingsPath(path))
	if err != nil {
		return nil, err
	}
	set := <-settled
	if set.err != nil {
		return nil, set.err
	}
	if o.cache != "" && set.partial && !lazyFetchOff(ctx, o.cache) {
		return nil, errors.New("a partial clone, and this git fetches what it lacks into it: git 2.45 can be told not to")
	}
	cfg, err := ReadConfig(f, set.experimental)
	if err != nil {
		return nil, err
	}
	if o.Notice != nil {
		if v := f.Version(); v > conf.Current {
			o.Notice("warning: %s is schema %d, newer than this git-board's %d: it reads what it knows, writes nothing to it, and ignores the rest; upgrade git-board", f.Path(), v, conf.Current)
		}
		for _, k := range f.Unknown() {
			o.Notice("warning: %s: %s: git-board doesn't know this key, ignored (git board lint)", f.Path(), k)
		}
	}
	schema, views := cfg.Schema, cfg.Views
	ds, err := openDatastore(ctx, g, dir, set.datastore, o.cache)
	if err != nil {
		return nil, err
	}
	mine := ds.Folder()
	if o.board != "" && ds == store.Datastore(g) {
		if ds, err = git.OpenGitDir(o.board); err != nil {
			return nil, err
		}
	}
	// the clone's: the inbox, the security findings
	if o.cache != "" {
		heads, err := ds.Heads(ctx, issues.Kind.Name(), people.Kind.Name())
		if err == nil && len(heads) == 0 {
			err = ErrNoBoard
		}
		if err != nil {
			ds.Close()
			return nil, err
		}
		ds = readOnly{ds, o.cache}
	}
	if o.Warm && ds == store.Datastore(g) {
		go g.Warm(ctx)
	}
	var v kernel.View
	if c := ds.Caps(); c.Shared && c.SQL != nil {
		v, err = view.OpenPG(ctx, c.SQL.DSN(), filepath.Join(ds.Folder(), "v2", "pg"))
	} else {
		v, err = view.Open(ctx, filepath.Join(ds.Folder(), "v2", "view.db"))
	}
	if err != nil {
		ds.Close()
		return nil, fmt.Errorf("opening the view: %w", err)
	}
	kb, err := kernel.Open(ctx, ds, v, issues.Kind, people.Kind)
	if err != nil {
		v.Close()
		return nil, err
	}
	// ponytail: view.PG keeps no records: a PostgreSQL board's processes
	// read every sync entity; add the three tables to its pgSchema and the
	// kernel.Records methods with pgx when such a board is measured slow.
	rows, _ := v.(kernel.Records)
	c := &clone{dir: dir}
	b := &Board{keeps: &keeps{}, Kernel: kb, Config: cfg, Views: views, Dir: dir, clone: c,
		Issues: &issues.Service{Board: kb, Schema: schema, Avatars: people.Forge, Notice: o.Notice, Kept: &issues.KeptList{}, Records: &issues.KeptRecords{}, RecordRows: rows, Long: o.Server, Folder: mine, ReadOnly: o.cache != "", Views: views, Held: cfg.Held,
			GitHub: cfg.gitHubRepo()},
		People: &people.Service{Board: kb, Avatars: people.Forge, SetMe: c.setMe}}
	if b.folder, b.readOnly = mine, o.cache != ""; b.readOnly {
		b.People.SetMe = refuseMe
		b.limit = &code.Limit{Max: 256 << 20}
		b.view, _ = v.(*view.View)
	}
	copied := isCopy(ds)
	b.Issues.Marks = func(me issues.InboxMe) issues.Marks { return ReadSeen().Of(SeenBy(me, copied)) }
	b.signs = o.Who && !b.readOnly
	b.asks()
	if o.Who {
		b.Issues.Me, b.Issues.Avatars = kernel.ID(set.me), people.ParseAvatars(set.avatars)
		b.People.Me, b.People.Avatars = b.Issues.Me, b.Issues.Avatars
	}
	if m, ok := ds.(*md.Store); ok { // its files: read in before each write, rendered after
		notice := o.Notice
		if notice == nil {
			notice = func(string, ...any) {}
		}
		b.Files = mdfiles.Open(m.Dir(), ds.Folder(), m.LockFiles, b.Issues, notice)
	}
	return b, nil
}

// asks gives the issues what they ask of the board that they are of.
func (b *Board) asks() {
	b.Issues.Left, b.Issues.CameIn, b.Issues.Sites = b.leftForges, b.cameIn, b.sites
	b.Issues.KeptOff = b.keptOff
	b.Issues.StatusGate = b.statusGate // the cycle's gates, when it is on
	if !b.readOnly {
		b.Issues.Signer, b.Issues.Seals = b.sign, b.readSeals
	}
}

// As is the same open board for another person, "" for one who has not chosen
// yet: what they read and write is theirs. set keeps who they choose to be, in
// the place of the clone's board.me. Close the first board, not this one.
func (b *Board) As(me kernel.ID, set func(context.Context, kernel.ID) error) *Board {
	to, is, ps := *b, *b.Issues, *b.People
	is.Me, is.MeName = me, ""
	ps.Me, ps.SetMe = me, set
	to.signs = false // the key here is the server's, and it signs for nobody
	to.Issues, to.People = &is, &ps
	to.asks()
	return &to
}

// Unsigned is the same open board, for who is not at this computer: its key
// signs nothing that they write.
func (b *Board) Unsigned() *Board {
	to, is := *b, *b.Issues
	to.Issues, to.signs = &is, false
	to.asks()
	return &to
}

// DatastoreEnv names the board's datastore, over board.datastore.
const DatastoreEnv = "GIT_BOARD_DATASTORE"

// DatastoreKey is the clone's git config key naming its datastore.
const DatastoreKey = "board.datastore"

// OpenDatastore opens the datastore a board.datastore value names, for
// the repository g at dir: g itself for "" and git. Its own folder stays
// g's (<common dir>/board): the view, the inbox, the sync lock.
func OpenDatastore(ctx context.Context, g *git.Store, dir, name string) (store.Datastore, error) {
	return openDatastore(ctx, g, dir, name, "")
}

// openDatastore is OpenDatastore; with cache, a Reader's folder, it makes
// nothing, and a datastore that isn't on this disk is ErrNotHere.
func openDatastore(ctx context.Context, g *git.Store, dir, name, cache string) (store.Datastore, error) {
	switch {
	case name == "" || name == "git":
		return g, nil
	case strings.HasPrefix(name, md.Prefix):
		folder := strings.TrimSpace(strings.TrimPrefix(name, md.Prefix))
		if !filepath.IsAbs(folder) {
			top, err := gitRun(ctx, dir, "rev-parse", "--show-toplevel")
			if err != nil {
				return nil, err
			}
			folder = filepath.Join(strings.TrimSpace(top), folder)
		}
		if cache != "" {
			return md.OpenToRead(folder, g.Folder(), cache)
		}
		return md.Open(folder, g.Folder())
	case pg.IsURL(name) && cache != "":
		return nil, fmt.Errorf("%w: it is in a PostgreSQL database", ErrNotHere)
	case pg.IsURL(name):
		p, err := pg.Open(ctx, name, g.Folder())
		if err != nil {
			return nil, fmt.Errorf("opening the board's datastore (%s): %s", DatastoreKey, pg.Redact(err.Error()))
		}
		return p, nil
	case name == forgecopy.Name && cache != "":
		s, err := forgecopy.OpenToRead(g.Folder())
		if errors.Is(err, fs.ErrNotExist) {
			err = fmt.Errorf("%w: it is on its forge, and was never read here", ErrNotHere)
		}
		return s, err
	case name == forgecopy.Name: // filled by the sync, M4's
		return forgecopy.Open(ctx, g.Folder())
	}
	return nil, fmt.Errorf("%s %q: git, forge, markdown:<dir>, or a postgres:// URL", DatastoreKey, pg.Redact(name))
}

// Close lets the board go.
func (b *Board) Close() error { return b.Kernel.Close() }

// configPath is the nearest .git-board.toml up to the repository's root,
// else where it goes at that root.
func configPath(dir string) string {
	for {
		p := filepath.Join(dir, conf.FileName)
		if _, err := os.Stat(p); err == nil {
			return p
		}
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return p
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return conf.FileName
		}
		dir = parent
	}
}

// set is the clone's settings.
type set struct {
	me, avatars, datastore string
	experimental           []string // nil: unset
	partial                bool     // a partial clone: git fetches the objects it lacks
	err                    error
}

// settings are the clone's board.me and board.datastore, from its own
// config only (data-model.md, Me; v1's board.datastore), and
// board.avatars, from any level: one git. GIT_BOARD_DATASTORE wins over
// board.datastore, but for a Reader (env false).
func settings(ctx context.Context, dir string, env bool) (s set) {
	defer func() {
		if v := os.Getenv(DatastoreEnv); v != "" && env {
			s.datastore = v
		}
	}()
	out, err := gitRun(ctx, dir, "config", "--show-scope", "--get-regexp", `^(board\.(me|avatars|datastore|experimental)|remote\..*\.(promisor|partialclonefilter)|extensions\.partialclone)$`)
	if ee := (*exec.ExitError)(nil); errors.As(err, &ee) && ee.ExitCode() == 1 {
		return s // none is set
	}
	if err != nil {
		return set{err: err}
	}
	for line := range strings.SplitSeq(strings.TrimSpace(out), "\n") {
		scope, kv, _ := strings.Cut(line, "\t")
		k, v, _ := strings.Cut(kv, " ")
		switch {
		case k == "board.me" && scope == "local":
			s.me = v
		case k == "board.datastore" && scope == "local":
			s.datastore = v
		case k == "board.avatars":
			s.avatars = v // the last level wins, as git's --get
		case k == LocalExperimental:
			s.experimental = SplitFeatures(v)
		case strings.HasSuffix(k, ".promisor") || strings.HasSuffix(k, ".partialclonefilter") || k == "extensions.partialclone":
			s.partial = true
		}
	}
	return s
}

// clone is this clone's own git config: who writes.
type clone struct{ dir string }

// setMe writes board.me in the clone's own config, never the global one.
func (c *clone) setMe(ctx context.Context, id kernel.ID) error {
	_, err := gitRun(ctx, c.dir, "config", "--local", "board.me", string(id))
	return err
}

// GitConfig is a git config value at any level, "" when unset: user.name
// for me --new.
func (b *Board) GitConfig(ctx context.Context, key string) string {
	out, err := gitRun(ctx, b.Dir, "config", "--get", key)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

func gitRun(ctx context.Context, dir string, args ...string) (string, error) {
	return gitStdin(ctx, dir, nil, args...)
}

// gitStdin runs git as gitRun does, stdin given.
func gitStdin(ctx context.Context, dir string, stdin []byte, args ...string) (string, error) {
	out, err := gitOnce(ctx, dir, stdin, args...)
	for git.ClearCutOff(err) {
		out, err = gitOnce(ctx, dir, stdin, args...)
	}
	return out, err
}

func gitOnce(ctx context.Context, dir string, stdin []byte, args ...string) (_ string, err error) {
	ctx, end := obs.Start(ctx, "git "+args[0])
	defer func() { end(err) }()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	cmd.Cancel, cmd.WaitDelay = func() error { return cmd.Process.Signal(os.Interrupt) }, 5*time.Second // git then removes its lock files
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return string(out), nil
}

// Views reads the views .git-board.toml names, without opening the board.
func Views(dir string) (map[string]issues.View, error) {
	f, err := conf.Load(configPath(dir))
	if err != nil {
		return nil, err
	}
	views, probs := issues.Declare(f).Views()
	if len(probs) > 0 {
		return nil, fmt.Errorf("%s: %w", conf.FileName, probs[0])
	}
	return views, nil
}

// AvatarsKey is the git config key saying where pictures come from.
const AvatarsKey = "board.avatars"

// SetAvatars writes board.avatars: forge, gravatar or none; "" unsets
// it, back to forge. Global writes it at git's global level, so every
// repository of the user reads it; a local one is read over it.
func (b *Board) SetAvatars(ctx context.Context, mode string, global bool) error {
	switch mode {
	case "":
		_, err := gitRun(ctx, b.Dir, "config", scopeFlag(global), "--unset-all", AvatarsKey)
		if ee := (*exec.ExitError)(nil); errors.As(err, &ee) && ee.ExitCode() == 5 {
			return nil // it wasn't set
		}
		return err
	case string(people.Forge), string(people.Gravatar), string(people.None):
		_, err := gitRun(ctx, b.Dir, "config", scopeFlag(global), AvatarsKey, mode)
		return err
	}
	return &Error{Class: Usage, Err: fmt.Errorf("%s %q: forge, gravatar or none", AvatarsKey, mode)}
}

// scopeFlag is where a git config write lands: the clone, or the user.
func scopeFlag(global bool) string {
	if global {
		return "--global"
	}
	return "--local"
}

// SetDatastore names the datastore this clone keeps its board in: the
// board.datastore key of its own git config ("" : git, the default). The
// value is opened first, so a name no datastore understands is refused
// and the clone's board still opens. GIT_BOARD_DATASTORE, when set, wins
// over what this writes.
func (b *Board) SetDatastore(ctx context.Context, value string) error {
	if value != "" && value != "git" {
		g, err := git.Open(ctx, b.Dir)
		if err != nil {
			return err
		}
		ds, err := OpenDatastore(ctx, g, b.Dir, value)
		if err != nil {
			g.Close()
			return &Error{Class: Usage, Err: err}
		}
		ds.Close()
		g.Close()
	}
	if value == "git" {
		value = ""
	}
	if value == "" {
		_, err := gitRun(ctx, b.Dir, "config", scopeFlag(false), "--unset-all", DatastoreKey)
		if ee := (*exec.ExitError)(nil); errors.As(err, &ee) && ee.ExitCode() == 5 {
			return nil // it wasn't set: git is the default
		}
		return err
	}
	_, err := gitRun(ctx, b.Dir, "config", scopeFlag(false), DatastoreKey, value)
	return err
}

// Remotes are the repository's git remotes, by name; kept while git's
// config is unchanged (forgeCache).
func (b *Board) Remotes(ctx context.Context) ([]string, error) {
	c := &b.forges
	rs, err := c.remotes.get(c.stamp(ctx, b.Dir), func() ([]string, error) {
		out, err := gitRun(ctx, b.Dir, "remote")
		return strings.Fields(out), err
	})
	return slices.Clone(rs), err
}

// IndexTexts builds the issues' free-text index now: a server does it in
// the background once it serves, so that its first search is fast; the
// CLI leaves it to the first query that searches.
func (b *Board) IndexTexts(ctx context.Context) error { return b.Kernel.Index(ctx, issues.Kind) }

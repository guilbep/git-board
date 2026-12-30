// Package httpapi is git-board's HTTP API and the web app it serves
// (docs/rewrite/api.md): each route decodes a request, calls app,
// and encodes the answer. No rule lives here.
package httpapi

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/forge"

	"github.com/guilbep/git-board/store"
)

// Server serves one board.
type Server struct {
	log        *slog.Logger
	boards     *boards
	events     broker
	changes    *changeRing // the issues' changes, numbered (changes.go)
	seen       seen
	here       map[string]string // the stamps of this clone's security entries, as last told (events.go, findings)
	configPath string
	own        ownConfig // the server's own writes of .git-board.toml
	gitDir     string
	version    string
	exposed    []string
	proxied    bool
	static     fs.FS
	peers      *peers        // who may connect (peer.go); nil is any user of this computer
	done       chan struct{} // closed when the server stops: the streams end

	runMu      sync.Mutex
	run        *Run // the sync running, or the last one
	runs       int
	asked      []asked         // the summaries that wait for a yes, the newest last (sync.go)
	syncs      sync.WaitGroup  // the run's goroutine: Close waits for it
	syncsEnded bool            // Close came: no run starts
	reading    func()          // stops the read that nobody asked for (readalone.go); nil for none
	base       context.Context // the server's: a run outlives its request

	pulls   *app.PullCache // the cycle's PRs, for the server's life
	project projectState   // the GitHub Project bridge's last run
	relMu   sync.Mutex     // the release runner's fetches and writes (releases.go)
	jobMu   sync.Mutex
	job     *Job // the release job running, or the last one

	device deviceLogin // the device flow (forges.go)

	checksMu sync.Mutex
	checksOn string // the issue whose checks run (checks.go), "" for none

	firstMu sync.Mutex
	first   *app.FirstPull // what the first open of a fresh clone pulled (firstpull.go)

	path    string     // in a Library: lab/maps
	of      string     // the door's name for this board's project
	wrote   func()     // told of each request that may have written; nil for nobody
	door    *forgeDoor // the login at the forge (login.go); nil for none
	persons *persons   // who each login writes as; nil: all as the clone's person
	logins  logins     // the tokens known bad (logins.go)
}

// Options say what a Server serves.
type Options struct {
	Dir         string // the repository's working directory
	Log         *slog.Logger
	Version     string // the binary's
	Me          string // what @me means: serve's --me, GIT_BOARD_ME; "" for who writes
	Exposed     []string
	LoginHeader string      // where it names who logged in (person.go); "" for one person for all
	Login       *ForgeLogin // people log in at the forge of origin (login.go); nil for none
	in          *shelved    // a Library's board (library.go)
	Proxied     bool        // a proxy hands the requests over: none is this machine's
	Static      fs.FS       // the web app's files; nil serves none
	// Open opens the board; nil is app.Open with who writes.
	Open func(ctx context.Context, dir string) (*app.Board, error)
	// Pulls is the cycle's PR cache; nil is a new one, on origin's forge.
	Pulls *app.PullCache

	own *peers // who may connect; nil is any user of this computer
}

// New opens the board at o.Dir and makes its server. Close lets it go.
func New(ctx context.Context, o Options) (*Server, error) {
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	s := &Server{log: o.Log, version: o.Version, exposed: o.Exposed, proxied: o.Proxied, peers: o.own, static: o.Static, done: make(chan struct{}),
		seen: seen{at: map[string]string{}, pending: map[string]string{}}, changes: newChangeRing()}
	s.base = forge.WithRefused(context.WithoutCancel(ctx), func(host, login string) { s.tokenRefused(s.base, host, login) })
	open := o.Open
	if open == nil {
		open = func(ctx context.Context, dir string) (*app.Board, error) {
			return app.Open(ctx, dir, app.Options{Who: true, Server: true, Notice: func(format string, args ...any) {
				s.log.Warn(strings.TrimPrefix(sprintf(format, args...), "warning: "))
			}})
		}
	}
	s.pulls = o.Pulls
	if s.pulls == nil {
		s.pulls = app.NewPullCache()
	}
	opener := open
	open = func(ctx context.Context, dir string) (*app.Board, error) {
		b, err := opener(ctx, dir)
		if err == nil {
			b.PRs = s.pulls
			b.Issues.MeName = o.Me
		}
		return b, err
	}
	bs, err := openBoards(ctx, o.Dir, open, s.observe)
	if err != nil {
		return nil, err
	}
	s.boards = bs
	s.configPath = app.ConfigPath(o.Dir)
	s.gitDir = gitDir(ctx, o.Dir)
	if o.Login != nil {
		t, err := bs.cur.b.OriginForge(ctx)
		if err != nil {
			_ = s.boards.close()
			return nil, fmt.Errorf("--login: %w", err)
		}
		s.door = newForgeDoor(o.Login.at(t), o.Login.Public, s.log)
		s.door.members = o.Login.Members
		s.of = s.door.app.Project
	}
	if o.in != nil {
		s.door, s.of, s.path, s.wrote = o.in.door, o.in.project, o.in.path, o.in.wrote
	}
	if o.LoginHeader != "" {
		if s.persons, err = readPersons(o.LoginHeader, s.gitDir); err != nil {
			_ = s.boards.close()
			return nil, err
		}
	}
	return s, nil
}

// Close stops the streams and closes the board once its requests end.
func (s *Server) Close() error {
	select {
	case <-s.done:
	default:
		close(s.done)
	}
	s.endLooks()
	s.endSyncs()
	return s.boards.close()
}

// Watch tells the pages what changes outside the API, until ctx ends.
func (s *Server) Watch(ctx context.Context, interval time.Duration) { s.watch(ctx, interval) }

// Handler is the API and the web app, behind ADR 0010's checks, each
// request logged.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	s.routes(mux)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, r, s.log, &coded{code: "not-found", status: http.StatusNotFound, err: errNoRoute(r)})
	})
	if s.static != nil {
		mux.Handle("/", static(s.static))
	}
	in := func(next http.Handler) http.Handler { return next }
	if s.door != nil {
		in = func(next http.Handler) http.Handler {
			return s.in(s.door, func(r *http.Request) string { _, p := mux.Handler(r); return p }, next)
		}
	}
	var h http.Handler = withCORS(withGuard(s.log, s.exposed, markLoopback(in(s.withLogin(s.withBoard(withConditional(mux)))))))
	if s.peers != nil {
		h = s.peers.only(h)
	}
	h = withLog(s.log, withNoFrame(h))
	if s.proxied {
		h = behindProxy(h)
	}
	return h
}

// withBoard holds the board for the request, and makes the request one
// snapshot: its reads and writes check the heads once.
func (s *Server) withBoard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/api/events" {
			next.ServeHTTP(w, r)
			return
		}
		h := s.boards.get()
		defer s.boards.release(h)
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			defer s.seen.writes()()
			if s.wrote != nil {
				defer s.wrote()
			}
		}
		// what the request did: its Server-Timing, a slow request's log; a
		// test's own counts when it brings them
		ctx := r.Context()
		counts := store.CountsOf(ctx)
		if counts == nil {
			counts = &store.Counts{}
			ctx = store.WithCounts(ctx, counts)
		}
		if rec, ok := w.(*recorder); ok {
			rec.counts = counts
		}
		ctx = context.WithValue(ctx, boardKey{}, s.as(ctx, h.b))
		ctx = passkeyOf(ctx, r)
		ctx = forge.WithRefused(ctx, func(host, login string) { s.tokenRefused(ctx, host, login) })
		ctx = h.b.Kernel.Snapshot(ctx)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

type boardKey struct{}

// board is the request's board.
func board(ctx context.Context) *app.Board { return ctx.Value(boardKey{}).(*app.Board) }

// boards is the board open now, opened again when who writes or the
// config changes: a request holds the one it started with, which closes
// once the last request holding it ends.
type boards struct {
	reopening sync.Mutex // held through a reopen; mu is for a moment
	dir       string
	open      func(ctx context.Context, dir string) (*app.Board, error)
	observe   func(ctx context.Context, cs []kernelChange)

	mu  sync.Mutex
	cur *held
}

type held struct {
	b       *app.Board
	refs    int
	retired bool
}

func openBoards(ctx context.Context, dir string, open func(context.Context, string) (*app.Board, error), observe func(context.Context, []kernelChange)) (*boards, error) {
	bs := &boards{dir: dir, open: open, observe: observe}
	b, err := bs.opened(ctx)
	if err != nil {
		return nil, err
	}
	bs.cur = &held{b: b}
	return bs, nil
}

func (bs *boards) opened(ctx context.Context) (*app.Board, error) {
	b, err := bs.open(ctx, bs.dir)
	if err != nil {
		return nil, err
	}
	b.Kernel.Observe(bs.observe)
	return b, nil
}

func (bs *boards) get() *held {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	bs.cur.refs++
	return bs.cur
}

func (bs *boards) release(h *held) {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	h.refs--
	if h.retired && h.refs == 0 {
		h.b.Close()
	}
}

// reopen opens the board again, for the requests that start from now.
// One at a time: of two, the last to end has read the file last.
func (bs *boards) reopen(ctx context.Context) error {
	bs.reopening.Lock()
	defer bs.reopening.Unlock()
	b, err := bs.opened(ctx)
	if err != nil {
		return err
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	old := bs.cur
	bs.cur = &held{b: b}
	old.retired = true
	if old.refs == 0 {
		old.b.Close()
	}
	return nil
}

func (bs *boards) close() error {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	bs.cur.retired = true
	if bs.cur.refs == 0 {
		return bs.cur.b.Close()
	}
	return nil
}

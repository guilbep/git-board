package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"syscall"
	"time"

	"github.com/guilbep/git-board/forge"
	boardweb "github.com/guilbep/git-board/web"
)

// Serving a board (ADR 0006, ADR 0010): this machine's loopback, port
// 8080 or the next free one, the web app embedded, and a file in the
// repository saying where it runs, so that a `git board` finds it.

// FirstPort is where a board looks for a free port.
var FirstPort = 8080

// WebApp is the web app's files, embedded (web/dist/spa: Quasar's build;
// empty until `npm run build`).
func WebApp() fs.FS {
	dist, err := fs.Sub(boardweb.DistFS, "dist/spa")
	if err != nil {
		return nil
	}
	return dist
}

// ServeOptions say how to serve.
type ServeOptions struct {
	Dir  string
	Addr string // "": localhost, FirstPort or the next free
	// Public is the https address of a proxy that asks people to log in, and
	// hands their requests to this server; "" for none
	Public string
	// LoginHeader is where that proxy names who logged in: each login then
	// writes as its own person (logins of --public-url, person.go). "": all
	// write as the clone's
	LoginHeader string
	// Login is git-board's application at origin's forge, where people then
	// log in (login.go); it needs Public. nil for none
	Login   *ForgeLogin
	Log     *slog.Logger
	Version string
	Me      string // what @me means: --me, GIT_BOARD_ME; "" for who writes
	AnyUser bool   // on localhost, answer each user of this computer (--any-user)
	// Ready is told the board's URL once it listens.
	Ready func(url string)
	// Watch is how often the changes made outside the API are looked
	// for; 0 is a second.
	Watch time.Duration
}

// The application at the forge that people log in with (--login). They are read
// once, and no program that git-board starts gets them.
const (
	LoginIDEnv     = "GIT_BOARD_LOGIN_ID"
	LoginSecretEnv = "GIT_BOARD_LOGIN_SECRET"
)

// Serve serves the board of the repository at o.Dir until ctx ends.
func Serve(ctx context.Context, o ServeOptions) error {
	log := o.Log
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	var ls []net.Listener
	var exposed []string
	var err error
	host := "localhost"
	if o.Addr == "" {
		if ls, err = listenFree(log); err != nil {
			return fmt.Errorf("no free port from %d: %w", FirstPort, err)
		}
	} else {
		if ls, exposed, err = listen(log, o.Addr, o.Login != nil || o.LoginHeader != ""); err != nil {
			return fmt.Errorf("%w (another server on this port? pass --addr localhost:8090)", err)
		}
		host, _, _ = net.SplitHostPort(o.Addr)
	}
	if o.LoginHeader != "" && o.Public == "" {
		for _, l := range ls {
			l.Close()
		}
		return errors.New("--login-header needs --public-url: without a proxy that asks people to log in, anyone can write that header")
	}
	if o.Login != nil && (o.Public == "" || o.LoginHeader != "" || o.Login.ID == "" || o.Login.Secret == "") {
		for _, l := range ls {
			l.Close()
		}
		return fmt.Errorf("--login needs --public-url, no --login-header, and the application's id and secret in %s and %s", LoginIDEnv, LoginSecretEnv)
	}
	if o.Public != "" {
		name, perr := publicHost(o.Public)
		if perr != nil {
			for _, l := range ls {
				l.Close()
			}
			return perr
		}
		exposed = append(exposed, name)
		if o.Login == nil {
			log.Warn("behind a proxy: who it lets through reads and writes the board, and the forges as you", "url", o.Public)
		} else {
			o.Login.Public = o.Public
		}
	}
	defer func() {
		for _, l := range ls {
			l.Close()
		}
	}()
	var own *peers
	if ips := loopbackOf(ls); ips != nil && !o.AnyUser {
		if own, err = ownUser(ips); err != nil {
			notChecked(log, "this board", err)
		}
		if by := os.Getenv("SUDO_USER"); own != nil && own.uid == 0 && by != "" && by != "root" {
			log.Warn("started with sudo, this board answers root alone, and not " + by + ": start it without sudo")
		}
	}
	s, err := New(ctx, Options{Dir: o.Dir, Me: o.Me, Log: log, Version: o.Version, Exposed: exposed, Proxied: o.Public != "", LoginHeader: o.LoginHeader, Login: o.Login, Static: WebApp(), own: own})
	if err != nil {
		return err
	}
	defer s.Close()
	srv := &http.Server{Handler: s.Handler(), BaseContext: func(net.Listener) context.Context { return ctx },
		ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute, DisableGeneralOptionsHandler: true, ErrorLog: slog.NewLogLogger(log.Handler(), slog.LevelWarn)}
	if own != nil {
		srv.ConnContext = own.conn
	}
	watch, stop := context.WithCancel(ctx)
	defer stop()
	go s.Watch(watch, cmpDuration(o.Watch, time.Second))
	go s.index(watch)
	go s.FirstPull(watch)
	go s.CheckLogins(forge.WithRefused(watch, func(host, login string) { s.tokenRefused(watch, host, login) }))
	errs := make(chan error, len(ls))
	for _, l := range ls {
		go func() { errs <- srv.Serve(l) }()
	}
	inst := Instance{URL: boardURL(host, ls[0]), PID: os.Getpid()}
	b := s.boards.get()
	log.Info("serving", "version", o.Version, "board", b.b.Dir, "datastore", b.b.DatastoreName(), "where", appWhere(b.b), "url", inst.URL)
	s.boards.release(b)
	if s.gitDir != "" {
		// a clone that two users share is served for each: the file stays the
		// first one's, or can't be written
		_, _, others := running(s.gitDir)
		err := errors.New("another user's board runs here")
		if !others {
			err = writeInstance(s.gitDir, inst)
		}
		if err != nil {
			log.Warn("the next git board here won't find this board, and will start another", "why", err.Error())
		} else {
			defer os.Remove(instancePath(s.gitDir))
		}
	}
	if o.Ready != nil {
		o.Ready(inst.URL)
	}
	select {
	case err = <-errs:
	case <-ctx.Done():
	}
	s.Close() // the event streams end, so that Shutdown doesn't wait on them
	wait, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(wait) // the requests running end first, then the board closes
	log.Info("stopped")
	if errors.Is(err, http.ErrServerClosed) {
		err = nil
	}
	return err
}

// index builds the free-text index in the background once the server
// serves (design.md, 4): the first search then finds it built, or waits
// for what is left of it. With the cycle on, the Work page's rows next.
func (s *Server) index(ctx context.Context) {
	h := s.boards.get()
	defer s.boards.release(h)
	start := time.Now()
	if err := h.b.IndexTexts(ctx); err != nil {
		if ctx.Err() == nil {
			s.log.Warn("building the search index", "error", err)
		}
		return
	}
	s.log.Info("search index built", "took", time.Since(start).Round(time.Millisecond))
	if !h.b.CycleOn() {
		return
	}
	// then the Work page's rows, every open issue's thread read once: its
	// first request finds them (a viewer without a login has none)
	start = time.Now()
	if _, err := h.b.Work(ctx, "", true); err == nil {
		s.log.Info("work page read", "took", time.Since(start).Round(time.Millisecond))
	}
}

func cmpDuration(a, b time.Duration) time.Duration {
	if a > 0 {
		return a
	}
	return b
}

// boardURL is where this machine reaches the board: an address on every
// interface as localhost.
func boardURL(host string, l net.Listener) string {
	switch host {
	case "", "0.0.0.0", "::":
		host = "localhost"
	}
	return "http://" + net.JoinHostPort(host, strconv.Itoa(l.Addr().(*net.TCPAddr).Port))
}

// listen opens addr. localhost is both loopback addresses, either
// enough. exposed are the names served beyond the loopback ones: "*" for
// every interface, else addr's host. asks: people log in, so whoever reaches it
// is let do nothing.
func listen(log *slog.Logger, addr string, asks bool) ([]net.Listener, []string, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, nil, err
	}
	if host != "localhost" {
		l, err := net.Listen("tcp", addr)
		if err != nil {
			return nil, nil, err
		}
		switch host {
		case "127.0.0.1", "::1":
			return []net.Listener{l}, nil, nil
		case "", "0.0.0.0", "::":
			if !asks {
				log.Warn("listening on every interface: "+anyone, "addr", addr)
			}
			return []net.Listener{l}, []string{"*"}, nil
		}
		if !asks && loopbackOf([]net.Listener{l}) == nil {
			log.Warn("listening beyond this computer: "+anyone, "addr", addr)
		}
		return []net.Listener{l}, []string{host}, nil
	}
	ls, failed := loopbacks(port)
	for _, err := range failed {
		log.Warn("not listening", "error", err)
	}
	if len(ls) == 0 {
		return nil, nil, failed[0]
	}
	return ls, nil, nil
}

const anyone = "anyone who reaches this port, other users of this computer too, reads and writes the board, and the forges as you"

// loopbacks opens port on 127.0.0.1 and [::1].
func loopbacks(port string) (ls []net.Listener, failed []error) {
	for _, a := range []string{net.JoinHostPort("127.0.0.1", port), net.JoinHostPort("::1", port)} {
		l, err := net.Listen("tcp", a)
		if err != nil {
			failed = append(failed, err)
			continue
		}
		ls = append(ls, l)
	}
	return ls, failed
}

// listenFree takes localhost on FirstPort, else the next port free on
// both loopback addresses (one, on a machine without IPv6): a port
// another server holds on one would send http://localhost:N there.
func listenFree(log *slog.Logger) ([]net.Listener, error) {
	want := 2
	if l, err := net.Listen("tcp", "[::1]:0"); err != nil {
		want = 1
	} else {
		_ = l.Close()
	}
	var err error
	for p := FirstPort; p < FirstPort+100; p++ {
		ls, failed := loopbacks(strconv.Itoa(p))
		if len(ls) >= want {
			return ls, nil
		}
		for _, l := range ls {
			_ = l.Close()
		}
		err = failed[0]
		log.Debug("port taken", "port", p)
	}
	return nil, err
}

// Instance is a running server, as its file in the repository says
// (<git dir>/git-board/server.json, v1's): written once it listens,
// removed when it stops.
type Instance struct {
	URL string `json:"url"`
	PID int    `json:"pid"`
}

func instancePath(gitDir string) string {
	return filepath.Join(gitDir, "git-board", "server.json")
}

func writeInstance(gitDir string, inst Instance) error {
	data, err := json.Marshal(inst)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(instancePath(gitDir)), 0o755); err != nil {
		return err
	}
	return os.WriteFile(instancePath(gitDir), data, 0o644)
}

// Running is the board's server running for the repository at gitDir,
// true when one does: its file names a live process, whose server
// answers that repository. v1's server answers it too (/api/repository):
// one board per repository, whichever binary serves it. The file may come
// with a folder that someone else made: an address elsewhere is not asked.
func Running(gitDir string) (Instance, bool) {
	inst, mine, _ := running(gitDir)
	return inst, mine
}

// Served is Running, or another user's server of the same clone: one that
// answers this user nothing (peer.go).
func Served(gitDir string) (Instance, bool) {
	inst, mine, others := running(gitDir)
	return inst, mine || others
}

func running(gitDir string) (inst Instance, mine, others bool) {
	data, err := os.ReadFile(instancePath(gitDir))
	if err != nil || json.Unmarshal(data, &inst) != nil || !isRunning(inst.PID) || !servedHere(inst.URL) {
		return inst, false, false
	}
	dir, others := servesOf(inst.URL)
	return inst, dir != "" && sameDir(dir, gitDir), others
}

// MayRun is Running for who would move or delete the repository: a live
// process that doesn't say which repository it serves counts as its board.
func MayRun(gitDir string) bool {
	var inst Instance
	data, err := os.ReadFile(instancePath(gitDir))
	if err != nil || json.Unmarshal(data, &inst) != nil || inst.PID <= 0 || !isRunning(inst.PID) {
		return false
	}
	if !servedHere(inst.URL) {
		return true
	}
	dir, _ := servesOf(inst.URL)
	return dir == "" || sameDir(dir, gitDir)
}

// servesOf asks the server at url for its git directory; "" when it says
// none within a second. others: it is another user's, and answers this one
// nothing.
func servesOf(url string) (dir string, others bool) {
	c := http.Client{Timeout: time.Second}
	for _, probe := range []struct{ path, field string }{{"/api/board", "git_dir"}, {"/api/repository", "gitDir"}} {
		resp, err := c.Get(url + probe.path)
		if err != nil {
			return "", false
		}
		var body map[string]any
		read := json.NewDecoder(resp.Body).Decode(&body) == nil
		resp.Body.Close()
		if read && resp.StatusCode == errOtherUser.status && body["code"] == errOtherUser.code {
			return "", true
		}
		if dir, _ := body[probe.field].(string); read && resp.StatusCode == http.StatusOK && dir != "" {
			return dir, false
		}
	}
	return "", false
}

// servedHere says that a URL is a board's root on this machine: at a
// loopback address, or one of its own (--addr).
func servedHere(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	if LoopbackAddr(u.Host) || machineName(u.Hostname()) {
		return true
	}
	ip := net.ParseIP(u.Hostname())
	own, _ := net.InterfaceAddrs()
	return ip != nil && slices.ContainsFunc(own, func(a net.Addr) bool {
		n, ok := a.(*net.IPNet)
		return ok && n.IP.Equal(ip)
	})
}

// isRunning: signal 0 tests the process without touching it, and EPERM
// is one running as another user.
func isRunning(pid int) bool {
	p, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	err = p.Signal(syscall.Signal(0))
	return err == nil || errors.Is(err, syscall.EPERM)
}

func sameDir(a, b string) bool {
	a, errA := filepath.EvalSymlinks(a)
	b, errB := filepath.EvalSymlinks(b)
	return errA == nil && errB == nil && a == b
}

// GitDir is the repository's git directory at dir, absolute; "" outside
// one. A board's server answers it, and Running compares it.
func GitDir(ctx context.Context, dir string) string { return gitDir(ctx, dir) }

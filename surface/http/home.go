package httpapi

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	xhtml "golang.org/x/net/html"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/home"
)

// The home server (ADR 0026): one page over the repositories
// of a folder. It is a server of its own, not a board's: it reads each
// board for a moment (package home) and writes in none. A click opens a
// board on that repository's own server, started here when none runs.

// lookEvery is how old the rows may be before a page that asks has them
// read again.
const lookEvery = 10 * time.Second

// HomeOptions say how to serve a home.
type HomeOptions struct {
	Home *home.Home
	Addr string // "": localhost, FirstPort or the next free; a loopback address alone
	Log  *slog.Logger
	// Command is the program and arguments that serve the board of the
	// repository they run in, and say its URL on a line of the output.
	Command []string
	Static  fs.FS
	// Ready is told the address that opens the page, once: it holds a code
	// after a #. The part before it is the page's.
	Ready func(url string)
	// Say shows a notification of what is new, also with no page open; nil
	// for none. issue is the one that it is of, "" for more than one.
	Say func(ctx context.Context, text, issue string) error
	// Notify has it do so, unless the person's settings say otherwise.
	Notify bool
	// Install is how home starts with the computer; nil: it can't be set here.
	Install *home.Install
	// Build is home.Build of the program, for the app to know a new one.
	Build string
}

type homeServer struct {
	o     HomeOptions
	door  *door
	ctx   context.Context // the server's life, and its children's
	kids  sync.WaitGroup
	stop  context.CancelFunc // ends the server; nil in a test that has none
	wake  chan struct{}      // a setting that tell reads has changed
	moves chan<- *home.Home  // the next home, for another folder (homefolder.go)

	mu      sync.Mutex
	looking bool
	listed  chan struct{} // closed once the look going on, or the last, has its list or its error
	ended   time.Time
	err     error
	opening map[string]*opened // by common git directory
	job     *homeJob           // homejob.go

	device deviceLogin // homesettings.go
}

// opened is a board's server started here.
type opened struct {
	ready chan struct{} // closed once url or err is there
	url   string
	err   error
}

// LoopbackAddr says that addr is one that this machine alone reaches.
func LoopbackAddr(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	return err == nil && slices.Contains([]string{"localhost", "127.0.0.1", "::1"}, host)
}

// ServeHome serves the page until ctx ends, then stops the boards it
// started.
func ServeHome(ctx context.Context, o HomeOptions) error {
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	var ls []net.Listener
	var err error
	host := "localhost"
	switch {
	case o.Addr == "":
		ls, err = listenFree(o.Log)
	case !LoopbackAddr(o.Addr):
		return fmt.Errorf("home shows what is on this computer, and answers it alone: --addr localhost:<port>, not %s", o.Addr)
	default:
		ls, _, err = listen(o.Log, o.Addr, false)
		host, _, _ = net.SplitHostPort(o.Addr)
	}
	if err != nil {
		return err
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	at := boardURL(host, ls[0])
	first := newHomeServer(ctx, o)
	first.stop = stop
	hs := &homes{at: at}
	hs.show(first)
	srv := &http.Server{Handler: hs, BaseContext: func(net.Listener) context.Context { return ctx },
		ReadHeaderTimeout: 10 * time.Second, ErrorLog: slog.NewLogLogger(o.Log.Handler(), slog.LevelWarn)}
	errs := make(chan error, len(ls))
	for _, l := range ls {
		go func() { errs <- srv.Serve(l) }()
	}
	if ips := loopbackOf(ls); ips != nil { // the boards don't say it: home reads their errors alone
		if _, err := ownUser(ips); err != nil {
			notChecked(o.Log, "the boards that home opens", err)
		}
	}
	defer hs.wait() // the boards stop with home
	if o.Ready != nil {
		o.Ready(pageAt(at, first.door.invite()))
	}
	select {
	case err = <-errs:
	case <-ctx.Done():
	}
	stop()
	wait, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(wait)
	if errors.Is(err, http.ErrServerClosed) {
		err = nil
	}
	return err
}

// homePage is the page's path: a board's page has /, and may have run on
// the same port, its service worker with it.
const homePage = "/home/"

func newHomeServer(ctx context.Context, o HomeOptions) *homeServer {
	o.Home.ShowOld = true // rows reads them again behind the answer (Rouse)
	return &homeServer{o: o, door: newDoor(), ctx: ctx, wake: make(chan struct{}, 1), opening: map[string]*opened{}}
}

// handler is the API and the page, behind ADR 0010's checks: this machine
// alone, whatever hands a request over. The API answers the person who
// started home (homedoor.go): a route goes in api, and is behind the door.
func (s *homeServer) handler() http.Handler {
	api := http.NewServeMux()
	Route(api, "GET /api/home", s.rows)
	Route(api, "POST /api/home/open", s.open)
	Route(api, "GET /api/home/icon", s.icon)
	Route(api, "GET /api/home/programs", s.programs)
	Route(api, "PUT /api/home/programs", s.choose)
	Route(api, "GET /api/home/folder", s.lookAtFolder)
	Route(api, "PUT /api/home/folder", s.move)
	Route(api, "GET /api/home/looks", looks)
	Route(api, "PUT /api/home/looks", keepLook)
	Route(api, "GET /api/home/settings", s.settings)
	Route(api, "PUT /api/home/settings", s.set)
	Route(api, "POST /api/home/notifications", s.sayOne)
	Route(api, "GET /api/home/logins", s.hostLogins)
	Route(api, "POST /api/home/logins", s.keepToken)
	Route(api, "GET /api/home/logins/device", s.deviceAtHost)
	Route(api, "POST /api/home/logins/device", s.startDeviceAtHost)
	Route(api, "POST /api/home/start", s.startWith)
	Route(api, "GET /api/home/search", s.search)
	Route(api, "GET /api/home/issue", s.issue)
	Route(api, "POST /api/home/read", s.read)
	Route(api, "POST /api/home/organizations", s.addOrganization)
	Route(api, "DELETE /api/home/organizations", s.rmOrganization)
	Route(api, "POST /api/home/refresh", s.refresh)
	Route(api, "PUT /api/home/refresh", refreshAlone)
	Route(api, "DELETE /api/home/refresh", s.stopWork)
	Route(api, "POST /api/home/stop", s.stopHome)
	Route(api, "POST /api/home/sync", s.syncAll)
	Route(api, "GET /api/home/copies", s.copyHosts)
	Route(api, "POST /api/home/copies", s.makeCopies)
	Route(api, "POST /api/home/get", s.getCode)
	Route(api, "POST /api/home/clones", s.clone)
	Route(api, "DELETE /api/home/clones", s.declone)
	Route(api, "PUT /api/home/kinds", s.kind)
	Route(api, "POST /api/home/sends", s.send)
	Route(api, "POST /api/home/forks", s.fork)
	Route(api, "POST /api/home/worktrees", s.newTree)
	Route(api, "GET /api/home/recipes", s.recipes)
	Route(api, "POST /api/home/recipes", s.run)
	Route(api, "GET /api/home/tidy", s.tidy)
	Route(api, "POST /api/home/tidy", s.tidyUp)
	api.HandleFunc("POST /api/home/code", s.code)
	api.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, r, s.o.Log, &coded{code: "not-found", status: http.StatusNotFound, err: errNoRoute(r)})
	})
	mux := http.NewServeMux()
	mux.Handle("/api/", s.door.known(api))
	mux.HandleFunc("POST /api/home/enter", s.enter) // the one route before the door
	if s.o.Static != nil {
		page := static(s.o.Static)
		files := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// besides the page's own: home asks no other site for a picture
			w.Header().Add("Content-Security-Policy", "img-src 'self' data:")
			page.ServeHTTP(w, r)
		})
		mux.Handle("/", files) // the page's assets, by their absolute paths
		mux.Handle(homePage, http.StripPrefix("/home", files))
		mux.HandleFunc("GET "+homePage+"{$}", func(w http.ResponseWriter, r *http.Request) {
			r.URL.Path = "/library.html"
			files.ServeHTTP(w, r)
		})
		mux.Handle("GET /{$}", http.RedirectHandler(homePage, http.StatusFound))
	}
	return withLog(s.o.Log, withNoFrame(withCORS(withGuard(s.o.Log, nil, notForwarded(loopbackOnly(mux))))))
}

// notForwarded refuses what a proxy hands over from another machine.
func notForwarded(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if slices.ContainsFunc(forwarded, func(h string) bool { return len(r.Header.Values(h)) > 0 }) {
			writeError(w, r, logOf(r.Context()), forbidden(errors.New("home answers this machine only")))
			return
		}
		next.ServeHTTP(w, r)
	})
}

type homeReq struct {
	Again bool `query:"again"` // read now, however recent the rows
}

// homeRes are the rows, and whether they are being read.
type homeRes struct {
	home.Rows
	Yours   int      `json:"yours"`  // how many issues wait for you: waits has the first of them
	Anyone  int      `json:"anyone"` // and for anyone
	Reading bool     `json:"reading"`
	Job     *homeJob `json:"job,omitempty"`
	Alone   bool     `json:"alone"` // the organizations are refreshed every 15 minutes
}

// mostWaits is how many issues of a kind the page is sent, the oldest first:
// a person reads the first ones, and a thousand boards have 90,000.
const mostWaits = 200

// firstWaits are the first of yours and the first of anyone's, and how many
// there are of each. waits has yours first.
func firstWaits(waits []home.Waiting) (first []home.Waiting, yours, anyone int) {
	yours = slices.IndexFunc(waits, func(w home.Waiting) bool { return !w.Yours })
	if yours < 0 {
		yours = len(waits)
	}
	anyone = len(waits) - yours
	first = append([]home.Waiting{}, waits[:min(yours, mostWaits)]...) // [] in JSON, never null
	return append(first, waits[yours:yours+min(anyone, mostWaits)]...), yours, anyone
}

// rows are the rows as far as they are known. Old ones are read again
// beside the answer: a page that asks again sees them come.
func (s *homeServer) rows(ctx context.Context, r homeReq) (homeRes, error) {
	s.mu.Lock()
	if !s.looking && (r.Again || time.Since(s.ended) > lookEvery) {
		listed := make(chan struct{})
		s.looking, s.listed = true, listed
		go func() {
			var once sync.Once
			told := func() { once.Do(func() { close(listed) }) }
			_, err := s.o.Home.Look(s.ctx, told)
			if err == nil { // after what waits: it is looked at first
				s.o.Home.Describe(s.ctx)
			}
			s.mu.Lock()
			s.looking, s.ended, s.err = false, time.Now(), err
			s.mu.Unlock()
			told()
			s.o.Home.Rouse(s.ctx) // a search finds the boards open
		}()
	}
	listed := s.listed
	s.mu.Unlock()
	select {
	case <-listed:
	case <-ctx.Done():
		return homeRes{}, ctx.Err()
	}
	s.mu.Lock()
	reading, err := s.looking, s.err
	s.mu.Unlock()
	if !reading && err != nil {
		return homeRes{}, err
	}
	out := homeRes{Rows: s.o.Home.Now(), Reading: reading, Alone: home.RefreshesAlone()}
	out.Waits, out.Yours, out.Anyone = firstWaits(out.Waits)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.job != nil {
		j := *s.job
		out.Job = &j
	}
	return out, nil
}

type homeIconReq struct {
	Repository string `query:"repository"` // a path of the list
}

// icon is a repository's picture as a data: address. The page's own route
// for it, as an <img> sends no key (homedoor.go).
func (s *homeServer) icon(_ context.Context, r homeIconReq) (map[string]string, error) {
	return map[string]string{"icon": s.o.Home.Icon(r.Repository)}, nil
}

// programs are the editors and the terminals of this computer.
func (s *homeServer) programs(context.Context, struct{}) (home.Programs, error) {
	return s.o.Home.Programs()
}

type homeProgramsReq struct {
	Editor   string `json:"editor"` // an id of the list; "" leaves it as it is
	Terminal string `json:"terminal"`
}

func (s *homeServer) choose(ctx context.Context, r homeProgramsReq) (home.Programs, error) {
	if err := s.o.Home.Choose(ctx, r.Editor, r.Terminal); err != nil {
		return home.Programs{}, on("editor", err)
	}
	return s.o.Home.Programs()
}

type homeStartReq struct {
	Repository string `json:"repository"` // a path of the list
	Dir        string `json:"dir"`        // one of its worktrees; "" for its own checkout
	With       string `json:"with"`       // editor, terminal, files, agent
}

// startWith opens a checkout with a program of this computer. The page says
// which of the list, and never what to run.
func (s *homeServer) startWith(ctx context.Context, r homeStartReq) (struct{}, error) {
	if err := runsCode(ctx, "a program is opened"); err != nil {
		return struct{}{}, err
	}
	return struct{}{}, on("repository", s.o.Home.OpenWith(ctx, r.Repository, r.Dir, r.With))
}

type homeSearchReq struct {
	Filter string `query:"filter"`
	Offset int    `query:"offset"`
	Limit  int    `query:"limit"` // 0: 50; 200 at most
}

// search asks the boards read so far: a page that sees some left asks
// again.
func (s *homeServer) search(ctx context.Context, r homeSearchReq) (home.Results, error) {
	res, err := s.o.Home.Search(ctx, home.SearchReq{Filter: r.Filter, Offset: r.Offset, Limit: cmp.Or(min(max(r.Limit, 0), 200), 50)})
	return res, on("filter", err)
}

type homeIssueReq struct {
	Name string `query:"name"` // home.Issue's
}

// issue is one issue to read. Its texts are another person's: no picture
// in them is fetched, and no link of them leads into this page.
func (s *homeServer) issue(ctx context.Context, r homeIssueReq) (home.Shown, error) {
	th, err := s.o.Home.Issue(ctx, r.Name)
	for i := range th.Events {
		if e := &th.Events[i]; e.Body != "" {
			e.HTML = quiet(render(e.Body, nil))
		}
	}
	return th, err
}

type homeReadReq struct {
	Issues []home.ReadItem `json:"issues"`
}

// read notes what the person has read, beside their settings.
func (s *homeServer) read(ctx context.Context, r homeReadReq) (struct{}, error) {
	for _, x := range r.Issues {
		if x.Events == nil { // all there is now can be more than the page shows
			return struct{}{}, on("issues", &app.Error{Class: app.Usage, Err: errors.New("send events: the ids of what was shown")})
		}
	}
	return struct{}{}, on("issues", s.o.Home.MarkRead(ctx, r.Issues))
}

// quiet is clean HTML that asks nothing of any host: a picture is a link to
// it, and a link that is no whole address is its text.
func quiet(clean string) string {
	var out strings.Builder
	z := xhtml.NewTokenizer(strings.NewReader(clean))
	whole := func(raw string) bool {
		u, err := url.Parse(raw)
		return err == nil && u.Host != "" && (u.Scheme == "https" || u.Scheme == "http")
	}
	for {
		switch z.Next() {
		case xhtml.ErrorToken:
			return out.String()
		case xhtml.StartTagToken, xhtml.SelfClosingTagToken:
			tok := z.Token()
			at := map[string]string{}
			for _, a := range tok.Attr {
				at[a.Key] = a.Val
			}
			switch {
			case tok.Data == "img":
				name := xhtml.EscapeString("Picture: " + cmp.Or(at["alt"], "without a name"))
				if !whole(at["src"]) {
					out.WriteString(name)
					continue
				}
				fmt.Fprintf(&out, `<a href="%s" target="_blank" rel="nofollow noopener noreferrer">%s</a>`, xhtml.EscapeString(at["src"]), name)
				continue
			case tok.Data == "a" && !whole(at["href"]) && !strings.HasPrefix(at["href"], "mailto:"):
				tok.Attr = nil
			}
			out.WriteString(tok.String())
		default:
			out.Write(z.Raw())
		}
	}
}

type openReq struct {
	Repository string `json:"repository"` // a path of the list
	Issue      string `json:"issue"`      // its whole id; "" for the board
}

var wholeID = regexp.MustCompile(`^[0-9a-f]{40}$`)

// open answers where a repository's board runs, started when it does not.
func (s *homeServer) open(ctx context.Context, r openReq) (map[string]string, error) {
	if err := runsCode(ctx, "a board is opened"); err != nil {
		return nil, err
	}
	if r.Issue != "" && !wholeID.MatchString(r.Issue) {
		return nil, invalid("issue", errors.New("an issue is named by its whole id"))
	}
	repo, ok := s.o.Home.Repo(r.Repository)
	if !ok {
		return nil, on("repository", &coded{code: "not-found", status: http.StatusNotFound, err: errors.New("no such repository in the list: read it again")})
	}
	if r.Issue != "" && s.o.Home.WithoutBoard(r.Repository) {
		return nil, on("issue", &app.Error{Class: app.Usage, Err: errors.New("its repository has no board: open it on its forge")})
	}
	at, err := s.board(ctx, repo)
	if err != nil {
		return nil, err
	}
	if r.Issue != "" {
		at += "/#/issues/" + r.Issue
	}
	return map[string]string{"url": at}, nil
}

// board is the URL of the repository's own server: one that runs, from any
// of its checkouts, else one started here, once for the clicks at once.
func (s *homeServer) board(ctx context.Context, repo home.Repo) (string, error) {
	dirs := []string{repo.Dir}
	for _, w := range repo.Worktrees {
		dirs = append(dirs, w.Dir)
	}
	s.mu.Lock()
	o := s.opening[repo.Common]
	s.mu.Unlock()
	if o == nil {
		for _, dir := range dirs {
			if at, ok := runsHere(GitDir(ctx, dir)); ok {
				return at, nil
			}
		}
		s.mu.Lock()
		if o = s.opening[repo.Common]; o == nil && s.ctx.Err() == nil {
			o = &opened{ready: make(chan struct{})}
			s.opening[repo.Common] = o
			s.kids.Add(1)
			go s.start(repo, o)
		}
		s.mu.Unlock()
	}
	if o == nil {
		return "", errors.New("home is stopping")
	}
	select {
	case <-o.ready:
		return o.url, o.err
	case <-time.After(time.Minute): // it goes on: the next click finds it
		return "", errors.New("the board is still starting: try again in a moment")
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

// runsHere is Running for a clone that nobody vouched for: its file may
// name any address, and only one of this machine is asked.
func runsHere(gitDir string) (string, bool) {
	if gitDir == "" {
		return "", false
	}
	var inst Instance
	data, err := os.ReadFile(instancePath(gitDir))
	if err != nil || json.Unmarshal(data, &inst) != nil || !ownBoard(inst.URL) {
		return "", false
	}
	inst, ok := Running(gitDir)
	return inst.URL, ok && ownBoard(inst.URL)
}

// ownBoard says that a URL is a board's root at a loopback address.
func ownBoard(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && LoopbackAddr(u.Host) && servedHere(raw)
}

// start runs the repository's server until home stops. It has the person's
// own environment: they asked for it.
func (s *homeServer) start(repo home.Repo, o *opened) {
	defer s.kids.Done()
	s.catchUp(repo)
	var once sync.Once
	tell := func(url string, err error) { once.Do(func() { o.url, o.err = url, err; close(o.ready) }) }
	cmd := exec.CommandContext(s.ctx, s.o.Command[0], s.o.Command[1:]...)
	cmd.Dir, cmd.Env = repo.Dir, s.o.Home.Before
	cmd.Cancel = func() error {
		if err := cmd.Process.Signal(os.Interrupt); err != nil { // Windows has none
			return cmd.Process.Kill()
		}
		return nil
	}
	cmd.WaitDelay = 8 * time.Second
	said := &tail{}
	cmd.Stderr = said
	out, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err == nil {
		lines := bufio.NewScanner(out)
		for lines.Scan() {
			for f := range strings.FieldsSeq(lines.Text()) {
				if ownBoard(f) {
					s.o.Log.Info("board opened", "repository", repo.Path, "url", f)
					tell(f, nil)
				}
			}
		}
		_, _ = io.Copy(io.Discard, out)
		err = cmd.Wait()
	}
	s.mu.Lock() // the next click starts it again
	delete(s.opening, repo.Common)
	s.mu.Unlock()
	why := app.PlainLine(said.last())
	if why == "" && err != nil {
		why = err.Error()
	}
	if why == "" {
		why = "it named no address on localhost. Run git board in the repository to see where it runs"
	}
	tell("", fmt.Errorf("the board did not start: %s", why))
}

// tail keeps the last line written.
type tail struct {
	mu   sync.Mutex
	data []byte
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.data = append(t.data, p...)
	if len(t.data) > 4096 {
		t.data = slices.Clone(t.data[len(t.data)-4096:])
	}
	return len(p), nil
}

func (t *tail) last() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	lines := bytes.Split(bytes.TrimSpace(t.data), []byte("\n"))
	return string(lines[len(lines)-1])
}

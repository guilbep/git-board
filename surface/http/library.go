package httpapi

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/domain/people"
	"github.com/guilbep/git-board/forge/login"
	"github.com/guilbep/git-board/hosted"
	"github.com/guilbep/git-board/kernel"
)

// The Library on a server (docs/spec/forge.md, The hosted Library): the boards
// of the organizations that it is told, each at /r/<its path>/, and a page in
// front with those that a person may see. One login at the forge is for all,
// and each project is asked for by itself.

const (
	projectsAt = "/r/"

	listEvery = 10 * time.Minute // the organizations' repositories
	takeEvery = time.Minute      // what is new in a project that someone looks at
	restEvery = 10 * time.Minute // and in one that nobody does
	inUse     = 15 * time.Minute
	sendAfter = 2 * time.Second // a write waits so long for the next
	askedAt   = 8               // projects asked for at once, for one person
)

// LibraryOptions say how to serve a Library.
type LibraryOptions struct {
	Disk    *hosted.Disk
	Addr    string
	Public  string // its https address
	Login   ForgeLogin
	Log     *slog.Logger
	Version string
	Static  fs.FS // the page's files; nil for the web app's own
	Ready   func(url string)
}

type library struct {
	o    LibraryOptions
	door *forgeDoor
	ctx  context.Context
	jobs sync.WaitGroup
	room chan struct{} // the boards that ask the forge at once

	mu      sync.Mutex
	at      map[string]*shelf // by the project's id
	listed  bool              // the forge has said what there is, once
	problem string            // why the last list did not come
}

// shelved is what a board has of its Library.
type shelved struct {
	door    *forgeDoor
	project string
	path    string
	wrote   func()
}

// shelf is one project's board.
type shelf struct {
	p    hosted.Project
	s    *Server
	h    http.Handler
	stop context.CancelFunc
	kick chan struct{} // someone wrote

	mu   sync.Mutex
	used time.Time
	late string // why what people wrote is not at the forge yet
}

// ServeLibrary serves the Library until ctx ends.
func ServeLibrary(ctx context.Context, o LibraryOptions) error {
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	if o.Static == nil {
		o.Static = WebApp()
	}
	if o.Public == "" || o.Login.ID == "" || o.Login.Secret == "" {
		return fmt.Errorf("a Library needs --public-url, and the application that people log in to in %s and %s", LoginIDEnv, LoginSecretEnv)
	}
	name, err := publicHost(o.Public)
	if err != nil {
		return err
	}
	ls, exposed, err := listen(o.Log, o.Addr, true)
	if err != nil {
		return err
	}
	defer func() {
		for _, l := range ls {
			l.Close()
		}
	}()
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	l := newLibrary(ctx, o)
	defer l.close()
	srv := &http.Server{Handler: l.handler(append(exposed, name)), BaseContext: func(net.Listener) context.Context { return ctx },
		ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute, ErrorLog: slog.NewLogLogger(o.Log.Handler(), slog.LevelWarn)}
	errs := make(chan error, len(ls))
	for _, x := range ls {
		go func() { errs <- srv.Serve(x) }()
	}
	l.jobs.Go(func() { l.keep(append(exposed, name)) })
	if o.Ready != nil {
		host, _, _ := net.SplitHostPort(o.Addr)
		o.Ready(boardURL(host, ls[0]))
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

func newLibrary(ctx context.Context, o LibraryOptions) *library {
	a := login.App{Kind: o.Disk.Kind, Host: o.Disk.Host, ID: o.Login.ID, Secret: o.Login.Secret, Web: o.Login.Web, API: o.Login.API}
	if a.Web == "" {
		a.Web = strings.TrimSuffix(app.CloneURL(o.Disk.Host, "x"), "/x.git")
	}
	d := newForgeDoor(a, o.Public, o.Log)
	d.many = true
	return &library{o: o, door: d, ctx: ctx, at: map[string]*shelf{}, room: make(chan struct{}, askedAt)}
}

func (l *library) close() {
	l.jobs.Wait()
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, x := range l.at {
		x.stop()
		_ = x.s.Close()
	}
}

// keep opens what is here, then asks the forge what there is, again and again.
func (l *library) keep(exposed []string) {
	l.put(l.o.Disk.Known(), exposed)
	for {
		found, err := l.o.Disk.List(l.ctx, func(path string, err error) {
			l.o.Log.Warn("a repository was not read", "repository", path, "error", err)
		})
		if l.ctx.Err() != nil {
			return
		}
		if err == nil {
			l.put(found, exposed)
		} else {
			l.o.Log.Warn("the forge did not say which repositories there are", "error", err)
		}
		l.mu.Lock()
		l.listed, l.problem = l.listed || err == nil, ""
		if err != nil {
			l.problem = l.door.app.Host + " did not say which projects there are, so a new one is missing here"
		}
		l.mu.Unlock()
		wait := listEvery
		if err != nil {
			wait = takeEvery
		}
		select {
		case <-l.ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// put opens the boards that are new, and closes those that are gone.
func (l *library) put(found []hosted.Project, exposed []string) {
	there := map[string]bool{}
	for _, p := range found {
		there[p.ID] = true
		l.mu.Lock()
		was := l.at[p.ID]
		l.mu.Unlock()
		if was != nil && was.p == p {
			continue
		}
		x, err := l.open(p, exposed)
		if err != nil {
			l.o.Log.Warn("a board does not open", "repository", p.Path, "error", err)
			continue
		}
		l.mu.Lock()
		l.at[p.ID] = x
		l.mu.Unlock()
		if was != nil { // it has another name now
			was.stop()
			_ = was.s.Close()
		}
	}
	l.mu.Lock()
	var gone []*shelf
	for id, x := range l.at {
		if !there[id] {
			gone = append(gone, x)
			delete(l.at, id)
		}
	}
	l.mu.Unlock()
	for _, x := range gone {
		x.stop()
		_ = x.s.Close()
	}
}

func (l *library) open(p hosted.Project, exposed []string) (*shelf, error) {
	x := &shelf{p: p, kick: make(chan struct{}, 1)}
	table := p.Forge(l.o.Disk.Kind, l.o.Disk.Host)
	project := table.Project // a rename keeps GitLab's
	log := l.o.Log.With("repository", p.Path)
	s, err := New(l.ctx, Options{Dir: p.Dir, Log: log, Version: l.o.Version, Exposed: exposed, Proxied: true, Static: l.o.Static,
		in: &shelved{door: l.door, project: project, path: p.Path, wrote: x.wrote},
		Open: func(ctx context.Context, dir string) (*app.Board, error) {
			b, err := app.Open(ctx, dir, app.Options{Server: true, Notice: func(format string, args ...any) {
				log.Warn(strings.TrimPrefix(sprintf(format, args...), "warning: "))
			}})
			if err == nil {
				b.KeepTo(table)
			}
			return b, err
		}})
	if err != nil {
		return nil, err
	}
	ctx, stop := context.WithCancel(l.ctx)
	x.s, x.h, x.stop = s, s.Handler(), stop
	go s.Watch(ctx, 2*time.Second)
	go s.index(ctx)
	l.jobs.Go(func() { l.follow(ctx, x, log) })
	return x, nil
}

func (x *shelf) wrote() {
	select {
	case x.kick <- struct{}{}:
	default:
	}
}

func (x *shelf) touched() { x.mu.Lock(); defer x.mu.Unlock(); x.used = time.Now() }

func (x *shelf) looked() bool { x.mu.Lock(); defer x.mu.Unlock(); return time.Since(x.used) < inUse }

func (x *shelf) lateness() string { x.mu.Lock(); defer x.mu.Unlock(); return x.late }

// follow keeps a board and its forge at the same state: what people write goes
// there within seconds, and what is new there comes within a minute while
// someone looks.
func (l *library) follow(ctx context.Context, x *shelf, log *slog.Logger) {
	wait := time.Duration(0) // what is new since the server ran last
	for last := (time.Time{}); ; {
		every := time.NewTimer(wait)
		wait = takeEvery
		sends := false
		select {
		case <-ctx.Done():
			// a server that stops sends first what people wrote
			select {
			case <-x.kick:
				sends = true
			default:
			}
			if !sends && x.lateness() == "" {
				every.Stop()
				return
			}
		case <-x.kick:
			sends = true
			select {
			case <-ctx.Done():
			case <-time.After(sendAfter):
			}
			select {
			case <-x.kick:
			default:
			}
		case <-every.C:
		}
		every.Stop()
		if !sends && x.lateness() == "" && !x.looked() && time.Since(last) < restEvery {
			continue
		}
		last = time.Now()
		ended := ctx.Err() != nil
		run, end := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Minute)
		l.room <- struct{}{}
		err := x.exchange(run, l.o.Disk, sends)
		<-l.room
		end()
		late := ""
		if err != nil {
			log.Warn("the board and the forge did not meet", "error", err)
			late = "What is new here and at " + l.door.app.Host + " did not meet yet. It is tried again every minute"
		}
		x.mu.Lock()
		x.late = late
		x.mu.Unlock()
		if ended {
			return
		}
	}
}

// exchange takes what the forge has, and sends what it lacks. The code comes
// after what people wrote is safe.
func (x *shelf) exchange(ctx context.Context, d *hosted.Disk, hurried bool) error {
	h := x.s.boards.get()
	defer x.s.boards.release(h)
	var err error
	for range 3 { // someone else may push between the two
		if _, err = h.b.Pull(ctx, app.NumbersRemote); err != nil {
			continue
		}
		if _, err = h.b.Push(ctx, app.NumbersRemote); err == nil {
			break
		}
	}
	if err != nil || hurried {
		return err
	}
	return d.Code(ctx, x.p)
}

func (l *library) shelves() []*shelf {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]*shelf, 0, len(l.at))
	for _, x := range l.at {
		out = append(out, x)
	}
	slices.SortFunc(out, func(a, b *shelf) int { return strings.Compare(strings.ToLower(a.p.Path), strings.ToLower(b.p.Path)) })
	return out
}

// shelfAt is the project whose address path is in, and the address itself.
func (l *library) shelfAt(at string) (x *shelf, prefix string) {
	for _, s := range l.shelves() {
		if p := projectsAt + s.p.Path; len(p) > len(prefix) && (at == p || strings.HasPrefix(at, p+"/")) {
			x, prefix = s, p
		}
	}
	return x, prefix
}

func (l *library) handler(exposed []string) http.Handler {
	files := static(l.o.Static)
	file := func(w http.ResponseWriter, r *http.Request, name string) {
		r = r.Clone(r.Context())
		r.URL.Path, r.URL.RawPath = "/"+name, ""
		files.ServeHTTP(w, r)
	}
	api := http.NewServeMux()
	Route(api, "GET /api/library", l.rows)
	Route(api, "GET /api/library/search", l.search)
	api.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, r, l.o.Log, &coded{code: "not-found", status: http.StatusNotFound, err: errNoRoute(r)})
	})
	own := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if l.door.serves(w, r) {
			return
		}
		inProject := strings.HasPrefix(r.URL.Path, projectsAt)
		if strings.HasPrefix(r.URL.Path, "/api/") || inProject && strings.Contains(r.URL.Path, "/api/") {
			x := l.door.session(r)
			switch {
			case x == nil:
				writeError(w, r, nil, l.door.first())
			case inProject: // none that is here: the same answer as for one that is not theirs
				writeError(w, r, nil, l.door.noProject())
			default:
				w.Header().Set("Cache-Control", "private, no-store")
				api.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), sessKey{}, x)))
			}
			return
		}
		if !inProject {
			if r.URL.Path == "/" {
				file(w, r, "hosted.html")
				return
			}
			files.ServeHTTP(w, r)
			return
		}
		// a project that is not here has a page all the same, that says what the
		// page of another's says
		name := path.Base(r.URL.Path)
		if path.Base(path.Dir(r.URL.Path)) == "icons" {
			name = "icons/" + name
		}
		if _, err := fs.Stat(l.o.Static, name); err == nil && !strings.HasSuffix(r.URL.Path, "/") {
			file(w, r, name)
			return
		}
		boardPage(w, r, file)
	})
	mine := behindProxy(withLog(l.o.Log, withNoFrame(withCORS(withGuard(l.o.Log, exposed, markLoopback(own))))))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		x, prefix := l.shelfAt(r.URL.Path)
		switch {
		case x == nil:
			mine.ServeHTTP(w, r)
		case r.URL.Path == prefix:
			boardPage(w, r, file)
		default:
			x.touched()
			http.StripPrefix(prefix, x.h).ServeHTTP(w, r)
		}
	})
}

// boardPage is a board's page, at an address that ends with a slash: its files are
// named from there.
func boardPage(w http.ResponseWriter, r *http.Request, file func(http.ResponseWriter, *http.Request, string)) {
	if !strings.HasSuffix(r.URL.Path, "/") {
		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, path.Base(r.URL.Path)+"/", http.StatusFound)
		return
	}
	file(w, r, "") // index.html
}

type sessKey struct{}

// each asks f of each project that the person may see, some at a time.
func (l *library) each(ctx context.Context, f func(i int, x *shelf, b *app.Board, a *access)) (int, error) {
	who := ctx.Value(sessKey{}).(*sess)
	all := l.shelves()
	errs := make([]error, len(all))
	room := make(chan struct{}, askedAt)
	var wg sync.WaitGroup
	for i, x := range all {
		wg.Go(func() {
			room <- struct{}{}
			defer func() { <-room }()
			a, err := x.s.accessOf(ctx, l.door, who, "GET /api/issues")
			if errs[i] = err; err != nil {
				return
			}
			h := x.s.boards.get()
			defer x.s.boards.release(h)
			f(i, x, h.b.As(a.person, nil), a)
		})
	}
	wg.Wait()
	for _, err := range errs { // for one project it is a no; for the forge or the login, for all
		c := (*coded)(nil)
		switch {
		case errors.Is(err, login.ErrEnded):
			return 0, l.door.first()
		case errors.As(err, &c) && c.code == "forge-silent":
			return 0, err
		case err != nil && (c == nil || c.code != "no-project"):
			l.o.Log.WarnContext(ctx, "a project was left out of the Library", "error", err)
		}
	}
	return len(all), nil
}

type libraryRes struct {
	Host     string           `json:"host"`
	Me       people.Who       `json:"me"`
	Reading  bool             `json:"reading"` // the forge has not said yet what there is
	Problem  string           `json:"problem,omitempty"`
	Projects []libraryProject `json:"projects"`
	Waits    []libraryIssue   `json:"waits"`
	News     []libraryIssue   `json:"news"`
}

type libraryProject struct {
	Path    string    `json:"path"`
	About   string    `json:"about,omitempty"`
	Open    int       `json:"open"`
	Changed time.Time `json:"changed,omitzero"`
	Late    string    `json:"late,omitempty"`
	Broken  bool      `json:"broken,omitempty"`
}

type libraryIssue struct {
	Project string    `json:"project"`
	ID      string    `json:"id"`
	Number  string    `json:"number,omitempty"`
	Title   string    `json:"title"`
	Status  string    `json:"status"`
	What    string    `json:"what,omitempty"`
	At      time.Time `json:"at"`
}

func issueOf(p string, is issues.Issue, what string, at time.Time) libraryIssue {
	return libraryIssue{Project: p, ID: is.ID, Number: is.Number, Title: is.Shown, Status: is.Status, What: what, At: at}
}

// rows is GET /api/library: the projects that the person may see, and what
// waits for them.
func (l *library) rows(ctx context.Context, _ none) (libraryRes, error) {
	who := ctx.Value(sessKey{}).(*sess).who
	type part struct {
		p           *libraryProject
		waits, news []libraryIssue
	}
	l.mu.Lock()
	res := libraryRes{Host: l.door.app.Host, Me: people.Who{Name: cmp.Or(who.Name, who.Login), Login: who.Login}, Reading: !l.listed && l.problem == "", Problem: l.problem,
		Projects: []libraryProject{}, Waits: []libraryIssue{}, News: []libraryIssue{}}
	l.mu.Unlock()
	var mu sync.Mutex
	parts := map[int]part{}
	n, err := l.each(ctx, func(i int, x *shelf, b *app.Board, a *access) {
		out := part{p: &libraryProject{Path: x.p.Path, About: x.p.About, Late: x.lateness()}}
		var err error
		if out.waits, out.news, err = x.summary(ctx, b, a, out.p); err != nil {
			l.o.Log.WarnContext(ctx, "a board does not read", "repository", x.p.Path, "error", err)
			out.p.Broken = true
		}
		mu.Lock()
		defer mu.Unlock()
		parts[i] = out
	})
	if err != nil {
		return res, err
	}
	for i := range n {
		if p, ok := parts[i]; ok {
			res.Projects = append(res.Projects, *p.p)
			res.Waits = append(res.Waits, p.waits...)
			res.News = append(res.News, p.news...)
		}
	}
	latest := func(a, b libraryIssue) int { return b.At.Compare(a.At) }
	slices.SortStableFunc(res.Waits, latest)
	slices.SortStableFunc(res.News, latest)
	return res, nil
}

func (x *shelf) summary(ctx context.Context, b *app.Board, a *access, p *libraryProject) (waits, news []libraryIssue, err error) {
	ctx = b.Kernel.Snapshot(app.Elsewhere(ctx))
	all, err := b.Issues.List(ctx, issues.ListReq{Filter: ""})
	if err != nil {
		return nil, nil, err
	}
	for _, is := range all {
		if is.Status == "open" {
			p.Open++
		}
		if is.UpdatedAt.After(p.Changed) {
			p.Changed = is.UpdatedAt
		}
	}
	me := ""
	if a.person == "" {
		me = a.Who.Login
	}
	seen := map[string]bool{}
	if b.CycleOn() {
		if g, err := b.Work(ctx, me, false); err == nil {
			for _, r := range g.Needs {
				if r.Mine && !r.Waits.Anyone {
					seen[r.Issue.ID] = true
					waits = append(waits, issueOf(x.p.Path, r.Issue, r.Waits.What, r.Since))
				}
			}
		}
	}
	// a board may have no assignee: then nothing is assigned
	if mine, err := b.Issues.List(ctx, issues.ListReq{Filter: "is:open assignee:@me", Me: a.Who.Login}); err == nil {
		for _, is := range mine {
			if !seen[is.ID] {
				waits = append(waits, issueOf(x.p.Path, is, "assigned to you", is.UpdatedAt))
			}
		}
	}
	if a.person == kernel.ID("") {
		return waits, nil, nil
	}
	st, err := b.Issues.Status(ctx, "", false, time.Now())
	if err != nil {
		return waits, nil, err
	}
	for _, r := range slices.Concat(st.Opened, st.Follows) {
		if len(r.News) > 0 {
			news = append(news, issueOf(x.p.Path, r.Issue, strings.Join(r.News, ", "), r.Latest))
		}
	}
	return waits, news, nil
}

type librarySearchReq struct {
	Q string `query:"q"`
}

type librarySearchRes struct {
	Hits  []libraryIssue `json:"hits"`
	Total int            `json:"total"`
	// Missing are the projects that do not read this filter: a field that they
	// do not have
	Missing []string `json:"missing"`
}

// mostHits is how many a search answers: the last changed.
const mostHits = 50

// search is GET /api/library/search?q=: a filter, in each project that the
// person may see.
func (l *library) search(ctx context.Context, r librarySearchReq) (librarySearchRes, error) {
	res := librarySearchRes{Hits: []libraryIssue{}, Missing: []string{}}
	var mu sync.Mutex
	_, err := l.each(ctx, func(_ int, x *shelf, b *app.Board, a *access) {
		found, err := b.Issues.List(b.Kernel.Snapshot(app.Elsewhere(ctx)), issues.ListReq{Filter: r.Q, Me: a.Who.Login})
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			res.Missing = append(res.Missing, x.p.Path)
			return
		}
		for _, is := range found {
			res.Hits = append(res.Hits, issueOf(x.p.Path, is, "", is.UpdatedAt))
		}
	})
	if err != nil {
		return res, err
	}
	slices.SortFunc(res.Hits, func(a, b libraryIssue) int { return cmp.Or(b.At.Compare(a.At), strings.Compare(a.ID, b.ID)) })
	slices.Sort(res.Missing)
	res.Total = len(res.Hits)
	res.Hits = res.Hits[:min(mostHits, res.Total)]
	return res, nil
}

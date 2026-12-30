package httpapi

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/domain/people"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/login"
	"github.com/guilbep/git-board/kernel"
)

// The login at the forge (docs/spec/forge.md, Three questions), for a server
// that people reach: serve --login. The forge says who a person is, and what
// they can see and do in the project of this board, asked with their own token
// each few minutes. Sessions and tokens are in memory alone: after a restart
// each person goes by the forge again, which mostly asks nothing.

const (
	sessionCookie = "__Host-git-board"
	stateCookie   = "__Host-git-board-login"

	loginPath    = "/login"
	callbackPath = "/login/callback"
	outPath      = "/login/out"

	rightsHold  = 5 * time.Minute     // the forge's answer holds so long
	rightsGrace = 10 * time.Minute    // and so long when it does not answer again
	askAgain    = 30 * time.Second    // after no answer
	stateHold   = 10 * time.Minute    // a person has so long to log in there
	idleHold    = 24 * time.Hour      // a session that nobody uses
	sessionHold = 14 * 24 * time.Hour // any session
)

type forgeDoor struct {
	app      login.App
	many     bool   // of a Library: app names no project
	redirect string // the forge sends people back there
	log      *slog.Logger
	now      func() time.Time

	mu       sync.Mutex
	sessions map[[sha256.Size]byte]*sess // by the hash of the cookie: the memory does not hold one to use
	making   sync.Mutex                  // one person is made at a time

	members bool // only the project's people write
	pace    pace
}

// pace is how much a person who only writes texts may write: anyone with an
// account at the forge can be one, and each text is kept for good.
type pace struct {
	mu   sync.Mutex
	left map[string]allowance // by the account's id
}

type allowance struct {
	n  float64
	at time.Time
}

const (
	paceFirst = 30               // writes at once
	paceEach  = 10 * time.Second // and then one more each
)

// takes says whether the account may write once more now.
func (p *pace) takes(id string, now time.Time) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	has := func(a allowance) float64 { return min(paceFirst, a.n+float64(now.Sub(a.at))/float64(paceEach)) }
	if len(p.left) > 1000 { // those with all of it again say nothing
		maps.DeleteFunc(p.left, func(_ string, a allowance) bool { return has(a) >= paceFirst })
	}
	n := float64(paceFirst)
	if a, ok := p.left[id]; ok {
		n = has(a)
	}
	if n < 1 {
		return false
	}
	if p.left == nil {
		p.left = map[string]allowance{}
	}
	p.left[id] = allowance{n - 1, now}
	return true
}

type sess struct {
	at   time.Time // logged in
	who  login.Account
	used time.Time // under door.mu

	mu    sync.Mutex
	token login.Token
	tried time.Time         // the last question without an answer
	may   map[string]*grant // by project
}

// grant is what a person may do in one project, as last asked.
type grant struct {
	mu      sync.Mutex // one question of it at a time
	rights  login.Rights
	checked time.Time // zero: never
	person  kernel.ID
}

func (x *sess) grant(project string) *grant {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.may[project] == nil {
		x.may[project] = &grant{}
	}
	return x.may[project]
}

// current is the person's token, a new one when it ends.
func (x *sess) current(ctx context.Context, d *forgeDoor) (login.Token, error) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.token.Until.IsZero() || d.now().Before(x.token.Until.Add(-time.Minute)) {
		return x.token, nil
	}
	t, err := d.app.Refresh(ctx, x.token)
	if err == nil {
		x.token = t
	}
	return x.token, err
}

// failed says that the forge gave no answer a moment ago; fails notes it.
func (x *sess) failed(now time.Time) bool {
	x.mu.Lock()
	defer x.mu.Unlock()
	return now.Sub(x.tried) < askAgain
}

func (x *sess) fails(now time.Time) { x.mu.Lock(); defer x.mu.Unlock(); x.tried = now }

func newForgeDoor(a login.App, public string, log *slog.Logger) *forgeDoor {
	return &forgeDoor{app: a, redirect: strings.TrimSuffix(public, "/") + callbackPath, log: log, now: time.Now,
		sessions: map[[sha256.Size]byte]*sess{}}
}

// access is what the person of a request may do; none for a server without a
// login, where who reaches it may do all.
type access struct {
	login.Rights
	Fields bool // they push, or hold a role of the project
	reads  bool // they only read: this server is written by the project's people
	Who    login.Account
	person kernel.ID

	library  bool // the server is of many projects: this one is
	of, path string
}

type accessKey struct{}

func accessOf(ctx context.Context) *access {
	a, _ := ctx.Value(accessKey{}).(*access)
	return a
}

// seesCode says that the request may read what the code says.
func seesCode(ctx context.Context) bool { a := accessOf(ctx); return a == nil || a.Code }

// setsFields says that the request may change more than its own texts.
func setsFields(ctx context.Context) bool { a := accessOf(ctx); return a == nil || a.Fields }

// makes says that the route writes for the person, who is then made on the
// board: to look makes nobody.
func makes(pattern string) bool {
	switch pattern {
	case "POST /api/markdown", "POST /api/slow", "POST /api/uploads", "POST /api/inbox/seen", "POST /api/logins/check":
		return false
	}
	return !strings.HasPrefix(pattern, "GET ")
}

// writes says that the route leaves something at the forge.
func writes(pattern string) bool { return makes(pattern) || pattern == "POST /api/uploads" }

// nobodyYet says that the person logged in, and nothing on the board is theirs:
// they are made with the first thing that they write.
func nobodyYet(ctx context.Context) bool { a := accessOf(ctx); return a != nil && a.person == "" }

// loginRes is what the page shows by: the server refuses the rest anyway.
type loginRes struct {
	Host   string `json:"host"`
	Login  string `json:"login"`
	Code   bool   `json:"code"`
	Fields bool   `json:"fields"`
	Push   bool   `json:"push"`
	Write  bool   `json:"write"` // issues and comments
	// Library: the server has more boards, at /
	Library bool `json:"library,omitempty"`
}

// ForgeLogin is git-board's application at the forge of origin (serve --login).
type ForgeLogin struct {
	ID, Secret string
	Public     string // the board's address, where the forge sends people back
	Web, API   string // the forge's, "" for its host's own; a test's fake
	Members    bool   // only the project's people write
}

func (l ForgeLogin) at(t forge.Table) login.App {
	project := t.Project
	if t.Path != "" {
		project = t.Path
	}
	if l.Web == "" {
		l.Web = app.ForgeURL(t)
	}
	return login.App{Kind: t.Kind, Host: t.Host, Project: project, ID: l.ID, Secret: l.Secret, Web: l.Web, API: l.API}
}

// hideLines takes from a thread what names the code: where a review's comment
// is written, and the line itself. The words stay.
func hideLines(th *issues.Thread) {
	th.Events = slices.Clone(th.Events)
	for i := range th.Events {
		e := &th.Events[i]
		if e.Review != nil {
			e.Review = &issues.Review{State: e.Review.State, Resolved: e.Review.Resolved}
		}
		keep := map[string]string{}
		for k, v := range e.Meta {
			if !strings.HasPrefix(k, "review:") || k == "review:state" {
				keep[k] = v
			}
		}
		if e.Meta != nil {
			e.Meta = keep
		}
		e.MetaHistory = nil
	}
}

// need is what a route asks of the person.
type need int

const (
	elsewhere  need = iota // a person's own computer: nobody, here
	seesIssues             // everyone who sees the project's issues
	needsCode
	needsFields
	needsPush
)

// needs is each route's; one that is not here is refused, so that a new route
// is never open by mistake (TestEveryRouteNeeds).
var needs = map[string]need{
	"GET /api/events": seesIssues, "GET /api/board": seesIssues, "GET /api/state": seesIssues, "GET /api/me": seesIssues,
	"GET /api/issues": seesIssues, "GET /api/issues/batch": seesIssues, "GET /api/issues/ids": seesIssues, "GET /api/issues/find": seesIssues,
	"GET /api/config": seesIssues, "GET /api/snapshot": seesIssues, "GET /api/changes": seesIssues, "GET /api/labels": seesIssues, "GET /api/fields": seesIssues,
	"GET /api/people": seesIssues, "GET /api/people/all": seesIssues, "GET /api/insights": seesIssues, "GET /api/keys": seesIssues,
	"GET /api/issues/{id}": seesIssues, "GET /api/issues/{id}/follow": seesIssues, "GET /api/issues/{id}/linked": seesIssues, "GET /api/issues/{id}/cycle": seesIssues, "GET /api/cycle": seesIssues,
	"GET /api/inbox": seesIssues, "GET /api/uploads": seesIssues, "GET /api/media": seesIssues, "GET /api/looks": seesIssues,
	// their own words: a handler checks whose a text is (ownText)
	"POST /api/issues": seesIssues, "PATCH /api/issues/{id}": seesIssues, "POST /api/issues/{id}/comments": seesIssues,
	"PATCH /api/issues/{id}/comments/{comment}": seesIssues, "DELETE /api/issues/{id}/comments/{comment}": seesIssues,
	"PUT /api/issues/{id}/follow": seesIssues, "POST /api/inbox/seen": seesIssues, "PUT /api/inbox/settings": seesIssues,
	"POST /api/markdown": seesIssues, "POST /api/uploads": seesIssues, "POST /api/slow": seesIssues,

	"POST /api/issues/{id}/cycle/{action}": needsFields, "POST /api/issues/{id}/undo": needsFields,

	// what the code says, or its history: a review's lines are in the log
	"GET /api/issues/{id}/log": needsCode, "GET /api/export/markdown": needsCode,
	"GET /api/issues/{id}/branches": needsCode, "GET /api/issues/{id}/cycle/plan": needsCode, "GET /api/tests/log/{log}": needsCode, "GET /api/issues/{id}/cycle/changes": needsCode, "GET /api/issues/{id}/cycle/changes/file": needsCode,
	"GET /api/releases": needsCode, "GET /api/releases/discover": needsCode, "GET /api/releases/{tag}": needsCode, "GET /api/deployments": needsCode,
	"GET /api/cycle/setup": needsCode, "GET /api/github-project": needsCode, "GET /api/github-project/choices": elsewhere, "GET /api/worktrees": needsCode,

	"DELETE /api/issues/{id}": needsPush, "POST /api/remotes/{name}/{action}": needsPush, "POST /api/sync": needsPush, "DELETE /api/sync": needsPush, "POST /api/sync/read": needsPush, "POST /api/releases/{tag}/comments": needsPush,
	"GET /api/datastore": needsPush, "GET /api/numbers": needsPush, "GET /api/copies": needsPush, "GET /api/sync": needsPush, "GET /api/forges/auth": needsPush, "GET /api/forges/credentials": needsPush, "POST /api/logins/check": needsPush,

	// the settings of the server and of the project: in a clone, and pushed
	"PUT /api/me": elsewhere, "POST /api/people/{id}/accounts": elsewhere, "DELETE /api/people/{id}/accounts/{server}/{account}": elsewhere,
	"POST /api/people/{id}/same": elsewhere, "POST /api/fields/{name}/migrate": elsewhere,
	"PUT /api/config": elsewhere, "PATCH /api/config": elsewhere, "POST /api/config/init": elsewhere,
	"POST /api/numbers": elsewhere, "PATCH /api/forges/{name}": elsewhere, "DELETE /api/forges/{name}": elsewhere,
	"PUT /api/github-project": elsewhere, "POST /api/github-project/fit": elsewhere, "POST /api/github-project/resolve": elsewhere,
	"POST /api/releases": elsewhere, "PATCH /api/releases/{tag}": elsewhere, "POST /api/environments/{env}/deploy": elsewhere,
	"POST /api/cycle/setup": elsewhere, "POST /api/cycle/signers": elsewhere, "DELETE /api/cycle/signers": elsewhere,
	"POST /api/keys": elsewhere, "PATCH /api/keys": elsewhere, "DELETE /api/keys": elsewhere,
}

// ofOne are the routes that a Library does not have. What they ask of a forge
// or of another server is named in the project's settings, and the login of a
// Library's server is for every project.
var ofOne = map[string]bool{
	"GET /api/releases/discover": true, "POST /api/releases/{tag}/comments": true, "GET /api/deployments": true,
	"GET /api/github-project": true, "GET /api/copies": true, "GET /api/sync": true, "POST /api/sync": true, "DELETE /api/sync": true, "POST /api/sync/read": true, "POST /api/remotes/{name}/{action}": true,
	"GET /api/forges/auth": true, "GET /api/forges/credentials": true, "POST /api/logins/check": true, "GET /api/datastore": true,
}

// may says why the person can't use the route, nil when they can.
func (a *access) may(pattern string) error {
	n, ok := needs[pattern]
	why := ""
	switch {
	case pattern == "/api/": // no such route: the API says so
		return nil
	case !ok || n == elsewhere || a.library && ofOne[pattern]:
		why = "this is done in git-board on your own computer, and not on the server"
	case n == needsCode && !a.Code:
		why = "this shows the code, and at the forge you do not see it"
	case a.reads && writes(pattern):
		why = "only the project's own people write on this server: you can read here"
	case n == needsFields && !a.Fields:
		why = "at the forge you do not push to this project, and you have no role in it: you can write issues and comments"
	case n == needsPush && !a.Push:
		why = "at the forge you do not push to this project"
	default:
		return nil
	}
	return forbidden(errors.New(why))
}

// serves answers the login's own addresses, and says whether this was one.
func (d *forgeDoor) serves(w http.ResponseWriter, r *http.Request) bool {
	switch {
	case r.URL.Path == loginPath && r.Method == http.MethodGet:
		d.start(w, r)
	case r.URL.Path == callbackPath && r.Method == http.MethodGet:
		d.back(w, r)
	case r.URL.Path == outPath && r.Method == http.MethodGet:
		doorPage(w, http.StatusOK, "You are logged out", "Your issues are where they were.", "Log in")
	case r.URL.Path == outPath && r.Method == http.MethodPost:
		d.end(r)
		http.SetCookie(w, cookie(sessionCookie, "", -1))
		w.WriteHeader(http.StatusNoContent)
	default:
		return false
	}
	return true
}

// in is the login in front of the API. route names the pattern a request goes
// to.
func (s *Server) in(d *forgeDoor, route func(*http.Request) string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if d.serves(w, r) {
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/api/") && (route(r) == "/" || route(r) == "") { // the page's files: the same for all
			next.ServeHTTP(w, r)
			return
		}
		x := d.session(r)
		if x == nil {
			writeError(w, r, nil, d.first())
			return
		}
		a, err := s.accessOf(r.Context(), d, x, route(r))
		if errors.Is(err, login.ErrEnded) {
			d.end(r)
			err = d.first()
		}
		if err != nil {
			writeError(w, r, nil, err)
			return
		}
		// what a person sees stays in no browser: a login ends, and another
		// person sits down there (web/src/api/http.ts, web/public/sw.js)
		w.Header().Set("Cache-Control", "private, no-store")
		ctx := context.WithValue(r.Context(), accessKey{}, a)
		if r.URL.Path == "/api/events" { // a stream asks once: it ends, and the page opens it again
			var stop context.CancelFunc
			ctx, stop = context.WithTimeout(ctx, rightsHold)
			defer stop()
		}
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// first is the answer to a request without a login.
func (d *forgeDoor) first() error {
	return &coded{code: "login", status: http.StatusUnauthorized, err: fmt.Errorf("log in at %s first", d.app.Host)}
}

func cookie(name, value string, age int) *http.Cookie {
	return &http.Cookie{Name: name, Value: value, Path: "/", MaxAge: age, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode}
}

// start sends a person to the forge. to is the part of the page they wanted.
func (d *forgeDoor) start(w http.ResponseWriter, r *http.Request) {
	to := r.URL.Query().Get("to")
	if len(to) > 1000 {
		to = ""
	}
	state, verifier := login.Secret(), login.Secret()
	// in the person's own browser, and nowhere here: so nobody can fill the
	// memory with logins that never end
	kept := state + "." + verifier + "." + url.QueryEscape(to)
	http.SetCookie(w, cookie(stateCookie, kept, int(stateHold/time.Second)))
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, d.app.URL(state, verifier, d.redirect), http.StatusFound)
}

// back is where the forge sends them, with a code.
func (d *forgeDoor) back(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var state, verifier, to string
	if c, err := r.Cookie(stateCookie); err == nil {
		if p := strings.SplitN(c.Value, ".", 3); len(p) == 3 {
			state, verifier = p[0], p[1]
			to, _ = url.QueryUnescape(p[2])
		}
	}
	http.SetCookie(w, cookie(stateCookie, "", -1))
	if state == "" || subtle.ConstantTimeCompare([]byte(state), []byte(q.Get("state"))) != 1 {
		doorPage(w, http.StatusBadRequest, "This login is not one that started here", "It may have waited too long.", "Log in")
		return
	}
	if q.Get("code") == "" {
		doorPage(w, http.StatusForbidden, "You did not log in", "At "+d.app.Host+" the answer was no.", "Try again")
		return
	}
	failed := func(err error) {
		d.log.LogAttrs(r.Context(), slog.LevelWarn, "a login failed", slog.String("error", err.Error()))
		doorPage(w, http.StatusBadGateway, "The login did not work", d.app.Host+" did not say who you are. Try again, or ask who runs this server to look at its log.", "Try again")
	}
	tok, err := d.app.Exchange(r.Context(), q.Get("code"), verifier, d.redirect)
	if err != nil {
		failed(err)
		return
	}
	who, err := d.app.Who(r.Context(), tok)
	if err != nil {
		failed(err)
		return
	}
	now := d.now()
	x := &sess{at: now, used: now, who: who, token: tok, may: map[string]*grant{}}
	if !d.many {
		if err := d.ask(r.Context(), x, x.grant(d.app.Project), d.app.Project, now); err != nil {
			failed(err)
			return
		}
	}
	if !d.many && !x.grant(d.app.Project).rights.Issues {
		doorPage(w, http.StatusForbidden, "There is no project here for you", "You are "+who.Login+" at "+d.app.Host+", and it shows you no such project.", "Log in as someone else")
		return
	}
	d.end(r) // a session from before is over
	id := login.Secret()
	d.mu.Lock()
	for k, o := range d.sessions {
		if d.over(o) {
			delete(d.sessions, k)
		}
	}
	d.sessions[sha256.Sum256([]byte(id))] = x
	d.mu.Unlock()
	d.log.LogAttrs(r.Context(), slog.LevelInfo, "logged in", slog.String("login", who.Login))
	http.SetCookie(w, cookie(sessionCookie, id, int(sessionHold/time.Second)))
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, inside(to), http.StatusFound)
}

// inside is an address of this server's own page, / for any other.
func inside(to string) string {
	u, err := url.Parse(to)
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || !strings.HasPrefix(to, "/") || strings.HasPrefix(to, "//") || strings.Contains(to, "\\") {
		return "/"
	}
	return to
}

func (d *forgeDoor) over(x *sess) bool {
	return d.now().Sub(x.used) > idleHold || d.now().Sub(x.at) > sessionHold
}

func (d *forgeDoor) session(r *http.Request) *sess {
	c, err := r.Cookie(sessionCookie)
	if err != nil || c.Value == "" {
		return nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	x := d.sessions[sha256.Sum256([]byte(c.Value))]
	if x == nil || d.over(x) {
		return nil
	}
	x.used = d.now()
	return x
}

func (d *forgeDoor) end(r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		d.mu.Lock()
		delete(d.sessions, sha256.Sum256([]byte(c.Value)))
		d.mu.Unlock()
	}
}

// check asks the forge again once its answer is old. When it does not answer,
// the last one holds a few minutes more, and then nobody sees anything. g is
// locked.
func (d *forgeDoor) check(ctx context.Context, x *sess, g *grant, project string) error {
	now := d.now()
	if now.Sub(g.checked) < rightsHold {
		return nil
	}
	err := errWait
	if !x.failed(now) {
		err = d.ask(ctx, x, g, project, now)
	}
	switch {
	case err == nil || errors.Is(err, login.ErrEnded):
		return err
	case now.Sub(g.checked) < rightsHold+rightsGrace:
		return nil
	}
	return &coded{code: "forge-silent", status: http.StatusServiceUnavailable, err: fmt.Errorf("%s does not answer, so nobody can say what you may see here. Try again in a few minutes", d.app.Host)}
}

// errWait: the forge gave no answer a moment ago, and is not asked at each
// request.
var errWait = errors.New("asked a moment ago")

func (d *forgeDoor) ask(ctx context.Context, x *sess, g *grant, project string, now time.Time) error {
	a := d.app
	a.Project = project
	t, err := x.current(ctx, d)
	if err == nil {
		var rights login.Rights
		if rights, err = a.Rights(ctx, t); err == nil {
			g.rights, g.checked, g.person = rights, now, ""
			return nil
		}
	}
	if !errors.Is(err, login.ErrEnded) {
		x.fails(now)
		d.log.LogAttrs(ctx, slog.LevelWarn, "the forge does not say what a person can see", slog.String("error", err.Error()))
	}
	return err
}

// noProject is the same answer for a project that is not there and one that is
// not theirs.
func (d *forgeDoor) noProject() error {
	return &coded{code: "no-project", status: http.StatusForbidden, err: fmt.Errorf("%s shows you no such project", d.app.Host)}
}

// accessOf is what the person of a session may do now, and who they are on the
// board: made there with their first write. pattern is the route they ask for;
// an error says why they can't.
func (s *Server) accessOf(ctx context.Context, d *forgeDoor, x *sess, pattern string) (*access, error) {
	g := x.grant(s.of)
	g.mu.Lock()
	defer g.mu.Unlock()
	// a request that goes away does not cut the question for the others
	ask, stop := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
	defer stop()
	if err := d.check(ask, x, g, s.of); err != nil {
		return nil, err
	}
	if !g.rights.Issues {
		return nil, d.noProject()
	}
	h := s.boards.get()
	defer s.boards.release(h)
	a := &access{Rights: g.rights, Who: x.who, library: d.many, of: s.of, path: s.path, Fields: g.rights.Push || h.b.HasRole(x.who.Login)}
	a.reads = d.members && !g.rights.Member && !a.Fields
	if err := a.may(pattern); err != nil {
		return nil, err
	}
	if !a.Fields && writes(pattern) && !d.pace.takes(x.who.ID, d.now()) {
		return nil, &coded{code: "too-fast", status: http.StatusTooManyRequests, err: errors.New("you wrote a lot in a short time. Wait a minute, then send it again")}
	}
	if g.person == "" {
		d.making.Lock()
		defer d.making.Unlock()
		id, err := h.b.PersonAt(ask, people.Account{Server: x.who.Server, ID: x.who.ID, Login: x.who.Login, Avatar: x.who.Avatar}, x.who.Name, makes(pattern))
		if err != nil {
			return nil, err
		}
		g.person = id
	}
	a.person = g.person
	return a, nil
}

// doorPage is one of the login's few pages, for a person whom the board's page
// can't greet.
func doorPage(w http.ResponseWriter, status int, title, text, button string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	fmt.Fprintf(w, `<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>%[1]s</title>
<style>:root{color-scheme:light dark}body{font:1rem/1.5 system-ui,sans-serif;max-width:32rem;margin:20vh auto;padding:0 1.5rem}h1{font-size:1.5rem}a{display:inline-block;margin-top:.5rem;padding:.6rem 1rem;border:1px solid;border-radius:.5rem;color:inherit;text-decoration:none}</style>
<h1>%[1]s</h1><p>%s</p><a href="%s">%s</a>`, html.EscapeString(title), html.EscapeString(text), loginPath, html.EscapeString(button))
}

// ownText refuses a change of a text that is someone else's to one who only
// writes issues and comments. id is the text's; "" for the description.
func ownText(ctx context.Context, issue, id string) error {
	if setsFields(ctx) {
		return nil
	}
	b := board(ctx)
	th, err := b.Issues.Show(ctx, issue)
	if err != nil {
		return err
	}
	for i, e := range th.Events {
		if (e.ID == id || id == "" && i == 0) && b.Issues.Me != "" && e.Author.ID == b.Issues.Me {
			return nil
		}
	}
	return forbidden(errors.New("this text is someone else's: you can change your own"))
}

var errFields = forbidden(errors.New("at the forge you do not push to this project, and you have no role in it: a person who does sets the fields"))

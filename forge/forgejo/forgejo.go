// Package forgejo is the forge adapter for one repository of a Forgejo, over
// its REST API v1. Gitea, which it comes from, answers almost the same. What
// it says here of Forgejo was seen on a Forgejo 15 (live_test.go).
package forgejo

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/obs"
)

const (
	perPage = 50 // the most that a Forgejo gives, as it is set up
	margin  = 60 // seconds: since is this clock's, and the times are the forge's
	retries = 3
	pace    = 100 * time.Millisecond
	grey    = "#ededed"
)

// project is what every account's view of the repository shares.
type project struct {
	host, path string // forge.example.com, lab/maps
	root       string // https://forge.example.com/api/v1
	api        string // root/repos/lab/maps
	scheme     string
	http       *http.Client
	cred       func(ctx context.Context, a forge.Account) (string, error)
	pace       time.Duration
	sleep      func(ctx context.Context, d time.Duration) error

	mu     sync.Mutex
	labels map[string]int64 // the labels by name in lower case; nil until read
}

// Forge is a repository on a Forgejo, through one account's token.
type Forge struct {
	p     *project
	token string
	login string // whom the token was looked up for, "" for any

	mu        sync.Mutex
	me        *forge.Account
	lastWrite time.Time
}

var _ forge.Forge = (*Forge)(nil)

var repoPath = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)

// New is the repository, like lab/maps, on the Forgejo at baseURL, like
// https://forge.example.com. Its token is the posting account's:
// FORGEJO_TOKEN when it is set and the host is FORGEJO_HOST, else git's
// credential helper's for the host, with login as the username.
func New(ctx context.Context, baseURL, repo, login string) (*Forge, error) {
	repo = strings.Trim(repo, "/")
	if !repoPath.MatchString(repo) {
		return nil, fmt.Errorf("forgejo: project %q isn't owner/repo", repo)
	}
	return open(ctx, baseURL, repo, login)
}

// Token is the posting account's token on the Forgejo at baseURL, as New
// finds it.
func Token(ctx context.Context, baseURL, login string) (string, error) {
	p, err := newProject(baseURL, "-/-")
	if err != nil {
		return "", err
	}
	return p.token(ctx, login)
}

// Whose is the account of a token on the Forgejo at baseURL.
func Whose(ctx context.Context, baseURL, token string) (forge.Account, error) {
	p, err := newProject(baseURL, "-/-")
	if err != nil {
		return forge.Account{}, err
	}
	return (&Forge{p: p, token: token}).Me(ctx)
}

func open(ctx context.Context, baseURL, path, login string) (*Forge, error) {
	p, err := newProject(baseURL, path)
	if err != nil {
		return nil, err
	}
	token, err := p.token(ctx, login)
	if err != nil {
		return nil, err
	}
	return &Forge{p: p, token: token, login: login}, nil
}

func (p *project) token(ctx context.Context, login string) (string, error) {
	if t := os.Getenv("FORGEJO_TOKEN"); t != "" && p.host == os.Getenv("FORGEJO_HOST") { // no other host sees the variable
		return t, nil
	}
	return p.cred(ctx, forge.Account{Login: login})
}

func newProject(baseURL, path string) (*project, error) {
	u, err := url.Parse(strings.TrimRight(baseURL, "/"))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return nil, fmt.Errorf("forgejo: bad base URL %q", baseURL)
	}
	if h := u.Hostname(); u.Scheme == "http" && h != "localhost" && h != "127.0.0.1" && h != "::1" {
		return nil, fmt.Errorf("forgejo: base URL %q isn't https", baseURL)
	}
	root := u.String() + "/api/v1"
	p := &project{host: u.Host, path: path, scheme: u.Scheme, root: root, api: root + "/repos/" + path, pace: pace, sleep: sleep,
		http: &http.Client{Timeout: time.Minute, Transport: obs.Transport(nil), CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse // a repository that moved is told, and the token stays here
		}}}
	p.cred = func(ctx context.Context, a forge.Account) (string, error) {
		return forge.Password(ctx, p.scheme, p.host, a.Login) // never prompting
	}
	return p, nil
}

func sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// String is the key, so that printing a Forge never shows its token.
func (f *Forge) String() string { return f.Key() }

func (f *Forge) Key() string    { return f.p.host + "/" + f.p.path }
func (f *Forge) Server() string { return f.p.host }

func (f *Forge) Me(ctx context.Context) (forge.Account, error) {
	f.mu.Lock()
	me := f.me
	f.mu.Unlock()
	if me != nil {
		return *me, nil
	}
	var u user
	if err := f.call(ctx, http.MethodGet, f.p.root+"/user", nil, nil, &u); err != nil {
		return forge.Account{}, err
	}
	a := u.account()
	f.mu.Lock()
	f.me = &a
	f.mu.Unlock()
	return a, nil
}

type repo struct {
	ID          int64    `json:"id"`
	FullName    string   `json:"full_name"`
	Private     bool     `json:"private"`
	Internal    bool     `json:"internal"`
	Branch      string   `json:"default_branch"`
	Updated     string   `json:"updated_at"`
	Archived    bool     `json:"archived"`
	Fork        bool     `json:"fork"`
	Empty       bool     `json:"empty"`
	HasIssues   *bool    `json:"has_issues"`
	Description string   `json:"description"`
	Topics      []string `json:"topics"`
	Language    string   `json:"language"`
	Size        int64    `json:"size"` // in KiB
}

// FullName is the repository's owner/repo as the forge spells it.
func (f *Forge) FullName(ctx context.Context) (string, error) {
	var r repo
	err := f.call(ctx, http.MethodGet, f.p.api, nil, nil, &r)
	if err == nil && r.FullName == "" {
		err = fmt.Errorf("forgejo: %s has no full_name", f.p.path)
	}
	return r.FullName, err
}

// Visibility is the repository's. A public one of an organization that only
// people with an account see is internal, and so is one of a private
// organization, which fewer see.
func (f *Forge) Visibility(ctx context.Context) (forge.Visibility, error) {
	var r repo
	if err := f.call(ctx, http.MethodGet, f.p.api, nil, nil, &r); err != nil {
		return "", err
	}
	switch {
	case r.Private:
		return forge.Private, nil
	case r.Internal:
		return forge.Internal, nil
	}
	return forge.Public, nil
}

// As looks up the account's token, and takes it only when the forge says it is
// that account's.
func (f *Forge) As(ctx context.Context, a forge.Account) (forge.Forge, error) {
	me, err := f.Me(ctx)
	if err != nil {
		return nil, err
	}
	if a.ID == me.ID {
		return f, nil
	}
	token, err := f.p.cred(ctx, a)
	if err != nil || token == "" || token == f.token {
		return nil, forge.ErrNoToken
	}
	g := &Forge{p: f.p, token: token, login: a.Login}
	who, err := g.Me(ctx)
	switch {
	case errors.Is(err, errUnauthorized):
		return nil, forge.ErrNoToken
	case err != nil:
		return nil, err
	case who.ID != a.ID:
		return nil, forge.ErrNoToken
	}
	return g, nil
}

// User is the account of a login (forge.UserFinder).
func (f *Forge) User(ctx context.Context, login string) (forge.Account, error) {
	var u user
	if err := f.call(ctx, http.MethodGet, f.p.root+"/users/"+url.PathEscape(login), nil, nil, &u); err != nil {
		return forge.Account{}, err
	}
	if u.ID == 0 {
		return forge.Account{}, forge.ErrNotFound
	}
	return u.account(), nil
}

// What the forge answers.

type user struct {
	ID     int64  `json:"id"`
	Login  string `json:"login"`
	Avatar string `json:"avatar_url"`
}

func (u user) account() forge.Account {
	return forge.Account{ID: strconv.FormatInt(u.ID, 10), Login: u.Login, Avatar: u.Avatar}
}

type issue struct {
	ID          int64      `json:"id"`
	Number      int64      `json:"number"`
	URL         string     `json:"html_url"`
	Title       string     `json:"title"`
	Body        string     `json:"body"`
	State       string     `json:"state"`
	User        user       `json:"user"`
	Labels      []label    `json:"labels"`
	Assignees   []user     `json:"assignees"`
	Comments    int        `json:"comments"`
	Created     time.Time  `json:"created_at"`
	Updated     time.Time  `json:"updated_at"`
	Closed      *time.Time `json:"closed_at"`
	PullRequest *struct{}  `json:"pull_request"`
	Repository  struct {
		ID int64 `json:"id"`
	} `json:"repository"`
}

func (x issue) key() int64 { return x.ID }

// issue is the forge's issue, without what its timeline says: Partial, unless
// nothing happened to it since it was made.
func (x issue) issue() forge.Issue {
	created, updated := x.Created.Unix(), x.Updated.Unix()
	is := forge.Issue{ID: strconv.FormatInt(x.ID, 10), Number: strconv.FormatInt(x.Number, 10), URL: x.URL, Author: x.User.account(),
		Created: created, Updated: updated, Title: text(x.Title), Body: text(x.Body), Status: x.State,
		Partial: x.Comments > 0 || updated > created}
	if !is.Partial {
		is.Changed = map[string]int64{"title": created, "body": created, "status": created}
	}
	for _, l := range x.Labels {
		is.Labels = append(is.Labels, l.Name)
	}
	for _, u := range x.Assignees {
		is.Assignees = append(is.Assignees, u.account())
	}
	return is
}

// event is one of an issue's timeline: a comment, a new title, a close.
type event struct {
	ID       int64     `json:"id"`
	Type     string    `json:"type"`
	Body     string    `json:"body"`
	User     user      `json:"user"`
	IssueURL string    `json:"issue_url"`
	Created  time.Time `json:"created_at"`
	Updated  time.Time `json:"updated_at"`
}

func (e event) key() int64 { return e.ID }

func (e event) comment() forge.Comment {
	c := forge.Comment{ID: strconv.FormatInt(e.ID, 10), Body: text(e.Body), Author: e.User.account(), Time: e.Created.Unix()}
	if e.Updated.After(e.Created) {
		c.Edited = e.Updated.Unix()
	}
	return c
}

// text undoes a web edit's \r\n.
func text(s string) string { return strings.ReplaceAll(s, "\r\n", "\n") }

// Issues lists the issues updated from a minute before since, without pull
// requests. The forge does not say that an issue changed when a comment of it
// is edited, so the comments are listed too.
func (f *Forge) Issues(ctx context.Context, since int64) ([]forge.Issue, error) {
	q := url.Values{"state": {"all"}, "type": {"issues"}, "sort": {"oldest"}}
	if since > 0 {
		q.Set("since", stamp(since-margin))
	}
	xs, err := pages[issue](ctx, f, f.p.api+"/issues", q, 0)
	if errors.Is(err, forge.ErrNotFound) {
		var r repo
		if f.call(ctx, http.MethodGet, f.p.api, nil, nil, &r) == nil && r.HasIssues != nil && !*r.HasIssues {
			return nil, fmt.Errorf("the repository's own issues are off there: the board is their one place (%w)", forge.ErrNotFound)
		}
	}
	if err != nil {
		return nil, err
	}
	out := make([]forge.Issue, 0, len(xs))
	has := map[string]bool{}
	for _, x := range xs {
		if x.PullRequest == nil {
			is := x.issue()
			has[is.Number] = true
			out = append(out, is)
		}
	}
	if since <= 0 {
		return out, nil
	}
	cs, err := pages[event](ctx, f, f.p.api+"/issues/comments", url.Values{"since": {stamp(since - margin)}}, 0)
	if err != nil {
		return nil, err
	}
	for _, c := range cs {
		n := c.IssueURL[strings.LastIndex(c.IssueURL, "/")+1:] // "" on a pull request
		if n == "" || has[n] {
			continue
		}
		has[n] = true
		var x issue
		switch err := f.call(ctx, http.MethodGet, f.p.api+"/issues/"+url.PathEscape(n), nil, nil, &x); {
		case errors.Is(err, forge.ErrNotFound):
			continue // gone meanwhile
		case err != nil:
			return nil, err
		}
		if x.PullRequest == nil {
			is := x.issue()
			is.Updated = max(is.Updated, c.Updated.Unix())
			out = append(out, is)
		}
	}
	return out, nil
}

func stamp(t int64) string { return time.Unix(max(t, 0), 0).UTC().Format(time.RFC3339) }

func (f *Forge) read(ctx context.Context, issueRef forge.Ref) (issue, error) {
	n, err := number(issueRef)
	if err != nil {
		return issue{}, err
	}
	var x issue
	if err := f.call(ctx, http.MethodGet, f.p.api+"/issues/"+n, nil, nil, &x); err != nil {
		return issue{}, err
	}
	if strconv.FormatInt(x.ID, 10) != issueRef.ID {
		return issue{}, fmt.Errorf("forgejo: #%s is another issue than %s: %w", n, issueRef.ID, forge.ErrNotFound)
	}
	if x.PullRequest != nil {
		return issue{}, fmt.Errorf("forgejo: #%s is a pull request: %w", n, forge.ErrConfidential)
	}
	return x, nil
}

// number is the issue's number, which the API names it by.
func number(r forge.Ref) (string, error) {
	if _, err := strconv.ParseUint(r.Number, 10, 63); err != nil {
		return "", fmt.Errorf("forgejo: issue %s: number %q: %w", r.ID, r.Number, forge.ErrNotFound)
	}
	return r.Number, nil
}

func (f *Forge) Issue(ctx context.Context, r forge.Ref) (forge.Issue, error) {
	x, err := f.read(ctx, r)
	if err != nil {
		return forge.Issue{}, err
	}
	return f.Complete(ctx, x.issue())
}

// Complete reads a listed issue's timeline: its comments, and when its title
// and its status last changed. When the text of the issue itself did, the
// forge does not say: at Updated then, the latest that it can be.
func (f *Forge) Complete(ctx context.Context, is forge.Issue) (forge.Issue, error) {
	if !is.Partial {
		return is, nil
	}
	es, err := pages[event](ctx, f, f.p.api+"/issues/"+url.PathEscape(is.Number)+"/timeline", nil, 0)
	if err != nil {
		return is, err
	}
	is.Comments = nil
	is.Changed = map[string]int64{"title": is.Created, "status": is.Created}
	if is.Updated <= is.Created {
		is.Changed["body"] = is.Created
	}
	for _, e := range es {
		switch e.Type {
		case "comment":
			is.Comments = append(is.Comments, e.comment())
		case "change_title":
			is.Changed["title"] = e.Created.Unix()
		case "close", "reopen":
			is.Changed["status"] = e.Created.Unix()
		}
	}
	is.Partial = false
	return is, nil
}

// The writes.

func (f *Forge) CreateIssue(ctx context.Context, title, body string) (forge.Issue, error) {
	var x issue
	if err := f.call(ctx, http.MethodPost, f.p.api+"/issues", nil, map[string]string{"title": title, "body": body}, &x); err != nil {
		return forge.Issue{}, err
	}
	return x.issue(), nil
}

func (f *Forge) CreateComment(ctx context.Context, r forge.Ref, body string) (forge.Comment, error) {
	n, err := number(r)
	if err != nil {
		return forge.Comment{}, err
	}
	var c event
	if err := f.call(ctx, http.MethodPost, f.p.api+"/issues/"+n+"/comments", nil, map[string]string{"body": body}, &c); err != nil {
		return forge.Comment{}, err
	}
	return c.comment(), nil
}

// EditComment edits a comment. The forge answers 204 with nothing for an id
// that is no comment.
func (f *Forge) EditComment(ctx context.Context, _ forge.Ref, commentID, body string) error {
	var c event
	if err := f.call(ctx, http.MethodPatch, f.p.api+"/issues/comments/"+url.PathEscape(commentID), nil, map[string]string{"body": body}, &c); err != nil {
		return err
	}
	if c.ID == 0 {
		return fmt.Errorf("forgejo: comment %s: %w", commentID, forge.ErrNotFound)
	}
	return nil
}

func (f *Forge) SetTitle(ctx context.Context, r forge.Ref, title string) error {
	return f.patch(ctx, r, map[string]any{"title": title}, nil)
}

func (f *Forge) SetBody(ctx context.Context, r forge.Ref, body string) error {
	return f.patch(ctx, r, map[string]any{"body": body}, nil)
}

func (f *Forge) SetStatus(ctx context.Context, r forge.Ref, status string) error {
	return f.patch(ctx, r, map[string]any{"state": status}, nil)
}

func (f *Forge) patch(ctx context.Context, r forge.Ref, fields map[string]any, out any) error {
	n, err := number(r)
	if err != nil {
		return err
	}
	return f.call(ctx, http.MethodPatch, f.p.api+"/issues/"+n, nil, fields, out)
}

// SetAssignees sends the logins that the forge can assign, and reads back what
// it kept: one name that it can't is an error of the whole write there, and a
// write without the right to it is one that says yes and does nothing.
func (f *Forge) SetAssignees(ctx context.Context, r forge.Ref, users []forge.Account) ([]forge.Account, error) {
	logins := []string{}
	if len(users) > 0 {
		var can []user
		if err := f.call(ctx, http.MethodGet, f.p.api+"/assignees", nil, nil, &can); err != nil {
			return nil, err
		}
		for _, u := range users {
			if i := slices.IndexFunc(can, func(c user) bool { return strconv.FormatInt(c.ID, 10) == u.ID }); i >= 0 {
				logins = append(logins, can[i].Login)
			}
		}
	}
	var x issue
	if err := f.patch(ctx, r, map[string]any{"assignees": logins}, &x); err != nil {
		return nil, err
	}
	var kept []forge.Account
	for _, u := range x.Assignees {
		kept = append(kept, u.account())
	}
	return kept, nil
}

// The requests.

// pages reads every page of a list, each thing once. A page can have less than
// was asked for: the forge has a limit of its own. The list ends with an empty
// page, or when it has all that the forge counted. most is how many pages at
// most, 0 for all.
func pages[T interface{ key() int64 }](ctx context.Context, f *Forge, at string, q url.Values, most int) ([]T, error) {
	var out []T
	seen := map[int64]bool{}
	read := 0
	for page := 1; most == 0 || page <= most; page++ {
		got, total, err := onePage[T](ctx, f, at, q, page)
		if err != nil {
			return nil, err
		}
		for _, x := range got {
			if !seen[x.key()] {
				seen[x.key()] = true
				out = append(out, x)
			}
		}
		if read += len(got); len(got) == 0 || total >= 0 && read >= total {
			break
		}
	}
	return out, nil
}

// onePage is a page, and how many things all of them have; -1 when the forge
// does not say.
func onePage[T any](ctx context.Context, f *Forge, at string, q url.Values, page int) ([]T, int, error) {
	p := url.Values{"limit": {strconv.Itoa(perPage)}, "page": {strconv.Itoa(page)}}
	for k, v := range q {
		p[k] = v
	}
	var got []T
	h, err := f.ask(ctx, http.MethodGet, at, p, nil, &got)
	if err != nil {
		return nil, 0, err
	}
	total, err := strconv.Atoi(h.Get("X-Total-Count"))
	if err != nil {
		total = -1
	}
	return got, total, nil
}

func (f *Forge) call(ctx context.Context, method, at string, q url.Values, in, out any) error {
	_, err := f.ask(ctx, method, at, q, in, out)
	return err
}

// ask sends one request with the token, and reads the answer into out. A write
// is paced, and never sent again: the forge may have made it. A read is, after
// a server error or a dropped connection, for as long as forge.Backoff says.
// Either is, after a 429. Each wait is told (forge.Waiting).
func (f *Forge) ask(ctx context.Context, method, at string, q url.Values, in, out any) (http.Header, error) {
	var body []byte
	if in != nil {
		var err error
		if body, err = json.Marshal(in); err != nil {
			return nil, err
		}
	}
	if len(q) > 0 {
		at += "?" + q.Encode()
	}
	what := method + " " + strings.TrimPrefix(at, f.p.root)
	write := method != http.MethodGet
	var limits, fails int
	var waited time.Duration
	for {
		if write {
			if err := f.turn(ctx); err != nil {
				return nil, err
			}
		}
		code, h, data, err := f.send(ctx, method, at, "application/json", body)
		var wait time.Duration
		var why string
		switch {
		case err != nil:
			var ok bool
			if wait, ok = forge.Backoff(fails, waited); !ok || write || ctx.Err() != nil {
				return nil, fmt.Errorf("forgejo: %s: %w", what, err)
			}
			fails, waited, why = fails+1, waited+wait, f.p.host+" doesn't answer"
		case code/100 == 2:
			if out != nil && len(data) > 0 {
				if err := json.Unmarshal(data, out); err != nil {
					return nil, fmt.Errorf("forgejo: %s: %w", what, err)
				}
			}
			return h, nil
		case code == http.StatusTooManyRequests && limits < retries:
			wait, why = time.Second<<limits, f.p.host+"'s rate limit"
			if n, err := strconv.Atoi(h.Get("Retry-After")); err == nil {
				wait = time.Duration(n) * time.Second
			}
			limits++
		default:
			var ok bool
			if wait, ok = forge.Backoff(fails, waited); code < 500 || write || !ok {
				if code == http.StatusUnauthorized {
					forge.TokenRefused(ctx, f.p.host, f.login)
				}
				return nil, refusal(what, code, data)
			}
			fails, waited, why = fails+1, waited+wait, fmt.Sprintf("%s answers %d", f.p.host, code)
		}
		forge.Waiting(ctx, forge.Wait{Forge: f.Key(), Why: why, For: wait})
		if err := f.p.sleep(ctx, wait); err != nil {
			return nil, err
		}
	}
}

func (f *Forge) send(ctx context.Context, method, at, kind string, body []byte) (int, http.Header, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, at, bytes.NewReader(body))
	if err != nil {
		return 0, nil, nil, err
	}
	req.Header.Set("Authorization", "token "+f.token)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", kind)
	}
	resp, err := f.p.http.Do(req)
	if err != nil {
		return 0, nil, nil, err
	}
	defer resp.Body.Close()
	forge.Limits(ctx, resp.Header.Get("X-RateLimit-Remaining"), resp.Header.Get("X-RateLimit-Limit"), resp.Header.Get("X-RateLimit-Reset"))
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	return resp.StatusCode, resp.Header, data, err
}

// turn paces a write after the last one.
func (f *Forge) turn(ctx context.Context) error {
	f.mu.Lock()
	now := time.Now()
	at := f.lastWrite.Add(f.p.pace)
	if at.Before(now) {
		at = now
	}
	f.lastWrite = at
	f.mu.Unlock()
	return f.p.sleep(ctx, at.Sub(now))
}

var (
	errUnauthorized = errors.New("the token is not good")
	// errScope: the token was made without the right to this. It is no
	// ErrRefused, which is for good: the next run can have a better token.
	errScope = errors.New("make a token with the right that it names")
)

// refusal maps the forge's answer to forge's errors.
func refusal(what string, code int, data []byte) error {
	var e struct {
		Message string `json:"message"`
	}
	_ = json.Unmarshal(data, &e)
	err := fmt.Errorf("forgejo: %s: %d %s", what, code, cmp.Or(e.Message, http.StatusText(code)))
	var why error
	switch {
	case code/100 == 3:
		why = forge.ErrMoved
	case code == http.StatusUnauthorized:
		why = errUnauthorized
	case code == http.StatusForbidden && strings.Contains(e.Message, "required scope"):
		why = errScope
	case code == http.StatusNotFound || code == http.StatusGone:
		why = forge.ErrNotFound
	case code == http.StatusBadRequest || code == http.StatusForbidden || code == http.StatusMethodNotAllowed || code == http.StatusConflict ||
		code == http.StatusUnprocessableEntity || code == http.StatusLocked: // 423: the issue is locked, or the repository is an archive
		why = forge.ErrRefused
	default:
		return err
	}
	return fmt.Errorf("%w: %w", err, why)
}

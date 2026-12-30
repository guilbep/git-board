// Package gitlab is the forge adapter for one GitLab project, over GitLab's
// REST API v4. docs/guide/forges.md says what it does.
package gitlab

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/guilbep/git-board/forge"

	"github.com/guilbep/git-board/obs"
)

const (
	tokenEnv = "GITLAB_TOKEN"
	margin   = 2 * 60 // seconds: GitLab moves updated_at late
	retries  = 3
	pace     = 250 * time.Millisecond // under GitLab's 300 issues or notes created per minute
)

// project is what every account's view of the project shares.
type project struct {
	host, path string // gitlab.epfl.ch, and the project's path or numeric id
	api        string // https://gitlab.epfl.ch/api/v4/projects/<path, escaped>
	root       string // https://gitlab.epfl.ch/api/v4
	scheme     string
	http       *http.Client
	cred       func(ctx context.Context, a forge.Account) (string, error)
	pace       time.Duration
	sleep      func(ctx context.Context, d time.Duration) error
}

// Forge is a GitLab project, through one account's token.
type Forge struct {
	p     *project
	token string

	mu        sync.Mutex
	me        *forge.Account
	lastWrite time.Time
	notBefore time.Time // RateLimit-Reset, once RateLimit-Remaining is 0
}

var _ forge.Forge = (*Forge)(nil)

// New is the project on the GitLab at baseURL, like https://gitlab.epfl.ch,
// named by its path, like guilbep/git-board-test, or its numeric id. Its
// token is the posting account's: GITLAB_TOKEN when it is set and the host is GITLAB_HOST (gitlab.com by default), else git's
// credential helper's for the host, with login as the username.
func New(ctx context.Context, baseURL, project, login string) (*Forge, error) {
	p, err := newProject(baseURL, project)
	if err != nil {
		return nil, err
	}
	token, err := p.token(ctx, login)
	if err != nil {
		return nil, err
	}
	return &Forge{p: p, token: token}, nil
}

// Token is the posting account's token on the GitLab at baseURL, as New
// finds it: for git-board's own calls to the host, which follow the same
// rule.
func Token(ctx context.Context, baseURL, login string) (string, error) {
	p, err := newProject(baseURL, "-")
	if err != nil {
		return "", err
	}
	return p.token(ctx, login)
}

// Whose is the account of a token on the GitLab at baseURL.
func Whose(ctx context.Context, baseURL, token string) (forge.Account, error) {
	p, err := newProject(baseURL, "-")
	if err != nil {
		return forge.Account{}, err
	}
	return (&Forge{p: p, token: token}).Me(ctx)
}

func (p *project) token(ctx context.Context, login string) (string, error) {
	if p.host == cmp.Or(os.Getenv("GITLAB_HOST"), "gitlab.com") { // no other host sees the variable
		if t := os.Getenv(tokenEnv); t != "" {
			return t, nil
		}
	}
	return p.cred(ctx, forge.Account{Login: login})
}

func newProject(baseURL, path string) (*project, error) {
	u, err := url.Parse(strings.TrimRight(baseURL, "/"))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return nil, fmt.Errorf("gitlab: bad base URL %q", baseURL)
	}
	if h := u.Hostname(); u.Scheme == "http" && h != "localhost" && h != "127.0.0.1" && h != "::1" {
		return nil, fmt.Errorf("gitlab: base URL %q isn't https", baseURL)
	}
	path = strings.Trim(path, "/")
	if path == "" {
		return nil, errors.New("gitlab: no project")
	}
	root := u.String() + "/api/v4"
	p := &project{host: u.Host, path: path, scheme: u.Scheme, root: root, api: root + "/projects/" + url.PathEscape(path),
		http: &http.Client{Timeout: time.Minute, Transport: obs.Transport(nil), CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse // Go would send PRIVATE-TOKEN along, to any host
		}}, pace: pace, sleep: sleep}
	p.cred = func(ctx context.Context, a forge.Account) (string, error) {
		return forge.Password(ctx, p.scheme, p.host, a.Login) // never prompting
	}
	return p, nil
}

func sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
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
	if _, err := f.call(ctx, http.MethodGet, f.p.root+"/user", nil, nil, &u); err != nil {
		return forge.Account{}, err
	}
	a := u.account()
	f.mu.Lock()
	f.me = &a
	f.mu.Unlock()
	return a, nil
}

// projectInfo is what the adapter reads of the project itself.
type projectInfo struct {
	ID         int64            `json:"id"`
	Visibility forge.Visibility `json:"visibility"`
	Path       string           `json:"path_with_namespace"`
}

func (f *Forge) project(ctx context.Context) (projectInfo, error) {
	var p projectInfo
	_, err := f.call(ctx, http.MethodGet, f.p.api, nil, nil, &p)
	return p, err
}

// Path is the project's path, with its namespace: what names a project
// given by its numeric id in its URLs.
func (f *Forge) Path(ctx context.Context) (string, error) {
	p, err := f.project(ctx)
	return p.Path, err
}

// ProjectID is the project's numeric id: what names a project given by its
// path, as its links are keyed on the id.
func (f *Forge) ProjectID(ctx context.Context) (string, error) {
	p, err := f.project(ctx)
	if err == nil && p.ID <= 0 {
		err = fmt.Errorf("gitlab: project %s: no id", f.p.path)
	}
	return strconv.FormatInt(p.ID, 10), err
}

// Visibility is the project's: public, internal (every user of the
// instance) or private. Another value is an error.
func (f *Forge) Visibility(ctx context.Context) (forge.Visibility, error) {
	p, err := f.project(ctx)
	if err != nil {
		return "", err
	}
	switch p.Visibility {
	case forge.Public, forge.Internal, forge.Private:
		return p.Visibility, nil
	}
	return "", fmt.Errorf("gitlab: project %s: visibility %q", f.p.path, p.Visibility)
}

// As takes the account's token from git's credential helper, and checks
// that GitLab says it is theirs.
func (f *Forge) As(ctx context.Context, a forge.Account) (forge.Forge, error) {
	me, err := f.Me(ctx)
	if err != nil {
		return nil, err
	}
	if a.ID == me.ID {
		return f, nil
	}
	token, err := f.p.cred(ctx, a)
	if err != nil {
		return nil, forge.ErrNoToken
	}
	g := &Forge{p: f.p, token: token}
	if who, err := g.Me(ctx); err != nil || who.ID != a.ID {
		return nil, forge.ErrNoToken // ponytail: a token that fails, or is someone else's, counts as none
	}
	return g, nil
}

// User is the account of a login (forge.UserFinder).
func (f *Forge) User(ctx context.Context, login string) (forge.Account, error) {
	var us []user
	if _, err := f.call(ctx, http.MethodGet, f.p.root+"/users", url.Values{"username": {login}}, nil, &us); err != nil {
		return forge.Account{}, err
	}
	for _, u := range us {
		if strings.EqualFold(u.Username, login) {
			return u.account(), nil
		}
	}
	return forge.Account{}, forge.ErrNotFound
}

// What GitLab answers.

type user struct {
	ID        int64  `json:"id"`
	Username  string `json:"username"`
	AvatarURL string `json:"avatar_url"`
}

func (u user) account() forge.Account {
	return forge.Account{ID: strconv.FormatInt(u.ID, 10), Login: u.Username, Avatar: u.AvatarURL}
}

type glIssue struct {
	ID           int64     `json:"id"`
	IID          int64     `json:"iid"`
	Title        string    `json:"title"`
	Description  string    `json:"description"`
	State        string    `json:"state"`
	Labels       []string  `json:"labels"`
	Assignees    []user    `json:"assignees"`
	Author       user      `json:"author"`
	Confidential bool      `json:"confidential"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	WebURL       string    `json:"web_url"`
	// what Group's lists read besides
	Closed  *time.Time `json:"closed_at"`
	Project int64      `json:"project_id"`
	Notes   int        `json:"user_notes_count"`
}

func (g glIssue) key() int64 { return g.ID }

// issue is the issue without its comments and change times.
func (g glIssue) issue() forge.Issue {
	status := g.State
	if status == "opened" {
		status = "open"
	}
	is := forge.Issue{ID: strconv.FormatInt(g.ID, 10), Number: strconv.FormatInt(g.IID, 10), URL: g.WebURL,
		Author: g.Author.account(), Created: g.CreatedAt.Unix(), Updated: g.UpdatedAt.Unix(),
		Title: text(g.Title), Body: text(g.Description), Status: status, Labels: g.Labels}
	for _, u := range g.Assignees {
		is.Assignees = append(is.Assignees, u.account())
	}
	return is
}

type note struct {
	ID       int64  `json:"id"`
	Body     string `json:"body"`
	Author   user   `json:"author"`
	System   bool   `json:"system"`
	Internal bool   `json:"internal"`
	// Confidential is Internal's name before GitLab 15.0.
	Confidential bool      `json:"confidential"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func (n note) key() int64 { return n.ID }

func (n note) comment() forge.Comment {
	c := forge.Comment{ID: strconv.FormatInt(n.ID, 10), Body: text(n.Body), Author: n.Author.account(), Time: n.CreatedAt.Unix()}
	if u := n.UpdatedAt.Unix(); u > c.Time {
		c.Edited = u
	}
	return c
}

// changes is the field a system note says changed, or "".
func (n note) changes() string {
	switch b := n.Body; {
	case strings.HasPrefix(b, "changed title from "):
		return "title"
	case strings.HasPrefix(b, "changed the description"):
		return "body"
	case b == "closed" || b == "reopened" || strings.HasPrefix(b, "closed via "):
		return "status" // GitLab before 13.2, without state events
	}
	return ""
}

type stateEvent struct {
	ID        int64     `json:"id"`
	CreatedAt time.Time `json:"created_at"`
}

func (e stateEvent) key() int64 { return e.ID }

// text is GitLab's text with its line endings as git-board's: a web edit
// can send \r\n.
func text(s string) string { return strings.ReplaceAll(s, "\r\n", "\n") }

// Reads.

func (p *project) issue(iid int64) string { return p.api + "/issues/" + strconv.FormatInt(iid, 10) }

// Issues lists from 2 minutes before since, oldest first, without the
// confidential ones, which GitLab lists to its members. Each is Partial:
// its notes and state events are requests of their own, which Complete
// makes.
func (f *Forge) Issues(ctx context.Context, since int64) ([]forge.Issue, error) {
	q := url.Values{"scope": {"all"}, "order_by": {"created_at"}, "sort": {"asc"}}
	if since > 0 {
		q.Set("updated_after", time.Unix(since-margin, 0).UTC().Format(time.RFC3339))
	}
	var out []forge.Issue
	err := each(ctx, f, f.p.api+"/issues", q, func(g glIssue) (bool, error) {
		if !g.Confidential {
			is := g.issue()
			is.Partial = true
			out = append(out, is)
		}
		return true, nil
	})
	return out, err
}

func (f *Forge) Issue(ctx context.Context, issue forge.Ref) (forge.Issue, error) {
	g, err := f.read(ctx, issue)
	if err != nil {
		return forge.Issue{}, err
	}
	is := g.issue()
	is.Partial = true
	return f.Complete(ctx, is)
}

// read reads the issue alone, by its iid, GitLab's number: ErrNotFound,
// or ErrConfidential.
func (f *Forge) read(ctx context.Context, issue forge.Ref) (glIssue, error) {
	var g glIssue
	iid, err := strconv.ParseInt(issue.Number, 10, 64)
	if err != nil {
		return g, fmt.Errorf("gitlab: issue %s: iid %q: %w", issue.ID, issue.Number, forge.ErrNotFound)
	}
	if _, err := f.call(ctx, http.MethodGet, f.p.issue(iid), nil, nil, &g); err != nil {
		return g, err
	}
	if strconv.FormatInt(g.ID, 10) != issue.ID {
		return g, fmt.Errorf("gitlab: #%d is another issue than %s: %w", iid, issue.ID, forge.ErrNotFound)
	}
	if g.Confidential {
		return g, fmt.Errorf("gitlab: issue %s: %w", issue.ID, forge.ErrConfidential)
	}
	return g, nil
}

// Complete adds a listed issue's comments, without system and internal
// notes, and when its title, body and status last changed.
func (f *Forge) Complete(ctx context.Context, is forge.Issue) (forge.Issue, error) {
	if !is.Partial {
		return is, nil
	}
	iid, err := strconv.ParseInt(is.Number, 10, 64)
	if err != nil {
		return is, fmt.Errorf("gitlab: issue number %q: %w", is.Number, err)
	}
	is.Comments, is.Changed = nil, map[string]int64{}
	at := f.p.issue(iid)
	// the state events beside the notes: two round trips at once, not in a row
	var closedAt int64
	stateErr := make(chan error, 1)
	go func() {
		stateErr <- each(ctx, f, at+"/resource_state_events", url.Values{}, func(e stateEvent) (bool, error) {
			closedAt = max(closedAt, e.CreatedAt.Unix())
			return true, nil
		})
	}()
	err = each(ctx, f, at+"/notes", url.Values{"sort": {"asc"}, "order_by": {"created_at"}}, func(n note) (bool, error) {
		switch {
		case n.System:
			if field := n.changes(); field != "" {
				is.Changed[field] = max(is.Changed[field], n.CreatedAt.Unix())
			}
		case !n.Internal && !n.Confidential: // an internal note is never synced
			is.Comments = append(is.Comments, n.comment())
		}
		return true, nil
	})
	serr := <-stateErr
	if err != nil {
		return is, err
	}
	err = serr
	if closedAt > 0 {
		is.Changed["status"] = max(is.Changed["status"], closedAt)
	}
	if errors.Is(err, forge.ErrNotFound) {
		err = nil // GitLab before 13.2: the system notes said it
	}
	is.Partial = err != nil
	return is, err
}

// each reads every page of a listing, in order, and gives each item once:
// a page read after a change can repeat the last one's items. do returns
// false to stop.
// ponytail: offset paging can skip an item deleted between two pages.
func each[T interface{ key() int64 }](ctx context.Context, f *Forge, at string, q url.Values, do func(T) (bool, error)) error {
	return eachUpTo(ctx, f, 0, at, q, do)
}

// eachUpTo is each, and an error past that many pages; 0 for no limit.
func eachUpTo[T interface{ key() int64 }](ctx context.Context, f *Forge, pages int, at string, q url.Values, do func(T) (bool, error)) error {
	q = maps.Clone(q)
	if q == nil {
		q = url.Values{}
	}
	q.Set("per_page", "100")
	seen := map[int64]bool{}
	for page := 1; page > 0; {
		q.Set("page", strconv.Itoa(page))
		var items []T
		h, err := f.call(ctx, http.MethodGet, at, q, nil, &items)
		if err != nil {
			return err
		}
		for _, it := range items {
			if seen[it.key()] {
				continue
			}
			seen[it.key()] = true
			if more, err := do(it); err != nil || !more {
				return err
			}
		}
		next, _ := strconv.Atoi(h.Get("X-Next-Page"))
		if next <= page {
			next = 0
		}
		if page = next; pages > 0 && page > pages {
			return fmt.Errorf("gitlab: more than %d pages: too many to list", pages)
		}
	}
	return nil
}

// Writes. Each reads the issue first, as GitLab takes writes to an issue
// that turned confidential.

func (f *Forge) CreateIssue(ctx context.Context, title, body string) (forge.Issue, error) {
	var g glIssue
	if _, err := f.call(ctx, http.MethodPost, f.p.api+"/issues", nil, map[string]string{"title": title, "description": body}, &g); err != nil {
		return forge.Issue{}, err
	}
	return g.issue(), nil
}

func (f *Forge) CreateComment(ctx context.Context, issue forge.Ref, body string) (forge.Comment, error) {
	g, err := f.read(ctx, issue)
	if err != nil {
		return forge.Comment{}, err
	}
	var n note
	if _, err := f.call(ctx, http.MethodPost, f.p.issue(g.IID)+"/notes", nil, map[string]string{"body": body}, &n); err != nil {
		return forge.Comment{}, err
	}
	return n.comment(), nil
}

// discussion is a thread of notes; key is its first note's.
type discussion struct {
	ID    string `json:"id"`
	Notes []note `json:"notes"`
}

func (d discussion) key() int64 {
	if len(d.Notes) == 0 {
		return 0
	}
	return d.Notes[0].ID
}

// Reply posts body in the discussion holding the note toCommentID.
func (f *Forge) Reply(ctx context.Context, issue forge.Ref, toCommentID, body string) (forge.Comment, error) {
	g, err := f.read(ctx, issue)
	if err != nil {
		return forge.Comment{}, err
	}
	to, _ := strconv.ParseInt(toCommentID, 10, 64)
	var in string
	err = each(ctx, f, f.p.issue(g.IID)+"/discussions", nil, func(d discussion) (bool, error) {
		if slices.ContainsFunc(d.Notes, func(n note) bool { return n.ID == to }) {
			in = d.ID
		}
		return in == "", nil
	})
	if err != nil {
		return forge.Comment{}, err
	}
	if in == "" {
		return forge.Comment{}, fmt.Errorf("gitlab: comment %s: %w", toCommentID, forge.ErrNotFound)
	}
	var n note
	if _, err := f.call(ctx, http.MethodPost, f.p.issue(g.IID)+"/discussions/"+url.PathEscape(in)+"/notes", nil, map[string]string{"body": body}, &n); err != nil {
		return forge.Comment{}, err
	}
	return n.comment(), nil
}

func (f *Forge) EditComment(ctx context.Context, issue forge.Ref, commentID, body string) error {
	g, err := f.read(ctx, issue)
	if err != nil {
		return err
	}
	if _, err := strconv.ParseInt(commentID, 10, 64); err != nil {
		return fmt.Errorf("gitlab: comment %s: %w", commentID, forge.ErrNotFound)
	}
	_, err = f.call(ctx, http.MethodPut, f.p.issue(g.IID)+"/notes/"+commentID, nil, map[string]string{"body": body}, nil)
	return err
}

func (f *Forge) SetTitle(ctx context.Context, issue forge.Ref, title string) error {
	return f.update(ctx, issue, map[string]any{"title": title}, nil)
}

func (f *Forge) SetBody(ctx context.Context, issue forge.Ref, body string) error {
	return f.update(ctx, issue, map[string]any{"description": body}, nil)
}

func (f *Forge) SetStatus(ctx context.Context, issue forge.Ref, status string) error {
	event := map[string]string{"open": "reopen", "closed": "close"}[status]
	if event == "" {
		return fmt.Errorf("gitlab: bad status %q", status)
	}
	return f.update(ctx, issue, map[string]any{"state_event": event}, nil)
}

// ChangeLabels sends the labels by name. GitLab splits them at commas, and
// its labels can't hold one, so a label with a comma is refused.
func (f *Forge) ChangeLabels(ctx context.Context, issue forge.Ref, add, remove []string) error {
	fields := map[string]any{}
	var refused []string // a comma would split the label: refused, the others go
	keep := func(ls []string) (out []string) {
		for _, l := range ls {
			if strings.Contains(l, ",") {
				refused = append(refused, l)
			} else {
				out = append(out, l)
			}
		}
		return out
	}
	add, remove = keep(add), keep(remove)
	for name, l := range map[string][]string{"add_labels": add, "remove_labels": remove} {
		if len(l) > 0 {
			fields[name] = strings.Join(l, ",")
		}
	}
	if len(fields) > 0 {
		var g glIssue
		if err := f.update(ctx, issue, fields, &g); err != nil {
			return err
		}
		for _, l := range add {
			if !slices.ContainsFunc(g.Labels, func(x string) bool { return strings.EqualFold(x, l) }) {
				refused = append(refused, l) // left out
			}
		}
	}
	if len(refused) > 0 {
		return &forge.Refused{Values: refused, Why: "gitlab: a label with a comma, or one left out"}
	}
	return nil
}

// SetAssignees sends the whole set, and returns the assignees GitLab kept:
// its free edition keeps the first.
func (f *Forge) SetAssignees(ctx context.Context, issue forge.Ref, users []forge.Account) ([]forge.Account, error) {
	ids := []int64{}
	for _, u := range users {
		id, err := strconv.ParseInt(u.ID, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("gitlab: user id %q: %w", u.ID, forge.ErrRefused)
		}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		ids = []int64{0} // GitLab's "no assignee"
	}
	var g glIssue
	if err := f.update(ctx, issue, map[string]any{"assignee_ids": ids}, &g); err != nil {
		return nil, err
	}
	return g.issue().Assignees, nil
}

// update writes the fields, and decodes the issue GitLab answers into out,
// when it isn't nil.
func (f *Forge) update(ctx context.Context, issue forge.Ref, fields map[string]any, out any) error {
	g, err := f.read(ctx, issue)
	if err != nil {
		return err
	}
	_, err = f.call(ctx, http.MethodPut, f.p.issue(g.IID), nil, fields, out)
	return err
}

// The requests.

// call sends one request with the token, and decodes GitLab's answer into
// out. It paces writes, waits out a spent rate limit, and retries a 429,
// three times at most; a read's 5xx or dropped connection, for as long as
// forge.Backoff says. A write is never retried after a 5xx or a drop:
// GitLab may have made it. Each wait is told (forge.Waiting).
func (f *Forge) call(ctx context.Context, method, at string, q url.Values, in, out any) (http.Header, error) {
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
	var limits, fails int // 429s waited out; a read's failures, waited for waited
	var waited time.Duration
	retry := func(why string) error {
		wait, ok := forge.Backoff(fails, waited)
		if !ok {
			return errOutage
		}
		fails, waited = fails+1, waited+wait
		forge.Waiting(ctx, forge.Wait{Forge: f.Key(), Why: why, For: wait})
		return f.p.sleep(ctx, wait)
	}
	for {
		if err := f.wait(ctx, write); err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, method, at, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("PRIVATE-TOKEN", f.token)
		if in != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := f.p.http.Do(req)
		if write {
			f.mu.Lock()
			f.lastWrite = time.Now()
			f.mu.Unlock()
		}
		var data []byte
		if err == nil {
			data, err = io.ReadAll(io.LimitReader(resp.Body, 64<<20))
			resp.Body.Close()
		}
		if err != nil {
			if write || ctx.Err() != nil || retry("GitLab doesn't answer") != nil {
				return nil, fmt.Errorf("gitlab: %s: %w", what, err)
			}
			continue
		}
		f.limits(resp.Header)
		forge.Limits(ctx, resp.Header.Get("RateLimit-Remaining"), resp.Header.Get("RateLimit-Limit"), resp.Header.Get("RateLimit-Reset"))
		code := resp.StatusCode
		if code/100 == 2 {
			if out != nil && len(data) > 0 {
				if err := json.Unmarshal(data, out); err != nil {
					return nil, fmt.Errorf("gitlab: %s: %w", what, err)
				}
			}
			return resp.Header, nil
		}
		switch {
		case code == http.StatusTooManyRequests && limits < retries:
			wait := backoff(resp.Header, limits)
			limits++
			forge.Waiting(ctx, forge.Wait{Forge: f.Key(), Why: "GitLab's rate limit", For: wait})
			if err := f.p.sleep(ctx, wait); err != nil {
				return nil, err
			}
			continue
		case code >= 500 && !write:
			if err := retry(fmt.Sprintf("GitLab answers %d", code)); err == nil {
				continue
			} else if !errors.Is(err, errOutage) {
				return nil, err
			}
		}
		return nil, refusal(what, code, data)
	}
}

// errOutage: a read failed for longer than forge.Outage.
var errOutage = errors.New("gitlab: down for too long")

// wait waits out a spent rate limit, and paces a write after the last one.
func (f *Forge) wait(ctx context.Context, write bool) error {
	f.mu.Lock()
	at := f.notBefore
	f.notBefore = time.Time{}
	spent := time.Until(at) > 0
	if next := f.lastWrite.Add(f.p.pace); write && next.After(at) {
		at = next
	}
	f.mu.Unlock()
	if spent {
		forge.Waiting(ctx, forge.Wait{Forge: f.Key(), Why: "GitLab's rate limit", For: time.Until(at)})
	}
	return f.p.sleep(ctx, time.Until(at))
}

// limits notes when GitLab's rate limit is spent, until its reset.
func (f *Forge) limits(h http.Header) {
	if h.Get("RateLimit-Remaining") != "0" {
		return
	}
	if reset, err := strconv.ParseInt(h.Get("RateLimit-Reset"), 10, 64); err == nil {
		f.mu.Lock()
		f.notBefore = time.Unix(reset, 0)
		f.mu.Unlock()
	}
}

// backoff is how long to wait before trying again: Retry-After, else the
// rate limit's reset, else 1, 2, then 4 seconds.
func backoff(h http.Header, try int) time.Duration {
	if s := h.Get("Retry-After"); s != "" {
		if n, err := strconv.Atoi(s); err == nil {
			return time.Duration(n) * time.Second
		}
		if t, err := http.ParseTime(s); err == nil {
			return time.Until(t)
		}
	}
	if reset, err := strconv.ParseInt(h.Get("RateLimit-Reset"), 10, 64); err == nil {
		if d := time.Until(time.Unix(reset, 0)); d > 0 {
			return d
		}
	}
	return time.Second << try
}

// refusal maps GitLab's answer to the forge's errors.
func refusal(what string, code int, data []byte) error {
	msg := strings.TrimSpace(string(data))
	if len(msg) > 200 {
		msg = msg[:200]
	}
	err := fmt.Errorf("gitlab: %s: %d %s", what, code, msg)
	switch {
	case code/100 == 3:
		return fmt.Errorf("%w: %w", err, forge.ErrMoved)
	case code == http.StatusNotFound || code == http.StatusGone:
		return fmt.Errorf("%w: %w", err, forge.ErrNotFound)
	case code == http.StatusBadRequest || code == http.StatusForbidden || code == http.StatusConflict || code == http.StatusUnprocessableEntity:
		return fmt.Errorf("%w: %w", err, forge.ErrRefused)
	}
	return err
}

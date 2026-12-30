// Package github is a GitHub project as a forge.Forge, on github.com or a
// GitHub Enterprise host. It speaks GitHub's REST API, plus one GraphQL
// query for the change times REST doesn't give.
//
// GitHub has no confidential issues. A pull request is never synced: the
// listing leaves it out, and reading one alone is forge.ErrConfidential, as
// sync never reads it.
package github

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
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/guilbep/git-board/forge"

	"github.com/guilbep/git-board/obs"
)

const (
	perPage = 100
	// margin, in seconds, lists the issues updated a minute before since:
	// since is the local clock's, and updated_at GitHub's.
	margin = 60
	// perHour is how many writes GitHub takes in an hour.
	perHour = 500
	// retries is how many times a request is tried again.
	retries = 3
)

// Options name a GitHub project, and how to reach it.
type Options struct {
	// Project is owner/repo.
	Project string
	// Host is github.com, the default, or a GitHub Enterprise host.
	Host string
	// Login is the posting account's, which git's credential helper is
	// asked for. Empty asks for any account on the host.
	Login string
	// API is the REST API's base URL: by default https://api.github.com,
	// or https://<host>/api/v3 for an Enterprise host. GraphQL is at its
	// /graphql, or at /api/graphql beside /api/v3.
	API string
	// Token gives an account's token. By default it is the environment's
	// GITHUB_TOKEN, GITHUB_ENTERPRISE_TOKEN for GITHUB_ENTERPRISE_HOST, when
	// set; else what git's credential helper holds for the host and the
	// account's login.
	Token func(ctx context.Context, a forge.Account) (string, error)
	// Types are the issue type of each label that stands for one (bug:
	// Bug), the field whose home is the issue type. Empty: the adapter
	// never reads or writes a type.
	Types map[string]string
	// Links are the fields written as GitHub's own links, by field:
	// sub-issues (the field names the parent) or dependencies (the
	// blockers). Empty: the adapter never reads or writes a link.
	Links map[string]string
	// LinkOut is the number here of the issue a field's value names, ""
	// for none. LinkIn is the value the field of issue child stores for
	// issue number. Both nil: no link is read or written.
	LinkOut func(ctx context.Context, value string) string
	LinkIn  func(ctx context.Context, field, child, number string) string
}

// Forge is a GitHub project, through one account's token.
type Forge struct {
	s     *shared
	token string
	login string // the account the token was looked up for, "" for any

	mu sync.Mutex
	me *forge.Account
}

var _ forge.Forge = (*Forge)(nil)

// shared is what every account's view of the project shares.
type shared struct {
	host, project, repo, graphql, api string
	tokenOf                           func(context.Context, forge.Account) (string, error)
	client                            *http.Client
	now                               func() time.Time
	sleep                             func(context.Context, time.Duration) error

	mu     sync.Mutex
	labels map[string]bool // the project's labels known to exist, in lower case
	closed map[string]bool // each issue's state as last read or set, by number: closed or not
	// typeOf and labelOf are Options.Types both ways, in lower case: a
	// label's type, a type's label as Options spells it. typed is each
	// issue's type as last read or set, by number, "" for none.
	typeOf, labelOf map[string]string
	typed           map[string]string
	// links are Options.Links by field in lower case. ids are each issue's
	// database id as last read, by number, which a link takes.
	links   map[string]string
	ids     map[string]int64
	linkOut func(ctx context.Context, value string) string
	linkIn  func(ctx context.Context, field, child, number string) string
	writes  []time.Time // the last hour's writes, for pacing

	tagged    *taggedAnswers // GETs' answers by ETag (do)
	noGraphQL atomic.Bool    // it was refused: REST alone from here (timesREST)

	orgMu sync.Mutex
	org   map[string]string // the organization's issue types by name in lower case, read once (orgTypes)
}

// New is the project through the posting account's token.
func New(ctx context.Context, o Options) (*Forge, error) {
	owner, repo, ok := strings.Cut(o.Project, "/")
	if !ok || owner == "" || repo == "" || strings.Contains(repo, "/") {
		return nil, fmt.Errorf("github: project %q isn't owner/repo", o.Project)
	}
	f, err := open(ctx, o)
	if err != nil {
		return nil, err
	}
	f.s.project = o.Project
	f.s.repo = f.s.api + "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo)
	return f, nil
}

// open is the host's API through the posting account's token, for no
// repository yet.
func open(ctx context.Context, o Options) (*Forge, error) {
	host := cmp.Or(o.Host, "github.com")
	if strings.ContainsAny(host, "/?#@ \r\n") {
		return nil, fmt.Errorf("github: bad host %q", host)
	}
	api := strings.TrimSuffix(cmp.Or(o.API, apiBase(host)), "/")
	if err := checkURL(api, host, "api."+host); err != nil {
		return nil, err
	}
	graphql := api + "/graphql"
	if base, ok := strings.CutSuffix(api, "/v3"); ok {
		graphql = base + "/graphql"
	}
	tokenOf := o.Token
	if tokenOf == nil {
		tokenOf = func(ctx context.Context, a forge.Account) (string, error) { return lookupAt(ctx, api, host, a.Login) }
	}
	token, err := tokenOf(ctx, forge.Account{Login: o.Login})
	if err != nil {
		return nil, err
	}
	if token == "" {
		return nil, forge.ErrNoToken
	}
	s := &shared{
		host: host, api: api, graphql: graphql, tokenOf: tokenOf,
		client: &http.Client{Timeout: time.Minute, Transport: obs.Transport(nil), CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse // a moved issue is gone; and Go would turn a PATCH into a GET
		}},
		now: time.Now, sleep: sleep, labels: map[string]bool{}, closed: map[string]bool{},
		typeOf: map[string]string{}, labelOf: map[string]string{}, typed: map[string]string{},
		links: map[string]string{}, ids: map[string]int64{}, tagged: &taggedAnswers{},
	}
	if o.LinkOut != nil && o.LinkIn != nil {
		s.linkOut, s.linkIn = o.LinkOut, o.LinkIn
		for field, to := range o.Links {
			s.links[strings.ToLower(field)] = to
		}
	}
	for _, l := range slices.Sorted(maps.Keys(o.Types)) { // sorted: one label per type, always the same
		s.typeOf[strings.ToLower(l)] = o.Types[l]
		if _, ok := s.labelOf[strings.ToLower(o.Types[l])]; !ok {
			s.labelOf[strings.ToLower(o.Types[l])] = l
		}
	}
	return &Forge{s: s, token: token, login: o.Login}, nil
}

// String is the key, so that printing a Forge never shows its token.
func (f *Forge) String() string { return f.Key() }

// Key is the host and owner/repo, like github.com/guilbep/git-board-test.
func (f *Forge) Key() string { return f.s.host + "/" + f.s.project }

func (f *Forge) Server() string { return f.s.host }

func (f *Forge) Me(ctx context.Context) (forge.Account, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.me == nil {
		var u user
		if err := f.call(ctx, http.MethodGet, f.s.api+"/user", nil, &u); err != nil {
			return forge.Account{}, err
		}
		a := u.account()
		f.me = &a
	}
	return *f.me, nil
}

// User is the account of a login (forge.UserFinder).
func (f *Forge) User(ctx context.Context, login string) (forge.Account, error) {
	var u user
	if err := f.call(ctx, http.MethodGet, f.s.api+"/users/"+url.PathEscape(login), nil, &u); err != nil {
		return forge.Account{}, err
	}
	if u.ID == 0 {
		return forge.Account{}, forge.ErrNotFound
	}
	return u.account(), nil
}

// PublicUser is the account of a login on github.com, asked with no
// token: a public fact, for a board that syncs with no GitHub forge. api
// is "" for api.github.com; tests, a fake.
func PublicUser(ctx context.Context, api, login string) (forge.Account, error) {
	api = strings.TrimSuffix(cmp.Or(api, "https://api.github.com"), "/")
	if err := checkURL(api, "api.github.com"); err != nil {
		return forge.Account{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, api+"/users/"+url.PathEscape(login), nil)
	if err != nil {
		return forge.Account{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	client := &http.Client{Transport: obs.Transport(nil), CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return forge.Account{}, fmt.Errorf("github: %w", err)
	}
	defer res.Body.Close()
	var u user
	switch {
	case res.StatusCode == http.StatusNotFound:
		return forge.Account{}, forge.ErrNotFound
	case res.StatusCode != http.StatusOK:
		return forge.Account{}, fmt.Errorf("github: GET /users/%s: %s", login, res.Status)
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&u); err != nil || u.ID == 0 {
		return forge.Account{}, fmt.Errorf("github: GET /users/%s: no user in the answer", login)
	}
	return u.account(), nil
}

// FullName is the repository's owner/repo as GitHub spells it: a URL may
// name it in another case.
func (f *Forge) FullName(ctx context.Context) (string, error) {
	var r struct {
		FullName string `json:"full_name"`
	}
	if err := f.call(ctx, http.MethodGet, f.s.repo, nil, &r); err != nil {
		return "", err
	}
	if r.FullName == "" {
		return "", fmt.Errorf("github: %s has no full_name", f.s.project)
	}
	return r.FullName, nil
}

// Visibility is the repository's: internal, on an Enterprise, is private
// with every member of the enterprise as a reader.
func (f *Forge) Visibility(ctx context.Context) (forge.Visibility, error) {
	var r struct {
		Private    bool   `json:"private"`
		Visibility string `json:"visibility"`
	}
	if err := f.call(ctx, http.MethodGet, f.s.repo, nil, &r); err != nil {
		return "", err
	}
	switch {
	case r.Visibility == "internal":
		return forge.Internal, nil
	case r.Private:
		return forge.Private, nil
	}
	return forge.Public, nil
}

// As looks up the account's token, and takes it only when GitHub says it is
// that account's: a login can be renamed, and a helper can answer with
// another account's token.
func (f *Forge) As(ctx context.Context, a forge.Account) (forge.Forge, error) {
	me, err := f.Me(ctx)
	if err != nil {
		return nil, err
	}
	if a.ID == me.ID {
		return f, nil
	}
	token, err := f.s.tokenOf(ctx, a)
	if err != nil || token == "" || token == f.token {
		return nil, forge.ErrNoToken
	}
	g := &Forge{s: f.s, token: token, login: a.Login}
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

// Issues lists the issues updated from a minute before since, oldest first,
// without pull requests.
func (f *Forge) Issues(ctx context.Context, since int64) ([]forge.Issue, error) {
	q := "/issues?state=all&sort=created&direction=asc"
	if since > 0 {
		q += "&since=" + time.Unix(max(since-margin, 0), 0).UTC().Format(time.RFC3339)
	}
	gis, err := f.issues(ctx, q)
	if err != nil {
		return nil, err
	}
	return f.read(ctx, gis)
}

func (f *Forge) Issue(ctx context.Context, issue forge.Ref) (forge.Issue, error) {
	n, err := number(issue)
	if err != nil {
		return forge.Issue{}, err
	}
	var gi ghIssue
	if err := f.call(ctx, http.MethodGet, f.s.repo+"/issues/"+n, nil, &gi); err != nil {
		return forge.Issue{}, err
	}
	if id(gi.ID) != issue.ID {
		return forge.Issue{}, fmt.Errorf("github: #%s is another issue than %s: %w", n, issue.ID, forge.ErrNotFound)
	}
	if gi.PullRequest != nil {
		return forge.Issue{}, fmt.Errorf("github: #%s is a pull request: %w", n, forge.ErrConfidential)
	}
	out, err := f.read(ctx, []ghIssue{gi})
	if err != nil {
		return forge.Issue{}, err
	}
	return f.Complete(ctx, out[0])
}

// Complete reads a listed issue's comments, a request per hundred.
func (f *Forge) Complete(ctx context.Context, is forge.Issue) (forge.Issue, error) {
	if !is.Partial {
		return is, nil
	}
	cs, err := pages(ctx, f, f.s.repo+"/issues/"+is.Number+"/comments", func(c ghComment) int64 { return c.ID })
	if err != nil {
		return is, err
	}
	is.Comments = nil
	for _, c := range cs {
		is.Comments = append(is.Comments, c.comment())
	}
	is.Partial = false
	return is, nil
}

func (f *Forge) CreateIssue(ctx context.Context, title, body string) (forge.Issue, error) {
	var gi ghIssue
	if err := f.call(ctx, http.MethodPost, f.s.repo+"/issues", map[string]string{"title": title, "body": body}, &gi); err != nil {
		return forge.Issue{}, err
	}
	return gi.issue(ghTimes{}), nil
}

func (f *Forge) CreateComment(ctx context.Context, issue forge.Ref, body string) (forge.Comment, error) {
	n, err := number(issue)
	if err != nil {
		return forge.Comment{}, err
	}
	var c ghComment
	if err := f.call(ctx, http.MethodPost, f.s.repo+"/issues/"+n+"/comments", map[string]string{"body": body}, &c); err != nil {
		return forge.Comment{}, err
	}
	return c.comment(), nil
}

// EditComment needs only the comment's id: GitHub names comments alone.
func (f *Forge) EditComment(ctx context.Context, _ forge.Ref, commentID, body string) error {
	return f.call(ctx, http.MethodPatch, f.s.repo+"/issues/comments/"+url.PathEscape(commentID), map[string]string{"body": body}, nil)
}

func (f *Forge) SetTitle(ctx context.Context, issue forge.Ref, title string) error {
	return f.patch(ctx, issue, map[string]any{"title": title}, nil)
}

func (f *Forge) SetBody(ctx context.Context, issue forge.Ref, body string) error {
	return f.patch(ctx, issue, map[string]any{"body": body}, nil)
}

func (f *Forge) SetStatus(ctx context.Context, issue forge.Ref, status string) error {
	if err := f.patch(ctx, issue, map[string]any{"state": status}, nil); err != nil {
		return err
	}
	f.s.mu.Lock()
	f.s.closed[issue.Number] = status == "closed"
	f.s.mu.Unlock()
	return nil
}

// closedAs is the label prefix of git-board's close reason.
const closedAs = "closed-as:"

// reasons are GitHub's state_reason values by git-board's closed-as label
// value. completed has no label.
var reasons = map[string]string{"not-planned": "not_planned", "duplicate": "duplicate"}

// reason is GitHub's state_reason a closed-as label names.
func reason(l string) (string, bool) {
	v, ok := strings.CutPrefix(strings.ToLower(l), closedAs)
	r, known := reasons[v]
	return r, ok && known
}

// ChangeLabels makes each added label the project lacks, adds them in one
// write, then removes the others one by one. An added label GitHub leaves
// out, as it does without push access, is refused.
//
// A closed-as label is GitHub's close reason, not a label: adding one
// writes its reason, removing one writes completed. The write sends the
// state with the reason, as GitHub ignores a reason alone. So it goes only
// when the issue is closed as last read or set through this adapter: a
// refused close is not made by a reason. On an open issue an added reason
// is refused and a removed one has nothing to write. A removed one also
// goes as a label, for an issue that carries a real label of that name.
func (f *Forge) ChangeLabels(ctx context.Context, issue forge.Ref, add, remove []string) error {
	n, err := number(issue)
	if err != nil {
		return err
	}
	var why []string
	var refused []string // left out by GitHub: the others still go
	var write string     // the reason to write, "" for none
	var asked []string   // the closed-as labels it stands for
	for _, l := range remove {
		if _, ok := reason(l); ok {
			write, asked = "completed", append(asked, l)
		}
	}
	add = slices.DeleteFunc(slices.Clone(add), func(l string) bool {
		r, ok := reason(l)
		if ok {
			write, asked = r, append(asked, l)
		}
		return ok
	})
	if write != "" {
		f.s.mu.Lock()
		closed := f.s.closed[n]
		f.s.mu.Unlock()
		switch {
		case closed:
			err := f.patch(ctx, issue, map[string]any{"state": "closed", "state_reason": write}, nil)
			if errors.Is(err, forge.ErrRefused) {
				refused, why = append(refused, asked...), append(why, "github: #"+n+" refused the close reason")
			} else if err != nil {
				return err
			}
		case write != "completed": // an open issue has no reason: a reopen cleared it
			refused, why = append(refused, asked...), append(why, "github: #"+n+" is open, a close reason needs it closed")
		}
	}
	add, typeRefused, err := f.changeType(ctx, issue, n, add, remove)
	if err != nil {
		return err
	}
	if len(typeRefused) > 0 {
		refused, why = append(refused, typeRefused...), append(why, "github: #"+n+" refused the issue type")
	}
	add, remove, linkRefused, err := f.changeLinks(ctx, issue, n, add, remove)
	if err != nil {
		return err
	}
	if len(linkRefused) > 0 {
		refused, why = append(refused, linkRefused...), append(why, "github: #"+n+" refused the link")
	}
	path := f.s.repo + "/issues/" + n + "/labels"
	left := false // a label left out, apart from the reason
	if len(add) > 0 {
		for _, l := range add {
			if err := f.label(ctx, l); err != nil {
				return err
			}
		}
		var got []label
		if err := f.call(ctx, http.MethodPost, path, map[string]any{"labels": add}, &got); err != nil {
			return err
		}
		for _, l := range add {
			if !slices.ContainsFunc(got, func(g label) bool { return strings.EqualFold(g.Name, l) }) {
				refused, left = append(refused, l), true
			}
		}
	}
	for _, l := range remove {
		// not found: the issue doesn't have it, already removed
		if err := f.call(ctx, http.MethodDelete, path+"/"+url.PathEscape(l), nil, nil); errors.Is(err, forge.ErrRefused) {
			if !slices.Contains(refused, l) {
				refused, left = append(refused, l), true
			}
		} else if err != nil && !errors.Is(err, forge.ErrNotFound) {
			return err
		}
	}
	if left {
		why = append(why, "github: #"+n+" left them out")
	}
	if len(refused) > 0 {
		return &forge.Refused{Values: refused, Why: strings.Join(why, ", ")}
	}
	return nil
}

// changeType writes the issue type that an added label stands for, and is
// add without the labels it wrote as the type. A removed one clears the
// type when the issue has that type. It still goes as a label, for an old
// real label of that name. A label whose type the organization lacks
// stays a label. refused are the labels of a refused type write.
func (f *Forge) changeType(ctx context.Context, issue forge.Ref, n string, add, remove []string) (rest, refused []string, err error) {
	typeOf := func(l string) string { return f.s.typeOf[strings.ToLower(l)] }
	if !slices.ContainsFunc(slices.Concat(add, remove), func(l string) bool { return typeOf(l) != "" }) {
		return add, nil, nil
	}
	org, err := f.orgTypes(ctx)
	if err != nil {
		return add, nil, err
	}
	cur, err := f.issueType(ctx, n)
	if err != nil {
		return add, nil, err
	}
	var write any // the type's name, nil to clear it
	set := false
	var asked []string
	for _, l := range remove {
		if t := typeOf(l); t != "" && strings.EqualFold(t, cur) {
			set, asked = true, append(asked, l)
		}
	}
	rest = slices.DeleteFunc(slices.Clone(add), func(l string) bool {
		name, ok := org[strings.ToLower(typeOf(l))]
		if ok {
			write, set, asked = name, true, append(asked, l)
		}
		return ok
	})
	if name, _ := write.(string); !set || strings.EqualFold(name, cur) && cur != "" {
		return rest, nil, nil
	}
	err = f.patch(ctx, issue, map[string]any{"type": write}, nil)
	if errors.Is(err, forge.ErrRefused) {
		return rest, asked, nil
	}
	if err != nil {
		return rest, nil, err
	}
	name, _ := write.(string)
	f.s.mu.Lock()
	f.s.typed[n] = name
	f.s.mu.Unlock()
	return rest, nil, nil
}

// issueType is the issue's type as last read or set, else read now.
func (f *Forge) issueType(ctx context.Context, n string) (string, error) {
	f.s.mu.Lock()
	t, ok := f.s.typed[n]
	f.s.mu.Unlock()
	if ok {
		return t, nil
	}
	var gi ghIssue
	if err := f.call(ctx, http.MethodGet, f.s.repo+"/issues/"+n, nil, &gi); err != nil {
		return "", err
	}
	return gi.typeName(), nil
}

// orgTypes are the organization's issue types by name in lower case, read
// once. A repository of a user has none. A token refused them is told
// once (WithWarn), and the kinds stay labels.
func (f *Forge) orgTypes(ctx context.Context) (map[string]string, error) {
	f.s.orgMu.Lock()
	defer f.s.orgMu.Unlock()
	if f.s.org != nil {
		return f.s.org, nil
	}
	owner, _, _ := strings.Cut(f.s.project, "/")
	var ts []struct {
		Name string `json:"name"`
	}
	err := f.call(ctx, http.MethodGet, f.s.api+"/orgs/"+url.PathEscape(owner)+"/issue-types", nil, &ts)
	switch {
	case errors.Is(err, forge.ErrNotFound): // a user's repository
	case errors.Is(err, forge.ErrRefused):
		warn(ctx, f.Key()+" cannot read the organization's issue types, so each kind stays a label: "+err.Error())
	case err != nil:
		return nil, err
	}
	f.s.org = map[string]string{}
	for _, t := range ts {
		f.s.org[strings.ToLower(t.Name)] = t.Name
	}
	return f.s.org, nil
}

type warnKey struct{}

// WithWarn is ctx, through which the adapter tells warn what a run goes
// on without, once: a token refused the organization's issue types.
func WithWarn(ctx context.Context, warn func(string)) context.Context {
	return context.WithValue(ctx, warnKey{}, warn)
}

func warn(ctx context.Context, msg string) {
	if w, ok := ctx.Value(warnKey{}).(func(string)); ok && w != nil {
		w(msg)
	}
}

// SetAssignees sends the logins, as GitHub takes, and reads back what it
// kept: it leaves out an account it won't assign, as one without access.
func (f *Forge) SetAssignees(ctx context.Context, issue forge.Ref, users []forge.Account) ([]forge.Account, error) {
	logins := []string{}
	for _, u := range users {
		logins = append(logins, u.Login)
	}
	var gi ghIssue
	if err := f.patch(ctx, issue, map[string]any{"assignees": logins}, &gi); err != nil {
		return nil, err
	}
	var kept []forge.Account
	for _, u := range gi.Assignees {
		kept = append(kept, u.account())
	}
	return kept, nil
}

func (f *Forge) patch(ctx context.Context, issue forge.Ref, fields map[string]any, out any) error {
	n, err := number(issue)
	if err != nil {
		return err
	}
	return f.call(ctx, http.MethodPatch, f.s.repo+"/issues/"+n, fields, out)
}

// label makes a label the project lacks, in GitHub's grey.
func (f *Forge) label(ctx context.Context, name string) error {
	key := strings.ToLower(name)
	f.s.mu.Lock()
	known := f.s.labels[key]
	f.s.mu.Unlock()
	if known {
		return nil
	}
	err := f.call(ctx, http.MethodGet, f.s.repo+"/labels/"+url.PathEscape(name), nil, nil)
	if errors.Is(err, forge.ErrNotFound) {
		err = f.call(ctx, http.MethodPost, f.s.repo+"/labels", map[string]string{"name": name, "color": "ededed"}, nil)
	}
	if errors.Is(err, forge.ErrRefused) {
		return nil // made meanwhile, or not ours to make: adding it tells
	}
	if err != nil {
		return err
	}
	f.s.mu.Lock()
	f.s.labels[key] = true
	f.s.mu.Unlock()
	return nil
}

// Label is one of the repository's labels, its color hex without #, as
// GitHub has it.
type Label = forge.Label

var _ forge.Labeler = (*Forge)(nil)

// Labels lists the repository's labels.
func (f *Forge) Labels(ctx context.Context) ([]Label, error) {
	type ghLabel struct {
		ID int64 `json:"id"`
		Label
	}
	all, err := pages(ctx, f, f.s.repo+"/labels", func(l ghLabel) int64 { return l.ID })
	out := make([]Label, len(all))
	for i, l := range all {
		out[i] = l.Label
	}
	return out, err
}

// SetLabel creates the label, or with update edits the one of its name
// (GitHub's names have no case): its color and description.
func (f *Forge) SetLabel(ctx context.Context, l Label, update bool) error {
	in := map[string]string{"name": l.Name, "description": l.Description}
	if l.Color != "" {
		in["color"] = l.Color
	}
	if update {
		delete(in, "name")
		return f.call(ctx, http.MethodPatch, f.s.repo+"/labels/"+url.PathEscape(l.Name), in, nil)
	}
	return f.call(ctx, http.MethodPost, f.s.repo+"/labels", in, nil)
}

// DeleteLabel removes the label from the repository, and so from its
// issues.
func (f *Forge) DeleteLabel(ctx context.Context, name string) error {
	return f.call(ctx, http.MethodDelete, f.s.repo+"/labels/"+url.PathEscape(name), nil, nil)
}

const labelCountQuery = `query($owner: String!, $name: String!, $label: String!) {
  repository(owner: $owner, name: $name) {
    label(name: $label) { issues { totalCount } pullRequests { totalCount } }
  }
}`

// LabelCount is how many of the repository's issues and pull requests
// carry the label.
func (f *Forge) LabelCount(ctx context.Context, name string) (int, error) {
	owner, repo, _ := strings.Cut(f.s.project, "/")
	var r struct {
		Data struct {
			Repository struct {
				Label *struct {
					Issues, PullRequests struct {
						TotalCount int `json:"totalCount"`
					}
				} `json:"label"`
			} `json:"repository"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	in := map[string]any{"query": labelCountQuery, "variables": map[string]string{"owner": owner, "name": repo, "label": name}}
	if err := f.call(ctx, http.MethodPost, f.s.graphql, in, &r); err != nil {
		return 0, err
	}
	if len(r.Errors) > 0 {
		return 0, fmt.Errorf("github: graphql: %s", r.Errors[0].Message)
	}
	l := r.Data.Repository.Label
	if l == nil {
		return 0, fmt.Errorf("%w: label %s", forge.ErrNotFound, name)
	}
	return l.Issues.TotalCount + l.PullRequests.TotalCount, nil
}

// number is the issue's number, which REST names issues by.
func number(issue forge.Ref) (string, error) {
	if _, err := strconv.Atoi(issue.Number); err != nil {
		return "", fmt.Errorf("github: issue %s: number %q: %w", issue.ID, issue.Number, forge.ErrNotFound)
	}
	return issue.Number, nil
}

// issues reads every page of an issue listing, each issue once. Pull
// requests are left out.
func (f *Forge) issues(ctx context.Context, query string) ([]ghIssue, error) {
	all, err := pages(ctx, f, f.s.repo+query, func(gi ghIssue) int64 { return gi.ID })
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(all, func(gi ghIssue) bool { return gi.PullRequest != nil }), nil
}

// read completes issues with their change times, a query per hundred. An
// issue with comments is Partial: they are a request each, which Complete
// makes. An issue whose times fail to load is an error, never half an
// issue.
func (f *Forge) read(ctx context.Context, gis []ghIssue) ([]forge.Issue, error) {
	times := map[string]ghTimes{}
	for chunk := range slices.Chunk(gis, perPage) {
		err := errNoGraphQL
		if !f.s.noGraphQL.Load() {
			err = f.times(ctx, chunk, times)
		}
		if errors.Is(err, errNoGraphQL) { // a proxy that lets REST through alone, or a token that may not
			f.s.noGraphQL.Store(true)
			if err := f.timesREST(ctx, gis, times); err != nil {
				return nil, err
			}
			break
		}
		if err != nil {
			return nil, err
		}
	}
	out := make([]forge.Issue, 0, len(gis))
	f.s.mu.Lock()
	for _, gi := range gis {
		f.s.closed[strconv.Itoa(gi.Number)] = gi.State == "closed"
		if len(f.s.typeOf) > 0 {
			f.s.typed[strconv.Itoa(gi.Number)] = gi.typeName()
		}
		if len(f.s.links) > 0 {
			f.s.ids[strconv.Itoa(gi.Number)] = gi.ID
		}
	}
	f.s.mu.Unlock()
	for _, gi := range gis {
		t, ok := times[gi.NodeID]
		if !ok {
			return nil, fmt.Errorf("github: #%d: no change times", gi.Number)
		}
		is := gi.issue(t)
		is.Partial = gi.Comments > 0
		// the type reads as its label, and a type with no label here is left out
		if l := f.s.labelOf[strings.ToLower(gi.typeName())]; l != "" && !slices.ContainsFunc(is.Labels, func(x string) bool { return strings.EqualFold(x, l) }) {
			is.Labels = append(is.Labels, l)
		}
		if len(f.s.links) > 0 {
			if err := f.readLinks(ctx, gi, &is); err != nil {
				return nil, err
			}
		}
		out = append(out, is)
	}
	return out, nil
}

// timesQuery reads what REST lacks: when the body was last edited, and the
// last rename and reopening.
const timesQuery = `query($ids: [ID!]!) {
  nodes(ids: $ids) {
    ... on Issue {
      id
      lastEditedAt
      renamed: timelineItems(itemTypes: [RENAMED_TITLE_EVENT], last: 1) { nodes { ... on RenamedTitleEvent { createdAt } } }
      reopened: timelineItems(itemTypes: [REOPENED_EVENT], last: 1) { nodes { ... on ReopenedEvent { createdAt } } }
    }
  }
}`

// times reads up to a hundred issues' change times, in one query.
func (f *Forge) times(ctx context.Context, gis []ghIssue, into map[string]ghTimes) error {
	ids := make([]string, len(gis))
	for i, gi := range gis {
		ids[i] = gi.NodeID
	}
	var r struct {
		Data struct {
			Nodes []*ghTimes `json:"nodes"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	in := map[string]any{"query": timesQuery, "variables": map[string]any{"ids": ids}}
	if err := f.call(ctx, http.MethodPost, f.s.graphql, in, &r); errors.Is(err, forge.ErrRefused) || errors.Is(err, forge.ErrNotFound) {
		return errNoGraphQL
	} else if err != nil {
		return err
	}
	if len(r.Errors) > 0 {
		return fmt.Errorf("github: graphql: %s", r.Errors[0].Message)
	}
	for _, t := range r.Data.Nodes {
		if t != nil {
			into[t.ID] = *t
		}
	}
	return nil
}

// timesREST is times where GraphQL is refused: the renames and the reopenings
// are in the issues' events. REST does not say when a body was edited, so an
// issue that changed since it was opened has the time of its last change there:
// in a conflict the forge's text can win where ours was later, never the other
// way round, and ours stays in the issue's log.
// ponytail: one issue's events are a request, the repository's a hundred to a
// request; a few issues are read one by one, more from the whole list.
func (f *Forge) timesREST(ctx context.Context, gis []ghIssue, into map[string]ghTimes) error {
	type event struct {
		ID      int64     `json:"id"`
		Event   string    `json:"event"`
		Created time.Time `json:"created_at"`
		Issue   struct {
			Number int `json:"number"`
		} `json:"issue"`
	}
	const oneByOne = 20
	moved := slices.DeleteFunc(slices.Clone(gis), func(gi ghIssue) bool { return !gi.Updated.After(gi.Created) })
	last := map[int]map[string]event{}
	take := func(n int, es []event) {
		for _, e := range es {
			if last[n] == nil {
				last[n] = map[string]event{}
			}
			if was, ok := last[n][e.Event]; !ok || e.Created.After(was.Created) {
				last[n][e.Event] = e
			}
		}
	}
	id := func(e event) int64 { return e.ID }
	if len(moved) <= oneByOne {
		for _, gi := range moved {
			es, err := pages(ctx, f, fmt.Sprintf("%s/issues/%d/events", f.s.repo, gi.Number), id)
			if err != nil {
				return err
			}
			take(gi.Number, es)
		}
	} else {
		es, err := pages(ctx, f, f.s.repo+"/issues/events", id)
		if err != nil {
			return err
		}
		for _, e := range es {
			take(e.Issue.Number, []event{e})
		}
	}
	for _, gi := range gis {
		t := ghTimes{ID: gi.NodeID, bodyUnknown: gi.Updated.After(gi.Created)}
		if e, ok := last[gi.Number]["renamed"]; ok {
			t.Renamed.Nodes = append(t.Renamed.Nodes, happened{e.Created})
		}
		if e, ok := last[gi.Number]["reopened"]; ok {
			t.Reopened.Nodes = append(t.Reopened.Nodes, happened{e.Created})
		}
		into[gi.NodeID] = t
	}
	return nil
}

// pages reads every page of a listing, each item once by its id: paging
// can list one twice, as when an item comes in between two pages.
func pages[T any](ctx context.Context, f *Forge, u string, id func(T) int64) ([]T, error) {
	sep := "?"
	if strings.Contains(u, "?") {
		sep = "&"
	}
	var out []T
	seen := map[int64]bool{}
	for page := 1; ; page++ {
		var batch []T
		if err := f.call(ctx, http.MethodGet, fmt.Sprintf("%s%sper_page=%d&page=%d", u, sep, perPage, page), nil, &batch); err != nil {
			return nil, err
		}
		for _, x := range batch {
			if !seen[id(x)] {
				seen[id(x)] = true
				out = append(out, x)
			}
		}
		if len(batch) < perPage {
			return out, nil
		}
	}
}

var errNoGraphQL = errors.New("github: no GraphQL here")

var errUnauthorized = errors.New("github: bad credentials")

// call makes one request, and reads its answer into out. A write is paced.
// A rate limit is waited out and the request tried again, three times at
// most. A read is also tried again after a 5xx or a broken connection,
// for as long as forge.Backoff says; a write never is, as GitHub may have
// made it. Each wait is told (forge.Waiting).
func (f *Forge) call(ctx context.Context, method, u string, in, out any) error {
	_, err := f.ask(ctx, method, u, in, out)
	return err
}

// ask is call, with the answer's header.
func (f *Forge) ask(ctx context.Context, method, u string, in, out any) (http.Header, error) {
	var body []byte
	if in != nil {
		var err error
		if body, err = json.Marshal(in); err != nil {
			return nil, err
		}
	}
	read := method == http.MethodGet || u == f.s.graphql
	var limits, fails int // rate limits waited out; a read's failures, waited for waited
	var waited time.Duration
	for {
		if !read {
			if err := f.s.pace(ctx, f.Key()); err != nil {
				return nil, err
			}
		}
		code, h, data, err := f.do(ctx, method, u, body)
		var wait time.Duration
		var why string
		switch {
		case err != nil:
			var ok bool
			if wait, ok = forge.Backoff(fails, waited); !ok || !read || ctx.Err() != nil {
				return nil, err
			}
			fails, waited, why = fails+1, waited+wait, "GitHub doesn't answer"
		case code < 300:
			if out == nil || len(data) == 0 {
				return h, nil
			}
			if err := json.Unmarshal(data, out); err != nil {
				return nil, fmt.Errorf("github: %s %s: %w", method, u, err)
			}
			return h, nil
		default:
			var e struct {
				Message string `json:"message"`
			}
			_ = json.Unmarshal(data, &e)
			limit, limited := rateLimited(code, h, e.Message, f.s.now())
			var ok bool
			switch {
			case limited && limits < retries:
				limits, wait, why = limits+1, limit, "GitHub's rate limit"
			case code >= 500 && read:
				if wait, ok = forge.Backoff(fails, waited); !ok {
					return nil, statusError(method, u, code, e.Message, limited)
				}
				fails, waited, why = fails+1, waited+wait, fmt.Sprintf("GitHub answers %d", code)
			default:
				if code == http.StatusUnauthorized && !limited {
					forge.TokenRefused(ctx, f.s.host, f.login) // the server's state of the logins hears it at once
				}
				return nil, statusError(method, u, code, e.Message, limited)
			}
		}
		forge.Waiting(ctx, forge.Wait{Forge: f.Key(), Why: why, For: wait})
		if err := f.s.sleep(ctx, wait); err != nil {
			return nil, err
		}
	}
}

func (f *Forge) do(ctx context.Context, method, u string, body []byte) (int, http.Header, []byte, error) {
	var r io.Reader
	if body != nil {
		r = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, r)
	if err != nil {
		return 0, nil, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+f.token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "git-board")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	key := ""
	if method == http.MethodGet {
		key = f.token + " " + u
		if t, ok := f.s.tagged.get(key); ok {
			req.Header.Set("If-None-Match", t.etag)
		}
	}
	resp, err := f.s.client.Do(req)
	if err != nil {
		return 0, nil, nil, err
	}
	defer resp.Body.Close()
	forge.Limits(ctx, resp.Header.Get("X-RateLimit-Remaining"), resp.Header.Get("X-RateLimit-Limit"), resp.Header.Get("X-RateLimit-Reset"))
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if key != "" && err == nil {
		switch {
		case resp.StatusCode == http.StatusNotModified:
			if t, ok := f.s.tagged.get(key); ok {
				return http.StatusOK, t.header, t.data, nil // as it was: GitHub counts no rate limit for it
			}
		case resp.StatusCode == http.StatusOK && resp.Header.Get("ETag") != "":
			f.s.tagged.put(key, taggedAnswer{etag: resp.Header.Get("ETag"), header: resp.Header, data: data})
		}
	}
	return resp.StatusCode, resp.Header, data, err
}

// taggedAnswers are the last answer of each GET that came with an ETag, by
// token and URL: asked again, it goes If-None-Match, and GitHub's 304 costs
// no rate limit (an unchanged issue's comments, read again by each sync).
// ponytail: in memory, the last maxTagged; a server's syncs share them, a
// command's start empty; kept in the sync state if commands sync often.
type taggedAnswers struct {
	most int // the longest answer kept, 0 for any
	mu   sync.Mutex
	by   map[string]taggedAnswer
}

type taggedAnswer struct {
	etag   string
	header http.Header
	data   []byte
}

const maxTagged = 4096

func (t *taggedAnswers) get(key string) (taggedAnswer, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	a, ok := t.by[key]
	return a, ok
}

func (t *taggedAnswers) put(key string, a taggedAnswer) {
	if t.most > 0 && len(a.data) > t.most {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.by == nil {
		t.by = map[string]taggedAnswer{}
	}
	if _, ok := t.by[key]; !ok && len(t.by) >= maxTagged {
		for k := range t.by { // one out, any: a full map keeps working
			delete(t.by, k)
			break
		}
	}
	t.by[key] = a
}

// rateLimited says whether GitHub turned a request away for a rate limit,
// and how long to wait: Retry-After when given, else until the reset when
// none is left, else a minute.
func rateLimited(code int, h http.Header, msg string, now time.Time) (time.Duration, bool) {
	if code != http.StatusForbidden && code != http.StatusTooManyRequests {
		return 0, false
	}
	if s, err := strconv.Atoi(h.Get("Retry-After")); err == nil {
		return time.Duration(s) * time.Second, true
	}
	if h.Get("X-RateLimit-Remaining") == "0" {
		if reset, err := strconv.ParseInt(h.Get("X-RateLimit-Reset"), 10, 64); err == nil {
			return max(time.Unix(reset, 0).Sub(now), 0) + time.Second, true
		}
	}
	if code == http.StatusTooManyRequests || strings.Contains(strings.ToLower(msg), "rate limit") {
		return time.Minute, true
	}
	return 0, false
}

// statusError maps GitHub's answer to forge's errors. A rate limit is never
// a refusal.
func statusError(method, u string, code int, msg string, limited bool) error {
	var why error
	switch {
	case limited:
	case code == http.StatusUnauthorized:
		why = errUnauthorized
	case code/100 == 3:
		why = forge.ErrMoved
	case code == http.StatusNotFound || code == http.StatusGone:
		why = forge.ErrNotFound
	case code == http.StatusForbidden || code == http.StatusUnprocessableEntity:
		why = forge.ErrRefused
	}
	err := fmt.Sprintf("github: %s %s: %d %s", method, u, code, msg)
	if why == nil {
		return errors.New(err)
	}
	return fmt.Errorf("%s: %w", err, why)
}

// pace waits for a write's turn: a second after the last write, as GitHub
// asks, which keeps under its 80 a minute, and under 500 an hour.
// ponytail: one pace per New, shared by its As views; one per token if
// several projects on one host sync at once.
func (s *shared) pace(ctx context.Context, key string) error {
	s.mu.Lock()
	now := s.now()
	s.writes = slices.DeleteFunc(s.writes, func(t time.Time) bool { return now.Sub(t) >= time.Hour })
	at := now
	if n := len(s.writes); n > 0 {
		at = later(at, s.writes[n-1].Add(time.Second))
		if n >= perHour {
			at = later(at, s.writes[n-perHour].Add(time.Hour))
		}
	}
	s.writes = append(s.writes, at)
	s.mu.Unlock()
	if d := at.Sub(now); d > 5*time.Second { // a second between writes isn't worth telling
		forge.Waiting(ctx, forge.Wait{Forge: key, Why: "GitHub's limit of 500 writes an hour", For: d})
	}
	return s.sleep(ctx, at.Sub(now))
}

func later(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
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

// What GitHub answers.

type user struct {
	ID    int64  `json:"id"`
	Login string `json:"login"`
}

func (u user) account() forge.Account { return forge.Account{ID: id(u.ID), Login: u.Login} }

type label struct {
	Name string `json:"name"`
}

type ghIssue struct {
	ID          int64      `json:"id"`
	NodeID      string     `json:"node_id"`
	Number      int        `json:"number"`
	URL         string     `json:"html_url"`
	Title       string     `json:"title"`
	Body        string     `json:"body"`
	State       string     `json:"state"`
	StateReason string     `json:"state_reason"`
	User        user       `json:"user"`
	Labels      []label    `json:"labels"`
	Assignees   []user     `json:"assignees"`
	Comments    int        `json:"comments"`
	Created     time.Time  `json:"created_at"`
	Updated     time.Time  `json:"updated_at"`
	Closed      *time.Time `json:"closed_at"`
	PullRequest *struct{}  `json:"pull_request"`
	Type        *label     `json:"type"` // the issue type: its name, nil for none
	APIURL      string     `json:"url"`
	ParentURL   string     `json:"parent_issue_url"`
	Deps        *struct {
		BlockedBy int `json:"blocked_by"`
	} `json:"issue_dependencies_summary"`
}

func (gi ghIssue) typeName() string {
	if gi.Type == nil {
		return ""
	}
	return gi.Type.Name
}

type ghComment struct {
	ID      int64     `json:"id"`
	Body    string    `json:"body"`
	User    user      `json:"user"`
	Created time.Time `json:"created_at"`
	Updated time.Time `json:"updated_at"`
}

type ghTimes struct {
	ID           string     `json:"id"`
	LastEditedAt *time.Time `json:"lastEditedAt"`
	Renamed      events     `json:"renamed"`
	Reopened     events     `json:"reopened"`
	bodyUnknown  bool       // read without GraphQL: the body may have changed
}

type events struct {
	Nodes []happened `json:"nodes"`
}

type happened struct {
	CreatedAt time.Time `json:"createdAt"`
}

// issue is the forge's issue. Its status is GitHub's state: one closed as
// not planned is closed. A closed issue's state_reason not_planned or
// duplicate is the label closed-as:not-planned or closed-as:duplicate,
// completed none. Its title, body and
// status changed when GitHub last renamed it, edited its body, and closed
// or reopened it, else at its creation.
func (gi ghIssue) issue(t ghTimes) forge.Issue {
	created := gi.Created.Unix()
	is := forge.Issue{
		ID: id(gi.ID), Number: strconv.Itoa(gi.Number), URL: gi.URL, Author: gi.User.account(),
		Created: created, Updated: gi.Updated.Unix(), Title: lf(gi.Title), Body: lf(gi.Body), Status: gi.State,
		Changed: map[string]int64{"title": created, "body": created, "status": created},
	}
	for _, l := range gi.Labels {
		is.Labels = append(is.Labels, l.Name)
	}
	for v, r := range reasons {
		l := closedAs + v
		if gi.State == "closed" && gi.StateReason == r && !slices.ContainsFunc(is.Labels, func(x string) bool { return strings.EqualFold(x, l) }) {
			is.Labels = append(is.Labels, l)
		}
	}
	for _, u := range gi.Assignees {
		is.Assignees = append(is.Assignees, u.account())
	}
	switch {
	case t.LastEditedAt != nil:
		is.Changed["body"] = t.LastEditedAt.Unix()
	case t.bodyUnknown:
		is.Changed["body"] = is.Updated
	}
	if n := len(t.Renamed.Nodes); n > 0 {
		is.Changed["title"] = t.Renamed.Nodes[n-1].CreatedAt.Unix()
	}
	switch n := len(t.Reopened.Nodes); {
	case gi.State == "closed" && gi.Closed != nil:
		is.Changed["status"] = gi.Closed.Unix()
	case gi.State == "open" && n > 0:
		is.Changed["status"] = t.Reopened.Nodes[n-1].CreatedAt.Unix()
	}
	return is
}

// comment is the forge's comment. GitHub moves updated_at when its text is
// edited.
func (c ghComment) comment() forge.Comment {
	out := forge.Comment{ID: id(c.ID), Body: lf(c.Body), Author: c.User.account(), Time: c.Created.Unix()}
	if c.Updated.After(c.Created) {
		out.Edited = c.Updated.Unix()
	}
	return out
}

func id(n int64) string { return strconv.FormatInt(n, 10) }

// lf undoes a web edit's \r\n, which would break the blank lines around
// sync's header and marker.
func lf(s string) string { return strings.ReplaceAll(s, "\r\n", "\n") }

// Project is one of the repository's GitHub Projects (v2), its fields in
// the Project's order.
type Project struct {
	Owner  string
	Number int
	Title  string
	Fields []ProjectField
}

// ProjectField is a Project's field: its type (SINGLE_SELECT, NUMBER,
// ITERATION, DATE, TEXT, or one of GitHub's own: TITLE, ASSIGNEES…), a
// single select's options in order, an iteration's length in days and
// start day.
type ProjectField struct {
	Name     string
	DataType string
	Options  []ProjectOption
	Duration int
	StartDay int
}

// ProjectOption is a single select's option: its color as GitHub names it
// (GRAY, BLUE…) and its description.
type ProjectOption struct {
	Name, Color, Description string
}

const projectsQuery = `query($owner: String!, $name: String!) {
  repository(owner: $owner, name: $name) {
    projectsV2(first: 10) { nodes { number title owner { ... on Organization { login } ... on User { login } }
      fields(first: 50) { nodes {
        ... on ProjectV2FieldCommon { name dataType }
        ... on ProjectV2SingleSelectField { options { name color description } }
        ... on ProjectV2IterationField { configuration { duration startDay } }
      } } } }
  }
}`

// Projects lists the Projects linked to the repository. A token without
// the read:project scope gets GitHub's error.
func (f *Forge) Projects(ctx context.Context) ([]Project, error) {
	owner, repo, _ := strings.Cut(f.s.project, "/")
	var r struct {
		Data struct {
			Repository struct {
				ProjectsV2 struct {
					Nodes []struct {
						Number int    `json:"number"`
						Title  string `json:"title"`
						Owner  struct {
							Login string `json:"login"`
						} `json:"owner"`
						Fields struct {
							Nodes []struct {
								Name          string          `json:"name"`
								DataType      string          `json:"dataType"`
								Options       []ProjectOption `json:"options"`
								Configuration struct {
									Duration int `json:"duration"`
									StartDay int `json:"startDay"`
								} `json:"configuration"`
							} `json:"nodes"`
						} `json:"fields"`
					} `json:"nodes"`
				} `json:"projectsV2"`
			} `json:"repository"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	in := map[string]any{"query": projectsQuery, "variables": map[string]string{"owner": owner, "name": repo}}
	if err := f.call(ctx, http.MethodPost, f.s.graphql, in, &r); err != nil {
		return nil, err
	}
	if len(r.Errors) > 0 {
		return nil, fmt.Errorf("github: graphql: %s", r.Errors[0].Message)
	}
	var out []Project
	for _, n := range r.Data.Repository.ProjectsV2.Nodes {
		p := Project{Owner: cmp.Or(n.Owner.Login, owner), Number: n.Number, Title: n.Title}
		for _, fl := range n.Fields.Nodes {
			p.Fields = append(p.Fields, ProjectField{Name: fl.Name, DataType: fl.DataType, Options: fl.Options,
				Duration: fl.Configuration.Duration, StartDay: fl.Configuration.StartDay})
		}
		out = append(out, p)
	}
	return out, nil
}

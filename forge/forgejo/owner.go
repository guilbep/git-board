package forgejo

import (
	"cmp"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/guilbep/git-board/forge"
)

// Owner is an organization, or the token's own account, on a Forgejo: what it
// has, to read.
type Owner struct {
	f    *Forge
	name string
}

// NewOwner is the organization or account name on the Forgejo at baseURL. It
// asks nothing of it.
func NewOwner(ctx context.Context, baseURL, name, login string) (*Owner, error) {
	name = strings.Trim(name, "/")
	if name == "" || strings.Contains(name, "/") {
		return nil, fmt.Errorf("forgejo: %q isn't an organization's name", name)
	}
	f, err := open(ctx, baseURL, name, login)
	if err != nil {
		return nil, err
	}
	return &Owner{f: f, name: name}, nil
}

// Me is the account of the token.
func (o *Owner) Me(ctx context.Context) (forge.Account, error) { return o.f.Me(ctx) }

// Token is what git may ask this host with.
func (o *Owner) Token() string { return o.f.token }

func (r repo) key() int64 { return r.ID }

// Repositories are all that the token can see of the organization, or of its
// own account. A listing that fails on the way answers none.
func (o *Owner) Repositories(ctx context.Context) ([]forge.Repository, error) {
	rs, err := pages[repo](ctx, o.f, o.f.p.root+"/orgs/"+url.PathEscape(o.name)+"/repos", nil, forge.MaxPages)
	if errors.Is(err, forge.ErrNotFound) && !errors.Is(err, forge.ErrMoved) {
		me, merr := o.Me(ctx)
		if merr != nil {
			return nil, merr
		}
		if !strings.EqualFold(me.Login, o.name) {
			return nil, err
		}
		rs, err = pages[repo](ctx, o.f, o.f.p.root+"/users/"+url.PathEscape(o.name)+"/repos", nil, forge.MaxPages)
	}
	if err != nil {
		return nil, err
	}
	var out []forge.Repository
	for _, r := range rs {
		x := forge.Repository{ID: strconv.FormatInt(r.ID, 10), Path: r.FullName, Branch: r.Branch, Pushed: r.Updated, Archived: r.Archived, Fork: r.Fork,
			NoIssues: r.HasIssues != nil && !*r.HasIssues, About: r.Description, Topics: r.Topics, Language: r.Language, Size: r.Size << 10}
		if r.Empty { // the forge names the branch that it would have
			x.Branch = ""
		}
		out = append(out, x)
	}
	return out, nil
}

func (o *Owner) repo(r forge.Repository) (string, error) {
	if !repoPath.MatchString(r.Path) {
		return "", fmt.Errorf("forgejo: %q isn't owner/repo", r.Path)
	}
	return o.f.p.root + "/repos/" + r.Path, nil
}

// File is a file at the root of a repository's default branch;
// forge.ErrNotFound for none.
func (o *Owner) File(ctx context.Context, r forge.Repository, name string) ([]byte, error) {
	at, err := o.repo(r)
	if err != nil {
		return nil, err
	}
	var got struct {
		Type     string `json:"type"`
		Encoding string `json:"encoding"`
		Content  string `json:"content"`
	}
	if err := o.f.call(ctx, http.MethodGet, at+"/contents/"+url.PathEscape(name), nil, nil, &got); err != nil {
		return nil, err
	}
	if got.Type != "file" || got.Encoding != "base64" {
		return nil, fmt.Errorf("forgejo: %s in %s: no plain file", name, r.Path)
	}
	return base64.StdEncoding.DecodeString(got.Content)
}

// Fork copies the repository at path to the token's own account. The forge
// refuses a second one.
func (o *Owner) Fork(ctx context.Context, path string) (string, error) {
	at, err := o.repo(forge.Repository{Path: path})
	if err != nil {
		return "", err
	}
	var got repo
	err = o.f.call(ctx, http.MethodPost, at+"/forks", nil, struct{}{}, &got)
	if err == nil && got.FullName == "" {
		err = errors.New("forgejo: it named no fork")
	}
	return got.FullName, err
}

// Create makes an empty repository in the token's own account, private unless
// public, without actions: the branches that go there would run them a second
// time. With forge.ErrTaken, it answers the one that has the name.
func (o *Owner) Create(ctx context.Context, name string, public bool) (string, error) {
	me, err := o.Me(ctx)
	if err != nil {
		return "", err
	}
	at, err := o.repo(forge.Repository{Path: me.Login + "/" + name})
	if err != nil {
		return "", err
	}
	var got repo
	if err := o.f.call(ctx, http.MethodGet, at, nil, nil, &got); err == nil {
		return got.FullName, forge.ErrTaken
	} else if !errors.Is(err, forge.ErrNotFound) {
		return "", err
	}
	err = o.f.call(ctx, http.MethodPost, o.f.p.root+"/user/repos", nil, map[string]any{"name": name, "private": !public}, &got)
	if err == nil && got.FullName == "" {
		err = errors.New("forgejo: it named no repository")
	}
	if err == nil {
		_ = o.f.call(ctx, http.MethodPatch, at, nil, map[string]any{"has_actions": false}, nil) // it is made all the same
	}
	return got.FullName, err
}

func (o *Owner) page(ctx context.Context, at string, q url.Values, c forge.Cursor) (got []issue, last int64, more bool, err error) {
	q.Set("state", "all")
	q.Set("type", "issues")
	q.Set("sort", "leastupdate")
	if c.Since > 0 {
		q.Set("since", stamp(c.Since))
	}
	page := max(c.Page, 1)
	got, total, err := onePage[issue](ctx, o.f, at, q, page)
	var times []time.Time
	for _, x := range got {
		times = append(times, x.Updated)
	}
	// a page can have less than was asked for: only an empty one, or the
	// forge's count when it is all on the first page, says that it is the last
	more = len(got) > 0 && (total < 0 || page > 1 || total > len(got))
	return got, forge.Last(times), more, err
}

// Changed is a page of the ids of the repositories with an issue that changed.
func (o *Owner) Changed(ctx context.Context, c forge.Cursor) (ids []string, next forge.Cursor, more bool, err error) {
	got, last, more, err := o.page(ctx, o.f.p.root+"/repos/issues/search", url.Values{"owner": {o.name}}, c)
	if err != nil {
		return nil, c, false, err
	}
	for _, x := range got {
		if x.Repository.ID == 0 {
			return nil, c, false, fmt.Errorf("forgejo: the list of %s does not say whose its issues are: %w", o.name, forge.ErrNotFound)
		}
		ids = append(ids, strconv.FormatInt(x.Repository.ID, 10))
	}
	return ids, c.After(last, more), more, nil
}

// Issues is a page of a repository's issues.
func (o *Owner) Issues(ctx context.Context, r forge.Repository, c forge.Cursor) (out []forge.Listed, next forge.Cursor, more bool, err error) {
	at, err := o.repo(r)
	if err != nil {
		return nil, c, false, err
	}
	got, last, more, err := o.page(ctx, at+"/issues", url.Values{}, c)
	if err != nil {
		return nil, c, false, err
	}
	for _, x := range got {
		if x.PullRequest != nil {
			continue
		}
		is := x.issue()
		if err := forge.Belongs(r, is, x.Updated); err != nil {
			return nil, c, false, err
		}
		if x.Closed != nil && is.Status == "closed" {
			is.Changed = map[string]int64{"status": x.Closed.Unix()}
		}
		out = append(out, forge.Listed{Issue: is, Comments: x.Comments})
	}
	return out, c.After(last, more), more, nil
}

// Comments are an issue's. The forge gives them all at once.
func (o *Owner) Comments(ctx context.Context, r forge.Repository, number string) ([]forge.Comment, error) {
	at, err := o.repo(r)
	if err != nil {
		return nil, err
	}
	var got []event
	if err := o.f.call(ctx, http.MethodGet, at+"/issues/"+url.PathEscape(number)+"/comments", nil, nil, &got); err != nil {
		return nil, err
	}
	var out []forge.Comment
	for _, c := range got[:min(len(got), forge.MostComments)] {
		out = append(out, c.comment())
	}
	return out, nil
}

type thread struct {
	ID         int64     `json:"id"`
	Updated    time.Time `json:"updated_at"`
	Repository repo      `json:"repository"`
	Subject    struct {
		Type  string `json:"type"`
		Title string `json:"title"`
		URL   string `json:"html_url"`
	} `json:"subject"`
}

// Notices are the unread notifications of the token's account. The forge does
// not say why each is there, nor who did it.
func (o *Owner) Notices(ctx context.Context, _ string) (forge.Notices, error) {
	out := forge.Notices{Wait: time.Minute}
	seen := map[int64]bool{}
	read := 0
	for page := 1; ; page++ {
		got, total, err := onePage[thread](ctx, o.f, o.f.p.root+"/notifications", nil, page)
		if err != nil {
			if errors.Is(err, forge.ErrRefused) || errors.Is(err, errScope) || errors.Is(err, forge.ErrNotFound) && !errors.Is(err, forge.ErrMoved) {
				err = fmt.Errorf("%w (%w)", forge.ErrNoList, err)
			}
			return forge.Notices{}, err
		}
		if got == nil {
			return forge.Notices{}, errors.New("forgejo: GET /notifications: the answer is no list")
		}
		for _, t := range got {
			n, _ := strconv.Atoi(t.Subject.URL[strings.LastIndex(t.Subject.URL, "/")+1:])
			if seen[t.ID] || n <= 0 || t.Subject.Type != "Issue" && t.Subject.Type != "Pull" {
				continue
			}
			seen[t.ID] = true
			out.Items = append(out.Items, forge.Notice{ID: strconv.FormatInt(t.ID, 10), Path: t.Repository.FullName, Pull: t.Subject.Type == "Pull", Number: n,
				Title: cmp.Or(t.Subject.Title, t.Repository.FullName), What: "something new", Updated: t.Updated})
		}
		if read += len(got); len(got) == 0 || total >= 0 && read >= total {
			return out, nil
		}
		if page == forge.MaxNotices {
			out.Cut = true
			return out, nil
		}
	}
}

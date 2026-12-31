package github

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/guilbep/git-board/forge"
)

// Owner is an organization or an account on GitHub: what it has, to read.
type Owner struct {
	f      *Forge
	login  string
	byName bool // this GitHub has no address by id (groupissues.go)
}

// NewOwner is the organization or the account o.Project names. It asks
// nothing of GitHub but which token works, when there is more than one.
func NewOwner(ctx context.Context, o Options) (*Owner, error) {
	if o.Project == "" || strings.Contains(o.Project, "/") {
		return nil, fmt.Errorf("github: %q is no organization's name", o.Project)
	}
	f, err := open(ctx, o)
	if err != nil {
		return nil, err
	}
	f.s.project, f.s.tagged = o.Project, &quiet
	return &Owner{f: f, login: o.Project}, nil
}

// Me is the account of the token.
func (o *Owner) Me(ctx context.Context) (forge.Account, error) { return o.f.Me(ctx) }

// Token is what git may ask this host with.
func (o *Owner) Token() string { return o.f.token }

// Repositories are all that the token can see of the organization; or of
// the account, when it is the token's own. Another person's account is
// forge.ErrNotFound. A listing that fails on the way answers none.
func (o *Owner) Repositories(ctx context.Context) ([]forge.Repository, error) {
	out, err := o.list(ctx, "/orgs/"+url.PathEscape(o.login)+"/repos?type=all")
	if !errors.Is(err, forge.ErrNotFound) || errors.Is(err, forge.ErrMoved) {
		return out, err
	}
	me, merr := o.Me(ctx)
	if merr != nil {
		return nil, merr
	}
	if !strings.EqualFold(me.Login, o.login) {
		return nil, err
	}
	return o.list(ctx, "/user/repos?affiliation=owner")
}

func (o *Owner) list(ctx context.Context, at string) ([]forge.Repository, error) {
	var out []forge.Repository
	seen := map[int64]bool{} // a page read after a change can repeat the last one's
	for page := 1; ; page++ {
		var got []struct {
			ID       int64    `json:"id"`
			FullName string   `json:"full_name"`
			Branch   string   `json:"default_branch"`
			Pushed   string   `json:"pushed_at"`
			Archived bool     `json:"archived"`
			Fork     bool     `json:"fork"`
			Issues   *bool    `json:"has_issues"`
			About    string   `json:"description"`
			Language string   `json:"language"`
			Topics   []string `json:"topics"`
			Size     int64    `json:"size"` // in KB
		}
		h, err := o.f.ask(ctx, http.MethodGet, fmt.Sprintf("%s%s&sort=full_name&direction=asc&per_page=%d&page=%d", o.f.s.api, at, perPage, page), nil, &got)
		if err != nil {
			return nil, err
		}
		for _, r := range got {
			if !seen[r.ID] {
				seen[r.ID] = true
				out = append(out, forge.Repository{ID: strconv.FormatInt(r.ID, 10), Path: r.FullName, Branch: r.Branch, Pushed: r.Pushed, Archived: r.Archived, Fork: r.Fork, NoIssues: r.Issues != nil && !*r.Issues,
					About: r.About, Topics: r.Topics, Language: r.Language, Size: r.Size * 1024})
			}
		}
		if page == forge.MaxPages {
			return nil, fmt.Errorf("github: %s has more than %d repositories: too many to list", o.login, page*perPage)
		}
		// Link says whether more come: a page can be short of what the
		// token can't see
		if len(got) == 0 || !strings.Contains(h.Get("Link"), `rel="next"`) {
			return out, nil
		}
	}
}

// File is a file at the root of a repository's default branch;
// forge.ErrNotFound for none.
func (o *Owner) File(ctx context.Context, r forge.Repository, name string) ([]byte, error) {
	var got struct {
		Encoding string `json:"encoding"`
		Content  string `json:"content"`
	}
	owner, repo, _ := strings.Cut(r.Path, "/")
	at := o.f.s.api + "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) + "/contents/" + url.PathEscape(name)
	if err := o.f.call(ctx, http.MethodGet, at, nil, &got); err != nil {
		return nil, err
	}
	if got.Encoding != "base64" {
		return nil, fmt.Errorf("github: %s in %s: no plain file", name, r.Path)
	}
	return base64.StdEncoding.DecodeString(strings.ReplaceAll(got.Content, "\n", ""))
}

// Fork copies the repository at path to the token's own account. GitHub
// answers the one that is there, when it was forked before.
func (o *Owner) Fork(ctx context.Context, path string) (string, error) {
	var got struct {
		FullName string `json:"full_name"`
	}
	owner, name, _ := strings.Cut(path, "/")
	err := o.f.call(ctx, http.MethodPost, o.f.s.api+"/repos/"+url.PathEscape(owner)+"/"+url.PathEscape(name)+"/forks", struct{}{}, &got)
	if err == nil && got.FullName == "" {
		err = errors.New("github: it named no fork")
	}
	return got.FullName, err
}

// Create makes an empty repository in the token's own account, private unless
// public, whose workflows are off: the branches that go there would run them
// a second time. With forge.ErrTaken, it answers the one that has the name.
func (o *Owner) Create(ctx context.Context, name string, public bool) (string, error) {
	me, err := o.Me(ctx)
	if err != nil {
		return "", err
	}
	var got struct {
		FullName string `json:"full_name"`
	}
	at := o.f.s.api + "/repos/" + url.PathEscape(me.Login) + "/" + url.PathEscape(name)
	if err := o.f.call(ctx, http.MethodGet, at, nil, &got); err == nil {
		return got.FullName, forge.ErrTaken
	} else if !errors.Is(err, forge.ErrNotFound) {
		return "", err
	}
	err = o.f.call(ctx, http.MethodPost, o.f.s.api+"/user/repos", map[string]any{"name": name, "private": !public}, &got)
	if err == nil && got.FullName == "" {
		err = errors.New("github: it named no repository")
	}
	if err == nil {
		_ = o.f.call(ctx, http.MethodPut, at+"/actions/permissions", map[string]any{"enabled": false}, nil) // it is made all the same
	}
	return got.FullName, err
}

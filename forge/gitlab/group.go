package gitlab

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

// Group is a group with its subgroups, or an account, on a GitLab: what it
// has, to read.
type Group struct {
	f    *Forge
	path string
}

// NewGroup is the group at path on the GitLab at baseURL. It asks nothing
// of GitLab.
func NewGroup(ctx context.Context, baseURL, path, login string) (*Group, error) {
	f, err := New(ctx, baseURL, path, login)
	if err != nil {
		return nil, err
	}
	return &Group{f: f, path: f.p.path}, nil
}

// Me is the account of the token.
func (g *Group) Me(ctx context.Context) (forge.Account, error) { return g.f.Me(ctx) }

// Token is what git may ask this host with.
func (g *Group) Token() string { return g.f.token }

type groupProject struct {
	ID       int64    `json:"id"`
	Path     string   `json:"path_with_namespace"`
	Branch   string   `json:"default_branch"`
	Active   string   `json:"last_activity_at"`
	Archived bool     `json:"archived"`
	Issues   *bool    `json:"issues_enabled"`
	About    string   `json:"description"`
	Topics   []string `json:"topics"`
	Access   string   `json:"issues_access_level"`
	Stats    struct {
		Size int64 `json:"repository_size"`
	} `json:"statistics"` // for who can report in it
	Fork *struct {
		ID int64 `json:"id"`
	} `json:"forked_from_project"`
}

func (p groupProject) key() int64 { return p.ID }

// Repositories are all that the token can see of the group and its
// subgroups, less those that others share with it; or of the account, when
// it is the token's own. A listing that fails on the way answers none.
func (g *Group) Repositories(ctx context.Context) ([]forge.Repository, error) {
	out, err := g.list(ctx, "/groups/"+url.PathEscape(g.path)+"/projects", url.Values{"include_subgroups": {"true"}, "with_shared": {"false"}})
	if !errors.Is(err, forge.ErrNotFound) || errors.Is(err, forge.ErrMoved) {
		return out, err
	}
	me, merr := g.Me(ctx)
	if merr != nil {
		return nil, merr
	}
	if !strings.EqualFold(me.Login, g.path) {
		return nil, err
	}
	return g.list(ctx, "/users/"+url.PathEscape(me.ID)+"/projects", nil)
}

func (g *Group) list(ctx context.Context, at string, q url.Values) ([]forge.Repository, error) {
	if q == nil {
		q = url.Values{}
	}
	q.Set("order_by", "id")
	q.Set("sort", "asc")
	q.Set("statistics", "true")
	var out []forge.Repository
	err := eachUpTo(ctx, g.f, forge.MaxPages, g.f.p.root+at, q, func(p groupProject) (bool, error) {
		out = append(out, forge.Repository{ID: strconv.FormatInt(p.ID, 10), Path: p.Path, Branch: p.Branch, Pushed: p.Active, Archived: p.Archived, Fork: p.Fork != nil,
			NoIssues: p.Issues != nil && !*p.Issues || p.Access == "disabled", About: p.About, Topics: p.Topics, Size: p.Stats.Size})
		return true, nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// File is a file at the root of a project's default branch;
// forge.ErrNotFound for none.
func (g *Group) File(ctx context.Context, r forge.Repository, name string) ([]byte, error) {
	var got struct {
		Encoding string `json:"encoding"`
		Content  string `json:"content"`
	}
	at := g.f.p.root + "/projects/" + url.PathEscape(r.ID) + "/repository/files/" + url.PathEscape(name)
	if _, err := g.f.call(ctx, http.MethodGet, at, url.Values{"ref": {"HEAD"}}, nil, &got); err != nil {
		return nil, err
	}
	if got.Encoding != "base64" {
		return nil, fmt.Errorf("gitlab: %s in %s: no plain file", name, r.Path)
	}
	return base64.StdEncoding.DecodeString(got.Content)
}

// Fork copies the project at path to the token's own account. GitLab
// refuses a second one.
func (g *Group) Fork(ctx context.Context, path string) (string, error) {
	var got groupProject
	_, err := g.f.call(ctx, http.MethodPost, g.f.p.root+"/projects/"+url.PathEscape(path)+"/fork", nil, struct{}{}, &got)
	if err == nil && got.Path == "" {
		err = errors.New("gitlab: it named no fork")
	}
	return got.Path, err
}

// Create makes an empty project in the token's own namespace, private unless
// public, without pipelines: the branches that go there would run them a
// second time. With forge.ErrTaken, it answers the one that has the name.
func (g *Group) Create(ctx context.Context, name string, public bool) (string, error) {
	me, err := g.Me(ctx)
	if err != nil {
		return "", err
	}
	var got groupProject
	if _, err := g.f.call(ctx, http.MethodGet, g.f.p.root+"/projects/"+url.PathEscape(me.Login+"/"+name), nil, nil, &got); err == nil {
		return got.Path, forge.ErrTaken
	} else if !errors.Is(err, forge.ErrNotFound) {
		return "", err
	}
	who := forge.Private
	if public {
		who = forge.Public
	}
	_, err = g.f.call(ctx, http.MethodPost, g.f.p.root+"/projects", nil, map[string]any{"name": name, "path": name, "visibility": who, "builds_access_level": "disabled"}, &got)
	if err == nil && got.Path == "" {
		err = errors.New("gitlab: it named no project")
	}
	return got.Path, err
}

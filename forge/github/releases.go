package github

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/guilbep/git-board/forge"
)

// A GitHub project's releases: the release mapper publishes ours there.

var _ forge.Releaser = (*Forge)(nil)

type ghRelease struct {
	ID         int64  `json:"id"`
	Tag        string `json:"tag_name"`
	Name       string `json:"name"`
	Body       string `json:"body"`
	Prerelease bool   `json:"prerelease"`
	HTMLURL    string `json:"html_url"`
	UploadURL  string `json:"upload_url"`
	Draft      bool   `json:"draft"`
	Author     struct {
		Login string `json:"login"`
	} `json:"author"`
	Created   time.Time  `json:"created_at"`
	Published *time.Time `json:"published_at"` // null for a draft
	Assets    []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
		API  string `json:"url"`
		Size int64  `json:"size"`
	} `json:"assets"`
}

func (g ghRelease) release() forge.Release {
	r := forge.Release{ID: id(g.ID), Tag: g.Tag, Name: g.Name, Body: lf(g.Body), Prerelease: g.Prerelease, URL: g.HTMLURL,
		Author: g.Author.Login, Date: g.Created, Draft: g.Draft}
	if g.Published != nil {
		r.Date = *g.Published
	}
	for _, a := range g.Assets {
		r.Assets = append(r.Assets, a.Name)
		r.Files = append(r.Files, forge.ReleaseFile{Name: a.Name, URL: a.URL, Size: a.Size, API: a.API})
	}
	return r
}

// Releases lists the repository's releases, newest first.
func (f *Forge) Releases(ctx context.Context) ([]forge.Release, error) {
	all, err := pages(ctx, f, f.s.repo+"/releases", func(r ghRelease) int64 { return r.ID })
	out := make([]forge.Release, len(all))
	for i, r := range all {
		out[i] = r.release()
	}
	return out, err
}

// CreateRelease makes the release of r.Tag, which the repository has.
func (f *Forge) CreateRelease(ctx context.Context, r forge.Release) (forge.Release, error) {
	var g ghRelease
	in := map[string]any{"tag_name": r.Tag, "name": r.Name, "body": r.Body, "prerelease": r.Prerelease}
	if err := f.call(ctx, http.MethodPost, f.s.repo+"/releases", in, &g); err != nil {
		return forge.Release{}, err
	}
	return g.release(), nil
}

// EditRelease sets a release's name, body and prerelease.
func (f *Forge) EditRelease(ctx context.Context, rid string, r forge.Release) error {
	in := map[string]any{"name": r.Name, "body": r.Body, "prerelease": r.Prerelease}
	return f.call(ctx, http.MethodPatch, f.s.repo+"/releases/"+url.PathEscape(rid), in, nil)
}

// Attach uploads a file to a release, through the upload URL GitHub
// gives for it: on uploads.<host>, or the API's own host.
func (f *Forge) Attach(ctx context.Context, rid, name string, data []byte) error {
	var g ghRelease
	if err := f.call(ctx, http.MethodGet, f.s.repo+"/releases/"+url.PathEscape(rid), nil, &g); err != nil {
		return err
	}
	at, _, _ := strings.Cut(g.UploadURL, "{")
	api, _ := url.Parse(f.s.api)
	if err := checkURL(at, "uploads."+f.s.host, api.Host); err != nil {
		return err
	}
	if err := f.s.pace(ctx, f.Key()); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, at+"?name="+url.QueryEscape(name), bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+f.token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "git-board")
	req.Header.Set("Content-Type", "application/octet-stream")
	resp, err := f.s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 300 {
		var e struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(body, &e)
		return statusError(http.MethodPost, at, resp.StatusCode, fmt.Sprintf("%s: %s", name, e.Message), false)
	}
	return nil
}

var _ forge.Downloader = (*Forge)(nil)

// Download reads a release's file through the API's address for it, with
// the token: a private repository's files too. GitHub answers with a
// redirect to its storage, which Go follows without the token.
func (f *Forge) Download(ctx context.Context, file forge.ReleaseFile) ([]byte, error) {
	api, _ := url.Parse(f.s.api)
	if err := checkURL(file.API, api.Host); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, file.API, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+f.token)
	req.Header.Set("Accept", "application/octet-stream")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "git-board")
	resp, err := f.s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("github: GET %s: %s", file.Name, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, forge.MaxDownload+1))
	if err == nil && len(data) > forge.MaxDownload {
		err = fmt.Errorf("github: %s is over 2 GB", file.Name)
	}
	return data, err
}

package forgejo

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/guilbep/git-board/forge"
)

var (
	_ forge.Releaser   = (*Forge)(nil)
	_ forge.Downloader = (*Forge)(nil)
)

type release struct {
	ID         int64     `json:"id"`
	Tag        string    `json:"tag_name"`
	Name       string    `json:"name"`
	Body       string    `json:"body"`
	Prerelease bool      `json:"prerelease"`
	Draft      bool      `json:"draft"`
	URL        string    `json:"html_url"`
	Author     user      `json:"author"`
	Published  time.Time `json:"published_at"`
	Assets     []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
		Size int64  `json:"size"`
	} `json:"assets"`
}

func (r release) key() int64 { return r.ID }

func (r release) release() forge.Release {
	out := forge.Release{ID: strconv.FormatInt(r.ID, 10), Tag: r.Tag, Name: r.Name, Body: text(r.Body), Prerelease: r.Prerelease, Draft: r.Draft,
		URL: r.URL, Author: r.Author.Login, Date: r.Published}
	for _, a := range r.Assets {
		out.Assets = append(out.Assets, a.Name)
		out.Files = append(out.Files, forge.ReleaseFile{Name: a.Name, URL: a.URL, API: a.URL, Size: a.Size})
	}
	return out
}

// Releases lists the repository's releases, newest first.
func (f *Forge) Releases(ctx context.Context) ([]forge.Release, error) {
	rs, err := pages[release](ctx, f, f.p.api+"/releases", nil, 0)
	var out []forge.Release
	for _, r := range rs {
		out = append(out, r.release())
	}
	return out, err
}

func releaseIn(r forge.Release) map[string]any {
	return map[string]any{"name": r.Name, "body": r.Body, "prerelease": r.Prerelease}
}

// CreateRelease makes the release of r.Tag, a tag that the forge has.
func (f *Forge) CreateRelease(ctx context.Context, r forge.Release) (forge.Release, error) {
	in := releaseIn(r)
	in["tag_name"] = r.Tag
	var got release
	err := f.call(ctx, http.MethodPost, f.p.api+"/releases", nil, in, &got)
	return got.release(), err
}

// EditRelease sets the name, the notes and the prerelease of the release id.
func (f *Forge) EditRelease(ctx context.Context, id string, r forge.Release) error {
	return f.call(ctx, http.MethodPatch, f.p.api+"/releases/"+url.PathEscape(id), nil, releaseIn(r), nil)
}

// Attach uploads a file to the release id, as name.
func (f *Forge) Attach(ctx context.Context, id, name string, data []byte) error {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("attachment", name)
	if err == nil {
		_, err = part.Write(data)
	}
	if err = errors.Join(err, form.Close()); err != nil {
		return err
	}
	if err := f.turn(ctx); err != nil {
		return err
	}
	at := f.p.api + "/releases/" + url.PathEscape(id) + "/assets?" + url.Values{"name": {name}}.Encode()
	code, _, answer, err := f.send(ctx, http.MethodPost, at, form.FormDataContentType(), body.Bytes())
	switch {
	case err != nil:
		return fmt.Errorf("forgejo: attaching %s: %w", name, err)
	case code/100 != 2:
		return refusal("attaching "+name, code, answer)
	}
	var a struct {
		Name string `json:"name"`
	}
	if json.Unmarshal(answer, &a) != nil || a.Name == "" {
		return fmt.Errorf("forgejo: attaching %s: the forge named no file", name)
	}
	return nil
}

// Download is a release's file, from this forge alone: the token goes along.
func (f *Forge) Download(ctx context.Context, file forge.ReleaseFile) ([]byte, error) {
	u, err := url.Parse(file.API)
	if err != nil || u.Host != f.p.host || u.Scheme != f.p.scheme || !strings.HasPrefix(u.Path, "/") {
		return nil, fmt.Errorf("forgejo: %s is not on %s", file.Name, f.p.host)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "token "+f.token)
	client := *f.p.http
	client.Timeout = 0 // a large file takes what it takes: ctx ends it
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("forgejo: %s: %w", file.Name, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, refusal(file.Name, resp.StatusCode, nil)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, forge.MaxDownload+1))
	if err == nil && len(data) > forge.MaxDownload {
		err = fmt.Errorf("forgejo: %s is over 2 GB", file.Name)
	}
	return data, err
}

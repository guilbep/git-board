package github

import (
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/fake"
)

func (h *hub) releaseJSON(r forge.Release) map[string]any {
	n, _ := strconv.ParseInt(r.ID, 10, 64)
	var assets []map[string]any
	for i, a := range r.Files {
		assets = append(assets, map[string]any{"name": a.Name, "browser_download_url": a.URL, "size": a.Size,
			"url": h.url + "/repos/o/r/releases/assets/" + r.ID + "-" + strconv.Itoa(i)})
	}
	var published any // null for a draft, as GitHub has it
	if !r.Draft {
		published = r.Date
	}
	return map[string]any{"id": n, "tag_name": r.Tag, "name": r.Name, "body": r.Body, "prerelease": r.Prerelease,
		"html_url": r.URL, "upload_url": h.url + "/upload/" + r.ID + "{?name,label}", "assets": assets,
		"draft": r.Draft, "author": map[string]string{"login": r.Author}, "created_at": r.Date.Add(-time.Hour), "published_at": published}
}

func (h *hub) releases(w http.ResponseWriter, r *http.Request, ff forge.Forge) {
	rs, _ := ff.(forge.Releaser).Releases(r.Context())
	var out []map[string]any
	if r.URL.Query().Get("page") == "1" {
		for _, x := range rs {
			out = append(out, h.releaseJSON(x))
		}
	}
	write(w, http.StatusOK, out)
}

func (h *hub) release(w http.ResponseWriter, r *http.Request, ff forge.Forge) {
	rs, _ := ff.(forge.Releaser).Releases(r.Context())
	i := slices.IndexFunc(rs, func(x forge.Release) bool { return x.ID == r.PathValue("id") })
	if i < 0 {
		fail(w, forge.ErrNotFound)
		return
	}
	write(w, http.StatusOK, h.releaseJSON(rs[i]))
}

type releaseIn struct {
	Tag        string `json:"tag_name"`
	Name       string `json:"name"`
	Body       string `json:"body"`
	Prerelease bool   `json:"prerelease"`
}

func (h *hub) createRelease(w http.ResponseWriter, r *http.Request, ff forge.Forge) {
	var in releaseIn
	if !read(w, r, &in) {
		return
	}
	got, err := ff.(forge.Releaser).CreateRelease(r.Context(), forge.Release{Tag: in.Tag, Name: in.Name, Body: in.Body, Prerelease: in.Prerelease})
	if err != nil {
		write(w, http.StatusUnprocessableEntity, map[string]string{"message": "Validation Failed"})
		return
	}
	write(w, http.StatusCreated, h.releaseJSON(got))
}

func (h *hub) editRelease(w http.ResponseWriter, r *http.Request, ff forge.Forge) {
	var in releaseIn
	if !read(w, r, &in) {
		return
	}
	if err := ff.(forge.Releaser).EditRelease(r.Context(), r.PathValue("id"), forge.Release{Name: in.Name, Body: in.Body, Prerelease: in.Prerelease}); err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusOK, map[string]any{})
}

func (h *hub) attach(w http.ResponseWriter, r *http.Request, ff forge.Forge) {
	data, _ := io.ReadAll(r.Body)
	if r.Header.Get("Content-Type") != "application/octet-stream" {
		write(w, http.StatusBadRequest, map[string]string{"message": "no content type"})
		return
	}
	if err := ff.(forge.Releaser).Attach(r.Context(), r.PathValue("id"), r.URL.Query().Get("name"), data); err != nil {
		write(w, http.StatusUnprocessableEntity, map[string]string{"message": "Validation Failed"})
		return
	}
	write(w, http.StatusCreated, map[string]any{})
}

// A release is made, listed, edited and given files through GitHub's
// API; a second of one tag is refused.
func TestReleases(t *testing.T) {
	t.Parallel()
	f := fake.New("example.com/p")
	h := newHub(t, f)
	a := h.adapter(t)
	ctx := t.Context()
	made, err := a.CreateRelease(ctx, forge.Release{Tag: "v1.0.0-rc.1", Name: "v1.0.0-rc.1", Body: "notes", Prerelease: true})
	if err != nil || made.ID == "" || made.Tag != "v1.0.0-rc.1" || !made.Prerelease {
		t.Fatalf("CreateRelease = %+v, %v", made, err)
	}
	if _, err := a.CreateRelease(ctx, forge.Release{Tag: "v1.0.0-rc.1"}); err == nil {
		t.Error("a second release of one tag was made")
	}
	if err := a.EditRelease(ctx, made.ID, forge.Release{Name: "v1.0.0-rc.1", Body: "yanked: broken\n\nnotes"}); err != nil {
		t.Fatal(err)
	}
	if err := a.Attach(ctx, made.ID, "app_linux_amd64.tar.gz", []byte("bytes")); err != nil {
		t.Fatal(err)
	}
	rs, err := a.Releases(ctx)
	if err != nil || len(rs) != 1 {
		t.Fatalf("Releases = %+v, %v", rs, err)
	}
	if r := rs[0]; r.Body != "yanked: broken\n\nnotes" || r.Prerelease || !slices.Equal(r.Assets, []string{"app_linux_amd64.tar.gz"}) {
		t.Errorf("release = %+v", r)
	}
	if b, ok := f.File("v1.0.0-rc.1", "app_linux_amd64.tar.gz"); !ok || string(b) != "bytes" {
		t.Errorf("file = %q, %v", b, ok)
	}
	if err := a.EditRelease(ctx, "999", forge.Release{}); err == nil {
		t.Error("an edit of no release landed")
	}
}

// A release made on GitHub's page is read with its author, its date and
// its files' addresses; a draft says so, dated when it was made.
func TestReleaseMadeOnTheForge(t *testing.T) {
	t.Parallel()
	f := fake.New("example.com/p")
	a := newHub(t, f).adapter(t)
	ctx := t.Context()
	when := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	made, err := f.CreateRelease(ctx, forge.Release{Tag: "v0.13.0", Name: "v0.13.0", Body: "notes", Author: "guilbep", Date: when})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Attach(ctx, made.ID, "app_linux_amd64.tar.gz", []byte("bytes")); err != nil {
		t.Fatal(err)
	}
	if _, err := f.CreateRelease(ctx, forge.Release{Tag: "v0.14.0", Draft: true, Date: when}); err != nil {
		t.Fatal(err)
	}
	rs, err := a.Releases(ctx)
	if err != nil || len(rs) != 2 {
		t.Fatalf("Releases = %+v, %v", rs, err)
	}
	if d := rs[0]; !d.Draft || !d.Date.Equal(when.Add(-time.Hour)) {
		t.Errorf("draft = %+v", d)
	}
	r := rs[1]
	if len(r.Files) == 1 && !strings.Contains(r.Files[0].API, "/releases/assets/") {
		t.Errorf("file's API address %q", r.Files[0].API)
	}
	for i := range r.Files {
		r.Files[i].API = ""
	}
	want := []forge.ReleaseFile{{Name: "app_linux_amd64.tar.gz", URL: made.URL + "/download/app_linux_amd64.tar.gz", Size: 5}}
	if r.Author != "guilbep" || !r.Date.Equal(when) || r.Draft || !slices.Equal(r.Files, want) {
		t.Errorf("release = %+v", r)
	}
}

// asset serves a release's file as GitHub's API does, asked for as
// application/octet-stream.
func (h *hub) asset(w http.ResponseWriter, r *http.Request, ff forge.Forge) {
	rid, i, _ := strings.Cut(r.PathValue("id"), "-")
	n, _ := strconv.Atoi(i)
	rs, _ := ff.(forge.Releaser).Releases(r.Context())
	for _, x := range rs {
		if x.ID == rid && n < len(x.Files) && r.Header.Get("Accept") == "application/octet-stream" {
			data, _ := ff.(forge.Downloader).Download(r.Context(), x.Files[n])
			_, _ = w.Write(data)
			return
		}
	}
	w.WriteHeader(http.StatusNotFound)
}

// A release's file downloads through the API with the token, a private
// repository's too; an address off the API's host is refused.
func TestDownload(t *testing.T) {
	t.Parallel()
	f := fake.New("example.com/p")
	a := newHub(t, f).adapter(t)
	made, err := f.CreateRelease(t.Context(), forge.Release{Tag: "v1.0.0"})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Attach(t.Context(), made.ID, "a.tar.gz", []byte("archive")); err != nil {
		t.Fatal(err)
	}
	rs, err := a.Releases(t.Context())
	if err != nil || len(rs) != 1 || len(rs[0].Files) != 1 {
		t.Fatalf("Releases = %+v, %v", rs, err)
	}
	if data, err := a.Download(t.Context(), rs[0].Files[0]); err != nil || string(data) != "archive" {
		t.Errorf("Download = %q, %v", data, err)
	}
	if _, err := a.Download(t.Context(), forge.ReleaseFile{Name: "x", API: "https://elsewhere.example/x"}); err == nil {
		t.Error("a download off the API's host was taken")
	}
}

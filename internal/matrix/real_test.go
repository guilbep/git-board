package matrix

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guilbep/git-board/core/forge"
	"github.com/guilbep/git-board/core/forge/github"
	"github.com/guilbep/git-board/core/forge/gitlab"
)

// The real mode's settings, from the environment only: never a file, so
// no token is ever in a repository.
const (
	ghTokenEnv = "GB_MATRIX_GITHUB_TOKEN"
	glTokenEnv = "GB_MATRIX_GITLAB_TOKEN"
	ghOwnerEnv = "GB_MATRIX_GITHUB_OWNER"     // default: the token's account
	glNSEnv    = "GB_MATRIX_GITLAB_NAMESPACE" // default: the token's account
	glURLEnv   = "GB_MATRIX_GITLAB_URL"       // default: https://gitlab.epfl.ch
)

// realEnv makes gb-matrix-* projects on github.com and on a GitLab, and
// deletes them once the cell is done, unless -matrix.keep.
type realEnv struct {
	ghToken, glToken string
	ghLogin, ghOwner string
	glURL, glHost    string
	glNS             int // 0: the token's own namespace
	run              string
}

func newRealEnv(t *testing.T) *realEnv {
	e := &realEnv{ghToken: os.Getenv(ghTokenEnv), glToken: os.Getenv(glTokenEnv),
		glURL: strings.TrimRight(cmp.Or(os.Getenv(glURLEnv), "https://gitlab.epfl.ch"), "/"),
		run:   strconv.FormatInt(time.Now().Unix()%1_000_000, 36)}
	if e.ghToken == "" || e.glToken == "" {
		// never fall back to git's credential helper: that is someone's own account
		t.Fatalf("the real mode needs %s and %s set (docs/guide/visibility-matrix.md)", ghTokenEnv, glTokenEnv)
	}
	u, err := url.Parse(e.glURL)
	if err != nil || u.Host == "" {
		t.Fatalf("%s: %q isn't a URL", glURLEnv, e.glURL)
	}
	e.glHost = u.Host
	// the GitLab adapter reads its token from these, for this host alone
	t.Setenv("GITLAB_HOST", e.glHost)
	t.Setenv("GITLAB_TOKEN", e.glToken)
	ctx := t.Context()
	var me struct{ Login string }
	if err := e.gh(ctx, "GET", "/user", nil, &me); err != nil {
		t.Fatalf("GitHub's token: %v", scrub(err.Error()))
	}
	e.ghLogin, e.ghOwner = me.Login, cmp.Or(os.Getenv(ghOwnerEnv), me.Login)
	if ns := os.Getenv(glNSEnv); ns != "" {
		var n struct{ ID int }
		if err := e.gl(ctx, "GET", "/namespaces/"+url.PathEscape(ns), nil, &n); err != nil {
			t.Fatalf("GitLab namespace %s: %v", ns, scrub(err.Error()))
		}
		e.glNS = n.ID
	}
	t.Logf("run %s: GitHub as %s in %s, %s namespace %q", e.run, e.ghLogin, e.ghOwner, e.glHost, os.Getenv(glNSEnv))
	return e
}

func (e *realEnv) project(t *testing.T, c Cell, role string, k Kind) (forge.Forge, string) {
	ctx := t.Context()
	// the run's suffix: GitLab keeps a deleted project's path for days
	name := "gb-matrix-" + c.Name() + "-" + role + "-" + e.run
	var f forge.Forge
	var err error
	if k.GitHub() {
		path := e.ghOwner + "/" + name
		create := "/user/repos"
		if e.ghOwner != e.ghLogin {
			create = "/orgs/" + url.PathEscape(e.ghOwner) + "/repos"
		}
		body := map[string]any{"name": name, "private": k == GHPrivate, "has_issues": true,
			"description": "git-board's visibility matrix (#77), deleted after its run"}
		if err := e.gh(ctx, "POST", create, body, nil); err != nil {
			t.Fatalf("creating %s: %v", path, scrub(err.Error()))
		}
		t.Logf("created https://github.com/%s", path)
		e.teardown(t, path, func(ctx context.Context) error {
			return e.gh(ctx, "DELETE", "/repos/"+path, nil, nil)
		})
		token := func(_ context.Context, a forge.Account) (string, error) {
			if a.Login == "" || a.Login == e.ghLogin { // the bot's token for the bot only
				return e.ghToken, nil
			}
			return "", forge.ErrNoToken
		}
		x, err := github.New(ctx, github.Options{Project: path, Token: token})
		if err != nil {
			t.Fatal(scrub(err.Error()))
		}
		f = x
	} else {
		body := map[string]any{"name": name, "path": name, "visibility": string(k.Visibility()),
			"issues_enabled": true, "description": "git-board's visibility matrix (#77), deleted after its run"}
		if e.glNS != 0 {
			body["namespace_id"] = e.glNS
		}
		var p struct {
			ID   int
			Path string `json:"path_with_namespace"`
		}
		if err := e.gl(ctx, "POST", "/projects", body, &p); err != nil {
			if strings.Contains(err.Error(), "restricted") {
				return nil, fmt.Sprintf("%s refuses %s projects", e.glHost, k.Visibility())
			}
			t.Fatalf("creating %s on %s: %v", name, e.glHost, scrub(err.Error()))
		}
		t.Logf("created %s/%s", e.glURL, p.Path)
		e.teardown(t, p.Path, func(ctx context.Context) error {
			return e.gl(ctx, "DELETE", "/projects/"+strconv.Itoa(p.ID), nil, nil)
		})
		x, err := gitlab.New(ctx, e.glURL, p.Path, "")
		if err != nil {
			t.Fatal(scrub(err.Error()))
		}
		f = x
	}
	// the adapter must post as the GB_MATRIX_* token's owner, never as
	// an account git's credential helper holds
	var owner struct{ Login, Username string }
	if k.GitHub() {
		err = e.gh(ctx, "GET", "/user", nil, &owner)
	} else {
		err = e.gl(ctx, "GET", "/user", nil, &owner)
	}
	if err != nil {
		t.Fatalf("the token's owner: %v", scrub(err.Error()))
	}
	if me, err := f.Me(ctx); err != nil || me.Login != cmp.Or(owner.Login, owner.Username) {
		t.Fatalf("%s posts as %q (%v), not as the token's owner %q: stopped before any write", name, me.Login, err, cmp.Or(owner.Login, owner.Username))
	}
	if v, err := f.Visibility(ctx); err != nil {
		t.Fatalf("%s's visibility: %v", name, scrub(err.Error()))
	} else if v != k.Visibility() {
		return nil, fmt.Sprintf("asked for %s, the forge made it %s", k.Visibility(), v)
	}
	return f, ""
}

// teardown deletes the project once the cell is done, unless kept.
func (e *realEnv) teardown(t *testing.T, name string, del func(context.Context) error) {
	if *keep {
		return
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if err := del(ctx); err != nil {
			t.Errorf("teardown: %s not deleted, delete it by hand: %v", name, scrub(err.Error()))
		}
	})
}

func (e *realEnv) gh(ctx context.Context, method, path string, body, out any) error {
	return call(ctx, method, "https://api.github.com"+path, body, out, map[string]string{
		"Authorization": "Bearer " + e.ghToken, "Accept": "application/vnd.github+json", "X-GitHub-Api-Version": "2022-11-28"})
}

func (e *realEnv) gl(ctx context.Context, method, path string, body, out any) error {
	return call(ctx, method, e.glURL+"/api/v4"+path, body, out, map[string]string{"PRIVATE-TOKEN": e.glToken})
}

// call makes one API call; an error holds the status and the answer, never
// the request's headers.
func call(ctx context.Context, method, u string, body, out any, header map[string]string) error {
	var in io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		in = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, in)
	if err != nil {
		return err
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode >= 300 {
		return fmt.Errorf("%s %s: %s: %.300s", method, req.URL.Path, res.Status, b)
	}
	if out != nil {
		return json.Unmarshal(b, out)
	}
	return nil
}

package app

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/github"
	"github.com/guilbep/git-board/forge/gitlab"
)

// The matrix's real mode, make matrix-real: the same cells on github.com and on
// a GitLab, with accounts kept for it (CONTRIBUTING.md, Live tests). Each cell
// makes its projects, gb-matrix-*, and deletes them. Its settings come from the
// environment alone, so that no token is ever in a file.
const (
	matrixRealEnv    = "GB_MATRIX_REAL"         // 1 runs it
	matrixKeepEnv    = "GB_MATRIX_KEEP"         // 1 keeps the projects, to look at them
	matrixGHTokenEnv = "GB_MATRIX_GITHUB_TOKEN" // repo and delete_repo
	matrixGLTokenEnv = "GB_MATRIX_GITLAB_TOKEN" // api
	matrixGLURLEnv   = "GB_MATRIX_GITLAB_URL"   // default: https://gitlab.com
)

type matrixReal struct {
	github, gitlab  string // the APIs' roots
	glURL           string
	ghToken         string
	glToken         string
	ghLogin, glUser string // the tokens' owners
	run             string // in the names: GitLab keeps a deleted project's path for days
}

// TestMatrixReal runs the cells one after the other, one with
// -run TestMatrixReal/<cell>.
func TestMatrixReal(t *testing.T) {
	if os.Getenv(matrixRealEnv) != "1" {
		t.Skip("make matrix-real runs it, on real forges")
	}
	e := matrixReal{github: "https://api.github.com", glURL: strings.TrimRight(cmp.Or(os.Getenv(matrixGLURLEnv), "https://gitlab.com"), "/"),
		ghToken: os.Getenv(matrixGHTokenEnv), glToken: os.Getenv(matrixGLTokenEnv), run: strconv.FormatInt(time.Now().Unix(), 36)}
	e.gitlab = e.glURL + "/api/v4"
	if err := e.owners(t.Context()); err != nil {
		t.Fatal(err)
	}
	// the GitLab adapter reads its token from these, for this host alone
	u, err := url.Parse(e.glURL)
	if err != nil || u.Host == "" {
		t.Fatalf("%s: %q is no URL", matrixGLURLEnv, e.glURL)
	}
	t.Setenv("GITLAB_HOST", u.Host)
	t.Setenv("GITLAB_TOKEN", e.glToken)
	var rows []string
	t.Cleanup(func() { t.Log("\n" + matrixReport(rows)) })
	for _, c := range matrixCells() {
		t.Run(c.name(), func(t *testing.T) {
			row, fails := matrixRun(t, c, e.project)
			rows = append(rows, row)
			for _, f := range fails {
				t.Error(e.scrub(f))
			}
		})
	}
}

// owners reads whose the tokens are, before anything is made. It never falls
// back to git's credential helper: that is a person's own account.
func (e *matrixReal) owners(ctx context.Context) error {
	if e.ghToken == "" || e.glToken == "" {
		return fmt.Errorf("the real matrix needs %s and %s (CONTRIBUTING.md, Live tests)", matrixGHTokenEnv, matrixGLTokenEnv)
	}
	var gh struct{ Login string }
	if err := e.call(ctx, true, "GET", "/user", nil, &gh); err != nil {
		return fmt.Errorf("GitHub's token: %w", err)
	}
	var gl struct{ Username string }
	if err := e.call(ctx, false, "GET", "/user", nil, &gl); err != nil {
		return fmt.Errorf("GitLab's token: %w", err)
	}
	e.ghLogin, e.glUser = gh.Login, gl.Username
	return nil
}

// project makes the cell's project for role, to be deleted once it is done.
func (e *matrixReal) project(t *testing.T, c matrixCell, role string, k matrixKind) matrixSide {
	t.Helper()
	path, id, err := e.create(t.Context(), "gb-matrix-"+c.name()+"-"+role+"-"+e.run, k)
	if err != nil && strings.Contains(err.Error(), "restricted") {
		t.Skipf("%s refuses a project that is %s", e.glURL, k.visibility())
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("made %s, %s", path, k)
	if os.Getenv(matrixKeepEnv) != "1" {
		t.Cleanup(func() {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			if err := e.delete(ctx, k, path, id); err != nil {
				t.Errorf("%s is still there, delete it by hand: %v", path, err)
			}
		})
	}
	var f forge.Forge
	owner := e.glUser
	if k.onGitHub() {
		owner = e.ghLogin
		f, err = github.New(t.Context(), github.Options{Project: path, Login: owner, Token: func(_ context.Context, a forge.Account) (string, error) {
			if a.Login != "" && a.Login != e.ghLogin {
				return "", forge.ErrNoToken
			}
			return e.ghToken, nil
		}})
	} else {
		f, err = gitlab.New(t.Context(), e.glURL, path, "")
	}
	if err != nil {
		t.Fatal(e.scrub(err.Error()))
	}
	if me, err := f.Me(t.Context()); err != nil || me.Login != owner {
		t.Fatalf("%s posts as %q (%v), not as the token's owner %q: stopped before any write", path, me.Login, err, owner)
	}
	if v, err := f.Visibility(t.Context()); err != nil || v != k.visibility() {
		t.Fatalf("%s is %s (%v), asked for %s", path, v, err, k.visibility())
	}
	return matrixSide{Forge: f, open: func(ctx context.Context, title, comment string) error {
		is, err := f.CreateIssue(ctx, title, "Opened on the forge by its user.")
		if err != nil {
			return err
		}
		if err := f.SetTitle(ctx, is.Ref(), title+" "+matrixEdited); err != nil {
			return err
		}
		if _, err := f.CreateComment(ctx, is.Ref(), comment); err != nil {
			return err
		}
		return f.SetStatus(ctx, is.Ref(), "closed")
	}}
}

// create makes a project of the tokens' owner, and answers its path and, on
// GitLab, its id.
func (e *matrixReal) create(ctx context.Context, name string, k matrixKind) (path string, id int, err error) {
	const what = "git-board's visibility matrix, deleted after its run"
	if k.onGitHub() {
		return e.ghLogin + "/" + name, 0, e.call(ctx, true, "POST", "/user/repos",
			map[string]any{"name": name, "private": k == ghPrivate, "has_issues": true, "description": what}, nil)
	}
	var p struct {
		ID   int
		Path string `json:"path_with_namespace"`
	}
	err = e.call(ctx, false, "POST", "/projects", map[string]any{"name": name, "path": name, "visibility": string(k.visibility()),
		"issues_access_level": "enabled", "description": what}, &p)
	return p.Path, p.ID, err
}

func (e *matrixReal) delete(ctx context.Context, k matrixKind, path string, id int) error {
	if k.onGitHub() {
		return e.call(ctx, true, "DELETE", "/repos/"+path, nil, nil)
	}
	return e.call(ctx, false, "DELETE", "/projects/"+strconv.Itoa(id), nil, nil)
}

// call makes one API call. Its error has the status and the answer, and no
// token.
func (e *matrixReal) call(ctx context.Context, onGitHub bool, method, path string, body, out any) error {
	root, header, token := e.gitlab, "PRIVATE-TOKEN", e.glToken
	if onGitHub {
		root, header, token = e.github, "Authorization", "Bearer "+e.ghToken
	}
	var in io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		in = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, root+path, in)
	if err != nil {
		return err
	}
	req.Header.Set(header, token)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}
	if res.StatusCode >= 300 {
		return fmt.Errorf("%s %s: %s: %s", method, path, res.Status, e.scrub(string(b[:min(len(b), 300)])))
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(b, out)
}

// scrub hides the tokens, wherever they turn up.
func (e *matrixReal) scrub(s string) string {
	for name, v := range map[string]string{matrixGHTokenEnv: e.ghToken, matrixGLTokenEnv: e.glToken} {
		if v != "" {
			s = strings.ReplaceAll(s, v, "<"+name+">")
		}
	}
	return s
}

// What the real mode does beside the cells, on a server that stands for both:
// without a token it asks nothing, it makes a project as asked and deletes that
// one alone, and an error shows no token.
func TestMatrixRealCalls(t *testing.T) {
	t.Parallel()
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		asked = append(asked, r.Method+" "+r.URL.Path+" "+string(b))
		switch r.Method + " " + r.URL.Path {
		case "GET /gh/user":
			fmt.Fprint(w, `{"login":"bot"}`)
		case "GET /gl/user":
			fmt.Fprint(w, `{"username":"glbot"}`)
		case "POST /gl/projects":
			fmt.Fprint(w, `{"id":7,"path_with_namespace":"glbot/x"}`)
		case "POST /gh/user/repos":
			w.WriteHeader(http.StatusCreated)
		case "DELETE /gh/repos/bot/x", "DELETE /gl/projects/7":
			w.WriteHeader(http.StatusNoContent)
		default:
			http.Error(w, "refused for "+r.Header.Get("Authorization"), http.StatusForbidden)
		}
	}))
	t.Cleanup(srv.Close)
	e := matrixReal{github: srv.URL + "/gh", gitlab: srv.URL + "/gl", glURL: srv.URL}
	ctx := t.Context()
	if err := e.owners(ctx); err == nil || len(asked) != 0 {
		t.Fatalf("with no token: %v, asked %q", err, asked)
	}
	e.ghToken, e.glToken = "ghp_sentinel", "glpat-sentinel"
	if err := e.owners(ctx); err != nil || e.ghLogin != "bot" || e.glUser != "glbot" {
		t.Fatalf("the owners: %q %q, %v", e.ghLogin, e.glUser, err)
	}
	for _, k := range []matrixKind{ghPrivate, glInternal} {
		path, id, err := e.create(ctx, "x", k)
		if err != nil {
			t.Fatal(err)
		}
		if err := e.delete(ctx, k, path, id); err != nil {
			t.Error(err)
		}
	}
	all := strings.Join(asked, "\n")
	for _, want := range []string{`"private":true`, `"visibility":"internal"`} {
		if !strings.Contains(all, want) {
			t.Errorf("nothing asked with %s:\n%s", want, all)
		}
	}
	if err := e.call(ctx, true, "GET", "/other", nil, nil); err == nil || strings.Contains(err.Error(), "sentinel") {
		t.Errorf("a refusal: %v", err)
	}
}

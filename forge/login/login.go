// Package login logs people in at the forge, for a board on a server
// (docs/spec/forge.md, Three questions): OAuth's authorization code flow with
// PKCE, then who they are, and what the forge lets them see and do in one
// project, each asked with their own token. It keeps nothing.
package login

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// App is git-board as the forge knows it: an application that a person of the
// forge registered, for one project.
type App struct {
	Kind    string // github, gitlab or forgejo
	Host    string // github.com, gitlab.example.com
	Project string // its path
	ID      string
	Secret  string
	// Web is the forge's address, and API its REST API's: "" for the host's
	// own over https. A test has a fake there.
	Web, API string
}

// Token is a person's, for the App. It stays in memory.
type Token struct {
	Access, Refresh string
	Until           time.Time // zero: no end that the forge told
}

// Account is a person at the forge.
type Account struct {
	Server, ID, Login, Name, Avatar string
}

// Rights are what a person can do in the project, as the forge answers them.
type Rights struct {
	Issues bool // see its issues; without it, the project is not theirs to know of
	Code   bool // see its code
	Push   bool
	// Member: the project is theirs in some way, and not open to every account
	// of the forge. GitHub and Forgejo do not tell a public project's readers
	// from its members, so there it is who triages or pushes.
	Member bool
}

// ErrEnded: the forge does not take the token any more. The person logs in
// again.
var ErrEnded = errors.New("the login ended at the forge")

// Secret is a new random text, for a state, a verifier or a session.
func Secret() string {
	b := make([]byte, 32)
	rand.Read(b) // never fails, since Go 1.24
	return base64.RawURLEncoding.EncodeToString(b)
}

func (a App) web() string {
	if a.Web != "" {
		return strings.TrimSuffix(a.Web, "/")
	}
	return "https://" + a.Host
}

func (a App) api() string {
	switch {
	case a.API != "":
		return strings.TrimSuffix(a.API, "/")
	case a.Kind == "gitlab":
		return a.web() + "/api/v4"
	case a.Kind == "forgejo":
		return a.web() + "/api/v1"
	case a.Host == "github.com":
		return "https://api.github.com"
	}
	return a.web() + "/api/v3"
}

func (a App) path(what string) string {
	if a.Kind == "gitlab" {
		return a.web() + "/oauth/" + what
	}
	return a.web() + "/login/oauth/" + map[string]string{"authorize": "authorize", "token": "access_token"}[what]
}

// URL is where the person says yes, at the forge.
func (a App) URL(state, verifier, redirect string) string {
	sum := sha256.Sum256([]byte(verifier))
	q := url.Values{"client_id": {a.ID}, "redirect_uri": {redirect}, "response_type": {"code"}, "state": {state},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"}}
	switch a.Kind { // it can write nothing
	case "gitlab":
		q.Set("scope", "read_api")
	case "forgejo":
		q.Set("scope", "read:user read:repository read:issue")
	} // a GitHub App has the rights that it was made with, and asks for no scope
	return a.path("authorize") + "?" + q.Encode()
}

// Exchange is the token for the code that the forge sent back.
func (a App) Exchange(ctx context.Context, code, verifier, redirect string) (Token, error) {
	return a.token(ctx, url.Values{"grant_type": {"authorization_code"}, "code": {code}, "code_verifier": {verifier}, "redirect_uri": {redirect}})
}

// Refresh is a new token for one that ends; ErrEnded when it can't be.
func (a App) Refresh(ctx context.Context, t Token) (Token, error) {
	if t.Refresh == "" {
		return Token{}, ErrEnded
	}
	return a.token(ctx, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {t.Refresh}})
}

func (a App) token(ctx context.Context, form url.Values) (Token, error) {
	form.Set("client_id", a.ID)
	form.Set("client_secret", a.Secret)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.path("token"), strings.NewReader(form.Encode()))
	if err != nil {
		return Token{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	var r struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
		Expires int    `json:"expires_in"`
		Error   string `json:"error"`
	}
	status, err := do(req, &r)
	switch {
	case err != nil:
		return Token{}, err
	case r.Error == "invalid_grant" || r.Error == "bad_refresh_token" || r.Error == "bad_verification_code":
		return Token{}, ErrEnded
	case status != http.StatusOK || r.Access == "":
		return Token{}, fmt.Errorf("%s gave no token: %d %s", a.Host, status, r.Error)
	}
	t := Token{Access: r.Access, Refresh: r.Refresh}
	if r.Expires > 0 {
		t.Until = time.Now().Add(time.Duration(r.Expires) * time.Second)
	}
	return t, nil
}

// Who is the person of a token.
func (a App) Who(ctx context.Context, t Token) (Account, error) {
	var u struct {
		ID       int64  `json:"id"`
		Login    string `json:"login"`
		Username string `json:"username"`
		Name     string `json:"name"`
		Full     string `json:"full_name"` // Forgejo's
		Avatar   string `json:"avatar_url"`
	}
	status, err := a.get(ctx, t, "/user", &u)
	if err != nil {
		return Account{}, err
	}
	login := u.Login
	if a.Kind == "gitlab" {
		login = u.Username
	}
	if status != http.StatusOK || u.ID == 0 || login == "" {
		return Account{}, fmt.Errorf("%s did not say who this is: %d", a.Host, status)
	}
	return Account{Server: a.Host, ID: strconv.FormatInt(u.ID, 10), Login: login, Name: cmp.Or(u.Name, u.Full), Avatar: u.Avatar}, nil
}

// Rights asks the forge what the person can do in the project. None is no
// error: the project is not there for them. An error says that nobody knows.
func (a App) Rights(ctx context.Context, t Token) (Rights, error) {
	if a.Kind == "gitlab" {
		return a.gitlab(ctx, t)
	}
	var p struct {
		Private     bool                        `json:"private"`
		Permissions struct{ Triage, Push bool } `json:"permissions"`
	}
	ok, err := a.sees(ctx, t, "/repos/"+a.Project, &p)
	if err != nil || !ok {
		return Rights{}, err
	}
	member := p.Private || p.Permissions.Triage || p.Permissions.Push
	if a.Kind == "forgejo" { // a team can see the issues, and not the code
		r := Rights{Member: member}
		if r.Code, err = a.sees(ctx, t, "/repos/"+a.Project+"/branches?limit=1", nil); err != nil {
			return Rights{}, err
		}
		if r.Issues, err = a.sees(ctx, t, "/repos/"+a.Project+"/issues?limit=1", nil); err != nil {
			return Rights{}, err
		}
		r.Issues, r.Push = r.Issues || r.Code, r.Code && p.Permissions.Push
		return r, nil
	}
	return Rights{Issues: true, Code: true, Push: p.Permissions.Push, Member: member}, nil
}

// developer is the GitLab role that pushes.
const developer = 30

// gitlab asks for each thing itself: a project can hide its issues or its code
// from some, and has roles of its own making.
func (a App) gitlab(ctx context.Context, t Token) (Rights, error) {
	at := "/projects/" + url.PathEscape(a.Project)
	type access struct {
		Level int `json:"access_level"`
	}
	var p struct {
		Visibility  string `json:"visibility"`
		Permissions struct {
			Project *access `json:"project_access"`
			Group   *access `json:"group_access"`
		} `json:"permissions"`
	}
	ok, err := a.sees(ctx, t, at, &p)
	if err != nil || !ok {
		return Rights{}, err
	}
	r := Rights{Member: p.Visibility == "private"}
	if r.Issues, err = a.sees(ctx, t, at+"/issues?per_page=1", nil); err != nil {
		return Rights{}, err
	}
	if r.Code, err = a.sees(ctx, t, at+"/repository/branches?per_page=1", nil); err != nil {
		return Rights{}, err
	}
	// the board is in the repository: who reads that reads the board, also when
	// the project has no issues of GitLab's
	r.Issues = r.Issues || r.Code
	for _, x := range []*access{p.Permissions.Project, p.Permissions.Group} {
		r.Push = r.Push || r.Code && x != nil && x.Level >= developer
		r.Member = r.Member || x != nil && x.Level > 0
	}
	return r, nil
}

// sees says whether the forge shows a path to the person.
func (a App) sees(ctx context.Context, t Token, path string, into any) (bool, error) {
	status, err := a.get(ctx, t, path, into)
	switch {
	case err != nil:
		return false, err
	case status == http.StatusOK:
		return true, nil
	case status == http.StatusNotFound || status == http.StatusForbidden || status == http.StatusUnavailableForLegalReasons:
		return false, nil
	}
	return false, fmt.Errorf("%s answered %d", a.Host, status)
}

func (a App) get(ctx context.Context, t Token, path string, into any) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.api()+path, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+t.Access)
	req.Header.Set("Accept", "application/json")
	status, err := do(req, into)
	if err == nil && status == http.StatusUnauthorized {
		return 0, ErrEnded
	}
	return status, err
}

var client = &http.Client{Timeout: 15 * time.Second}

// errSlow is a forge that asks to wait: nobody knows then, and it is no "no".
var errSlow = errors.New("the forge asks to wait")

func do(req *http.Request, into any) (int, error) {
	res, err := client.Do(req)
	if err != nil {
		if u := (*url.Error)(nil); errors.As(err, &u) { // its text has the address, and the address may have a secret
			err = u.Err
		}
		return 0, fmt.Errorf("%s does not answer: %w", req.URL.Host, err)
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusTooManyRequests || res.StatusCode == http.StatusForbidden && (res.Header.Get("X-Ratelimit-Remaining") == "0" || res.Header.Get("Retry-After") != "") {
		return 0, errSlow
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return 0, fmt.Errorf("%s: %w", req.URL.Host, err)
	}
	if into != nil && len(body) > 0 {
		if err := json.Unmarshal(body, into); err != nil && res.StatusCode == http.StatusOK {
			return 0, fmt.Errorf("%s answered no JSON: %w", req.URL.Host, err)
		}
	}
	return res.StatusCode, nil
}

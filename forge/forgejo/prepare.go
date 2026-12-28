package forgejo

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Prepare is what a Library needs at a Forgejo that nobody set up by hand
// (docs/spec/forge.md, Forgejo): the chart starts one, and runs this.
type Prepare struct {
	At              string // http://forge:3000, where the server answers
	Admin, Password string // an administrator there
	Organizations   []string
	Board           string // https://board.example.com: the login comes back there

	pause func(context.Context, time.Duration) error // a test doesn't wait
}

// Prepared is what the Library runs with. Token is of an account of its own.
type Prepared struct{ Token, ClientID, ClientSecret string }

// account, its team in each organization, its token and its application: one
// name, by which the next run finds them.
const serverName = "git-board"

// Do makes what is not there: the organizations, an account that is no
// administrator, a team in each organization that lets it write there, and the
// application that people log in to. It is run again at each start: the token
// and the application's secret are new each time, and kept nowhere else.
func (p Prepare) Do(ctx context.Context) (Prepared, error) {
	if err := p.ready(ctx); err != nil {
		return Prepared{}, err
	}
	password := func() string { return "Aa1-" + rand.Text() } // nobody logs in with it
	if err := p.make(ctx, "/users/"+serverName, "/admin/users", map[string]any{"username": serverName, "email": serverName + "@noreply.localhost",
		"password": password(), "must_change_password": false, "restricted": true, "visibility": "private"}); err != nil {
		return Prepared{}, err
	}
	for _, org := range p.Organizations {
		if err := p.organization(ctx, org); err != nil {
			return Prepared{}, err
		}
	}
	token, err := p.token(ctx)
	if err != nil {
		return Prepared{}, err
	}
	id, secret, err := p.application(ctx)
	return Prepared{Token: token, ClientID: id, ClientSecret: secret}, err
}

// ready waits for a server that is still starting.
func (p Prepare) ready(ctx context.Context) error {
	pause := p.pause
	if pause == nil {
		pause = sleep
	}
	for tries := 0; ; tries++ {
		code, err := p.call(ctx, http.MethodGet, "/version", "", nil, nil)
		if err == nil || code != 0 && code < 500 || tries == 60 {
			return err
		}
		if err := pause(ctx, 5*time.Second); err != nil {
			return err
		}
	}
}

// make posts what is not at the address yet.
func (p Prepare) make(ctx context.Context, at, to string, what map[string]any) error {
	code, err := p.call(ctx, http.MethodGet, at, "", nil, nil)
	if code == http.StatusNotFound {
		_, err = p.call(ctx, http.MethodPost, to, "", what, nil)
	}
	return err
}

// organization lets the server's account write in an organization, through a
// team: its people see who has the right, and can take it away.
func (p Prepare) organization(ctx context.Context, org string) error {
	at := "/orgs/" + url.PathEscape(org)
	if err := p.make(ctx, at, "/orgs", map[string]any{"username": org, "visibility": "private"}); err != nil {
		return err
	}
	id, err := p.team(ctx, at)
	if err != nil {
		return err
	}
	_, err = p.call(ctx, http.MethodPut, fmt.Sprintf("/teams/%d/members/%s", id, serverName), "", nil, nil)
	return err
}

func (p Prepare) team(ctx context.Context, org string) (int64, error) {
	type team struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	}
	for page := 1; ; page++ {
		var teams []team
		if _, err := p.call(ctx, http.MethodGet, fmt.Sprintf("%s/teams?limit=50&page=%d", org, page), "", nil, &teams); err != nil {
			return 0, err
		}
		for _, t := range teams {
			if strings.EqualFold(t.Name, serverName) {
				return t.ID, nil
			}
		}
		if len(teams) == 0 {
			break
		}
	}
	const write = "write"
	var made team
	_, err := p.call(ctx, http.MethodPost, org+"/teams", "", map[string]any{"name": serverName,
		"description": "The account that git-board's server reads and writes with", "includes_all_repositories": true, "can_create_org_repo": false,
		"units_map": map[string]string{"repo.code": write, "repo.pulls": write, "repo.releases": write, "repo.issues": write}}, &made)
	return made.ID, err
}

// token is a new one in the place of the last.
func (p Prepare) token(ctx context.Context) (string, error) {
	at := "/users/" + serverName + "/tokens"
	if code, err := p.call(ctx, http.MethodDelete, at+"/"+serverName, "", nil, nil); err != nil && code != http.StatusNotFound {
		return "", err
	}
	var made struct {
		Token string `json:"sha1"`
	}
	_, err := p.call(ctx, http.MethodPost, at, "", map[string]any{"name": serverName,
		"scopes": []string{"write:repository", "write:issue", "read:organization", "read:user"}}, &made)
	if err == nil && made.Token == "" {
		err = errors.New("the forge made a token and did not tell it")
	}
	return made.Token, err
}

// application is what people log in to. One that is there keeps its id, so
// nobody is asked to say yes a second time; a change gives it a new secret.
func (p Prepare) application(ctx context.Context) (id, secret string, err error) {
	type app struct {
		ID     int64  `json:"id"`
		Name   string `json:"name"`
		Client string `json:"client_id"`
		Secret string `json:"client_secret"`
	}
	const at = "/user/applications/oauth2"
	var all []app
	if _, err := p.call(ctx, http.MethodGet, at+"?limit=50", serverName, nil, &all); err != nil {
		return "", "", err
	}
	method, to := http.MethodPost, at
	for _, a := range all {
		if a.Name == serverName {
			method, to = http.MethodPatch, fmt.Sprintf("%s/%d", at, a.ID)
		}
	}
	var a app
	_, err = p.call(ctx, method, to, serverName, map[string]any{"name": serverName, "confidential_client": true,
		"redirect_uris": []string{strings.TrimSuffix(p.Board, "/") + "/login/callback"}}, &a)
	if err == nil && (a.Client == "" || a.Secret == "") {
		err = errors.New("the forge made an application and did not tell its secret")
	}
	return a.Client, a.Secret, err
}

// call is one request as the administrator, or as whom it says. The code is 0
// when no answer came. An error never has the body of what was sent.
func (p Prepare) call(ctx context.Context, method, at, as string, in, out any) (int, error) {
	var body io.Reader
	if in != nil {
		data, err := json.Marshal(in)
		if err != nil {
			return 0, err
		}
		body = bytes.NewReader(data)
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimSuffix(p.At, "/")+"/api/v1"+at, body)
	if err != nil {
		return 0, err
	}
	req.SetBasicAuth(p.Admin, p.Password)
	req.Header.Set("Content-Type", "application/json")
	if as != "" {
		req.Header.Set("Sudo", as)
	}
	c := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }} // the password would go along
	resp, err := c.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return 0, err
	}
	if resp.StatusCode/100 != 2 {
		return resp.StatusCode, refusal(method+" "+at, resp.StatusCode, data)
	}
	if out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			return resp.StatusCode, fmt.Errorf("forgejo: %s %s: %w", method, at, err)
		}
	}
	return resp.StatusCode, nil
}

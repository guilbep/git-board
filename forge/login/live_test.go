package login

import (
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
)

// The login at a real Forgejo or Gitea, that is there to be thrown away: a
// person who logs in with a password there, and says yes on its page.
//
//	FORGEJO_TEST_URL=http://127.0.0.1:3000 FORGEJO_TEST_APP=<client id>:<secret> \
//	FORGEJO_TEST_LOGIN=ann:<password> FORGEJO_TEST_PROJECT=ann/one go test ./forge/login -run Live
//
// The application goes back to http://127.0.0.1:19400/login/callback.
var liveURL, liveApp, liveLogin, liveProject = os.Getenv("FORGEJO_TEST_URL"), os.Getenv("FORGEJO_TEST_APP"), os.Getenv("FORGEJO_TEST_LOGIN"), os.Getenv("FORGEJO_TEST_PROJECT")

func TestLive(t *testing.T) {
	t.Parallel()
	if liveApp == "" {
		t.Skip("no FORGEJO_TEST_APP")
	}
	ctx := t.Context()
	id, secret, _ := strings.Cut(liveApp, ":")
	a := App{Kind: "forgejo", Host: strings.TrimPrefix(liveURL, "http://"), Project: liveProject, ID: id, Secret: secret, Web: liveURL}
	jar, _ := cookiejar.New(nil)
	browser := &http.Client{Jar: jar, CheckRedirect: func(r *http.Request, _ []*http.Request) error {
		if strings.HasPrefix(r.URL.String(), "http://127.0.0.1:19400/") {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	form := func(at string, more url.Values) *http.Response {
		t.Helper()
		res, err := browser.PostForm(at, more)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	page := func(res *http.Response) string {
		defer res.Body.Close()
		b := make([]byte, 1<<20)
		n, all := 0, ""
		for err := error(nil); err == nil; all += string(b[:n]) {
			n, err = res.Body.Read(b)
		}
		return all
	}
	inputs := func(html string) url.Values {
		out := url.Values{}
		for _, m := range regexp.MustCompile(`<input[^>]*type="hidden"[^>]*>`).FindAllString(html, -1) {
			name, value := regexp.MustCompile(`name="([^"]*)"`).FindStringSubmatch(m), regexp.MustCompile(`value="([^"]*)"`).FindStringSubmatch(m)
			if name != nil && value != nil {
				out.Set(name[1], value[1])
			}
		}
		return out
	}
	get := func(at string) *http.Response {
		t.Helper()
		res, err := browser.Get(at)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	in := inputs(page(get(liveURL + "/user/login")))
	user, password, _ := strings.Cut(liveLogin, ":")
	in.Set("user_name", user)
	in.Set("password", password)
	page(form(liveURL+"/user/login", in))
	verifier, back := Secret(), "http://127.0.0.1:19400/login/callback"
	res := get(a.URL("state-1", verifier, back))
	if res.StatusCode == http.StatusOK { // the page that asks to say yes
		in = inputs(page(res))
		in.Set("granted", "true")
		res = form(liveURL+"/login/oauth/grant", in)
	}
	to, err := res.Location()
	if err != nil {
		t.Fatalf("no way back: %d %s", res.StatusCode, page(res))
	}
	if to.Query().Get("state") != "state-1" || to.Query().Get("code") == "" {
		t.Fatalf("back at %s", to)
	}
	if _, err := a.Exchange(ctx, to.Query().Get("code"), "another verifier, which is long enough to be one of them", back); err == nil {
		t.Error("a code is taken without its verifier")
	}
	res = get(a.URL("state-1", verifier, back)) // a code counts once
	if to, err = res.Location(); err != nil {
		t.Fatalf("asked again: %d %s", res.StatusCode, page(res))
	}
	tok, err := a.Exchange(ctx, to.Query().Get("code"), verifier, back)
	if err != nil {
		t.Fatal(err)
	}
	if tok, err = a.Refresh(ctx, tok); err != nil {
		t.Fatalf("a new token: %v", err)
	}
	who, err := a.Who(ctx, tok)
	if err != nil || who.Login != user {
		t.Fatalf("who: %+v, %v", who, err)
	}
	r, err := a.Rights(ctx, tok)
	if err != nil || !r.Issues || !r.Code || !r.Push {
		t.Errorf("rights in one's own: %+v, %v", r, err)
	}
	a.Project = "root1/none"
	if r, err := a.Rights(ctx, tok); err != nil || r != (Rights{}) {
		t.Errorf("rights in none: %+v, %v", r, err)
	}
	// the token writes nothing
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, liveURL+"/api/v1/repos/"+liveProject+"/issues", strings.NewReader(`{"title":"no"}`))
	req.Header.Set("Authorization", "Bearer "+tok.Access)
	req.Header.Set("Content-Type", "application/json")
	if res, err := http.DefaultClient.Do(req); err != nil || res.StatusCode != http.StatusForbidden {
		t.Errorf("the login's token writes: %v, %v", res, err)
	}
}

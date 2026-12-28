package forgejo

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// A second run makes nothing twice. It gives a new token and a new secret, and
// the application keeps its id.
func TestPrepare(t *testing.T) {
	t.Parallel()
	var (
		asked            []string
		user, org, team  bool
		member, app      bool
		tokens, secrets  int
		starting         = 2
		redirect, scopes string
	)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		at := r.Method + " " + strings.TrimPrefix(r.URL.Path, "/api/v1")
		if u, p, _ := r.BasicAuth(); u != "root" || p != "pw" {
			t.Errorf("%s as %q", at, u)
		}
		if strings.Contains(at, "applications") != (r.Header.Get("Sudo") == "git-board") {
			t.Errorf("%s with Sudo %q", at, r.Header.Get("Sudo"))
		}
		body, _ := io.ReadAll(r.Body)
		if r.Method != http.MethodGet {
			asked = append(asked, at)
		}
		found := func(is bool) {
			if !is {
				w.WriteHeader(http.StatusNotFound)
			}
			fmt.Fprint(w, "{}")
		}
		switch at {
		case "GET /version":
			if starting--; starting >= 0 {
				w.WriteHeader(http.StatusBadGateway)
			}
		case "GET /users/git-board":
			found(user)
		case "POST /admin/users":
			user = true
			if strings.Contains(string(body), `"admin"`) || !strings.Contains(string(body), `"restricted":true`) {
				t.Errorf("the account: %s", body)
			}
		case "GET /orgs/lab":
			found(org)
		case "POST /orgs":
			org = true
		case "GET /orgs/lab/teams":
			switch {
			case r.URL.Query().Get("page") == "1":
				fmt.Fprint(w, `[{"id":1,"name":"Owners"}]`)
			case team && r.URL.Query().Get("page") == "2":
				fmt.Fprint(w, `[{"id":7,"name":"git-board"}]`)
			default:
				fmt.Fprint(w, `[]`)
			}
		case "POST /orgs/lab/teams":
			team = true
			fmt.Fprint(w, `{"id":7,"name":"git-board"}`)
		case "PUT /teams/7/members/git-board":
			member = true
			w.WriteHeader(http.StatusNoContent)
		case "DELETE /users/git-board/tokens/git-board":
			found(tokens > 0)
		case "POST /users/git-board/tokens":
			tokens++
			scopes = string(body)
			fmt.Fprintf(w, `{"sha1":"token-%d"}`, tokens)
		case "GET /user/applications/oauth2":
			if app {
				fmt.Fprint(w, `[{"id":3,"name":"other"},{"id":4,"name":"git-board","client_id":"c"}]`)
			} else {
				fmt.Fprint(w, `[{"id":3,"name":"other"}]`)
			}
		case "POST /user/applications/oauth2", "PATCH /user/applications/oauth2/4":
			if app != (r.Method == http.MethodPatch) {
				t.Errorf("%s when it is there: %v", at, app)
			}
			app = true
			secrets++
			redirect = string(body)
			fmt.Fprintf(w, `{"id":4,"name":"git-board","client_id":"c","client_secret":"s-%d"}`, secrets)
		default:
			t.Errorf("asked %s", at)
		}
	}))
	defer s.Close()
	p := Prepare{At: s.URL, Admin: "root", Password: "pw", Organizations: []string{"lab"}, Board: "https://board.example.com/",
		pause: func(context.Context, time.Duration) error { return nil }}
	for n := 1; n <= 2; n++ {
		got, err := p.Do(t.Context())
		if want := (Prepared{Token: fmt.Sprintf("token-%d", n), ClientID: "c", ClientSecret: fmt.Sprintf("s-%d", n)}); err != nil || got != want {
			t.Fatalf("run %d: %+v, %v", n, got, err)
		}
		if n == 1 && !(member && team && org && user) {
			t.Error("something was not made")
		}
	}
	if !strings.Contains(redirect, `"https://board.example.com/login/callback"`) || strings.Contains(scopes, "admin") {
		t.Errorf("the application %s, the token %s", redirect, scopes)
	}
	for _, once := range []string{"POST /admin/users", "POST /orgs", "POST /orgs/lab/teams"} {
		if n := len(slices.DeleteFunc(slices.Clone(asked), func(s string) bool { return s != once })); n != 1 {
			t.Errorf("%s: %d times", once, n)
		}
	}
}

// FORGEJO_TEST_ADMIN=<name>:<password>, beside what TestLive needs. It leaves an
// organization and the account git-board there.
var liveAdmin = os.Getenv("FORGEJO_TEST_ADMIN")

func TestLivePrepare(t *testing.T) {
	t.Parallel()
	if liveAdmin == "" {
		t.Skip("no FORGEJO_TEST_ADMIN")
	}
	admin, password, _ := strings.Cut(liveAdmin, ":")
	org := fmt.Sprintf("lab-%d", time.Now().UnixNano())
	p := Prepare{At: liveURL, Admin: admin, Password: password, Organizations: []string{org}, Board: "https://board.example.com"}
	first, err := p.Do(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	second, err := p.Do(t.Context())
	if err != nil || second.ClientID != first.ClientID || second.Token == first.Token || second.ClientSecret == first.ClientSecret {
		t.Fatalf("a second run: %v; same id %v, same token %v, same secret %v", err, second.ClientID == first.ClientID, second.Token == first.Token, second.ClientSecret == first.ClientSecret)
	}
	if _, err := live(t, "x/x", first.Token).Me(t.Context()); err == nil {
		t.Error("the first token still works")
	}
	if _, err := p.call(t.Context(), http.MethodPost, "/orgs/"+org+"/repos", "", map[string]any{"name": "r", "private": true, "auto_init": true}, nil); err != nil {
		t.Fatal(err)
	}
	f := live(t, org+"/r", second.Token)
	data, _ := json.Marshal(map[string]any{"title": "One"})
	if code, _, _, err := f.send(t.Context(), http.MethodPost, f.p.api+"/issues", "application/json", data); err != nil || code != http.StatusCreated {
		t.Errorf("the account can't write: %d, %v", code, err)
	}
	if code, _, _, err := f.send(t.Context(), http.MethodGet, f.p.root+"/admin/users", "", nil); err != nil || code != http.StatusForbidden {
		t.Errorf("the account is an administrator: %d, %v", code, err)
	}
}

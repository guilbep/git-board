package httpapi

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/domain/people"
)

// Settings › People: an account added by its login, asked of github.com
// once and with no token; two persons that share an account show as one,
// the one whose id sorts first, in every list; "the same person" joins
// two by their accounts and names them; an account removed parts them.
func TestPeopleAccounts(t *testing.T) {
	asked := 0
	hub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		if r.Header.Get("Authorization") != "" {
			t.Errorf("a token went to github.com for a public user: %s", r.URL.Path)
		}
		switch r.URL.Path {
		case "/users/BenBotros":
			fmt.Fprint(w, `{"id": 77, "login": "BenBotros"}`)
		case "/users/carol":
			fmt.Fprint(w, `{"id": 78, "login": "carol"}`)
		default:
			http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
		}
	}))
	t.Cleanup(hub.Close)
	was := app.GitHubAPI
	app.GitHubAPI = hub.URL
	t.Cleanup(func() { app.GitHubAPI = was })

	dir, _ := newBoard(t)
	a := newAPI(t, dir)
	all := func() everyoneRes { return want[everyoneRes](t, a.do("GET", "/api/people/all", nil), 200) }
	byName := func(res everyoneRes, name string) people.Listed {
		t.Helper()
		for _, p := range res.Items {
			if p.Name == name {
				return p
			}
		}
		t.Fatalf("no %s in %+v", name, res.Items)
		return people.Listed{}
	}
	first := all()
	ada := byName(first, "Ada")
	if !ada.You || len(ada.Accounts) != 1 || len(first.Servers) == 0 || first.Servers[len(first.Servers)-1] != "github.com" {
		t.Fatalf("everyone = %+v", first)
	}

	// Ben is someone else, made by a pull of another forge: here, by hand
	want[meRes](t, a.do("PUT", "/api/me", map[string]any{"name": "benjamin.botros", "email": ""}), 200)
	ben := byName(all(), "benjamin.botros")
	want[meRes](t, a.do("PUT", "/api/me", map[string]any{"id": ada.ID}), 200)

	res := want[everyoneRes](t, a.do("POST", "/api/people/"+string(ben.ID)+"/accounts", map[string]any{"server": "github.com", "login": "@BenBotros"}), 200)
	ben = byName(res, "benjamin.botros")
	if len(ben.Accounts) != 1 || ben.Accounts[0] != (people.Account{Server: "github.com", ID: "77", Login: "BenBotros"}) || !strings.Contains(ben.AvatarURL, "/u/77?") || asked != 1 {
		t.Fatalf("ben = %+v after %d requests", ben, asked)
	}
	for _, bad := range []map[string]any{
		{"server": "github.com", "login": "nobody"},
		{"server": "gitlab.example.org", "login": "ben"},
		{"server": "github.com", "login": "a/b"},
		{"server": "github.com", "login": ""},
	} {
		if r := a.do("POST", "/api/people/"+string(ben.ID)+"/accounts", bad); r.StatusCode < 400 || r.StatusCode >= 500 {
			t.Errorf("POST accounts %v: %d, want the request's own error", bad, r.StatusCode)
		}
	}

	// Ada and Ben are one human: each takes the other's accounts, both show
	// as the one whose id sorts first, under the name chosen
	res = want[everyoneRes](t, a.do("POST", "/api/people/"+string(ada.ID)+"/same", map[string]any{"other": ben.ID, "name": "Ada B."}), 200)
	lo, hi := min(ada.ID, ben.ID), max(ada.ID, ben.ID)
	var shown, hidden people.Listed
	for _, p := range res.Items {
		switch p.ID {
		case lo:
			shown = p
		case hi:
			hidden = p
		}
	}
	if shown.Name != "Ada B." || shown.ShownAs != "" || hidden.ShownAs != lo || len(shown.Accounts) != 2 || len(hidden.Accounts) != 2 {
		t.Fatalf("after the join: shown %+v, hidden %+v", shown, hidden)
	}
	if list := want[items[people.Who]](t, a.do("GET", "/api/people", nil), 200); len(list.Items) != 1 || list.Items[0].ID != lo || list.Items[0].Name != "Ada B." {
		t.Fatalf("GET /api/people = %+v, want the two as one", list.Items)
	}
	if r := a.do("POST", "/api/people/"+string(ada.ID)+"/same", map[string]any{"other": ada.ID}); r.StatusCode < 400 || r.StatusCode >= 500 {
		t.Errorf("a person joined to themselves: %d", r.StatusCode)
	}

	// the shared accounts removed from one: two persons again
	for _, acc := range hidden.Accounts {
		res = want[everyoneRes](t, a.do("DELETE", "/api/people/"+string(hi)+"/accounts/"+acc.Server+"/"+acc.ID, nil), 200)
	}
	if list := want[items[people.Who]](t, a.do("GET", "/api/people", nil), 200); len(list.Items) != 2 {
		t.Fatalf("GET /api/people = %+v, want two again", list.Items)
	}
}

package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/domain/people"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/fake"
)

// Settings › People: an account added by its login, asked of github.com
// once and with no token; two persons that share an account show as one,
// the one whose id sorts first, in every list; "the same person" joins
// two by their accounts and names them; an account removed parts them.
func TestPeopleAccounts(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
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

	dir, ids := newBoard(t)
	// the board's own forge answers for its host, with its token: here a
	// fake that knows ben, and the picture GitLab has for him
	const pic = "https://gitlab.example.org/uploads/-/system/user/avatar/7/avatar.png"
	toml := boardToml + "\n[forges.gl]\nkind = \"gitlab\"\nhost = \"gitlab.example.org\"\nproject = \"9\"\nsync = true\n"
	if err := os.WriteFile(filepath.Join(dir, ".git-board.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	gl := fake.New("gitlab.example.org/9")
	gl.Users(forge.Account{ID: "7", Login: "benjamin.botros", Avatar: pic})
	opened := app.OpenForge
	app.OpenForge = func(context.Context, forge.Table) (forge.Forge, error) { return gl, nil }
	t.Cleanup(func() { app.OpenForge = opened })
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
	a.do("POST", "/api/issues/"+string(ids[0])+"/comments", map[string]any{"body": "Ben was here"}) // as Ben: his picture shows in the thread
	want[meRes](t, a.do("PUT", "/api/me", map[string]any{"id": ada.ID}), 200)

	// a thread read before: asked again after a person changed, it is not a 304
	before := a.do("GET", "/api/issues/"+string(ids[0]), nil)
	if r := a.do("GET", "/api/issues/"+string(ids[0]), nil, "If-None-Match", etag(before)); r.StatusCode != http.StatusNotModified {
		t.Fatalf("a thread asked again with nothing changed: %d, want 304", r.StatusCode)
	}
	res := want[everyoneRes](t, a.do("POST", "/api/people/"+string(ben.ID)+"/accounts", map[string]any{"server": "github.com", "login": "@BenBotros"}), 200)
	type benWrote struct {
		Events []struct {
			Author people.Who `json:"author"`
		} `json:"events"`
	}
	again := want[benWrote](t, a.do("GET", "/api/issues/"+string(ids[0]), nil, "If-None-Match", etag(before)), 200)
	if last := again.Events[len(again.Events)-1].Author; last.ID != ben.ID || !strings.Contains(last.AvatarURL, "/u/77?") {
		t.Fatalf("the thread asked again after Ben's account changed says %+v, want his new picture", last)
	}
	ben = byName(res, "benjamin.botros")
	if len(ben.Accounts) != 1 || ben.Accounts[0] != (people.Account{Server: "github.com", ID: "77", Login: "BenBotros"}) || !strings.Contains(ben.AvatarURL, "/u/77?") || asked != 1 {
		t.Fatalf("ben = %+v after %d requests", ben, asked)
	}
	// his GitLab account, asked of the board's forge: its picture comes with it
	res = want[everyoneRes](t, a.do("POST", "/api/people/"+string(ben.ID)+"/accounts", map[string]any{"server": "gitlab.example.org", "login": "benjamin.botros"}), 200)
	if ben = byName(res, "benjamin.botros"); len(ben.Accounts) != 2 || ben.Accounts[1] != (people.Account{Server: "gitlab.example.org", ID: "7", Login: "benjamin.botros", Avatar: pic}) || asked != 1 {
		t.Fatalf("ben = %+v after %d requests to github.com", ben, asked)
	}
	if !slices.Contains(first.Servers, "gitlab.example.org") {
		t.Errorf("servers = %v, want the board's forge", first.Servers)
	}
	for _, bad := range []map[string]any{
		{"server": "gitlab.example.org", "login": "nobody"},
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
	if shown.Name != "Ada B." || shown.ShownAs != "" || hidden.ShownAs != lo || len(shown.Accounts) != 3 || len(hidden.Accounts) != 3 {
		t.Fatalf("after the join: shown %+v, hidden %+v", shown, hidden)
	}
	// what Ada wrote shows as the one human, with a picture, whichever of
	// the two persons she is; the list to choose who writes keeps both
	type authored struct {
		Author people.Who `json:"author"`
		Events []struct {
			Author people.Who `json:"author"`
		} `json:"events"`
	}
	th := want[authored](t, a.do("GET", "/api/issues/"+string(ids[0]), nil), 200)
	if th.Author.ID != lo || th.Author.Name != "Ada B." || th.Author.AvatarURL == "" {
		t.Fatalf("the issue's author = %+v, want the one human %s", th.Author, lo)
	}
	for _, e := range th.Events {
		if e.Author.ID != lo || e.Author.AvatarURL != th.Author.AvatarURL {
			t.Fatalf("an event's author = %+v, want %s", e.Author, lo)
		}
	}
	if list := want[items[people.Who]](t, a.do("GET", "/api/people", nil), 200); len(list.Items) != 2 {
		t.Fatalf("GET /api/people = %+v, want both persons, to choose from", list.Items)
	}
	if n := len(want[issuePage](t, a.do("GET", "/api/issues?filter="+url.QueryEscape("author:BenBotros"), nil), 200).Items); n == 0 {
		t.Error("author:BenBotros finds nothing Ada wrote, though they are one human")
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

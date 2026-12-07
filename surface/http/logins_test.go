package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/forge"
)

// The logins (7226651): the look at startup keeps a missing token of a
// forge the file names, a look that can't reach the forge says nothing,
// a 401 during use marks the token refused at once, GET /api/sync
// carries it, and a sync is refused early with code login. It swaps
// app's doors, so it runs serially.
func TestLogins(t *testing.T) {
	dir, _ := newBoard(t)
	find, owner := app.FindToken, app.ForgeOwner
	t.Cleanup(func() { app.FindToken, app.ForgeOwner = find, owner })
	app.FindToken = func(_ context.Context, _ forge.Table, login string) (string, error) {
		if login == "bot" {
			return "t", nil
		}
		return "", nil
	}
	asked := 0
	app.ForgeOwner = func(context.Context, forge.Table, string) (string, error) {
		asked++
		return "", errors.New("dial tcp: no network")
	}
	a := newAPI(t, dir)
	want[forgeNameRes](t, a.do("POST", "/api/forges", map[string]any{"kind": "github", "url": "https://github.com/o/r", "name": "gh", "login": "bot", "sync": true}), http.StatusCreated)
	want[forgeNameRes](t, a.do("POST", "/api/forges", map[string]any{"kind": "github", "url": "https://github.com/o/s", "name": "gm", "login": "nobody", "sync": true}), http.StatusCreated)

	// gh's token can't be asked (no network): unknown, nothing said; gm has none
	a.s.CheckLogins(t.Context())
	st := want[syncRes](t, a.do("GET", "/api/sync", nil), http.StatusOK)
	if len(st.Logins) != 1 || st.Logins[0].State != "missing" || st.Logins[0].Forge != "gm" || asked != 1 {
		t.Fatalf("at startup: logins %+v, the forge asked %d times", st.Logins, asked)
	}
	e := want[apiError](t, a.do("POST", "/api/sync", map[string]any{"scope": "forges", "forges": []string{"gm"}}), http.StatusConflict)
	if e.Code != "login" || !strings.Contains(e.Message, "No token for GitHub") {
		t.Fatalf("a sync with no token: %+v", e)
	}

	// a 401 during use, from an adapter, through the request's context
	a.s.tokenRefused(t.Context(), "github.com", "bot")
	a.s.tokenRefused(t.Context(), "github.com", "someone-else")
	st = want[syncRes](t, a.do("GET", "/api/sync", nil), http.StatusOK)
	if len(st.Logins) != 2 || st.Logins[1].State != "refused" || st.Logins[1].Forge != "gh" {
		t.Fatalf("after a 401: logins %+v", st.Logins)
	}
	e = want[apiError](t, a.do("POST", "/api/sync", map[string]any{"scope": "forges", "forges": []string{"gh"}}), http.StatusConflict)
	if e.Code != "login" || !strings.Contains(e.Message, "GitHub refused your token") {
		t.Fatalf("a sync with a refused token: %+v", e)
	}

	// Check (GET /api/forges/auth?check=1) is a look too: unknown again
	want[items[app.ForgeStatus]](t, a.do("GET", "/api/forges/auth?check=1", nil), http.StatusOK)
	if st = want[syncRes](t, a.do("GET", "/api/sync", nil), http.StatusOK); len(st.Logins) != 1 || st.Logins[0].Forge != "gm" {
		t.Fatalf("after Check: logins %+v", st.Logins)
	}
}

// A refused token is kept with its reason and source; a token the forge
// answered otherwise (unknown), a "you" token, and a forge that doesn't
// sync say nothing.
func TestBadLogins(t *testing.T) {
	got := badLogins([]app.ForgeStatus{
		{Name: "a", Kind: "github", Host: "github.com", Sync: true, Tokens: []app.TokenStatus{
			{Login: "bot", Role: "posting", Found: true, Source: "gh's login", Error: "401 Bad credentials", Refused: true},
			{Login: "me", Role: "you", Found: true, Error: "x", Refused: true}}},
		{Name: "b", Kind: "github", Sync: true, Tokens: []app.TokenStatus{{Role: "posting", Found: true, Error: "404"}}},
		{Name: "c", Kind: "github", Sync: true, Discovered: true, Tokens: []app.TokenStatus{{Role: "posting"}}},
		{Name: "d", Kind: "github", Tokens: []app.TokenStatus{{Role: "posting", Found: true, Refused: true}}},
	})
	if len(got) != 1 || got[0].Forge != "a" || got[0].State != "refused" || got[0].Source != "gh's login" {
		t.Fatalf("badLogins = %+v", got)
	}
}

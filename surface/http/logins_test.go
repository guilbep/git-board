package httpapi

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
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

// Use gh's login (7226651, step 8): a click runs gh auth setup-git for the
// forge's host, with none of the token variables, and the page sends no
// token. A forge that doesn't exist runs no gh.
func TestUseGh(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	bin := t.TempDir()
	rec := filepath.Join(bin, "args")
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte("#!/bin/sh\necho \"$* GH_TOKEN=$GH_TOKEN GITHUB_TOKEN=$GITHUB_TOKEN\" >> "+rec+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("GH_TOKEN", "leak")
	t.Setenv("GITHUB_TOKEN", "leak")
	find, owner := app.FindToken, app.ForgeOwner // the look after it runs no gh
	t.Cleanup(func() { app.FindToken, app.ForgeOwner = find, owner })
	app.FindToken = func(context.Context, forge.Table, string) (string, error) { return "t", nil }
	app.ForgeOwner = func(context.Context, forge.Table, string) (string, error) { return "bot", nil }
	dir, _ := newBoard(t)
	a := newAPI(t, dir)
	want[forgeNameRes](t, a.do("POST", "/api/forges", map[string]any{"kind": "github", "url": "https://github.example.org/o/r", "name": "gh", "login": "bot", "sync": false}), http.StatusCreated)

	got := want[tokenStored](t, a.do("POST", "/api/forges/gh/use-gh", nil), http.StatusOK)
	if got.Host != "github.example.org" {
		t.Fatalf("use-gh = %+v", got)
	}
	want[apiError](t, a.do("POST", "/api/forges/none/use-gh", nil), http.StatusNotFound)
	if line := read(t, rec); line != "auth setup-git --hostname github.example.org GH_TOKEN= GITHUB_TOKEN=\n" {
		t.Fatalf("gh ran with %q", line)
	}
}

package login

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// GitHub shows a project whole or not at all, and answers an error of the
// login with 200. A forge that asks to wait says nothing of a person's rights.
func TestGitHub(t *testing.T) {
	t.Parallel()
	limited := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		who := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		switch {
		case r.URL.Path == "/login/oauth/access_token" && r.FormValue("code") == "good" && r.FormValue("code_verifier") == "v":
			fmt.Fprint(w, `{"access_token":"ana","expires_in":28800,"refresh_token":"again"}`)
		case r.URL.Path == "/login/oauth/access_token":
			fmt.Fprint(w, `{"error":"bad_verification_code"}`)
		case limited:
			w.Header().Set("X-Ratelimit-Remaining", "0")
			w.WriteHeader(http.StatusForbidden)
		case r.URL.Path == "/user":
			fmt.Fprint(w, `{"id":7,"login":"ana"}`)
		case r.URL.Path == "/repos/lab/maps" && who == "ana":
			fmt.Fprint(w, `{"permissions":{"push":true,"pull":true}}`)
		case who == "gone":
			w.WriteHeader(http.StatusUnauthorized)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	a := App{Kind: "github", Host: "github.com", Project: "lab/maps", ID: "id", Secret: "s3cret", Web: srv.URL, API: srv.URL}
	ctx := context.Background()

	u, _ := url.Parse(a.URL("st", "v", "https://b.example.com/login/callback"))
	if u.Path != "/login/oauth/authorize" || strings.Contains(u.String(), "s3cret") || u.Query().Get("code_challenge") == "v" {
		t.Errorf("sent to %s", u)
	}
	tok, err := a.Exchange(ctx, "good", "v", "")
	if err != nil || tok.Refresh != "again" || tok.Until.IsZero() {
		t.Fatalf("%+v, %v", tok, err)
	}
	if _, err := a.Exchange(ctx, "good", "another", ""); !errors.Is(err, ErrEnded) {
		t.Errorf("another browser's code: %v", err)
	}
	if who, err := a.Who(ctx, tok); err != nil || who.ID != "7" || who.Server != "github.com" {
		t.Errorf("%+v, %v", who, err)
	}
	if r, err := a.Rights(ctx, tok); err != nil || r != (Rights{true, true, true, true}) {
		t.Errorf("%+v, %v", r, err)
	}
	if r, err := a.Rights(ctx, Token{Access: "bob"}); err != nil || r != (Rights{}) {
		t.Errorf("a project that is not theirs: %+v, %v", r, err)
	}
	if _, err := a.Rights(ctx, Token{Access: "gone"}); !errors.Is(err, ErrEnded) {
		t.Errorf("a token that ended: %v", err)
	}
	limited = true
	if _, err := a.Rights(ctx, tok); err == nil || errors.Is(err, ErrEnded) {
		t.Errorf("a forge that asks to wait: %v", err)
	}
	srv.Close()
	if _, err := a.Exchange(ctx, "good", "v", ""); err == nil || strings.Contains(err.Error(), "s3cret") {
		t.Errorf("a forge that is down: %v", err)
	}
}

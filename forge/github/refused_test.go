package github

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/guilbep/git-board/forge"
)

// A 401 tells the context's hearer at once which host and login it was:
// the server marks that token refused (7226651).
func TestRefusalIsHeard(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"Bad credentials"}`, http.StatusUnauthorized)
	}))
	t.Cleanup(srv.Close)
	f, err := New(t.Context(), Options{Host: "github.com", Project: "o/r", API: srv.URL, Login: "ada",
		Token: func(context.Context, forge.Account) (string, error) { return "stale", nil }})
	if err != nil {
		t.Fatal(err)
	}
	var heard []string
	ctx := forge.WithRefused(t.Context(), func(host, login string) { heard = append(heard, host+" "+login) })
	if _, err := f.Me(ctx); !Refused(err) {
		t.Fatalf("Me = %v, want a refusal", err)
	}
	if len(heard) != 1 || heard[0] != "github.com ada" {
		t.Fatalf("heard %q", heard)
	}
}

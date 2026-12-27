package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guilbep/git-board/forge"
)

// A GitHub that has no address by id, or answers otherwise than its
// documentation says, never gives a repository the issues of another one: the
// name is asked only while it is of the same id.
func TestOwnerIssues(t *testing.T) {
	t.Parallel()
	const row = `{"id":%d,"number":%d,"title":"One","state":"open","updated_at":"%s","created_at":"2026-01-01T00:00:00Z","html_url":"https://github.com/%s/issues/1"}`
	page := func(of string, times ...string) string {
		var out []string
		for i, at := range times {
			out = append(out, fmt.Sprintf(row, i+1, i+1, at, of))
		}
		return "[" + strings.Join(out, ",") + "]"
	}
	const early, late = "2026-01-02T00:00:00Z", "2026-01-03T00:00:00Z"
	for _, c := range []struct {
		name, byID, nowID, byName string // "" is a 404
		more                      bool
		want                      int
		next                      forge.Cursor
		err                       error
	}{
		{"by id", page("Lab/map", early, late), "", "", false, 2, forge.Cursor{Since: 1767398400}, nil},
		{"by name, of the same id", "", "5", page("lab/map", late), false, 1, forge.Cursor{Since: 1767398400}, nil},
		{"the name is another one's", "", "6", page("lab/map", late), false, 0, forge.Cursor{}, forge.ErrNotFound},
		{"neither", "", "", page("lab/map", late), false, 0, forge.Cursor{}, forge.ErrNotFound},
		{"another one's issues", page("lab/map-2", late), "", "", false, 0, forge.Cursor{}, errAny},
		{"no time", page("lab/map", "0001-01-01T00:00:00Z"), "", "", false, 0, forge.Cursor{}, errAny},
		{"another order: no page is left out", page("lab/map", late, early), "", "", true, 2, forge.Cursor{Page: 2}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				answer := map[string]string{"/repositories/5/issues": c.byID, "/repos/lab/map/issues": c.byName}[r.URL.Path]
				if r.URL.Path == "/repos/lab/map" && c.nowID != "" {
					answer = `{"id":` + c.nowID + `}`
				}
				if r.URL.Path == "/repos/lab/map/issues" && c.nowID != "5" {
					t.Error("the name was asked, of another id")
				}
				if answer == "" || r.Method != "GET" {
					http.NotFound(w, r)
					return
				}
				if c.more {
					w.Header().Set("Link", `<https://elsewhere.example/>; rel="next"`)
				}
				fmt.Fprint(w, answer)
			}))
			defer srv.Close()
			o, err := NewOwner(t.Context(), Options{Project: "lab", API: srv.URL, Token: func(context.Context, forge.Account) (string, error) { return "tok", nil }})
			if err != nil {
				t.Fatal(err)
			}
			got, next, more, err := o.Issues(t.Context(), forge.Repository{ID: "5", Path: "lab/map"}, forge.Cursor{})
			if len(got) != c.want || next != c.next || more != c.more || (err == nil) != (c.err == nil) || c.err != errAny && !errors.Is(err, c.err) {
				t.Errorf("%d issues, then %+v, %v, %v", len(got), next, more, err)
			}
		})
	}
}

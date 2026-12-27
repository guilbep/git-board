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

// An organization's repositories come whole, in pages, or not at all: a
// list cut short would look as if the others were gone. Nothing but reads
// is asked, and the token follows no redirect.
func TestOwnerRepositories(t *testing.T) {
	t.Parallel()
	page := func(w http.ResponseWriter, r *http.Request, last int) {
		n := 100
		if r.URL.Query().Get("page") == fmt.Sprint(last) {
			n = 94
		} else {
			w.Header().Set("Link", `<https://elsewhere.example/>; rel="next"`)
		}
		var out []string
		for i := range n {
			out = append(out, fmt.Sprintf(`{"id":%s%02d,"full_name":"lab/r%s-%d","default_branch":"main","archived":%v,"fork":false}`, r.URL.Query().Get("page"), i, r.URL.Query().Get("page"), i, i < 4))
		}
		fmt.Fprintf(w, "[%s]", strings.Join(out, ","))
	}
	away := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { t.Errorf("asked after a redirect: %v", r.Header) }))
	defer away.Close()
	for _, c := range []struct {
		name, owner string
		answer      http.HandlerFunc
		want        int
		err         error
	}{
		{"in pages", "lab", func(w http.ResponseWriter, r *http.Request) { page(w, r, 3) }, 294, nil},
		{"the second page fails", "lab", func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("page") == "2" {
				w.WriteHeader(403)
				return
			}
			page(w, r, 3)
		}, 0, forge.ErrRefused},
		{"half a page", "lab", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, `[{"id":1,"full_name":"lab/a"},{"id`) }, 0, errAny},
		{"an account of one's own", "Ann", func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/user/repos" {
				http.NotFound(w, r)
				return
			}
			page(w, r, 1)
		}, 94, nil},
		{"another's account", "bob", http.NotFound, 0, forge.ErrNotFound},
		{"moved", "lab", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, away.URL, http.StatusFound) }, 0, forge.ErrMoved},
		{"always one more page", "lab", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Link", `<https://elsewhere.example/>; rel="next"`)
			fmt.Fprint(w, `[{"id":1,"full_name":"lab/a"}]`)
		}, 0, errAny},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" || r.Header.Get("Authorization") != "Bearer tok" {
					t.Errorf("%s %s with %q", r.Method, r.URL, r.Header.Get("Authorization"))
				}
				if r.URL.Path == "/user" {
					fmt.Fprint(w, `{"id":7,"login":"ann"}`)
					return
				}
				c.answer(w, r)
			}))
			defer srv.Close()
			o, err := NewOwner(t.Context(), Options{Project: c.owner, API: srv.URL, Token: func(context.Context, forge.Account) (string, error) { return "tok", nil }})
			if err != nil {
				t.Fatal(err)
			}
			got, err := o.Repositories(t.Context())
			if len(got) != c.want || (err == nil) != (c.err == nil) || c.err != errAny && !errors.Is(err, c.err) {
				t.Errorf("%d repositories, %v; want %d, %v", len(got), err, c.want, c.err)
			}
		})
	}
}

var errAny = errors.New("any")

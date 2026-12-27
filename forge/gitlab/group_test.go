package gitlab

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/guilbep/git-board/forge"
)

// As TestOwnerRepositories on GitHub: a group with its subgroups, whole or
// not at all, by reads alone.
func TestGroupRepositories(t *testing.T) {
	t.Parallel()
	page := func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		next := map[string]string{"1": "2", "2": "3"}[q.Get("page")]
		w.Header().Set("X-Next-Page", next)
		n := 100
		if next == "" {
			n = 94
		}
		var out []string
		for i := range n {
			out = append(out, fmt.Sprintf(`{"id":%s%02d,"path_with_namespace":"lab/sub/r%s-%d","default_branch":"main","forked_from_project":{"id":1}}`, q.Get("page"), i, q.Get("page"), i))
		}
		fmt.Fprintf(w, "[%s]", strings.Join(out, ","))
	}
	away := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { t.Errorf("asked after a redirect: %v", r.Header) }))
	defer away.Close()
	for _, c := range []struct {
		name, group string
		answer      http.HandlerFunc
		want        int
		err         error
	}{
		{"in pages", "lab", func(w http.ResponseWriter, r *http.Request) {
			if q := r.URL.Query(); r.URL.Path != "/api/v4/groups/lab/projects" || q.Get("include_subgroups") != "true" || q.Get("with_shared") != "false" {
				t.Errorf("asked %s", r.URL)
			}
			page(w, r)
		}, 294, nil},
		{"the second page fails", "lab", func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("page") == "2" {
				w.WriteHeader(403)
				return
			}
			page(w, r)
		}, 0, forge.ErrRefused},
		{"an account of one's own", "Ann", func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/api/v4/users/7/projects" {
				http.NotFound(w, r)
				return
			}
			page(w, r)
		}, 294, nil},
		{"another's account", "bob", http.NotFound, 0, forge.ErrNotFound},
		{"moved", "lab", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, away.URL, http.StatusFound) }, 0, forge.ErrMoved},
		{"always one more page", "lab", func(w http.ResponseWriter, r *http.Request) {
			n, _ := strconv.Atoi(r.URL.Query().Get("page"))
			w.Header().Set("X-Next-Page", strconv.Itoa(n+1))
			fmt.Fprint(w, `[{"id":1,"path_with_namespace":"lab/a"}]`)
		}, 0, errAny},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" || r.Header.Get("PRIVATE-TOKEN") != "tok" {
					t.Errorf("%s %s with %q", r.Method, r.URL, r.Header.Get("PRIVATE-TOKEN"))
				}
				if r.URL.Path == "/api/v4/user" {
					fmt.Fprint(w, `{"id":7,"username":"ann"}`)
					return
				}
				c.answer(w, r)
			}))
			defer srv.Close()
			p, err := newProject(srv.URL, c.group)
			if err != nil {
				t.Fatal(err)
			}
			p.cred = func(context.Context, forge.Account) (string, error) { return "tok", nil }
			g := &Group{f: &Forge{p: p, token: "tok"}, path: c.group}
			got, err := g.Repositories(t.Context())
			if len(got) != c.want || (err == nil) != (c.err == nil) || c.err != errAny && !errors.Is(err, c.err) {
				t.Errorf("%d repositories, %v; want %d, %v", len(got), err, c.want, c.err)
			}
		})
	}
}

var errAny = errors.New("any")

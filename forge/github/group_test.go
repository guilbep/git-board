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

// The notifications are read once, unchanged ones at no cost, and only what
// is a person's; a login that may not have them is told from a wrong one.
func TestOwnerNotices(t *testing.T) {
	t.Parallel()
	away := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { t.Errorf("asked after a redirect: %v", r.Header) }))
	defer away.Close()
	item := func(kind, reason, url string) string {
		return fmt.Sprintf(`{"id":"1","reason":%q,"updated_at":"2026-01-02T03:04:05Z","subject":{"title":"A","url":%q,"type":%q},"repository":{"full_name":"lab/a"}}`, reason, url, kind)
	}
	fails := func(code int, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code); fmt.Fprint(w, body) }
	}
	for _, c := range []struct {
		name   string
		answer http.HandlerFunc
		want   string
		asks   int
		err    error
	}{
		{"what is theirs", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Last-Modified", "then")
			w.Header().Set("X-Poll-Interval", "90")
			fmt.Fprint(w, "["+strings.Join([]string{item("PullRequest", "review_requested", away.URL+"/x/12"), item("Issue", "mention", "https://h/issues/3"), item("Issue", "subscribed", "https://h/issues/4"),
				item("Release", "author", "https://h/releases/5"), item("PullRequest", "new_reason", "https://h/pulls/latest"), item("PullRequest", "new_reason", "https://h/pulls/6")}, ",")+"]")
		}, "true 12 asks for your review, false 3 mentioned you, true 6 something new, | then 1m30s false false", 1, nil},
		{"unchanged", func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("If-Modified-Since") != "before" {
				t.Errorf("asked %v", r.Header)
			}
			w.WriteHeader(304)
		}, "| before 1m0s true false", 1, nil},
		{"always one more page", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Link", `<`+away.URL+`>; rel="next"`)
			fmt.Fprint(w, "["+item("Issue", "subscribed", "1")+"]")
		}, "|  1m0s false true", forge.MaxNotices, nil},
		{"another kind of token", fails(403, `{"message":"Resource not accessible by personal access token"}`), "", 1, forge.ErrNoList},
		{"a wrong token", fails(401, `{}`), "", 1, errUnauthorized},
		{"a redirect", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, away.URL, http.StatusFound) }, "", 1, forge.ErrMoved},
		{"broken: not asked again", fails(502, ``), "", 1, errAny},
		{"half an answer", fails(200, `[{"id":`), "", 1, errAny},
		{"no list", fails(200, `null`), "", 1, errAny},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			asks := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if asks++; r.Method != "GET" || r.URL.Path != "/notifications" || r.Header.Get("Authorization") != "Bearer tok" {
					t.Errorf("%s %s with %q", r.Method, r.URL, r.Header.Get("Authorization"))
				}
				c.answer(w, r)
			}))
			defer srv.Close()
			o, err := NewOwner(t.Context(), Options{Project: "lab", API: srv.URL, Token: func(context.Context, forge.Account) (string, error) { return "tok", nil }})
			if err != nil {
				t.Fatal(err)
			}
			got, err := o.Notices(t.Context(), "before")
			if asks != c.asks || (err == nil) != (c.err == nil) || c.err != errAny && !errors.Is(err, c.err) || errors.Is(err, forge.ErrNoList) != (c.err == forge.ErrNoList) {
				t.Errorf("%d requests, %v; want %d, %v", asks, err, c.asks, c.err)
			}
			said := ""
			for _, n := range got.Items {
				said += fmt.Sprintf("%v %d %s, ", n.Pull, n.Number, n.What)
			}
			if said += fmt.Sprintf("| %s %v %v %v", got.Since, got.Wait, got.Same, got.Cut); err == nil && said != c.want {
				t.Errorf("%s\nwant %s", said, c.want)
			}
		})
	}
}

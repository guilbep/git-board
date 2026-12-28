package forgejo

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/fake"
	"github.com/guilbep/git-board/forge/forgetest"
)

// server serves a fake forge as Forgejo's API, with its ways, as live_test.go
// saw them: a page is smaller than what was asked for, a comment's edit does
// not change its issue, a label that nobody made is left out, and a second one
// of a name is made.
type server struct {
	f       *fake.Forge
	path    string
	perPage int

	mu     sync.Mutex
	tokens map[string]forge.Account
	ids    []string // the labels' names; an id is the place in it, from 1
	asked  []string // each request, as "GET /repos/..."
	before func(http.ResponseWriter, *http.Request) bool
}

func serve(t *testing.T, f *fake.Forge) (*server, *Forge) {
	t.Helper()
	s := &server{f: f, path: "o/p", perPage: 2, tokens: map[string]forge.Account{}}
	srv := httptest.NewServer(s.routes())
	t.Cleanup(srv.Close)
	p, err := newProject(srv.URL, s.path)
	if err != nil {
		t.Fatal(err)
	}
	p.pace = 0
	p.sleep = func(ctx context.Context, _ time.Duration) error { return ctx.Err() }
	p.cred = func(ctx context.Context, a forge.Account) (string, error) {
		if _, err := f.As(ctx, a); err != nil {
			return "", err
		}
		return s.grant(a), nil
	}
	me, _ := f.Me(t.Context())
	return s, &Forge{p: p, token: s.grant(me)}
}

func (s *server) grant(a forge.Account) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tokens["tok-"+a.ID] = a
	return "tok-" + a.ID
}

type handler func(w http.ResponseWriter, r *http.Request, view forge.Forge) (code int, answer any)

func (s *server) routes() http.Handler {
	m := http.NewServeMux()
	on := func(pattern string, h handler) {
		m.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			s.mu.Lock()
			s.asked = append(s.asked, r.Method+" "+r.URL.RequestURI())
			a, ok := s.tokens[strings.TrimPrefix(r.Header.Get("Authorization"), "token ")]
			before := s.before
			s.mu.Unlock()
			if before != nil && before(w, r) {
				return
			}
			if !ok {
				reply(w, 401, map[string]string{"message": "invalid username, password or token"})
				return
			}
			view, err := s.f.As(r.Context(), a)
			if err != nil {
				reply(w, 401, nil)
				return
			}
			if code, answer := h(w, r, view); code != 0 {
				reply(w, code, answer)
			}
		})
	}
	const p = "/api/v1/repos/o/p"
	on("GET /api/v1/user", func(_ http.ResponseWriter, r *http.Request, view forge.Forge) (int, any) {
		a, _ := view.Me(r.Context())
		return 200, userJSON(a)
	})
	on("GET "+p, func(_ http.ResponseWriter, r *http.Request, view forge.Forge) (int, any) {
		v, _ := view.Visibility(r.Context())
		return 200, map[string]any{"id": 1, "full_name": "o/p", "private": v == forge.Private, "internal": v == forge.Internal}
	})
	on("GET "+p+"/issues", func(w http.ResponseWriter, r *http.Request, _ forge.Forge) (int, any) {
		var out []any
		for _, is := range s.f.All() {
			if updated := s.updated(is); updated >= since(r) {
				out = append(out, s.issueJSON(is))
			}
		}
		return s.page(w, r, out)
	})
	on("POST "+p+"/issues", func(w http.ResponseWriter, r *http.Request, view forge.Forge) (int, any) {
		in := body[struct{ Title, Body string }](r)
		is, err := view.CreateIssue(r.Context(), in.Title, in.Body)
		return s.answer(w, 201, s.issueJSON(is), err)
	})
	on("GET "+p+"/issues/comments", func(w http.ResponseWriter, r *http.Request, _ forge.Forge) (int, any) {
		var out []any
		for _, is := range s.f.All() {
			for _, c := range is.Comments {
				if max(c.Time, c.Edited) >= since(r) {
					out = append(out, s.commentJSON(is, c))
				}
			}
		}
		return s.page(w, r, out)
	})
	issue := func(pattern string, h func(w http.ResponseWriter, r *http.Request, view forge.Forge, is forge.Issue) (int, any)) {
		method, rest, _ := strings.Cut(pattern, " ")
		on(method+" "+p+"/issues/{n}"+rest, func(w http.ResponseWriter, r *http.Request, view forge.Forge) (int, any) {
			is, ok := s.f.Get(r.PathValue("n"))
			if !ok {
				return 404, map[string]string{"message": "The target couldn't be found."}
			}
			return h(w, r, view, is)
		})
	}
	issue("GET ", func(_ http.ResponseWriter, _ *http.Request, _ forge.Forge, is forge.Issue) (int, any) {
		return 200, s.issueJSON(is)
	})
	issue("PATCH ", s.edit)
	issue("GET /timeline", s.timeline)
	issue("POST /comments", func(w http.ResponseWriter, r *http.Request, view forge.Forge, is forge.Issue) (int, any) {
		c, err := view.CreateComment(r.Context(), is.Ref(), body[struct{ Body string }](r).Body)
		return s.answer(w, 201, s.commentJSON(is, c), err)
	})
	on("PATCH "+p+"/issues/comments/{id}", func(w http.ResponseWriter, r *http.Request, view forge.Forge) (int, any) {
		text := body[struct{ Body string }](r).Body
		for _, is := range s.f.All() {
			for _, c := range is.Comments {
				if c.ID == r.PathValue("id") {
					err := view.EditComment(r.Context(), is.Ref(), c.ID, text)
					c.Body = text
					return s.answer(w, 200, s.commentJSON(is, c), err)
				}
			}
		}
		return 404, map[string]string{"message": "not found"}
	})
	issue("POST /labels", func(w http.ResponseWriter, r *http.Request, view forge.Forge, is forge.Issue) (int, any) {
		var names []string
		for _, id := range body[struct{ Labels []int }](r).Labels {
			names = append(names, s.labelName(id))
		}
		err := view.ChangeLabels(r.Context(), is.Ref(), names, nil)
		if errors.As(err, new(*forge.Refused)) { // left out without a word
			err = nil
		}
		is, _ = s.f.Get(is.Number)
		return s.answer(w, 200, s.issueJSON(is)["labels"], err)
	})
	issue("DELETE /labels/{id}", func(w http.ResponseWriter, r *http.Request, view forge.Forge, is forge.Issue) (int, any) {
		id, _ := strconv.Atoi(r.PathValue("id"))
		return s.answer(w, 204, nil, view.ChangeLabels(r.Context(), is.Ref(), nil, []string{s.labelName(id)}))
	})
	on("GET "+p+"/labels", func(w http.ResponseWriter, r *http.Request, view forge.Forge) (int, any) {
		ls, _ := view.(forge.Labeler).Labels(r.Context())
		var out []any
		for _, l := range ls {
			out = append(out, s.labelJSON(l))
		}
		return s.page(w, r, out)
	})
	on("POST "+p+"/labels", func(w http.ResponseWriter, r *http.Request, view forge.Forge) (int, any) {
		l := labelIn(body[label](r))
		return s.answer(w, 201, s.labelJSON(l), view.(forge.Labeler).SetLabel(r.Context(), l, false))
	})
	on("PATCH "+p+"/labels/{id}", func(w http.ResponseWriter, r *http.Request, view forge.Forge) (int, any) {
		l := labelIn(body[label](r))
		id, _ := strconv.Atoi(r.PathValue("id"))
		l.Name = s.labelName(id)
		return s.answer(w, 200, s.labelJSON(l), view.(forge.Labeler).SetLabel(r.Context(), l, true))
	})
	on("GET "+p+"/assignees", func(http.ResponseWriter, *http.Request, forge.Forge) (int, any) {
		out := []any{}
		for _, a := range s.people() {
			out = append(out, userJSON(a))
		}
		return 200, out
	})
	m.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, 404, map[string]string{"message": "The target couldn't be found."})
	})
	return m
}

func (s *server) edit(w http.ResponseWriter, r *http.Request, view forge.Forge, is forge.Issue) (int, any) {
	in := body[struct {
		Title, Body, State *string
		Assignees          *[]string
	}](r)
	var err error
	switch ctx := r.Context(); {
	case in.Title != nil:
		err = view.SetTitle(ctx, is.Ref(), *in.Title)
	case in.Body != nil:
		err = view.SetBody(ctx, is.Ref(), *in.Body)
	case in.State != nil:
		err = view.SetStatus(ctx, is.Ref(), *in.State)
	case in.Assignees != nil:
		var users []forge.Account
		for _, login := range *in.Assignees {
			i := slices.IndexFunc(s.people(), func(a forge.Account) bool { return a.Login == login })
			if i < 0 {
				return 500, map[string]string{"message": ""}
			}
			users = append(users, s.people()[i])
		}
		_, err = view.SetAssignees(ctx, is.Ref(), users)
	}
	is, _ = s.f.Get(is.Number)
	return s.answer(w, 201, s.issueJSON(is), err)
}

// timeline has the comments and what changed, by time, some at a time.
func (s *server) timeline(w http.ResponseWriter, r *http.Request, _ forge.Forge, is forge.Issue) (int, any) {
	var es []map[string]any
	for _, c := range is.Comments {
		e := s.commentJSON(is, c)
		e["type"] = "comment"
		es = append(es, e)
	}
	for field, kind := range map[string]string{"title": "change_title", "status": map[string]string{"open": "reopen", "closed": "close"}[is.Status]} {
		if t := is.Changed[field]; t > is.Created {
			es = append(es, map[string]any{"id": 9_000_000 + len(field), "type": kind, "body": "", "created_at": ts(t), "updated_at": ts(t)})
		}
	}
	slices.SortStableFunc(es, func(a, b map[string]any) int { return cmp.Compare(a["created_at"].(string), b["created_at"].(string)) })
	var out []any
	for _, e := range es {
		out = append(out, e)
	}
	return s.page(w, r, out)
}

// updated is what the forge says of an issue: nothing of a comment's edit.
func (s *server) updated(is forge.Issue) int64 {
	out := is.Updated
	for _, c := range is.Comments {
		if c.Edited == is.Updated {
			out = is.Created
			for _, t := range is.Changed {
				out = max(out, t)
			}
			for _, c := range is.Comments {
				out = max(out, c.Time)
			}
		}
	}
	return out
}

func (s *server) people() []forge.Account {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []forge.Account
	add := func(a forge.Account) {
		if a.ID != "" && !slices.ContainsFunc(out, func(b forge.Account) bool { return a.ID == b.ID }) {
			out = append(out, a)
		}
	}
	for _, a := range s.tokens {
		add(a)
	}
	for _, is := range s.f.All() {
		add(is.Author)
		for _, a := range is.Assignees {
			add(a)
		}
		for _, c := range is.Comments {
			add(c.Author)
		}
	}
	return out
}

func (s *server) labelName(id int) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id < 1 || id > len(s.ids) {
		return ""
	}
	return s.ids[id-1]
}

func (s *server) labelJSON(l forge.Label) map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.Index(s.ids, l.Name)
	if i < 0 {
		i, s.ids = len(s.ids), append(s.ids, l.Name)
	}
	return map[string]any{"id": i + 1, "name": l.Name, "color": l.Color, "description": l.Description}
}

func labelIn(l label) forge.Label {
	return forge.Label{Name: l.Name, Color: strings.TrimPrefix(l.Color, "#"), Description: l.Description}
}

func (s *server) issueJSON(is forge.Issue) map[string]any {
	labels, assignees := []any{}, []any{}
	for _, l := range is.Labels {
		labels = append(labels, s.labelJSON(forge.Label{Name: l}))
	}
	for _, a := range is.Assignees {
		assignees = append(assignees, userJSON(a))
	}
	out := map[string]any{"id": num(is.ID), "number": num(is.Number), "title": is.Title, "body": is.Body, "state": is.Status, "user": userJSON(is.Author),
		"labels": labels, "assignees": assignees, "comments": len(is.Comments), "created_at": ts(is.Created), "updated_at": ts(s.updated(is)), "html_url": is.URL}
	if _, err := s.f.Issue(context.Background(), is.Ref()); errors.Is(err, forge.ErrConfidential) {
		out["pull_request"] = map[string]any{"merged": false} // the one kind that is never read
	}
	return out
}

func (s *server) commentJSON(is forge.Issue, c forge.Comment) map[string]any {
	return map[string]any{"id": num(c.ID), "body": c.Body, "user": userJSON(c.Author), "issue_url": "http://x/o/p/issues/" + is.Number,
		"created_at": ts(c.Time), "updated_at": ts(max(c.Time, c.Edited))}
}

func userJSON(a forge.Account) map[string]any {
	return map[string]any{"id": num(a.ID), "login": a.Login}
}

func num(s string) int64 { n, _ := strconv.ParseInt(s, 10, 64); return n }

func ts(t int64) string { return time.Unix(t, 0).UTC().Format(time.RFC3339) }

func since(r *http.Request) int64 {
	t, err := time.Parse(time.RFC3339, r.URL.Query().Get("since"))
	if err != nil {
		return 0
	}
	return t.Unix()
}

func body[T any](r *http.Request) (in T) {
	_ = json.NewDecoder(r.Body).Decode(&in)
	return in
}

func (s *server) page(w http.ResponseWriter, r *http.Request, items []any) (int, any) {
	n, _ := strconv.Atoi(r.URL.Query().Get("page"))
	from := min((max(n, 1)-1)*s.perPage, len(items))
	w.Header().Set("X-Total-Count", strconv.Itoa(len(items)))
	return 200, append([]any{}, items[from:min(from+s.perPage, len(items))]...)
}

// answer is a fake's error as Forgejo would say it. A crash breaks the
// connection, after the write landed.
func (s *server) answer(w http.ResponseWriter, code int, v any, err error) (int, any) {
	switch {
	case err == nil:
		return code, v
	case errors.Is(err, fake.ErrCrash):
		if conn, _, herr := w.(http.Hijacker).Hijack(); herr == nil {
			_ = conn.Close()
		}
		return 0, nil
	case errors.Is(err, forge.ErrNotFound), errors.Is(err, forge.ErrConfidential):
		return 404, map[string]string{"message": "not found"}
	case errors.Is(err, forge.ErrRefused):
		return 403, nil
	}
	return 422, map[string]string{"message": err.Error()}
}

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

// The suite, over the fake served as a Forgejo, two things a page.
func TestConformance(t *testing.T) {
	t.Parallel()
	forgetest.RunUntimed(t, func(t *testing.T, f *fake.Forge) forge.Forge {
		_, a := serve(t, f)
		return a
	})
}

// A token without a right to something is no refusal for good: the next run can
// have a better one. The labels of the organization are not needed.
func TestTokenLacksARight(t *testing.T) {
	t.Parallel()
	f := fake.New("p")
	is := f.Add(forge.Issue{Title: "One", Status: "open", Author: forge.Account{ID: "7", Login: "ann"}})
	s, a := serve(t, f)
	lacks := func(w http.ResponseWriter) bool {
		reply(w, 403, map[string]string{"message": "token does not have at least one of required scope(s): [write:issue]"})
		return true
	}
	s.before = func(w http.ResponseWriter, r *http.Request) bool {
		return (strings.Contains(r.URL.Path, "/orgs/") || r.URL.Path == "/api/v1/repos/o/p/issues") && lacks(w)
	}
	if _, err := a.CreateIssue(t.Context(), "x", ""); !errors.Is(err, errScope) || errors.Is(err, forge.ErrRefused) {
		t.Errorf("an issue is refused with %v", err)
	}
	if err := a.ChangeLabels(t.Context(), is.Ref(), []string{"status:todo"}, nil); err != nil {
		t.Errorf("a label: %v", err)
	}
}

// A repository whose own issues are off says so, and is no failure of a sync.
func TestIssuesOff(t *testing.T) {
	t.Parallel()
	s, a := serve(t, fake.New("p"))
	s.before = func(w http.ResponseWriter, r *http.Request) bool {
		switch r.URL.Path {
		case "/api/v1/repos/o/p/issues":
			reply(w, 404, map[string]string{"message": "The target couldn't be found."})
		case "/api/v1/repos/o/p":
			reply(w, 200, map[string]any{"id": 1, "full_name": "o/p", "has_issues": false})
		default:
			return false
		}
		return true
	}
	if _, err := a.Issues(t.Context(), 0); !errors.Is(err, forge.ErrNotFound) || !strings.Contains(err.Error(), "issues are off") {
		t.Errorf("issues that are off: %v", err)
	}
}

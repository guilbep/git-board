package github

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/fake"
)

// TestLinks: with Options.Links, a parent goes as a sub-issue and a
// blocker as a dependency, never as a label, and both read back as the
// same labels, so a second sync finds nothing to write. A swap removes,
// then adds. An unknown number is refused, not an error.
func TestLinks(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	f := fake.New("example.com/p")
	parent := f.Add(forge.Issue{Author: ann, Title: "P"})
	child := f.Add(forge.Issue{Author: ann, Title: "C", Labels: []string{"parent:#77"}}) // an old real label
	blocker := f.Add(forge.Issue{Author: ann, Title: "B"})
	other := f.Add(forge.Issue{Author: ann, Title: "O"})
	h := newHub(t, f)
	h.links = map[string]string{"parent": forge.TargetSubIssues, "blocked-by": forge.TargetDependencies}
	a := h.adapter(t)
	hits := func(key string) int {
		h.mu.Lock()
		defer h.mu.Unlock()
		return h.hits[key]
	}
	state := func() (string, []string) {
		h.mu.Lock()
		defer h.mu.Unlock()
		return h.parent[child.Number], slices.Clone(h.blockedBy[child.Number])
	}
	labels := func(is forge.Issue) []string {
		t.Helper()
		got, err := a.Issue(ctx, is.Ref())
		if err != nil {
			t.Fatal(err)
		}
		slices.Sort(got.Labels)
		return got.Labels
	}
	p, b, o := "parent:#"+parent.Number, "blocked-by:#"+blocker.Number, "parent:#"+other.Number

	// Written as links, and only ui as a label. The old real label is not read.
	if err := a.ChangeLabels(ctx, child.Ref(), []string{p, b, "ui"}, nil); err != nil {
		t.Fatal(err)
	}
	if got, deps := state(); got != parent.Number || !slices.Equal(deps, []string{blocker.Number}) {
		t.Fatalf("parent %q, blockers %v", got, deps)
	}
	if onGitHub, _ := f.Get(child.Number); !slices.Equal(onGitHub.Labels, []string{"parent:#77", "ui"}) {
		t.Fatalf("GitHub labels %v", onGitHub.Labels)
	}
	if got, want := labels(child), []string{b, p, "ui"}; !slices.Equal(got, want) {
		t.Fatalf("read back %v, want %v", got, want)
	}
	// An issue no one blocks costs no listing.
	if got := labels(parent); len(got) != 0 || hits("GET /repos/o/p/issues/"+parent.Number+"/dependencies/blocked_by") != 0 {
		t.Fatalf("parent labels %v, or its blockers were listed", got)
	}
	// A swap: one removal, one add.
	if err := a.ChangeLabels(ctx, child.Ref(), []string{o}, []string{p}); err != nil {
		t.Fatal(err)
	}
	if got, _ := state(); got != other.Number || hits("DELETE /repos/o/p/issues/"+parent.Number+"/sub_issue") != 1 {
		t.Fatalf("parent %q after the swap", got)
	}
	// A blocker removed.
	if err := a.ChangeLabels(ctx, child.Ref(), nil, []string{b}); err != nil {
		t.Fatal(err)
	}
	if _, deps := state(); len(deps) != 0 {
		t.Fatalf("blockers %v, want none", deps)
	}
	// Set on GitHub, it reads back.
	h.mu.Lock()
	h.parent[child.Number] = parent.Number
	h.blockedBy[child.Number] = []string{other.Number}
	h.mu.Unlock()
	if got, want := labels(child), []string{"blocked-by:#" + other.Number, p, "ui"}; !slices.Equal(got, want) {
		t.Fatalf("read %v, want %v", got, want)
	}
	// An unknown number: refused, and the others still go.
	err := a.ChangeLabels(ctx, other.Ref(), []string{"parent:#999", "blocked-by:#998", "blocked-by:a1b2c3d4", "x"}, nil)
	var some *forge.Refused
	if !errors.As(err, &some) || !slices.Equal(some.Values, []string{"parent:#999", "blocked-by:#998", "blocked-by:a1b2c3d4"}) {
		t.Fatalf("err = %v, want both links refused", err)
	}
	if onGitHub, _ := f.Get(other.Number); !slices.Equal(onGitHub.Labels, []string{"x"}) {
		t.Fatalf("GitHub labels %v", onGitHub.Labels)
	}
}

// TestLinksAbsent: with no Links nothing changes: a parent label is a
// label, and a read asks nothing more.
func TestLinksAbsent(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	f := fake.New("example.com/p")
	is := f.Add(forge.Issue{Author: ann, Title: "C"})
	h := newHub(t, f)
	a := h.adapter(t)
	if err := a.ChangeLabels(ctx, is.Ref(), []string{"parent:#1"}, nil); err != nil {
		t.Fatal(err)
	}
	if onGitHub, _ := f.Get(is.Number); !slices.Equal(onGitHub.Labels, []string{"parent:#1"}) {
		t.Fatalf("GitHub labels %v", onGitHub.Labels)
	}
	h.mu.Lock()
	h.blockedBy[is.Number] = []string{"1"}
	h.mu.Unlock()
	if _, err := a.Issue(ctx, is.Ref()); err != nil {
		t.Fatal(err)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for k, n := range h.hits {
		if strings.Contains(k, "sub_issue") || strings.Contains(k, "dependencies") {
			t.Fatalf("%s asked %d times", k, n)
		}
	}
}

// linkOut and linkIn are the app's resolver as the tests have it: #N is
// issue N here, and a number reads back as #N. An id names no copy here.
func linkOut(_ context.Context, v string) string {
	n, _ := strings.CutPrefix(v, "#")
	if _, err := strconv.Atoi(n); err != nil {
		return ""
	}
	return n
}

func linkIn(_ context.Context, _, _, n string) string { return "#" + n }

// apiURL is an issue's API URL, as GitHub's parent_issue_url spells it.
func (h *hub) apiURL(n string) string {
	_, rest, _ := strings.Cut(h.f.Key(), "/")
	return h.url + "/repos/o/" + rest + "/issues/" + n
}

// byID is the number of the issue with that database id.
func (h *hub) byID(id int64) (string, bool) {
	for _, is := range h.f.All() {
		if is.ID == strconv.FormatInt(id, 10) {
			return is.Number, true
		}
	}
	return "", false
}

func notFound(w http.ResponseWriter) {
	write(w, http.StatusNotFound, map[string]string{"message": "Not Found"})
}

// addSubIssue makes sub_issue_id a sub-issue of the path's issue, and
// answers the parent.
func (h *hub) addSubIssue(w http.ResponseWriter, r *http.Request, _ forge.Forge) {
	p, ok := h.issue(w, r)
	var in struct {
		ID int64 `json:"sub_issue_id"`
	}
	if !ok || !read(w, r, &in) {
		return
	}
	n, ok := h.byID(in.ID)
	if !ok {
		notFound(w)
		return
	}
	h.mu.Lock()
	h.parent[n] = p.Number
	h.mu.Unlock()
	write(w, http.StatusCreated, h.issueJSON(r.Context(), p))
}

// removeSubIssue takes sub_issue_id off the path's issue.
func (h *hub) removeSubIssue(w http.ResponseWriter, r *http.Request, _ forge.Forge) {
	p, ok := h.issue(w, r)
	var in struct {
		ID int64 `json:"sub_issue_id"`
	}
	if !ok || !read(w, r, &in) {
		return
	}
	n, ok := h.byID(in.ID)
	h.mu.Lock()
	ok = ok && h.parent[n] == p.Number
	if ok {
		delete(h.parent, n)
	}
	h.mu.Unlock()
	if !ok {
		notFound(w)
		return
	}
	write(w, http.StatusOK, h.issueJSON(r.Context(), p))
}

// blockers lists the issues that block the path's issue.
func (h *hub) blockers(w http.ResponseWriter, r *http.Request, _ forge.Forge) {
	is, ok := h.issue(w, r)
	if !ok {
		return
	}
	h.mu.Lock()
	ns := slices.Clone(h.blockedBy[is.Number])
	h.mu.Unlock()
	items := []any{}
	for _, n := range ns {
		if b, ok := h.f.Get(n); ok {
			items = append(items, h.issueJSON(r.Context(), b))
		}
	}
	h.page(w, r, items)
}

// addBlocker makes issue_id block the path's issue.
func (h *hub) addBlocker(w http.ResponseWriter, r *http.Request, _ forge.Forge) {
	is, ok := h.issue(w, r)
	var in struct {
		ID int64 `json:"issue_id"`
	}
	if !ok || !read(w, r, &in) {
		return
	}
	n, ok := h.byID(in.ID)
	if !ok {
		notFound(w)
		return
	}
	h.mu.Lock()
	if !slices.Contains(h.blockedBy[is.Number], n) {
		h.blockedBy[is.Number] = append(h.blockedBy[is.Number], n)
	}
	h.mu.Unlock()
	write(w, http.StatusCreated, h.issueJSON(r.Context(), is))
}

// removeBlocker takes the blocker with the path's id off the path's issue.
func (h *hub) removeBlocker(w http.ResponseWriter, r *http.Request, _ forge.Forge) {
	is, ok := h.issue(w, r)
	if !ok {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	n, ok := h.byID(id)
	h.mu.Lock()
	before := len(h.blockedBy[is.Number])
	h.blockedBy[is.Number] = slices.DeleteFunc(h.blockedBy[is.Number], func(x string) bool { return ok && x == n })
	gone := len(h.blockedBy[is.Number]) < before
	h.mu.Unlock()
	if !gone {
		notFound(w)
		return
	}
	write(w, http.StatusOK, h.issueJSON(r.Context(), is))
}

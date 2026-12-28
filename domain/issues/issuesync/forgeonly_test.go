package issuesync

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/fake"
	"github.com/guilbep/git-board/kernel"
)

// A forge-only copy that is lost and pulled again gets back every issue
// and comment, those sync posted with its markers too, once; a second
// machine's copy does the same. Without ForgeOnly, a marker naming an id
// that isn't here is skipped, waiting for its fetch.
func TestForgeOnlyPullsMarkedTextAsNew(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	f := fake.New(key)
	first := newStore(t)
	p, err := CreatePerson(t.Context(), first, NewPerson("", "dev", ""))
	if err != nil {
		t.Fatal(err)
	}
	is, err := CreateIssue(t.Context(), first, NewCreate(p.ID, "made here", "its body"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DoIssue(t.Context(), first, is.ID, NewComment(p.ID, "said here")); err != nil {
		t.Fatal(err)
	}
	opt := Options{ForgeOnly: true}
	if _, err := Sync(t.Context(), first, opt, f); err != nil {
		t.Fatal(err)
	}
	all := f.All()
	if len(all) != 1 || len(all[0].Comments) != 1 || !strings.Contains(all[0].Body, "git-board issue "+is.ID) {
		t.Fatalf("forge %+v; want the issue, marked, and its comment", all)
	}

	// a copy without the rule skips what its markers name
	waits := newStore(t)
	if _, err := Pull(t.Context(), waits, Options{}, f); err != nil {
		t.Fatal(err)
	}
	if ids, _ := ListIssues(waits); len(ids) != 0 {
		t.Fatalf("issues %v; want none, waiting for a fetch", ids)
	}

	// the lost copy, pulled again
	again := newStore(t)
	writes := len(f.Writes())
	for range 2 {
		if _, err := Sync(t.Context(), again, opt, f); err != nil {
			t.Fatal(err)
		}
	}
	// pulled as anyone's text is: as the forge shows it, sync's header and
	// marker in it
	got := only(t, again)
	if got.Title != "made here" || !strings.Contains(got.Body, "its body") || len(got.Comments) != 1 ||
		!strings.Contains(got.Comments[0].Body, "said here") {
		t.Fatalf("pulled %+v; want the issue and its comment", got)
	}
	if w := f.Writes()[writes:]; len(w) != 0 {
		t.Fatalf("forge writes %+v; want nothing sent back", w)
	}

	// a batch that is cut before its records are written: the next pull
	// finds what it wrote, once, and sees that a value went back
	cut := newStore(t)
	issue := func(n int, title string) forge.Issue {
		return forge.Issue{ID: fmt.Sprint(n), Number: fmt.Sprint(n), Title: title, Status: "open", Author: ann(), Created: 100, Updated: 100,
			Comments: []forge.Comment{{ID: fmt.Sprint(n), Body: "one", Author: ann(), Time: 100}}}
	}
	at := 0
	var stop func()
	cut.Observe(func(_ context.Context, c []kernel.Change) {
		if at--; at == 0 {
			stop()
		}
	})
	batch := Options{ForgeOnly: true, Readers: 1, killed: true}
	pull := func(after int, more map[string][]forge.Comment, list ...forge.Issue) error {
		ctx, end := context.WithCancel(t.Context())
		defer end()
		at, stop = after, end
		from := Source{Host: "forge.example", Path: "lab/a", List: list}
		if more != nil {
			return PullComments(ctx, cut, from, more)
		}
		_, err := Pull(ctx, cut, batch, from)
		return err
	}
	if err := pull(0, nil, issue(1, "A")); err != nil {
		t.Fatal(err)
	}
	changed, back := issue(1, "A2"), issue(1, "A")
	now := time.Now().Unix()
	changed.Updated, changed.Changed = now+1, map[string]int64{"title": now + 1}
	back.Updated, back.Changed = now+2, map[string]int64{"title": now + 2}
	if err := pull(4, nil, changed, issue(2, "B"), issue(3, "C"), issue(4, "D")); err == nil { // A2, its records, B, C
		t.Fatal("not cut")
	}
	if ids, _ := ListIssues(cut); len(ids) != 3 {
		t.Fatalf("%d issues when it was cut; want 3", len(ids))
	}
	if err := pull(0, nil, back, issue(2, "B"), issue(3, "C"), issue(4, "D")); err != nil {
		t.Fatal(err)
	}
	two := map[string][]forge.Comment{}
	for n := 1; n < 5; n++ {
		two[fmt.Sprint(n)] = []forge.Comment{{ID: fmt.Sprint(10 + n), Body: "two", Author: ann(), Time: 400}}
	}
	if err := pull(2, two); err == nil {
		t.Fatal("not cut")
	}
	if err := pull(0, two); err != nil {
		t.Fatal(err)
	}
	links, err := Links(cut)
	if err != nil {
		t.Fatal(err)
	}
	said := []string{}
	ids, _ := ListIssues(cut)
	for _, id := range ids {
		is, err := LoadIssue(cut, id)
		if err != nil {
			t.Fatal(err)
		}
		said = append(said, fmt.Sprintf("%s %d %d", is.Title, len(is.Comments), len(links[id])))
	}
	slices.Sort(said)
	if got := strings.Join(said, ", "); got != "A 2 1, B 2 1, C 2 1, D 2 1" {
		t.Errorf("after the cuts: %s", got)
	}
}

// After a start-over, a git board adopts as new a forge issue whose marker
// names an id it no longer has, with its comment, when the forge issue is
// older than the reset mark (AdoptBefore). One as old as the mark waits, and
// a sync says how many wait. A second sync writes nothing and adopts nothing
// twice.
func TestAdoptBeforePullsMarkedTextAsNew(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	f := fake.New(key)
	first := newStore(t)
	p, err := CreatePerson(t.Context(), first, NewPerson("", "dev", ""))
	if err != nil {
		t.Fatal(err)
	}
	is, err := CreateIssue(t.Context(), first, NewCreate(p.ID, "made here", "its body"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DoIssue(t.Context(), first, is.ID, NewComment(p.ID, "said here")); err != nil {
		t.Fatal(err)
	}
	if _, err := Sync(t.Context(), first, Options{}, f); err != nil {
		t.Fatal(err)
	}
	created := f.All()[0].Created

	// as old as the mark: it waits, and the sync says so
	waits := newStore(t)
	var warned []string
	writes := len(f.Writes())
	if _, err := Sync(t.Context(), waits, Options{AdoptBefore: created, Warn: func(m string) { warned = append(warned, m) }}, f); err != nil {
		t.Fatal(err)
	}
	if ids, _ := ListIssues(waits); len(ids) != 0 {
		t.Fatalf("issues %v; want none at the mark's own second", ids)
	}
	if want := key + " has 1 issue that carries git-board's marker for an issue this board does not have"; !slices.Contains(warned, want) {
		t.Fatalf("warnings %q; want %q", warned, want)
	}

	// older than the mark: adopted once, nothing sent back
	again := newStore(t)
	warned = nil
	for range 2 {
		if _, err := Sync(t.Context(), again, Options{AdoptBefore: created + 1, Warn: func(m string) { warned = append(warned, m) }}, f); err != nil {
			t.Fatal(err)
		}
	}
	got := only(t, again)
	if got.Title != "made here" || !strings.Contains(got.Body, "its body") || len(got.Comments) != 1 ||
		!strings.Contains(got.Comments[0].Body, "said here") {
		t.Fatalf("adopted %+v; want the issue and its comment", got)
	}
	if w := f.Writes()[writes:]; len(w) != 0 {
		t.Fatalf("forge writes %+v; want nothing sent back", w)
	}
	if len(warned) != 0 {
		t.Fatalf("warnings %q; want none", warned)
	}
}

// A forge-born issue comes back after a start-over with every comment,
// those git-board posted too, with no option. On an issue already linked, a
// marked comment whose id is not here is adopted when it is older than
// AdoptBefore, and waits when it is as old.
func TestStartOverPullsForgeBornIssuesWhole(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	f := fake.New(key)
	f.Add(forge.Issue{Author: ann(), Title: "from the forge", Body: "B"})
	first := newStore(t)
	// two boards that pulled the issue before the comment was posted
	waits, adopts := newStore(t), newStore(t)
	for _, s := range []*kernel.Board{first, waits, adopts} {
		if _, err := Sync(t.Context(), s, Options{}, f); err != nil {
			t.Fatal(err)
		}
	}
	p, err := CreatePerson(t.Context(), first, NewPerson("", "dev", ""))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DoIssue(t.Context(), first, only(t, first).ID, NewComment(p.ID, "said here")); err != nil {
		t.Fatal(err)
	}
	if _, err := Sync(t.Context(), first, Options{}, f); err != nil {
		t.Fatal(err)
	}
	fcs := f.All()[0].Comments
	if len(fcs) != 1 || !strings.Contains(fcs[0].Body, "git-board comment ") {
		t.Fatalf("forge comments %+v; want git-board's, marked", fcs)
	}
	writes := len(f.Writes())

	// a lost board, pulled again with no option: the issue and the comment
	lost := newStore(t)
	for range 2 {
		if _, err := Sync(t.Context(), lost, Options{}, f); err != nil {
			t.Fatal(err)
		}
	}
	if got := only(t, lost); len(got.Comments) != 1 || !strings.Contains(got.Comments[0].Body, "said here") {
		t.Fatalf("pulled %+v; want the issue and git-board's comment", got)
	}

	if _, err := Sync(t.Context(), waits, Options{AdoptBefore: fcs[0].Time}, f); err != nil {
		t.Fatal(err)
	}
	if got := only(t, waits); len(got.Comments) != 0 {
		t.Fatalf("comments %+v; want none at the mark's own second", got.Comments)
	}
	for range 2 {
		if _, err := Sync(t.Context(), adopts, Options{AdoptBefore: fcs[0].Time + 1}, f); err != nil {
			t.Fatal(err)
		}
	}
	if got := only(t, adopts); len(got.Comments) != 1 || !strings.Contains(got.Comments[0].Body, "said here") {
		t.Fatalf("comments %+v; want the marked one, once", got.Comments)
	}
	if w := f.Writes()[writes:]; len(w) != 0 {
		t.Fatalf("forge writes %+v; want nothing sent back", w)
	}
}

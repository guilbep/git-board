package github

import (
	"testing"

	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/fake"
	"github.com/guilbep/git-board/forge/forgetest"
)

// The suite, over the fake served as GitHub.
func TestConformance(t *testing.T) {
	t.Parallel()
	forgetest.Run(t, func(t *testing.T, f *fake.Forge) forge.Forge { return newHub(t, f).adapter(t) })
}

// The suite again, where GraphQL is refused: REST alone, which
// does not tell when a text was edited.
func TestConformanceNoGraphQL(t *testing.T) {
	t.Parallel()
	forgetest.RunUntimed(t, func(t *testing.T, f *fake.Forge) forge.Forge {
		h := newHub(t, f)
		h.noGraphQL = true
		return h.adapter(t)
	})
}

// Refused once, GraphQL is not asked again. A few issues are read one by one,
// many from the repository's list, and both say when a title changed; the body
// has the issue's own time.
func TestTimesWithoutGraphQL(t *testing.T) {
	t.Parallel()
	for n, reads := range map[int]int{2: 4, 150: 2} {
		f := fake.New("o/r")
		h := newHub(t, f)
		h.noGraphQL = true
		x := h.adapter(t)
		for range n {
			is := f.Add(forge.Issue{Author: forge.Account{ID: "7", Login: "ann"}, Title: "One", Status: "open", Created: 1_700_000_000})
			f.Edit(is.Number, func(fi *forge.Issue) {
				fi.Title, fi.Updated = "Two", fi.Created+900
				fi.Changed = map[string]int64{"title": fi.Created + 500}
			})
		}
		for range 2 {
			got, err := x.Issues(t.Context(), 0)
			if err != nil || len(got) != n {
				t.Fatalf("%d issues: %d, %v", n, len(got), err)
			}
			is := got[n-1]
			if c := is.Changed; c["title"] != is.Created+500 || c["body"] != is.Updated || c["status"] != is.Created {
				t.Errorf("%d issues: changed %v, made at %d", n, c, is.Created)
			}
		}
		if h.hits["POST /graphql"] != 1 || h.eventReads != reads {
			t.Errorf("%d issues: GraphQL asked %d times, events %d", n, h.hits["POST /graphql"], h.eventReads)
		}
	}
}

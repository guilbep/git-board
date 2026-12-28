package view_test

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"

	"github.com/guilbep/git-board/kernel"
	"github.com/guilbep/git-board/store/mem"
	"github.com/guilbep/git-board/view"
)

type note struct{ Text string }

var notes = kernel.Define(kernel.Spec[note, note]{
	Name: "note", Rev: 1,
	New:   func(kernel.ID) note { return note{} },
	Apply: func(n *note, e kernel.Entry) error { return json.Unmarshal(e.Data, n) },
	Index: func(n *note) kernel.Doc[note] {
		return kernel.Doc[note]{Row: *n, Texts: []kernel.Text{{Field: "body", Body: n.Text}}}
	},
})

// A board that did not move answers a text from the words it remembers, and
// finds what it finds without them: also nothing.
func TestStillWords(t *testing.T) {
	t.Parallel()
	v, err := view.Open(ctx, filepath.Join(t.TempDir(), "view.db"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := kernel.Open(ctx, mem.New(t.TempDir()), v, notes)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { b.Close() })
	write := func(text string) {
		data, _ := json.Marshal(note{text})
		if _, err := notes.Create(ctx, b, "", kernel.Op{Kind: "write", Author: "a", Time: 1, Data: data}); err != nil {
			t.Fatal(err)
		}
	}
	for _, s := range []string{"The legend of the map", "Le café est fermé", "snake_case and kebab-case", "Straße 12", "v1.4.20"} {
		write(s)
	}
	same := func(texts ...string) {
		t.Helper()
		for _, text := range texts {
			want, err := notes.Match(ctx, b, kernel.Query{Text: text})
			if err != nil {
				t.Fatal(err)
			}
			for range 2 { // the words read, then known
				got, err := notes.Match(b.Still(ctx, notes), b, kernel.Query{Text: text})
				if err != nil {
					t.Fatal(err)
				}
				slices.Sort(got)
				slices.Sort(want)
				if !slices.Equal(got, want) {
					t.Errorf("%q: %v, want %v", text, got, want)
				}
			}
		}
	}
	same("leg", "LEGEND map", "egend", "none", "cafe", "café", "ferme", "snake_ca", "case", "kebab-case", "kebab-none", "straße", "strasse", "1.4", "v1.4.2", "…", "", "legend none")
	write("a new word: zebra")
	same("zebra", "leg", "none")
}

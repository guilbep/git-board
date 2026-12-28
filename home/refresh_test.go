package home

import (
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guilbep/git-board/app"
)

// A refresh asks each forge repository once, and fetches only a board that
// moved on either side. A forge that doesn't answer that question is asked by
// git, as before.
func TestRefreshFetchesWhatMoved(t *testing.T) {
	t.Parallel()
	ctx, root := t.Context(), t.TempDir()
	f := newLab(t, "github")
	one := f.add("lab/one", func(b *app.Board) { issue(t, b, "First") })
	f.add("lab/two", func(b *app.Board) { issue(t, b, "Second") })
	f.add("lab/plain", nil)
	h := homeAt(t, root)
	f.addTo(h)
	refresh := func(when, want string) {
		t.Helper()
		f.mu.Lock()
		f.asked = nil
		f.mu.Unlock()
		got, err := h.Refresh(ctx, "", nil)
		if err != nil || len(got) != 1 {
			t.Fatalf("%s: %+v, %v", when, got, err)
		}
		fetched := map[string]bool{}
		f.mu.Lock()
		for _, a := range f.asked {
			if name, ok := strings.CutSuffix(a, ".git/info/refs?service=git-upload-pack"); ok {
				fetched[strings.TrimPrefix(name, "GET /lab/")] = true
			}
		}
		f.mu.Unlock()
		same(t, when, fmt.Sprintf("%d moved, %d failed, fetched %v", got[0].Moved, got[0].Failed, fetched), want)
	}
	write := func(dir, title string) {
		t.Helper()
		b, err := app.Open(ctx, dir, app.Options{Who: true})
		if err != nil {
			t.Fatal(err)
		}
		defer b.Close()
		if err := person(ctx, b); err != nil {
			t.Fatal(err)
		}
		issue(t, b, title)
	}
	refresh("the first", "2 moved, 0 failed, fetched map[one:true plain:true two:true]")
	refresh("nothing new", "0 moved, 0 failed, fetched map[]")

	write(one, "Third")
	f.send(one, "lab/one")
	refresh("new on the forge", "1 moved, 0 failed, fetched map[one:true]")
	refresh("nothing new again", "0 moved, 0 failed, fetched map[]")

	write(filepath.Join(root, f.host, "lab", "two"), "Only here")
	refresh("new here", "0 moved, 0 failed, fetched map[two:true]")
	refresh("looked at", "0 moved, 0 failed, fetched map[]")

	// protocol 2 without its first question is refused, or its answer cut
	for _, answer := range []string{"", "000", "003d" + strings.Repeat("a", 20)} {
		f.answer(func(w http.ResponseWriter, r *http.Request) bool {
			if !strings.HasSuffix(r.URL.Path, "/git-upload-pack") || r.ContentLength < 0 || r.Header.Get("User-Agent") != "Go-http-client/1.1" {
				return false
			}
			fmt.Fprint(w, answer)
			return true
		})
		refresh(fmt.Sprintf("the answer %q", answer), "0 moved, 0 failed, fetched map[one:true two:true]")
	}
	f.answer(nil)
	same(t, "the rows", f.rowsOf(h), `HOST/lab/one | read, 2 open |
HOST/lab/plain | no-board, 0 open | no board on its forge
HOST/lab/two | read, 2 open |`)
}

package home

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/forge"
)

// One question for all the boards of an organization, and nothing before it:
// each board is looked at, and after the yes gets back what its look showed.
func TestSyncAll(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in program is a shell script")
	}
	t.Parallel()
	ctx, root := t.Context(), t.TempDir()
	f := newLab(t, "github")
	for _, name := range []string{"quiet", "sends", "broken", "old"} {
		f.add("lab/"+name, func(b *app.Board) { issue(t, b, "Of "+name) })
	}
	f.add("lab/plain", nil)
	h := homeAt(t, root)
	f.addTo(h)
	if _, err := h.Refresh(ctx, "", nil); err != nil {
		t.Fatal(err)
	}
	f.change(func(r []forge.Repository) { r[3].Archived = true })
	if _, err := h.Refresh(ctx, "", nil); err != nil {
		t.Fatal(err)
	}
	// git board sync, as home calls it: it notes what it is asked
	notes := t.TempDir()
	h.o.Program = filepath.Join(notes, "git-board")
	write(t, h.o.Program, `#!/bin/sh
name=$(basename "$PWD")
echo "$name $* $(cat) $GIT_BOARD_NO_PROMPT" >> "`+notes+`/$1$2"
case "$name$2" in
broken--look) echo "a warning" >&2; echo "error: no login for it" >&2; echo "hint: log in" >&2; exit 1;;
sends--look) echo '{"sends":true,"lines":["  gh: public, everyone can read it"],"details":["  a comment"],"promise":"cHJvbWlzZQ=="}';;
*--look) echo '{"sends":false,"lines":[],"details":[],"promise":"bm9uZQ=="}';;
sends*) echo '["1 newer change waits"]';;
*) echo '[]';;
esac
`)
	if err := os.Chmod(h.o.Program, 0o700); err != nil {
		t.Fatal(err)
	}
	asked := func(how string) string {
		data, _ := os.ReadFile(filepath.Join(notes, "sync"+how))
		lines := strings.Split(strings.TrimSpace(string(data)), "\n")
		return strings.Join(slices.Sorted(slices.Values(lines)), "\n")
	}
	place := f.host + "/lab"
	s, err := h.LookAtSync(ctx, place, nil)
	if err != nil {
		t.Fatal(err)
	}
	same(t, "says", s.Says(), "This syncs 2 boards of "+place+" with git, both ways: what is new there comes here, and your changes go to everyone who can read the repository. 1 of them also writes on the issues of a forge, as listed. 1 board could not be looked at: left as it is. 1 is left out: archived, or not kept in git.")
	same(t, "fails", strings.Join(s.Failed, "\n"), place+"/broken: no login for it")
	if len(s.Sends) != 1 || s.Sends[0].Repository != place+"/sends" || len(s.Sends[0].Lines) != 1 || len(s.Sends[0].Details) != 1 {
		t.Errorf("sends: %+v", s.Sends)
	}
	same(t, "looked at", asked("--look"), "broken sync --look  1\nquiet sync --look  1\nsends sync --look  1")
	same(t, "synced before the yes", asked("--as-looked"), "")
	said, err := h.SyncAll(ctx, s, nil)
	if err != nil {
		t.Fatal(err)
	}
	same(t, "notes", strings.Join(said, "\n"), place+"/sends: 1 newer change waits")
	same(t, "synced", asked("--as-looked"), "quiet sync --as-looked none 1\nsends sync --as-looked promise 1")
	if _, err := h.LookAtSync(ctx, "github.com/elsewhere", nil); err == nil {
		t.Error("an organization that nobody added")
	}
}

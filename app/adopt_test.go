package app

import (
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/guilbep/git-board/forge"
)

// A board adopts the forge issues marked for ids it no longer has only
// after a start-over, and only when it syncs one forge: the time is its
// reset mark's.
func TestAdoptBeforeIsTheResetMark(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "repo")
	if out, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	b, err := Open(t.Context(), dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { b.Close() })
	b.Config.Forges.Discover = false
	one := []forge.Table{{Name: "gh", Sync: true}, {Name: "off"}}
	b.Config.Forges.List = one
	if got := b.adoptBefore(t.Context()); got != 0 {
		t.Fatalf("no mark: %d, want 0", got)
	}
	if err := b.writeResetMark(t.Context()); err != nil {
		t.Fatal(err)
	}
	h, err := b.ref(t.Context(), resetRef)
	if err != nil || h == "" {
		t.Fatalf("mark %q: %v", h, err)
	}
	want := b.markTime(t.Context(), h).Unix()
	if got := b.adoptBefore(t.Context()); got != want || got <= 0 {
		t.Fatalf("one forge: %d, want the mark's time %d", got, want)
	}
	for _, list := range [][]forge.Table{nil, {{Name: "gh", Sync: true}, {Name: "gl", Sync: true}}} {
		b.Config.Forges.List = list
		if got := b.adoptBefore(t.Context()); got != 0 {
			t.Fatalf("forges %v: %d, want 0", list, got)
		}
	}
}

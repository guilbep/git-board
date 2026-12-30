package app

import (
	"context"
	"strings"
	"testing"

	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/fake"
)

// The code goes to no copy that more people read than origin, or whose
// readers nobody can tell. It swaps OpenForge, so it stays serial.
func TestTheCodeGoesToNoWiderCopy(t *testing.T) {
	dir := t.TempDir()
	gitT(t, dir, "init", "-q")
	gitT(t, dir, "remote", "add", "origin", "https://github.com/o/r")
	gitT(t, dir, "remote", "add", "copy", "https://gitlab.com/o/r")
	gitT(t, dir, "remote", "add", "disk", t.TempDir())
	b, err := Open(t.Context(), dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { b.Close() })
	seen := map[string]forge.Visibility{}
	was := OpenForge
	t.Cleanup(func() { OpenForge = was })
	OpenForge = func(_ context.Context, f forge.Table) (forge.Forge, error) {
		x := fake.New(f.Host + "/" + f.Project)
		x.SetVisibility(seen[f.Host])
		return x, nil
	}
	for _, c := range []struct {
		origin, copy forge.Visibility
		goes         bool
	}{
		{forge.Private, forge.Private, true},
		{forge.Public, forge.Public, true},
		{forge.Public, forge.Private, true},
		{forge.Private, forge.Public, false},
		{forge.Private, forge.Internal, false},
		{forge.Private, "", false},
		{"", forge.Public, false},
	} {
		seen["github.com"], seen["gitlab.com"] = c.origin, c.copy
		if why := b.whyNoCode(t.Context(), "copy"); (why == "") != c.goes {
			t.Errorf("origin %q, the copy %q: %q", c.origin, c.copy, why)
		}
	}
	if why := b.whyNoCode(t.Context(), "disk"); strings.TrimSpace(why) != "" {
		t.Errorf("a disk of one's own: %s", why)
	}
}

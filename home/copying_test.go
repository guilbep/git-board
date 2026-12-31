package home

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/guilbep/git-board/app"
)

// Copies of many repositories: each is made by the clone's own command, two of
// one name get a name each, and one that fails holds no other up.
func TestMakeCopies(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in program is a shell script")
	}
	t.Parallel()
	ctx, root := t.Context(), t.TempDir()
	clone := func(dir, origin string) string {
		at := filepath.Join(root, dir)
		if err := os.MkdirAll(at, 0o700); err != nil {
			t.Fatal(err)
		}
		git(t, at, "init", "-q")
		git(t, at, "remote", "add", "origin", origin)
		return at
	}
	clone("a/maps", "https://github.com/lab-a/maps.git")
	clone("b/maps", "https://github.com/lab-b/maps.git")
	clone("bad", "https://github.com/lab-a/bad.git")
	clone("there", "git@gitlab.com:lab-a/there.git")
	has := clone("has", "https://github.com/lab-a/has.git")
	write(t, filepath.Join(has, ".git/board", app.CopiesFile), `{"https://gitlab.com/ana/has.git":{"sent_at":"2026-12-30T10:00:00Z"},"/mnt/has.git":{"sent_at":"2026-12-29T10:00:00Z","problem":"not there"}}`)
	git(t, clone("empty", "https://github.com/lab-a/empty.git"), "config", "board.copy", "/mnt/empty.git")
	h := homeAt(t, root)
	rows, err := h.Look(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	var wants []string
	for _, r := range rows.Repositories {
		if r.Wants("gitlab.com") {
			wants = append(wants, r.Path)
		}
		if c := r.Copied; (c != nil) != (r.Path == "has" || r.Path == "empty") {
			t.Errorf("%s: copied %+v", r.Path, c)
		} else if r.Path == "empty" && !c.SentAt.IsZero() {
			t.Errorf("one never filled: %+v", c)
		} else if r.Path == "has" && (c.Copies != 2 || c.Problem != "not there" || c.SentAt.Day() != 30) {
			t.Errorf("copied: %+v", c)
		}
	}
	slices.Sort(wants)
	same(t, "wants a copy", strings.Join(wants, " "), "a/maps b/maps bad")

	notes := t.TempDir()
	h.o.Program = filepath.Join(notes, "git-board")
	write(t, h.o.Program, `#!/bin/sh
echo "$(basename "$PWD") $*" >> "`+notes+`/asked"
case "$PWD" in *bad) echo "error: no room there" >&2; exit 1;; esac
`)
	if err := os.Chmod(h.o.Program, 0o700); err != nil {
		t.Fatal(err)
	}
	asked := func() string {
		data, _ := os.ReadFile(filepath.Join(notes, "asked"))
		_ = os.Remove(filepath.Join(notes, "asked"))
		return strings.Join(slices.Sorted(strings.SplitSeq(strings.TrimSpace(string(data)), "\n")), "\n")
	}
	err = h.MakeCopies(ctx, "gitlab.com", "gitlab", wants, nil)
	if err == nil || err.Error() != "1 repository not copied. bad: no room there" {
		t.Errorf("one that fails: %v", err)
	}
	same(t, "asked", asked(), `bad copy add gitlab.com --kind gitlab --yes
maps copy add gitlab.com --kind gitlab --yes --name lab-a-maps
maps copy add gitlab.com --kind gitlab --yes --name lab-b-maps`)
	if err := h.MakeCopies(ctx, "", "", []string{"has"}, nil); err != nil {
		t.Error(err)
	}
	same(t, "filled", asked(), "has copy fill")
	for _, p := range []string{"there", "nowhere"} {
		if err := h.MakeCopies(ctx, "gitlab.com", "gitlab", []string{"a/maps", p}, nil); err == nil {
			t.Errorf("%s: copied", p)
		}
	}
	same(t, "nothing ran", asked(), "")
}

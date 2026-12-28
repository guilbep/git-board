package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guilbep/git-board/domain/issues/issuesync"
)

// What a repository holds is not of the person who opens it: a link in it that
// leads to one of their files is not written through.
func TestLinkOutOfTheRepository(t *testing.T) {
	t.Parallel()
	links := func(t *testing.T, md bool) (dir, mine string, b *Board) {
		dir, mine = t.TempDir(), filepath.Join(t.TempDir(), "profile")
		if err := os.WriteFile(mine, []byte("mine"), 0o644); err != nil {
			t.Fatal(err)
		}
		args := [][]string{{"init", "-q"}, {"config", "user.email", "ann@example.com"}, {"config", "user.name", "Ann"}}
		if md {
			args = append(args, []string{"config", "board.datastore", "markdown:issues"})
		}
		for _, a := range args {
			if out, err := exec.Command("git", append([]string{"-C", dir}, a...)...).CombinedOutput(); err != nil {
				t.Fatalf("%v %s", err, out)
			}
		}
		b, err := Open(t.Context(), dir, Options{})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { b.Close() })
		return dir, mine, b
	}
	link := func(t *testing.T, to, at string) {
		if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(to, at); err != nil {
			t.Skip("no links here: ", err)
		}
	}
	create := func(t *testing.T, b *Board) (id string) {
		me, err := b.People.New(t.Context(), "ann", "ann@example.com")
		if err != nil {
			t.Fatal(err)
		}
		is, err := issuesync.CreateIssue(t.Context(), b.Kernel, issuesync.NewCreate(string(me.ID), "Here", "theirs"))
		if err != nil {
			t.Fatal(err)
		}
		return is.ID
	}
	untouched := func(t *testing.T, mine string) {
		t.Helper()
		if data, _ := os.ReadFile(mine); string(data) != "mine" {
			t.Errorf("their file was written: %.60q", data)
		}
	}
	t.Run("export", func(t *testing.T) {
		t.Parallel()
		dir, mine, b := links(t, false)
		create(t, b)
		at := filepath.Join(dir, "docs")
		names, err := b.ExportMarkdown(t.Context(), at)
		if err != nil || len(names) != 1 {
			t.Fatal(names, err)
		}
		if err := os.Remove(filepath.Join(at, names[0])); err != nil {
			t.Fatal(err)
		}
		link(t, mine, filepath.Join(at, names[0]))
		if _, err := b.ExportMarkdown(t.Context(), at); err == nil || !strings.Contains(err.Error(), "may lead out") {
			t.Errorf("it says %v", err)
		}
		untouched(t, mine)
	})
	t.Run("a board of files", func(t *testing.T) {
		t.Parallel()
		dir, mine, b := links(t, true)
		id := create(t, b)
		link(t, mine, filepath.Join(dir, "issues", id[:7]+"-here.md"))
		if err := b.Files.Render(t.Context()); err == nil || !strings.Contains(err.Error(), "may lead out") {
			t.Errorf("it says %v", err)
		}
		untouched(t, mine)
	})
	t.Run("signers", func(t *testing.T) {
		t.Parallel()
		dir, mine, b := links(t, false)
		link(t, filepath.Dir(mine), filepath.Join(dir, "keys"))
		if err := b.writeSigners("keys/profile", []byte("theirs")); err == nil {
			t.Error("no error")
		}
		untouched(t, mine)
	})
}

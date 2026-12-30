package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/guilbep/git-board/domain/issues/issuesync"
)

// A sync asks the remote once, and connects again only to send. What
// another clone sent in between still arrives.
func TestAnExchangeConnectsOnce(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the counter is a shell script")
	}
	tmp := t.TempDir()
	origin, count := filepath.Join(tmp, "origin.git"), filepath.Join(tmp, "count")
	run := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init", "-q", "--bare", origin)
	script := filepath.Join(tmp, "counted")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho x >> '"+count+"'\nexec git \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	open := func(name string) *Board {
		dir := filepath.Join(tmp, name)
		run("clone", "-q", origin, dir)
		run("-C", dir, "config", "remote.origin.uploadpack", script+" upload-pack")
		run("-C", dir, "config", "remote.origin.receivepack", script+" receive-pack")
		b, err := Open(t.Context(), dir, Options{})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { b.Close() })
		return b
	}
	sync := func(b *Board, want int) {
		t.Helper()
		os.Remove(count)
		if err := b.SyncWhole(t.Context(), Whole{Remote: "origin"}); err != nil {
			t.Fatal(err)
		}
		data, _ := os.ReadFile(count)
		if got := strings.Count(string(data), "x"); got != want {
			t.Errorf("%d connections, want %d", got, want)
		}
	}
	create := func(b *Board, title string) {
		t.Helper()
		if _, err := issuesync.CreateIssue(t.Context(), b.Kernel, issuesync.NewCreate("a", title, "")); err != nil {
			t.Fatal(err)
		}
	}
	heads := func(b *Board) int {
		t.Helper()
		h, err := b.Kernel.Store().Heads(t.Context(), "issue")
		if err != nil {
			t.Fatal(err)
		}
		return len(h)
	}
	a, b := open("a"), open("b")
	create(a, "One")
	sync(a, 2)
	sync(a, 1) // nothing to send
	create(b, "Two")
	sync(b, 2)
	sync(a, 1)
	if heads(a) != 2 || heads(b) != 2 {
		t.Errorf("a has %d issues, b %d", heads(a), heads(b))
	}
}

// Another clone pushes at the moment this one does, twice: the sync pulls
// and pushes again, and both have every comment.
func TestASyncGoesOnWhenOriginMoves(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the hook is a shell script")
	}
	tmp := t.TempDir()
	run := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return string(out)
	}
	origin := filepath.Join(tmp, "origin.git")
	run("init", "-q", "--bare", origin)
	open := func(name string) *Board {
		dir := filepath.Join(tmp, name)
		run("clone", "-q", origin, dir)
		b, err := Open(t.Context(), dir, Options{})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { b.Close() })
		return b
	}
	sync := func(b *Board) {
		t.Helper()
		if err := b.SyncWhole(t.Context(), Whole{Remote: "origin"}); err != nil {
			t.Fatal(err)
		}
	}
	a, b := open("a"), open("b")
	is, err := issuesync.CreateIssue(t.Context(), a.Kernel, issuesync.NewCreate("a", "One", ""))
	if err != nil {
		t.Fatal(err)
	}
	comment := func(b *Board, text string) {
		t.Helper()
		if _, err := issuesync.DoIssue(t.Context(), b.Kernel, is.ID, issuesync.NewComment("a", text)); err != nil {
			t.Fatal(err)
		}
	}
	sync(a)
	sync(b)
	ref := "refs/board/issue/" + is.ID
	var moves []string
	for _, text := range []string{"first of a", "second of a"} {
		comment(a, text)
		moves = append(moves, strings.TrimSpace(run("-C", a.Dir, "rev-parse", ref)))
	}
	run("-C", a.Dir, "push", "-q", origin, moves[1]+":refs/kept/a") // its objects
	hook := "#!/bin/sh\ncat >/dev/null\n"
	for _, m := range moves {
		hook += "[ -e '" + tmp + "/" + m + "' ] || { touch '" + tmp + "/" + m + "'; git --git-dir='" + origin + "' update-ref " + ref + " " + m + "; exit 0; }\n"
	}
	if err := os.WriteFile(filepath.Join(b.Dir, ".git", "hooks", "pre-push"), []byte(hook), 0o755); err != nil {
		t.Fatal(err)
	}
	comment(b, "of b")
	sync(b)
	sync(a)
	for name, x := range map[string]*Board{"a": a, "b": b} {
		if _, err := os.Stat(filepath.Join(tmp, moves[1])); err != nil {
			t.Fatal("origin did not move twice")
		}
		if h := strings.TrimSpace(run("-C", x.Dir, "rev-parse", ref)); h != strings.TrimSpace(run("--git-dir", origin, "rev-parse", ref)) {
			t.Errorf("%s is at %s, not origin's", name, h)
		}
		if n := strings.Count(run("-C", x.Dir, "log", "--format=%H", ref), "\n"); n < 5 {
			t.Errorf("%s has %d commits of the issue", name, n)
		}
	}
}

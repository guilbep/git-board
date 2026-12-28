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

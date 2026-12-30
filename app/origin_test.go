package app

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/domain/issues/issuesync"
)

// Two clones number their issues through origin's counter: a push numbers
// what origin then has, a pull takes the numbers.
func TestNumbersThroughOrigin(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	origin := filepath.Join(t.TempDir(), "origin.git")
	if out, err := exec.Command("git", "init", "-q", "--bare", origin).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	open := func() *Board {
		dir := filepath.Join(t.TempDir(), "clone")
		if out, err := exec.Command("git", "clone", "-q", origin, dir).CombinedOutput(); err != nil {
			t.Fatalf("git clone: %v\n%s", err, out)
		}
		b, err := Open(t.Context(), dir, Options{})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { b.Close() })
		return b
	}
	numbers := func(b *Board) map[string]string {
		t.Helper()
		list, err := b.Issues.List(t.Context(), issues.ListReq{})
		if err != nil {
			t.Fatal(err)
		}
		m := map[string]string{}
		for _, is := range list {
			m[is.Title] = is.Number
		}
		return m
	}
	a, b := open(), open()
	if where, err := a.InitNumbers(t.Context(), "GB", 10); err != nil || where != "on origin" {
		t.Fatalf("init: %q, %v", where, err)
	}
	if _, err := b.InitNumbers(t.Context(), "XY", 1); err == nil {
		t.Fatal("a second start")
	}
	if _, err := issuesync.CreateIssue(t.Context(), a.Kernel, issuesync.NewCreate("a", "One", "")); err != nil {
		t.Fatal(err)
	}
	if got := numbers(a)["One"]; got != "" {
		t.Fatalf("numbered before its push: %q", got)
	}
	stands := func(b *Board, want Numbers) {
		t.Helper()
		if got, err := b.Numbers(t.Context()); err != nil || got != want {
			t.Fatalf("the numbers stand at %+v, %v; want %+v", got, err, want)
		}
	}
	stands(a, Numbers{On: true, Prefix: "GB", Start: 10, Next: 10, Unpushed: 1})
	if _, err := a.Push(t.Context(), "origin"); err != nil {
		t.Fatal(err)
	}
	if got := numbers(a)["One"]; got != "GB-10" {
		t.Fatalf("after the push: %q", got)
	}
	if _, err := b.Pull(t.Context(), "origin"); err != nil {
		t.Fatal(err)
	}
	if _, err := issuesync.CreateIssue(t.Context(), b.Kernel, issuesync.NewCreate("b", "Two", "")); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Push(t.Context(), "origin"); err != nil {
		t.Fatal(err)
	}
	if got := numbers(b); got["One"] != "GB-10" || got["Two"] != "GB-11" {
		t.Fatalf("b reads %v", got)
	}
	stands(b, Numbers{On: true, Prefix: "GB", Start: 10, Next: 12, Numbered: 2})
	if _, err := a.Pull(t.Context(), "origin"); err != nil {
		t.Fatal(err)
	}
	if got := numbers(a); got["Two"] != "GB-11" {
		t.Fatalf("a reads %v", got)
	}
}

// Numbering and the releases' push push to origin, so they refuse as a
// push does once origin started over: origin's counter stays where it is.
// A fetch and a check refuse too: their counts mean nothing then.
func TestNumbersRefuseAStartOver(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	origin := filepath.Join(t.TempDir(), "origin.git")
	if out, err := exec.Command("git", "init", "-q", "--bare", origin).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	open := func() *Board {
		dir := filepath.Join(t.TempDir(), "clone")
		if out, err := exec.Command("git", "clone", "-q", origin, dir).CombinedOutput(); err != nil {
			t.Fatalf("git clone: %v\n%s", err, out)
		}
		b, err := Open(t.Context(), dir, Options{})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { b.Close() })
		return b
	}
	a, b := open(), open()
	if _, err := issuesync.CreateIssue(t.Context(), a.Kernel, issuesync.NewCreate("a", "One", "")); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Push(t.Context(), "origin"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.InitNumbers(t.Context(), "GB", 1); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Pull(t.Context(), "origin"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.ResetHard(t.Context(), ""); err != nil {
		t.Fatal(err)
	}
	if _, err := a.PushPrune(t.Context(), "origin"); err != nil {
		t.Fatal(err)
	}
	seq := func() string {
		out, err := exec.Command("git", "-C", origin, "rev-parse", "refs/board/seq").CombinedOutput()
		if err != nil {
			t.Fatalf("rev-parse: %v\n%s", err, out)
		}
		return string(out)
	}
	before := seq()
	if _, err := b.Fetch(t.Context(), "origin"); !errors.Is(err, ErrStartedOver) {
		t.Fatalf("fetch: %v", err)
	}
	if err := b.SyncWhole(t.Context(), Whole{Remote: "origin", DryRun: true, NoProject: true}); !errors.Is(err, ErrStartedOver) {
		t.Fatalf("a check: %v", err)
	}
	// a new clone, empty, fetches and takes no mark: its pull does
	c := open()
	if _, err := c.Fetch(t.Context(), "origin"); err != nil {
		t.Fatalf("an empty clone's fetch: %v", err)
	}
	if h, err := c.ref(t.Context(), resetRef); err != nil || h != "" {
		t.Fatalf("an empty clone's fetch took the mark: %q, %v", h, err)
	}
	if n, err := b.Number(t.Context()); !errors.Is(err, ErrStartedOver) {
		t.Fatalf("numbers: %d, %v", n, err)
	}
	if seq() != before {
		t.Fatal("origin's counter moved")
	}
	if err := b.Book().Push(t.Context(), "origin"); !errors.Is(err, ErrStartedOver) {
		t.Fatalf("releases' push: %v", err)
	}
}

// The page's fetch on open (GB-42): a remote that does not answer fails
// within ProbeTimeout, never waited on. Not parallel: it sets ProbeTimeout.
func TestFetchQuietDoesNotWait(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	origin := filepath.Join(t.TempDir(), "origin.git")
	dir := filepath.Join(t.TempDir(), "clone")
	for _, args := range [][]string{{"init", "-q", "--bare", origin}, {"clone", "-q", origin, dir}} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	b, err := Open(t.Context(), dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { b.Close() })
	// origin answers after 30 s, and says it did: a host that hangs
	answered := filepath.Join(t.TempDir(), "answered")
	if out, err := exec.Command("git", "-C", dir, "config", "remote.origin.uploadpack", "sleep 30; : > '"+answered+"'; git-upload-pack").CombinedOutput(); err != nil {
		t.Fatalf("git config: %v\n%s", err, out)
	}
	was := ProbeTimeout
	ProbeTimeout = 300 * time.Millisecond
	t.Cleanup(func() { ProbeTimeout = was })
	if _, err := b.FetchQuiet(t.Context(), "origin"); err == nil || !strings.Contains(err.Error(), "no answer") {
		t.Fatalf("a quiet fetch of a remote that hangs = %v", err)
	}
	if _, err := os.Stat(answered); err == nil {
		t.Fatal("a quiet fetch waited for the answer")
	}
}

// A check's git step says what waits on the remote, in the page's words
// for a fetch: issues and release records to receive and to send (a
// release left behind went unsaid, 2026-12-04).
func TestCheckSaysWhatWaits(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	origin := filepath.Join(t.TempDir(), "origin.git")
	if out, err := exec.Command("git", "init", "-q", "--bare", origin).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	open := func() *Board {
		dir := filepath.Join(t.TempDir(), "clone")
		if out, err := exec.Command("git", "clone", "-q", origin, dir).CombinedOutput(); err != nil {
			t.Fatalf("git clone: %v\n%s", err, out)
		}
		b, err := Open(t.Context(), dir, Options{})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { b.Close() })
		return b
	}
	git := func(dir string, args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	// a release record, written as a raw ref
	record := func(dir, id string) {
		tree := git(dir, "hash-object", "-t", "tree", "-w", "/dev/null")
		git(dir, "update-ref", "refs/board/release/"+strings.Repeat(id, 40), git(dir, "commit-tree", tree, "-m", "record"))
	}
	a, b := open(), open()
	for _, title := range []string{"One", "Two"} {
		if _, err := issuesync.CreateIssue(t.Context(), a.Kernel, issuesync.NewCreate("a", title, "")); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := a.Push(t.Context(), "origin"); err != nil {
		t.Fatal(err)
	}
	record(origin, "a")
	if _, err := issuesync.CreateIssue(t.Context(), b.Kernel, issuesync.NewCreate("b", "Three", "")); err != nil {
		t.Fatal(err)
	}
	record(b.Dir, "b")
	var pull string
	err := b.SyncWhole(t.Context(), Whole{Remote: "origin", DryRun: true, NoProject: true, Step: func(name, state, note string) {
		if name == StepPull && state == "done" {
			pull = note
		}
	}})
	if err != nil {
		t.Fatal(err)
	}
	if want := "1 issue to send · 2 to receive; 1 release record to send · 1 to receive"; !strings.HasPrefix(pull, want) {
		t.Fatalf("the check's git step = %q, want %q first", pull, want)
	}
	if _, err := b.Pull(t.Context(), "origin"); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Push(t.Context(), "origin"); err != nil {
		t.Fatal(err)
	}
	pull = ""
	if err := b.SyncWhole(t.Context(), Whole{Remote: "origin", DryRun: true, NoProject: true, Step: func(name, state, note string) {
		if name == StepPull && state == "done" {
			pull = note
		}
	}}); err != nil {
		t.Fatal(err)
	}
	if pull != "" {
		t.Fatalf("the check's git step once pulled and pushed = %q", pull)
	}
}

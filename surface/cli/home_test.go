package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/tools/boardgen"
)

// homeArgs are the arguments of a process that TestHomeLs starts: home
// keeps every git of its process from writing, which the other tests here
// need.
const homeArgs = "GIT_BOARD_TEST_HOME_ARGS"

// home ls prints the lists, outside any repository, and answers 0 beside a
// broken one. A title does not reach the terminal as it is.
func TestHomeLs(t *testing.T) {
	if args := os.Getenv(homeArgs); args != "" {
		os.Setenv("GIT_BOARD_DATASTORE", "postgres://127.0.0.1:1/x") // for one board, not for all: ignored
		os.Exit(Main(context.Background(), strings.Split(args, "\n"), os.Stdout, os.Stderr))
	}
	t.Parallel()
	root, bin, cache := t.TempDir(), t.TempDir(), t.TempDir()
	app := filepath.Join(root, "lab", "app")
	b, err := boardgen.Git(t.Context(), app, boardgen.Options{Issues: 4, People: 2, Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", app}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v, %s", args, err, out)
		}
	}
	git("remote", "add", "origin", "git@github.com:lab/app.git")
	git("symbolic-ref", "HEAD", "refs/heads/fix/"+string(b.Issues[0])+"/1-x")
	git("-c", "user.name=ana\x1b[31m", "commit", "-q", "--allow-empty", "--date", "2026-01-02T12:00:00", "-m", "red \x1b[31m\u202e\u009b text\n\nAgent: coder")
	if err := os.MkdirAll(filepath.Join(root, "bad", ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	real, err := filepath.EvalSymlinks(app)
	if err != nil {
		t.Fatal(err)
	}
	// a tmux with a pane in the clone
	if err := os.WriteFile(filepath.Join(bin, "tmux"), []byte("#!/bin/sh\necho '"+real+"/docs'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) (string, int) {
		t.Helper()
		cmd := exec.Command(os.Args[0], "-test.run", "^TestHomeLs$")
		cmd.Dir = root
		cmd.Env = append(os.Environ(), homeArgs+"="+strings.Join(args, "\n"), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
			"XDG_CACHE_HOME="+cache, "HOME="+cache, "TZ=UTC", "GIT_DIR=/nowhere")
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()
		if ee := (*exec.ExitError)(nil); err != nil && !errors.As(err, &ee) {
			t.Fatal(err)
		}
		return stdout.String() + stderr.String(), cmd.ProcessState.ExitCode()
	}
	got, code := run("home", "ls")
	for re, name := range map[string]string{`20\d\d-\d\d-\d\d`: "<day>", `[0-9a-f]{40}`: "<id>", `#[0-9a-f]{7,39}\b`: "#<short>"} {
		got = regexp.MustCompile(re).ReplaceAllString(got, name)
	}
	want := `Waits for you
  github.com/lab/app#<short>  admin board missing comment  1/7 Intent  since <day>  move the status to ready

Waits for anyone
  github.com/lab/app#<short>  broken page cache double  7/7 Verify  since <day>  sign off qa

At work
  github.com/lab/app#<short>  broken page cache double  7/7 Verify  fix/<id>/1-x  coder, terminal open  <day> red [31m text

Repositories
  bad      broken: its git directory has no HEAD
  lab/app  3 open, 1 for you, 1 for anyone

From this computer, without pull requests.
`
	if code != 0 || got != want {
		t.Errorf("exit %d:\n%s\nwant:\n%s", code, got, want)
	}
	var rows struct {
		Waits []struct {
			Address string
			Yours   bool
		}
		Repositories []struct{ Path, State string }
	}
	if got, code := run("home", "ls", root, "--json"); code != 0 || json.Unmarshal([]byte(got), &rows) != nil || len(rows.Waits) != 2 || !rows.Waits[0].Yours || len(rows.Repositories) != 2 {
		t.Errorf("--json, exit %d: %s", code, got)
	}
	for _, c := range []struct {
		args []string
		code int
		has  string
	}{
		{[]string{"search", "is:open", "-L", "1"}, 0, "2 more: --limit 0 prints all\nnot searched: bad: its git directory has no HEAD\n"},
		{[]string{"search", "nowhere to be found"}, 0, "No issue matches.\n"},
		{[]string{"search", "repo:"}, 1, "repo: a folder of the list"},
		{[]string{"show", "lab/app#" + string(b.Issues[0])}, 0, "\naddress:   github.com/lab/app#"},
		{[]string{"show", "github.com/lab/app#1f1f1f1"}, 3, "not found"},
		{[]string{"show", "12"}, 3, "full address"},
		{[]string{"news"}, 0, "Nothing new for you.\n"},
		{[]string{"read", "--all"}, 0, "0 marked as read\n"},
		{[]string{"read", "lab/app#" + string(b.Issues[0])}, 0, "1 marked as read\n"},
		{[]string{"read"}, exitUsage, "name the issues"},
		{[]string{"settings"}, 0, "in the app"},
		{[]string{"settings", "--notifications", "maybe"}, exitUsage, "on or off"},
		{[]string{"settings", "--notifications", "off"}, 0, "git board home settings --notifications\n"},
		{[]string{"login", "git.example.org"}, exitUsage, "--kind"},
		{[]string{"add", "git.example.org/lab"}, exitUsage, "--kind"},
		{[]string{"add", "github.com/lab/../x"}, exitUsage, "name an organization"},
		{[]string{"refresh"}, 0, "No organization in this folder"},
		{[]string{"refresh", "github.com/lab"}, 3, "not one of this folder's organizations"},
		{[]string{"rm", "github.com/lab", "--yes"}, 3, "not one of this folder's organizations"},
		{[]string{"get", "github.com/lab/app"}, 3, "in no organization"},
	} {
		if got, code := run(append([]string{"home"}, c.args...)...); code != c.code || !strings.Contains(got, c.has) {
			t.Errorf("home %v: exit %d, %s; want %d with %q", c.args, code, got, c.code, c.has)
		}
	}
	if got := issues.Plain("a\n\tb\x1b[31m \u202ec\u009b"); got != "a\n\tb[31m c" {
		t.Errorf("a text for the terminal: %q", got)
	}
	if got, code := run("home", "ls", "nowhere"); code != exitUsage {
		t.Errorf("a folder that is not there: exit %d, %s", code, got)
	}
}

package home

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// change is a folder with one clone, lab/app, of an origin beside it.
type change struct {
	t    *testing.T
	h    *Home
	root string
	dir  string
	top  string
}

func newChange(t *testing.T, o Options) *change {
	t.Helper()
	top := t.TempDir()
	if real, err := filepath.EvalSymlinks(top); err == nil {
		top = real
	}
	c := &change{t: t, top: top, root: filepath.Join(top, "git"), dir: filepath.Join(top, "git", "lab", "app")}
	c.git(top, "init", "-q", "--bare", "-b", "main", "origin.git")
	c.git(top, "clone", "-q", "origin.git", c.dir)
	c.git(c.dir, "switch", "-q", "-c", "main")
	c.write("a.txt", "a")
	c.write(".gitignore", ".env\ncache/\n")
	c.git(c.dir, "add", "-A")
	c.git(c.dir, "commit", "-q", "-m", "one")
	c.git(c.dir, "push", "-q", "-u", "origin", "main")
	o.Folder, o.Cache = c.root, filepath.Join(top, "cache")
	h, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	// another test asks git to doubt who owns a folder
	h.Before = append(slices.Clip(h.Before), "GIT_TEST_ASSUME_DIFFERENT_OWNER=0")
	c.h = h
	c.look()
	return c
}

func (c *change) git(dir string, args ...string) string {
	c.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_ALLOW_PROTOCOL=file", "GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a@example.com", "GIT_COMMITTER_NAME=a", "GIT_COMMITTER_EMAIL=a@example.com")
	out, err := cmd.CombinedOutput()
	if err != nil {
		c.t.Fatalf("git %v: %v, %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (c *change) write(name, text string) {
	c.t.Helper()
	at := filepath.Join(c.dir, name)
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		c.t.Fatal(err)
	}
	if err := os.WriteFile(at, []byte(text), 0o644); err != nil {
		c.t.Fatal(err)
	}
}

func (c *change) look() {
	c.t.Helper()
	if _, err := c.h.Look(c.t.Context(), nil); err != nil {
		c.t.Fatal(err)
	}
}

// Each thing that is here alone stops the removal, and is named. All of it
// is still there after.
func TestDecloneRefuses(t *testing.T) {
	t.Parallel()
	for name, x := range map[string]struct {
		do   func(c *change)
		want string // "where: why", a part of it
	}{
		"a changed file": {func(c *change) { c.write("a.txt", "b") }, "1 file is not committed"},
		"a new file":     {func(c *change) { c.write("b.txt", "b") }, "1 file is not committed"},
		"a commit":       {func(c *change) { c.git(c.dir, "commit", "-q", "--allow-empty", "-m", "two") }, "main: 1 commit is not on origin"},
		"another branch": {func(c *change) {
			c.git(c.dir, "switch", "-q", "-c", "x/y")
			c.git(c.dir, "commit", "-q", "--allow-empty", "-m", "2")
			c.git(c.dir, "switch", "-q", "main")
		}, "x/y: 1 commit is not on origin"},
		"on no branch": {func(c *change) {
			c.git(c.dir, "switch", "-q", "--detach")
			c.git(c.dir, "commit", "-q", "--allow-empty", "-m", "2")
		}, "HEAD: 1 commit is not on origin"},
		"a stash":          {func(c *change) { c.write("a.txt", "b"); c.git(c.dir, "stash", "-q") }, "it has a stash"},
		"a tag":            {func(c *change) { c.git(c.dir, "tag", "v1") }, "v1: the tag is not on origin"},
		"notes":            {func(c *change) { c.git(c.dir, "notes", "add", "-m", "x") }, "refs/notes/commits: 1 commit is not on origin"},
		"a worktree":       {func(c *change) { c.git(c.dir, "worktree", "add", "-q", "-b", "w", c.dir+"-w") }, "app-w: a worktree is there"},
		"a hidden change":  {func(c *change) { c.git(c.dir, "update-index", "--assume-unchanged", "a.txt"); c.write("a.txt", "b") }, "told to skip the changes of a.txt"},
		"an ignored clone": {func(c *change) { c.git(c.dir, "init", "-q", "cache/other") }, "another repository is in it"},
		"a branch gone there": {func(c *change) {
			c.git(c.dir, "switch", "-q", "-c", "w")
			c.git(c.dir, "commit", "-q", "--allow-empty", "-m", "2")
			c.git(c.dir, "push", "-q", "origin", "w")
			c.git(filepath.Join(c.top, "origin.git"), "branch", "-D", "w")
		}, "w: 1 commit is not on origin"},
		"no origin":      {func(c *change) { c.git(c.dir, "remote", "remove", "origin") }, "it has no origin"},
		"an origin away": {func(c *change) { _ = os.Rename(filepath.Join(c.top, "origin.git"), filepath.Join(c.top, "x")) }, "its origin did not say"},
		"a merge":        {func(c *change) { c.write(".git/MERGE_HEAD", c.git(c.dir, "rev-parse", "HEAD")) }, "in the middle of something"},
		"submodules":     {func(c *change) { c.write(".git/modules/x/HEAD", "x") }, "it has submodules"},
		"a finding":      {func(c *change) { c.write(".git/git-board/findings.json", "{}") }, "git-board/findings.json, on this computer only"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newChange(t, Options{})
			x.do(c)
			c.look()
			got, err := c.h.Declone(t.Context(), "lab/app", true)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.ContainsFunc(got.Blocks, func(b Block) bool { return strings.Contains(b.Where+": "+b.Why, x.want) }) {
				t.Errorf("%+v, want %s", got.Blocks, x.want)
			}
			if _, err := os.Stat(filepath.Join(c.dir, "a.txt")); err != nil {
				t.Error("it was removed")
			}
		})
	}
}

// What is all on origin goes, and says before which ignored files go too.
func TestDeclone(t *testing.T) {
	t.Parallel()
	open := ""
	c := newChange(t, Options{Panes: func(context.Context) []string { return []string{open} }})
	c.write(".env", "password")
	c.write("cache/x", "x")
	c.git(c.dir, "tag", "v1")
	c.git(c.dir, "push", "-q", "origin", "v1")
	// origin is ahead: what is here is still all there
	other := filepath.Join(c.top, "other")
	c.git(c.top, "clone", "-q", "origin.git", other)
	c.git(other, "commit", "-q", "--allow-empty", "-m", "two")
	c.git(other, "push", "-q")
	was := c.git(c.dir, "for-each-ref")
	open = filepath.Join(c.dir, "cache")
	if got, err := c.h.Declone(t.Context(), "lab/app", true); err != nil || len(got.Blocks) != 1 || got.Blocks[0].Why != "a terminal is open there" {
		t.Fatalf("%+v, %v", got, err)
	}
	open = c.dir + "-2"
	got, err := c.h.Declone(t.Context(), "lab/app", false)
	if err != nil || len(got.Blocks) > 0 || !slices.Equal(got.Ignored, []string{".env", "cache/"}) {
		t.Fatalf("%+v, %v", got, err)
	}
	if _, err := os.Stat(c.dir); err != nil {
		t.Fatal("a look removed it")
	}
	if c.git(c.dir, "for-each-ref") != was {
		t.Error("a look moved a ref")
	}
	if got, err = c.h.Declone(t.Context(), "lab/app", true); err != nil || len(got.Blocks) > 0 {
		t.Fatalf("%+v, %v", got, err)
	}
	if left, _ := os.ReadDir(filepath.Join(c.root, "lab")); len(left) > 0 {
		t.Errorf("left: %v", left)
	}
	if _, err := c.h.Declone(t.Context(), ".", true); err == nil {
		t.Error("the folder itself")
	}
}

// A worktree is done when main has its commits and nothing else is in it.
func TestTidy(t *testing.T) {
	t.Parallel()
	c := newChange(t, Options{})
	at := func(name string) string { return c.dir + "-" + name }
	for _, name := range []string{"done", "changed", "ahead", "new"} {
		c.git(c.dir, "worktree", "add", "-q", "-b", name, at(name))
		if name != "new" {
			c.git(at(name), "commit", "-q", "--allow-empty", "-m", name)
		}
		if name != "ahead" && name != "new" {
			c.git(c.dir, "merge", "-q", "--no-ff", "-m", "merge "+name, name)
		}
	}
	c.git(c.dir, "push", "-q", "origin", "main")
	if err := os.WriteFile(filepath.Join(at("changed"), "b.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(at("done"), ".env"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	c.look()
	got, err := c.h.Tidy(t.Context(), nil)
	if err != nil || len(got) != 1 || got[0].Dir != at("done") || !slices.Equal(got[0].Ignored, []string{".env"}) {
		t.Fatalf("%+v, %v", got, err)
	}
	if got, err := c.h.Tidy(t.Context(), []string{at("changed"), at("ahead"), c.dir}); err == nil || len(got) > 0 {
		t.Errorf("removed %+v", got)
	}
	if got, err := c.h.Tidy(t.Context(), []string{at("done"), at("ahead")}); err != nil || len(got) != 1 {
		t.Errorf("%+v, %v", got, err)
	}
	if _, err := os.Stat(at("done")); err == nil {
		t.Error("it is still there")
	}
	if c.git(c.dir, "branch", "--list", "done") == "" {
		t.Error("its branch went")
	}
}

func TestRepositoryAt(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{
		"github.com/lab-a/maps":                         "github.com/lab-a/maps https://github.com/lab-a/maps.git",
		" https://github.com/lab-a/maps/tree/main/src ": "github.com/lab-a/maps https://github.com/lab-a/maps.git",
		"https://gitlab.epfl.ch/a/b/c/-/issues/3":       "gitlab.epfl.ch/a/b/c https://gitlab.epfl.ch/a/b/c.git",
		"git@github.com:lab-a/maps.git":                 "github.com/lab-a/maps git@github.com:lab-a/maps.git",
		"--upload-pack=x":                               "",
		"ext::sh -c x":                                  "",
		"github.com/lab-a":                              "",
		"https://github.com/../../etc":                  "",
		"github.com/lab-a/.git":                         "",
		"/etc/passwd":                                   "",
	} {
		at, url, err := repositoryAt(text)
		got := ""
		if err == nil {
			got = at.String() + " " + url
		}
		if got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
}

// A worktree with git alone, beside the clone, from origin's main branch.
func TestNewTree(t *testing.T) {
	t.Parallel()
	c := newChange(t, Options{})
	would, err := c.h.NewTree(t.Context(), "lab/app", "fix/28-read", false)
	if err != nil || would.Dir != c.dir+"-fix-28-read" || would.Terminal {
		t.Fatalf("%+v, %v", would, err)
	}
	if _, err := os.Stat(would.Dir); err == nil {
		t.Fatal("a look made it")
	}
	if _, err := c.h.NewTree(t.Context(), "lab/app", "fix/28-read", true); err != nil {
		t.Fatal(err)
	}
	if got := c.git(would.Dir, "branch", "--show-current"); got != "fix/28-read" {
		t.Error(got)
	}
	c.look()
	for _, bad := range []string{"fix/28-read", "--force", "a b", "", "x..y"} {
		if _, err := c.h.NewTree(t.Context(), "lab/app", bad, true); err == nil {
			t.Errorf("%q", bad)
		}
	}
}

// A clone comes to its place whole, or not at all.
func TestClone(t *testing.T) {
	t.Parallel()
	c := newChange(t, Options{})
	c.git(c.top, "clone", "-q", "--bare", "origin.git", "forge/lab-a/maps.git")
	config := filepath.Join(c.top, "gitconfig")
	if err := os.WriteFile(config, []byte("[url \""+c.top+"/forge/\"]\n\tinsteadOf = https://git.example.com/\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c.h.Before = append(c.h.Before, "GIT_CONFIG_GLOBAL="+config, "GIT_ALLOW_PROTOCOL=file")
	at := filepath.Join(c.root, "git.example.com")
	if dir, err := c.h.Clone(t.Context(), "git.example.com/lab-b/none"); err == nil {
		t.Errorf("cloned what is not there in %s", dir)
	}
	if _, err := os.Stat(at); err == nil {
		t.Error("a clone that failed left a folder")
	}
	dir, err := c.h.Clone(t.Context(), "https://git.example.com/lab-a/maps")
	if err != nil || dir != filepath.Join(at, "lab-a", "maps") {
		t.Fatalf("%s, %v", dir, err)
	}
	if got := c.git(dir, "status", "--porcelain=v1", "--branch"); got != "## main...origin/main" {
		t.Error(got)
	}
	if _, err := c.h.Clone(t.Context(), "git.example.com/lab-a/maps"); err == nil {
		t.Error("cloned over what is there")
	}
}

// What is only here goes to origin, by name and never by force; then the
// code can go.
func TestSend(t *testing.T) {
	t.Parallel()
	c := newChange(t, Options{})
	c.git(c.dir, "switch", "-q", "-c", "x/y")
	c.git(c.dir, "commit", "-q", "--allow-empty", "-m", "2")
	c.git(c.dir, "tag", "v1")
	c.git(c.dir, "switch", "-q", "main")
	c.git(c.dir, "commit", "-q", "--allow-empty", "-m", "3")
	c.look()
	look, err := c.h.Declone(t.Context(), "lab/app", false)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, b := range look.Blocks {
		got[b.Ref] = b.Main
	}
	if len(got) != 3 || !got["refs/heads/main"] || got["refs/heads/x/y"] || got["refs/tags/v1"] {
		t.Fatalf("%+v", look.Blocks)
	}
	for _, bad := range [][]string{nil, {"refs/heads/none"}, {"--force"}, {""}} {
		if err := c.h.Send(t.Context(), "lab/app", bad); err == nil {
			t.Errorf("sent %q", bad)
		}
	}
	if err := c.h.Send(t.Context(), "lab/app", []string{"refs/heads/x/y", "refs/tags/v1"}); err != nil {
		t.Fatal(err)
	}
	// origin's main went another way: it stays, and nothing is forced
	other := filepath.Join(c.top, "other")
	c.git(c.top, "clone", "-q", "origin.git", other)
	c.git(other, "commit", "-q", "--allow-empty", "-m", "theirs")
	c.git(other, "push", "-q")
	was := c.git(filepath.Join(c.top, "origin.git"), "rev-parse", "main")
	if err := c.h.Send(t.Context(), "lab/app", []string{"refs/heads/main"}); err == nil || c.git(filepath.Join(c.top, "origin.git"), "rev-parse", "main") != was {
		t.Errorf("main was forced: %v", err)
	}
	c.git(c.dir, "reset", "-q", "--hard", "origin/main")
	if did, err := c.h.Declone(t.Context(), "lab/app", true); err != nil || len(did.Blocks) > 0 {
		t.Errorf("%+v, %v", did, err)
	}
}

// A person's word on the kind stays, and goes back to the guess.
func TestSetKind(t *testing.T) {
	t.Parallel()
	c := newChange(t, Options{})
	c.h.Describe(t.Context())
	kind := func() (string, bool) {
		for _, r := range c.h.Now().Repositories {
			if r.Path == "lab/app" && r.About != nil {
				return r.About.Kind, r.About.Yours
			}
		}
		return "none", false
	}
	guess, _ := kind()
	for _, k := range []string{"map", "database"} {
		if err := c.h.SetKind(t.Context(), "lab/app", k); err != nil {
			t.Fatal(err)
		}
		if got, yours := kind(); got != k || !yours {
			t.Errorf("%s: %s, %v", k, got, yours)
		}
	}
	if err := c.h.SetKind(t.Context(), "lab/app", "castle"); err == nil {
		t.Error("a castle")
	}
	if err := c.h.SetKind(t.Context(), "lab/app", ""); err != nil {
		t.Fatal(err)
	}
	if got, yours := kind(); got != guess || yours {
		t.Errorf("back: %s, %v; want %s", got, yours, guess)
	}
}

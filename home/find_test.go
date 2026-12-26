package home

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// git runs git in dir, as the person who made the clones did.
func git(t testing.TB, dir string, args ...string) {
	t.Helper()
	if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func mkdir(t testing.TB, parts ...string) string {
	t.Helper()
	dir := filepath.Join(parts...)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func write(t testing.TB, path, text string) {
	t.Helper()
	mkdir(t, filepath.Dir(path))
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// bareAt is a git directory as git lays one out, without starting git.
func bareAt(t testing.TB, dir string) {
	t.Helper()
	mkdir(t, dir, "objects")
	mkdir(t, dir, "refs", "heads")
	write(t, filepath.Join(dir, "HEAD"), "ref: refs/heads/main\n")
}

// show is what was found, a line a repository: its path, its checkouts
// from root and their branches (* the main one), or its problem.
func show(f Found) []string {
	rel := func(dir string) string {
		r, _ := filepath.Rel(f.Root, dir)
		return filepath.ToSlash(r)
	}
	var out []string
	for _, r := range f.Repos {
		s := r.Path + " in " + rel(r.Dir)
		if r.Problem != "" {
			s = r.Path + ": " + r.Problem
		}
		for _, w := range r.Worktrees {
			s += fmt.Sprintf(" [%s %s%s]", rel(w.Dir), map[bool]string{true: "*"}[w.Main], w.Branch)
		}
		out = append(out, s)
	}
	return out
}

func TestFind(t *testing.T) {
	t.Parallel()
	top := t.TempDir()
	root := mkdir(t, top, "src")

	// a clone, a worktree beside it and one outside the folder; one is gone
	git(t, root, "init", "-q", "-b", "main", "app")
	app := filepath.Join(root, "app")
	git(t, app, "commit", "-q", "--allow-empty", "-m", "x")
	git(t, app, "worktree", "add", "-q", "-b", "fix/12-a", "../app-fix")
	git(t, app, "worktree", "add", "-q", "--detach", "../../outside")
	git(t, app, "worktree", "add", "-q", "-b", "gone", "../gone")
	if err := os.RemoveAll(filepath.Join(root, "gone")); err != nil {
		t.Fatal(err)
	}
	// inside a clone: a submodule and packages, never visited
	bareAt(t, filepath.Join(app, "vendor", "sub", ".git"))
	bareAt(t, filepath.Join(app, "node_modules", "x", ".git"))
	// a clone outside, only its worktree is in the folder
	bareAt(t, filepath.Join(top, "far", ".git"))
	write(t, filepath.Join(top, "far/.git/worktrees/near/gitdir"), filepath.Join(root, "near/.git")+"\n")
	write(t, filepath.Join(top, "far/.git/worktrees/near/commondir"), "../..\n")
	write(t, filepath.Join(top, "far/.git/worktrees/near/HEAD"), "ref: refs/heads/near\n")
	write(t, filepath.Join(root, "near/.git"), "gitdir: "+filepath.Join(top, "far/.git/worktrees/near")+"\n")
	// bare clones: alone, and with its worktrees around it
	bareAt(t, filepath.Join(root, "org", "mirror.git"))
	bareAt(t, filepath.Join(root, "org", "tree", ".bare"))
	write(t, filepath.Join(root, "org/tree/.bare/config"), "[core]\n\tbare = true\n")
	write(t, filepath.Join(root, "org/tree/.git"), "gitdir: ./.bare\n")
	write(t, filepath.Join(root, "org/tree/.bare/worktrees/dev/gitdir"), "../../../dev/.git\n") // relative, as git 2.48 can
	write(t, filepath.Join(root, "org/tree/.bare/worktrees/dev/HEAD"), "ref: refs/heads/dev\n")
	write(t, filepath.Join(root, "org/tree/dev/.git"), "gitdir: ../.bare/worktrees/dev\n")
	// a copy of a clone and of its worktree, as cp -a makes: its files still
	// name the first ones
	bareAt(t, filepath.Join(root, "copy", ".git"))
	write(t, filepath.Join(root, "copy/.git/worktrees/app-fix/gitdir"), filepath.Join(root, "app-fix/.git")+"\n")
	write(t, filepath.Join(root, "copy/.git/worktrees/app-fix/HEAD"), "ref: refs/heads/other\n")
	// folders that are none, or skipped
	bareAt(t, filepath.Join(root, ".cache", "x"))
	bareAt(t, filepath.Join(root, "node_modules", "x"))
	mkdir(t, root, "notes", "2026")
	// broken ones
	mkdir(t, root, "broken", ".git")
	write(t, filepath.Join(root, "moved/.git"), "gitdir: /nowhere\n")
	mkdir(t, root, "pipe")
	fifo(t, filepath.Join(root, "pipe/.git"))
	mkdir(t, root, "secret")
	// links: a loop, and one to a clone
	for name, to := range map[string]string{"loop": "..", "link": "app"} {
		if err := os.Symlink(to, filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}

	want := []string{
		"app in app [app *main] [app-fix fix/12-a] [../outside ]",
		"broken: its git directory has no HEAD",
		"copy in copy [copy *main]",
		"moved: its git directory is gone",
		"near in ../far [../far *main] [near near]",
		"org/mirror.git in org/mirror.git",
		"org/tree in org/tree/dev [org/tree/dev dev]",
		"pipe: .git is no plain file",
		"secret: permission denied",
	}
	var read []string // the folders listed
	f := finder{levels: maxLevels, folders: maxFolders, readDir: func(dir string) ([]fs.DirEntry, error) {
		read = append(read, filepath.Base(dir))
		if filepath.Base(dir) == "secret" { // the tests may run as root, who can read all
			return nil, &fs.PathError{Op: "open", Path: dir, Err: fs.ErrPermission}
		}
		return os.ReadDir(dir)
	}}
	link := filepath.Join(top, "link") // the folder given may be a link
	if err := os.Symlink(root, link); err != nil {
		t.Fatal(err)
	}
	got, err := f.find(t.Context(), link)
	if err != nil || got.Cut != "" || !slices.Equal(show(got), want) {
		t.Errorf("found, cut %q, %v:\n%s\nwant:\n%s", got.Cut, err, strings.Join(show(got), "\n"), strings.Join(want, "\n"))
	}
	if want := []string{"src", "notes", "org", "secret", "2026"}; !slices.Equal(read, want) {
		t.Errorf("listed the folders %v, want %v: none inside a repository", read, want)
	}

	// a new clone is there at the next look
	bareAt(t, filepath.Join(root, "org", "new.git"))
	if got, err := f.find(t.Context(), root); err != nil || !slices.Contains(show(got), "org/new.git in org/new.git") {
		t.Errorf("after a clone, %v:\n%s", err, strings.Join(show(got), "\n"))
	}
	// the limits, each said, with what was found before
	for _, c := range []struct {
		levels, folders int
		cut             string
		repos           int
	}{
		{1, maxFolders, "stopped at 1 levels: notes/2026 and deeper folders are not read", 7},
		{maxLevels, 3, "stopped at 3 folders: broken and those after it are not read", 1},
	} {
		f.levels, f.folders = c.levels, c.folders
		if got, err := f.find(t.Context(), root); err != nil || got.Cut != c.cut || len(got.Repos) != c.repos {
			t.Errorf("limits %d, %d: cut %q, %v, %d repositories:\n%s", c.levels, c.folders, got.Cut, err, len(got.Repos), strings.Join(show(got), "\n"))
		}
	}
	// a folder that is a repository is that one
	if got, err := Find(t.Context(), app); err != nil || len(got.Repos) != 1 || got.Repos[0].Path != "." {
		t.Errorf("the clone itself: %v, %v", show(got), err)
	}
}

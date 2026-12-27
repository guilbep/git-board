// Package home reads many repositories for one page
// (docs/plans/257-home.md): it finds them under a folder, opens each
// board for a moment without writing, and keeps its rows. It never
// changes a clone that a person made: not a file, not its .git.
package home

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/guilbep/git-board/forge"
)

// How far a walk goes: a folder of more is no folder of repositories.
const (
	maxLevels  = 8
	maxFolders = 50_000
)

// Repo is one clone, whatever its number of worktrees, or a folder that
// can't be read (Problem).
type Repo struct {
	Path      string     // from the folder walked, with /: "." for the folder itself
	Common    string     // its real common git directory, which names the clone; "" with a Problem
	Dir       string     // the checkout whose settings it reads; the git directory of a bare clone without any
	Worktrees []Worktree // the main checkout first, then the linked ones by name, wherever they are
	Origin    string     // the project its origin names, host/path; "" for none
	Problem   string

	made  bool   // home made it, and it is still home's
	of    string // the repository of an organization that it is of (listed.key); "" for none
	doubt string // why that is not sure
	taken bool   // its origin names another repository now
	copy  string // home's copy of its board, with what its forge has
	login string // who its organization's token is

	archived bool // on its forge: nothing can be done there

	// what home read of its issues on its forge, for one without a board
	// (forgeissues.go)
	issues   string // the copy that has them; "" for none
	lacks    string // what of them is not read, and why
	comments int    // how many issues' comments are not read yet
	unnamed  bool   // another repository has its name now
	only     bool   // it has no folder here: Dir is the copy
}

// Worktree is a checkout of a clone.
type Worktree struct {
	Dir    string // its real path
	Main   bool
	Branch string // "" for a detached HEAD
	Head   string // a detached HEAD's commit
}

// Found is what a walk found.
type Found struct {
	Root  string // the folder, its real path
	Repos []Repo // by Path
	Cut   string // why the walk stopped before the end; "" when it did not

	only []Repo // without a folder (Home.all)
}

// Find walks down from the folder root to the repositories. It stops at
// each, so nothing inside one is visited, and it follows no link but root.
func Find(ctx context.Context, root string) (Found, error) {
	return finder{readDir: os.ReadDir, levels: maxLevels, folders: maxFolders}.find(ctx, root)
}

type finder struct {
	readDir         func(string) ([]fs.DirEntry, error)
	levels, folders int
}

// place is where the walk met a clone.
type place struct{ dir, gitDir, common string }

// real is a folder's absolute path, its links resolved.
func real(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(abs)
}

func (f finder) find(ctx context.Context, root string) (Found, error) {
	abs, err := real(root)
	if err != nil {
		return Found{}, err
	}
	if st, err := os.Stat(abs); err != nil {
		return Found{}, err
	} else if !st.IsDir() {
		return Found{}, fmt.Errorf("%s is not a folder", root)
	}
	out := Found{Root: abs}
	path := func(dir string) string {
		rel, err := filepath.Rel(abs, dir)
		if err != nil {
			rel = dir
		}
		return filepath.ToSlash(rel)
	}
	problem := func(dir string, err error) {
		if pe := (*fs.PathError)(nil); errors.As(err, &pe) {
			err = pe.Err // the row names the folder
		}
		out.Repos = append(out.Repos, Repo{Path: path(dir), Problem: err.Error()})
	}
	byCommon := map[string][]place{}
	// level by level: what a limit cuts is the deepest
	seen, level := 0, []string{abs}
	for depth := 0; len(level) > 0; depth++ {
		if depth > f.levels {
			out.Cut = fmt.Sprintf("stopped at %d levels: %s and deeper folders are not read", f.levels, path(level[0]))
			break
		}
		var next []string
		for i, dir := range level {
			if err := ctx.Err(); err != nil {
				return Found{}, err
			}
			if seen == f.folders {
				out.Cut = fmt.Sprintf("stopped at %d folders: %s and those after it are not read", f.folders, path(level[i]))
				next = nil
				break
			}
			seen++
			gitDir, err := gitDirOf(dir)
			if err != nil {
				problem(dir, err)
				continue
			}
			if gitDir != "" {
				common, err := commonOf(gitDir)
				if err != nil {
					problem(dir, err)
					continue
				}
				byCommon[common] = append(byCommon[common], place{dir, gitDir, common})
				continue
			}
			entries, err := f.readDir(dir)
			if errors.Is(err, fs.ErrNotExist) && dir != abs {
				continue // removed meanwhile
			}
			if err != nil {
				problem(dir, err)
				continue
			}
			for _, e := range entries { // a link is no folder here
				if e.IsDir() && !strings.HasPrefix(e.Name(), ".") && e.Name() != "node_modules" {
					next = append(next, filepath.Join(dir, e.Name()))
				}
			}
		}
		level = next
	}
	for common, places := range byCommon {
		out.Repos = append(out.Repos, clone(common, places, path))
	}
	slices.SortFunc(out.Repos, func(a, b Repo) int { return cmp.Compare(a.Path, b.Path) })
	return out, nil
}

// clone is the one row of the places that share a common git directory.
func clone(common string, places []place, path func(string) string) Repo {
	r := Repo{Common: common, Path: path(places[0].dir), Origin: originOf(common)}
	main := ""
	for _, p := range places {
		if p.gitDir == common && p.dir != common { // not a linked worktree
			main, r.Path = p.dir, path(p.dir)
			break
		}
	}
	if main == "" && filepath.Base(common) == ".git" { // only worktrees of it are under the folder
		main = filepath.Dir(common)
	}
	if main != "" && !bare(common) {
		r.Worktrees = append(r.Worktrees, Worktree{Dir: main, Main: true}.at(common))
	}
	links, _ := os.ReadDir(filepath.Join(common, "worktrees")) // none is no error
	for _, l := range links {
		admin := filepath.Join(common, "worktrees", l.Name())
		dot, err := readSmall(filepath.Join(admin, "gitdir"))
		if err != nil {
			continue
		}
		if !filepath.IsAbs(dot) { // worktree.useRelativePaths
			dot = filepath.Join(admin, dot)
		}
		dir, err := filepath.EvalSymlinks(filepath.Dir(dot))
		if err != nil {
			continue // its folder is gone: git worktree prune's
		}
		// a copied clone still names the first one's worktrees
		if back, err := gitDirOf(dir); err != nil || back != admin {
			continue
		}
		r.Worktrees = append(r.Worktrees, Worktree{Dir: dir}.at(admin))
	}
	r.Dir = common
	if len(r.Worktrees) > 0 {
		r.Dir = r.Worktrees[0].Dir
	}
	return r
}

// gitDirOf is the real git directory of the repository at dir, a
// checkout's or a bare clone's; "" when dir is none.
func gitDirOf(dir string) (string, error) {
	dot := filepath.Join(dir, ".git")
	st, err := os.Stat(dot)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		if isGitDir(dir) {
			return dir, nil
		}
		return "", nil
	case err != nil:
		return "", err
	}
	gitDir := dot
	if !st.IsDir() {
		text, err := readSmall(dot)
		if err != nil {
			return "", err
		}
		to, ok := strings.CutPrefix(text, "gitdir: ")
		if !ok {
			return "", errors.New(".git is a file that names no git directory")
		}
		if gitDir = to; !filepath.IsAbs(to) {
			gitDir = filepath.Join(dir, to)
		}
	}
	at, err := filepath.EvalSymlinks(gitDir)
	if errors.Is(err, fs.ErrNotExist) {
		return "", errors.New("its git directory is gone")
	}
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(filepath.Join(at, "HEAD")); err != nil {
		return "", errors.New("its git directory has no HEAD")
	}
	return at, nil
}

// isGitDir says dir is itself a git directory: a bare clone.
func isGitDir(dir string) bool {
	for name, folder := range map[string]bool{"HEAD": false, "objects": true, "refs": true} {
		if st, err := os.Stat(filepath.Join(dir, name)); err != nil || st.IsDir() != folder {
			return false
		}
	}
	return true
}

// commonOf is the real common git directory of a git directory: itself,
// or what a linked worktree's commondir names.
func commonOf(gitDir string) (string, error) {
	common, err := readSmall(filepath.Join(gitDir, "commondir"))
	if errors.Is(err, fs.ErrNotExist) {
		return gitDir, nil
	}
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(common) {
		common = filepath.Join(gitDir, common)
	}
	at, err := filepath.EvalSymlinks(common)
	if err != nil {
		return "", errors.New("its clone is gone")
	}
	return at, nil
}

// originOf is the project that the origin of a clone's own config names.
func originOf(common string) string {
	if host, path, ok := forge.WebPlace(ownConfig(common, `[remote "origin"]`, "url")); ok {
		return host + "/" + path
	}
	return ""
}

// ownConfig is the first value of a key in a clone's own config, "" for
// none. section is its line, as git writes it.
// ponytail: the file's text alone: an included file or an insteadOf is not
// read, so home does not know the organization of such a clone.
func ownConfig(common, section, key string) string {
	text, _ := readSmall(filepath.Join(common, "config"))
	in := false
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			in = strings.EqualFold(line, section)
			continue
		}
		if k, v, _ := strings.Cut(line, "="); in && strings.EqualFold(strings.TrimSpace(k), key) {
			return strings.Trim(strings.TrimSpace(v), `"`)
		}
	}
	return ""
}

// bare says the clone's own config has core.bare: its git directory may
// still be a .git beside worktrees.
func bare(common string) bool { return strings.EqualFold(ownConfig(common, "[core]", "bare"), "true") }

// at is the worktree at what its git directory's HEAD names.
func (w Worktree) at(gitDir string) Worktree {
	head, _ := readSmall(filepath.Join(gitDir, "HEAD"))
	if name, ok := strings.CutPrefix(head, "ref: refs/heads/"); ok {
		w.Branch = name
	} else {
		w.Head = head
	}
	return w
}

// readSmall is a small plain file's text, trimmed. A copied repository may
// have a pipe or a device in its place, which would never end.
func readSmall(path string) (string, error) {
	st, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !st.Mode().IsRegular() {
		return "", fmt.Errorf("%s is no plain file", filepath.Base(path))
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 1<<20))
	return strings.TrimSpace(string(data)), err
}

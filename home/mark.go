package home

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/guilbep/git-board/app"
)

// markOf names the state of what a repository's rows are read from,
// without git and without a content: the refs, the settings, the inbox, the
// security findings, the worktrees, and the files of more (a Markdown
// board's packs). Rows are kept while it holds.
// ponytail: git's global config, and the files that a config includes, are
// not in it: a change there shows when home starts again.
func markOf(r Repo, more []string) string {
	h := sha256.New()
	stat := func(path string, st fs.FileInfo) {
		fmt.Fprintf(h, "%s %d %d %o\n", path, st.Size(), st.ModTime().UnixNano(), st.Mode())
	}
	files := func(paths ...string) {
		for _, p := range paths {
			if st, err := os.Stat(p); err == nil {
				stat(p, st)
			}
		}
	}
	// a ref is a file renamed into place, which moves its folder's time:
	// the folders are enough
	tree := func(root string, foldersOnly bool) {
		if real, err := filepath.EvalSymlinks(root); err == nil { // a walk does not follow its root
			root = real
		}
		_ = filepath.WalkDir(root, func(p string, e fs.DirEntry, err error) error {
			if err != nil || foldersOnly && !e.IsDir() || strings.HasSuffix(p, ".lock") {
				return nil
			}
			if st, err := e.Info(); err == nil {
				stat(p, st)
			}
			return nil
		})
	}
	in := func(names ...string) string { return filepath.Join(append([]string{r.Common}, names...)...) }
	for _, git := range []string{r.Common, in("board", "forge-copy.git"), r.copy, issuesIn(r.issues)} {
		if git == "" {
			continue
		}
		files(filepath.Join(git, "packed-refs"), filepath.Join(git, "reftable"), filepath.Join(git, "config"))
		tree(filepath.Join(git, "refs"), true)
	}
	files(in("HEAD"), in("shallow"), in("config.worktree"), app.HomeSettings(r.Common), filepath.Join(r.Dir, ".git-board.toml"))
	tree(in("board", "git-board", "inbox"), false)
	tree(in("board", "security"), false)
	own, _ := filepath.Glob(in("worktrees", "*", "config.worktree"))
	files(own...)
	for _, w := range r.Worktrees {
		fmt.Fprintf(h, "worktree %s %s %s\n", w.Dir, w.Branch, w.Head)
	}
	fmt.Fprintln(h, r.lacks, r.comments, r.unnamed, r.issues, r.archived)
	for _, m := range more {
		tree(m, false)
	}
	return string(h.Sum(nil))
}

func issuesIn(copied string) string {
	if copied == "" {
		return ""
	}
	return app.IssuesDir(copied)
}

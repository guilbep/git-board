package home

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/guilbep/git-board/app"
	gitstore "github.com/guilbep/git-board/store/git"
)

// The folders that home makes for an organization's repositories: each a
// real git repository with its origin, and no code. Home writes in one
// only while nothing in it is the person's (mine).

// unsafe says why a path from a forge, of parts that an address can hold,
// is no folder's; "" when it is one.
func unsafe(p string) string {
	for part := range strings.SplitSeq(p, "/") {
		switch low := strings.ToLower(part); {
		case low == ".git" || strings.HasPrefix(low, "git~"): // git~1 is its short name on Windows
			return "a folder can't be called " + part
		case strings.HasPrefix(part, "-"):
			return "its name starts with -, as an option does"
		case strings.HasPrefix(part, ".") || low == "node_modules":
			return "home does not look in a folder called " + part
		case strings.HasSuffix(part, ".") || !filepath.IsLocal(part):
			return "a folder can't be called " + part + " on each computer"
		}
	}
	return ""
}

// freePlace says why no folder can be made at a path from the root, ""
// when one can: something is there, or a link or a repository is on the
// way. missing are the folders between that are not there.
func freePlace(root, at string) (missing []string, why string) {
	parts := strings.Split(at, "/")
	dir := ""
	for i, part := range parts {
		dir = path.Join(dir, part)
		st, err := os.Lstat(filepath.Join(root, filepath.FromSlash(dir)))
		last := i == len(parts)-1
		switch {
		case errors.Is(err, fs.ErrNotExist):
			if !last {
				missing = append(missing, dir)
			}
		case err != nil:
			return nil, err.Error()
		case last:
			return nil, "something else is at " + at + ": it is left as it is"
		case st.Mode()&fs.ModeSymlink != 0:
			return nil, dir + " is a link: home makes no folder behind one"
		case !st.IsDir():
			return nil, dir + " is no folder"
		default:
			if git, err := gitDirOf(filepath.Join(root, filepath.FromSlash(dir))); git != "" || err != nil {
				return nil, dir + " is a repository: home makes no folder in one"
			}
		}
	}
	return missing, ""
}

// aside is a hidden name beside a folder: what is not finished is there,
// and no walk sees it.
func aside(at, what, id string) string {
	return path.Join(path.Dir(at), ".git-board-"+what+"-"+id)
}

// makeFolders makes the folder of each repository that has none and is not
// cloned. One that fails says why in its row, and stops no other.
func (h *Home) makeFolders(ctx context.Context, l *listed, tell func(done, total int)) error {
	found, err := h.find(ctx)
	if err != nil {
		return err
	}
	here := clonesOf(found.Repos)
	var todo []*listedRepo
	for _, r := range l.Repos {
		if r.Made == "" && !r.Archived && !r.Gone && r.Refused == "" && len(l.clones(r, here)) == 0 {
			todo = append(todo, r)
		}
	}
	for i, r := range todo {
		if err := ctx.Err(); err != nil {
			return errors.Join(err, h.save(l))
		}
		if err := h.makeFolder(ctx, l, r); err != nil && ctx.Err() == nil {
			r.Problem = app.PlainLine(err.Error())
		}
		if tell != nil {
			tell(i+1, len(todo))
		}
	}
	return h.save(l)
}

// makeFolder makes one, beside its place, and then moves it there: a
// person never meets half of one.
func (h *Home) makeFolder(ctx context.Context, l *listed, r *listedRepo) error {
	root, err := os.OpenRoot(l.Root)
	if err != nil {
		return err
	}
	defer root.Close()
	at := l.path(r)
	missing, why := freePlace(l.Root, at)
	if why != "" {
		r.Refused = why // until the next refresh looks again
		return nil
	}
	for _, d := range missing {
		if err := root.Mkdir(filepath.FromSlash(d), 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
			return err
		}
		l.Dirs = append(l.Dirs, d)
	}
	now := aside(at, "new", r.ID)
	if err := root.RemoveAll(now); err != nil {
		return err
	}
	branch := r.Branch
	if branch == "" {
		branch = "main"
	}
	if _, err := h.git(ctx, "", nil, "init", "-q", "--template=", "--initial-branch="+branch, filepath.Join(l.Root, filepath.FromSlash(now))); err != nil {
		_ = root.RemoveAll(now)
		return err
	}
	mark, err := writeOrigin(root, now, originURL(l, r))
	if err == nil {
		err = root.Rename(now, at)
	}
	if err != nil {
		_ = root.RemoveAll(now)
		return err
	}
	r.Made, r.Config, r.Problem = at, mark, ""
	return nil
}

func originURL(l *listed, r *listedRepo) string { return app.CloneURL(l.at().Host, r.Path) }

// writeOrigin puts the origin's address at the end of the config of a
// folder home made, in place of the one that home put there before.
func writeOrigin(root *os.Root, folder, url string) (mark string, err error) {
	p := path.Join(folder, ".git", "config")
	data, err := root.ReadFile(p)
	if err != nil {
		return "", err
	}
	text, _, _ := strings.Cut(string(data), "[remote \"origin\"]")
	text += "[remote \"origin\"]\n\turl = " + url + "\n\tfetch = +refs/heads/*:refs/remotes/origin/*\n"
	return configMark(text), root.WriteFile(p, []byte(text), 0o644)
}

// configMark names a config's text, but for git-board's own settings: a
// person who says who they are in a folder doesn't make it theirs.
func configMark(text string) string {
	h := sha256.New()
	board := false
	for line := range strings.Lines(text) {
		if s := strings.TrimSpace(line); strings.HasPrefix(s, "[") {
			board = strings.EqualFold(s, "[board]")
		}
		if !board {
			h.Write([]byte(line))
		}
	}
	return hex.EncodeToString(h.Sum(nil)[:16])
}

const hasCode = "it has code"

// plain says why a folder that home made is the person's now: it has code,
// another file, or other settings. "" while it is home's. The error is
// fs.ErrNotExist when the folder is gone.
func plain(root *os.Root, r *listedRepo) (string, error) {
	st, err := root.Lstat(r.Made)
	if err != nil {
		return "", err
	}
	if !st.IsDir() {
		return "it is no folder any more", nil
	}
	list := func(dir string) (out []string, err error) {
		entries, err := fs.ReadDir(root.FS(), dir)
		for _, e := range entries {
			if e.Type()&fs.ModeSymlink != 0 {
				out = append(out, e.Name()+" (a link)")
				continue
			}
			out = append(out, e.Name())
		}
		return out, err
	}
	in, err := list(r.Made)
	if err != nil {
		return "", err
	}
	if len(in) != 1 || in[0] != ".git" {
		return "it has files", nil
	}
	in, err = list(path.Join(r.Made, ".git"))
	if err != nil {
		return "", err
	}
	for _, name := range in {
		switch name {
		case "HEAD", "config", "objects", "refs", "packed-refs", "FETCH_HEAD", "board", "git-board":
		default: // an index, logs, worktrees, a merge on its way
			return "its git directory has " + name, nil
		}
	}
	config, err := root.ReadFile(path.Join(r.Made, ".git", "config"))
	if err != nil {
		return "", err
	}
	if configMark(string(config)) != r.Config {
		return "its git settings were changed", nil
	}
	// a branch or a tag is code
	for _, kind := range []string{"heads", "tags", "remotes", "stash"} {
		if some, err := list(path.Join(r.Made, ".git", "refs", kind)); err == nil && len(some) > 0 {
			return hasCode, nil
		} else if _, serr := root.Lstat(path.Join(r.Made, ".git", "refs", kind)); err != nil && serr == nil {
			return hasCode, nil // refs/stash is a file
		}
	}
	packed, err := root.ReadFile(path.Join(r.Made, ".git", "packed-refs"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	for line := range strings.Lines(string(packed)) {
		if _, ref, ok := strings.Cut(strings.TrimSpace(line), " refs/"); ok && !strings.HasPrefix(ref, "board") {
			return hasCode, nil
		}
	}
	return "", nil
}

// mine is plain, and says also what of its board was never sent.
func (h *Home) mine(ctx context.Context, root *os.Root, r *listedRepo) (string, error) {
	why, err := plain(root, r)
	if why != "" || err != nil {
		return why, err
	}
	if _, err := root.Lstat(path.Join(r.Made, ".git", "git-board", "server.json")); err == nil {
		return "its board is open", nil
	}
	kept, err := fs.ReadDir(root.FS(), path.Join(r.Made, ".git", "board"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	for _, e := range kept { // the view, the inbox, home's settings file, locks
		if n := e.Name(); n != "v2" && n != "git-board" && n != filepath.Base(app.HomeSettings("")) && !strings.HasSuffix(n, "lock") {
			return "its board keeps " + n + " on this computer only", nil
		}
	}
	n, err := unsent(ctx, filepath.Join(root.Name(), filepath.FromSlash(r.Made), ".git"))
	switch {
	case err != nil:
		return "", err
	case n == 1:
		return "1 change of its board was not sent", nil
	case n > 1:
		return fmt.Sprintf("%d changes of its board were not sent", n), nil
	}
	return "", nil
}

// unsent counts what the board of a repository has that its origin, as
// last fetched, has not.
func unsent(ctx context.Context, gitDir string) (n int, err error) {
	s, err := gitstore.OpenGitDir(gitDir)
	if err != nil {
		return 0, err
	}
	defer s.Close()
	for _, k := range app.Kinds {
		_, send, err := s.Ahead(ctx, "origin", k)
		if err != nil {
			return 0, err
		}
		n += send
	}
	return n, nil
}

// drop deletes a folder that is home's (mine), and what home keeps of it.
// It goes aside first: stopped on the way, no half of it stays in place.
func (h *Home) drop(root *os.Root, r *listedRepo) error {
	old := aside(r.Made, "old", r.ID)
	if err := root.RemoveAll(old); err != nil {
		return err
	}
	common := filepath.Join(root.Name(), filepath.FromSlash(r.Made), ".git")
	if err := root.Rename(r.Made, old); err != nil {
		return err
	}
	return errors.Join(root.RemoveAll(old), os.RemoveAll(h.cacheOf(common)))
}

// move gives a folder of home's the path that its repository has now.
func (h *Home) move(ctx context.Context, l *listed, r *listedRepo) error {
	at := l.path(r)
	if r.Made == "" || r.Made == at || r.Refused != "" || r.Gone {
		return nil
	}
	root, err := os.OpenRoot(l.Root)
	if err != nil {
		return err
	}
	defer root.Close()
	if why, err := plain(root, r); why != "" || err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			r.Made, r.Config = "", "" // deleted by hand: made again
			return nil
		}
		return err // the person's now: its row says what to run
	}
	missing, why := freePlace(l.Root, at)
	if why != "" && !strings.EqualFold(at, r.Made) {
		return errors.New(why)
	}
	for _, d := range missing {
		if err := root.Mkdir(filepath.FromSlash(d), 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
			return err
		}
		l.Dirs = append(l.Dirs, d)
	}
	mark, err := writeOrigin(root, r.Made, originURL(l, r))
	if err != nil {
		return err
	}
	r.Config = mark
	if err := root.Rename(r.Made, at); err != nil {
		return err
	}
	r.Made = at
	return h.save(l)
}

// git runs one git of home's own (app.HomeGit), outside any repository:
// args name one with --git-dir.
func (h *Home) git(ctx context.Context, protocols string, config [][2]string, args ...string) ([]byte, error) {
	if err := os.MkdirAll(h.o.Cache, 0o700); err != nil {
		return nil, err
	}
	return app.HomeGit(ctx, h.o.Cache, protocols, config, "", args...)
}

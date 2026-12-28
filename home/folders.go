package home

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/domain/issues"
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
// way. missing are the folders between that are not there. leaves, when
// set, says that what is at a path goes away first.
func freePlace(root, at string, leaves func(at string) bool) (missing []string, why string) {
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
		case last && leaves != nil && leaves(at):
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
	found, err := h.find(ctx, l)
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
	missing, why := freePlace(l.Root, at, nil)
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
	err = writeOrigin(root, now, originURL(l, r), func(mark string) error { r.Config = mark; return nil })
	if err == nil {
		r.Made, r.Problem = at, ""
		// known before it is there: stopped between the two, it is made again
		if err = h.save(l); err == nil {
			err = root.Rename(now, at)
		}
	}
	if err != nil {
		r.Made, r.Config = "", ""
		_ = root.RemoveAll(now)
	}
	return err
}

func originURL(l *listed, r *listedRepo) string { return app.CloneURL(l.at().Host, r.Path) }

// withOrigin is the text of a config with url as its origin's address, ""
// for none: that line alone changes, whoever wrote the others.
func withOrigin(config, url string) string {
	lines := slices.Collect(strings.Lines(config))
	head, at, in := -1, -1, false
	for i, l := range lines {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "[") {
			if in = strings.EqualFold(l, `[remote "origin"]`); in && head < 0 {
				head = i
			}
		} else if k, _, ok := strings.Cut(l, "="); in && ok && at < 0 && strings.EqualFold(strings.TrimSpace(k), "url") {
			at = i
		}
	}
	line := []string{"\turl = " + url + "\n"}
	switch {
	case at >= 0 && url == "":
		lines = slices.Delete(lines, at, at+1)
	case at >= 0:
		lines[at] = line[0]
	case url == "":
	case head >= 0:
		lines = slices.Insert(lines, head+1, line...)
	default:
		if n := len(lines); n > 0 && !strings.HasSuffix(lines[n-1], "\n") {
			lines[n-1] += "\n"
		}
		lines = append(lines, "[remote \"origin\"]\n", line[0], "\tfetch = +refs/heads/*:refs/remotes/origin/*\n")
	}
	return strings.Join(lines, "")
}

// writeOrigin gives a folder that home made its origin's address. coming
// hears the mark of the config that it is about to write: home that is
// stopped after the write knows its own words again.
func writeOrigin(root *os.Root, folder, url string, coming func(mark string) error) error {
	p := path.Join(folder, ".git", "config")
	data, err := root.ReadFile(p)
	if err != nil {
		return err
	}
	text := withOrigin(string(data), url)
	if text == string(data) {
		return nil
	}
	if err := coming(configMark(text)); err != nil {
		return err
	}
	// git's own way: the lock file, and then its name
	f, err := root.OpenFile(p+".lock", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = f.WriteString(text)
	if err = errors.Join(err, f.Close()); err == nil {
		// what git wrote since the read is not lost
		if again, rerr := root.ReadFile(p); rerr != nil || !bytes.Equal(again, data) {
			err = errors.Join(rerr, errors.New("its git settings changed meanwhile"))
		} else {
			err = root.Rename(p+".lock", p)
		}
	}
	if err != nil {
		_ = root.Remove(p + ".lock")
	}
	return err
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

// wrote says that a config is home's own, as it was, or as home was writing
// it when it was stopped.
func (r *listedRepo) wrote(config string) bool {
	mark := configMark(config)
	return mark == r.Config || mark == r.Coming
}

// leftLock says that a config.lock is home's, which was stopped before the
// rename that ends a write.
func (r *listedRepo) leftLock(root *os.Root, git string) bool {
	data := plainFile(root, path.Join(git, "config.lock"))
	return r.Coming != "" && data != nil && configMark(string(data)) == r.Coming
}

// plainFile reads a file, nil when it is a link, a folder or not there.
func plainFile(root *os.Root, at string) []byte {
	st, err := root.Lstat(at)
	if err != nil || !st.Mode().IsRegular() {
		return nil
	}
	data, err := root.ReadFile(at)
	if err != nil {
		return nil
	}
	return append([]byte{}, data...)
}

// refsList is what git update-server-info writes in info/refs.
var refsList = regexp.MustCompile(`\A([0-9a-f]{40,64}\t\S+\n)*\z`)

const hasCode = "it has code"

// boardRef says what of a ref's name home knows: its board, and what came of
// its origin's.
func boardRef(ref string) bool {
	return strings.HasPrefix(ref, "refs/board/") || strings.HasPrefix(ref, "refs/board-remotes/origin/")
}

// refIsTheirs says what a ref that is not the board's makes of a folder.
func refIsTheirs(ref string) string {
	for _, code := range []string{"refs/heads/", "refs/remotes/origin/", "refs/tags/"} {
		if strings.HasPrefix(ref, code) {
			return hasCode
		}
	}
	return "it has " + app.PlainLine(ref)
}

// plain says why the folder at, which home made for r, is the person's now;
// "" while it is home's. It knows what home makes, and git and git-board
// for it: all else is the person's. The error is fs.ErrNotExist when the
// folder is gone.
func plain(root *os.Root, at string, r *listedRepo) (string, error) {
	st, err := root.Lstat(at)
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
	in, err := list(at)
	if err != nil {
		return "", err
	}
	if len(in) != 1 || in[0] != ".git" {
		return "it has files", nil
	}
	git := path.Join(at, ".git")
	in, err = list(git)
	if err != nil {
		return "", err
	}
	for _, name := range in {
		switch name {
		case "HEAD", "config", "objects", "refs", "packed-refs", "FETCH_HEAD", "board", "git-board":
		case "info": // git gc's list of the refs, and nothing of a person's
			in, err := list(path.Join(git, "info"))
			if err != nil || len(in) > 1 || len(in) == 1 && in[0] != "refs" {
				return "its git directory has info", err
			}
			if len(in) == 1 && !refsList.Match(plainFile(root, path.Join(git, "info/refs"))) {
				return "its git directory has info/refs", nil
			}
		case "config.lock": // home was stopped before it gave it its name
			if !r.leftLock(root, git) {
				return "its git directory has " + name, nil
			}
		default: // an index, logs, worktrees, a merge on its way
			return "its git directory has " + name, nil
		}
	}
	config, err := root.ReadFile(path.Join(git, "config"))
	if err != nil {
		return "", err
	}
	if !r.wrote(string(config)) {
		return "its git settings were changed", nil
	}
	head, err := root.ReadFile(path.Join(git, "HEAD"))
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(string(head), "ref: refs/heads/") {
		return hasCode, nil // a commit, on no branch
	}
	// any ref that is not the board's holds a commit of the person's
	why := ""
	err = fs.WalkDir(root.FS(), path.Join(git, "refs"), func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		if ref := strings.TrimPrefix(p, git+"/"); !boardRef(ref) {
			why = refIsTheirs(ref)
			return fs.SkipAll
		}
		return nil
	})
	if why != "" || err != nil {
		return why, err
	}
	packed, err := root.ReadFile(path.Join(git, "packed-refs"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	for line := range strings.Lines(string(packed)) {
		if _, ref, ok := strings.Cut(strings.TrimSpace(line), " "); ok && line[0] != '#' && !boardRef(ref) {
			return refIsTheirs(ref), nil
		}
	}
	return "", nil
}

// isOpen says that the board of a folder is served.
func (h *Home) isOpen(root *os.Root, at string) bool {
	git := path.Join(at, ".git")
	if _, err := root.Lstat(path.Join(git, "git-board", "server.json")); err != nil {
		return false
	}
	// aside, a server is not asked: it knows its folder by the name it had
	return h.o.Runs == nil || strings.HasPrefix(path.Base(at), ".git-board-") || h.o.Runs(filepath.Join(root.Name(), filepath.FromSlash(git)))
}

// mine is plain, and says also what of its board was never sent, or is
// kept here alone.
func (h *Home) mine(ctx context.Context, root *os.Root, at string, r *listedRepo) (string, error) {
	why, err := plain(root, at, r)
	if why != "" || err != nil {
		return why, err
	}
	git := path.Join(at, ".git")
	if h.isOpen(root, at) {
		return "its board is open", nil
	}
	server := path.Join(git, "git-board", "server.json")
	if _, err := root.Lstat(server); err == nil {
		var of struct {
			URL string `json:"url"`
			PID int    `json:"pid"`
		}
		if json.Unmarshal(plainFile(root, server), &of) != nil || of.URL == "" || of.PID <= 0 {
			return "its .git/git-board has a server.json that is no server's", nil
		}
	}
	known := func(dir string, names ...string) (string, error) {
		in, err := fs.ReadDir(root.FS(), path.Join(git, dir))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		for _, e := range in {
			if n := e.Name(); !slices.Contains(names, n) && !strings.HasSuffix(n, ".lock") {
				return "its .git/" + dir + " has " + app.PlainLine(n) + ", on this computer only", nil
			}
		}
		return "", nil
	}
	for _, x := range [][]string{
		{"git-board", "server.json"}, // logs of checks and of releases
		{"board", "v2", "git-board", filepath.Base(app.HomeSettings("")), filepath.Base(takenAt(Repo{made: true}, "")), "lock"},
		{"board/git-board", "inbox"}, // what was read: shown again at worst
	} {
		if why, err := known(x[0], x[1:]...); why != "" || err != nil {
			return why, err
		}
	}
	dir := filepath.Join(root.Name(), filepath.FromSlash(git))
	refs, err := h.git(ctx, "", nil, "--git-dir="+dir, "for-each-ref", "--format=%(objectname) %(refname)")
	if err != nil {
		return "", err
	}
	has := map[string]string{}
	for line := range strings.Lines(string(refs)) {
		at, ref, _ := strings.Cut(strings.TrimSpace(line), " ")
		has[ref] = at
	}
	for ref, at := range has { // the board's own, beside its kinds: as its origin has it
		if name, ok := strings.CutPrefix(ref, "refs/board/"); ok {
			if kind, _, _ := strings.Cut(name, "/"); !slices.Contains(app.Kinds, kind) && has["refs/board-remotes/origin/"+name] != at {
				return "it has " + app.PlainLine(ref) + ", which was not sent", nil
			}
		}
	}
	n, err := unsent(ctx, dir)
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

// drop deletes the folder at, which is home's (mine), and what home keeps
// of it. It goes to a hidden name first and is looked at again there: what
// a person wrote since the first look brings it back, with the reason.
func (h *Home) drop(ctx context.Context, root *os.Root, at string, r *listedRepo) (why string, err error) {
	old, gone := aside(at, "old", r.ID), aside(at, "gone", r.ID)
	if why, err := h.clear(root, at, r.ID); why != "" || err != nil {
		return why, err
	}
	back := func(from string) error {
		if _, err := root.Lstat(at); !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("it is in %s now: something else took its place", from)
		}
		return root.Rename(from, at)
	}
	if at != old {
		// the file of a server that was killed goes first: one that is there
		// after the rename is of a server that came since
		file := path.Join(at, ".git", "git-board", "server.json")
		if had, err := root.ReadFile(file); err == nil && !h.isOpen(root, at) {
			if now, err := root.ReadFile(file); err == nil && bytes.Equal(now, had) {
				_ = root.Remove(file)
			}
		}
		if err := root.Rename(at, old); err != nil {
			return "", err
		}
	}
	if why, err = h.mine(ctx, root, old, r); why != "" || err != nil {
		return why, errors.Join(err, back(old))
	}
	if err := root.Rename(old, gone); err != nil {
		return "", err
	}
	if why, err = h.clear(root, at, r.ID); why != "" {
		err = errors.Join(err, back(gone))
	}
	return why, errors.Join(err, os.RemoveAll(h.cacheOf(filepath.Join(root.Name(), filepath.FromSlash(at), ".git"))))
}

// clear deletes what drop found to be home's. A file beside the git
// directory came since, from a program that had the folder open: it stays.
func (h *Home) clear(root *os.Root, at, id string) (why string, err error) {
	gone := aside(at, "gone", id)
	if _, err := root.Lstat(gone); errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err := root.RemoveAll(path.Join(gone, ".git")); err != nil {
		return "", err
	}
	if in, err := fs.ReadDir(root.FS(), gone); err != nil {
		return "", err
	} else if len(in) > 0 {
		return "a file came while it was deleted: its board is gone, the file stays", nil
	}
	return "", root.Remove(gone)
}

// locate is where the folder that home made for a repository is: a home
// that was stopped can have left it under a hidden name. "" when it is
// nowhere.
func locate(root *os.Root, l *listed, r *listedRepo) string {
	if r.Made == "" {
		return ""
	}
	if _, err := root.Lstat(r.Made); !errors.Is(err, fs.ErrNotExist) {
		return r.Made
	}
	for _, at := range []string{aside(r.Made, "move", r.ID), aside(r.Made, "old", r.ID), l.path(r)} {
		if data, err := root.ReadFile(path.Join(at, ".git", "config")); err == nil && r.wrote(string(data)) {
			return at
		}
	}
	return ""
}

// moves gives each folder of home's the origin and the path that its
// repository has now. Those that move go to a hidden name first, so that two
// can change places.
func (h *Home) moves(l *listed) error {
	root, err := os.OpenRoot(l.Root)
	if err != nil {
		return err
	}
	defer root.Close()
	n := namesOf([]*listed{l})
	var movers []*listedRepo
	for _, r := range l.Repos {
		if r.Made = locate(root, l, r); r.Made == "" {
			r.Config = "" // deleted by hand: made again
			continue
		}
		why, err := plain(root, r.Made, r)
		if err != nil {
			r.Problem = app.PlainLine(err.Error())
			continue
		}
		if why != "" { // the person's now, if it is still this repository
			common := filepath.Join(l.Root, filepath.FromSlash(r.Made), ".git")
			c := Repo{Common: common, Origin: originOf(common)}
			if of, _ := h.whose(n, c); of != l.key(r) {
				r.Made, r.Config = "", ""
			} else if err := h.readsFor(c, of); err != nil {
				return err
			}
			continue
		}
		if git := path.Join(r.Made, ".git"); r.leftLock(root, git) {
			if err := root.Remove(path.Join(git, "config.lock")); err != nil {
				return err
			}
		}
		url := originURL(l, r)
		if _, ok := issues.NewPlace(l.at().Host, r.Path); !ok || r.Gone && n.others(l.path(r), l.key(r)) {
			url = "" // the name is another's: nothing of this one goes there
		}
		err = writeOrigin(root, r.Made, url, func(mark string) error { r.Coming = mark; return h.save(l) })
		if err != nil {
			r.Problem = "its origin was not set: " + app.PlainLine(err.Error())
			continue
		}
		if data, err := root.ReadFile(path.Join(r.Made, ".git", "config")); err == nil && configMark(string(data)) == r.Coming {
			r.Config, r.Coming = r.Coming, ""
		}
		if r.Made != l.path(r) && r.Refused == "" && !r.Gone && !h.isOpen(root, r.Made) {
			movers = append(movers, r)
		}
	}
	if err := h.save(l); err != nil || len(movers) == 0 {
		return err
	}
	for again := true; again; { // one that can't move holds its place against the others
		again = false
		movers = slices.DeleteFunc(movers, func(r *listedRepo) bool {
			_, why := freePlace(l.Root, l.path(r), func(at string) bool {
				return slices.ContainsFunc(movers, func(x *listedRepo) bool { return strings.EqualFold(x.Made, at) })
			})
			again = again || why != ""
			return why != ""
		})
	}
	for _, r := range movers {
		if at := aside(r.Made, "move", r.ID); path.Base(at) != path.Base(r.Made) {
			if err := root.Rename(r.Made, at); err != nil {
				return errors.Join(err, h.save(l))
			}
			r.Made = at
		}
	}
	if err := h.save(l); err != nil {
		return err
	}
	for _, r := range movers {
		missing, why := freePlace(l.Root, l.path(r), nil)
		if why != "" {
			continue // the next refresh tries again: its row says where it is
		}
		for _, d := range missing {
			if err := root.Mkdir(filepath.FromSlash(d), 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
				return err
			}
			l.Dirs = append(l.Dirs, d)
		}
		if err := root.Rename(r.Made, l.path(r)); err != nil {
			return errors.Join(err, h.save(l))
		}
		r.Made = l.path(r)
	}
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

package home

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/guilbep/git-board/app"
)

// Removing the code of a clone, and a worktree that is done. Both are acts
// of the person on one thing that they named. Nothing is deleted while it
// is the only copy of something: each reason is said, and none can be
// overruled here (ADR 0026, section 1).

// Declone is what removing a clone's code would do.
type Declone struct {
	Repository string `json:"repository"`
	Dir        string `json:"dir"`
	// Blocks are what would be lost, or is in use: it is not removed while
	// there is one
	Blocks []Block `json:"blocks"`
	// Ignored are the files that git ignores there, by the top one of each:
	// they are in no commit, and go too
	Ignored []string `json:"ignored"`
	// Stays: its organization lists it, so its issues stay
	Stays bool `json:"stays"`
}

// Block is a reason, and where it is.
type Block struct {
	Where string `json:"where"` // a worktree's folder, a branch; "" for the clone
	Why   string `json:"why"`
	Ref   string `json:"ref,omitempty"`  // a branch or a tag that Send can send
	Main  bool   `json:"main,omitempty"` // it is the main branch: others get it at once
}

// Declone looks at a clone, and with go removes it when nothing stops that.
// It asks the clone's origin what it has: without an answer nothing is known
// to be sent.
func (h *Home) Declone(ctx context.Context, repository string, do bool) (Declone, error) {
	r, ok := h.Repo(repository)
	if !ok || !cloned(r) {
		return Declone{}, &app.Error{Class: app.Usage, Err: errors.New("no code of it here")}
	}
	root, err := real(h.o.Folder)
	if err != nil {
		return Declone{}, err
	}
	dir := filepath.Join(root, filepath.FromSlash(r.Path))
	out := Declone{Repository: r.Path, Dir: dir, Blocks: []Block{}, Ignored: []string{}, Stays: r.of != ""}
	if r.Path == "." || r.Common != filepath.Join(dir, ".git") || !r.Worktrees[0].Main || r.Worktrees[0].Dir != dir {
		return out, &app.Error{Class: app.Usage, Err: errors.New("it is no clone like the others here, as a bare one or home's own folder: home leaves it to you")}
	}
	release, err := h.alone(ctx, "looks at "+r.Path)
	if err != nil {
		return out, err
	}
	defer release()
	if err := h.onlyHere(ctx, r, dir, &out); err != nil {
		return out, err
	}
	if !do || len(out.Blocks) > 0 {
		return out, nil
	}
	return out, h.removeClone(ctx, root, r, dir, &out)
}

// Send sends to origin the branches and the tags that a look at the clone
// named (Block.Ref), as the person's own git does, their hooks too. It never
// forces: one that origin has another way stays, and git says why.
func (h *Home) Send(ctx context.Context, repository string, refs []string) error {
	look, err := h.Declone(ctx, repository, false)
	if err != nil {
		return err
	}
	args := []string{"push", "--quiet", "origin"}
	for _, ref := range refs {
		if !slices.ContainsFunc(look.Blocks, func(b Block) bool { return b.Ref != "" && b.Ref == ref }) {
			return &app.Error{Class: app.Usage, Err: fmt.Errorf("%s has nothing to send: look again", app.PlainLine(ref))}
		}
		args = append(args, ref+":"+ref)
	}
	if len(refs) == 0 {
		return &app.Error{Class: app.Usage, Err: errors.New("name what to send")}
	}
	release, err := h.alone(ctx, "sends "+repository)
	if err != nil {
		return err
	}
	defer release()
	return h.asPerson(ctx, look.Dir, nil, args...)
}

// removeClone deletes the folder. It goes to a hidden name first and is
// looked at again there: what came since the first look brings it back.
// ponytail: a home that is killed between the two leaves it under the hidden
// name, whole or in part; all of it but the ignored files is on its origin.
func (h *Home) removeClone(ctx context.Context, root string, r Repo, dir string, out *Declone) error {
	in, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer in.Close()
	gone := aside(r.Path, "removed", fmt.Sprint(os.Getpid()))
	if _, err := in.Lstat(filepath.FromSlash(gone)); !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%s is there already: look at it, and delete it yourself", gone)
	}
	if err := in.Rename(filepath.FromSlash(r.Path), filepath.FromSlash(gone)); err != nil {
		return err
	}
	at := r
	at.Common = filepath.Join(root, filepath.FromSlash(gone), ".git")
	at.Dir = filepath.Dir(at.Common)
	at.Worktrees = []Worktree{{Dir: at.Dir, Main: true}}
	out.Blocks, out.Ignored = []Block{}, []string{}
	err = h.onlyHere(ctx, at, dir, out)
	if err != nil || len(out.Blocks) > 0 {
		if _, there := in.Lstat(filepath.FromSlash(r.Path)); !errors.Is(there, fs.ErrNotExist) {
			return errors.Join(err, fmt.Errorf("it is in %s now: something else took its place", gone))
		}
		return errors.Join(err, in.Rename(filepath.FromSlash(gone), filepath.FromSlash(r.Path)))
	}
	if err := in.RemoveAll(filepath.FromSlash(gone)); err != nil {
		return fmt.Errorf("not all of it could be deleted, the rest is in %s: %w", gone, err)
	}
	_ = os.RemoveAll(h.cacheOf(r.Common))
	return nil
}

// onlyHere says what of the clone r is here alone, or in use. dir is where it
// was, for who works in it.
func (h *Home) onlyHere(ctx context.Context, r Repo, dir string, out *Declone) error {
	block := func(where, why string, a ...any) {
		out.Blocks = append(out.Blocks, Block{Where: where, Why: fmt.Sprintf(why, a...)})
	}
	git := func(args ...string) (string, error) {
		text, err := app.HomeGit(ctx, r.Dir, "", nil, "", append([]string{"--git-dir=" + r.Common, "--work-tree=" + r.Dir}, args...)...)
		return string(text), err
	}

	// in use
	if h.o.Runs != nil && h.o.Runs(r.Common) {
		block("", "its board is open: stop it first, or home when home opened it")
	}
	for _, w := range r.Worktrees {
		if !w.Main {
			block(w.Dir, "a worktree is there: remove it first")
		}
	}
	if entries, err := os.ReadDir(filepath.Join(r.Common, "worktrees")); err == nil && len(entries) > 0 && len(r.Worktrees) == 1 {
		block("", "it has a worktree that is not found: git worktree prune, when it is gone for good")
	}
	if h.o.Panes != nil {
		for _, p := range h.o.Panes(ctx) {
			if p == dir || strings.HasPrefix(p, dir+string(filepath.Separator)) {
				block(p, "a terminal is open there")
				break
			}
		}
	}
	for _, name := range []string{"MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "BISECT_LOG", "rebase-merge", "rebase-apply", "index.lock"} {
		if _, err := os.Lstat(filepath.Join(r.Common, name)); err == nil {
			block("", "git is in the middle of something there (%s)", name)
		}
	}
	if entries, err := os.ReadDir(filepath.Join(r.Common, "modules")); err == nil && len(entries) > 0 {
		block("", "it has submodules, which home does not look into")
	}

	// files
	text, err := git("status", "--porcelain=v1", "-z", "--untracked-files=normal", "--ignored=traditional", "--no-renames")
	if err != nil {
		return err
	}
	changed := 0
	for line := range strings.SplitSeq(text, "\x00") {
		if len(line) < 4 {
			continue
		}
		if line[:2] == "!!" {
			out.Ignored = append(out.Ignored, line[3:])
			continue
		}
		changed++
	}
	if changed > 0 {
		block("", "%s not committed", count(changed, "file is", "files are"))
	}
	// git status does not show a change of a file that it was told to skip
	if text, err = git("ls-files", "-v", "-z"); err != nil {
		return err
	}
	for line := range strings.SplitSeq(text, "\x00") {
		if len(line) < 3 || line[0] == 'H' {
			continue
		}
		if _, err := os.Lstat(filepath.Join(r.Dir, filepath.FromSlash(line[2:]))); err == nil {
			block("", "git was told to skip the changes of %s", app.PlainLine(line[2:]))
			break
		}
	}
	for _, name := range out.Ignored {
		if at := repositoryIn(filepath.Join(r.Dir, filepath.FromSlash(name))); at != "" {
			block(at, "another repository is in it")
		}
	}

	// hooks are in no commit either
	hooks, _ := os.ReadDir(filepath.Join(r.Common, "hooks"))
	for _, e := range hooks {
		if !strings.HasSuffix(e.Name(), ".sample") {
			out.Ignored = append(out.Ignored, ".git/hooks/"+e.Name())
		}
	}

	// commits: those that origin does not say it has
	if r.Origin == "" && ownConfig(r.Common, `[remote "origin"]`, "url") == "" {
		block("", "it has no origin: this is the only copy")
		return nil
	}
	theirs, err := h.askOrigin(ctx, r)
	if err != nil {
		block("", "its origin did not say what it has: %s", Short(app.NoCredentials(err.Error())))
		return nil
	}
	main := ""
	if text, err := git("symbolic-ref", "--quiet", "refs/remotes/origin/HEAD"); err == nil {
		main = "refs/heads/" + strings.TrimPrefix(strings.TrimSpace(text), "refs/remotes/origin/")
	}
	return h.unsentOf(ctx, r, theirs, git, block, func(ref string) {
		if strings.HasPrefix(ref, "refs/heads/") || strings.HasPrefix(ref, "refs/tags/") {
			b := &out.Blocks[len(out.Blocks)-1]
			b.Ref, b.Main = ref, ref == main || main == "" && (ref == "refs/heads/main" || ref == "refs/heads/master")
		}
	})
}

// unsentOf blocks for each ref whose commits are not among theirs.
func (h *Home) unsentOf(ctx context.Context, r Repo, theirs originRefs, git func(...string) (string, error), block func(where, why string, a ...any), sends func(ref string)) error {
	// what origin has, of what is here: git answers for the others "missing"
	var ask strings.Builder
	for id := range theirs.ids {
		ask.WriteString(id + "\n")
	}
	known := func() ([]byte, error) {
		return app.HomeGit(ctx, r.Dir, "", nil, ask.String(), "--git-dir="+r.Common, "cat-file", "--batch-check=%(objectname) %(objecttype)")
	}
	text, err := known()
	if err != nil {
		return err
	}
	args := []string{"--git-dir=" + r.Common, "-c", "core.hooksPath=" + os.DevNull, "fetch", "--quiet", "--no-tags", "--no-write-fetch-head", "--no-auto-maintenance", "--no-recurse-submodules", "--refmap=", "origin"}
	n := len(args)
	for ref, id := range theirs.at {
		if strings.HasPrefix(ref, "refs/heads/") && strings.Contains(string(text), id+" missing") {
			args = append(args, ref)
		}
	}
	if len(args) > n {
		// origin is ahead of the clone: its commits alone come, and no ref
		// or file changes. Without them, all that is behind looks unsent.
		if err := h.asPerson(ctx, r.Dir, nil, args...); err != nil {
			block("", "its origin did not say what it has: %s", Short(app.NoCredentials(err.Error())))
			return nil
		}
		if text, err = known(); err != nil {
			return err
		}
	}
	var sent strings.Builder // for rev-list --stdin
	for line := range strings.Lines(string(text)) {
		if id, kind, _ := strings.Cut(strings.TrimSpace(line), " "); kind == "commit" || kind == "tag" {
			sent.WriteString("^" + id + "\n")
		}
	}
	refs, err := git("for-each-ref", "--format=%(objectname) %(objecttype) %(refname)")
	if err != nil {
		return err
	}
	head, err := git("rev-parse", "--verify", "--quiet", "HEAD")
	if _, on := git("symbolic-ref", "--quiet", "HEAD"); err == nil && on != nil { // on no branch
		refs += strings.TrimSpace(head) + " commit HEAD\n"
	}
	for line := range strings.Lines(refs) {
		f := strings.Fields(line)
		if len(f) != 3 {
			continue
		}
		id, kind, ref := f[0], f[1], f[2]
		if theirs.ids[id] && (theirs.at[ref] == id || !strings.HasPrefix(ref, "refs/tags/")) {
			continue
		}
		name := app.PlainLine(strings.TrimPrefix(strings.TrimPrefix(ref, "refs/heads/"), "refs/tags/"))
		switch {
		case strings.HasPrefix(ref, "refs/remotes/"), strings.HasPrefix(ref, "refs/board-remotes/"):
			continue // what came from a remote
		case ref == "refs/stash":
			block("", "it has a stash")
			continue
		case strings.HasPrefix(ref, "refs/board/"):
			continue // below
		case kind != "commit" && kind != "tag":
			block(name, "it is not on origin")
			continue
		}
		text, err := app.HomeGit(ctx, r.Dir, "", nil, sent.String()+id+"\n", "--git-dir="+r.Common, "rev-list", "--count", "--stdin")
		if err != nil {
			return err
		}
		if n := strings.TrimSpace(string(text)); n != "0" {
			many := "commits are"
			if n == "1" {
				many = "commit is"
			}
			block(name, "%s %s not on origin", n, many)
			sends(ref)
		} else if strings.HasPrefix(ref, "refs/tags/") {
			block(name, "the tag is not on origin")
			sends(ref)
		}
	}
	return h.boardAlone(ctx, r.Common, theirs, git, block)
}

// boardAlone blocks for what of the board is on this computer only.
func (h *Home) boardAlone(ctx context.Context, common string, theirs originRefs, git func(...string) (string, error), block func(where, why string, a ...any)) error {
	for _, x := range [][]string{{"git-board", "server.json"}, {"board", "v2", "git-board", "lock"}, {"board/git-board", "inbox"}} {
		entries, err := os.ReadDir(filepath.Join(common, filepath.FromSlash(x[0])))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		for _, e := range entries {
			if n := e.Name(); !slices.Contains(x[1:], n) && !strings.HasSuffix(n, ".lock") {
				block("", "its board has %s, on this computer only", path.Join(x[0], app.PlainLine(n)))
			}
		}
	}
	refs, err := git("for-each-ref", "--format=%(objectname) %(refname)", "refs/board")
	if err != nil || refs == "" {
		return err
	}
	for line := range strings.Lines(refs) {
		id, ref, _ := strings.Cut(strings.TrimSpace(line), " ")
		if kind, _, _ := strings.Cut(strings.TrimPrefix(ref, "refs/board/"), "/"); !slices.Contains(app.Kinds, kind) && !theirs.ids[id] {
			block(app.PlainLine(ref), "it was not sent")
		}
	}
	n, err := unsent(ctx, common)
	if err != nil {
		return err
	}
	if n > 0 {
		block("", "%s of its board not sent", count(n, "change was", "changes were"))
	}
	return nil
}

func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// originRefs are the refs that an origin says it has.
type originRefs struct {
	at  map[string]string // a ref's name to its commit
	ids map[string]bool
}

// askOrigin asks a clone's origin for its refs, as the person's own git
// would: the answer has their names, and the commits they are at.
func (h *Home) askOrigin(ctx context.Context, r Repo) (originRefs, error) {
	ctx, end := context.WithTimeout(ctx, 40*time.Second)
	defer end()
	text, err := h.asPersonSays(ctx, r.Dir, nil, "--git-dir="+r.Common, "ls-remote", "--quiet", "origin")
	if err != nil {
		return originRefs{}, err
	}
	out := originRefs{at: map[string]string{}, ids: map[string]bool{}}
	for line := range strings.Lines(string(text)) {
		if id, ref, ok := strings.Cut(strings.TrimSpace(line), "\t"); ok {
			out.at[ref], out.ids[id] = id, true
		}
	}
	if len(out.ids) == 0 {
		return originRefs{}, errors.New("it is empty")
	}
	return out, nil
}

// repositoryIn is a repository in a folder that git ignores, "" for none.
// Packages are not looked into: their tools put them there again.
func repositoryIn(dir string) (at string) {
	seen := 0
	_ = filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return fs.SkipDir
		}
		if seen++; seen > maxFolders {
			return fs.SkipAll
		}
		if e.Name() == ".git" {
			at = filepath.Dir(p)
			return fs.SkipAll
		}
		if e.IsDir() && (e.Name() == "node_modules" || e.Name() == "site-packages") {
			return fs.SkipDir
		}
		return nil
	})
	return at
}

// Done is a worktree whose work is on the main branch of its origin.
type Done struct {
	Repository string   `json:"repository"`
	Dir        string   `json:"dir"`
	Branch     string   `json:"branch"`
	Ignored    []string `json:"ignored"` // which go too
}

// Tidy are the worktrees that are done: their last commit is on origin's
// main branch, nothing in them is uncommitted, and nobody is in one. With
// dirs it removes those of them, and says which went. The branch stays.
func (h *Home) Tidy(ctx context.Context, dirs []string) ([]Done, error) {
	h.mu.Lock()
	var repos []Repo
	if h.last != nil {
		repos = h.last.found.Repos
	}
	h.mu.Unlock()
	var panes []string
	if h.o.Panes != nil {
		panes = h.o.Panes(ctx)
	}
	out := []Done{}
	var failed error
	for _, r := range repos {
		if !cloned(r) {
			continue
		}
		for _, w := range r.Worktrees {
			if w.Main || dirs != nil && !slices.Contains(dirs, w.Dir) || slices.ContainsFunc(panes, func(p string) bool { return p == w.Dir || strings.HasPrefix(p, w.Dir+string(filepath.Separator)) }) {
				continue
			}
			ignored, ok := h.done(ctx, r, w)
			if !ok {
				continue
			}
			if dirs != nil {
				// not --force: git itself refuses one with changes, or locked
				if err := h.asPerson(ctx, filepath.Dir(w.Dir), nil, "--git-dir="+r.Common, "worktree", "remove", w.Dir); err != nil {
					failed = errors.Join(failed, fmt.Errorf("%s: %w", w.Dir, err))
					continue
				}
			}
			out = append(out, Done{Repository: r.Path, Dir: w.Dir, Branch: w.Branch, Ignored: ignored})
		}
	}
	if dirs != nil && len(out) == 0 && failed == nil {
		failed = &app.Error{Class: app.Usage, Err: errors.New("none of them is done: look again")}
	}
	return out, failed
}

// done says that a worktree can go, and what git ignores in it.
func (h *Home) done(ctx context.Context, r Repo, w Worktree) (ignored []string, ok bool) {
	git := func(args ...string) (string, error) {
		text, err := app.HomeGit(ctx, w.Dir, "", nil, "", append([]string{"-C", w.Dir}, args...)...)
		return strings.TrimRight(string(text), "\n"), err
	}
	at, err := git("rev-parse", "--absolute-git-dir")
	if err != nil {
		return nil, false
	}
	if _, err := os.Lstat(filepath.Join(at, "locked")); err == nil {
		return nil, false
	}
	main := ""
	for _, ref := range []string{"refs/remotes/origin/HEAD", "refs/remotes/origin/main", "refs/remotes/origin/master"} {
		if main, err = git("rev-parse", "--verify", "--quiet", ref+"^{commit}"); err == nil {
			break
		}
	}
	head, herr := git("rev-parse", "--verify", "--quiet", "HEAD^{commit}")
	if err != nil || herr != nil || main == "" {
		return nil, false
	}
	// one that is where main is did nothing yet, or was just made
	if head == main {
		return nil, false
	}
	if _, err := git("merge-base", "--is-ancestor", head, main); err != nil {
		return nil, false
	}
	// a new one that main went past: its branch never had a commit of its own
	if log, err := git("reflog", "show", "--format=%H", "HEAD"); err != nil || len(strings.Fields(log)) < 2 {
		return nil, false
	}
	text, err := git("status", "--porcelain=v1", "-z", "--ignored=traditional", "--no-renames")
	if err != nil {
		return nil, false
	}
	ignored = []string{}
	for line := range strings.SplitSeq(text, "\x00") {
		if len(line) < 4 {
			continue
		}
		if line[:2] != "!!" {
			return nil, false
		}
		ignored = append(ignored, line[3:])
	}
	return ignored, true
}

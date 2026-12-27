package home

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/forge"
)

// Getting the code of any repository, and a worktree for a new branch: acts
// of the person, with their own git.

// repositoryAt reads what a person pastes: a page's address, a clone's, or
// host/path. url is what git is asked with.
func repositoryAt(text string) (at issues.Place, url string, err error) {
	bad := &app.Error{Class: app.Usage, Err: fmt.Errorf("%s: name a repository with its host, as github.com/lab-a/maps, or paste its address", app.PlainLine(text))}
	text = strings.TrimSpace(text)
	if text == "" || strings.HasPrefix(text, "-") {
		return at, "", bad
	}
	full := text
	if !strings.Contains(text, "://") && !strings.Contains(text, "@") {
		full = "https://" + text
	}
	host, p, ok := forge.WebPlace(strings.TrimSuffix(full, "/"))
	if !ok {
		return at, "", bad
	}
	host = strings.ToLower(host)
	page, _, _ := strings.Cut(p, "/-/") // a page of GitLab's in a project
	if parts := strings.Split(page, "/"); host == "github.com" && len(parts) > 2 {
		page = strings.Join(parts[:2], "/")
	}
	at, ok = issues.NewPlace(host, page)
	if !ok || unsafe(page) != "" || !strings.Contains(page, "/") {
		return at, "", bad
	}
	if page != p || strings.HasPrefix(full, "http") {
		return at, app.CloneURL(at.Host, at.Path), nil
	}
	return at, full, nil
}

// Clone gets the code of a repository, in the folder host/path of home's.
// One of an organization of this folder is got as Get does.
func (h *Home) Clone(ctx context.Context, text string) (dir string, err error) {
	at, url, err := repositoryAt(text)
	if err != nil {
		return "", err
	}
	dir, err = h.Get(ctx, at.String())
	if missing := (*app.Error)(nil); !errors.As(err, &missing) || missing.Class != app.NotFound {
		return dir, err
	}
	release, err := h.alone(ctx, "gets the code of "+at.String())
	if err != nil {
		return "", err
	}
	defer release()
	return h.cloneTo(ctx, at, url, nil)
}

// cloneTo clones url in the folder at of home's. login is for a forge that
// home asked; nil leaves it to the person's git.
func (h *Home) cloneTo(ctx context.Context, at issues.Place, url string, login [][2]string) (dir string, err error) {
	folder, err := real(h.o.Folder)
	if err != nil {
		return "", err
	}
	missing, why := freePlace(folder, at.String(), nil)
	if why != "" {
		return "", &app.Error{Class: app.Usage, Err: errors.New(why)}
	}
	root, err := os.OpenRoot(folder)
	if err != nil {
		return "", err
	}
	defer root.Close()
	for _, d := range missing {
		if err := root.Mkdir(filepath.FromSlash(d), 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
			return "", err
		}
	}
	// beside its place, then moved there: nobody meets half of one
	now := aside(at.String(), "clone", fmt.Sprint(os.Getpid()))
	err = h.asPerson(ctx, folder, login, "clone", "--quiet", "--", url, filepath.Join(folder, filepath.FromSlash(now)))
	if err == nil {
		err = root.Rename(filepath.FromSlash(now), filepath.FromSlash(at.String()))
	}
	if err != nil {
		_ = root.RemoveAll(filepath.FromSlash(now))
		for i := len(missing) - 1; i >= 0; i-- {
			_ = root.Remove(filepath.FromSlash(missing[i])) // but one with something in it
		}
		return "", app.Waited(ctx, err)
	}
	return filepath.Join(folder, filepath.FromSlash(at.String())), nil
}

// Tree is a worktree to make, and with what.
type Tree struct {
	Dir      string   `json:"dir,omitempty"` // where; "" when its tool says
	Command  []string `json:"command"`       // for the person to read
	Terminal bool     `json:"terminal"`      // it runs in their terminal
}

// NewTree says how a worktree for a branch would be made, and with do makes
// it: with the tool that the repository has settings for, which runs in the
// person's terminal, else with git.
func (h *Home) NewTree(ctx context.Context, repository, branch string, do bool) (Tree, error) {
	r, ok := h.Repo(repository)
	if !ok || !cloned(r) {
		return Tree{}, &app.Error{Class: app.Usage, Err: errors.New("no code of it here: get it first")}
	}
	return h.newTree(ctx, r, branch, do)
}

func (h *Home) newTree(ctx context.Context, r Repo, branch string, do bool) (Tree, error) {
	usage := func(format string, a ...any) error {
		return &app.Error{Class: app.Usage, Err: fmt.Errorf(format, a...)}
	}
	// these name things and run nothing
	ask := func(args ...string) ([]byte, error) { return h.asPersonSays(ctx, r.Dir, nil, args...) }
	branch = strings.TrimSpace(branch)
	if strings.HasPrefix(branch, "-") {
		return Tree{}, usage("%s is no name for a branch", app.PlainLine(branch))
	}
	if _, err := ask("check-ref-format", "refs/heads/"+branch); err != nil {
		return Tree{}, usage("%s is no name for a branch", cmp.Or(app.PlainLine(branch), "nothing"))
	}
	for _, w := range r.Worktrees {
		if w.Branch == branch {
			return Tree{}, usage("%s is in %s already", branch, w.Dir)
		}
	}
	_, err := ask("--git-dir="+r.Common, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch)
	there := err == nil
	d := h.desk()
	for _, tool := range []struct{ file, bin, does string }{{"wtx.toml", "wtx", "go"}, {".config/wt.toml", "wt", "switch"}} {
		if _, err := os.Stat(filepath.Join(r.Dir, filepath.FromSlash(tool.file))); err != nil {
			continue
		}
		if _, err := d.look(tool.bin); err != nil {
			continue
		}
		t := Tree{Command: []string{tool.bin, tool.does, branch}, Terminal: true}
		if tool.bin == "wt" && !there {
			t.Command = []string{"wt", "switch", "--create", branch}
		}
		if !do {
			return t, nil
		}
		s, err := readSettings()
		if err != nil {
			return t, err
		}
		_, terminal, all := d.chosen(s)
		if all.Why != "" {
			return t, usage("%s. Run it yourself in %s: %s", all.Why, r.Dir, strings.Join(t.Command, " "))
		}
		return t, d.in(ctx, terminal, r.Dir, d.stays(t.Command))
	}
	main := r.Dir
	if len(r.Worktrees) > 0 {
		main = r.Worktrees[0].Dir
	}
	t := Tree{Dir: filepath.Join(filepath.Dir(main), filepath.Base(main)+"-"+strings.ReplaceAll(branch, "/", "-"))}
	if _, err := os.Lstat(t.Dir); !errors.Is(err, fs.ErrNotExist) {
		return t, usage("something else is at %s", t.Dir)
	}
	t.Command = []string{"git", "worktree", "add"}
	if there {
		t.Command = append(t.Command, t.Dir, branch)
	} else {
		t.Command = append(t.Command, "-b", branch, t.Dir)
		if _, err := ask("--git-dir="+r.Common, "rev-parse", "--verify", "--quiet", "refs/remotes/origin/HEAD"); err == nil {
			t.Command = append(t.Command, "--no-track", "origin/HEAD")
		}
	}
	if !do {
		return t, nil
	}
	return t, h.asPerson(ctx, r.Dir, nil, append([]string{"--git-dir=" + r.Common}, t.Command[1:]...)...)
}

// CloneOf is the address, host/path, of what a person pastes.
func CloneOf(text string) (string, error) {
	at, _, err := repositoryAt(text)
	if err != nil {
		return "", err
	}
	return at.String(), nil
}

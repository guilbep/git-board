package home

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/store"
	gitstore "github.com/guilbep/git-board/store/git"
)

// Beside a clone that a person made, home keeps a copy of its board, joined
// with the forge's. The clone is read, and never written in.

func (h *Home) copyOf(common string) string { return filepath.Join(h.cacheOf(common), "copy.git") }

// makeCopy is the copy beside a clone, made when it isn't there.
func (h *Home) makeCopy(ctx context.Context, common string) (string, error) {
	at := h.copyOf(common)
	return at, h.makeBare(ctx, at)
}

// makeBare makes an empty git directory with a config, whole or not at all.
// One that is there stays as it is.
func (h *Home) makeBare(ctx context.Context, at string, config ...[2]string) error {
	if isGitDir(at) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
		return err
	}
	now, err := os.MkdirTemp(filepath.Dir(at), "copy-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(now)
	if _, err := h.git(ctx, "", nil, "init", "-q", "--bare", "--template=", now); err != nil {
		return err
	}
	for _, kv := range config {
		if _, err := h.git(ctx, "", nil, "--git-dir="+now, "config", kv[0], kv[1]); err != nil {
			return err
		}
	}
	if err := os.Rename(now, at); err != nil && !isGitDir(at) {
		return err
	}
	return nil
}

// joinedFile says of which state of the clone's board a copy is.
const joinedFile = "joined"

// join brings the board of a clone in its copy, when it moved. git reads
// the clone as it reads a remote: it changes nothing there, and runs
// nothing that its config names.
func (h *Home) join(ctx context.Context, s *gitstore.Store, copied string, c Repo, had []store.Head, remotes ...string) error {
	mark := boardMark(c.Common) // before the read: what moves meanwhile is read again
	if had, _ := os.ReadFile(filepath.Join(copied, joinedFile)); string(had) != mark {
		if _, err := h.git(ctx, "file", nil, append([]string{"--git-dir=" + copied}, fetchArgs(c.Common, "clone")...)...); err != nil {
			return err
		}
	}
	if err := h.settle(ctx, s, copied, had, remotes...); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(copied, joinedFile), []byte(mark), 0o600)
}

// boardMark names the state of a clone's board refs, without git.
func boardMark(common string) string {
	h := sha256.New()
	at := func(p string) {
		if st, err := os.Stat(p); err == nil {
			fmt.Fprintf(h, "%s %d %d\n", p, st.Size(), st.ModTime().UnixNano())
		}
	}
	at(filepath.Join(common, "packed-refs"))
	_ = filepath.WalkDir(filepath.Join(common, "refs", "board"), func(p string, e fs.DirEntry, err error) error {
		if err == nil && e.IsDir() {
			at(p)
		}
		return nil
	})
	return hex.EncodeToString(h.Sum(nil))
}

// caughtUp joins a clone's copy again when the clone moved, and counts the
// issues that have something the clone lacks.
func (h *Home) caughtUp(ctx context.Context, c Repo) (news int, err error) {
	s, err := gitstore.OpenGitDir(c.copy)
	if err != nil {
		return 0, err
	}
	defer s.Close()
	if had, _ := os.ReadFile(filepath.Join(c.copy, joinedFile)); string(had) != boardMark(c.Common) {
		had, err := s.Heads(ctx, app.Kinds...)
		if err != nil {
			return 0, err
		}
		remotes := []string{"origin", "clone"}
		if _, err := os.Lstat(filepath.Join(c.copy, uncheckedFile)); err == nil {
			remotes, had = remotes[1:], nil // the clone's own news counts all the same
		}
		if err := h.join(ctx, s, c.copy, c, had, remotes...); err != nil {
			return 0, err
		}
	}
	theirs, err := s.Heads(ctx, "issue")
	if err != nil {
		return 0, err
	}
	own, err := gitstore.OpenGitDir(c.Common)
	if err != nil {
		return 0, err
	}
	defer own.Close()
	ours, err := own.Heads(ctx, "issue")
	if err != nil {
		return 0, err
	}
	for _, x := range theirs {
		if !slices.Contains(ours, x) {
			news++
		}
	}
	return news, nil
}

// CatchUp brings what home's copy has into the board of a clone, for a
// person who opens it there: home showed it. The copy is of the clone's
// repository by the forge's id, so nothing is asked of the name that the
// clone's origin has, and no network is needed. It is the one write of
// home's in a clone, and it adds to the board's refs alone.
func (h *Home) CatchUp(ctx context.Context, r Repo) error {
	now := Repo{Common: r.Common, Origin: originOf(r.Common)}
	if r.copy == "" || r.of == "" || h.readFor(now) != r.of || !r.gitBoard() {
		return nil
	}
	if n, err := h.caughtUp(ctx, r); err != nil || n == 0 {
		return err
	}
	marks, err := h.git(ctx, "", nil, "--git-dir="+r.copy, "for-each-ref", "--format=%(objectname)", "refs/board-remotes/origin/reset", "refs/board-remotes/clone/reset")
	if err != nil {
		return err
	}
	if m := strings.Fields(string(marks)); len(m) == 1 || len(m) == 2 && m[0] != m[1] {
		return errors.New("its board was started over on one side: git board pull says what settles it")
	}
	const from = "git-board-home" // while it lasts
	args := []string{"--git-dir=" + r.Common, "fetch", "--quiet", "--prune", "--no-tags", "--no-write-fetch-head", r.copy}
	for _, k := range app.Kinds {
		args = append(args, "+refs/board/"+k+"/*:refs/board-remotes/"+from+"/"+k+"/*")
	}
	_, err = h.git(ctx, "file", nil, args...)
	if err == nil {
		var s *gitstore.Store
		if s, err = gitstore.OpenGitDir(r.Common); err == nil {
			_, err = s.Merge(ctx, from, app.Kinds...)
			s.Close()
		}
	}
	clean := context.WithoutCancel(ctx)
	refs, lerr := h.git(clean, "", nil, "--git-dir="+r.Common, "for-each-ref", "--format=delete %(refname)", "refs/board-remotes/"+from+"/")
	if lerr == nil && len(refs) > 0 {
		_, lerr = app.HomeGit(clean, h.o.Cache, "", nil, string(refs), "--git-dir="+r.Common, "update-ref", "--stdin")
	}
	return errors.Join(err, lerr)
}

// Get brings the code of a repository of an organization to its folder, as
// git clone would. From then on the folder is the person's. It asks the
// forge with the login that home found, and its hooks are the person's own
// (init.templateDir).
func (h *Home) Get(ctx context.Context, address string) (dir string, err error) {
	release, err := h.alone(ctx, "gets the code of "+address)
	if err != nil {
		return "", err
	}
	defer release()
	_, all, err := h.organizations()
	if err != nil {
		return "", err
	}
	address = strings.TrimSuffix(strings.TrimPrefix(address, "https://"), "/")
	for _, o := range all {
		l := h.list(o)
		for _, r := range l.Repos {
			if strings.EqualFold(l.path(r), address) && !r.Gone {
				return h.get(ctx, l, r)
			}
		}
	}
	return "", &app.Error{Class: app.NotFound, Err: fmt.Errorf("%s is in no organization of this folder", app.PlainLine(address))}
}

func (h *Home) get(ctx context.Context, l *listed, r *listedRepo) (string, error) {
	usage := func(format string, a ...any) error {
		return &app.Error{Class: app.Usage, Err: fmt.Errorf(format, a...)}
	}
	if r.Refused != "" {
		return "", usage("%s gets no folder: %s", app.PlainLine(r.Path), r.Refused)
	}
	was := l.path(r)
	ctx, org, end, err := h.again(ctx, l)
	if err != nil {
		return "", err
	}
	defer end()
	return h.getFrom(ctx, org, l, r, was)
}

// again reads the list of an organization from its forge: since the last
// one, another repository can have a name.
func (h *Home) again(ctx context.Context, l *listed) (context.Context, *app.Organization, func(), error) {
	ctx, org, end, err := h.open(ctx, l.Organization)
	if err != nil {
		return ctx, nil, nil, err
	}
	repos, err := org.Repositories(ctx)
	if err != nil {
		err = app.Waited(ctx, err)
	} else {
		l.merge(repos, time.Now())
		err = h.moves(l)
	}
	if err != nil {
		end()
		return ctx, nil, nil, err
	}
	return ctx, org, end, nil
}

// getFrom gets the code of a repository that was at was, by a list that was
// read just now.
func (h *Home) getFrom(ctx context.Context, org *app.Organization, l *listed, r *listedRepo, was string) (string, error) {
	usage := func(format string, a ...any) error {
		return &app.Error{Class: app.Usage, Err: fmt.Errorf(format, a...)}
	}
	if r.Branch == "" || strings.HasPrefix(r.Branch, "-") {
		return "", usage("%s has no code on its forge yet", l.path(r))
	}
	if r.Gone || !strings.EqualFold(was, l.path(r)) || r.Refused != "" {
		return "", usage("%s changed on its forge: git board home refresh, then look again", was)
	}
	found, err := h.find(ctx, l)
	if err != nil {
		return "", err
	}
	if r.Made == "" {
		if c := l.clones(r, clonesOf(found.Repos)); len(c) > 0 {
			return "", usage("%s is cloned already: %s", l.path(r), c[0].Dir)
		}
		if err := h.makeFolder(ctx, l, r); err != nil {
			return "", err
		}
		if r.Made == "" {
			return "", usage("%s gets no folder: %s", l.path(r), r.Refused)
		}
	}
	root, err := os.OpenRoot(l.Root)
	if err != nil {
		return "", err
	}
	defer root.Close()
	// stopped before the end it has code and no file: that goes on
	if why, err := plain(root, r.Made, r); err != nil {
		return "", err
	} else if why != "" && why != hasCode {
		return "", usage("%s is yours: %s", r.Made, why)
	}
	dir := filepath.Join(l.Root, filepath.FromSlash(r.Made))
	_, login := org.Git(r.Path)
	for _, args := range [][]string{
		{"fetch", "--quiet", "origin"},
		{"switch", "--quiet", "--guess", r.Branch},
		{"init", "-q"}, // a second one adds the person's own hooks
	} {
		if args[0] == "switch" { // the settings come with the code
			if err := os.Remove(app.HomeSettings(filepath.Join(dir, ".git"))); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return "", err
			}
		}
		if err := h.asPerson(ctx, dir, login, args...); err != nil {
			return "", app.Waited(ctx, err)
		}
	}
	common := filepath.Join(dir, ".git")
	if err := h.readsFor(Repo{Common: common, Origin: originOf(common)}, l.key(r)); err != nil {
		return "", err
	}
	r.Made, r.Config, r.Settings = "", "", "" // it is the person's now
	return dir, h.save(l)
}

// asPerson runs a git that a person asked for, with their environment. The
// login goes in that alone, to its host alone.
func (h *Home) asPerson(ctx context.Context, dir string, login [][2]string, args ...string) error {
	_, err := h.asPersonSays(ctx, dir, login, args...)
	return err
}

// asPersonSays is asPerson, with what git answers.
func (h *Home) asPersonSays(ctx context.Context, dir string, login [][2]string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	n := 0
	for _, kv := range h.Before {
		if v, ok := strings.CutPrefix(kv, "GIT_CONFIG_COUNT="); ok {
			n, _ = strconv.Atoi(v)
		}
		if !strings.HasPrefix(kv, "GIT_TRACE") && !strings.HasPrefix(kv, "GIT_CURL_VERBOSE") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	if login != nil { // it stays on its host; the person's own git does as they set it
		login = append([][2]string{{"http.followRedirects", "false"}}, login...)
	}
	for i, kv := range login {
		cmd.Env = append(cmd.Env, fmt.Sprintf("GIT_CONFIG_KEY_%d=%s", n+i, kv[0]), fmt.Sprintf("GIT_CONFIG_VALUE_%d=%s", n+i, kv[1]), fmt.Sprintf("GIT_CONFIG_COUNT=%d", n+i+1))
	}
	// dir's own repository counts, and none above it: its settings could send
	// this elsewhere
	cmd.Env = append(cmd.Env, "GIT_TERMINAL_PROMPT=0", "LC_ALL=C", "GIT_CEILING_DIRECTORIES="+filepath.Dir(dir))
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = 5 * time.Second
	var out, said bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &said
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		what := args[slices.IndexFunc(args, func(a string) bool { return !strings.HasPrefix(a, "-") && !strings.Contains(a, "=") })]
		return nil, fmt.Errorf("git %s: %s", what, app.PlainLine(app.NoCredentials(said.String()+out.String())))
	}
	return out.Bytes(), nil
}

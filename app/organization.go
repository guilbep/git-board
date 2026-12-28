package app

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/guilbep/git-board/conf"
	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/forgejo"
	"github.com/guilbep/git-board/forge/github"
	"github.com/guilbep/git-board/forge/gitlab"
)

// Organization is a GitHub or Forgejo organization, a GitLab group with its
// subgroups, or the person's own account, on their forge: read, and never
// written to. It has no way to write.
type Organization struct {
	Place issues.Place
	Login string // who the token is
	o     owner
	asks  *http.Client // for Refs
	deaf  atomic.Bool  // it got no answer: git is asked
}

type owner interface {
	Me(context.Context) (forge.Account, error)
	Token() string
	Repositories(context.Context) ([]forge.Repository, error)
	File(ctx context.Context, r forge.Repository, name string) ([]byte, error)
	Changed(context.Context, forge.Cursor) (ids []string, next forge.Cursor, more bool, err error)
	Issues(context.Context, forge.Repository, forge.Cursor) (out []forge.Listed, next forge.Cursor, more bool, err error)
	Comments(ctx context.Context, r forge.Repository, number string) ([]forge.Comment, error)
	Notices(ctx context.Context, since string) (forge.Notices, error)
	Fork(ctx context.Context, path string) (fork string, err error)
}

// OrganizationKind is the kind of forge at host: named, or what the host
// says; a usage error when neither does.
func OrganizationKind(host, named string) (string, error) {
	if kind := forge.Kind(named); kind != "" {
		return kind, nil
	}
	if named != "" {
		return "", &Error{Class: Usage, Err: fmt.Errorf("--kind %s: "+forge.Kinds, named)}
	}
	if kind := forge.KindOf(host); kind != "" {
		return kind, nil
	}
	return "", &Error{Class: Usage, Err: fmt.Errorf("%s: what kind of forge is it? --kind "+forge.Kinds, host)}
}

// OpenOrganization finds the token for the organization's host as a sync
// does (ADR 0010), and who it is. ctx is hurried: a forge that asks to
// wait is a ForgeWait.
func OpenOrganization(ctx context.Context, p issues.Place, kind string) (*Organization, error) {
	t := forge.Table{Name: p.Host, Kind: kind, Host: p.Host, Project: p.Path}
	out := &Organization{Place: p, asks: newAsks()}
	var err error
	switch kind {
	case "github":
		o := github.Options{Project: p.Path, Host: p.Host}
		if base := baseURL(t); strings.HasPrefix(base, "http://") { // a loopback host: a test's
			o.API = base + "/api/v3"
		} else if p.Host == "github.com" {
			o.API = GitHubAPI
		}
		out.o, err = github.NewOwner(ctx, o)
	case "forgejo":
		out.o, err = forgejo.NewOwner(ctx, baseURL(t), p.Path, "")
	default:
		out.o, err = gitlab.NewGroup(ctx, baseURL(t), p.Path, "")
	}
	if err != nil {
		if errors.Is(err, forge.ErrNoToken) {
			err = &Error{Class: Usage, Err: fmt.Errorf("no login for %s on this computer: %s", p.Host, howToLogin(kind, p.Host))}
		}
		return nil, err
	}
	me, err := out.o.Me(ctx)
	if err != nil {
		return nil, refusedLogin(err, p.Host)
	}
	out.Login = me.Login
	return out, nil
}

func howToLogin(kind, host string) string {
	switch kind {
	case "forgejo":
		return "give git's credential helper a token that reads repositories, issues, organizations, notifications and the user for " + host + " (git credential approve)"
	case "github":
		return "gh auth login --hostname " + host + ", or git's credential helper"
	}
	return "give git's credential helper a token with read_api and read_repository for " + host + " (git credential approve)"
}

func refusedLogin(err error, host string) error {
	if github.Refused(err) || strings.Contains(err.Error(), ": 401 ") {
		return fmt.Errorf("%s refuses the login found on this computer: %w", host, err)
	}
	return err
}

// Repositories are the organization's.
func (o *Organization) Repositories(ctx context.Context) ([]forge.Repository, error) {
	out, err := o.o.Repositories(ctx)
	if errors.Is(err, forge.ErrMoved) {
		return nil, &Error{Class: NotFound, Err: fmt.Errorf("%s has another address now: %s redirects, which git-board does not follow with your login. Open its page to see its name, and add that", o.Place, o.Place.Host)}
	}
	if errors.Is(err, forge.ErrNotFound) {
		return nil, &Error{Class: NotFound, Err: fmt.Errorf("%s: no organization, group or account of your own with that name, or %s can't see it", o.Place, cmp.Or(o.Login, "this login"))}
	}
	return out, refusedOr(err, o.Place.Host)
}

func refusedOr(err error, host string) error {
	if err == nil {
		return nil
	}
	return refusedLogin(err, host)
}

// Notices are what the host's own list has for the login, of all its
// repositories.
func (o *Organization) Notices(ctx context.Context, since string) (forge.Notices, error) {
	out, err := o.o.Notices(ctx, since)
	if errors.Is(err, forge.ErrNoList) {
		if _, ok := o.o.(*github.Owner); ok {
			return out, fmt.Errorf("%s gives its notifications to a classic token alone, with the scope notifications or repo: this login has another one", o.Place.Host)
		}
		return out, fmt.Errorf("%s gives its to-dos to a token with read_api or api: this login has another one", o.Place.Host)
	}
	return out, refusedOr(err, o.Place.Host)
}

// Fork makes a copy of the repository at path in the login's own account, and
// answers its path. It is the one thing that home writes on a forge, for a
// person who said yes to it.
func (o *Organization) Fork(ctx context.Context, path string) (string, error) {
	fork, err := o.o.Fork(ctx, path)
	if errors.Is(err, forge.ErrRefused) {
		return "", fmt.Errorf("%s does not let this login fork: it can lack the right to write (on GitLab the scope api), or the owner forbids forks: %w", o.Place.Host, err)
	}
	return fork, refusedOr(err, o.Place.Host)
}

// Settings is the .git-board.toml of a repository's default branch; nil
// for none.
func (o *Organization) Settings(ctx context.Context, r forge.Repository) ([]byte, error) {
	data, err := o.o.File(ctx, r, conf.FileName)
	if errors.Is(err, forge.ErrNotFound) {
		return nil, nil
	}
	if err == nil && len(data) > 1<<20 {
		err = fmt.Errorf("%s is too large", conf.FileName)
	}
	return data, err
}

// Git is how git reads the repository at path of the organization's host:
// its address, and the config that carries the login. That goes to this
// host alone, in the environment of one git: never in a file, an argument
// or an address.
func (o *Organization) Git(path string) (url string, config [][2]string) {
	return CloneURL(o.Place.Host, path), [][2]string{{"http." + baseURL(forge.Table{Host: o.Place.Host}) + "/.extraHeader", "Authorization: " + o.basic()}}
}

// ForgeWait is a forge that asks to wait, or doesn't answer: it is asked
// nothing more now.
type ForgeWait struct {
	Why   string // GitHub's rate limit
	Until time.Time
}

func (w *ForgeWait) Error() string {
	at := w.Until.Local()
	if time.Until(at) < time.Minute {
		return w.Why + ": try again in a moment"
	}
	return fmt.Sprintf("%s: wait until %s", w.Why, at.Format("15:04"))
}

// patient is the longest wait that a person in front of a page is made to
// sit out.
const patient = 5 * time.Second

// Hurried is ctx in which a forge that asks to wait longer than some
// seconds ends the work: Waited then says what it asked.
func Hurried(ctx context.Context) (_ context.Context, cancel func()) {
	ctx, stop := context.WithCancelCause(ctx)
	return forge.WithWaits(ctx, func(w forge.Wait) {
		if w.For > patient {
			stop(&ForgeWait{w.Why, time.Now().Add(w.For)})
		}
	}), func() { stop(nil) }
}

// Waited is err, or the wait that ended the work.
func Waited(ctx context.Context, err error) error {
	if w := (*ForgeWait)(nil); err != nil && errors.As(context.Cause(ctx), &w) {
		return w
	}
	return err
}

// CloneURL is the https address of a repository on a forge.
func CloneURL(host, path string) string {
	return baseURL(forge.Table{Host: host}) + "/" + path + ".git"
}

// HomeGit runs one git for git-board home, in the environment of a sealed
// process (SealGit): no hook, no prompt, no program that a repository
// names. It runs in dir, which is in no repository: one there could name a
// proxy. protocols are those it may use, as https:ssh; "" for none. No
// redirect is followed, so a login that config carries stays on its host;
// what comes is checked. config goes in the environment alone, never in an
// argument that another user of the computer can read. The person's own
// global config counts: their proxy, their certificates, their insteadOf.
func HomeGit(ctx context.Context, dir, protocols string, config [][2]string, stdin string, args ...string) ([]byte, error) {
	if !sealed.Load() {
		return nil, errors.New("HomeGit before SealGit")
	}
	ctx, end := context.WithTimeout(ctx, homeGitTime)
	defer end()
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir, cmd.Stdin = dir, strings.NewReader(stdin)
	cmd.Env = slices.DeleteFunc(os.Environ(), func(kv string) bool { // a trace would print the login
		return strings.HasPrefix(kv, "GIT_TRACE") || strings.HasPrefix(kv, "GIT_CURL_VERBOSE")
	})
	n, _ := strconv.Atoi(os.Getenv("GIT_CONFIG_COUNT"))
	for i, kv := range append([][2]string{
		{"http.followRedirects", "false"}, {"fetch.fsckObjects", "true"}, {"transfer.fsckObjects", "true"},
		{"gc.auto", "0"}, {"maintenance.auto", "false"}, {"fetch.recurseSubmodules", "false"},
	}, config...) {
		cmd.Env = append(cmd.Env, fmt.Sprintf("GIT_CONFIG_KEY_%d=%s", n+i, kv[0]), fmt.Sprintf("GIT_CONFIG_VALUE_%d=%s", n+i, kv[1]), fmt.Sprintf("GIT_CONFIG_COUNT=%d", n+i+1))
	}
	cmd.Env = append(cmd.Env, "GIT_ALLOW_PROTOCOL="+cmp.Or(protocols, "none"), "GIT_DEFAULT_REF_FORMAT=files", "GIT_DEFAULT_HASH=sha1", "GIT_CEILING_DIRECTORIES="+filepath.Dir(dir), "LC_ALL=C")
	if os.Getenv("GIT_SSH_COMMAND") == "" { // ssh asks on the terminal itself
		cmd.Env = append(cmd.Env, "GIT_SSH_COMMAND=ssh -o BatchMode=yes -o ConnectTimeout=20")
	}
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = 3 * time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if cause := ctx.Err(); cause != nil {
			err = cause
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, fmt.Errorf("%w in %s", ErrSilent, homeGitTime)
		}
		if errors.Is(err, context.Canceled) {
			return nil, err
		}
		why := PlainLine(NoCredentials(cmp.Or(lastLine(stderr.String()), err.Error())))
		if silent(stderr.String()) {
			return nil, fmt.Errorf("%w: %s", ErrSilent, why)
		}
		return nil, errors.New(why)
	}
	return stdout.Bytes(), nil
}

// ErrSilent is a forge that git got no answer of, or one that is broken
// (5xx) or asks to wait (429): the next repository would get the same.
var ErrSilent = errors.New("no answer")

// silent reads that in what git says, in English (LC_ALL=C).
func silent(said string) bool {
	if _, code, ok := strings.Cut(said, "returned error: "); ok {
		return code[0] == '5' || strings.HasPrefix(code, "429")
	}
	for _, s := range []string{"unable to access ", "ssh: connect to host", "Connection closed", "Connection timed out", "Connection reset", "hung up", "RPC failed"} {
		if strings.Contains(said, s) {
			return true
		}
	}
	return false
}

// homeGitTime is what one git of home gets.
const homeGitTime = 2 * time.Minute

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return lines[len(lines)-1]
}

// HomeSettings is where home keeps the .git-board.toml of a repository
// whose code is not here (ADR 0026).
func HomeSettings(gitDir string) string { return filepath.Join(gitDir, "board", "home-settings.toml") }

// settingsPath is the settings' file of a repository: path, or
// while it has no code (no index), the one that home keeps.
func settingsPath(path string) string {
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		return path
	}
	gitDir := filepath.Join(filepath.Dir(path), ".git")
	if _, err := os.Lstat(filepath.Join(gitDir, "index")); !errors.Is(err, fs.ErrNotExist) {
		return path
	}
	kept := HomeSettings(gitDir)
	if st, err := os.Lstat(kept); err != nil || !st.Mode().IsRegular() || st.Size() > 1<<20 {
		return path
	}
	return kept
}

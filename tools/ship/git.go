package ship

import (
	"bytes"
	"context"
	"crypto/sha1" //nolint:gosec // a cache directory name, not security
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/guilbep/git-board/domain/releases"
)

// Git runs git in dir and returns trimmed stdout; the error carries stderr.
func Git(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	cmd.Cancel, cmd.WaitDelay = func() error { return cmd.Process.Signal(os.Interrupt) }, 5*time.Second // git then removes its lock files
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(errb.String()))
	}
	return strings.TrimSpace(out.String()), nil
}

// PushCheckTimeout is how long CanPush waits for a remote.
var PushCheckTimeout = 20 * time.Second

// CanPush asks remote whether it takes a push from this clone: a dry run
// of a tag's push, which opens the remote's receiving side and sends
// nothing. A fork's upstream refuses there, before any tag is made
// (GB-31). The error is the remote's own words. The clone's pre-push hook
// does not run for it: it can take minutes, or write. It runs for the push
// of the tag.
func CanPush(ctx context.Context, dir, remote string) error {
	ctx, cancel := context.WithTimeout(ctx, PushCheckTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "push", "--dry-run", "--no-verify", "--porcelain", remote, "HEAD:refs/tags/git-board-push-check")
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return fmt.Errorf("%s didn't answer in %s", remote, PushCheckTimeout)
	}
	why := strings.TrimSpace(string(out))
	if i := strings.LastIndex(why, "\n"); i >= 0 && strings.HasPrefix(why[i+1:], "fatal: Could not read from remote") {
		why = strings.TrimSpace(why[:i]) // git's last line says less than the remote's
	}
	if i := strings.Index(why, "\n"); i >= 0 {
		why = why[:i]
	}
	return errors.New(why)
}

// OtherPush names the first remote other than remote that takes a push
// from this clone, "" when none does.
func OtherPush(ctx context.Context, dir, remote string) string {
	out, _ := Git(ctx, dir, "remote")
	for _, name := range strings.Fields(out) {
		if name != remote && CanPush(ctx, dir, name) == nil {
			return name
		}
	}
	return ""
}

// SuggestRemote answers the remote a [release] table is better with, and
// why: another one that takes a push when remote doesn't. "" when remote
// takes it, or no other does.
func SuggestRemote(ctx context.Context, dir, remote string) (name, note string) {
	err := CanPush(ctx, dir, remote)
	if err == nil {
		return "", ""
	}
	if name = OtherPush(ctx, dir, remote); name == "" {
		return "", fmt.Sprintf("Remote: %s doesn't take a push from here (%v), and no other remote does.", remote, err)
	}
	return name, fmt.Sprintf("Remote: %s doesn't take a push from here (%v); %s does, so tags and releases go there.", remote, err, name)
}

// RepoName is remote's repository as a person names it: its URL without
// credentials, scheme, user or .git.
func RepoName(ctx context.Context, dir, remote string) string {
	u, err := Git(ctx, dir, "config", "--get", "remote."+remote+".url") // as written, not as an insteadOf resolves it
	if err != nil {
		return ""
	}
	if i := strings.Index(u, "://"); i >= 0 {
		u = u[i+3:]
	}
	if i := strings.LastIndex(u, "@"); i >= 0 {
		u = u[i+1:]
	}
	return strings.TrimSuffix(strings.Replace(u, ":", "/", 1), ".git")
}

// IsAncestor reports whether a is an ancestor of b (a == b counts). Within
// a command's run, two full commit ids are asked once.
func IsAncestor(ctx context.Context, dir, a, b string) (bool, error) {
	rn, key := runOf(ctx), [3]string{dir, a, b}
	if rn != nil && fullID(a) && fullID(b) {
		rn.mu.Lock()
		ok, known := rn.ancestors[key]
		rn.mu.Unlock()
		if known {
			return ok, nil
		}
	}
	ok, err := isAncestor(ctx, dir, a, b)
	if err == nil && rn != nil && fullID(a) && fullID(b) {
		rn.mu.Lock()
		rn.ancestors[key] = ok
		rn.mu.Unlock()
	}
	return ok, err
}

func isAncestor(ctx context.Context, dir, a, b string) (bool, error) {
	err := exec.CommandContext(ctx, "git", "-C", dir, "merge-base", "--is-ancestor", a, b).Run()
	var ee *exec.ExitError
	switch {
	case err == nil:
		return true, nil
	case errors.As(err, &ee) && ee.ExitCode() == 1:
		return false, nil
	}
	return false, fmt.Errorf("git merge-base --is-ancestor %s %s: %w", a, b, err)
}

// fullID says whether s is a whole commit id, which names one commit for
// ever (a ref or a short id can move).
func fullID(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// ReleaseTags lists the tags ParseTag accepts, newest version first.
func ReleaseTags(ctx context.Context, dir string) ([]releases.Tag, error) {
	out, err := Git(ctx, dir, "for-each-ref", "--format=%(refname:short)%09%(objectname)%09%(*objectname)%09%(creatordate:iso-strict)%09%(contents:subject)", "refs/tags")
	if err != nil {
		return nil, err
	}
	var tags []releases.Tag
	for _, l := range strings.Split(out, "\n") {
		f := strings.SplitN(l, "\t", 5)
		if len(f) < 5 {
			continue
		}
		v, ok := releases.ParseTag(f[0])
		if !ok {
			continue
		}
		commit := f[1]
		if f[2] != "" { // annotated: the commit it points at
			commit = f[2]
		}
		date, _ := time.Parse(time.RFC3339, f[3])
		tags = append(tags, releases.Tag{Name: f[0], Commit: commit, Message: f[4], Version: v, Date: date})
	}
	sort.Slice(tags, func(i, j int) bool { return tags[j].Version.Less(tags[i].Version) })
	return tags, nil
}

// TagSignTimeout is how long a signed tag waits for its key: a var, for
// the tests.
var TagSignTimeout = 30 * time.Second

// PushTag creates the annotated tag locally, signed when git's
// gpg.format is ssh and user.signingkey is set, and pushes it. A remote that
// already has the name refuses: the local tag is dropped and taken is true.
// Nothing is ever moved or deleted on the remote.
func PushTag(ctx context.Context, dir, remote string, t releases.Tag) (taken bool, err error) {
	// signed when the clone signs with an SSH key: the tag is the decision,
	// and a person signs it (ADR 0024, section 7). A key that doesn't
	// answer makes no tag.
	how := "-a"
	format, _ := Git(ctx, dir, "config", "--get", "gpg.format")
	if key, _ := Git(ctx, dir, "config", "--get", "user.signingkey"); format == "ssh" && key != "" {
		how = "-s"
	}
	if how == "-s" {
		// a key that waits for a passphrase or a touch no one gives would
		// hold the release for ever
		tctx, cancel := context.WithTimeout(ctx, TagSignTimeout)
		defer cancel()
		cmd := exec.CommandContext(tctx, "git", "-C", dir, "tag", how, t.Name, "-m", t.Message, t.Commit)
		// git's signing program outlives a killed git and holds its pipes
		cmd.WaitDelay = time.Second
		if out, err := cmd.CombinedOutput(); err != nil {
			if tctx.Err() != nil && ctx.Err() == nil {
				return false, fmt.Errorf("signing the tag %s: the key of git's user.signingkey didn't answer in %s: unlock it (ssh-add) or touch it, and cut again", t.Name, TagSignTimeout)
			}
			return false, fmt.Errorf("git tag -s %s: %w: %s", t.Name, err, strings.TrimSpace(string(out)))
		}
	} else if _, err := Git(ctx, dir, "tag", how, t.Name, "-m", t.Message, t.Commit); err != nil {
		return false, err
	}
	_, err = Git(ctx, dir, "push", remote, "refs/tags/"+t.Name)
	if err == nil {
		return false, nil
	}
	// Whatever the failure, drop our local tag so a retry can create it again.
	if _, derr := Git(ctx, dir, "tag", "-d", t.Name); derr != nil {
		return false, errors.Join(err, derr)
	}
	if strings.Contains(err.Error(), "[rejected]") || strings.Contains(err.Error(), "already exists") {
		return true, nil
	}
	return false, err
}

// pendingRefs hold the cuts made offline, by tag name, on their commit,
// until an online command pushes them: outside refs/tags, so a fetch never
// clashes with one, and nothing reads one as a releases.
const pendingRefs = "refs/git-board/cuts/"

// Pending lists the cuts made offline that no online command has pushed
// yet, as the tags they push.
func Pending(ctx context.Context, dir string) ([]releases.Tag, error) {
	out, err := Git(ctx, dir, "for-each-ref", "--format=%(refname:lstrip=3) %(objectname)", pendingRefs)
	if err != nil || out == "" {
		return nil, err
	}
	var tags []releases.Tag
	for _, line := range strings.Split(out, "\n") {
		name, commit, _ := strings.Cut(line, " ")
		if v, ok := releases.ParseTag(name); ok {
			tags = append(tags, releases.Tag{Name: name, Commit: commit, Message: name + gitBoardMark, Version: v})
		}
	}
	return tags, nil
}

// Change is one commit that touched an overlay.
type Change struct {
	Commit  string    `json:"commit"`
	Author  string    `json:"author"`
	Version string    `json:"version"`
	Date    time.Time `json:"date"`
}

// ConfigRepo is a local clone of a GitOps repository.
type ConfigRepo struct {
	URL, Dir string
	fetched  bool   // by this value: Update's first try needs no fetch
	headSet  bool   // origin/HEAD asked of the remote once
	branch   string // the default branch, once read
}

// OpenConfigRepo clones url into <cacheDir>/<first 12 hex of sha1(url)>, or just opens it when it is already there (no fetch: see Fetch).
// The clone is made aside and renamed in, so a clone cut short, or two
// processes cloning at once, never leave half a clone there.
func OpenConfigRepo(ctx context.Context, cacheDir, url string) (*ConfigRepo, error) {
	sum := sha1.Sum([]byte(url)) //nolint:gosec
	dir := filepath.Join(cacheDir, hex.EncodeToString(sum[:])[:12])
	c := &ConfigRepo{URL: url, Dir: dir}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
		return c, nil
	}
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return nil, err
	}
	// ponytail: a process killed mid-clone leaves its .clone-* behind, unread
	tmp, err := os.MkdirTemp(cacheDir, ".clone-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	if _, err := Git(ctx, cacheDir, "clone", "--", url, tmp); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, dir); err != nil {
		if _, serr := os.Stat(filepath.Join(dir, ".git")); serr != nil {
			return nil, err
		}
	} // else another process renamed its clone in first
	return c, nil
}

// Fetch fetches origin and keeps origin/HEAD pointing at its default
// branch: asked of the remote at the first Fetch of this value.
func (c *ConfigRepo) Fetch(ctx context.Context) error {
	if _, err := Git(ctx, c.Dir, "fetch", "origin"); err != nil {
		return err
	}
	c.fetched = true
	if c.headSet {
		return nil
	}
	if _, err := Git(ctx, c.Dir, "remote", "set-head", "origin", "-a"); err != nil {
		return err
	}
	c.headSet, c.branch = true, ""
	return nil
}

// defaultBranch is the remote default branch, from origin/HEAD, read once.
func (c *ConfigRepo) defaultBranch(ctx context.Context) (string, error) {
	if c.branch != "" {
		return c.branch, nil
	}
	ref, err := Git(ctx, c.Dir, "symbolic-ref", "refs/remotes/origin/HEAD")
	if err != nil {
		return "", err
	}
	c.branch = strings.TrimPrefix(ref, "refs/remotes/origin/")
	return c.branch, nil
}

func overlayFile(path string) string {
	return filepath.ToSlash(filepath.Join(path, "kustomization.yaml"))
}

// Read returns the overlay in directory path as of the last Fetch; it does not fetch.
func (c *ConfigRepo) Read(ctx context.Context, path string) (*releases.Overlay, error) {
	branch, err := c.defaultBranch(ctx)
	if err != nil {
		return nil, err
	}
	data, err := Git(ctx, c.Dir, "show", "origin/"+branch+":"+overlayFile(path))
	if err != nil {
		return nil, err
	}
	return releases.ParseOverlay([]byte(data + "\n"))
}

// Written is when the overlay in directory path was last written, as of
// the last Fetch: its last commit's time, in Unix seconds.
func (c *ConfigRepo) Written(ctx context.Context, path string) (string, error) {
	branch, err := c.defaultBranch(ctx)
	if err != nil {
		return "", err
	}
	return Git(ctx, c.Dir, "log", "-1", "--format=%ct", "origin/"+branch, "--", overlayFile(path))
}

func (c *ConfigRepo) load(path string) (*releases.Overlay, error) {
	data, err := os.ReadFile(filepath.Join(c.Dir, overlayFile(path)))
	if err != nil {
		return nil, err
	}
	return releases.ParseOverlay(data)
}

// Update applies change to the overlay in directory path and pushes one
// commit to the default branch. change returns false when there is nothing to
// write (Update returns ""). A refused push starts over, up to 3 tries.
func (c *ConfigRepo) Update(ctx context.Context, path, message string, change func(*releases.Overlay) (bool, error)) (commit string, err error) {
	// fetched in this run already: the first try needs no fetch. A push
	// from a stale clone is refused, and a stale overlay that needs no
	// change is read again: each is tried again, fetched. 3 tries fetched.
	fresh := !c.fetched
	for try := 0; try < 3; fresh = true {
		if fresh {
			if err := c.Fetch(ctx); err != nil {
				return "", err
			}
			try++
		}
		branch, err := c.defaultBranch(ctx)
		if err != nil {
			return "", err
		}
		if _, err := Git(ctx, c.Dir, "reset", "--hard", "origin/"+branch); err != nil {
			return "", err
		}
		o, err := c.load(path)
		if err != nil {
			return "", err
		}
		changed, err := change(o)
		if err == nil && !changed && !fresh {
			continue
		}
		if err != nil || !changed {
			return "", err
		}
		data, err := o.Bytes()
		if err != nil {
			return "", err
		}
		if err := os.WriteFile(filepath.Join(c.Dir, overlayFile(path)), data, 0o644); err != nil {
			return "", err
		}
		if _, err := Git(ctx, c.Dir, "add", overlayFile(path)); err != nil {
			return "", err
		}
		if _, err := Git(ctx, c.Dir, "commit", "-m", message); err != nil {
			return "", err
		}
		_, perr := Git(ctx, c.Dir, "push", "origin", "HEAD:refs/heads/"+branch)
		if perr == nil {
			return Git(ctx, c.Dir, "rev-parse", "HEAD")
		}
		if !strings.Contains(perr.Error(), "[rejected]") && !strings.Contains(perr.Error(), "non-fast-forward") {
			return "", perr
		}
	}
	return "", fmt.Errorf("config repo %s moved 3 times while writing: try again", c.URL)
}

// History lists the last n commits touching the overlay in directory path, newest first.
func (c *ConfigRepo) History(ctx context.Context, path string, n int) ([]Change, error) {
	branch, err := c.defaultBranch(ctx)
	if err != nil {
		return nil, err
	}
	out, err := Git(ctx, c.Dir, "log", "origin/"+branch, fmt.Sprintf("-n%d", n), "--format=%H%x09%an%x09%aI%x09%s", "--", overlayFile(path))
	if err != nil || out == "" {
		return nil, err
	}
	var cs []Change
	for _, l := range strings.Split(out, "\n") {
		f := strings.SplitN(l, "\t", 4)
		if len(f) < 4 {
			continue
		}
		date, _ := time.Parse(time.RFC3339, f[2])
		cs = append(cs, Change{Commit: f[0], Author: f[1], Version: versionOfSubject(f[3]), Date: date})
	}
	return cs, nil
}

// versionOfSubject extracts <version> from "chore(manifest): update <app> (<env>) <version> [by …]".
func versionOfSubject(s string) string {
	if !strings.HasPrefix(s, "chore(manifest): update ") {
		return ""
	}
	head, _, ok := strings.Cut(s, " [by ")
	if !ok {
		return ""
	}
	f := strings.Fields(head)
	return f[len(f)-1]
}

// Merge is a first-parent merge on the trunk.
type Merge struct {
	Commit  string `json:"commit"`
	Subject string `json:"subject"`
	Branch  string `json:"branch"` // the branch its subject names, "" when none
	// Title is the request's, which a forge puts under the subject; the
	// draft alone reads it (Draft.Nameless).
	Title string `json:"title,omitempty"`
}

var mergeSubject = regexp.MustCompile(`^Merge (?:branch '([^']+)'|pull request #\d+ from [^/\s]+/(\S+))`)

// Merges lists the first-parent merges on to since from ("": all), oldest
// first. The branch is read from "Merge branch '<b>'…" or "Merge pull
// request #N from <owner>/<b>".
func Merges(ctx context.Context, dir, from, to string) ([]Merge, error) {
	revs := to
	if from != "" {
		revs = from + ".." + to
	}
	out, err := Git(ctx, dir, "log", "--first-parent", "--merges", "--reverse", "--format=%H%x09%s", revs, "--")
	if err != nil || out == "" {
		return nil, err
	}
	var ms []Merge
	for _, l := range strings.Split(out, "\n") {
		commit, subject, _ := strings.Cut(l, "\t")
		m := Merge{Commit: commit, Subject: subject}
		if g := mergeSubject.FindStringSubmatch(subject); g != nil {
			m.Branch = g[1] + g[2]
		}
		ms = append(ms, m)
	}
	return ms, nil
}

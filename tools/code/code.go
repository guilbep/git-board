// Package code is a repository's code, beside its board: branches and
// commits, read with the git binary (ADR 0006: reads through git, not
// go-git). The tools read it: branch names, the release runner, the
// cycle's evidence.
package code

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"regexp/syntax"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/guilbep/git-board/obs"
)

// Repo is a repository's code, at its work tree.
type Repo struct {
	Dir string // the work tree, or any folder inside it
	// Kept, when set, keeps the reads that name no commit (the branches,
	// a remote's HEAD, a ref's merges) for the Repo's copies to share: one
	// page about many issues reads them once. Nil reads git each time.
	Kept *Kept
	// Scratch, when set, makes the repository one to read: nothing is
	// written in it, and no merge driver its config names runs. Files that
	// git must have to answer go in a folder made in Scratch, then removed.
	Scratch string
	// Limit, when set, bounds what one git may answer.
	Limit *Limit
}

// Limit is the most bytes that one git may answer. A small repository can
// name a tree of trees that lists without an end: once a git went over, no
// other starts, and Over says so.
type Limit struct {
	Max  int
	over atomic.Bool
}

// Over is the error of a repository whose answers went over the limit.
func (l *Limit) Over() error {
	if l != nil && l.over.Load() {
		return fmt.Errorf("too large: git answers more than %d MB", l.Max>>20)
	}
	return nil
}

// answer keeps what git writes, up to the limit.
type answer struct {
	text  bytes.Buffer // not embedded: its ReadFrom would read past the limit
	limit *Limit
}

func (a *answer) Write(p []byte) (int, error) {
	if a.limit != nil && a.text.Len()+len(p) > a.limit.Max {
		a.limit.over.Store(true)
		return 0, a.limit.Over() // git's next write ends it
	}
	return a.text.Write(p)
}

// errReadOnly is a write to a Repo with a Scratch.
var errReadOnly = errors.New("this repository is open to be read only")

// Kept is what a Repo read once, by the read and its arguments.
type Kept struct {
	mu sync.Mutex
	m  map[string]any
}

// NewKept is an empty Kept.
func NewKept() *Kept { return &Kept{m: map[string]any{}} }

// kept is read's answer for key, read once when r keeps its reads.
func kept[T any](r Repo, key string, read func() (T, error)) (T, error) {
	if r.Kept == nil {
		return read()
	}
	r.Kept.mu.Lock()
	defer r.Kept.mu.Unlock()
	if v, ok := r.Kept.m[key]; ok {
		return v.(T), nil
	}
	v, err := read()
	if err == nil {
		r.Kept.m[key] = v
	}
	return v, err
}

// Branch is a local branch, or a remote's as last fetched.
type Branch struct {
	Name   string
	Remote string // "" for a local branch
	Hash   string
}

// gitBugID is a git-bug entity id, 64 hex digits.
var gitBugID = regexp.MustCompile(`^[0-9a-f]{64}$`)

// Branches lists the local branches, then the remotes' (refs/remotes),
// sorted by name then remote, without the copies of git-bug's issues and
// identities an older git-board left there (refs/remotes/origin/bugs/<id>).
// A remote's HEAD is symbolic: never listed.
func (r Repo) Branches(ctx context.Context) ([]Branch, error) {
	all, err := kept(r, "branches", func() ([]Branch, error) { return r.branches(ctx) })
	return slices.Clone(all), err
}

func (r Repo) branches(ctx context.Context) ([]Branch, error) {
	out, err := r.git(ctx, "for-each-ref", "--format=%(refname) %(objectname) %(symref)", "refs/heads/", "refs/remotes/")
	if err != nil {
		return nil, err
	}
	var res []Branch
	for _, l := range lines(out) {
		f := strings.Fields(l)
		if len(f) < 2 || len(f) > 2 { // a symbolic ref has its target third
			continue
		}
		if name, ok := strings.CutPrefix(f[0], "refs/heads/"); ok {
			if rev(name) != nil { // git makes no such branch, but a clone can bring one
				continue
			}
			res = append(res, Branch{Name: name, Hash: f[1]})
			continue
		}
		rem, name, ok := strings.Cut(strings.TrimPrefix(f[0], "refs/remotes/"), "/")
		if !ok || rev(name) != nil || gitBugID.MatchString(filepath.Base(name)) {
			continue
		}
		res = append(res, Branch{Name: name, Remote: rem, Hash: f[1]})
	}
	sort.Slice(res, func(i, j int) bool {
		if res[i].Name != res[j].Name {
			return res[i].Name < res[j].Name
		}
		return res[i].Remote < res[j].Remote
	})
	return res, nil
}

// HasBranch tells whether a local branch, or origin's, has that name.
func (r Repo) HasBranch(ctx context.Context, name string) bool {
	all, err := r.Branches(ctx)
	if err != nil {
		return false
	}
	return slices.ContainsFunc(all, func(br Branch) bool { return br.Name == name && (br.Remote == "" || br.Remote == "origin") })
}

// RemoteHead is the branch a remote's HEAD names, its default branch as
// the clone recorded it; "" when unknown.
func (r Repo) RemoteHead(ctx context.Context, remote string) string {
	name, _ := kept(r, "head "+remote, func() (string, error) {
		out, err := r.git(ctx, "symbolic-ref", "-q", "refs/remotes/"+remote+"/HEAD")
		if err != nil {
			return "", nil // none: kept as none
		}
		name, _ := strings.CutPrefix(strings.TrimSpace(string(out)), "refs/remotes/"+remote+"/")
		return name, nil
	})
	return name
}

// Ancestors is a commit and every commit before it.
func (r Repo) Ancestors(ctx context.Context, hash string) (map[string]bool, error) {
	out, err := r.git(ctx, "rev-list", "--end-of-options", hash)
	if err != nil {
		return nil, err
	}
	res := map[string]bool{}
	for _, l := range lines(out) {
		res[l] = true
	}
	return res, nil
}

// Commit is a commit as a branch shows its last one.
type Commit struct {
	SHA     string    `json:"sha"`
	Subject string    `json:"subject"`
	Author  string    `json:"author"`
	Date    time.Time `json:"date"`
}

// ReadCommit reads one commit, by hash.
func (r Repo) ReadCommit(ctx context.Context, hash string) (Commit, error) {
	out, err := r.git(ctx, "log", "-1", "--format=%H%x00%an%x00%aI%x00%s", "--end-of-options", hash, "--")
	if err != nil {
		return Commit{}, err
	}
	f := strings.SplitN(strings.TrimRight(string(out), "\n"), "\x00", 4)
	if len(f) != 4 {
		return Commit{}, fmt.Errorf("git log %s: %q", hash, out)
	}
	at, err := time.Parse(time.RFC3339, f[2])
	if err != nil {
		return Commit{}, err
	}
	return Commit{SHA: f[0], Author: f[1], Date: at, Subject: strings.TrimSpace(f[3])}, nil
}

// ChangesIn tells whether branch's changes are all in base already: what
// `git merge-tree` makes of the two is base's own tree. That's how a branch
// squashed or rebased into base shows, which ancestry can't tell. False
// whenever git can't say (a conflict, a git before 2.38).
func (r Repo) ChangesIn(ctx context.Context, base, branch string) bool {
	if rev(base, branch) != nil {
		return false
	}
	if r.Scratch != "" {
		return r.changesInRead(ctx, base, branch)
	}
	merged, err := r.git(ctx, "merge-tree", "--write-tree", base, branch)
	if err != nil {
		return false
	}
	tree, err := r.git(ctx, "rev-parse", base+"^{tree}")
	if err != nil {
		return false
	}
	first, _, _ := bytes.Cut(merged, []byte("\n"))
	return bytes.Equal(bytes.TrimSpace(first), bytes.TrimSpace(tree))
}

// MergeSubjects are the subjects of the last max merge commits on ref's
// first-parent line, where a merged branch's name stays once the branch
// is deleted; none when git can't read them.
func (r Repo) MergeSubjects(ctx context.Context, ref string, max int) []string {
	subjects, _ := kept(r, fmt.Sprintf("merges %d %s", max, ref), func() ([]string, error) {
		out, err := r.git(ctx, "log", "--first-parent", "--merges", "--format=%s", "-n", strconv.Itoa(max), "--end-of-options", ref, "--")
		if err != nil {
			return nil, nil // none: kept as none
		}
		return lines(out), nil
	})
	return slices.Clone(subjects)
}

// CreateBranch makes a local branch at start, tracking nothing: git
// branch --no-track. It never switches: the work tree keeps its checkout.
func (r Repo) CreateBranch(ctx context.Context, name, start string) error {
	if r.Scratch != "" {
		return errReadOnly
	}
	cmd := exec.CommandContext(ctx, "git", "-C", r.Dir, "branch", "--no-track", "--end-of-options", name, start)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git branch %s: %s", name, strings.TrimSpace(string(out)))
	}
	return nil
}

// PushBranch pushes a branch to a remote and makes it the branch's
// upstream: git push -u, with the credentials git finds, never a prompt.
func (r Repo) PushBranch(ctx context.Context, remote, name string) error {
	if r.Scratch != "" {
		return errReadOnly
	}
	cmd := exec.CommandContext(ctx, "git", "-C", r.Dir, "push", "-u", remote, "--end-of-options", "refs/heads/"+name+":refs/heads/"+name)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git push %s %s: %s", remote, name, strings.TrimSpace(string(out)))
	}
	return nil
}

// ChangedFiles is `git diff --name-only base...branch`: the files branch
// changed since it left base.
func (r Repo) ChangedFiles(ctx context.Context, base, branch string) ([]string, error) {
	if err := rev(base, branch); err != nil {
		return nil, err
	}
	out, err := r.git(ctx, "diff", "--name-only", base+"..."+branch)
	return lines(out), err
}

// CommitLog is the commits of base..branch, newest first, each a record
// separator, its hash, a unit separator, its subject, a unit separator,
// its Agent: trailer, then its --numstat
// lines: one git for the list and its numbers (cycle.Commits reads it).
func (r Repo) CommitLog(ctx context.Context, base, branch string) ([]byte, error) {
	return r.git(ctx, "log", "--format=%x1e%H%x1f%s%x1f%(trailers:key=Agent,valueonly,separator=%x2c)", "--numstat", "--end-of-options", base+".."+branch, "--")
}

// AgentTrailer is a commit's Agent: trailer, "" for none.
func (r Repo) AgentTrailer(ctx context.Context, hash string) string {
	out, _ := r.git(ctx, "log", "-1", "--format=%(trailers:key=Agent,valueonly,separator=%x2c)", "--end-of-options", hash, "--")
	return strings.TrimSpace(string(out))
}

// FirstCommitAdding is the first commit of base..branch that added path,
// "" when none did.
func (r Repo) FirstCommitAdding(ctx context.Context, base, branch, path string) string {
	if rev(base, branch) != nil {
		return ""
	}
	out, _ := r.git(ctx, "log", "--reverse", "--format=%H", "--diff-filter=A", base+".."+branch, "--", path)
	if l := lines(out); len(l) > 0 {
		return l[0]
	}
	return ""
}

// GrepFiles lists the files under dir at ref whose content matches the
// extended regexp, paths from the root: `git grep -l -E`. A Repo that
// keeps its reads, given a regexp anchored on a literal (^issue: …),
// greps ref's dir for that literal once and matches each regexp against
// the lines it found: a page asking for many issues' plan files starts
// one git, not one each.
func (r Repo) GrepFiles(ctx context.Context, ref, dir, re string) ([]string, error) {
	if err := rev(ref); err != nil {
		return nil, err
	}
	if r.Kept != nil {
		if lead := anchored(re); lead != "" {
			if m, err := regexp.Compile(re); err == nil {
				return r.grepKept(ctx, ref, dir, lead, m)
			}
		}
	}
	return r.grepFiles(ctx, ref, dir, re)
}

func (r Repo) grepFiles(ctx context.Context, ref, dir, regexp string) ([]string, error) {
	out, err := r.git(ctx, "grep", "-l", "-E", "-e", regexp, ref, "--", dir)
	if ee := (*exec.ExitError)(nil); errors.As(err, &ee) && ee.ExitCode() == 1 {
		return nil, nil // no match
	}
	var res []string
	for _, l := range lines(out) {
		res = append(res, strings.TrimPrefix(l, ref+":"))
	}
	return res, err
}

// grepped is the lines under a dir at a ref that start with a literal:
// each file's, in git's order.
type grepped struct {
	files []string
	lines [][]string
	err   error
}

// grepKept is GrepFiles from the lines starting with lead, read once.
func (r Repo) grepKept(ctx context.Context, ref, dir, lead string, re *regexp.Regexp) ([]string, error) {
	g, _ := kept(r, "grep\x00"+ref+"\x00"+dir+"\x00"+lead, func() (grepped, error) {
		var g grepped
		out, err := r.git(ctx, "grep", "-z", "-E", "-e", "^"+regexp.QuoteMeta(lead), ref, "--", dir)
		if ee := (*exec.ExitError)(nil); errors.As(err, &ee) && ee.ExitCode() == 1 {
			return g, nil // no line
		}
		if err != nil {
			g.err = err // kept too: a ref git can't read stays unread
			return g, nil
		}
		// "<ref>:<path>\x00<line>\n" each
		for _, l := range lines(out) {
			name, line, ok := strings.Cut(l, "\x00")
			if !ok {
				continue
			}
			name = strings.TrimPrefix(name, ref+":")
			if n := len(g.files); n == 0 || g.files[n-1] != name {
				g.files, g.lines = append(g.files, name), append(g.lines, nil)
			}
			g.lines[len(g.lines)-1] = append(g.lines[len(g.lines)-1], line)
		}
		return g, nil
	})
	if g.err != nil {
		return nil, g.err
	}
	var res []string
	for i, f := range g.files {
		if slices.ContainsFunc(g.lines[i], re.MatchString) {
			res = append(res, f)
		}
	}
	return res, nil
}

// anchored is the literal a regexp's every match starts a line with
// (^issue: *… gives "issue:"), "" when it has none: then only git can
// tell.
func anchored(re string) string {
	p, err := syntax.Parse(re, syntax.Perl)
	if err != nil {
		return ""
	}
	p = p.Simplify()
	if p.Op != syntax.OpConcat || len(p.Sub) < 2 || p.Sub[0].Op != syntax.OpBeginText && p.Sub[0].Op != syntax.OpBeginLine {
		return ""
	}
	if lit := p.Sub[1]; lit.Op == syntax.OpLiteral && lit.Flags&syntax.FoldCase == 0 {
		return string(lit.Rune)
	}
	return ""
}

// ReadFile is `git show ref:path`.
func (r Repo) ReadFile(ctx context.Context, ref, path string) ([]byte, error) {
	if err := rev(ref); err != nil {
		return nil, err
	}
	return r.git(ctx, "show", ref+":"+path)
}

// Files are the names of all the files at a commit.
func (r Repo) Files(ctx context.Context, commit string) ([]string, error) {
	if err := rev(commit); err != nil {
		return nil, err
	}
	out, err := r.git(ctx, "ls-tree", "-r", "-z", "--full-tree", "--name-only", commit)
	if err != nil {
		return nil, err
	}
	return strings.FieldsFunc(string(out), func(c rune) bool { return c == 0 }), nil
}

// ReadFiles are the contents of files at a commit, by path, one git for
// all; one that is not there, or is no file, is left out.
func (r Repo) ReadFiles(ctx context.Context, commit string, paths []string) (map[string][]byte, error) {
	if err := rev(commit); err != nil {
		return map[string][]byte{}, err
	}
	return r.blobs(ctx, commit+":", paths)
}

// blobs are the contents of the blobs that git names prefix+name, by name.
func (r Repo) blobs(ctx context.Context, prefix string, paths []string) (map[string][]byte, error) {
	out := map[string][]byte{}
	if len(paths) == 0 {
		return out, nil
	}
	var ask strings.Builder
	for _, p := range paths {
		if strings.Contains(p, "\n") { // git asks for a name on a line
			return nil, errors.New("a file's name with a line break is not read")
		}
		ask.WriteString(prefix + p + "\n")
	}
	got, err := r.gitIn(ctx, strings.NewReader(ask.String()), "cat-file", "--batch")
	if err != nil {
		return nil, err
	}
	for _, p := range paths { // an answer for each, in order: "<id> <type> <size>\n<content>\n", or "… missing\n"
		head, rest, _ := bytes.Cut(got, []byte("\n"))
		got = rest
		f, size := strings.Fields(string(head)), -1
		if len(f) == 3 {
			if n, err := strconv.Atoi(f[2]); err == nil {
				size = n
			}
		}
		if size < 0 && (bytes.HasSuffix(head, []byte(" missing")) || bytes.HasSuffix(head, []byte(" submodule"))) {
			continue
		}
		if size < 0 || size >= len(rest) {
			return nil, errors.New("git cat-file: an answer that does not read")
		}
		if f[1] == "blob" {
			out[p] = rest[:size:size]
		}
		got = rest[size+1:]
	}
	return out, nil
}

// git runs git in the repository.
func (r Repo) git(ctx context.Context, args ...string) ([]byte, error) {
	return r.gitIn(ctx, nil, args...)
}

// gitIn is git with something on its stdin.
func (r Repo) gitIn(ctx context.Context, in io.Reader, args ...string) (_ []byte, err error) {
	ctx, end := obs.Start(ctx, "git "+args[0])
	defer func() { end(err) }()
	if n, _ := ctx.Value(countingKey{}).(*atomic.Int64); n != nil {
		n.Add(1)
	}
	if err := r.Limit.Over(); err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", r.Dir}, args...)...)
	cmd.Cancel, cmd.WaitDelay = func() error { return cmd.Process.Signal(os.Interrupt) }, 5*time.Second // git then removes its lock files
	if r.Scratch != "" {                                                                                // to read a split index sets the time of its shared file
		cmd.Env = append(os.Environ(), "GIT_INDEX_FILE="+filepath.Join(r.Scratch, "no-index"))
	}
	out, stderr := answer{limit: r.Limit}, answer{}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = in, &out, &stderr
	err = cmd.Run()
	if over := r.Limit.Over(); over != nil {
		return nil, over
	}
	if ee := (*exec.ExitError)(nil); errors.As(err, &ee) {
		ee.Stderr = stderr.text.Bytes() // as Output does
		if why := strings.TrimSpace(stderr.text.String()); why != "" {
			err = fmt.Errorf("%w: %s", err, why)
		}
	}
	return out.text.Bytes(), err
}

type countingKey struct{}

// Counting is ctx counting into n the git processes a Repo starts to
// read: what the complexity guards read (a page about many issues starts
// a few, not one each).
func Counting(ctx context.Context, n *atomic.Int64) context.Context {
	return context.WithValue(ctx, countingKey{}, n)
}

func lines(out []byte) []string {
	if s := strings.TrimRight(string(out), "\n"); s != "" {
		return strings.Split(s, "\n")
	}
	return nil
}

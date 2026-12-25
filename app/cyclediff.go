package app

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/guilbep/git-board/domain/cycle"
	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/tools/code"
)

// The changes of an issue's branch for the cycle's Review (version 1's
// Changes tab, on version 2's routes): the files the branch changed since
// it left its base, and one file's diff on demand. git on this machine
// alone: no forge, no network.

// ChangedFile is one file of the changes; DiffHunk a hunk of its diff.
type (
	ChangedFile = code.FileStat
	DiffHunk    = code.Hunk
)

// DiffLimit is where a file's diff is cut: version 1's 5,000 lines of
// git's output. The rest is one command away (FileDiff.Command).
const DiffLimit = 5000

// Changes are the files of a range of the issue's branch: from where it
// left its base to its head, or one of its commits alone.
type Changes struct {
	Branch   string        `json:"branch"`
	BaseName string        `json:"base_name"`
	Base     string        `json:"base"` // where the branch left the base
	Head     string        `json:"head"`
	Commit   string        `json:"commit,omitempty"` // the one commit shown, "" for the whole branch
	Since    string        `json:"since,omitempty"`  // what changed after this commit, which a review read
	From     string        `json:"from"`
	To       string        `json:"to"`
	Files    []ChangedFile `json:"files"`
}

// FileDiff is one file's diff, cut after DiffLimit lines.
type FileDiff struct {
	Path      string     `json:"path"`
	From      string     `json:"from,omitempty"` // renamed from
	Hunks     []DiffHunk `json:"hunks"`
	Truncated bool       `json:"truncated"`
	Command   string     `json:"command"` // the git command that prints the whole diff
}

// diffs keeps what a range's diff answered: the range's commits never
// change, so a second read is free.
// ponytail: one map for the process, emptied past 256 entries. An LRU
// when a server reviews hundreds of branches at once.
var diffs = struct {
	sync.Mutex
	m map[string]any
}{m: map[string]any{}}

func keptDiff[T any](key string, read func() (T, error)) (T, error) {
	diffs.Lock()
	v, ok := diffs.m[key]
	diffs.Unlock()
	if ok {
		return v.(T), nil
	}
	t, err := read()
	if err == nil {
		diffs.Lock()
		if len(diffs.m) >= 256 {
			diffs.m = map[string]any{}
		}
		diffs.m[key] = t
		diffs.Unlock()
	}
	return t, err
}

// forkOf is where the issue's branch left its base. Once its pull
// request merged, the base holds the branch, so the two meet at the
// branch's own head: the base before the merge (the merged commit's
// first parent) is asked, and the branch's commits and changes still
// show.
func (b *Board) forkOf(ctx context.Context, in cycle.Input) (string, error) {
	if merged := mergedAt(in); merged != "" && b.hasCommit(ctx, merged+"^1") {
		return b.Code().MergeBase(ctx, merged+"^1", in.Head)
	}
	return b.Code().MergeBase(ctx, in.Base, in.Head)
}

var sha = regexp.MustCompile(`^[0-9a-f]{7,64}$`)

// changeRange is the range of the issue's branch to show: base..head,
// commit^..commit for a commit of base..head, or since..head for the
// commit one of the issue's reviews read.
func (b *Board) changeRange(ctx context.Context, id, commit, since string) (Changes, error) {
	if !b.CycleOn() {
		return Changes{}, ErrCycleOff
	}
	th, err := b.Issues.Show(ctx, id)
	if err != nil {
		return Changes{}, err
	}
	in, err := b.Evidence(ctx, th, "", b.cachedPRs(), nil)
	if err != nil {
		return Changes{}, err
	}
	if in.Head == "" || in.Base == "" {
		return Changes{}, &Error{Class: NotFound, Err: errors.New("no branch names this issue yet: its changes show once one does")}
	}
	base, err := b.forkOf(ctx, in)
	if err != nil {
		return Changes{}, fmt.Errorf("%s and %s: %w", in.Base, in.Branch, err)
	}
	c := Changes{Branch: in.Branch, BaseName: strings.TrimPrefix(in.Base, NumbersRemote+"/"), Base: base, Head: in.Head, From: base, To: in.Head}
	if since != "" {
		if commit != "" {
			return Changes{}, usagef("commit or since, not both")
		}
		i := slices.IndexFunc(th.Events, func(e issues.Event) bool {
			return sha.MatchString(since) && strings.HasPrefix(readAt(e), since)
		})
		full := ""
		if i >= 0 {
			full = readAt(th.Events[i])
		} else if w := in.Security; w != nil && sha.MatchString(since) { // a look kept in this clone
			for _, l := range w.Looks {
				if l.Here && strings.HasPrefix(l.Commit, since) {
					full = l.Commit
					break
				}
			}
		}
		if full == "" {
			return Changes{}, usagef("since %q: the commit of one of the issue's reviews or security looks", since)
		}
		if !b.hasCommit(ctx, full) {
			return Changes{}, &Error{Class: NotFound, Err: fmt.Errorf("the commit that review read, %s, is not here any more: the branch was written again", full[:7])}
		}
		c.Since, c.From = full, full
		return c, nil
	}
	if commit == "" {
		return c, nil
	}
	// a commit of the branch alone: on head's line, not on the base's
	if !sha.MatchString(commit) {
		return Changes{}, usagef("commit %q: a commit's hash", commit)
	}
	full, err := gitRunIn(ctx, b.Dir, "", "rev-parse", "--verify", "-q", commit+"^{commit}")
	if err != nil {
		return Changes{}, &Error{Class: NotFound, Err: fmt.Errorf("no commit %s here", commit)}
	}
	_, onHead := gitRunIn(ctx, b.Dir, "", "merge-base", "--is-ancestor", full, in.Head)
	_, onBase := gitRunIn(ctx, b.Dir, "", "merge-base", "--is-ancestor", full, base)
	if onHead != nil || onBase == nil {
		return Changes{}, usagef("%s is not a commit of %s", commit, in.Branch)
	}
	parent, err := gitRunIn(ctx, b.Dir, "", "rev-parse", "--verify", "-q", full+"^1")
	if err != nil {
		return Changes{}, usagef("%s has no parent to compare with", commit)
	}
	c.Commit, c.From, c.To = full, parent, full
	return c, nil
}

// readAt is the commit a review of the whole change, or a security look,
// read; "" for any other event.
func readAt(e issues.Event) string {
	switch {
	case e.Review != nil && e.Review.State != "":
		return e.Review.Commit
	case e.Meta["security:look"] != "":
		return e.Meta["security:commit"]
	}
	return ""
}

// CycleChanges are the files the issue's branch changed since it left its
// base (neither commit nor since: the whole branch), that one of its
// commits changed, or that changed since a review.
func (b *Board) CycleChanges(ctx context.Context, id, commit, since string) (Changes, error) {
	c, err := b.changeRange(ctx, id, commit, since)
	if err != nil {
		return Changes{}, err
	}
	stat := func(from string) ([]ChangedFile, error) {
		return keptDiff(b.Dir+"\x00stat\x00"+from+"\x00"+c.To, func() ([]ChangedFile, error) { return b.Code().DiffStat(ctx, from, c.To) })
	}
	c.Files, err = stat(c.From)
	if err != nil || c.Since == "" {
		return c, err
	}
	// the base merged in since is not the branch's work: only the files
	// the branch changes, or did and no longer does
	whole, err := stat(c.Base)
	if err != nil {
		return c, err
	}
	fork, err := gitRunIn(ctx, b.Dir, "", "merge-base", c.Base, c.Since) // the base it had then
	if err != nil {
		return c, err
	}
	was, err := b.Code().DiffStat(ctx, fork, c.Since)
	if err != nil {
		return c, err
	}
	in := func(l []ChangedFile, p string) bool {
		return slices.ContainsFunc(l, func(f ChangedFile) bool { return f.Path == p || f.From == p })
	}
	c.Files = slices.DeleteFunc(slices.Clone(c.Files), func(f ChangedFile) bool { return !in(whole, f.Path) && !in(was, f.Path) })
	return c, nil
}

// CycleFileDiff is the diff of one file of CycleChanges: a path the list
// does not have is refused, so no other file of the repository is read.
func (b *Board) CycleFileDiff(ctx context.Context, id, commit, since, path string) (FileDiff, error) {
	c, err := b.CycleChanges(ctx, id, commit, since)
	if err != nil {
		return FileDiff{}, err
	}
	i := slices.IndexFunc(c.Files, func(f ChangedFile) bool { return f.Path == path })
	if i < 0 {
		return FileDiff{}, &Error{Class: NotFound, Err: fmt.Errorf("%q is not a file these changes touch", path)}
	}
	f := c.Files[i]
	d := FileDiff{Path: f.Path, From: f.From, Hunks: []DiffHunk{}, Command: diffCommand(c.From, c.To, f.Path)}
	if f.Binary {
		return d, nil
	}
	paths := []string{f.Path}
	if f.From != "" {
		paths = append(paths, f.From)
	}
	type cut struct {
		h []DiffHunk
		t bool
	}
	got, err := keptDiff(b.Dir+"\x00file\x00"+c.From+"\x00"+c.To+"\x00"+f.Path, func() (cut, error) {
		h, t, err := b.Code().DiffFile(ctx, c.From, c.To, DiffLimit, paths...)
		return cut{h, t}, err
	})
	d.Hunks, d.Truncated = got.h, got.t
	return d, err
}

// diffCommand is the command that prints the same diff in a terminal.
func diffCommand(from, to, path string) string {
	q := path
	if !regexp.MustCompile(`^[\w./@:+-]+$`).MatchString(path) {
		q = "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
	}
	return fmt.Sprintf("git diff %s %s -- %s", from[:min(12, len(from))], to[:min(12, len(to))], q)
}

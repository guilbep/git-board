package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/store"
	"github.com/guilbep/git-board/store/git"
)

// NumbersRemote is the one remote that hands numbers out on git.
const NumbersRemote = "origin"

// DatastoreName is the board's datastore as a sentence names it: git,
// Markdown files, PostgreSQL, the forges alone (datastoreKind).
func (b *Board) DatastoreName() string {
	_, name := datastoreKind(b.Kernel.Store())
	return name
}

// inGit says the board is kept in the repository: its numbers are
// origin's counter's, handed out by a push.
func (b *Board) inGit() bool {
	_, ok := b.Kernel.Store().(*git.Store)
	return ok
}

// viaOrigin refuses numbering on git without origin, whose counter hands
// the numbers out, and as a push does when this clone and origin started
// over apart (resetGuard): numbering pushes refs/board/seq.
func (b *Board) viaOrigin(ctx context.Context) error {
	out, err := gitRun(ctx, b.Dir, "remote")
	if err != nil {
		return err
	}
	if !slices.Contains(strings.Fields(out), NumbersRemote) {
		return fmt.Errorf("no remote %q: the numbers are counted there, so that two clones never give the same one", NumbersRemote)
	}
	return b.resetGuard(ctx, NumbersRemote, true)
}

// InitNumbers makes the project number its issues, prefix-N from start:
// the datastore's counter, started (numbers init). It answers where.
func (b *Board) InitNumbers(ctx context.Context, prefix string, start int) (string, error) {
	if err := issues.CheckNumbers(prefix, start); err != nil {
		return "", err
	}
	if b.inGit() {
		if err := b.viaOrigin(ctx); err != nil {
			return "", err
		}
		return "on " + NumbersRemote, b.initOrigin(ctx, prefix, start)
	}
	err := b.Issues.InitNumbers(ctx, prefix, start)
	if errors.Is(err, issues.ErrNoCounter) {
		return "", missing("project numbers need a datastore that counts; this board is kept in " + b.DatastoreName() + " without one")
	}
	return "in " + b.DatastoreName(), sentence(err)
}

// Numbers is where a project's own numbers stand, as this clone last read
// them: it asks no remote. On false: they are not started.
type Numbers struct {
	On       bool   `json:"on"`
	Prefix   string `json:"prefix,omitempty"`
	Start    int    `json:"start,omitempty"`
	Next     int    `json:"next,omitempty"`
	Numbered int    `json:"numbered"`
	Waiting  int    `json:"waiting"`  // without one: the next numbering gives them Next and on
	Unpushed int    `json:"unpushed"` // without one, and not on origin yet
	Ahead    bool   `json:"ahead"`    // this clone's counter has numbers that origin hasn't
}

func (b *Board) Numbers(ctx context.Context) (n Numbers, err error) {
	if b.Kernel.Store().Caps().Counter == nil {
		return n, nil
	}
	c, ours, ok, err := b.counterAt(ctx)
	if !ok {
		return n, err
	}
	var todo []string
	if b.inGit() {
		if todo, n.Unpushed, err = b.waitForNumbers(ctx, NumbersRemote, c); err != nil {
			return n, err
		}
		theirs, err := b.ref(ctx, seqCopy(NumbersRemote))
		if err != nil {
			return n, err
		}
		n.Ahead = theirs != "" && !b.behind(ctx, ours, theirs)
	} else if todo, err = b.Issues.Unnumbered(ctx, c); err != nil {
		return n, err
	}
	rows, err := b.Issues.List(ctx, issues.ListReq{})
	n.On, n.Prefix, n.Start, n.Next, n.Waiting = true, c.Prefix, c.Start, c.Next(), len(todo)
	n.Numbered = len(rows) - n.Waiting - n.Unpushed
	return n, err
}

// Words says it in lines, as the command prints it.
func (n Numbers) Words() []string {
	if !n.On {
		return []string{"This project does not number its issues: git board numbers init"}
	}
	issues := func(k int) string { return count(k, "issue", "issues") }
	out := []string{fmt.Sprintf("%s-N from %d, next %s-%d. %s numbered.", n.Prefix, n.Start, n.Prefix, n.Next, issues(n.Numbered))}
	switch {
	case n.Waiting == 1:
		out = append(out, fmt.Sprintf("1 issue without a number takes %s-%d.", n.Prefix, n.Next))
	case n.Waiting > 1:
		out = append(out, fmt.Sprintf("%s without a number take %s-%d to %s-%d.", issues(n.Waiting), n.Prefix, n.Next, n.Prefix, n.Next+n.Waiting-1))
	}
	if n.Unpushed > 0 {
		out = append(out, issues(n.Unpushed)+" not on "+NumbersRemote+" yet: the next sync sends and numbers them.")
	}
	if n.Ahead {
		out = append(out, "This clone has numbers that "+NumbersRemote+" hasn't: the next sync sends them.")
	}
	return out
}

// Number numbers the issues without a number (numbers), and says how
// many.
func (b *Board) Number(ctx context.Context) (int, error) {
	if b.inGit() {
		if err := b.viaOrigin(ctx); err != nil {
			return 0, err
		}
		return b.numberIssues(ctx, NumbersRemote)
	}
	n, err := b.Issues.Number(ctx)
	return n, sentence(err)
}

// sentence is what a datastore can't, as v1 says it: a Markdown folder
// off its default branch, its sentence alone.
func sentence(err error) error {
	if errors.Is(err, store.ErrMissing) {
		return missing(strings.TrimPrefix(err.Error(), store.ErrMissing.Error()+": "))
	}
	return err
}

// missing is what the datastore can't (ADR 0002 §3), said as v1 says it:
// the sentence alone.
func missing(sentence string) error {
	return &Error{Class: Missing, Code: "missing", Err: sentenceError{sentence}}
}

type sentenceError struct{ s string }

func (e sentenceError) Error() string { return e.s }
func (e sentenceError) Unwrap() error { return store.ErrMissing }

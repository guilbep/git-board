package forge

import (
	"context"
	"errors"
	"strconv"
	"time"
)

// Repository is one of the repositories of an organization, a group or an
// account, as its forge lists it. Every name in it is another person's.
type Repository struct {
	ID       string // the forge's, for good: a rename keeps it
	Path     string // EPFL-ENAC/co2-calculator, as the forge spells it
	Branch   string // the default one, "" in an empty repository
	Pushed   string // when it last changed, in the forge's own words
	Archived bool
	Fork     bool
	NoIssues bool // its issues are turned off
}

// Cursor is a place in what changed, the oldest change first: what changed
// at Since or after it, from Page on. A place holds while things change: no
// change moves one that is not read yet to before it.
type Cursor struct {
	Since int64 // Unix seconds, 0 for all
	Page  int   // 0 is the first
}

// PerPage is how many things a page has.
const PerPage = 100

// After is the place after a page whose last thing changed at last. more says
// that it was not the last page: one second can have more than one.
func (c Cursor) After(last int64, more bool) Cursor {
	switch {
	case last > c.Since:
		return Cursor{Since: last}
	case more:
		return Cursor{c.Since, max(c.Page, 1) + 1}
	}
	return Cursor{Since: c.Since}
}

// MostComments is how many comments of one issue are read: more than the
// forges take.
const MostComments = 5000

// Listed is an issue as a list has it, without its comments.
type Listed struct {
	Issue
	Comments int // how many it has
}

// CommentOn is a comment of the issue with that number.
type CommentOn struct {
	Number string
	Comment
}

type leftKey struct{}

// WithLimits is ctx, through which the adapters tell hear what each answer
// says of the forge's limit: how many requests are left of how many, and
// when it starts again. A forge without a limit says nothing.
func WithLimits(ctx context.Context, hear func(left, of int, again time.Time)) context.Context {
	return context.WithValue(ctx, leftKey{}, hear)
}

// Limits tells ctx's hearer, if any, what the headers left, of and again
// (Unix seconds) say, when they are numbers.
func Limits(ctx context.Context, left, of, again string) {
	hear, ok := ctx.Value(leftKey{}).(func(left, of int, again time.Time))
	if !ok {
		return
	}
	l, err1 := strconv.Atoi(left)
	o, err2 := strconv.Atoi(of)
	a, err3 := strconv.ParseInt(again, 10, 64)
	if errors.Join(err1, err2, err3) == nil {
		hear(l, o, time.Unix(a, 0))
	}
}

type gitKey struct{}

type gitPlace struct {
	dir string
	env []string
}

// MaxPages is where a list of repositories ends: a forge that always has one
// more page is not followed for ever.
const MaxPages = 500

// WithGit is ctx, in which the logins are asked of git and of gh in the
// folder dir with the environment env. git reads the config of the
// repository it runs in, which may name a credential helper: a program.
func WithGit(ctx context.Context, dir string, env []string) context.Context {
	return context.WithValue(ctx, gitKey{}, gitPlace{dir, env})
}

// Git is WithGit's folder and environment: "" and nil for the process's own.
func Git(ctx context.Context) (dir string, env []string) {
	p, _ := ctx.Value(gitKey{}).(gitPlace)
	return p.dir, p.env
}

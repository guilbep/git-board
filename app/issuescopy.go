package app

import (
	"context"
	"path/filepath"
	"sync"
	"time"

	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/domain/issues/issuesync"
	"github.com/guilbep/git-board/domain/people"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/kernel"
	"github.com/guilbep/git-board/store/forgecopy"
	"github.com/guilbep/git-board/view"
)

// The issues of a repository without a board, read from its forge into a
// copy of home's (docs/plans/257-home.md, 15). What is here reads on the
// forge, and has no way to write there.

// Changed is a page of the ids of the repositories with an issue that
// changed. It can lack some that the login can read.
func (o *Organization) Changed(ctx context.Context, c forge.Cursor) (ids []string, next forge.Cursor, more bool, err error) {
	return o.o.Changed(ctx, c)
}

// Issues is a page of a repository's issues, the oldest change first.
func (o *Organization) Issues(ctx context.Context, r forge.Repository, c forge.Cursor) (out []forge.Listed, next forge.Cursor, more bool, err error) {
	return o.o.Issues(ctx, r, c)
}

// Comments are those of one issue.
func (o *Organization) Comments(ctx context.Context, r forge.Repository, number string) ([]forge.Comment, error) {
	return o.o.Comments(ctx, r, number)
}

type allComments interface {
	AllComments(context.Context, forge.Repository, forge.Cursor) (out []forge.CommentOn, next forge.Cursor, more bool, err error)
}

// ListsComments says that the forge gives the comments of a repository in
// one list: GitHub.
func (o *Organization) ListsComments() bool { _, ok := o.o.(allComments); return ok }

// AllComments is a page of that list, the oldest change first.
func (o *Organization) AllComments(ctx context.Context, r forge.Repository, c forge.Cursor) (out []forge.CommentOn, next forge.Cursor, more bool, err error) {
	return o.o.(allComments).AllComments(ctx, r, c)
}

// Half keeps half of a forge's limit for the person's syncs and agents.
type Half struct {
	mu    sync.Mutex
	place string
	until time.Time
}

// HalfOf is ctx in which the answers of a forge at host are counted.
func HalfOf(ctx context.Context, host string) (context.Context, *Half) {
	h := &Half{place: host}
	return forge.WithLimits(ctx, func(left, of int, again time.Time) {
		h.mu.Lock()
		defer h.mu.Unlock()
		if left*2 <= of {
			h.until = again
		}
	}), h
}

// Used is a ForgeWait once half of the limit is used, by anyone; nil before.
func (h *Half) Used() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.until.After(time.Now()) {
		return &ForgeWait{"home leaves half of the limit of " + h.place + " to your syncs", h.until}
	}
	return nil
}

// IssuesDir is where the copy of a git directory that home made keeps the
// issues: what moves when they do.
func IssuesDir(dir string) string { return forgecopy.Dir(filepath.Join(dir, "board")) }

// IssuesView is the cache of a copy's readers, and of who fills it.
func IssuesView(dir string) string { return filepath.Join(dir, "view") }

// IssuesCopy is such a copy, open to be filled.
type IssuesCopy struct {
	b    *kernel.Board
	from issuesync.Source
}

// OpenIssuesCopy opens the copy in dir, a git directory that home made with
// board.datastore forge, for the project at p.
func OpenIssuesCopy(ctx context.Context, dir string, p issues.Place) (*IssuesCopy, error) {
	ds, err := forgecopy.Open(ctx, filepath.Join(dir, "board"))
	if err != nil {
		return nil, err
	}
	v, err := view.Open(ctx, filepath.Join(IssuesView(dir), "v2", "view.db"))
	if err != nil {
		ds.Close()
		return nil, err
	}
	b, err := kernel.Open(ctx, ds, v, issues.Kind, people.Kind)
	if err != nil {
		v.Close()
		ds.Close()
		return nil, err
	}
	return &IssuesCopy{b, issuesync.Source{Host: p.Host, Path: p.Path}}, nil
}

// Close lets it go.
func (c *IssuesCopy) Close() error { return c.b.Close() }

// Has are the numbers of the issues in it.
func (c *IssuesCopy) Has() (map[string]bool, error) { return issuesync.Numbers(c.b, c.from.Key()) }

// Take brings in issues as a list has them, new or changed.
func (c *IssuesCopy) Take(ctx context.Context, list []forge.Issue) error {
	from := c.from
	from.List = list
	_, err := issuesync.Pull(ctx, c.b, issuesync.Options{Readers: 1, ForgeOnly: true, Batch: true}, from)
	return err
}

// Comments brings in comments, by the numbers of their issues.
func (c *IssuesCopy) Comments(ctx context.Context, by map[string][]forge.Comment) error {
	return issuesync.PullComments(ctx, c.b, c.from, by)
}

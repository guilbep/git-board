package home

import (
	"context"
	"os"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/domain/issues"
)

// Here is one clone, for the server of its board: its worktrees, with their
// issues and agents, and the programs that open one.
type Here struct {
	h *Home
	r Repo
}

// At reads the worktrees of the clone that dir is a checkout of.
func At(dir string) (Here, error) {
	gitDir, err := gitDirOf(dir)
	if err != nil {
		return Here{}, err
	}
	if gitDir == "" {
		return Here{}, &app.Error{Class: app.NotFound, Err: os.ErrNotExist}
	}
	common, err := commonOf(gitDir)
	if err != nil {
		return Here{}, err
	}
	r := clone(common, []place{{dir, gitDir, common}}, func(string) string { return "." })
	return Here{&Home{Before: os.Environ()}, r}, nil
}

// Checkouts are its worktrees, and its main checkout when an issue of list
// has its branch. panes are the folders that a terminal of tmux is in.
func (x Here) Checkouts(ctx context.Context, list []issues.Issue, panes []string) ([]Checkout, error) {
	out, err := checkouts(ctx, x.r, list, nil, func(is issues.Issue) string { return label(x.r, is) })
	terminals(out, []Repo{x.r}, panes)
	return out, err
}

// Programs are those of this computer, and the person's choice.
func (x Here) Programs() (Programs, error) { return x.h.Programs() }

// OpenWith is Home's, for a worktree of this clone.
func (x Here) OpenWith(ctx context.Context, dir, with string) error {
	return x.h.openWith(ctx, x.r, dir, with)
}

// NewTree is Home's, in this clone.
func (x Here) NewTree(ctx context.Context, branch string, do bool) (Tree, error) {
	return x.h.newTree(ctx, x.r, branch, do)
}

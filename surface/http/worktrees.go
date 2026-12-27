package httpapi

import (
	"context"

	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/home"
)

// The worktrees of the clone that a board is of: which issue each is for,
// who works in it, and the programs of this computer that open one. A server
// that others reach has none to show.

type worktreesRes struct {
	Worktrees []home.Checkout `json:"worktrees"`
	Programs  *home.Programs  `json:"programs,omitempty"` // left out for who is not at this computer
}

func (s *Server) worktrees(ctx context.Context, _ struct{}) (worktreesRes, error) {
	out := worktreesRes{Worktrees: []home.Checkout{}}
	if !fromHere(ctx) {
		return out, nil
	}
	x, err := home.At(board(ctx).Dir)
	if err != nil {
		return out, err
	}
	all, err := board(ctx).Issues.List(ctx, issues.ListReq{Filter: ""})
	if err != nil {
		return out, err
	}
	got, err := x.Checkouts(ctx, all, home.TmuxPanes(ctx))
	if err != nil {
		return out, err
	}
	p, err := x.Programs()
	out.Worktrees, out.Programs = append(out.Worktrees, got...), &p
	return out, err
}

type openTreeReq struct {
	Dir  string `json:"dir"`
	With string `json:"with"` // editor, terminal, files, agent
}

func (s *Server) openTree(ctx context.Context, r openTreeReq) (struct{}, error) {
	if err := runsCode(ctx, "a program is started"); err != nil {
		return struct{}{}, err
	}
	x, err := home.At(board(ctx).Dir)
	if err != nil {
		return struct{}{}, err
	}
	return struct{}{}, x.OpenWith(ctx, r.Dir, r.With)
}

type newTreeReq struct {
	Branch string `json:"branch"`
	Go     bool   `json:"go"` // yes to the command that it says
}

func (s *Server) newTree(ctx context.Context, r newTreeReq) (home.Tree, error) {
	if err := runsCode(ctx, "a worktree is made"); err != nil {
		return home.Tree{}, err
	}
	x, err := home.At(board(ctx).Dir)
	if err != nil {
		return home.Tree{}, err
	}
	t, err := x.NewTree(ctx, r.Branch, r.Go)
	return t, on("branch", err)
}

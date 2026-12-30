package httpapi

import (
	"context"
	"errors"

	"github.com/guilbep/git-board/app"
)

// The copies (docs/spec/sync.md, Copies): the places beside origin that hold
// the whole project.

// copiesRes is every answer here.
type copiesRes struct {
	Copies []app.CopyPlace `json:"copies"`
	Note   string          `json:"note,omitempty"` // use: what origin is now
}

type placeReq struct {
	Address string `json:"address"`
	// Team writes it in the project's file: a clone uses it once the file is
	// on the base branch.
	Team bool `json:"team"`
}

func copies(ctx context.Context, _ none) (copiesRes, error) {
	list, err := board(ctx).ListCopies(ctx)
	return copiesRes{Copies: list}, err
}

func (s *Server) addCopy(ctx context.Context, r placeReq) (copiesRes, error) {
	add := func() error { return board(ctx).AddCopy(ctx, r.Address, r.Team) }
	if r.Team {
		if err := s.writeConfig(ctx, add); err != nil {
			return copiesRes{}, on("address", err)
		}
	} else if err := add(); err != nil {
		return copiesRes{}, on("address", err)
	}
	return s.copiesNow(ctx, "")
}

// copiesNow reads them from the board as it opened again.
func (s *Server) copiesNow(ctx context.Context, note string) (copiesRes, error) {
	h := s.boards.get()
	defer s.boards.release(h)
	list, err := h.b.ListCopies(ctx)
	return copiesRes{Copies: list, Note: note}, err
}

type removeCopyReq struct {
	Address string `query:"address"`
}

func (s *Server) removeCopy(ctx context.Context, r removeCopyReq) (copiesRes, error) {
	if err := s.writeConfig(ctx, func() error { return board(ctx).RemoveCopy(ctx, r.Address) }); err != nil {
		return copiesRes{}, on("address", err)
	}
	return s.copiesNow(ctx, "")
}

// useCopy makes a copy the main place: origin.
func (s *Server) useCopy(ctx context.Context, r placeReq) (copiesRes, error) {
	b := board(ctx)
	s.runMu.Lock()
	running := s.run != nil && s.run.State == "running"
	s.runMu.Unlock()
	if running || b.Syncing() {
		return copiesRes{}, &app.Error{Class: app.Busy, Err: errors.New("a sync runs: try again once it ends")}
	}
	note, err := b.UseCopy(ctx, r.Address)
	if err != nil {
		return copiesRes{}, on("address", err)
	}
	if err := s.boards.reopen(ctx); err != nil {
		return copiesRes{}, err
	}
	s.pulls.Stale()
	s.publish(ctx, Event{Kind: "config", By: clientOf(ctx)})
	return s.copiesNow(ctx, note)
}

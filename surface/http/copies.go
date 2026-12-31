package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/guilbep/git-board/app"
)

// The copies (docs/spec/sync.md, Copies): the places beside origin that hold
// the whole project.

// copiesRes is every answer here.
type copiesRes struct {
	Copies []app.CopyPlace `json:"copies"`
	Note   string          `json:"note,omitempty"` // what origin is now, or how the team gets the copy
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

// copyChoices are the forges where a copy can be made, and who you are there.
func copyChoices(ctx context.Context, _ none) (app.CopyChoices, error) {
	return board(ctx).CopyChoices(ctx)
}

// makeCopy makes the repository of a copy on a forge, and names it. A sync of
// scope copies fills it.
func (s *Server) makeCopy(ctx context.Context, r app.NewCopy) (copiesRes, error) {
	host, kind, err := app.ParseHost(r.Host, r.Kind)
	if err != nil {
		return copiesRes{}, on("host", err)
	}
	team := r.Team
	r.Host, r.Kind = host, kind
	address, err := board(ctx).MakeCopy(ctx, r)
	if err != nil {
		return copiesRes{}, on("name", err)
	}
	s.log.Info("a copy was made", "host", host)
	note := ""
	if team {
		if note, err = s.forTeam(ctx, address); err != nil { // the copy is made all the same
			note = "This clone has the copy, the team not yet: " + app.PlainLine(app.NoCredentials(err.Error()))
		}
	}
	return s.copiesNow(ctx, note)
}

func (s *Server) forTeam(ctx context.Context, address string) (string, error) {
	note, err := board(ctx).CopyForTeam(ctx, address, func(do func() error) error { return s.writeConfig(ctx, do) })
	if note != "" {
		note = strings.ToUpper(note[:1]) + note[1:]
	}
	return note, err
}

// shareCopy offers a copy to the team, by a pull request on origin's forge.
func (s *Server) shareCopy(ctx context.Context, r placeReq) (copiesRes, error) {
	note, err := s.forTeam(ctx, r.Address)
	if err != nil {
		return copiesRes{}, on("address", err)
	}
	return s.copiesNow(ctx, note)
}

// copyLogin keeps a token for the forge of a copy, as home's logins do.
func (s *Server) copyLogin(ctx context.Context, r homeTokenReq) (app.HostLogin, error) {
	host, kind, err := app.ParseHost(r.Host, r.Kind)
	if err != nil {
		return app.HostLogin{}, on("host", err)
	}
	login, err := app.KeepToken(ctx, host, kind, r.Token)
	return app.HostLogin{Host: host, Kind: kind, Login: login}, on("token", err)
}

// copyDevice starts a login in the browser there; GET /api/forges/auth/device
// says how it went.
func (s *Server) copyDevice(ctx context.Context, r homeTokenReq) (Reply, error) {
	host, kind, err := app.ParseHost(r.Host, r.Kind)
	if err != nil {
		return Reply{}, on("host", err)
	}
	d, err := app.StartDeviceAt(ctx, host, kind)
	if err != nil {
		return Reply{}, on("host", err)
	}
	return Reply{Status: http.StatusAccepted, Body: s.device.wait(s.base, host, d, func(login string) {
		s.log.Info("a token was stored from the device flow", "host", host, "login", login)
	})}, nil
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

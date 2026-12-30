package httpapi

import (
	"context"
	"net/http"

	"github.com/guilbep/git-board/app"
)

// The read of the forges that nobody asks for (app.ReadDue): a page that is
// looked at asks for it as it opens, then every 15 minutes. It is no run: the
// last one stays as it was, and a read that fails says nothing but by the age
// that the page shows.

type readRes struct {
	Reading bool `json:"reading"`
}

// readDue starts it, unless one goes on, a sync runs, or the server ends. The
// pages hear a sync event once it read a forge.
func (s *Server) readDue(ctx context.Context, _ none) (Reply, error) {
	if !board(ctx).ReadsAlone(ctx) || s.loginBlocks(ctx, nil) != nil {
		return Reply{Status: http.StatusOK, Body: readRes{}}, nil
	}
	s.runMu.Lock()
	defer s.runMu.Unlock()
	if s.syncsEnded || s.reading != nil || s.run != nil && s.run.State == "running" {
		return Reply{Status: http.StatusOK, Body: readRes{Reading: s.reading != nil}}, nil
	}
	h := s.boards.get()
	mine := s.as(ctx, h.b)
	by := clientOf(ctx)
	readCtx, stop := context.WithCancel(context.WithValue(s.base, logKey{}, s.log))
	s.reading = stop
	s.syncs.Add(1)
	go func() {
		defer s.syncs.Done()
		defer s.boards.release(h)
		defer stop()
		rep, read, err := mine.ReadDue(readCtx)
		s.runMu.Lock()
		s.reading = nil
		s.runMu.Unlock()
		switch {
		case err != nil:
			s.log.Info("the forges were not read", "why", app.NoCredentials(err.Error()))
		case read:
			s.log.Info("the forges were read", "created", rep.Created, "updated", rep.Updated)
		}
		if read {
			s.publish(readCtx, Event{Kind: "sync", By: by})
		}
	}()
	return Reply{Status: http.StatusAccepted, Body: readRes{Reading: true}}, nil
}

// stopReading ends that read, for a run that someone asked for.
func (s *Server) stopReading(ctx context.Context) {
	s.runMu.Lock()
	if s.reading != nil {
		s.reading()
	}
	s.runMu.Unlock()
	board(ctx).WaitReading(ctx)
}

type aloneReq struct {
	On bool `json:"on"`
}

// readAlone turns it on or off, for this clone.
func readAlone(ctx context.Context, r aloneReq) (Reply, error) {
	return Reply{Status: http.StatusNoContent}, board(ctx).ReadAlone(ctx, r.On)
}

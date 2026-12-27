package httpapi

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/home"
)

// What home does with the organizations that a person added: it asks their
// forges, reads there alone, and writes in the folders that it made. Such
// work can take a minute, so it goes on beside the requests, one at a time,
// and GET /api/home says how far it is.

// homeJob is the work going on, or the last one's end.
type homeJob struct {
	Kind    string       `json:"kind"`  // look, add, refresh, get
	Place   string       `json:"place"` // an organization, or a repository's address; "" for all
	Running bool         `json:"running"`
	Doing   string       `json:"doing,omitempty"` // of Done and Total
	Done    int          `json:"done"`
	Total   int          `json:"total"`
	Error   string       `json:"error,omitempty"`
	Adding  *home.Adding `json:"adding,omitempty"` // a look's end: what a person says yes to
	Says    string       `json:"says,omitempty"`   // that, in a sentence

	stop context.CancelFunc
}

// busyHome says what a person waits for, and how to stop it. s.mu is held.
func (s *homeServer) busyHome() error {
	what := map[string]string{"look": "looks at", "add": "adds", "refresh": "refreshes", "get": "gets the code of"}[s.job.Kind]
	far := ""
	if s.job.Total > 0 {
		far = fmt.Sprintf(", %d of %d", s.job.Done, s.job.Total)
	}
	return &app.Error{Class: app.Busy, Err: fmt.Errorf("home %s %s%s. Wait for its end, or press Stop: nothing is lost, and the next refresh goes on", what, cmp.Or(s.job.Place, "your organizations"), far)}
}

// work starts a job, when none runs.
func (s *homeServer) work(kind, place string, do func(ctx context.Context, tell func(doing string, done, total int)) (*home.Adding, error)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.job != nil && s.job.Running {
		return s.busyHome()
	}
	if s.ctx.Err() != nil {
		return errors.New("home is stopping")
	}
	ctx, stop := context.WithCancel(s.ctx)
	j := &homeJob{Kind: kind, Place: place, Running: true, stop: stop}
	s.job = j
	s.kids.Go(func() {
		defer stop()
		a, err := do(ctx, func(doing string, done, total int) {
			s.mu.Lock()
			j.Doing, j.Done, j.Total = doing, done, total
			s.mu.Unlock()
		})
		s.mu.Lock()
		defer s.mu.Unlock()
		j.Running, s.ended = false, time.Time{} // the rows are read again
		switch {
		case err != nil && ctx.Err() != nil:
			j.Error = "stopped"
		case err != nil:
			j.Error = app.PlainLine(app.NoCredentials(err.Error()))
		case a != nil:
			j.Adding, j.Says = a, a.Says()
		}
	})
	return nil
}

type homeAddReq struct {
	Name string `json:"name"` // host/organization, or its page's address
	Kind string `json:"kind"` // github, gitlab; "" for what the host's name says
	Go   bool   `json:"go"`   // yes to what the last look said of Name, its job's place
}

// addOrganization looks at what adding would do, and with go does it.
func (s *homeServer) addOrganization(ctx context.Context, r homeAddReq) (struct{}, error) {
	if err := runsCode(ctx, "a forge is asked"); err != nil {
		return struct{}{}, err
	}
	h := s.o.Home
	if !r.Go {
		o, err := home.ParseOrganization(strings.TrimSpace(r.Name), r.Kind)
		if err != nil {
			return struct{}{}, on("name", err)
		}
		return struct{}{}, s.work("look", o.Place, func(ctx context.Context, tell func(string, int, int)) (*home.Adding, error) {
			return h.LookAt(ctx, o, func(done, total int) { tell("repositories asked for a board", done, total) })
		})
	}
	s.mu.Lock()
	var a *home.Adding
	if s.job != nil && s.job.Adding != nil && s.job.Place == r.Name {
		a = s.job.Adding
	}
	s.mu.Unlock()
	if a == nil {
		return struct{}{}, invalid("go", errors.New("nobody was told what this does: ask without go first"))
	}
	return struct{}{}, s.work("add", a.Place, func(ctx context.Context, tell func(string, int, int)) (*home.Adding, error) {
		if err := h.Add(ctx, a, func(done, total int) { tell("folders made", done, total) }); err != nil {
			return nil, err
		}
		_, err := h.Refresh(ctx, a.Place, func(_ string, done, total int) { tell("repositories read", done, total) })
		return nil, err
	})
}

type homeRmReq struct {
	Place string `query:"place"`
	Go    bool   `query:"go"`
}

type homeRmRes struct {
	home.Removing
	Says string `json:"says"`
}

// rmOrganization says what taking one out deletes and keeps, and with go
// does it.
func (s *homeServer) rmOrganization(ctx context.Context, r homeRmReq) (homeRmRes, error) {
	if err := runsCode(ctx, "folders are deleted"); err != nil {
		return homeRmRes{}, err
	}
	s.mu.Lock()
	var busy error
	if s.job != nil && s.job.Running {
		busy = s.busyHome()
	}
	s.mu.Unlock()
	if busy != nil {
		return homeRmRes{}, busy
	}
	did, err := s.o.Home.Remove(ctx, r.Place, r.Go, nil)
	if r.Go {
		s.mu.Lock()
		s.ended = time.Time{}
		s.mu.Unlock()
	}
	return homeRmRes{did, did.Says()}, on("place", err)
}

type homeRefreshReq struct {
	Place string `json:"place"` // "" for all
}

func (s *homeServer) refresh(ctx context.Context, r homeRefreshReq) (struct{}, error) {
	if err := runsCode(ctx, "a forge is asked"); err != nil {
		return struct{}{}, err
	}
	if places := s.o.Home.Places(); r.Place != "" && !slices.Contains(places, r.Place) || len(places) == 0 {
		return struct{}{}, on("place", &app.Error{Class: app.NotFound, Err: errors.New("no such organization in this folder")})
	}
	return struct{}{}, s.work("refresh", r.Place, func(ctx context.Context, tell func(string, int, int)) (*home.Adding, error) {
		_, err := s.o.Home.Refresh(ctx, r.Place, func(place string, done, total int) { tell("repositories of "+place+" read", done, total) })
		return nil, err // what a forge did not answer is in its organization's row
	})
}

// stopWork stops the job. One that has ended is forgotten: its question
// was answered no.
func (s *homeServer) stopWork(context.Context, struct{}) (struct{}, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.job != nil && s.job.Running {
		s.job.stop()
	} else {
		s.job = nil
	}
	return struct{}{}, nil
}

type homeGetReq struct {
	Address string `json:"address"` // a repository's, host/path
}

func (s *homeServer) getCode(ctx context.Context, r homeGetReq) (struct{}, error) {
	if err := runsCode(ctx, "code is fetched"); err != nil {
		return struct{}{}, err
	}
	if !slices.ContainsFunc(s.o.Home.Now().Repositories, func(x home.Repository) bool { return x.Address != "" && x.Address == r.Address }) {
		return struct{}{}, on("address", &app.Error{Class: app.NotFound, Err: errors.New("no such repository in the list: read it again")})
	}
	return struct{}{}, s.work("get", r.Address, func(ctx context.Context, _ func(string, int, int)) (*home.Adding, error) {
		_, err := s.o.Home.Get(ctx, r.Address)
		return nil, err
	})
}

// catchUp brings what the forge has of a board into the person's clone,
// before they see it there: home showed it. It is the person's own pull,
// with their environment. One that fails is a line in the log: the board
// opens, and says itself what it lacks.
func (s *homeServer) catchUp(repo home.Repo) {
	if len(s.o.Pull) == 0 || !s.o.Home.Behind(s.ctx, repo) {
		return
	}
	ctx, end := context.WithTimeout(s.ctx, 40*time.Second)
	defer end()
	cmd := exec.CommandContext(ctx, s.o.Pull[0], s.o.Pull[1:]...)
	cmd.Dir, cmd.Env, cmd.WaitDelay = repo.Dir, s.o.Home.Before, 3*time.Second
	if out, err := cmd.CombinedOutput(); err != nil {
		s.o.Log.Warn("the board was not pulled before it opened", "repository", repo.Path, "err", err, "said", app.PlainLine(app.NoCredentials(string(out))))
	}
}

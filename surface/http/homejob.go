package httpapi

import (
	"cmp"
	"context"
	"errors"
	"fmt"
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
	Kind    string       `json:"kind"`  // look, add, refresh, get, clone, fork, check, sync, copy
	Place   string       `json:"place"` // an organization, or a repository's address; "" for all
	Running bool         `json:"running"`
	Doing   string       `json:"doing,omitempty"` // of Done and Total
	Done    int          `json:"done"`
	Total   int          `json:"total"`
	Error   string       `json:"error,omitempty"`
	Adding  *home.Adding `json:"adding,omitempty"` // a look's end: what a person says yes to
	Says    string       `json:"says,omitempty"`   // that, in a sentence
	// Syncing is a look at a sync of all: what a person says yes to
	Syncing *home.Syncing `json:"syncing,omitempty"`

	stop context.CancelFunc
}

// busyHome says what a person waits for, and how to stop it. s.mu is held.
func (s *homeServer) busyHome() error {
	what := map[string]string{"look": "looks at", "add": "adds", "refresh": "refreshes", "get": "gets the code of", "clone": "gets the code of", "fork": "forks", "check": "looks at a sync of", "sync": "syncs", "copy": "makes the copies on"}[s.job.Kind]
	far := ""
	if s.job.Total > 0 {
		far = fmt.Sprintf(", %d of %d", s.job.Done, s.job.Total)
	}
	return &app.Error{Class: app.Busy, Err: fmt.Errorf("home %s %s%s. Wait for its end, or press Stop: nothing is lost, and the next refresh goes on", what, cmp.Or(s.job.Place, "your organizations"), far)}
}

// question is what a job ends with, for a person to say yes to: a
// *home.Adding, a *home.Syncing, or nil.
type question interface{ Says() string }

// work starts a job, when none runs.
func (s *homeServer) work(kind, place string, do func(ctx context.Context, tell func(doing string, done, total int)) (question, error)) error {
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
			j.Says = a.Says()
			switch a := a.(type) {
			case *home.Adding:
				j.Adding = a
			case *home.Syncing:
				j.Syncing = a
			}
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
		return struct{}{}, s.work("look", o.Place, func(ctx context.Context, tell func(string, int, int)) (question, error) {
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
	return struct{}{}, s.work("add", a.Place, func(ctx context.Context, tell func(string, int, int)) (question, error) {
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
	return struct{}{}, s.refreshed(r.Place)
}

func (s *homeServer) refreshed(at string) error {
	return s.work("refresh", at, func(ctx context.Context, tell func(string, int, int)) (question, error) {
		_, err := s.o.Home.Refresh(ctx, at, func(place string, done, total int) { tell("repositories of "+place+" read", done, total) })
		return nil, err // what a forge did not answer is in its organization's row
	})
}

type homeSyncReq struct {
	Place string `json:"place"`
	Go    bool   `json:"go"` // yes to what the last look said, its job's
}

// syncAll looks at what a sync of each board of an organization sends, and
// with go does it.
func (s *homeServer) syncAll(ctx context.Context, r homeSyncReq) (struct{}, error) {
	if err := runsCode(ctx, "boards are synced"); err != nil {
		return struct{}{}, err
	}
	h := s.o.Home
	if !slices.Contains(h.Places(), r.Place) {
		return struct{}{}, on("place", &app.Error{Class: app.NotFound, Err: errors.New("no such organization in this folder")})
	}
	if !r.Go {
		return struct{}{}, s.work("check", r.Place, func(ctx context.Context, tell func(string, int, int)) (question, error) {
			return h.LookAtSync(ctx, r.Place, func(done, total int) { tell("boards looked at", done, total) })
		})
	}
	s.mu.Lock()
	var look *home.Syncing
	if s.job != nil && s.job.Syncing != nil && s.job.Place == r.Place {
		look = s.job.Syncing
	}
	s.mu.Unlock()
	if look == nil {
		return struct{}{}, invalid("go", errors.New("nobody was told what this sends: ask without go first"))
	}
	return struct{}{}, s.work("sync", r.Place, func(ctx context.Context, tell func(string, int, int)) (question, error) {
		notes, err := h.SyncAll(ctx, look, func(done, total int) { tell("boards synced", done, total) })
		if len(notes) > 0 { // a person reads them where they read what went wrong
			more := ""
			if n := len(notes) - 3; n > 0 {
				more = fmt.Sprintf(". And %d more", n)
			}
			err = errors.Join(err, errors.New(strings.Join(notes[:min(3, len(notes))], ". ")+more))
		}
		return nil, err
	})
}

// copyHosts are the forges where copies can be made, and who you are there.
func (s *homeServer) copyHosts(ctx context.Context, _ struct{}) (items[app.HostLogin], error) {
	if err := runsCode(ctx, "a forge is asked"); err != nil {
		return items[app.HostLogin]{}, err
	}
	all, err := s.o.Home.CopyHosts(ctx)
	return items[app.HostLogin]{Items: all}, err
}

type homeCopyReq struct {
	Host         string   `json:"host"` // "" fills the copies that they have
	Kind         string   `json:"kind"`
	Repositories []string `json:"repositories"`
}

// makeCopies makes a private copy of each repository on a forge, and fills it.
func (s *homeServer) makeCopies(ctx context.Context, r homeCopyReq) (struct{}, error) {
	if err := runsCode(ctx, "copies are made"); err != nil {
		return struct{}{}, err
	}
	if len(r.Repositories) == 0 {
		return struct{}{}, invalid("repositories", errors.New("name the repositories to copy"))
	}
	place := "the forges that have them"
	if r.Host != "" {
		var err error
		if r.Host, r.Kind, err = app.ParseHost(r.Host, r.Kind); err != nil {
			return struct{}{}, on("host", err)
		}
		place = r.Host
	}
	return struct{}{}, s.work("copy", place, func(ctx context.Context, tell func(string, int, int)) (question, error) {
		return nil, s.o.Home.MakeCopies(ctx, r.Host, r.Kind, r.Repositories, func(done, total int) { tell("repositories copied", done, total) })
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
	Address string `json:"address"` // a repository's, host/path, or an organization's
	Go      bool   `json:"go"`      // of an organization: yes to what it says
}

type homeGetRes struct {
	*home.Wanted
	Says string `json:"says,omitempty"` // what all the code of an organization is
}

func (s *homeServer) getCode(ctx context.Context, r homeGetReq) (homeGetRes, error) {
	if err := runsCode(ctx, "code is fetched"); err != nil {
		return homeGetRes{}, err
	}
	if h := s.o.Home; slices.Contains(h.Places(), r.Address) {
		if !r.Go {
			w, err := h.Wants(ctx, r.Address)
			return homeGetRes{&w, w.Says()}, err
		}
		return homeGetRes{}, s.work("get", r.Address, func(ctx context.Context, tell func(string, int, int)) (question, error) {
			return nil, h.GetAll(ctx, r.Address, func(done, total int) { tell("repositories got", done, total) })
		})
	}
	if !slices.ContainsFunc(s.o.Home.Now().Repositories, func(x home.Repository) bool { return x.Address != "" && x.Address == r.Address }) {
		return homeGetRes{}, on("address", &app.Error{Class: app.NotFound, Err: errors.New("no such repository in the list: read it again")})
	}
	return homeGetRes{}, s.work("get", r.Address, func(ctx context.Context, _ func(string, int, int)) (question, error) {
		_, err := s.o.Home.Get(ctx, r.Address)
		return nil, err
	})
}

// catchUp brings what home showed of a board into the person's clone, before
// they see it there. One that fails is a line in the log: the board opens,
// and says itself what it lacks.
func (s *homeServer) catchUp(repo home.Repo) {
	ctx, end := context.WithTimeout(s.ctx, 40*time.Second)
	defer end()
	if err := s.o.Home.CatchUp(ctx, repo); err != nil {
		s.o.Log.Warn("the board opens without what is new in home", "repository", repo.Path, "err", app.NoCredentials(err.Error()))
	}
}

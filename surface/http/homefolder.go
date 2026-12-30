package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/home"
)

// The folder of the page, and its change: the same port, door and session,
// and a home of its own for the other folder.

// homes are the home shown, and those before it, whose boards still stop.
type homes struct {
	at  string // the server's address
	now atomic.Pointer[http.Handler]
	all sync.WaitGroup
}

func (hs *homes) ServeHTTP(w http.ResponseWriter, r *http.Request) { (*hs.now.Load()).ServeHTTP(w, r) }

func (hs *homes) wait() { hs.all.Wait() }

// show serves s until the server ends or a person chooses another folder:
// then the next is served at once, and s's boards stop beside it.
func (hs *homes) show(s *homeServer) {
	server := s.ctx
	ctx, end := context.WithCancel(server)
	moves := make(chan *home.Home, 1)
	s.ctx, s.moves = ctx, moves
	remove := s.keepHome(hs.at)
	h := s.handler()
	hs.now.Store(&h)
	if s.o.Say != nil {
		s.kids.Go(func() { s.tell(tellEvery) })
	}
	hs.all.Go(func() {
		defer end()
		select {
		case <-server.Done():
		case next := <-moves:
			o := s.o
			o.Home = next
			after := newHomeServer(server, o)
			after.door, after.stop = s.door, s.stop
			hs.show(after)
		}
		end()
		remove()
		s.kids.Wait()
	})
}

type homeFolderReq struct {
	Folder string `query:"folder" json:"folder"` // whole, or from ~; "" for the page's own
}

// lookAtFolder says what choosing a folder would do.
func (s *homeServer) lookAtFolder(_ context.Context, r homeFolderReq) (home.Folder, error) {
	if r.Folder == "" {
		folder, _, err := s.o.Home.Server()
		if err != nil {
			return home.Folder{}, err
		}
		r.Folder = folder
	}
	f, err := home.FolderAt(r.Folder)
	return f, on("folder", err)
}

// move keeps a folder as the person's, makes it when it is new, and shows
// it from now on. Nothing in the folder before changes.
func (s *homeServer) move(ctx context.Context, r homeFolderReq) (home.Folder, error) {
	if err := runsCode(ctx, "a folder is chosen"); err != nil {
		return home.Folder{}, err
	}
	f, err := home.FolderAt(r.Folder)
	if err != nil {
		return f, on("folder", err)
	}
	if s.moves == nil {
		return f, errors.New("this home stays in its folder")
	}
	next, err := s.o.Home.In(f.Folder)
	if err != nil {
		return f, err
	}
	was, _, err := s.o.Home.Server()
	if err != nil {
		return f, err
	}
	if was != f.Folder {
		if _, runs := HomeRunning(ctx, next); runs {
			return f, on("folder", &app.Error{Class: app.Usage, Err: fmt.Errorf("another home runs for %s: git board home stop %s, then choose it here", f.Folder, f.Folder)})
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.job != nil && s.job.Running {
		return f, s.busyHome()
	}
	if err := home.KeepFolder(ctx, f); err != nil {
		return f, err
	}
	if was == f.Folder {
		return f, nil
	}
	select {
	case s.moves <- next:
	default: // two at once: the first one goes
	}
	// the answer goes with the next home there, so that the page reads it
	select {
	case <-s.ctx.Done():
	case <-time.After(5 * time.Second):
	}
	return f, nil
}

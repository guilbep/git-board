package httpapi

import (
	"context"
	"errors"
	"time"

	"github.com/guilbep/git-board/home"
)

// The acts that change what code is on this computer. Each is a person's, on
// one thing that they named; a look says first what it does.

// again makes the next rows be read from the disk.
func (s *homeServer) again() {
	s.mu.Lock()
	s.ended = time.Time{}
	s.mu.Unlock()
}

type homeCloneReq struct {
	Address string `json:"address"` // what a person pastes
}

func (s *homeServer) clone(ctx context.Context, r homeCloneReq) (struct{}, error) {
	if err := runsCode(ctx, "code is fetched"); err != nil {
		return struct{}{}, err
	}
	place, err := home.CloneOf(r.Address)
	if err != nil {
		return struct{}{}, on("address", err)
	}
	return struct{}{}, s.work("clone", place, func(ctx context.Context, _ func(string, int, int)) (*home.Adding, error) {
		_, err := s.o.Home.Clone(ctx, r.Address)
		return nil, err
	})
}

type homeDecloneReq struct {
	Repository string `query:"repository"` // a path of the list
	Go         bool   `query:"go"`
}

// declone says what would be lost with a clone's code, and with go removes
// it when that is nothing.
func (s *homeServer) declone(ctx context.Context, r homeDecloneReq) (home.Declone, error) {
	if err := runsCode(ctx, "a folder is deleted"); err != nil {
		return home.Declone{}, err
	}
	did, err := s.o.Home.Declone(ctx, r.Repository, r.Go)
	if r.Go {
		s.again()
	}
	return did, on("repository", err)
}

type homeTreeReq struct {
	Repository string `json:"repository"`
	Branch     string `json:"branch"`
	Go         bool   `json:"go"`
}

func (s *homeServer) newTree(ctx context.Context, r homeTreeReq) (home.Tree, error) {
	if err := runsCode(ctx, "a worktree is made"); err != nil {
		return home.Tree{}, err
	}
	t, err := s.o.Home.NewTree(ctx, r.Repository, r.Branch, r.Go)
	if r.Go {
		s.again()
	}
	return t, on("branch", err)
}

type homeTidyRes struct {
	Worktrees []home.Done `json:"worktrees"`
}

func (s *homeServer) tidy(ctx context.Context, _ struct{}) (homeTidyRes, error) {
	done, err := s.o.Home.Tidy(ctx, nil)
	return homeTidyRes{done}, err
}

type homeTidyReq struct {
	Dirs []string `json:"dirs"` // of the look
}

func (s *homeServer) tidyUp(ctx context.Context, r homeTidyReq) (homeTidyRes, error) {
	if err := runsCode(ctx, "folders are deleted"); err != nil {
		return homeTidyRes{}, err
	}
	if len(r.Dirs) == 0 {
		return homeTidyRes{}, invalid("dirs", errors.New("name the worktrees to remove"))
	}
	did, err := s.o.Home.Tidy(ctx, r.Dirs)
	s.again()
	return homeTidyRes{did}, err
}

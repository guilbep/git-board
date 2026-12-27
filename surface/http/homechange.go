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

type homeForkReq struct {
	Repository string `json:"repository"`
	Go         bool   `json:"go"`
}

// fork says where the fork would be, and with go makes it: the one write of
// home's on a forge.
func (s *homeServer) fork(ctx context.Context, r homeForkReq) (home.Fork, error) {
	if err := runsCode(ctx, "a forge is written to"); err != nil {
		return home.Fork{}, err
	}
	if !r.Go {
		f, err := s.o.Home.Fork(ctx, r.Repository, false)
		return f, on("repository", err)
	}
	return home.Fork{}, s.work("fork", r.Repository, func(ctx context.Context, _ func(string, int, int)) (*home.Adding, error) {
		_, err := s.o.Home.Fork(ctx, r.Repository, true)
		return nil, err
	})
}

type homeRecipesReq struct {
	Repository string `query:"repository"`
	Dir        string `query:"dir"` // one of its worktrees; "" for its own checkout
}

type homeRecipesRes struct {
	Recipes []home.Recipe `json:"recipes"`
}

func (s *homeServer) recipes(_ context.Context, r homeRecipesReq) (homeRecipesRes, error) {
	out, _, err := s.o.Home.Recipes(r.Repository, r.Dir)
	if out == nil {
		out = []home.Recipe{}
	}
	return homeRecipesRes{out}, on("repository", err)
}

type homeRunReq struct {
	Repository string `json:"repository"`
	Dir        string `json:"dir"`
	ID         string `json:"id"` // of the list that the person read
}

// run starts a recipe in the person's terminal. A request names one, and
// never sends a command.
func (s *homeServer) run(ctx context.Context, r homeRunReq) (home.Recipe, error) {
	if err := runsCode(ctx, "a command is run"); err != nil {
		return home.Recipe{}, err
	}
	out, err := s.o.Home.Run(ctx, r.Repository, r.Dir, r.ID)
	return out, on("id", err)
}

type homeKindReq struct {
	Repository string `json:"repository"`
	Kind       string `json:"kind"` // "" for home's own guess
}

func (s *homeServer) kind(ctx context.Context, r homeKindReq) (struct{}, error) {
	return struct{}{}, on("kind", s.o.Home.SetKind(ctx, r.Repository, r.Kind))
}

type homeSendReq struct {
	Repository string   `json:"repository"`
	Refs       []string `json:"refs"` // of the blocks that a look named
}

func (s *homeServer) send(ctx context.Context, r homeSendReq) (struct{}, error) {
	if err := runsCode(ctx, "commits are sent"); err != nil {
		return struct{}{}, err
	}
	return struct{}{}, on("refs", s.o.Home.Send(ctx, r.Repository, r.Refs))
}

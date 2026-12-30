package httpapi

import (
	"context"

	"github.com/guilbep/git-board/app"
)

// The cycle's set-up (Settings › Cycle, api.md): what the project's own
// files suggest as checks and suites, and the signers file. A write sets
// a command that a run executes, or whose results count: it passes the
// code gate, as a write of those keys does.

func cycleSetup(ctx context.Context, _ none) (Reply, error) {
	s, err := board(ctx).ReadCycleSetup(ctx)
	return Reply{Body: s}, err
}

type cycleSetupReq struct {
	Checks   []string `json:"checks"` // by name; null: every one proposed
	Tests    []string `json:"tests"`
	Name     string   `json:"name"` // what your key signs as
	NoSigner bool     `json:"no_signer"`
	// Findings, given, is written alone: the private place of the security
	// findings, "" for none, and a person's word that it is private.
	Findings *string `json:"findings"`
	Private  bool    `json:"findings_private"`
}

func (s *Server) writeCycleSetup(ctx context.Context, r cycleSetupReq) (Reply, error) {
	return s.setup(ctx, "a check is set up", func(b *app.Board) error {
		if r.Findings != nil {
			return b.SetFindings(*r.Findings, r.Private)
		}
		return b.WriteCycleSetup(ctx, app.CycleSetupPick{Checks: r.Checks, Tests: r.Tests, Name: r.Name, NoSigner: r.NoSigner})
	})
}

type signerReq struct {
	Name string `json:"name"`
	Key  string `json:"key"` // a .pub file's line; "" for this machine's own
}

func (s *Server) addSigner(ctx context.Context, r signerReq) (Reply, error) {
	return s.setup(ctx, "a signer is added", func(b *app.Board) error { return b.AddCycleSigner(ctx, r.Name, r.Key) })
}

type removeSignerReq struct {
	Key string `query:"key"` // in base64, as the read gives it
}

func (s *Server) removeSigner(ctx context.Context, r removeSignerReq) (Reply, error) {
	return s.setup(ctx, "a signer is removed", func(b *app.Board) error { return b.RemoveCycleSigner(r.Key) })
}

// setup does one write behind the code gate, and answers the set-up after it.
func (s *Server) setup(ctx context.Context, what string, write func(*app.Board) error) (Reply, error) {
	return s.guarded(ctx, what, write, func(b *app.Board) (any, error) { return b.ReadCycleSetup(ctx) })
}

// guarded does one write behind the code gate, and answers what read gives
// after it.
func (s *Server) guarded(ctx context.Context, what string, write func(*app.Board) error, read func(*app.Board) (any, error)) (Reply, error) {
	if err := runsCode(ctx, what); err != nil {
		return Reply{}, err
	}
	b := board(ctx)
	if err := s.writeConfig(ctx, func() error { return write(b) }); err != nil {
		return Reply{}, err
	}
	// the request's board holds the file from before: the new one's
	h := s.boards.get()
	defer s.boards.release(h)
	after, err := read(s.as(ctx, h.b))
	return Reply{Body: after}, err
}

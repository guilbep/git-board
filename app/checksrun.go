package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"

	"github.com/guilbep/git-board/domain/cycle"
	"github.com/guilbep/git-board/domain/releases/proof"
	"github.com/guilbep/git-board/tools/ship"
)

// ChecksRun is a run of the base's checks at a commit, ready to start:
// what runs, and who signs (ADR 0001, sections 2 and 4).
type ChecksRun struct {
	Issue  string   // the issue's whole id, when run at its head
	Commit string   // the whole sha
	Base   string   // the base branch whose rules run
	Names  []string // what runs, in order
	// Pushed is Run's note on pushing the proofs to origin: "" when they
	// went, or when nothing was written.
	Pushed string
	b      *Board
	dir    string
	suites map[string]proof.Suite
	key    string
	writer string
}

// PrepareChecks reads the rules as Verify does (the same keys the gate
// looks up), and chooses what runs at commit (HEAD by default): each
// [cycle.checks.*] not proven there, or names, checks or [cycle.tests.*]
// (v1's tests run), proven or not. A where = "ci" one never runs here. The
// cycle's: off, it refuses. No signing key, it refuses before anything runs.
// CheckResult is one check's recorded result: proof's.
type CheckResult = proof.Result

func (b *Board) PrepareChecks(ctx context.Context, base, commit string, names []string) (*ChecksRun, error) {
	if err := b.Config.Experimental(cycle.Feature); err != nil {
		return nil, err
	}
	if commit == "" {
		commit = "HEAD"
	}
	sha, err := ship.Git(ctx, b.Dir, "rev-parse", "--verify", "--end-of-options", commit+"^{commit}")
	if err != nil {
		return nil, err
	}
	if base == "" {
		base = b.BaseRef(ctx, b.Config.Branches.Base)
	}
	rules, err := AtBase(ctx, b.Dir, base)
	if err != nil {
		return nil, err
	}
	r := &ChecksRun{Commit: sha, Base: base, Names: []string{}, b: b, dir: b.Dir, suites: map[string]proof.Suite{}}
	if len(names) == 0 {
		g, err := rules.Gate(ctx, b.Dir, sha)
		if err != nil {
			return nil, err
		}
		for _, c := range g.Checks { // the non-ci checks, by name
			if !c.Proven {
				r.Names, r.suites[c.Name] = append(r.Names, c.Name), rules.Checks[c.Name]
			}
		}
	}
	for _, name := range names {
		s, ok := rules.Checks[name]
		if !ok {
			s, ok = rules.Tests[name]
		}
		switch {
		case !ok:
			return nil, &Error{Class: NotFound, Err: fmt.Errorf("no check or test %q in %s on %s", name, ".git-board.toml", base)}
		case s.Where == "ci":
			return nil, &Error{Class: Usage, Err: fmt.Errorf("%s runs on the forge (where = \"ci\")", name)}
		}
		r.Names, r.suites[name] = append(r.Names, name), s
	}
	if len(r.Names) == 0 {
		return r, nil
	}
	if r.key, err = proof.SigningKey(ctx, b.Dir); err != nil {
		return nil, &Error{Class: Usage, Err: err}
	}
	if r.writer, err = proof.WriterName(ctx, b.Dir); err != nil {
		return nil, err
	}
	return r, nil
}

// Run runs each name in a clean checkout, signs and appends its result
// (proof.Run), and tells each as it ends. A check that can't start
// records nothing: its error is told, and the run goes on. It stops when
// ctx ends. Once a line is written, it pushes this clone's proofs to
// origin (pushProofs): a failure is the note Pushed, never an error.
func (r *ChecksRun) Run(ctx context.Context, tell func(name string, res proof.Result, err error)) ([]proof.Result, error) {
	var out []proof.Result
	var errs []error
	for _, name := range r.Names {
		res, err := proof.Run(ctx, r.dir, r.Commit, name, r.suites[name], r.key, r.writer)
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		if tell != nil {
			tell(name, res, err)
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		out = append(out, res)
	}
	if len(out) > 0 {
		r.Pushed = r.b.pushOwnProofs(ctx)
	}
	return out, errors.Join(errs...)
}

// RunChecks is PrepareChecks then Run: what git board verify --run does.
func (b *Board) RunChecks(ctx context.Context, base, commit string, names []string, tell func(string, proof.Result, error)) ([]proof.Result, error) {
	r, err := b.PrepareChecks(ctx, base, commit, names)
	if err != nil {
		return nil, err
	}
	return r.Run(ctx, tell)
}

// PrepareIssueChecks is PrepareChecks at the head of the issue's branch,
// against its base, as the cycle's gate reads them. Once the pull request
// merged, it is at the merged commit: the one the sign-off asks proofs of.
// red runs at the commit that added the issue's tests instead (RedRun).
func (b *Board) PrepareIssueChecks(ctx context.Context, id string, names []string, red bool) (*ChecksRun, error) {
	if !b.CycleOn() {
		return nil, ErrCycleOff
	}
	th, err := b.Issues.Show(ctx, id)
	if err != nil {
		return nil, err
	}
	// the cached PRs, as the cycle's read picks the lane: the same head
	in, err := b.Evidence(ctx, th, "", b.cachedPRs(), nil)
	if err != nil {
		return nil, err
	}
	merged := mergedAt(in)
	commit := cmp.Or(merged, in.Head)
	if red {
		if commit, merged = redCommit(in), ""; commit == "" {
			return nil, usagef("no test of this issue has to fail before the fix, or none is written yet")
		}
	}
	if commit == "" {
		return nil, &Error{Class: Usage, Err: errors.New("no branch names this issue yet: nothing to run the checks at")}
	}
	// merged on the forge: the base fetched brings the merged commit here
	if merged != "" && !b.hasCommit(ctx, merged) {
		if err := b.fetchBase(ctx, in.Base); err != nil {
			return nil, err
		}
		if !b.hasCommit(ctx, merged) {
			return nil, usagef("the merged commit %s is not on %s of %s: fetch it, then run the checks again", merged[:min(7, len(merged))], in.Base, NumbersRemote)
		}
	}
	r, err := b.PrepareChecks(ctx, in.Base, commit, names)
	if r != nil {
		r.Issue = string(th.ID)
	}
	return r, err
}

package app

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"

	"github.com/guilbep/git-board/domain/issues/issuesync"
	"github.com/guilbep/git-board/obs"
	"github.com/guilbep/git-board/store/git"
	"github.com/guilbep/git-board/tools/ghproject"
)

// The whole sync (git board sync): a git pull from the remote, the forges'
// sync, then a git push to the remote, which numbers what origin has, as
// v1's internal/store SyncWhole. A failed pull stops the steps after it;
// a failed forge step is told, and the push still runs.
// The GitHub Project's step runs the bridge both ways when
// [github-project] names one (ghproject).
// The check (sync --check) is a fetch and compare, the forges' dry run on
// a copy of the refs, and the Project's check: one report of what the
// sync does, part by part (docs/guide/cli.md, sync). A failed
// fetch is told, and the check goes on: it writes nothing.

// The steps.
const (
	StepPull    = "pull"
	StepForges  = "forges"
	StepProject = "project"
	StepPush    = "push"
	StepPlace   = "findings" // the private place of the security findings
	StepCopies  = "copies"   // the places that hold the whole project beside origin
)

// Whole is one whole sync: its remote, its forge step (nil: none has its
// sync on), and who hears each step: running, done, skipped or failed,
// with a note.
type Whole struct {
	Remote string
	// DryRun is the check: a fetch and compare, the forges' dry run (the
	// caller's Forges) and the Project's check; nothing written.
	DryRun bool
	Forges func(context.Context) error
	// NoProject skips the GitHub Project's step (sync --git).
	NoProject bool
	// Only are the parts the sync writes, nil every one; the caller's
	// Forges take them too. The Project pulls with a pull part, and is
	// written to with send; create alone leaves it out (projectSide).
	Only []Part
	// Receive takes the changes of the others and sends nothing: the git
	// pull without this clone's numbers, the Project's values into the
	// labels, and no git push. The caller's Forges pull alone (WayPull):
	// SyncForges refuses any other way under it.
	Receive bool
	// Sending is the sync's summary (Sending): a check writes in it what
	// the Project's step and the push would send, a sync sends to the
	// Project only what it showed. The caller's Forges take it too. Nil
	// sends all, unasked. A check with one stops at a failed fetch, as the
	// sync would, and at a forge step that fails: it may have shown some of
	// its writes. A Project it can't read is in Sending.Left, and is no error.
	Sending *Sending
	// Project hears the Project step's report, nil none.
	Project func(ghproject.Report)
	Step    func(name, state, note string)
}

// stage is a step of a whole sync.
type stage struct {
	name, skip string // skip: why, when do is nil
	do         func(context.Context) (string, error)
}

// hasRemote says the repository has the remote.
func (b *Board) hasRemote(ctx context.Context, remote string) (bool, error) {
	rs, err := b.Remotes(ctx)
	return slices.Contains(rs, remote), err
}

// SyncWhole runs the whole sync's steps in turn, each told.
func (b *Board) SyncWhole(ctx context.Context, w Whole) error {
	step := w.Step
	if step == nil {
		step = func(string, string, string) {}
	}
	has := false
	copies := &copying{b: b, forNow: w.DryRun}
	if b.inGit() {
		var err error
		if w.Remote == BoardRemote {
			if copies.all, err = b.Copies(ctx); err != nil {
				return err
			}
		}
		if has, err = b.hasRemote(ctx, w.Remote); err != nil {
			return err
		}
		gp, _ := b.Config.Tools.GithubProject.Get()
		if !has && len(copies.all) == 0 && w.Forges == nil && (gp.Number == 0 || w.NoProject) {
			return fmt.Errorf("nothing to sync: no git remote %s, no forge with its sync on, no [github-project]", w.Remote)
		}
	}
	noRemote := "no git remote " + w.Remote
	if !b.inGit() {
		noRemote = "the board is kept in " + b.DatastoreName() + ", which every clone shares"
	}
	steps := []stage{
		{StepPull, noRemote, nil},
		{StepForges, "no forge has its sync on", nil},
		{StepProject, "no [github-project] in .git-board.toml", nil},
		{StepPush, noRemote, nil},
	}
	if set, err := b.findingsPlace(ctx); !w.DryRun && b.CycleOn() && (err != nil || set.address != "") {
		place := stage{StepPlace, "only receiving", nil}
		if !w.Receive {
			place.do = func(ctx context.Context) (string, error) {
				p, err := b.shareFindings(ctx, "", placeSyncWait)
				if p == nil {
					return "", err
				}
				return p.Name, err
			}
		}
		steps = append(steps, place)
	}
	if len(copies.all) > 0 {
		steps = append(steps, copies.step(w))
	}
	if w.Receive {
		if err := ReceivesOnly(w.Only); err != nil {
			return err
		}
	}
	side, ok := projectSide(w.Only)
	if w.Receive {
		side = ghproject.Labels
	}
	if gp, _ := b.Config.Tools.GithubProject.Get(); gp.Owner != "" && gp.Number != 0 && !w.NoProject && !ok {
		steps[2].skip = "create alone writes nothing to the Project"
	} else if gp.Owner != "" && gp.Number != 0 && !w.NoProject {
		steps[2].do = func(ctx context.Context) (string, error) {
			r, err := b.ProjectSend(ctx, side, !w.DryRun, 0, w.Sending)
			if w.Project != nil && err == nil {
				w.Project(r)
			}
			return ProjectNote(r), err
		}
	}
	if has {
		steps[0].do = func(ctx context.Context) (string, error) { return b.pull(ctx, w.Remote, w.Receive) }
		steps[3].do = func(ctx context.Context) (string, error) { return b.pushAfter(ctx, w.Remote) }
		if w.Receive {
			steps[3].do, steps[3].skip = nil, "only receiving"
		}
		if w.DryRun {
			steps[0].do = func(ctx context.Context) (string, error) {
				waits, note, err := b.pullCheck(ctx, w.Remote, w.Receive)
				if w.Sending != nil && !w.Receive && waits.Issues.Send > 0 {
					w.Sending.Git = &SendingGit{Remote: w.Remote, Visibility: b.remoteVisibility(ctx, w.Remote), Issues: waits.Issues.Send}
					if g, ok := b.Kernel.Store().(*git.Store); ok {
						w.Sending.Git.findings, _, _ = b.pushedFindings(ctx, g, w.Remote)
					}
					w.Sending.Git.copies = copies.named()
				}
				return note, err
			}
			steps[3].do, steps[3].skip = nil, "a check pushes nothing: the fetch compared"
		}
	}
	if len(copies.all) > 0 {
		steps[0].do = copies.pullFirst(w, steps[0].do)
		if send := steps[3].do; send != nil {
			steps[3].do = func(ctx context.Context) (string, error) {
				if copies.down != "" {
					return "", fmt.Errorf("%w: %s", errOriginDown, copies.down)
				}
				return send(ctx)
			}
		}
	}
	if w.Forges != nil { // past the pull: a failed one stops here, and with no remote there is no other clone
		steps[1].do = func(ctx context.Context) (string, error) {
			ctx = context.WithValue(ctx, boardPulled{}, true)
			if w.Receive {
				ctx = context.WithValue(ctx, receiving{}, true)
			}
			return "", w.Forges(ctx)
		}
	}
	ctx = exchanging(ctx) // the push does not ask again what the pull just read
	var errs []error
	for i, s := range steps {
		if s.do == nil {
			step(s.name, "skipped", s.skip)
			continue
		}
		step(s.name, "running", "")
		sctx, end := obs.Start(ctx, "sync "+s.name)
		note, err := s.do(sctx)
		end(err)
		if err == nil {
			step(s.name, "done", note)
			continue
		}
		if errors.Is(err, errOriginDown) { // the copies stand in for it, and the next sync sends
			step(s.name, "skipped", NoCredentials(err.Error()))
			continue
		}
		step(s.name, "failed", NoCredentials(err.Error()))
		asks := w.DryRun && w.Sending != nil
		if asks && s.name == StepProject && ctx.Err() == nil { // its edits are planned at once, or not at all
			w.Sending.leave(theProject, err)
			continue
		}
		errs = append(errs, fmt.Errorf("%s: %w", s.name, err))
		// a check writes nothing: past a failed fetch it still says what
		// the forges and the Project hold
		if s.name == StepPull && !w.DryRun || asks || ctx.Err() != nil {
			for _, rest := range steps[i+1:] {
				step(rest.name, "skipped", s.name+" failed")
			}
			break
		}
	}
	return errors.Join(errs...)
}

// MaySend says the sync could write on a forge or on the Project: then a
// person is asked first. The git remote alone asks nothing.
func (b *Board) MaySend(w Whole) bool {
	if w.DryRun || w.Receive {
		return false
	}
	sends := w.Only == nil || slices.Contains(w.Only, issuesync.Create) || slices.Contains(w.Only, issuesync.Send)
	side, ok := projectSide(w.Only)
	gp, _ := b.Config.Tools.GithubProject.Get()
	project := gp.Owner != "" && gp.Number != 0 && gp.Write && !w.NoProject && ok && side != ghproject.Labels
	return w.Forges != nil && sends || project
}

// Pulls are the parts of only that receive: nil for every one.
func Pulls(only []Part) []Part {
	if only == nil {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(only), func(p Part) bool { return ReceivesOnly([]Part{p}) != nil })
}

// ReceivesOnly refuses the parts that send, for a sync that only receives.
func ReceivesOnly(only []Part) error {
	for _, p := range only {
		if p == issuesync.Create || p == issuesync.Send {
			return usage(fmt.Errorf("part %q sends: a sync that only receives takes pull-changes and pull-new", p))
		}
	}
	return nil
}

// projectSide is the Project's side for the parts a sync writes: its
// labels with a pull part, the Project with send. A creation is no item
// of the Project yet, so create writes nothing there: with create alone
// the Project has no side, and ok is false.
func projectSide(only []Part) (_ ghproject.Side, ok bool) {
	pulls := only == nil || slices.Contains(only, issuesync.PullChanges) || slices.Contains(only, issuesync.PullNew)
	pushes := only == nil || slices.Contains(only, issuesync.Send)
	switch {
	case pulls && pushes:
		return ghproject.Both, true
	case pulls:
		return ghproject.Labels, true
	case pushes:
		return ghproject.OnGH, true
	}
	return "", false
}

var credentials = regexp.MustCompile(`://[^/\s@]+@`)

// NoCredentials is a text with the user and password of every URL in it
// taken out: a git URL may carry a token.
func NoCredentials(s string) string { return credentials.ReplaceAllString(s, "://") }

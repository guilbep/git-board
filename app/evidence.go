package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/guilbep/git-board/domain/cycle"
	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/tools/branches"
	"github.com/guilbep/git-board/tools/code"
)

// The cycle's evidence (v1's internal/evidence): what the cycle computes
// an issue's step from, read here: its branches against the base, their
// files and the plan file through git, and its PRs from the caller's
// cache. The cycle computes; this reads.

// Evidence is the issue's cycle.Input, read from the board, git and the
// PRs (nil: none). me is the viewer's login. Render, when set, is the
// plan's Markdown as HTML.
func (b *Board) Evidence(ctx context.Context, th issues.Thread, me string, pulls cycle.Pulls, render func(string) string) (cycle.Input, error) {
	return b.EvidenceIn(ctx, b.keptCode(ctx), th, me, pulls, render)
}

// codeKept is the code's reads an issue's cycle makes, kept across
// requests while the branches stay where they are (refsStamp): the
// branches, origin's HEAD, the plan files grepped, the base's history.
// Opening an issue started 4 gits for them, ~60 ms.
type codeKept = kept[*branches.Ancestry]

// keptCode is the board's kept Ancestry, started over when a ref moved.
func (b *Board) keptCode(ctx context.Context) *branches.Ancestry {
	stamp := ""
	if common := b.forges.commonDir(ctx, b.Dir); common != "" {
		stamp = refsStamp(common)
	}
	anc, _ := b.code.get(stamp, func() (*branches.Ancestry, error) {
		r := b.Code()
		r.Kept = code.NewKept()
		return branches.NewAncestry(r), nil
	})
	return anc
}

// CodeStamp names where the branches are (refsStamp), and the PRs read
// (PullCache's generation), and the security entries of this clone: what the Work page's rows read beside the
// board; "" when it can't be told.
func (b *Board) CodeStamp(ctx context.Context) string {
	common := b.forges.commonDir(ctx, b.Dir)
	if common == "" {
		return ""
	}
	gen := uint64(0)
	if b.PRs != nil {
		gen = b.PRs.Gen()
	}
	here, ok := b.hereStamp(ctx)
	if !ok {
		return ""
	}
	return fmt.Sprintf("%s\nprs %d\n%s", refsStamp(common), gen, here)
}

// refsStamp names where the branches are, from the files git keeps them
// in, without a git: packed-refs, the reftable folder, and each folder
// under refs/heads and refs/remotes, whose time a ref written (a file
// renamed into place), made or deleted moves.
// ponytail: folders' times, not each ref file's: a filesystem that keeps
// whole seconds (HFS+) could miss two writes in one second; stat every
// ref file if one does.
func refsStamp(common string) string {
	var b strings.Builder
	stat := func(p string) {
		if st, err := os.Stat(p); err == nil {
			fmt.Fprintf(&b, "%s %d %d\n", p, st.Size(), st.ModTime().UnixNano())
		}
	}
	stat(filepath.Join(common, "packed-refs"))
	stat(filepath.Join(common, "reftable"))
	for _, d := range []string{"heads", "remotes"} {
		filepath.WalkDir(filepath.Join(common, "refs", d), func(p string, e fs.DirEntry, err error) error {
			if err == nil && e.IsDir() {
				stat(p)
			}
			return nil
		})
	}
	return b.String()
}

// EvidenceIn is Evidence, reading the branches and their histories
// through anc: one Ancestry for many issues reads their base's history
// once, and with a repository that keeps its reads (code.Kept), the
// branches once.
func (b *Board) EvidenceIn(ctx context.Context, anc *branches.Ancestry, th issues.Thread, me string, pulls cycle.Pulls, render func(string) string) (cycle.Input, error) {
	cfg := b.Config
	th.Inherited = cfg.Schema.RolesFor(th.Labels)
	start, err := branches.Start(ctx, anc.Repo(), cfg.Branches)
	if err != nil {
		return cycle.Input{}, err
	}
	linked, err := branches.LinkedIn(ctx, anc, th.Issue, start)
	if err != nil {
		return cycle.Input{}, err
	}
	// what the person git-board writes as wrote is the viewer's, with or
	// without a login (--me names the viewer)
	v := issues.InboxMe{ID: string(b.Issues.Me), Login: me}
	src := cycle.Sources{
		Stages: b.stages(),
		Roles:  cfg.Schema.Roles,
		Teams:  cfg.Schema.Teams,
		Signed: b.signedOnly(ctx),
		Kind:   branches.Kind(cfg.Branches, th.AllLabels()),
		Me:     v,
		Base:   start,
		Repo:   repo{ctx, anc.Repo()}, // its reads kept with the branches'
		Pulls:  pulls,
		Render: render,
	}
	if src.Stages.Lists(cycle.Security) {
		if src.Here, err = b.hereEvents(ctx, th.ID); err != nil {
			return cycle.Input{}, err
		}
	}
	for _, br := range linked {
		src.Branches = append(src.Branches, cycle.Branch{Name: br.Name, Remote: br.Remote, Head: br.LastCommit.SHA, At: br.LastCommit.Date,
			Ahead: br.Ahead, Behind: br.Behind, Merged: br.Merged, InBase: br.InBase})
	}
	in, err := cycle.Gather(th, src)
	if err == nil && in.Risk == "structural" {
		in.Solo = b.solo(ctx)
	}
	return in, err
}

// stages are the cycle's, from the settings.
func (b *Board) stages() cycle.Stages {
	var options []string
	if b.Config.Schema != nil {
		options = b.Config.Schema.Fields["status"].Options
	}
	return b.Config.Cycle.Stages(options)
}

// solo says the board has one person (its people, git-bug's identities,
// the forges' authors pulled among them): a structural plan is then
// approved in the panel. The forge's collaborators are not asked.
func (b *Board) solo(ctx context.Context) bool {
	ws, err := b.People.List(ctx)
	return err == nil && len(ws) == 1
}

// Code is the repository's code, beside its board.
func (b *Board) Code() code.Repo {
	if b.readOnly {
		return code.Repo{Dir: b.Dir, Scratch: b.Kernel.Store().Folder(), Limit: b.limit}
	}
	return code.Repo{Dir: b.Dir}
}

// repo is the code as the cycle reads it (cycle.Repo).
type repo struct {
	ctx context.Context
	r   code.Repo
}

func (g repo) ChangedFiles(base, ref string) ([]string, error) {
	files, err := g.r.ChangedFiles(g.ctx, base, ref)
	// a branch that shares no commit with the base, as in a shallow clone:
	// a list to read shows the issue without its files. Where a person acts
	// on the answer, it stays an error.
	if ee := (*exec.ExitError)(nil); g.ctx.Err() == nil && errors.As(err, &ee) {
		if apart, _ := g.ctx.Value(apartKey{}).(bool); apart || g.r.Scratch != "" {
			return nil, nil
		}
		return nil, errBranch{fmt.Errorf("the changes of the branch %s can't be read from %s: %w", ref, base, err), ref}
	}
	return files, err
}

// errBranch is a branch whose changes do not read: which one, and why.
type errBranch struct {
	error
	branch string
}

func (e errBranch) Unwrap() error { return e.error }

// apartKey marks a ctx whose reads take such a branch as one without
// files: a row that says the branch does not read.
type apartKey struct{}

func (g repo) FirstCommitAdding(base, ref, path string) string {
	return g.r.FirstCommitAdding(g.ctx, base, ref, path)
}
func (g repo) GrepFiles(ref, dir, pattern string) ([]string, error) {
	return g.r.GrepFiles(g.ctx, ref, dir, pattern)
}
func (g repo) ReadFile(ref, path string) ([]byte, error) { return g.r.ReadFile(g.ctx, ref, path) }
func (g repo) Author(sha string) (string, error) {
	c, err := g.r.ReadCommit(g.ctx, sha)
	return c.Author, err
}

func (g repo) Agent(sha string) *cycle.Agent {
	return cycle.ParseAgent(g.r.AgentTrailer(g.ctx, sha))
}

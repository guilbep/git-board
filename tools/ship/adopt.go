package ship

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/guilbep/git-board/domain/releases"
)

// ErrBadProposal means a proposal given to Adopt names no deploy target, or
// no commit of the app repo.
var ErrBadProposal = errors.New("adopt")

// Proposal is the commit an overlay is thought to run, for Adopt.
type Proposal struct {
	Env    string `json:"env"`
	Repo   string `json:"repo"`
	Path   string `json:"path"`
	Runs   string `json:"runs"`   // newTag, plus the first image's digest prefix when newTag isn't a release tag
	Commit string `json:"commit"` // "" when unknown
	From   string `json:"from"`   // "tag", "label", "branch" (a guess to check), ""
}

// Proposals proposes, for each deploy target's overlay of each environment
// not carrying git-board/commit yet, the commit it runs: the release tag
// its first image's newTag names, else that image's revision label, else
// the head of the branch newTag names when the overlay was written. A
// commit Dir doesn't have is left out (Commit "").
func (r *Runner) Proposals(ctx context.Context) ([]Proposal, error) {
	ctx = withRun(ctx)
	if err := r.fetch(ctx); err != nil {
		return nil, err
	}
	repos, err := r.configRepos(ctx)
	if err != nil {
		return nil, err
	}
	tags, err := ReleaseTags(ctx, r.Dir)
	if err != nil {
		return nil, err
	}
	var ps []Proposal
	for _, env := range r.Cfg.Environments {
		for _, d := range r.Cfg.Deploy {
			path := strings.ReplaceAll(d.Path, "{env}", env)
			o, err := repos[d.Repo].Read(ctx, path)
			if err != nil {
				return nil, fmt.Errorf("%s on %s: %w", env, d.Repo, err)
			}
			if o.Deployed("").Commit != "" {
				continue
			}
			name, tag, digest := o.FirstImage()
			p := Proposal{Env: env, Repo: d.Repo, Path: path, Runs: tag}
			if _, isTag := releases.ParseTag(tag); !isTag && digest != "" {
				hex := strings.TrimPrefix(digest, "sha256:")
				p.Runs += " · sha256:" + hex[:min(6, len(hex))]
			}
			for _, t := range tags {
				if t.Name == tag {
					p.Commit, p.From = t.Commit, "tag"
				}
			}
			if p.Commit == "" && name != "" && tag != "" {
				ref := name + ":" + tag
				if digest != "" {
					ref = name + "@" + digest
				}
				switch _, rev, err := r.Tools.Revision(ctx, ref); {
				case errors.Is(err, ErrNoImage):
				case err != nil:
					return nil, fmt.Errorf("%s on %s: %s: %w", env, d.Repo, name, err)
				case rev != "":
					if full, err := Git(ctx, r.Dir, "rev-parse", "--verify", rev+"^{commit}"); err == nil {
						p.Commit, p.From = full, "label"
					}
				}
			}
			// an overlay that runs a branch (newTag dev): the branch's head
			// when the overlay was last written. A guess: a push between
			// the build and the write makes it one commit late.
			if p.Commit == "" && tag != "" {
				branch := "refs/remotes/" + r.Cfg.RemoteName() + "/" + tag
				if at, err := repos[d.Repo].Written(ctx, path); err == nil && at != "" {
					if c, err := Git(ctx, r.Dir, "rev-list", "-1", "--before="+at, branch, "--"); err == nil && c != "" {
						p.Commit, p.From = c, "branch"
					}
				}
			}
			ps = append(ps, p)
		}
	}
	return ps, nil
}

// Adopt marks each proposal's overlay as running its Commit, writing only
// git-board/commit and git-board/version (the overlay's first image's
// newTag). Every Commit is checked before anything is written; an overlay
// adopted meanwhile is left alone.
func (r *Runner) Adopt(ctx context.Context, ps []Proposal) error {
	ctx = withRun(ctx)
	if err := r.online("adopt"); err != nil {
		return err
	}
	fulls := make([]string, len(ps))
	for i, p := range ps {
		if !slices.ContainsFunc(r.Cfg.Deploy, func(d releases.Target) bool {
			return d.Repo == p.Repo && strings.ReplaceAll(d.Path, "{env}", p.Env) == p.Path
		}) || !slices.Contains(r.Cfg.Environments, p.Env) {
			return fmt.Errorf("%s on %s: %w: %s is not a deploy target", p.Env, p.Repo, ErrBadProposal, p.Path)
		}
		full, err := Git(ctx, r.Dir, "rev-parse", "--verify", p.Commit+"^{commit}")
		if err != nil || p.Commit == "" {
			return fmt.Errorf("%s on %s: %w: no commit %q in the app repo", p.Env, p.Repo, ErrBadProposal, p.Commit)
		}
		fulls[i] = full
	}
	repos, err := r.configRepos(ctx)
	if err != nil {
		return err
	}
	for i, p := range ps {
		c := repos[p.Repo]
		msg := fmt.Sprintf("chore(manifest): adopt %s (%s) [by %s via git-board]", appOf(p.Path, p.Env), p.Env, r.Who)
		err := r.do(p.Env+" on "+p.Repo, func() (string, error) {
			commit, err := c.Update(ctx, p.Path, msg, func(o *releases.Overlay) (bool, error) {
				if o.Deployed("").Commit != "" {
					return false, nil
				}
				_, tag, _ := o.FirstImage()
				return o.Set(releases.Deployed{Commit: fulls[i], Version: tag}, "", nil)
			})
			switch {
			case err != nil:
				return "", fmt.Errorf("%s on %s: %w", p.Env, p.Repo, err)
			case commit == "":
				return "unchanged", nil
			}
			return "pushed " + commit[:7], nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

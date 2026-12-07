package ship

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/guilbep/git-board/domain/releases"
)

// TargetState is what one deploy target's overlay says runs in an
// environment.
type TargetState struct {
	Name     string            `json:"name"` // its config repo's, e.g. enack8s; with the registry's host when two targets share one
	Repo     string            `json:"repo"`
	Path     string            `json:"path"` // the overlay's directory, {env} filled in
	Deployed releases.Deployed `json:"deployed"`
	Since    *Change           `json:"since"` // the overlay's newest commit, nil when unknown
}

// EnvState is what runs in an environment, across its targets.
type EnvState struct {
	Name    string        `json:"name"`
	Role    string        `json:"role"` // follow, candidate, last, or "" (before follow)
	Targets []TargetState `json:"targets"`
	Commit  string        `json:"commit"`  // the targets' when they agree
	Version string        `json:"version"` // the targets' when they agree
	Split   bool          `json:"split"`   // targets run different commits, an unadopted one's being ""
	Adopted bool          `json:"adopted"` // every target has git-board/commit
	Behind  []string      `json:"behind"`  // follow only: subjects of the trunk's merges it doesn't run
}

// ReleaseRow is a release tag, its commit's record and where that commit
// runs.
type ReleaseRow struct {
	Tag            releases.Tag     `json:"tag"`
	Names          []string         `json:"names"`          // every release tag on its commit, newest first
	Record         *releases.Record `json:"record"`         // nil until Reconcile makes it
	RunsIn         []string         `json:"runsIn"`         // environments that run it: its commit, and of the commit's tags this one
	BeforeGitBoard bool             `json:"beforeGitBoard"` // its tag wasn't cut by git-board: its subject lacks gitBoardMark
	Missing        []string         `json:"missing"`        // what its project expects and its record lacks (ADR 0024)
}

// gitBoardMark ends the subject of a tag a cut pushes: v1.4.20 (git-board).
const gitBoardMark = releases.Mark

// Status is what runs where, and the releases.
type Status struct {
	Envs     []EnvState   `json:"envs"`
	Releases []ReleaseRow `json:"releases"` // one per release tag, newest first
	Head     string       `json:"head"`     // the trunk's head on the authority remote
	// TagBuilds are the CI files on the trunk that build on a tag: CI
	// builds there too, and a cut says so (ADR 0024).
	TagBuilds []string `json:"tagBuilds"`
}

// Status reads what runs where from the overlays. Unless Offline it first
// fetches the authority remote (branches, tags, release records) and each
// config repo, once. It writes nothing.
func (r *Runner) Status(ctx context.Context) (Status, error) {
	ctx = withRun(ctx)
	if err := r.fetch(ctx); err != nil {
		return Status{}, err
	}
	st, _, err := r.status(ctx)
	return st, err
}

// status is Status without the fetch of the app remote, and the config
// repos it read, fetched unless Offline.
func (r *Runner) status(ctx context.Context) (Status, map[string]*ConfigRepo, error) {
	head, err := Git(ctx, r.Dir, "rev-parse", r.trunk())
	if err != nil {
		return Status{}, nil, err
	}
	st := Status{Head: head}
	if st.TagBuilds, err = TagBuilds(ctx, r.Dir, head); err != nil {
		return Status{}, nil, err
	}
	repos, err := r.configRepos(ctx)
	if err != nil {
		return Status{}, nil, err
	}
	for _, env := range r.Cfg.Environments {
		e, err := r.envState(ctx, env, repos)
		if err != nil {
			return Status{}, nil, err
		}
		st.Envs = append(st.Envs, e)
	}
	if st.Releases, err = rows(ctx, r.Dir, r.B, st.Envs); err != nil {
		return st, repos, err
	}
	// a tag from before git-board with no record yet says so already. A
	// tag git-board cut with no record is a cut that stopped halfway: it
	// lacks everything, and Finish is offered
	for i := range st.Releases {
		if st.Releases[i].Record != nil || !st.Releases[i].BeforeGitBoard {
			st.Releases[i].Missing = r.Cfg.Missing(st.Releases[i].Record)
		}
	}
	return st, repos, nil
}

// List is the releases of the repository at dir with no [release] table
// (ADR 0024, level 1): each release tag and its commit's record, run
// nowhere. It fetches nothing and writes nothing.
func List(ctx context.Context, dir string, b Book) ([]ReleaseRow, error) {
	return rows(ctx, dir, b, nil)
}

// rows is a row per release tag of dir, newest first, with its commit's
// record and the environments of envs that run it.
func rows(ctx context.Context, dir string, b Book, envs []EnvState) ([]ReleaseRow, error) {
	tags, err := ReleaseTags(ctx, dir)
	if err != nil {
		return nil, err
	}
	recs, err := b.Records(ctx)
	if err != nil {
		return nil, err
	}
	records := map[string]*releases.Record{}
	for i := range recs {
		records[recs[i].Commit] = &recs[i]
	}
	var out []ReleaseRow
	for _, t := range tags {
		row := ReleaseRow{Tag: t, Record: records[t.Commit], BeforeGitBoard: !strings.HasSuffix(t.Message, gitBoardMark)}
		for _, at := range releases.TagsAt(tags, t.Commit) {
			row.Names = append(row.Names, at.Name)
		}
		// two tags on one commit: an environment runs the one its overlay
		// names; a version that is no tag there (a dev build) counts for
		// the commit's newest tag
		for _, e := range envs {
			if e.Commit == t.Commit && (e.Version == t.Name || !slices.Contains(row.Names, e.Version) && row.Names[0] == t.Name) {
				row.RunsIn = append(row.RunsIn, e.Name)
			}
		}
		out = append(out, row)
	}
	return out, nil
}

// configRepos opens each deploy target's config repo once, keyed by its URL,
// and fetches it unless Offline: once per command's run (withRun).
func (r *Runner) configRepos(ctx context.Context) (map[string]*ConfigRepo, error) {
	rn := runOf(ctx)
	if rn != nil {
		rn.mu.Lock()
		defer rn.mu.Unlock()
	}
	repos := map[string]*ConfigRepo{}
	for _, t := range r.Cfg.Deploy {
		if repos[t.Repo] != nil {
			continue
		}
		if rn != nil && rn.repos[t.Repo] != nil {
			repos[t.Repo] = rn.repos[t.Repo]
			continue
		}
		c, err := OpenConfigRepo(ctx, r.CacheDir, t.Repo)
		if err != nil {
			return nil, err
		}
		if !r.Offline {
			if err := c.Fetch(ctx); err != nil {
				return nil, err
			}
		}
		repos[t.Repo] = c
		if rn != nil {
			rn.repos[t.Repo] = c
		}
	}
	return repos, nil
}

func (r *Runner) envState(ctx context.Context, env string, repos map[string]*ConfigRepo) (EnvState, error) {
	e := EnvState{Name: env, Adopted: len(r.Cfg.Deploy) > 0}
	switch {
	case env == r.Cfg.Followed():
		e.Role = "follow"
	case env == r.Cfg.Last():
		e.Role = "last"
	case slices.Contains(r.Cfg.Candidates(), env):
		e.Role = "candidate"
	}
	chart := ""
	if r.Cfg.Chart != nil {
		chart = r.Cfg.Chart.Registry
	}
	versionsAgree := true
	for _, t := range r.Cfg.Deploy {
		c, path := repos[t.Repo], strings.ReplaceAll(t.Path, "{env}", env)
		o, err := c.Read(ctx, path)
		if err != nil {
			return e, fmt.Errorf("%s in %s: %w", env, t.Repo, err)
		}
		ts := TargetState{Repo: t.Repo, Path: path, Deployed: o.Deployed(chart)}
		h, err := c.History(ctx, path, 1)
		if err != nil {
			return e, fmt.Errorf("%s in %s: %w", env, t.Repo, err)
		}
		if len(h) > 0 {
			ts.Since = &h[0]
		}
		if len(e.Targets) > 0 {
			e.Split = e.Split || ts.Deployed.Commit != e.Targets[0].Deployed.Commit
			versionsAgree = versionsAgree && ts.Deployed.Version == e.Targets[0].Deployed.Version
		}
		e.Adopted = e.Adopted && ts.Deployed.Commit != ""
		e.Targets = append(e.Targets, ts)
	}
	if len(e.Targets) == 0 {
		return e, nil
	}
	for i := range e.Targets {
		e.Targets[i].Name = targetName(e.Targets[i].Repo)
	}
	names := make([]TargetState, len(e.Targets)) // the plain names, before any is suffixed
	for i, t := range e.Targets {
		names[i].Name = t.Name
	}
	for i := range e.Targets {
		if n := e.Targets[i].Name; shared(names, i, n) {
			host, _, _ := strings.Cut(r.Cfg.Deploy[i].Registry, "/")
			e.Targets[i].Name = n + " (" + host + ")"
		}
	}
	if !e.Split {
		e.Commit = e.Targets[0].Deployed.Commit
	}
	if versionsAgree {
		e.Version = e.Targets[0].Deployed.Version
	}
	if e.Role == "follow" && e.Commit != "" {
		ms, err := Merges(ctx, r.Dir, e.Commit, r.trunk())
		if err != nil {
			return e, err
		}
		for _, m := range ms {
			e.Behind = append(e.Behind, m.Subject)
		}
	}
	return e, nil
}

// targetName is a config repo's base name without .git and -app-config:
// enack8s for git@host:org/enack8s-app-config.git.
func targetName(repo string) string {
	n := strings.TrimSuffix(strings.TrimRight(repo, "/"), ".git")
	n = n[strings.LastIndexAny(n, "/:")+1:]
	return strings.TrimSuffix(n, "-app-config")
}

// shared reports whether a target other than i is called name.
func shared(ts []TargetState, i int, name string) bool {
	for j, o := range ts {
		if j != i && o.Name == name {
			return true
		}
	}
	return false
}

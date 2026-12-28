package ship

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/guilbep/git-board/domain/releases"
)

// ErrTaken means the tag a cut would push exists already: another clone
// cut it first.
var ErrTaken = errors.New("tag taken")

// ErrNoTag means no release tag has the name asked for.
var ErrNoTag = errors.New("no release tag")

// Cut is what to cut.
type Cut struct {
	Version releases.Version // final form; zero: the draft's proposal
	// Final cuts the final rather than the next candidate; Hotfix may leave
	// the line the last environment runs; Deploy deploys once cut.
	Final, Hotfix, Deploy bool
	Commit                string // any name of it; "": the draft's From
	Notes                 string // "": the draft's
}

// Cut tags c.Commit with c.Version's next candidate, or its final, and
// makes the release: the tag pushed first, then the images ensured and
// tagged with it, the chart at it and the record with its notes; then,
// with c.Deploy, it deploys to the first candidate environment, or the
// last for a final, unless that one follows the trunk: it runs the commit
// already. A commit with a record keeps it, and its notes but for
// c.Notes; its chart at the tag is left to the deploy, which packages it.
//
// Before writing anything it refuses: offline; a commit
// that doesn't contain what the last environment runs, and a final when no
// candidate on the commit ran in the environment before last (both unless
// c.Hotfix); a yanked commit; with c.Deploy, an environment that isn't
// adopted (ErrNotAdopted) or wouldn't move forward (ErrOlder; a hotfix may
// leave the line of an environment but the last). A tag another clone has
// is ErrTaken, and nothing else is done. Once the tag is pushed it is
// returned, even with a later error: a Deploy finishes the images, the
// chart and the environment, and a Reconcile past its grace the record.
//
// Offline it runs the checks the local state allows and keeps the tag
// pending (see Pending), one at a time; it can't deploy, cut a hotfix or
// take notes, drafted once it is pushed. The next online Reconcile pushes
// and finishes it, and an online Cut that does stops there: it was that
// cut.
func (r *Runner) Cut(ctx context.Context, c Cut) (releases.Tag, error) {
	ctx = withRun(ctx)
	if r.Offline {
		if err := r.offlineCut(ctx, c); err != nil {
			return releases.Tag{}, err
		}
		return r.cut(ctx, c, false)
	}
	pushed, pendErr, err := r.reconcile(ctx)
	switch {
	case len(pushed) > 0:
		return pushed[0], cmp.Or(pendErr, err)
	case pendErr != nil:
		return releases.Tag{}, pendErr
	case err != nil:
		return releases.Tag{}, err
	}
	return r.cut(ctx, c, false)
}

// offlineCut refuses what a cut can't do offline, and a second cut made
// offline before the first is pushed.
func (r *Runner) offlineCut(ctx context.Context, c Cut) error {
	switch {
	case c.Deploy && !r.Cfg.FollowsLast():
		return errors.New("offline, a cut deploys nowhere: --no-deploy")
	case c.Hotfix: // ponytail: the pending ref doesn't say hotfix, so the online check would refuse it
		return errors.New("offline: cut a hotfix online")
	case c.Notes != "":
		return errors.New("offline: notes are drafted once the cut is pushed; edit them on the release's page after")
	}
	pending, err := Pending(ctx, r.Dir)
	if err != nil || len(pending) == 0 {
		return err
	}
	return fmt.Errorf("offline: %s, cut offline, isn't pushed yet: one at a time", pending[0].Name)
}

// Promote cuts the final of candidate rcTag on its commit and deploys it to
// the last environment. It ships what ran: an image no registry has for
// the commit is refused before the tag, never built. An app whose last
// environment follows the trunk has nothing to promote.
func (r *Runner) Promote(ctx context.Context, rcTag string) (releases.Tag, error) {
	ctx = withRun(ctx)
	if r.Cfg.FollowsLast() {
		return releases.Tag{}, fmt.Errorf("%s follows %s and is the last environment: nothing to promote; release cut tags what it runs", r.Cfg.Last(), r.base())
	}
	if err := r.online("a promote"); err != nil {
		return releases.Tag{}, err
	}
	if err := r.Reconcile(ctx); err != nil {
		return releases.Tag{}, err
	}
	rc, err := r.tagNamed(ctx, rcTag)
	if err != nil {
		return releases.Tag{}, err
	}
	if rc.Version.RC == 0 {
		return releases.Tag{}, fmt.Errorf("%s isn't a candidate", rcTag)
	}
	if rc.Version.Pre != "" {
		return releases.Tag{}, fmt.Errorf("%s is a %s pre-release, not an rc: only an rc candidate is promoted", rcTag, rc.Version.Pre)
	}
	return r.cut(ctx, Cut{Final: true, Commit: rc.Commit, Version: rc.Version.Final(), Deploy: true}, true)
}

// Rollback makes env run release tag again, back from what it runs, and
// comments on the record of what it ran: "Rolled back from <env> to <tag>:
// <reason>". It ships what ran: an image no registry has for the tag's
// commit is refused, never built. Offline it refuses.
func (r *Runner) Rollback(ctx context.Context, env, tag, reason string) error {
	ctx = withRun(ctx)
	if err := r.online("a rollback"); err != nil {
		return err
	}
	if err := r.Reconcile(ctx); err != nil {
		return err
	}
	t, err := r.tagNamed(ctx, tag)
	if err != nil {
		return err
	}
	repos, err := r.configRepos(ctx)
	if err != nil {
		return err
	}
	e, err := r.envState(ctx, env, repos)
	if err != nil {
		return err
	}
	where, err := r.where(env, deployedOf(e)...)
	if err != nil {
		return err
	}
	rec, _, err := r.B.For(ctx, t.Commit)
	if err != nil {
		return err
	}
	if err := r.built(ctx, t.Commit, rec.Artifacts, where, "rollback"); err != nil {
		return err
	}
	if err := r.deploy(ctx, env, Target{Commit: t.Commit, Version: t.Name, Rollback: true}); err != nil {
		return err
	}
	seen := map[string]bool{t.Commit: true}
	for _, tg := range e.Targets {
		c := tg.Deployed.Commit
		if c == "" || seen[c] {
			continue
		}
		seen[c] = true
		rec, ok, err := r.B.For(ctx, c)
		if err != nil {
			return err
		}
		if !ok { // ponytail: no record (a dev build, a tag without images), no comment; the overlay's history has the rollback
			continue
		}
		if err := r.B.Comment(ctx, rec.ID, fmt.Sprintf("Rolled back from %s to %s: %s", env, tag, reason)); err != nil {
			return err
		}
	}
	return r.B.Push(ctx, r.Cfg.RemoteName())
}

// online refuses what writes to the remotes while Offline.
func (r *Runner) online(what string) error {
	if r.Offline {
		return fmt.Errorf("offline: %s writes to the remotes", what)
	}
	return nil
}

func (r *Runner) tagNamed(ctx context.Context, name string) (releases.Tag, error) {
	tags, err := ReleaseTags(ctx, r.Dir)
	if err != nil {
		return releases.Tag{}, err
	}
	if i := slices.IndexFunc(tags, func(t releases.Tag) bool { return t.Name == name }); i >= 0 {
		return tags[i], nil
	}
	return releases.Tag{}, fmt.Errorf("%w %s", ErrNoTag, name)
}

// Finish makes sure of the release of the tag named name, which exists:
// it is `release cut <tag>` (ADR 0024). Each step reads the result it must
// produce before it acts, as a cut's finish does: an image of the commit
// at its registry is reused, an archive the forge's release has already
// is kept, and its record is made when missing. It makes no tag and moves
// no environment. The record says what it made sure of, as published
// lines; its notes stay, and are drafted only for a record it makes.
// Offline it refuses.
func (r *Runner) Finish(ctx context.Context, name string) (releases.Tag, error) {
	ctx = withRun(ctx)
	if err := r.online("a cut of an existing tag"); err != nil {
		return releases.Tag{}, err
	}
	if err := r.Reconcile(ctx); err != nil {
		return releases.Tag{}, err
	}
	t, err := r.tagNamed(ctx, name)
	if err != nil {
		return releases.Tag{}, err
	}
	st, _, err := r.status(ctx)
	if err != nil {
		return t, err
	}
	if r.Writer != nil {
		if err := r.Writer(); err != nil {
			return t, err
		}
	}
	rec, _, err := r.B.For(ctx, t.Commit)
	if err != nil {
		return t, err
	}
	if rec.Yanked != "" {
		return t, refused{fmt.Errorf("%s is yanked: %s", t.Name, rec.Yanked)}
	}
	where, err := r.where("any environment", deployedOf(st.Envs...)...)
	if err != nil {
		return t, err
	}
	var d Draft
	if prev := releases.Previous(tagsOf(st), t); prev != "" {
		if p, err := r.tagNamed(ctx, prev); err == nil {
			d.Previous = &p
		}
	}
	return t, r.finish(ctx, t, d, where, "")
}

// cut is Cut after Reconcile; a promote never builds. Offline, it keeps
// the tag pending.
func (r *Runner) cut(ctx context.Context, c Cut, promote bool) (releases.Tag, error) {
	st, repos, err := r.status(ctx)
	if err != nil {
		return releases.Tag{}, err
	}
	d, err := r.from(ctx, st)
	if err != nil {
		return releases.Tag{}, err
	}
	if c.Commit != "" {
		full, err := Git(ctx, r.Dir, "rev-parse", "--verify", c.Commit+"^{commit}")
		if err != nil {
			return releases.Tag{}, err
		}
		d = Draft{From: full}
	}
	final := r.Cfg.CutsFinal(c.Final)
	if d, err = r.draft(ctx, st, d, final); err != nil {
		return releases.Tag{}, err
	}
	commit := d.From
	v := releases.NextTag(cmp.Or(c.Version, d.Proposed).Final(), final, tagsOf(st))
	t := releases.Tag{Name: v.Tag(), Commit: commit, Message: v.Tag() + gitBoardMark, Version: v}
	if r.OnTag != nil {
		r.OnTag(t.Name)
	}
	where, err := r.check(ctx, st, repos, c, t, promote)
	if err != nil {
		return releases.Tag{}, err
	}
	if r.Offline {
		err := r.do("tag", func() (string, error) {
			_, err := Git(ctx, r.Dir, "update-ref", pendingRefs+t.Name, commit, "")
			return "kept " + t.Name + ": the next online cut, promote, rollback or deploy pushes it", err
		})
		if err != nil {
			return releases.Tag{}, err
		}
		return t, nil
	}
	if r.Writer != nil {
		if err := r.Writer(); err != nil {
			return releases.Tag{}, err
		}
	}
	if err := r.push(ctx, t, ""); err != nil {
		return releases.Tag{}, err
	}
	if err := r.finish(ctx, t, d, where, c.Notes); err != nil {
		return t, err
	}
	if c.Deploy && !r.Cfg.FollowsLast() {
		return t, r.deploy(ctx, r.Cfg.DeployTo(final), Target{Commit: commit, Version: t.Name, Hotfix: c.Hotfix})
	}
	return t, nil
}

// check is why a cut can't make t, before anything is written: its name
// taken (ErrTaken), refuse's reasons, a yanked commit, an image a promote
// would have to build, and with c.Deploy an environment that wouldn't
// take it (see takes). It returns where the images go.
func (r *Runner) check(ctx context.Context, st Status, repos map[string]*ConfigRepo, c Cut, t releases.Tag, promote bool) (map[string][]string, error) {
	tags := tagsOf(st)
	if slices.ContainsFunc(tags, func(o releases.Tag) bool { return o.Name == t.Name }) {
		return nil, fmt.Errorf("%s: %w", t.Name, ErrTaken)
	}
	if err := r.refuse(ctx, st, repos, c, t, tags); err != nil {
		return nil, err
	}
	rec, _, err := r.B.For(ctx, t.Commit)
	if err != nil {
		return nil, err
	}
	if rec.Yanked != "" {
		return nil, refused{fmt.Errorf("%.7s is yanked: %s", t.Commit, rec.Yanked)}
	}
	where, err := r.where("any environment", deployedOf(st.Envs...)...)
	if err != nil {
		return nil, err
	}
	if promote {
		if err := r.built(ctx, t.Commit, rec.Artifacts, where, "promote"); err != nil {
			return nil, err
		}
	}
	if c.Deploy && !r.Cfg.FollowsLast() {
		if err := r.takes(ctx, envNamed(st, r.Cfg.DeployTo(t.Version.RC == 0)), t.Commit, c.Hotfix); err != nil {
			return nil, err
		}
	}
	return where, nil
}

// push pushes t's tag to the authority remote, saying so with how: ErrTaken
// when another clone has the name.
func (r *Runner) push(ctx context.Context, t releases.Tag, how string) error {
	return r.do("tag", func() (string, error) {
		// asked first: no tag is made, or signed, for a remote that refuses it
		if err := CanPush(ctx, r.Dir, r.Cfg.RemoteName()); err != nil {
			return "", fmt.Errorf("%s doesn't take a push from here, so %s is not made: %w", r.Cfg.RemoteName(), t.Name, err)
		}
		taken, err := PushTag(ctx, r.Dir, r.Cfg.RemoteName(), t)
		if taken {
			return "", fmt.Errorf("%s: %w", t.Name, ErrTaken)
		}
		return "pushed " + t.Name + how, err
	})
}

// finish makes the release of t once its tag is pushed: the images
// ensured and tagged t, the chart at t, and the record, made with d's
// previous final and notes, or kept; notes, unless "", are the record's.
func (r *Runner) finish(ctx context.Context, t releases.Tag, d Draft, where map[string][]string, notes string) error {
	rec, recorded, err := r.B.For(ctx, t.Commit)
	if err != nil {
		return err
	}
	arts, err := r.ensureImages(ctx, Target{Commit: t.Commit, Version: t.Name}, rec.Artifacts, where)
	if err != nil {
		return err
	}
	scans := r.scan(ctx, arts)
	var chart releases.ChartArtifact
	if r.Cfg.Chart != nil && !recorded { // R19: a recorded commit's chart is the deploy's to package
		digest, err := r.ensureChart(ctx, t.Commit, t.Name)
		if err != nil {
			return err
		}
		chart = releases.ChartArtifact{Version: t.Name, Digest: digest}
	}
	r.placed = nil
	assets, kept, err := r.binaries(ctx, t, cmp.Or(notes, d.Notes))
	if err != nil {
		return err
	}
	placed := r.placed
	// no binaries: the forge's release is still the cut's to publish, with
	// its notes and no file, so the release is there without a sync. A
	// forge that refuses (no token) doesn't undo a cut that is made: the
	// step says why, and a sync publishes it later.
	if len(r.Cfg.Binaries) == 0 && r.Forge != "" {
		_ = r.do("publish", func() (string, error) {
			if _, err := r.Tools.Publish(ctx, t.Name, cmp.Or(notes, d.Notes, rec.Notes), nil); err != nil {
				return fmt.Sprintf("not published on %s: %v. A sync publishes it.", r.Forge, err), nil
			}
			return t.Name + " on " + r.Forge, nil
		})
	}
	return r.do("record", func() (string, error) {
		detail := "kept " + rec.ID[:min(7, len(rec.ID))]
		if !recorded {
			prev := ""
			if d.Previous != nil {
				prev = d.Previous.Name
			}
			created, err := r.B.Create(ctx, releases.Record{Commit: t.Commit, Previous: prev, Artifacts: arts, Chart: chart, Assets: assets})
			if err != nil {
				return "", err
			}
			rec, detail, notes = created, "created "+created.ID[:7], cmp.Or(notes, d.Notes)
		}
		if notes != "" && notes != rec.Notes {
			if err := r.B.SetNotes(ctx, rec.ID, notes); err != nil {
				return "", err
			}
			detail += ", notes set"
		}
		// what this cut made sure of, as published lines: the create's
		// read as theirs already, so a new record writes none of these
		lines, signing := r.sign(ctx, t.Commit, append(published(arts, chart, assets, kept), placed...))
		for _, p := range lines {
			if err := r.B.Publish(ctx, rec.ID, p); err != nil {
				return "", err
			}
		}
		detail += signing
		for _, sc := range scans {
			if err := r.B.Scanned(ctx, rec.ID, sc); err != nil {
				return "", err
			}
		}
		if t.Cut() && !slices.ContainsFunc(rec.Named, func(n releases.Named) bool { return n.Tag == t.Name && n.Source == releases.SourceCut }) {
			if err := r.B.Name(ctx, rec.ID, releases.Named{Tag: t.Name, Source: releases.SourceCut}); err != nil {
				return "", err
			}
			detail += ", named " + t.Name
		}
		return detail + ", pushed", r.B.Push(ctx, r.Cfg.RemoteName())
	})
}

// scan scans each image of the release by digest, built by this cut or
// reused, and returns what it found, for the record: the scan step. It
// holds no release: a build already refused an image with a finding to
// fix on its day, a finding known since is recorded and shown, and an
// image the scanner can't read is said so in the step, and has no counts.
func (r *Runner) scan(ctx context.Context, arts []releases.Artifact) []releases.Scan {
	var scans []releases.Scan
	if len(arts) == 0 {
		return nil
	}
	_ = r.do("scan", func() (string, error) {
		var said []string
		seen := map[string]bool{}
		for _, a := range arts {
			if seen[a.Image+"@"+a.Digest] {
				continue // one digest at two registries is scanned once
			}
			seen[a.Image+"@"+a.Digest] = true
			counts, err := r.Tools.Findings(ctx, a.Registry+"/"+a.Image+"@"+a.Digest)
			if err != nil {
				said = append(said, fmt.Sprintf("%s not scanned: %v", a.Image, err))
				continue
			}
			scans = append(scans, releases.Scan{Image: a.Image, Digest: a.Digest, Tool: "trivy", Counts: counts})
			said = append(said, fmt.Sprintf("%s %d critical, %d high", a.Image, counts["CRITICAL"], counts["HIGH"]))
		}
		return strings.Join(said, "; "), nil
	})
	return scans
}

// sign signs each line that has a digest, before any is written, and
// says what it did, for the record step. A release is never held for a
// signature: with no key, or at the first that fails (a key that waits
// for a passphrase or a touch no one gives), the lines left are written
// unsigned, and the next `release cut <tag>` signs them.
func (r *Runner) sign(ctx context.Context, commit string, lines []releases.Published) ([]releases.Published, string) {
	if r.Sign == nil {
		return lines, ""
	}
	n := 0
	for i, p := range lines {
		payload, err := p.Payload(commit, p.Built)
		if err != nil {
			continue // no digest: nothing to vouch for
		}
		sig, err := r.Sign(ctx, payload)
		if err != nil {
			return lines, fmt.Sprintf(", %d signed, the rest not signed: %v", n, err)
		}
		lines[i].Sigs, n = []releases.Signature{{Sig: sig, Built: p.Built}}, n+1
	}
	return lines, fmt.Sprintf(", %d signed", n)
}

// refuse is why t can't be cut, unless c.Hotfix: its commit doesn't
// contain what the last environment runs, or it is a final and no
// candidate on its commit ran in the environment before last, by the
// history of its overlays in repos.
func (r *Runner) refuse(ctx context.Context, st Status, repos map[string]*ConfigRepo, c Cut, t releases.Tag, tags []releases.Tag) error {
	if c.Hotfix {
		return nil
	}
	why, err := r.contains(ctx, envNamed(st, r.Cfg.Last()), t.Commit)
	if err != nil || why != "" {
		if err != nil {
			return err
		}
		return refused{errors.New(why)}
	}
	cands := r.Cfg.Candidates()
	if t.Version.RC > 0 || len(cands) == 0 {
		return nil
	}
	env := cands[len(cands)-1]
	var names []string
	for _, at := range releases.TagsAt(tags, t.Commit) {
		if at.Version.RC > 0 && at.Version.Pre == "" { // an rc ran, not another label
			names = append(names, at.Name)
		}
	}
	for _, d := range r.Cfg.Deploy {
		if len(names) == 0 {
			break
		}
		// ponytail: the overlay's last 1000 changes; a candidate that ran before them is cut again
		h, err := repos[d.Repo].History(ctx, strings.ReplaceAll(d.Path, "{env}", env), 1000)
		if err != nil {
			return fmt.Errorf("%s on %s: %w", env, d.Repo, err)
		}
		if slices.ContainsFunc(h, func(ch Change) bool { return slices.Contains(names, ch.Version) }) {
			return nil
		}
	}
	return refused{fmt.Errorf("no candidate of %.7s ran in %s: cut one and deploy it there first", t.Commit, env)}
}

// refused is a reason check gives that t can't be cut, as against a
// failure to tell: a cut made offline that is refused is dropped, one that
// fails to be checked is kept.
type refused struct{ error }

func (e refused) Unwrap() error { return e.error }

// takes refuses, before anything is written, a deploy of commit to e that
// deploy would refuse: e not adopted, or not moving forward (what Draft
// checks); a hotfix may leave the line of an environment but the last.
func (r *Runner) takes(ctx context.Context, e EnvState, commit string, hotfix bool) error {
	if !e.Adopted {
		return fmt.Errorf("%s: %w", e.Name, ErrNotAdopted)
	}
	if hotfix && e.Name != r.Cfg.Last() {
		return nil
	}
	why, err := r.contains(ctx, e, commit)
	if err != nil || why == "" {
		return err
	}
	return fmt.Errorf("%s: %w", why, ErrOlder)
}

// built refuses an image of commit that none of the registries where lists
// for it has, by the record or as built from commit: verb ships what ran,
// it doesn't build. A registry lacking an image another has gets a copy.
func (r *Runner) built(ctx context.Context, commit string, recorded []releases.Artifact, where map[string][]string, verb string) error {
	for _, img := range r.Cfg.Images {
		found := false
		for _, reg := range where[img.Name] {
			d, err := r.existing(ctx, recorded, img.Name, reg, commit)
			if err != nil {
				return fmt.Errorf("%s: %w", img.Name, err)
			}
			if found = d != ""; found {
				break
			}
		}
		if !found {
			return fmt.Errorf("%s for %.7s is in no registry: %s ships what ran, it doesn't build", img.Name, commit, verb)
		}
	}
	return nil
}

// published are the published lines of what a cut made sure of: the
// images at their registries, the chart, the archives it built (built,
// by sha256), and the ones the forge's release had already, theirs: by
// the sha256 read from the forge, or none when it couldn't be read.
func published(arts []releases.Artifact, chart releases.ChartArtifact, assets, kept []releases.Asset) []releases.Published {
	var out []releases.Published
	for _, a := range arts {
		out = append(out, releases.Published{Type: "image", Name: a.Image, Digest: a.Digest, Place: a.Registry})
	}
	if chart.Digest != "" {
		out = append(out, releases.Published{Type: "chart", Name: "chart", Version: chart.Version, Digest: chart.Digest, Place: "chart"})
	}
	for _, a := range assets {
		out = append(out, releases.Published{Type: "archive", Name: a.Name, Digest: "sha256:" + a.SHA256, Place: "forge", Built: true})
	}
	for _, a := range kept {
		if a.Name == "checksums.txt" || slices.Contains(assets, a) { // the file built here: said above
			continue
		}
		p := releases.Published{Type: "archive", Name: a.Name, Place: "forge"}
		if a.SHA256 != "" {
			p.Digest = "sha256:" + a.SHA256
		}
		out = append(out, p)
	}
	return out
}

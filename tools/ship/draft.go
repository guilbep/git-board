package ship

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/domain/releases"
	"github.com/guilbep/git-board/tools/branches"
)

// DraftIssue is an issue a release carries: one that a merged branch or its
// commits name.
type DraftIssue struct {
	Number string `json:"number"` // as people say it: CO2-3075, #2518, else its id's first 7 characters
	Title  string `json:"title"`
	Kind   string `json:"kind"`  // issues.Branches.Kind
	Merge  string `json:"merge"` // the first merge commit that brought it
	// Open is said and no more: a merge can be a part of the work.
	Open     bool   `json:"open"`
	Breaking bool   `json:"breaking"` // it has the label
	ToDo     string `json:"toDo"`     // a breaking one's: what its commits say after BREAKING CHANGE:, "" for nothing
}

// Unlabelled is a change that a commit calls breaking, with no issue that has
// the label: the notes say it, and the version does not count it.
type Unlabelled struct {
	Number string `json:"number"` // its issue, "" when the merge names none
	Title  string `json:"title"`
	Text   string `json:"text"` // after BREAKING CHANGE:
	Merge  string `json:"merge"`
}

// Check is one thing a cut should hold.
type Check struct {
	OK     bool   `json:"ok"`
	Text   string `json:"text"`
	Detail string `json:"detail"` // why not, "" when OK
}

// Draft is what a cut would make, before it is made.
type Draft struct {
	From        string           `json:"from"`        // the followed env's commit, else the trunk head
	FromVersion string           `json:"fromVersion"` // what From runs as, else its dev version
	Undeployed  []string         `json:"undeployed"`  // trunk merges after From (follow only)
	Previous    *releases.Tag    `json:"previous"`    // newest final reachable from From
	Proposed    releases.Version `json:"proposed"`    // Bump of Previous, final form
	Tag         string           `json:"tag"`         // what Cut would push: NextRC(...) or the final
	Issues      []DraftIssue     `json:"issues"`
	Nameless    []Merge          `json:"nameless"` // the merges that name no issue of the board, hotfixes aside
	Unlabelled  []Unlabelled     `json:"unlabelled"`
	Reverted    []DraftIssue     `json:"reverted"` // named only by commits that a later one reverted: in no notes
	Direct      int              `json:"direct"`   // the commits made on the trunk without a merge: not read
	Notes       string           `json:"notes"`    // markdown, grouped by kind
	Checks      []Check          `json:"checks"`
}

// Draft drafts a cut of what the followed environment runs, else of the
// trunk's head: the next version from the issues merged since the previous
// final, the tag, the notes and the checks. final drafts the final rather
// than the next candidate; an app without candidate environments only cuts
// finals. It fetches unless Offline: tags and release records can come in. It
// tags nothing and pushes nothing.
func (r *Runner) Draft(ctx context.Context, final bool) (Draft, error) {
	ctx = withRun(ctx)
	st, err := r.Status(ctx)
	if err != nil {
		return Draft{}, err
	}
	d, err := r.from(ctx, st)
	if err != nil {
		return Draft{}, err
	}
	if d, err = r.draft(ctx, st, d, r.Cfg.CutsFinal(final)); err != nil {
		return Draft{}, err
	}
	d.Checks, err = r.checks(ctx, st, d.From, r.Cfg.CutsFinal(final))
	return d, err
}

// from is what a cut takes by default: what the followed environment
// runs, else the trunk's head at its dev version.
func (r *Runner) from(ctx context.Context, st Status) (Draft, error) {
	if e := envNamed(st, r.Cfg.Followed()); e.Commit != "" {
		return Draft{From: e.Commit, FromVersion: e.Version, Undeployed: e.Behind}, nil
	}
	v, err := r.devVersion(ctx, st.Head)
	return Draft{From: st.Head, FromVersion: v}, err
}

// draft fills in d, but its checks, for a cut of d.From (a full sha).
func (r *Runner) draft(ctx context.Context, st Status, d Draft, final bool) (Draft, error) {
	tags := tagsOf(st)
	for _, t := range tags { // newest first
		if t.Version.RC > 0 {
			continue
		}
		ok, err := IsAncestor(ctx, r.Dir, t.Commit, d.From)
		if err != nil {
			return d, err
		}
		if ok {
			d.Previous = &t
			break
		}
	}
	since, last := "", releases.Version{}
	if d.Previous != nil {
		since, last = d.Previous.Commit, d.Previous.Version
	}
	in, err := r.issues(ctx, since, d.From)
	if err != nil {
		return d, err
	}
	d.Issues, d.Nameless, d.Unlabelled, d.Reverted, d.Direct = in.issues, in.nameless, in.unlabelled, in.reverted, in.direct
	d.Notes = notes(in.issues, in.unlabelled, r.Branches.Kinds)
	d.Proposed = releases.Bump(last, in.kinds, in.breaking)
	d.Tag = releases.NextTag(d.Proposed, final, tags).Tag()
	return d, nil
}

// Issues are the issues release tag t carries: those merged since the
// newest final of a lower version that t's commit contains, so a final
// carries its candidates'. It reads the local tags; it doesn't fetch.
func (r *Runner) Issues(ctx context.Context, t releases.Tag) ([]DraftIssue, error) {
	ctx = withRun(ctx)
	tags, err := ReleaseTags(ctx, r.Dir)
	if err != nil {
		return nil, err
	}
	since := ""
	for _, p := range tags { // newest first
		if p.Version.RC != 0 || !p.Version.Less(t.Version.Final()) {
			continue
		}
		ok, err := IsAncestor(ctx, r.Dir, p.Commit, t.Commit)
		if err != nil {
			return nil, err
		}
		if ok {
			since = p.Commit
			break
		}
	}
	in, err := r.issues(ctx, since, t.Commit)
	return in.issues, err
}

// carried is what the merges of a release bring.
type carried struct {
	issues     []DraftIssue // oldest merge first
	kinds      []string     // theirs, as labels and as branches say them (bug, fix)
	breaking   bool         // one is labelled so
	nameless   []Merge      // the merges that name no issue of the board
	reverted   []DraftIssue // named only by what was reverted since
	unlabelled []Unlabelled
	direct     int // the commits on the trunk that no merge brought
}

// issues are the issues named by what was merged first-parent on to since
// from ("": all), hotfix/ branches aside: by the branch, by the merge's own
// message and by its commits (readMessage). One that several merges name is
// the first's; what was reverted names none.
func (r *Runner) issues(ctx context.Context, from, to string) (carried, error) {
	var out carried
	ms, err := Merges(ctx, r.Dir, from, to)
	if err != nil {
		return out, err
	}
	said, err := messages(ctx, r.Dir, from, to, ms)
	if out.direct = said.direct; err != nil || len(ms) == 0 {
		return out, err
	}
	all, err := r.B.Issues(ctx)
	if err != nil {
		return out, err
	}
	names := r.refersTo(ctx, all)
	draftOf := func(is issues.Issue, m Merge) DraftIssue {
		return DraftIssue{Number: number(is), Title: is.ShownTitle(), Kind: branches.Kind(r.Branches, is.Labels), Merge: m.Commit,
			Open: is.Status != "closed", Breaking: slices.Contains(is.Labels, "breaking")}
	}
	at := map[string]int{} // an issue's id -> its place in out.issues
	type gone struct {
		id string
		is DraftIssue
	}
	var undone []gone
	for _, m := range ms {
		// a hotfix merged back carries no issue of its own: hotfix/1.0.2 would name #1
		if strings.HasPrefix(m.Branch, "hotfix/") {
			continue
		}
		says := said.of[m.Commit]
		type found struct {
			is    issues.Issue
			place int   // where it is named first: the branch, then each message
			by    []int // the messages that name it
		}
		var its []found
		undoes, off := false, len(says) > 0 && says[0].undone
		for _, c := range says {
			undoes = undoes || len(c.undoes) > 0
		}
		branch := m.Branch
		if undoes && strings.HasPrefix(branch, "revert-") {
			branch = "" // revert-12-a takes #12 out
		}
		for _, is := range all {
			f, was := found{is: is, place: -1}, false
			if branch != "" && branches.Names(branch, is) {
				if was = off; !off {
					f.place = 0
				}
			}
			place := 1
			for k, c := range says {
				if i := slices.IndexFunc(c.refs, func(ref string) bool { return names(ref, is) }); i >= 0 {
					if c.undone {
						was = true
					} else if f.by = append(f.by, k); f.place < 0 {
						f.place = place + i
					}
				}
				place += len(c.refs)
			}
			if f.place >= 0 {
				its = append(its, f)
			} else if was {
				undone = append(undone, gone{is.ID, draftOf(is, m)})
			}
		}
		slices.SortStableFunc(its, func(x, y found) int { return x.place - y.place })
		for _, f := range its {
			if _, ok := at[f.is.ID]; ok {
				continue
			}
			at[f.is.ID] = len(out.issues)
			d := draftOf(f.is, m)
			out.breaking = out.breaking || d.Breaking
			out.issues = append(out.issues, d)
			out.kinds = append(out.kinds, d.Kind, r.Branches.Kinds[d.Kind])
		}
		// what each message says is breaking is of the issues it names, else
		// of the merge's: of those with the label, or said without it
		for k, c := range says {
			if c.what == "" || c.undone {
				continue
			}
			of := slices.DeleteFunc(slices.Clone(its), func(f found) bool { return !slices.Contains(f.by, k) })
			if len(of) == 0 {
				of = its
			}
			labelled := false
			for _, f := range of {
				if d := &out.issues[at[f.is.ID]]; d.Breaking {
					labelled = true
					d.ToDo = with(d.ToDo, c.what)
				}
			}
			if labelled {
				continue
			}
			u := Unlabelled{Text: c.what, Merge: m.Commit}
			if len(of) > 0 {
				d := out.issues[at[of[0].is.ID]]
				u.Number, u.Title = d.Number, d.Title
			}
			if !slices.ContainsFunc(out.unlabelled, func(x Unlabelled) bool { return x.Number == u.Number && x.Text == u.Text }) {
				out.unlabelled = append(out.unlabelled, u)
			}
		}
		if len(its) == 0 && !off && !said.undoes[m.Commit] && !slices.ContainsFunc(undone, func(g gone) bool { return g.is.Merge == m.Commit }) {
			m.Subject = oneLine(m.Subject)
			if len(says) > 0 {
				m.Title = says[0].title
			}
			out.nameless = append(out.nameless, m)
		}
	}
	for _, g := range undone { // but one that another merge still brings
		if _, ok := at[g.id]; !ok {
			at[g.id] = -1
			out.reverted = append(out.reverted, g.is)
		}
	}
	return out, nil
}

// with is a text with one more after it, unless it has it already.
func with(text, more string) string {
	if strings.Contains(" "+text+" ", " "+more+" ") {
		return text
	}
	return strings.TrimSpace(text + " " + more)
}

// number is how people name an issue: its project number, else its forge
// number, else its id's first 7 characters.
func number(is issues.Issue) string {
	switch {
	case is.Number != "":
		return is.Number
	case is.BareNumber() != "":
		return "#" + is.BareNumber()
	}
	return is.ID[:min(7, len(is.ID))]
}

// notes are the issues as markdown: first a line for each breaking change
// with what to do, then every issue grouped by kind: features, then fixes,
// each read through kinds as a branch says it (bug as fix), then the other
// kinds by name, then the issues without one.
func notes(issues []DraftIssue, more []Unlabelled, kinds map[string]string) string {
	rank := func(kind string) int {
		switch cmp.Or(kinds[kind], kind) {
		case "feat":
			return 0
		case "fix":
			return 1
		case "":
			return 3
		}
		return 2
	}
	sorted := slices.Clone(issues)
	slices.SortStableFunc(sorted, func(a, b DraftIssue) int {
		return cmp.Or(cmp.Compare(rank(a.Kind), rank(b.Kind)), strings.Compare(a.Kind, b.Kind))
	})
	var b strings.Builder
	var breaking []string
	for _, is := range sorted {
		if is.Breaking {
			breaking = append(breaking, fmt.Sprintf("- %s %s: %s\n", is.Number, is.Title, cmp.Or(inert(is.ToDo), "see the issue for what to do")))
		}
	}
	for _, u := range more {
		l := inert(u.Text) + "\n"
		if u.Number != "" {
			l = u.Number + " " + u.Title + ": " + l
		}
		breaking = append(breaking, "- "+l)
	}
	if len(breaking) > 0 {
		b.WriteString("### Breaking changes\n\n" + strings.Join(breaking, ""))
	}
	for i, is := range sorted {
		if i == 0 || is.Kind != sorted[i-1].Kind {
			fmt.Fprintf(&b, "\n### %s\n\n", cmp.Or(is.Kind, "other"))
		}
		fmt.Fprintf(&b, "- %s %s\n", is.Number, is.Title)
	}
	return strings.TrimSpace(b.String())
}

// checks are what a cut of from holds, before it is made: it contains what
// the last environment runs, its images exist, and the environment it goes
// to moves forward.
func (r *Runner) checks(ctx context.Context, st Status, from string, final bool) ([]Check, error) {
	if len(r.Cfg.Environments) == 0 {
		return r.pushCheck(ctx), nil // binaries only: nothing runs anywhere, no images
	}
	last, to := envNamed(st, r.Cfg.Last()), envNamed(st, r.Cfg.DeployTo(final))
	runs := "It contains what runs in " + last.Name
	if last.Adopted {
		d := last.Targets[0].Deployed
		runs += fmt.Sprintf(", %s (%.7s)", d.Version, d.Commit)
	}
	contains, err := r.containsCheck(ctx, last, from, runs)
	if err != nil {
		return nil, err
	}
	images, err := r.imagesCheck(ctx, st, from)
	if err != nil {
		return nil, err
	}
	forward, err := r.containsCheck(ctx, to, from, to.Name+" moves forward")
	if err != nil {
		return nil, err
	}
	cs := []Check{contains, images, forward}
	// docker has a login for each registry a build pushes to
	var hosts []string
	for _, d := range r.Cfg.Deploy {
		if h := registryHost(d.Registry); len(r.Cfg.Images) > 0 && h != "" && !slices.Contains(hosts, h) {
			hosts = append(hosts, h)
			if _, ok := r.Tools.(logins); ok {
				why := r.noLogin(d.Registry)
				cs = append(cs, Check{OK: why == "", Text: "Docker is logged in to " + h, Detail: why})
			}
		}
	}
	return append(cs, r.pushCheck(ctx)...), nil
}

// pushCheck: the authority remote takes a push from this clone, where the
// tag goes; when it doesn't, a remote that does is named (GB-31). None
// offline: nothing is asked.
func (r *Runner) pushCheck(ctx context.Context) []Check {
	if r.Offline {
		return nil
	}
	remote := r.Cfg.RemoteName()
	c := Check{OK: true, Text: remote + " takes a push from here"}
	if err := CanPush(ctx, r.Dir, remote); err != nil {
		c.OK, c.Detail = false, err.Error()
		if other := OtherPush(ctx, r.Dir, remote); other != "" {
			c.Detail += "; " + other + " takes one: set it as the remote in Settings › Release"
		}
	}
	return []Check{c}
}

func (r *Runner) containsCheck(ctx context.Context, e EnvState, from, text string) (Check, error) {
	if !e.Adopted {
		return Check{Text: text, Detail: e.Name + " isn't adopted yet"}, nil
	}
	why, err := r.contains(ctx, e, from)
	return Check{OK: why == "", Text: text, Detail: why}, err
}

func (r *Runner) imagesCheck(ctx context.Context, st Status, from string) (Check, error) {
	rec, _, err := r.B.For(ctx, from)
	if err != nil {
		return Check{}, err
	}
	where, _ := r.where("any environment", deployedOf(st.Envs...)...) // an image in none is reported missing
	var regs, names, missing []string
	for _, img := range r.Cfg.Images {
		names = append(names, img.Name)
		if len(where[img.Name]) == 0 {
			missing = append(missing, img.Name+" (in no overlay)")
		}
		for _, reg := range where[img.Name] {
			if !slices.Contains(regs, reg) {
				regs = append(regs, reg)
			}
			d, err := r.existing(ctx, rec.Artifacts, img.Name, reg, from)
			if err != nil {
				return Check{}, fmt.Errorf("%s: %w", img.Name, err)
			}
			if d == "" {
				missing = append(missing, reg+"/"+img.Name)
			}
		}
	}
	c := Check{OK: len(missing) == 0, Text: fmt.Sprintf("Images for %.7s exist on %s: %s", from, strings.Join(regs, ", "), strings.Join(names, ", "))}
	if !c.OK {
		c.Detail = "missing " + strings.Join(missing, ", ")
	}
	return c, nil
}

// contains is why from doesn't contain what an adopted target of e runs,
// naming the hotfix branch that has it, or "" when it contains them all.
func (r *Runner) contains(ctx context.Context, e EnvState, from string) (string, error) {
	for _, t := range e.Targets {
		d := t.Deployed
		if d.Commit == "" {
			continue
		}
		ok, err := IsAncestor(ctx, r.Dir, d.Commit, from)
		if err != nil {
			return "", fmt.Errorf("%s on %s: %w", e.Name, t.Repo, err)
		}
		if ok {
			continue
		}
		why := fmt.Sprintf("it doesn't contain what runs in %s (%s)", e.Name, d.Version)
		remote := "refs/remotes/" + r.Cfg.RemoteName() + "/"
		out, err := Git(ctx, r.Dir, "for-each-ref", "--contains", d.Commit, "--format=%(refname)", "refs/heads/hotfix/", remote+"hotfix/")
		if err != nil {
			return "", err
		}
		if ref, _, _ := strings.Cut(out, "\n"); ref != "" {
			why += fmt.Sprintf(": merge %s into %s first", strings.TrimPrefix(strings.TrimPrefix(ref, "refs/heads/"), remote), r.base())
		}
		return why, nil
	}
	return "", nil
}

func tagsOf(st Status) []releases.Tag {
	tags := make([]releases.Tag, len(st.Releases))
	for i, row := range st.Releases {
		tags[i] = row.Tag
	}
	return tags
}

func envNamed(st Status, name string) EnvState {
	for _, e := range st.Envs {
		if e.Name == name {
			return e
		}
	}
	return EnvState{Name: name}
}

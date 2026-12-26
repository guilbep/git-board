package app

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/domain/issues/issuesync"
	"github.com/guilbep/git-board/domain/releases/releasesync"
	"github.com/guilbep/git-board/forge"
)

// The texts that name a private project
// (docs/plans/256-full-issue-addresses.md, decision 7): an address that
// git-board gave holds a project's name and an issue's title, and so does a
// forge's link. On its way to a forge that is not private, such a text waits
// until a person says yes to a summary that names the project. It is a guard
// against accidents (issues.PlacesIn), and the git push is not held.

// maxPlacesAsked is how many projects one run asks about. A text can name
// any number of them: the others count as not known.
const maxPlacesAsked = 50

// namesWait is how long one run waits for all of their answers. What did not
// answer by then is not known.
const namesWait = 20 * time.Second

// nameRule holds, in one forge run, the writes whose text names such a
// project.
type nameRule struct {
	ctx   context.Context
	b     *Board
	run   ForgeRun
	vis   map[string]forge.Visibility // the run's forges, as it reads them (findingRule's)
	asked map[string]forge.Visibility // a place in lower case -> who reads it, "" for no answer
	left  time.Duration               // of namesWait
	found map[string]*namesFound      // forge key -> what it held, or told a check
}

// namesFound is what the rule found on its way to one forge.
type namesFound struct {
	texts   map[string]string // a write's key -> its issue, "" for a release
	places  []string          // the projects, as first written
	unknown bool              // nobody said who reads one of them
}

func newNameRule(ctx context.Context, b *Board, run ForgeRun, vis map[string]forge.Visibility) *nameRule {
	return &nameRule{ctx: ctx, b: b, run: run, vis: vis, asked: map[string]forge.Visibility{}, left: namesWait, found: map[string]*namesFound{}}
}

// holds says a write waits for a person: it takes to the forge of key texts
// that name a private project, with nobody's yes to that. was is what the
// forge has there now: a name it has is told already. A check that a person
// answers to records the write instead, for its question.
func (r *nameRule) holds(key, write, issue, was string, texts ...string) bool {
	if r.vis[key] == forge.Private {
		return false
	}
	there := issues.PlacesIn(was)
	var names []issues.Place
	unknown := false
	for _, p := range issues.PlacesIn(strings.Join(texts, "\n")) {
		if slices.ContainsFunc(there, p.Same) || slices.ContainsFunc(names, p.Same) || r.goes(key, p) {
			continue
		}
		names = append(names, p)
		unknown = unknown || r.reads(p) == ""
	}
	s := r.run.Sending
	if len(names) == 0 || s != nil && !r.run.DryRun && s.told[write] {
		return false
	}
	f := r.found[key]
	if f == nil {
		f = &namesFound{texts: map[string]string{}}
		r.found[key] = f
	}
	f.texts[write], f.unknown = issue, f.unknown || unknown
	for _, p := range names {
		if !slices.ContainsFunc(f.places, func(q string) bool { return strings.EqualFold(p.String(), q) }) {
			f.places = append(f.places, p.String())
		}
	}
	if s != nil && r.run.DryRun {
		s.told[write] = true
		return false
	}
	return true
}

// goes says that who reads the forge of key may read the name of the
// project at p: it is the forge's own, it is public, or it is on the same
// host and read there by as many.
func (r *nameRule) goes(key string, p issues.Place) bool {
	if r.on(key, p) {
		return true
	}
	v := r.reads(p)
	host, _, _ := strings.Cut(key, "/")
	return v == forge.Public || v != "" && strings.EqualFold(host, p.Host) && width(v) >= width(r.vis[key])
}

// on says the forge of key is the project at p.
func (r *nameRule) on(key string, p issues.Place) bool {
	if strings.EqualFold(key, p.String()) {
		return true
	}
	host, _, _ := strings.Cut(key, "/") // a GitLab's key has the project's number: its table can have the path
	return slices.ContainsFunc(r.run.Forges, func(f NamedForge) bool {
		return f.Key() == key && strings.EqualFold(f.Project, p.Path) && strings.EqualFold(host, p.Host)
	})
}

// reads is who may read the project at p, asked once in a run; "" when
// nobody says.
func (r *nameRule) reads(p issues.Place) forge.Visibility {
	name := strings.ToLower(p.String())
	v, ok := r.asked[name]
	if !ok && len(r.asked) < maxPlacesAsked {
		v = r.ask(p)
		r.asked[name] = v
	}
	return v
}

// ask asks the project's forge. A text can name any host: only one that
// this repository or everyone knows is asked, as the question goes with the
// person's login.
func (r *nameRule) ask(p issues.Place) forge.Visibility {
	for _, f := range r.run.Forges {
		if v, ok := r.vis[f.Key()]; ok && r.on(f.Key(), p) {
			return v
		}
	}
	known, _ := r.b.FoundForges(r.ctx, func(string) {})
	known = append(known, forge.Table{Kind: "github", Host: "github.com"}, forge.Table{Kind: "gitlab", Host: "gitlab.com"})
	i := slices.IndexFunc(known, func(t forge.Table) bool { return strings.EqualFold(t.Host, p.Host) })
	if i < 0 || r.left <= 0 {
		return ""
	}
	began := time.Now()
	defer func() { r.left -= time.Since(began) }()
	ctx, cancel := context.WithTimeout(r.ctx, min(privateWait, r.left))
	defer cancel()
	f, err := OpenForge(ctx, forge.Table{Name: p.String(), Kind: known[i].Kind, Host: known[i].Host, Login: known[i].Login, Project: p.Path, Path: p.Path})
	if err != nil {
		return ""
	}
	v, err := f.Visibility(ctx)
	if err != nil {
		return ""
	}
	return v
}

// says is what the rule found on the way to the forge of key: "1 text names
// a private project: gitlab.epfl.ch/lab-a/secret"; "" for nothing.
func (r *nameRule) says(key string) string {
	f := r.found[key]
	if f == nil {
		return ""
	}
	verb, what := " names ", "a private project"
	if len(f.texts) > 1 {
		verb = " name "
	}
	switch many := len(f.places) > 1; {
	case f.unknown && many:
		what = "projects that may be private"
	case f.unknown:
		what = "a project that may be private"
	case many:
		what = "private projects"
	}
	places := f.places
	if n := len(places); n > 5 {
		places = append(slices.Clone(places[:5]), fmt.Sprintf("%d more", n-5))
	}
	return count(len(f.texts), "text", "texts") + verb + what + ": " + strings.Join(places, ", ")
}

// tellNames tells what the rule held off each forge, and why.
func (b *Board) tellNames(ctx context.Context, r *nameRule, names map[string]string, see func(SyncEvent)) {
	for _, key := range slices.Sorted(maps.Keys(r.found)) {
		var on []string
		for _, id := range slices.Compact(slices.Sorted(maps.Values(r.found[key].texts))) {
			name := "a release"
			if id != "" {
				name, _, _ = strings.Cut(b.EventIssue(ctx, id), " ") // its number, or its id's start
			}
			if on = append(on, name); len(on) == 5 {
				break
			}
		}
		waits := "It waits"
		if len(r.found[key].texts) > 1 {
			waits = "They wait"
		}
		line := fmt.Sprintf("%s. %s until a person says yes to a sync that asks, one without --yes: %s is %s (%s)",
			r.says(key), waits, cmp.Or(names[key], key), audience(r.vis[key]), strings.Join(on, ", "))
		see(SyncEvent{Forge: names[key], Way: "push", What: "names", Ops: len(r.found[key].texts), Line: line})
	}
}

// mayIssue and mayRelease ask the rule of a write.
func (r *nameRule) mayIssue(w issuesync.Write) bool {
	texts := []string{w.New}
	if w.What == issuesync.WriteCreate {
		texts = append(texts, w.Title)
	}
	return !r.holds(w.Forge, writeKey(w), w.Issue, w.Old, texts...)
}

func (r *nameRule) mayRelease(w releasesync.Write) bool {
	return !r.holds(w.Forge, releaseKey(w), "", w.Old, w.New)
}

package app

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/guilbep/git-board/domain/cycle"
	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/domain/issues/issuesync"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/kernel"
	"github.com/guilbep/git-board/store/git"
)

// The security findings that are in the board with nobody's word that they
// may be public (docs/plans/121-say-what-a-send-writes.md, Findings that
// are already in the board): written while the repository was private, or
// before git-board kept them in the clone, or with an older one. A sync
// holds them off a forge that is not private; a git push sends them and
// says so.

// unpublished are the comments of the state that wait for a person's word.
func unpublished(st issues.State) map[string]bool {
	es := make([]issues.Event, len(st.Comments))
	for i, c := range st.Comments {
		es[i] = issues.Event{Kind: "comment", ID: string(c.ID), Meta: c.Meta, Pulled: c.Origin != nil}
	}
	return cycle.Unpublished(es)
}

// findingRule holds, in one forge run, the writes that would put an
// unpublished finding, its answers or a look at it on a forge that is not
// private. It answers the same for a write however often it is asked.
type findingRule struct {
	ctx  context.Context
	b    *kernel.Board // the run's: a check's copy
	vis  map[string]forge.Visibility
	of   map[string]map[string]bool // issue -> its comments that wait
	held map[string]map[string]heldEntry
}

// heldEntry is a comment held off a forge.
type heldEntry struct {
	issue   string
	finding bool // else what is said about one: an answer, a look
}

func newFindingRule(ctx context.Context, b *kernel.Board) *findingRule {
	return &findingRule{ctx: ctx, b: b, vis: map[string]forge.Visibility{}, of: map[string]map[string]bool{}, held: map[string]map[string]heldEntry{}}
}

// holds says the write waits for a person to publish what it sends.
func (r *findingRule) holds(w issuesync.Write) bool {
	if r.vis[w.Forge] == forge.Private || !maybeSecurity(w.Meta) {
		return false
	}
	waits, read := r.of[w.Issue]
	if !read {
		if e, err := issues.Kind.Get(r.ctx, r.b, kernel.ID(w.Issue)); err == nil {
			waits = unpublished(e.State)
		} else {
			waits = nil // not known: held below
		}
		r.of[w.Issue] = waits
	}
	if waits != nil && !waits[w.Comment] {
		return false
	}
	if r.held[w.Forge] == nil {
		r.held[w.Forge] = map[string]heldEntry{}
	}
	r.held[w.Forge][w.Comment] = heldEntry{w.Issue, w.Meta["security:severity"] != ""}
	return true
}

// maybeSecurity says a comment of this metadata may be one that waits: a
// security entry, or a reply, which waits with what it answers.
func maybeSecurity(meta map[string]string) bool {
	if issuesync.ReplyTo(meta) != "" {
		return true
	}
	for k := range meta {
		if strings.HasPrefix(k, "security:") {
			return true
		}
	}
	return false
}

// writes is how many writes the rule held: they are no newer changes.
func (r *findingRule) writes() int {
	n := 0
	for _, h := range r.held {
		n += len(h)
	}
	return n
}

// says is what waits off the forge of key, "2 security findings in the
// board wait", and the issues they are on; "" for nothing.
func (r *findingRule) says(key string) (words string, on []string) {
	findings, notes := 0, 0
	for _, h := range r.held[key] {
		if h.finding {
			findings++
		} else {
			notes++
		}
		if !slices.Contains(on, h.issue) {
			on = append(on, h.issue)
		}
	}
	slices.Sort(on)
	n, words := findings, count(findings, "security finding", "security findings")
	if findings == 0 {
		n, words = notes, count(notes, "comment about a security finding", "comments about security findings")
	}
	switch n {
	case 0:
		return "", nil
	case 1:
		return words + " in the board waits", on
	}
	return words + " in the board wait", on
}

// tellHeld tells what the rule held off each forge, and why.
func (b *Board) tellHeld(ctx context.Context, r *findingRule, names map[string]string, see func(SyncEvent)) {
	for _, key := range slices.Sorted(maps.Keys(r.held)) {
		words, on := r.says(key)
		if words == "" {
			continue
		}
		var issues []string
		for i, id := range on {
			if i == 5 {
				issues = append(issues, fmt.Sprintf("%d more", len(on)-i))
				break
			}
			name, _, _ := strings.Cut(b.EventIssue(ctx, id), " ") // its number, or its id's start
			issues = append(issues, name)
		}
		line := fmt.Sprintf("%s: %s is %s. publish-findings on the issue sends them, once a person read them: %s", words, names[key], audience(r.vis[key]), strings.Join(issues, ", "))
		see(SyncEvent{Forge: names[key], Way: "push", What: "findings", Ops: len(r.held[key]), Line: line})
	}
}

// waitingFindings says of each finding in the board that nobody published
// that a sync holds it back, when a sync sends to a forge. It asks no
// forge who reads it, as a page reads this: a private one holds nothing
// back, so the sentence says that too.
func (b *Board) waitingFindings(ctx context.Context, th issues.Thread, in cycle.Input) error {
	if in.Security == nil {
		return nil
	}
	waits := cycle.Unpublished(th.Events)
	var words string
	for i := range in.Security.Findings {
		f := &in.Security.Findings[i]
		if f.Here || !waits[f.ID] {
			continue
		}
		if words == "" {
			to, err := b.sendsTo(ctx)
			if err != nil || len(to) == 0 {
				return err
			}
			words = "This finding is in the board. A sync holds it back from " + strings.Join(to, " and ") + " until you publish it, unless the forge is private."
			if _, ok := b.Kernel.Store().(*git.Store); ok {
				words += " A git push may have sent it already."
			}
		}
		f.Waits = words
	}
	return nil
}

// sendsTo are the names of the forges that a sync sends to, as the settings
// or the git remotes name them.
func (b *Board) sendsTo(ctx context.Context) ([]string, error) {
	tables, err := b.FoundForges(ctx, func(string) {})
	var out []string
	for _, t := range tables {
		if t.Sync && t.Direction() != forge.WayPull {
			out = append(out, t.Name)
		}
	}
	return out, err
}

// pushedFindings counts the security findings that a push to remote sends:
// those of the issues that differ from the copy of its board here, and that
// this copy lacks. waiting are those of them that nobody published.
func (b *Board) pushedFindings(ctx context.Context, g *git.Store, remote string) (all, waiting int, err error) {
	ours, theirs, err := g.Differ(ctx, remote, issues.Kind.Name())
	if err != nil || len(ours) == 0 {
		return 0, 0, err
	}
	heads := func(hs map[string]string) (out []kernel.Head) {
		for id, v := range hs {
			out = append(out, kernel.Head{ID: kernel.ID(id), Version: kernel.Version(v)})
		}
		return out
	}
	var mu sync.Mutex
	found := map[string]map[string]bool{} // issue -> its findings here, and if each waits
	err = issues.Kind.LogsOf(ctx, b.Kernel, heads(ours), func(id kernel.ID, _ kernel.Version, log []kernel.Entry, err error) {
		if err != nil {
			return // one that does not read: the push says so
		}
		st, err := issues.Kind.Fold(id, log)
		if err != nil {
			return
		}
		waits := unpublished(st)
		mu.Lock()
		defer mu.Unlock()
		for _, c := range st.Comments {
			if c.Meta["security:severity"] != "" {
				if found[string(id)] == nil {
					found[string(id)] = map[string]bool{}
				}
				found[string(id)][string(c.ID)] = waits[string(c.ID)]
			}
		}
	})
	if err != nil || len(found) == 0 {
		return 0, 0, err
	}
	maps.DeleteFunc(theirs, func(id, _ string) bool { return found[id] == nil })
	err = issues.Kind.LogsOf(ctx, b.Kernel, heads(theirs), func(id kernel.ID, _ kernel.Version, log []kernel.Entry, err error) {
		mu.Lock()
		defer mu.Unlock()
		for _, e := range log { // there already: this push does not send it
			delete(found[string(id)], string(e.ID))
		}
	})
	for _, fs := range found {
		for _, waits := range fs {
			all++
			if waits {
				waiting++
			}
		}
	}
	return all, waiting, err
}

// pushWarns says that a push to remote sends findings nobody published to
// others than the team, "" when it does not. Who reads the remote is asked
// only when there is one.
func (b *Board) pushWarns(ctx context.Context, g *git.Store, remote string) string {
	_, n, err := b.pushedFindings(ctx, g, remote)
	if err != nil || n == 0 {
		return "" // a warning, not a guard: what does not read stops the push itself
	}
	ctx, cancel := context.WithTimeout(ctx, privateWait)
	defer cancel()
	who := "nobody can say who reads " + remote
	switch b.remoteVisibility(ctx, remote) {
	case forge.Private:
		return ""
	case forge.Public:
		who = "everyone can read " + remote
	case forge.Internal:
		who = "everyone signed in there can read " + remote
	}
	return "This push sends " + count(n, "security finding", "security findings") + ", and " + who + "."
}

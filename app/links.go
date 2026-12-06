package app

import (
	"context"
	"strings"
	"sync"

	"github.com/guilbep/git-board/domain/issues"
	bsync "github.com/guilbep/git-board/sync"
)

// linkRefs turns an issue field's value (parent, blocked-by) into the
// forge issue it names, and back, for a field written as GitHub's links
// (forge.Table.Links). The board's issues are read once, and again after
// the sync posted an issue (stale), so a parent created earlier in the
// same run is found.
type linkRefs struct {
	mu    sync.Mutex
	stale bool
	all   []issues.Issue
	read  bool
}

// issuesNow are the board's issues, read again when stale.
func (b *Board) issuesNow(ctx context.Context) []issues.Issue {
	b.links.mu.Lock()
	defer b.links.mu.Unlock()
	if !b.links.read || b.links.stale {
		all, err := b.Issues.List(ctx, issues.ListReq{})
		if err != nil {
			return b.links.all // ponytail: a failed read keeps the last one, a miss holds the value
		}
		b.links.all, b.links.read, b.links.stale = all, true, false
	}
	return b.links.all
}

// linkStale says the board's issues changed their links: a sync posted one.
func (b *Board) linkStale() {
	b.links.mu.Lock()
	b.links.stale = true
	b.links.mu.Unlock()
}

// copyOn is the issue's number on the forge project of key, "" for none.
func copyOn(is issues.Issue, key string) string {
	id := bsync.StateID(key)
	for _, f := range is.Forges {
		if f.Sync == id {
			return f.Number
		}
	}
	return ""
}

// named is the one issue value names, as issues.Service.Resolve reads a
// name: #N a forge's number, X-N a project number, else an id's prefix.
func named(all []issues.Issue, value string) (issues.Issue, bool) {
	var found []issues.Issue
	n, forgeNumber := strings.CutPrefix(value, "#")
	for _, is := range all {
		switch {
		case forgeNumber && is.HasForgeNumber(n),
			!forgeNumber && is.Number != "" && strings.EqualFold(is.Number, value),
			!forgeNumber && len(value) >= 4 && strings.HasPrefix(is.ID, strings.ToLower(value)):
			found = append(found, is)
		}
	}
	if len(found) != 1 {
		return issues.Issue{}, false // none, or several: an ambiguous value stays here
	}
	return found[0], true
}

// LinkOut is the number on the forge project of key of the issue value
// names: "" when the value names no issue, or one with no copy there.
func (b *Board) LinkOut(ctx context.Context, key, value string) string {
	is, ok := named(b.issuesNow(ctx), value)
	if !ok {
		return ""
	}
	return copyOn(is, key)
}

// LinkIn is the value a field of the issue numbered child on key stores
// for the issue numbered number there: the child's own value when one
// names it, so a write reads back as it was. Else the issue's project
// number, else its short id. An issue not here yet is #number.
func (b *Board) LinkIn(ctx context.Context, key, field, child, number string) string {
	all := b.issuesNow(ctx)
	for _, is := range all {
		if copyOn(is, key) != child {
			continue
		}
		for _, l := range is.Labels {
			if v, ok := strings.CutPrefix(l, field+":"); ok {
				if o, ok := named(all, v); ok && copyOn(o, key) == number {
					return v
				}
			}
		}
	}
	for _, is := range all {
		if copyOn(is, key) == number {
			if is.Number != "" {
				return is.Number
			}
			return is.ID[:min(8, len(is.ID))]
		}
	}
	return "#" + number
}

// heldLink says whether the sync keeps a label of a field written as
// GitHub's links on the forge of key: its value names no issue with a
// copy there. ok is false for a label of another field.
func (b *Board) heldLink(ctx context.Context, key, label string) (held, ok bool) {
	field, v, found := strings.Cut(label, ":")
	if !found {
		return false, false
	}
	if _, ok := b.Config.Forges.LinksOf(key)[strings.ToLower(field)]; !ok {
		return false, false
	}
	return b.LinkOut(ctx, key, v) == "", true
}

package app

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/guilbep/git-board/domain/cycle"
	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/domain/people"
	"github.com/guilbep/git-board/kernel"
)

// Reading the security entries of this clone (hereFindings) with the
// board's: the cycle, the Work page, git board show and state.

type elsewhereKey struct{}

// Elsewhere is ctx for a request from another machine (serve --addr): it
// is told nothing of the security entries of this clone. What they hold
// back stays held.
func Elsewhere(ctx context.Context) context.Context {
	return context.WithValue(ctx, elsewhereKey{}, true)
}

// withHere is ctx with the entries read again, for a gate to decide.
func withHere(ctx context.Context) context.Context {
	return context.WithValue(ctx, elsewhereKey{}, false)
}

func elsewhere(ctx context.Context) bool {
	yes, _ := ctx.Value(elsewhereKey{}).(bool)
	return yes
}

// hereEvents are the issue's security entries of this clone, as the
// comments they may become; none for a request from another machine.
func (b *Board) hereEvents(ctx context.Context, issue string) ([]issues.Event, error) {
	if elsewhere(ctx) {
		return nil, nil
	}
	entries, err := b.hereFindings().Read(ctx, issue)
	if err != nil || len(entries) == 0 {
		return nil, err
	}
	dir, err := people.Read(ctx, b.Kernel, b.Issues.Avatars)
	if err != nil {
		return nil, err
	}
	out := make([]issues.Event, len(entries))
	for i, e := range entries {
		out[i] = issues.Event{Kind: "comment", ID: e.ID, Author: dir.Who(e.Author), At: e.Time, Body: e.Body, Meta: e.Meta}
	}
	return cycle.InOrder(out), nil
}

// lastAnswers names, for a finding, the answers an entry written now
// follows: those of the board and of this clone.
func (b *Board) lastAnswers(ctx context.Context, issue string) (func(finding string) string, error) {
	th, err := b.Issues.Show(ctx, issue)
	if err != nil {
		return nil, err
	}
	here, err := b.OnlyHere(ctx, th)
	if err != nil {
		return nil, err
	}
	all := append(slices.Clone(th.Events), here...)
	return func(finding string) string { return cycle.LastAnswers(all, finding) }, nil
}

// OnlyHere are the issue's security entries that are only in this clone,
// as comments: its thread does not have them.
func (b *Board) OnlyHere(ctx context.Context, th issues.Thread) ([]issues.Event, error) {
	here, err := b.hereEvents(ctx, th.ID)
	return cycle.NotIn(th, here), err
}

// FindingsOnlyHere counts the issue's security findings that are only in
// this clone, and the notes there about those of the board: an answer that
// was recorded while its finding was published, a look.
func (b *Board) FindingsOnlyHere(ctx context.Context, th issues.Thread) (findings, notes int, err error) {
	here, err := b.OnlyHere(ctx, th)
	findings, notes = countFindings(here)
	return findings, notes, err
}

func countFindings(here []issues.Event) (findings, notes int) {
	ids := map[string]bool{}
	for _, e := range here {
		if e.Meta["security:severity"] != "" {
			ids[e.ID] = true
		}
	}
	for _, e := range here {
		if !ids[e.ID] && !ids[e.Meta["security:of"]] && (e.Meta["security:look"] == "" || len(ids) == 0) {
			notes++
		}
	}
	return len(ids), notes
}

// FindingsNotSent counts as FindingsOnlyHere does, without what the private
// place has: what is lost with this clone.
func (b *Board) FindingsNotSent(ctx context.Context, th issues.Thread) (findings, notes int, err error) {
	here, err := b.OnlyHere(ctx, th)
	if err != nil || len(here) == 0 { // most issues: the place, a dozen git runs, is not asked for
		return 0, 0, err
	}
	place, n, err := b.placeNow(ctx)
	if err != nil {
		return 0, 0, err
	}
	if place != nil {
		here = slices.DeleteFunc(here, func(e issues.Event) bool { return n.has(th.ID, e.ID) })
	}
	findings, notes = countFindings(here)
	return findings, notes, nil
}

// sharedFindings says which of the findings the private place has too, and
// what the place is.
func (b *Board) sharedFindings(ctx context.Context, v *CycleView) error {
	in := v.Evidence
	if !in.Stages.Lists(cycle.Security) {
		return nil
	}
	place, n, err := b.placeNow(ctx)
	if err != nil || place == nil {
		return err
	}
	v.Place = place
	if in.Security == nil {
		return nil
	}
	for i := range in.Security.Findings {
		f := &in.Security.Findings[i]
		f.Shared = f.Here && n.has(v.ID, f.ID)
	}
	return nil
}

// OnlyHereWords say those counts: "2 security findings are only in this
// clone".
func OnlyHereWords(findings, notes int) string {
	var parts []string
	if findings > 0 {
		parts = append(parts, count(findings, "security finding", "security findings"))
	}
	if notes > 0 {
		parts = append(parts, count(notes, "note about a security finding", "notes about security findings"))
	}
	verb := " are"
	if findings+notes == 1 {
		verb = " is"
	}
	return strings.Join(parts, " and ") + verb + " only in this clone"
}

// hereStamp moves when a security entry of this clone does; false when it
// can't be told. "" without any.
func (b *Board) hereStamp(ctx context.Context) (string, bool) {
	if elsewhere(ctx) {
		return "elsewhere", true
	}
	stamps, err := b.hereFindings().Stamps(ctx)
	if err != nil {
		return "", false
	}
	var s strings.Builder
	for _, id := range slices.Sorted(maps.Keys(stamps)) {
		fmt.Fprintf(&s, "here %s %s\n", id, stamps[id])
	}
	return s.String(), true
}

// HereStamps are the stamps of the issues with security entries of this
// clone: what the server watches.
func (b *Board) HereStamps(ctx context.Context) (map[string]string, error) {
	stamps, err := b.hereFindings().Stamps(ctx)
	if err != nil || len(stamps) == 0 {
		return stamps, err
	}
	place, n, err := b.placeNow(ctx)
	if err == nil && place != nil { // the page says which of them the place has
		for id := range stamps {
			stamps[id] += " " + n.Issues[id].Version + " " + place.Problem
		}
	}
	return stamps, nil
}

// securityDone refuses while the security step waits at commit, this
// clone's findings counted whoever asks: a request from another machine is
// refused as well, and is told only what the board says.
func (b *Board) securityDone(ctx context.Context, cur CycleView, commit string) error {
	why := cycle.SecurityLeft(cur.Evidence, commit)
	if elsewhere(ctx) {
		th, err := b.Issues.Show(ctx, cur.ID)
		if err != nil {
			return err
		}
		// what reading them met is not told either
		in, err := b.Evidence(withHere(ctx), th, cur.Evidence.Me, b.cachedPRs(), nil)
		if err == nil && cycle.SecurityLeft(in, commit) == "" {
			return nil
		}
		if why == "" {
			return errUnproven("waits for the security step")
		}
	}
	if why == "" {
		return nil
	}
	return errUnproven("waits for the security step: %s", why)
}

// HereFindings are an issue's security findings that are only in this
// clone, and what is said there of others.
type HereFindings struct {
	Issue    string `json:"issue"`
	Number   string `json:"number,omitempty"`
	Findings int    `json:"findings"`
	Notes    int    `json:"notes,omitempty"`   // answers and looks here whose finding is in the board
	Gone     bool   `json:"gone,omitempty"`    // the board has no such issue any more
	Problem  string `json:"problem,omitempty"` // why they don't read
}

// stateFindings are each issue's findings that are only in this clone:
// those of an issue the board no longer has too.
func (b *Board) stateFindings(ctx context.Context) ([]HereFindings, error) {
	if elsewhere(ctx) {
		return nil, nil
	}
	stamps, err := b.hereFindings().Stamps(ctx)
	if err != nil {
		return []HereFindings{{Problem: err.Error()}}, nil
	}
	var out []HereFindings
	for _, id := range slices.Sorted(maps.Keys(stamps)) {
		h := HereFindings{Issue: id}
		th, err := b.Issues.Show(ctx, id)
		switch {
		case errors.Is(err, kernel.ErrNotFound):
			h.Gone, th.ID = true, id
		case err != nil:
			return nil, err
		}
		h.Number = th.Number
		if h.Findings, h.Notes, err = b.FindingsNotSent(ctx, th); err != nil {
			h.Problem = err.Error()
		}
		if h.Findings+h.Notes > 0 || h.Problem != "" {
			out = append(out, h)
		}
	}
	return out, nil
}

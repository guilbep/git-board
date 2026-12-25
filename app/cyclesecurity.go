package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guilbep/git-board/domain/cycle"
	"github.com/guilbep/git-board/domain/people"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/store/forgecopy"
	"github.com/guilbep/git-board/store/pg"
	"github.com/guilbep/git-board/tools/ship"
)

// SecuritySeverities are a finding's, the worst first.
var SecuritySeverities = cycle.Severities

// securityAct does the security step's actions: a finding, what became of
// one, or a look at the branch's head. Each is a comment of the issue, or
// an entry kept in this clone when the board can go where others than the
// team read it (boardPrivate): kept then says where.
func (b *Board) securityAct(ctx context.Context, cur CycleView, a CycleAct) (kept string, err error) {
	ev := cur.Evidence
	if !ev.Stages.Lists(cycle.Security) {
		return "", usagef("this project has no security step: add \"security\" after \"review\" in [cycle] steps")
	}
	text := strings.TrimSpace(a.Body)
	meta := map[string]string{"cycle:step": cycle.Security}
	if commit := cmp.Or(a.Commit, ev.Head); commit != "" {
		sha, err := ship.Git(ctx, b.Dir, "rev-parse", "--verify", "--end-of-options", commit+"^{commit}")
		if err != nil {
			return "", usagef("commit %q: %v", commit, err)
		}
		meta["security:commit"] = sha
	}
	role := func() error {
		return waitsFor(cmp.Or(ev.Stages.Roles[cycle.Security], cycle.Security), ev.People[cycle.Security], ev.Me)
	}
	body, here := "", false // here: kept in this clone
	switch a.Action {
	case "security-finding":
		if !slices.Contains(cycle.Severities, a.Severity) {
			return "", usagef("severity %q: %s", a.Severity, strings.Join(cycle.Severities, ", "))
		}
		if text == "" {
			return "", usagef("a finding needs a text: what is wrong, and what it allows")
		}
		if a.Line < 0 || a.Line > 0 && a.Path == "" {
			return "", usagef("a line needs its file (path), and counts from 1")
		}
		meta["security:severity"] = a.Severity
		if a.Path != "" {
			meta["security:path"] = a.Path
		}
		if a.Line > 0 {
			meta["security:line"] = strconv.Itoa(a.Line)
		}
		body = cycle.FindingText(a.Severity, a.Path, a.Line, text)
		here = !b.boardPrivate(ctx)
	case "settle-finding":
		state := strings.ToLower(a.State)
		if !slices.Contains(cycle.Settled, state) {
			return "", usagef("state: fixed, accepted or open")
		}
		var f *cycle.Finding
		if w := ev.Security; w != nil {
			if i := slices.IndexFunc(w.Findings, func(f cycle.Finding) bool { return f.ID == a.Comment }); i >= 0 {
				f = &w.Findings[i]
			}
		}
		switch {
		case f == nil:
			return "", &Error{Class: NotFound, Err: fmt.Errorf("no security finding %q on this issue", a.Comment)}
		case f.State == state:
			return "", usagef("the finding is %s already", state)
		case state == "accepted":
			// to live with a problem is a decision, as a sign-off is
			if err := role(); err != nil {
				return "", err
			}
			if err := personOnly(a, ev, "accepts a finding"); err != nil {
				return "", err
			}
			if text == "" {
				return "", usagef("a finding is accepted with a reason")
			}
		}
		here = f.Here // an answer goes where its finding is
		meta["security:of"], meta["security:state"], meta["security:why"] = f.ID, state, text
		title, _, _ := strings.Cut(f.Text, "\n")
		word := map[string]string{"fixed": "fixed" + at(meta["security:commit"]), "accepted": "accepted", "open": "open again"}[state]
		body = strings.TrimSpace("**Security finding " + word + ":** " + title + "\n\n" + text)
	case "security-look":
		if err := role(); err != nil {
			return "", err
		}
		if text == "" {
			return "", usagef("say in one line what you looked at")
		}
		// an agent reads what another one wrote, never its own code
		if a.Agent != "" && slices.ContainsFunc(ev.Commits, func(c cycle.Commit) bool {
			return c.Agent != nil && *c.Agent == (cycle.Agent{Role: a.Agent, Model: a.Model})
		}) {
			return "", &Error{Class: Forbidden, Err: fmt.Errorf("the agent %s wrote code on this branch: a person or another agent looks for its security problems", cycle.Agent{Role: a.Agent, Model: a.Model})}
		}
		meta["security:look"], body = "1", text
		// its text often says what the findings do: it stays with them
		if here, err = b.findingsHere(ctx, cur.ID); err != nil {
			return "", err
		}
	}
	a.named(meta)
	if here {
		return b.keepHere(ctx, cur.ID, body, meta)
	}
	_, _, err = b.Issues.CommentMeta(ctx, cur.ID, body, meta)
	return "", err
}

// errHere is what a request from another machine reads of an error about
// this clone's entries.
var errHere = errors.New("the server could not read or write its own security findings")

// findingsHere says a finding of the issue is only in this clone, whoever
// asks.
func (b *Board) findingsHere(ctx context.Context, issue string) (bool, error) {
	th, err := b.Issues.Show(ctx, issue)
	if err != nil {
		return false, err
	}
	n, err := b.FindingsOnlyHere(withHere(ctx), th)
	if err != nil && elsewhere(ctx) {
		err = errHere
	}
	return n > 0, err
}

// keepHere keeps an entry in this clone, by the person who writes, and
// says where: a request from another machine isn't told.
func (b *Board) keepHere(ctx context.Context, issue, body string, meta map[string]string) (string, error) {
	if b.Issues.Me == "" {
		return "", people.ErrNoMe
	}
	s := b.hereFindings()
	err := s.Add(ctx, issue, findingEntry{ID: newEntryID(), Author: b.Issues.Me, Time: time.Now().UTC().Truncate(time.Second), Body: body, Meta: meta})
	switch {
	case !elsewhere(ctx):
		return s.Where(issue), err
	case err != nil:
		return "", errHere
	}
	return "", nil
}

// privateWait is how long the places the board can go to have to say who
// reads them.
var privateWait = 5 * time.Second

// boardPrivate says that only the team reads each place the board can go
// to: the forges, and on a board that git moves (git's own, Markdown files)
// the git remotes. All are asked at once, now: no older answer is kept.
// False for anything but "private" from each: public, internal, no answer
// in time, no login, a host that is no forge, or no place at all. A
// PostgreSQL database is a private place itself.
func (b *Board) boardPrivate(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, privateWait)
	defer cancel()
	answer := make(chan bool, 1)
	go func() { answer <- b.placesPrivate(ctx) }() // what runs on past the wait answers no one
	select {
	case yes := <-answer:
		return yes && ctx.Err() == nil
	case <-ctx.Done():
		return false
	}
}

func (b *Board) placesPrivate(ctx context.Context) bool {
	places := b.Config.Forges.List
	if b.Config.Forges.Discover {
		var err error
		if places, err = b.foundForges(ctx, func(string) {}); err != nil {
			return false
		}
	}
	// one whose sync is off is asked too: a sync can send there once it is on
	places = slices.DeleteFunc(slices.Clone(places), func(t forge.Table) bool { return t.Direction() == "pull" })
	switch b.Kernel.Store().(type) {
	case *pg.Store:
		if len(places) == 0 {
			return true
		}
	case *forgecopy.Store:
	default:
		remotes, err := gitRun(ctx, b.Dir, "remote")
		if err != nil {
			return false
		}
		for _, r := range strings.Fields(remotes) {
			dests, skips := b.pushForges(ctx, r)
			if len(dests) == 0 || len(skips) > 0 {
				return false
			}
			places = append(places, dests...)
		}
	}
	if len(places) == 0 {
		return false
	}
	private := make(chan bool, len(places))
	for _, t := range places {
		go func() {
			f, err := OpenForge(ctx, t)
			if err != nil {
				private <- false
				return
			}
			v, err := f.Visibility(ctx)
			private <- err == nil && v == forge.Private
		}()
	}
	for range places {
		if !<-private {
			return false
		}
	}
	return true
}

// placeFindings fills where each finding's line is at the head.
func (b *Board) placeFindings(ctx context.Context, in cycle.Input) {
	if in.Security == nil {
		return
	}
	for i := range in.Security.Findings {
		f := &in.Security.Findings[i]
		if f.Line > 0 {
			f.HeadLine, f.Changed = b.lineAt(ctx, CycleThread{Path: f.Path, Side: "new", Line: f.Line, Commit: f.Commit}, in.Head)
		}
	}
}

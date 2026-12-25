package app

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/guilbep/git-board/domain/cycle"
	"github.com/guilbep/git-board/tools/ship"
)

// SecuritySeverities are a finding's, the worst first.
var SecuritySeverities = cycle.Severities

// securityAct does the security step's actions, each a comment: a
// finding, what became of one, or a look at the branch's head.
func (b *Board) securityAct(ctx context.Context, cur CycleView, a CycleAct) error {
	ev := cur.Evidence
	if !ev.Stages.Lists(cycle.Security) {
		return usagef("this project has no security step: add \"security\" after \"review\" in [cycle] steps")
	}
	text := strings.TrimSpace(a.Body)
	meta := map[string]string{"cycle:step": cycle.Security}
	if commit := cmp.Or(a.Commit, ev.Head); commit != "" {
		sha, err := ship.Git(ctx, b.Dir, "rev-parse", "--verify", "--end-of-options", commit+"^{commit}")
		if err != nil {
			return usagef("commit %q: %v", commit, err)
		}
		meta["security:commit"] = sha
	}
	role := func() error {
		return waitsFor(cmp.Or(ev.Stages.Roles[cycle.Security], cycle.Security), ev.People[cycle.Security], ev.Me)
	}
	body := ""
	switch a.Action {
	case "security-finding":
		if !slices.Contains(cycle.Severities, a.Severity) {
			return usagef("severity %q: %s", a.Severity, strings.Join(cycle.Severities, ", "))
		}
		if text == "" {
			return usagef("a finding needs a text: what is wrong, and what it allows")
		}
		if a.Line < 0 || a.Line > 0 && a.Path == "" {
			return usagef("a line needs its file (path), and counts from 1")
		}
		meta["security:severity"] = a.Severity
		if a.Path != "" {
			meta["security:path"] = a.Path
		}
		if a.Line > 0 {
			meta["security:line"] = strconv.Itoa(a.Line)
		}
		body = cycle.FindingText(a.Severity, a.Path, a.Line, text)
	case "settle-finding":
		state := strings.ToLower(a.State)
		if !slices.Contains(cycle.Settled, state) {
			return usagef("state: fixed, accepted or open")
		}
		var f *cycle.Finding
		if w := ev.Security; w != nil {
			if i := slices.IndexFunc(w.Findings, func(f cycle.Finding) bool { return f.ID == a.Comment }); i >= 0 {
				f = &w.Findings[i]
			}
		}
		switch {
		case f == nil:
			return &Error{Class: NotFound, Err: fmt.Errorf("no security finding %q on this issue", a.Comment)}
		case f.State == state:
			return usagef("the finding is %s already", state)
		case state == "accepted":
			// to live with a problem is a decision, as a sign-off is
			if err := role(); err != nil {
				return err
			}
			if err := personOnly(a, ev, "accepts a finding"); err != nil {
				return err
			}
			if text == "" {
				return usagef("a finding is accepted with a reason")
			}
		}
		meta["security:of"], meta["security:state"], meta["security:why"] = f.ID, state, text
		title, _, _ := strings.Cut(f.Text, "\n")
		word := map[string]string{"fixed": "fixed" + at(meta["security:commit"]), "accepted": "accepted", "open": "open again"}[state]
		body = strings.TrimSpace("**Security finding " + word + ":** " + title + "\n\n" + text)
	case "security-look":
		if err := role(); err != nil {
			return err
		}
		if text == "" {
			return usagef("say in one line what you looked at")
		}
		// an agent reads what another one wrote, never its own code
		if a.Agent != "" && slices.ContainsFunc(ev.Commits, func(c cycle.Commit) bool {
			return c.Agent != nil && *c.Agent == (cycle.Agent{Role: a.Agent, Model: a.Model})
		}) {
			return &Error{Class: Forbidden, Err: fmt.Errorf("the agent %s wrote code on this branch: a person or another agent looks for its security problems", cycle.Agent{Role: a.Agent, Model: a.Model})}
		}
		meta["security:look"], body = "1", text
	}
	a.named(meta)
	_, _, err := b.Issues.CommentMeta(ctx, cur.ID, body, meta)
	return err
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

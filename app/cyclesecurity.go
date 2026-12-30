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

// securityHere refuses what the security step records, where the project
// has no such step, and to another machine.
func securityHere(ctx context.Context, ev cycle.Input) error {
	if !ev.Stages.Lists(cycle.Security) {
		return usagef("this project has no security step: add \"security\" after \"review\" in [cycle] steps")
	}
	if elsewhere(ctx) {
		// whatever the board has or this clone keeps: the answer tells neither
		return &Error{Class: Forbidden, Err: errors.New("nothing was recorded: security findings, their answers and looks are recorded on the machine that holds the clone. Do not post it as a comment: everyone could read it")}
	}
	return nil
}

// securityAct does the security step's actions: a finding, what became of
// one, or a look at the branch's head. Each is a comment of the issue, or
// an entry kept in this clone when the board can go where others than the
// team read it (whyNotPrivate): kept then says where and why.
// A request from another machine is refused: it would not see what is kept
// here, and who thinks that a finding is lost types it again, in a public
// place maybe.
func (b *Board) securityAct(ctx context.Context, cur CycleView, a CycleAct) (kept *KeptHere, err error) {
	ev := cur.Evidence
	if err := securityHere(ctx, ev); err != nil {
		return nil, err
	}
	text := strings.TrimSpace(a.Body)
	meta := map[string]string{"cycle:step": cycle.Security}
	if commit := cmp.Or(a.Commit, ev.Head); commit != "" {
		sha, err := ship.Git(ctx, b.Dir, "rev-parse", "--verify", "--end-of-options", commit+"^{commit}")
		if err != nil {
			return nil, usagef("commit %q: %v", commit, err)
		}
		meta["security:commit"] = sha
	}
	role := func() error {
		return waitsFor(cmp.Or(ev.Stages.Roles[cycle.Security], cycle.Security), ev, cycle.Security, ev.Me)
	}
	body := ""
	var here []string // why it is kept in this clone; none for the board
	switch a.Action {
	case "security-finding":
		if !slices.Contains(cycle.Severities, a.Severity) {
			return nil, usagef("severity %q: %s", a.Severity, strings.Join(cycle.Severities, ", "))
		}
		if text == "" {
			return nil, usagef("a finding needs a text: what is wrong, and what it allows")
		}
		if a.Line < 0 || a.Line > 0 && a.Path == "" {
			return nil, usagef("a line needs its file (path), and counts from 1")
		}
		meta["security:severity"] = a.Severity
		if a.Path != "" {
			meta["security:path"] = a.Path
		}
		if a.Line > 0 {
			meta["security:line"] = strconv.Itoa(a.Line)
		}
		body = cycle.FindingText(a.Severity, a.Path, a.Line, text)
		here = b.whyNotPrivate(ctx)
	case "settle-finding":
		state := strings.ToLower(a.State)
		if !slices.Contains(cycle.Settled, state) {
			return nil, usagef("state: fixed, accepted or open")
		}
		var f *cycle.Finding
		if w := ev.Security; w != nil {
			if i := slices.IndexFunc(w.Findings, func(f cycle.Finding) bool { return f.ID == a.Comment }); i >= 0 {
				f = &w.Findings[i]
			}
		}
		switch {
		case f == nil:
			return nil, &Error{Class: NotFound, Err: fmt.Errorf("no security finding %q on this issue", a.Comment)}
		case state == "fixed" && f.Still != "":
			// marked fixed by an agent, and a scan reports it: to believe the
			// agent is a decision, as to accept the finding is
			if err := role(); err != nil {
				return nil, err
			}
			if err := personOnly(a, ev, "confirms that a finding is fixed when a scan still reports it"); err != nil {
				return nil, err
			}
		case f.State == state:
			return nil, usagef("the finding is %s already", state)
		case state == "accepted":
			// to live with a problem is a decision, as a sign-off is
			if err := role(); err != nil {
				return nil, err
			}
			if err := personOnly(a, ev, "accepts a finding"); err != nil {
				return nil, err
			}
			if text == "" {
				return nil, usagef("a finding is accepted with a reason")
			}
		}
		if f.Here { // an answer goes where its finding is
			here = []string{"its finding is only here"}
			last, err := b.lastAnswers(ctx, cur.ID)
			if err != nil {
				return nil, err
			}
			meta[cycle.After] = last(f.ID)
		}
		meta["security:of"], meta["security:state"], meta["security:why"] = f.ID, state, text
		title := firstLine(f.Text)
		if f.Tool != "" { // a file's words, never Markdown
			title = "\n\n" + cycle.Quoted(title)
		}
		word := map[string]string{"fixed": "fixed" + at(meta["security:commit"]), "accepted": "accepted", "open": "open again"}[state]
		body = strings.TrimSpace("**Security finding " + word + ":** " + title + "\n\n" + text)
		body = strings.Replace(body, ":** \n\n", ":**\n\n", 1)
	case "security-look":
		if err := role(); err != nil {
			return nil, err
		}
		if text == "" {
			return nil, usagef("say in one line what you looked at")
		}
		// an agent reads what another one wrote, never its own code
		if a.Agent != "" && slices.ContainsFunc(ev.Commits, func(c cycle.Commit) bool {
			return c.Agent != nil && *c.Agent == (cycle.Agent{Role: a.Agent, Model: a.Model})
		}) {
			return nil, &Error{Class: Forbidden, Err: fmt.Errorf("the agent %s wrote code on this branch: a person or another agent looks for its security problems", cycle.Agent{Role: a.Agent, Model: a.Model})}
		}
		meta["security:look"], body = "1", text
		// its text often says what the findings do: it stays with them
		th, err := b.Issues.Show(ctx, cur.ID)
		if err != nil {
			return nil, err
		}
		n, _, err := b.FindingsOnlyHere(ctx, th)
		if err != nil {
			return nil, err
		}
		if n > 0 {
			here = []string{"the issue has a finding that is only here"}
		}
	}
	a.named(meta)
	if len(here) > 0 {
		return b.keepHere(ctx, cur.ID, body, meta, here)
	}
	_, _, err = b.Issues.CommentMeta(ctx, cur.ID, body, meta)
	return nil, err
}

// KeptHere is where an action kept what it recorded, when that is in this
// clone and not in the board.
type KeptHere struct {
	Path string   `json:"path"`
	Why  []string `json:"why"`  // each reason
	Says string   `json:"says"` // it in words, the terminal's and the page's; the path comes after
	// Place is the private place that has it too; NotSent says why the one
	// there is does not, "" without one.
	Place   string `json:"place,omitempty"`
	NotSent string `json:"not_sent,omitempty"`
}

// sendKept sends what was just kept to the private place, if there is one,
// and says so.
func (b *Board) sendKept(ctx context.Context, k *KeptHere) {
	place, err := b.shareFindings(ctx, "", placeSendWait)
	switch {
	case err != nil:
		k.NotSent = err.Error()
		k.Says += " It goes to the private place once that answers."
	case place != nil:
		k.Place = place.Name
		k.Says = "Kept in this clone and in the private place " + place.Name + ", because " + strings.Join(k.Why, ", and ") + ". Who can read that place sees it."
		if place.Word {
			k.Says += " " + place.wordOnly()
		}
	}
}

// keepHere keeps an entry in this clone, by the person who writes.
func (b *Board) keepHere(ctx context.Context, issue, body string, meta map[string]string, why []string) (*KeptHere, error) {
	if b.Issues.Me == "" {
		return nil, people.ErrNoMe
	}
	s := b.hereFindings()
	if err := s.Add(ctx, issue, findingEntry{ID: newEntryID(), Author: b.Issues.Me, Time: time.Now().UTC().Truncate(time.Second), Body: body, Meta: meta}); err != nil {
		return nil, err
	}
	kept := b.keptHere(issue, why)
	b.sendKept(ctx, kept)
	return kept, nil
}

func (b *Board) keptHere(issue string, why []string) *KeptHere {
	return &KeptHere{Path: b.hereFindings().Where(issue), Why: why,
		Says: "Kept only in this clone, because " + strings.Join(why, ", and ") + ". If the clone is deleted, the finding is lost."}
}

// privateWait is how long the places the board can go to have to say who
// reads them.
var privateWait = 5 * time.Second

// boardPlace is a place the board can go to: a forge, by the name a person
// knows it by, a git remote's or its own.
type boardPlace struct {
	name string
	forge.Table
}

// whyNotPrivate says why others than the team may read a place the board
// can go to, a line for each reason; none when each place answers
// "private". The places are the forges, and on a board that git moves
// (git's own, Markdown files) the git remotes. All are asked at once, now:
// no older answer is kept. Anything but "private" is a reason: public,
// internal, an error, no login, no answer in time, a host that is no forge,
// or no place at all. A PostgreSQL database is a private place itself.
func (b *Board) whyNotPrivate(ctx context.Context) []string {
	ctx, cancel := context.WithTimeout(ctx, privateWait)
	defer cancel()
	var places []boardPlace
	var why []string
	add := func(name string, t forge.Table) {
		if !slices.ContainsFunc(places, func(p boardPlace) bool { return sameProject(p.Table, t) }) {
			places = append(places, boardPlace{name, t})
		}
	}
	moved := true // git moves the board
	switch b.Kernel.Store().(type) {
	case *pg.Store, *forgecopy.Store:
		moved = false
	}
	if moved {
		out, err := gitRun(ctx, b.Dir, "remote")
		remotes := strings.Fields(out)
		stray, serr := b.strayPushes(ctx, remotes)
		if err != nil || serr != nil {
			why = append(why, "the git remotes could not be read")
		}
		for _, k := range stray {
			why = append(why, "git can push to a place that is no named remote: "+k)
		}
		for _, r := range remotes {
			goes := b.pushPlaces(ctx, r)
			if len(goes.folders) > 0 {
				why = append(why, r+" goes to a folder, so nobody can say who reads it")
			}
			if len(goes.odd) > 0 {
				why = append(why, r+" goes to a host that is no forge, so nobody can say who reads it")
			}
			if len(goes.ports) > 0 {
				why = append(why, r+" has a port that no forge in the settings names, so nobody can say who reads it")
			}
			for _, t := range goes.forges {
				add(r, t)
			}
		}
	}
	forges := b.Config.Forges.List
	if b.Config.Forges.Discover {
		var err error
		if forges, err = b.foundForges(ctx, func(string) {}); err != nil {
			why = append(why, "the forges could not be read")
		}
	}
	for _, t := range forges {
		// one whose sync is off counts too: a sync can send there once it is on
		if t.Direction() != "pull" {
			add("the forge "+t.Name, t)
		}
	}
	if _, database := b.Kernel.Store().(*pg.Store); len(places)+len(why) == 0 && !database {
		return []string{"the board has no forge and no git remote, so nobody can say who will read it"}
	}

	type answer struct {
		i   int
		why string
	}
	answers := make(chan answer, len(places)) // what answers past the wait blocks nobody
	open := OpenForge                         // read here: one that begins late runs past the caller, and a test puts it back then
	for i, p := range places {
		go func() { answers <- answer{i, p.why(ctx, open)} }()
	}
	said := make([]string, len(places))
	for i, p := range places {
		said[i] = p.name + " did not answer in time"
	}
	for range places {
		select {
		case a := <-answers:
			if a.why == "" || ctx.Err() == nil { // what the end of the wait cut says so itself
				said[a.i] = a.why
			}
			continue
		case <-ctx.Done():
		}
		break
	}
	for _, s := range said {
		if s != "" {
			why = append(why, s)
		}
	}
	return why
}

// why asks the place who reads it: "" for the team alone.
func (p boardPlace) why(ctx context.Context, open func(context.Context, forge.Table) (forge.Forge, error)) string {
	f, err := open(ctx, p.Table)
	var v forge.Visibility
	if err == nil {
		v, err = f.Visibility(ctx)
	}
	switch {
	case errors.Is(err, forge.ErrNoToken):
		return fmt.Sprintf("%s could not be checked: no login for %s", p.name, p.Host)
	case err != nil:
		return fmt.Sprintf("%s could not be checked: %s", p.name, PlainLine(NoCredentials(err.Error())))
	case v == forge.Private:
		return ""
	case v == forge.Public:
		return p.name + " is public"
	case v == forge.Internal:
		return p.name + " is " + audience(v)
	}
	return p.name + " does not say who can read it"
}

// placeFindings fills where each finding's line is at the head, and who
// found it, for one of a scan.
func (b *Board) placeFindings(ctx context.Context, in cycle.Input) {
	if in.Security == nil {
		return
	}
	for i := range in.Security.Findings {
		f := &in.Security.Findings[i]
		if f.Tool != "" {
			f.Found = "Found by " + f.Tool + ", imported by " + byAgent(f.By, "", f.Agent)
		}
		if f.Line > 0 {
			f.HeadLine, f.Changed = b.lineAt(ctx, CycleThread{Path: f.Path, Side: "new", Line: f.Line, Commit: f.Commit}, in.Head)
		}
	}
}

package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/guilbep/git-board/domain/cycle"
	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/domain/people"
	"github.com/guilbep/git-board/kernel"
)

// Publishing the security findings kept in this clone
// (docs/plans/121-say-what-a-send-writes.md, Publishing): a person reads
// the whole text, says so, and the entries become comments of the issue.
// This is a guard against accidents, not a proof: what runs as the person
// can read the file too.

// ErrAgentPublishes refuses a publish by an agent.
var ErrAgentPublishes error = &Error{Class: Forbidden, Err: errors.New("a person publishes a security finding, never an agent")}

// PublishWord is what a person types in the terminal to publish.
const PublishWord = "publish"

// Publishing is what one yes publishes, in words: the terminal prints
// them, the page shows them.
type Publishing struct {
	Finding  string         `json:"finding,omitempty"` // the finding's id; "" for all of the issue's
	Question string         `json:"question"`
	Open     bool           `json:"open,omitempty"` // one is not fixed yet: the first warning says so
	Warnings []string       `json:"warnings"`       // each a sentence, the worst first
	Entries  []PublishEntry `json:"entries"`        // the texts, whole
	Shown    string         `json:"shown"`          // names these entries: the yes is for them alone

	ids   []string // the entries kept here
	marks []string // the board's comments
}

// PublishEntry is one comment to be: who wrote it, when, and its text as
// everyone will read it.
type PublishEntry struct {
	By   string    `json:"by"`
	At   time.Time `json:"at"`
	Text string    `json:"text"`
	Also []string  `json:"also,omitempty"` // what its metadata tells besides, "key: value"
}

// quietMeta are the keys of an entry that tell nothing its text or its
// head does not.
var quietMeta = []string{"cycle:step", "security:commit", "security:severity", "security:of", "security:state", "security:look", cycle.AgentRole, cycle.AgentModel}

// alsoSays are the entry's metadata that its text does not have: they are
// published with it.
func alsoSays(e issues.Event) []string {
	var out []string
	for _, k := range slices.Sorted(maps.Keys(e.Meta)) {
		if v := e.Meta[k]; !slices.Contains(quietMeta, k) && !strings.Contains(e.Body, v) {
			out = append(out, k+": "+v)
		}
	}
	return out
}

// publishable are the ways to publish the issue's findings that are only in
// this clone, with board those of the board that nobody published too: each
// finding with its answers, and all of them when that is more than the one.
// None without any, or for another machine.
func (b *Board) publishable(ctx context.Context, th issues.Thread, in cycle.Input, board bool) ([]Publishing, error) {
	if in.Security == nil || elsewhere(ctx) {
		return nil, nil
	}
	var waits []issues.Event
	inBoard := map[string]bool{}
	if board {
		inBoard = cycle.Unpublished(th.Events)
		for _, e := range th.Events {
			if inBoard[e.ID] {
				waits = append(waits, e)
			}
		}
	}
	waiting := func(f cycle.Finding) bool { return f.Here || inBoard[f.ID] }
	if !slices.ContainsFunc(in.Security.Findings, waiting) {
		return nil, nil
	}
	here, err := b.OnlyHere(ctx, th)
	if err != nil {
		return nil, err
	}
	waits = append(waits, here...)
	var out []Publishing
	for _, f := range in.Security.Findings {
		if waiting(f) {
			out = append(out, publishing(waits, inBoard, in.Security.Findings, f.ID))
		}
	}
	if len(out) > 1 {
		out = append(out, publishing(waits, inBoard, in.Security.Findings, ""))
	}
	return out, nil
}

// publishing is what publishing finding, or all with "", takes of the
// entries that wait: those kept here, and those in the board (inBoard). The looks go with the last finding: until then their text
// may tell of the others.
func publishing(here []issues.Event, inBoard map[string]bool, findings []cycle.Finding, finding string) Publishing {
	p := Publishing{Finding: finding}
	last := !slices.ContainsFunc(here, func(e issues.Event) bool {
		return e.Meta["security:severity"] != "" && finding != "" && e.ID != finding
	})
	h := sha256.New()
	n, open := 0, 0
	for _, e := range here {
		if !last && e.ID != finding && e.Meta["security:of"] != finding {
			continue
		}
		if e.Meta["security:severity"] != "" {
			n++
			if i := slices.IndexFunc(findings, func(f cycle.Finding) bool { return f.ID == e.ID }); i >= 0 && findings[i].State == "open" {
				open++
			}
		}
		by := byAgent(e.Author.Login, e.Author.Name, cycle.AgentOf(e.Meta))
		also := alsoSays(e)
		p.Entries = append(p.Entries, PublishEntry{By: by, At: e.At, Text: e.Body, Also: also})
		if inBoard[e.ID] {
			p.marks = append(p.marks, e.ID)
		} else {
			p.ids = append(p.ids, e.ID)
		}
		fmt.Fprintf(h, "%s\n%q\n%q\n", e.ID, e.Body, also)
	}
	p.Shown = hex.EncodeToString(h.Sum(nil))
	p.Question = "Publish this security finding?"
	if n > 1 {
		p.Question = fmt.Sprintf("Publish these %d security findings?", n)
	}
	p.Open = open > 0
	switch {
	case open == 1 && n == 1:
		p.Warnings = append(p.Warnings, "This problem is not fixed yet. Publishing tells everyone.")
	case open == 1:
		p.Warnings = append(p.Warnings, "1 of these problems is not fixed yet. Publishing tells everyone.")
	case open > 1:
		p.Warnings = append(p.Warnings, fmt.Sprintf("%d of these problems are not fixed yet. Publishing tells everyone.", open))
	}
	what := "The text below becomes comments of the issue. The next push or sync sends them to everyone who can read the board."
	switch {
	case len(p.ids) == 1 && len(p.marks) == 0:
		what = "The text below becomes a comment of the issue. The next push or sync sends it to everyone who can read the board."
	case len(p.ids) == 0:
		what = "The text below is in the board already. The next sync sends it to the forges too, to everyone who can read it there."
	}
	p.Warnings = append(p.Warnings, what,
		"It cannot be undone. A comment that you delete later stays in the board's history, and on the forge.")
	return p
}

// byAgent is who wrote an entry: a person, or an agent for one.
func byAgent(login, name string, a *cycle.Agent) string {
	by := login
	if by == "" {
		by = name
	}
	if a == nil {
		return by
	}
	return "the " + a.Role + " agent" + strings.TrimPrefix(a.String(), a.Role) + ", for " + by
}

// Lines are what a person reads before the question, texts whole.
func (p Publishing) Lines() []string {
	out := slices.Clone(p.Warnings)
	for _, e := range p.Entries {
		out = append(out, "", "--- "+PlainLine(e.By)+", "+e.At.Local().Format("2006-01-02 15:04"))
		for l := range strings.SplitSeq(e.Text, "\n") {
			out = append(out, plainText(l))
		}
		for _, l := range e.Also {
			out = append(out, PlainLine(l))
		}
	}
	return append(out, "", p.Question)
}

// plainText is a line of a text without what could redraw the terminal
// around the question, its spaces kept.
func plainText(l string) string {
	indent := l[:len(l)-len(strings.TrimLeft(l, " \t"))]
	return strings.ReplaceAll(indent, "\t", "    ") + PlainLine(l)
}

// WhatToPublish is what a publish-findings of finding, or of all with "",
// would publish.
func (b *Board) WhatToPublish(ctx context.Context, name, finding string) (Publishing, error) {
	ps, err := b.toPublish(ctx, name, finding)
	if err != nil {
		return Publishing{}, err
	}
	return ps[0], nil
}

// toPublish are the ways to publish finding, or all with "": with the
// board's own first, as the terminal shows them, then what the page shows.
func (b *Board) toPublish(ctx context.Context, name, finding string) (out []Publishing, err error) {
	th, err := b.Issues.Show(ctx, name)
	if err != nil {
		return nil, err
	}
	v, err := b.Cycle(ctx, th.ID, "")
	if err != nil {
		return nil, err
	}
	all, err := b.publishable(ctx, th, v.Evidence, true)
	if err != nil {
		return nil, err
	}
	for _, ps := range [][]Publishing{all, v.Publish} {
		for _, p := range ps {
			if p.Finding == finding || finding == "" && len(ps) == 1 {
				out = append(out, p)
			}
		}
	}
	switch {
	case len(out) > 0:
		return out, nil
	case finding != "":
		return nil, &Error{Class: NotFound, Err: fmt.Errorf("no security finding %q that waits to be published", finding)}
	}
	return nil, usagef("no security finding of this issue waits to be published: nothing to publish")
}

// publishFindings makes the entries a person read comments of the issue,
// with the author and the date each has, and marks those the board has. The board is written first and the
// clone after: a crash in between leaves them in both, where they count
// once, and the next publish ends it.
func (b *Board) publishFindings(ctx context.Context, a CycleAct) (CycleView, error) {
	if elsewhere(ctx) {
		return CycleView{}, &Error{Class: Forbidden, Err: errors.New("security findings are published on the machine that holds the clone")}
	}
	if a.Agent != "" || a.Model != "" {
		return CycleView{}, ErrAgentPublishes
	}
	th, err := b.Issues.Show(ctx, a.Name)
	if err != nil {
		return CycleView{}, err
	}
	if err := b.dropPublished(ctx, th); err != nil {
		return CycleView{}, err
	}
	ps, err := b.toPublish(ctx, th.ID, a.Comment)
	if err != nil {
		return CycleView{}, err
	}
	if a.Shown == "" {
		return CycleView{}, usagef("read what this publishes first: git board cycle %s publish-findings, in a terminal", th.ID[:7])
	}
	i := slices.IndexFunc(ps, func(p Publishing) bool { return p.Shown == a.Shown })
	if i < 0 {
		return CycleView{}, &Error{Class: Changed, Code: "changed", Err: errors.New("the findings changed since you read them, and nothing was published: read them again")}
	}
	p := ps[i]
	entries, err := b.hereFindings().Read(ctx, th.ID)
	if err != nil {
		return CycleView{}, err
	}
	var past []issues.Past
	for _, e := range entries {
		if !slices.Contains(p.ids, e.ID) {
			continue
		}
		meta := maps.Clone(e.Meta)
		meta["security:id"], meta["security:published"] = e.ID, string(b.Issues.Me)
		past = append(past, issues.Past{Author: e.Author, At: e.Time, Body: e.Body, Meta: meta})
	}
	if b.Issues.Me == "" {
		return CycleView{}, people.ErrNoMe
	}
	if len(past) != len(p.ids) {
		return CycleView{}, &Error{Class: Changed, Code: "changed", Err: errors.New("the findings changed since you read them, and nothing was published: read them again")}
	}
	if err := b.Issues.AddPast(ctx, th.ID, past, samePast); err != nil {
		return CycleView{}, err
	}
	for _, id := range p.marks {
		if err := b.Issues.SetTextMeta(ctx, th.ID, kernel.OpID(id), map[string]string{"security:published": string(b.Issues.Me)}); err != nil {
			return CycleView{}, err
		}
	}
	if err := b.hereFindings().Take(ctx, th.ID, p.ids...); err != nil {
		return CycleView{}, fmt.Errorf("the findings are published, and still in this clone too: %w", err)
	}
	return b.Cycle(ctx, th.ID, a.Me)
}

// samePast says the board has the comment already (cycle.SamePublished).
func samePast(p issues.Past, c issues.Comment) bool {
	return cycle.SamePublished(
		issues.Event{Author: people.Who{ID: c.Author}, Body: c.Body, Meta: c.Meta, Pulled: c.Origin != nil},
		issues.Event{ID: p.Meta["security:id"], Author: people.Who{ID: p.Author}, Body: p.Body, Meta: p.Meta})
}

// dropPublished takes out of this clone the entries the board has, each the
// same: what a publish that was cut left.
func (b *Board) dropPublished(ctx context.Context, th issues.Thread) error {
	entries, err := b.hereFindings().Read(ctx, th.ID)
	if err != nil {
		return err
	}
	only, err := b.OnlyHere(ctx, th)
	if err != nil {
		return err
	}
	var ids []string
	for _, e := range entries {
		if !slices.ContainsFunc(only, func(o issues.Event) bool { return o.ID == e.ID }) {
			ids = append(ids, e.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	return b.hereFindings().Take(ctx, th.ID, ids...)
}

package app

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/domain/people"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/fake"
	"github.com/guilbep/git-board/kernel"
)

// twoKept is an issue with two findings that are only here, the first one
// Bob's, from last year, with an answer of an agent of Bob's; and a look.
func twoKept(t *testing.T) (b *Board, issue string, one, two findingEntry) {
	t.Helper()
	ctx := t.Context()
	_, b, issue, head := secured(t)
	me := b.Issues.Me
	bob, err := b.People.New(ctx, "Bob", "bob@example.com")
	if err != nil {
		t.Fatal(err)
	}
	then := time.Date(2025, 3, 4, 5, 6, 7, 0, time.UTC)
	one, two = anEntry("high", "The name goes to the shell.\n\n    run(name)"), anEntry("low", "A long wait.")
	one.Author, one.Time, one.Meta["sarif:rule"] = bob.ID, then, "go/exec"
	two.Author, two.Time = me, then.Add(time.Hour)
	answer := findingEntry{ID: newEntryID(), Author: bob.ID, Time: then.Add(time.Minute), Body: "**Security finding fixed:** The name", Meta: map[string]string{"security:of": one.ID, "security:state": "fixed", "agent:role": "coder"}}
	look := findingEntry{ID: newEntryID(), Author: me, Time: then.Add(2 * time.Hour), Body: "Read a.go: the shell.", Meta: map[string]string{"security:look": "1", "security:commit": head}}
	if err := b.hereFindings().Add(ctx, issue, one, answer, two, look); err != nil {
		t.Fatal(err)
	}
	return b, issue, one, two
}

func publishedOf(t *testing.T, b *Board, issue string) (out []issues.Event) {
	t.Helper()
	th, err := b.Issues.Show(t.Context(), issue)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range th.Events {
		if e.Meta["security:published"] != "" {
			out = append(out, e)
		}
	}
	return out
}

// One finding is published with its answers, then the last with the looks:
// each comment has its author, its date and its id, and the cycle reads as
// before. What the person did not read is refused, and so are an agent and
// another machine.
func TestPublishFindings(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	b, id, one, two := twoKept(t)
	v, err := b.Cycle(ctx, id, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Publish) != 3 || v.Publish[0].Finding != one.ID || v.Publish[2].Finding != "" || len(v.Publish[0].Entries) != 2 || len(v.Publish[1].Entries) != 1 || len(v.Publish[2].Entries) != 4 {
		t.Fatalf("what can be published: %+v", v.Publish)
	}
	p := v.Publish[0]
	text := strings.Join(p.Lines(), "\n")
	for _, has := range []string{"It cannot be undone.", "--- Bob, ", "The name goes to the shell.\n\n    run(name)\nsarif:rule: go/exec\n", "--- the coder agent, for Bob, ", "Publish this security finding?"} {
		if !strings.Contains(text, has) {
			t.Errorf("no %q in\n%s", has, text)
		}
	}
	if strings.Contains(text, "not fixed yet") || strings.Contains(text, "A long wait") || strings.Contains(text, "Read a.go") {
		t.Errorf("a fixed one, alone:\n%s", text)
	}
	if !strings.Contains(text, "becomes comments of the issue. The next push or sync sends them") || !strings.Contains(strings.Join(v.Publish[1].Warnings, "\n"), "becomes a comment of the issue. The next push or sync sends it ") {
		t.Errorf("two entries, then one:\n%s\n%q", text, v.Publish[1].Warnings)
	}
	if w := v.Publish[1].Warnings[0]; w != "This problem is not fixed yet. Publishing tells everyone." {
		t.Errorf("an open one: %s", w)
	}
	if w := v.Publish[2].Warnings[0]; w != "1 of these problems is not fixed yet. Publishing tells everyone." || v.Publish[2].Question != "Publish these 2 security findings?" {
		t.Errorf("all: %s, %s", w, v.Publish[2].Question)
	}

	act := CycleAct{Name: id, Action: "publish-findings", Comment: one.ID, Shown: p.Shown}
	for why, change := range map[string]func(*CycleAct){
		"never an agent": func(a *CycleAct) { a.Agent = "coder" }, "read what this": func(a *CycleAct) { a.Shown = "" },
		"changed since you read": func(a *CycleAct) { a.Shown = v.Publish[1].Shown }, "no security finding": func(a *CycleAct) { a.Comment = newEntryID() },
	} {
		a := act
		change(&a)
		if _, err := b.Act(ctx, a); err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("%s: %v", why, err)
		}
	}
	if _, err := b.Act(Elsewhere(ctx), act); err == nil || Classify(err) != Forbidden {
		t.Errorf("from another machine: %v", err)
	}
	if n := len(publishedOf(t, b, id)); n != 0 {
		t.Fatalf("refused, and %d published", n)
	}

	before := v.Evidence.Security.Findings
	if v, err = b.Act(ctx, act); err != nil {
		t.Fatal(err)
	}
	got := publishedOf(t, b, id)
	if len(got) != 2 || got[0].Author.Name != "Bob" || !got[0].At.Equal(one.Time) || got[0].Body != one.Body || got[0].Meta["security:id"] != one.ID || got[0].Meta["sarif:rule"] != "go/exec" || got[0].Meta["security:published"] != string(b.Issues.Me) {
		t.Fatalf("published: %+v", got)
	}
	fs := v.Evidence.Security.Findings
	if len(fs) != 2 || fs[0].ID != one.ID || fs[0].Here || fs[0].State != "fixed" || fs[0].By != before[0].By || !fs[0].At.Equal(before[0].At) || !fs[1].Here || len(entriesOf(t, b.hereFindings(), id)) != 2 {
		t.Errorf("the cycle after it: %+v", fs)
	}
	// an answer goes to the board now, by the id it always had
	if v, err = b.Act(ctx, CycleAct{Name: id, Action: "settle-finding", Comment: one.ID, State: "open"}); err != nil || v.KeptHere != nil || v.Evidence.Security.Findings[0].State != "open" {
		t.Errorf("an answer after it: %+v, %v", v.Evidence.Security, err)
	}

	// the last one takes the look with it, and the file goes
	if len(v.Publish) != 1 || v.Publish[0].Finding != two.ID || len(v.Publish[0].Entries) != 2 {
		t.Fatalf("the last: %+v", v.Publish)
	}
	if v, err = b.Act(ctx, CycleAct{Name: id, Action: "publish-findings", Shown: v.Publish[0].Shown}); err != nil || v.Publish != nil {
		t.Fatalf("the last: %+v, %v", v.Publish, err)
	}
	if n := len(publishedOf(t, b, id)); n != 4 || entriesOf(t, b.hereFindings(), id) != nil {
		t.Errorf("%d published", n)
	}
	if _, err := b.Act(ctx, CycleAct{Name: id, Action: "publish-findings", Shown: "x"}); err == nil || !strings.Contains(err.Error(), "nothing to publish") {
		t.Errorf("none left: %v", err)
	}
}

// A crash between the two writes leaves the entries in both places: they
// count once, and the next publish adds nothing and ends it. What changed
// since the person read is not published. A comment that only took a
// finding's id neither stands for it nor hides it, before and after.
func TestPublishCutInBetween(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	b, id, one, two := twoKept(t)
	entries := entriesOf(t, b.hereFindings(), id)
	what := func() Publishing {
		t.Helper()
		p, err := b.WhatToPublish(ctx, id, "")
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	act := CycleAct{Name: id, Action: "publish-findings", Shown: what().Shown}
	late := keepHere(t, b, id, findingEntry{ID: newEntryID(), Time: two.Time, Body: "Not so long.", Meta: map[string]string{"security:of": two.ID, "security:state": "accepted"}})
	if _, err := b.Act(ctx, act); err == nil || Code(err) != "changed" || len(publishedOf(t, b, id)) != 0 {
		t.Fatalf("an answer came in between: %v", err)
	}
	if err := b.hereFindings().Take(ctx, id, late.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := b.Issues.CommentMeta(ctx, id, "Nothing.", map[string]string{"security:severity": "low", "security:id": one.ID}); err != nil {
		t.Fatal(err)
	}
	v, err := b.Act(ctx, act)
	if err != nil {
		t.Fatal(err)
	}
	high := 0
	for _, f := range v.Evidence.Security.Findings {
		if f.Severity == "high" && f.Text == "The name goes to the shell.\n\n    run(name)" {
			high++
		}
	}
	if len(v.Evidence.Security.Findings) != 3 || high != 1 || len(publishedOf(t, b, id)) != 4 {
		t.Errorf("beside the one that took its id: %+v", v.Evidence.Security.Findings)
	}
	if err := b.hereFindings().Add(ctx, id, entries...); err != nil { // as the crash left them
		t.Fatal(err)
	}
	if v, err = b.Cycle(ctx, id, ""); err != nil || len(v.Evidence.Security.Findings) != 3 || v.Publish != nil {
		t.Fatalf("in both: %+v, %v", v.Evidence.Security, err)
	}
	if st, err := b.State(ctx); err != nil || st.Findings != nil {
		t.Errorf("the state: %+v, %v", st.Findings, err)
	}
	if _, err := b.Act(ctx, act); err == nil || !strings.Contains(err.Error(), "nothing to publish") {
		t.Errorf("published again: %v", err)
	}
	if n := len(publishedOf(t, b, id)); n != 4 || entriesOf(t, b.hereFindings(), id) != nil {
		t.Errorf("%d published, %v left", n, entriesOf(t, b.hereFindings(), id))
	}
}

// Two that publish at once write each comment once: the second finds the
// board's.
func TestAddPastOnce(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	_, b, _ := cycleBoard(t)
	is, err := b.Issues.New(ctx, issues.NewReq{Title: "One"})
	if err != nil {
		t.Fatal(err)
	}
	e := anEntry("low", "x")
	p := issues.Past{Author: b.Issues.Me, At: e.Time, Body: e.Body, Meta: map[string]string{"security:id": e.ID, "security:severity": "low", "security:published": "a"}}
	for range 2 {
		if err := b.Issues.AddPast(ctx, is.ID, []issues.Past{p}, samePast); err != nil {
			t.Fatal(err)
		}
	}
	if got := publishedOf(t, b, is.ID); len(got) != 1 || got[0].Author.ID != kernel.ID(b.Issues.Me) {
		t.Errorf("%+v", got)
	}
}

// The next summary shows what was published, with a warning where others
// read it, and the send posts it.
func TestThePublishedAreInTheSummary(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	b, id, _, _ := twoKept(t)
	f := fake.New("github.com/o/r")
	f.SetVisibility(forge.Public)
	run := func(s *Sending, dry bool) {
		t.Helper()
		if _, err := b.SyncForges(ctx, WaySync, ForgeRun{Forges: []NamedForge{{Name: "gh", Kind: "github", Project: "o/r", Forge: f}}, AllowCreate: true, DryRun: dry, Sending: s}); err != nil {
			t.Fatal(err)
		}
	}
	run(nil, false)
	s := NewSending()
	if run(s, true); !s.Nothing() {
		t.Fatalf("not published, and it goes: %+v", s.Words())
	}
	p, err := b.WhatToPublish(ctx, id, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.Act(ctx, CycleAct{Name: id, Action: "publish-findings", Shown: p.Shown}); err != nil {
		t.Fatal(err)
	}
	s = NewSending()
	run(s, true)
	if got := strings.Join(s.Lines(), "\n"); !strings.Contains(got, "4 comments posted\n    2 security findings among them: everyone who can read it there will read what is wrong") {
		t.Errorf("the summary:\n%s", got)
	}
	n := len(f.Writes())
	if run(s, false); len(f.Writes()) != n+4 {
		t.Errorf("%d sent", len(f.Writes())-n)
	}
}

// The board is written first: when that fails, or nobody writes, the
// findings are still in this clone, all of them, and none is in the board.
func TestPublishThatFailsLosesNothing(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	b, id, _, _ := twoKept(t)
	p, err := b.WhatToPublish(ctx, id, "")
	if err != nil {
		t.Fatal(err)
	}
	act := CycleAct{Name: id, Action: "publish-findings", Shown: p.Shown}
	same := func(why string) {
		t.Helper()
		if n, kept := len(publishedOf(t, b, id)), len(entriesOf(t, b.hereFindings(), id)); n != 0 || kept != 4 {
			t.Errorf("%s: %d published, %d kept", why, n, kept)
		}
	}
	me := b.Issues.Me
	b.Issues.Me = ""
	if _, err := b.Act(ctx, act); !errors.Is(err, people.ErrNoMe) {
		t.Errorf("nobody writes: %v", err)
	}
	b.Issues.Me = me
	same("nobody writes")
	full := errors.New("the disk is full")
	b.Issues.Writing = func(context.Context) (context.Context, func(), error) { return nil, nil, full }
	if _, err := b.Act(ctx, act); !errors.Is(err, full) {
		t.Errorf("a board that does not write: %v", err)
	}
	b.Issues.Writing = nil
	same("a board that does not write")
	if _, err := b.Act(ctx, act); err != nil || len(publishedOf(t, b, id)) != 4 {
		t.Errorf("then again: %v", err)
	}
}

// The yes is for what was shown: another text, other metadata or another
// entry is another Shown. What the terminal prints cannot redraw it.
func TestShownIsTheExactText(t *testing.T) {
	t.Parallel()
	entry := func(id, body, rule string) []issues.Event {
		return []issues.Event{{Kind: "comment", ID: id, Body: body, Meta: map[string]string{"security:severity": "low", "sarif:rule": rule}}}
	}
	shown := func(es []issues.Event) string { return publishing(es, nil, nil, "").Shown }
	by := func(es []issues.Event, login string, at time.Time) []issues.Event {
		es[0].Author.Login, es[0].At = login, at
		return es
	}
	was := shown(entry("a", "one\n  two", "r1"))
	for why, es := range map[string][]issues.Event{"the text": entry("a", "one\n two", "r1"), "the metadata": entry("a", "one\n  two", "r2"), "the entry": entry("b", "one\n  two", "r1"),
		"the author": by(entry("a", "one\n  two", "r1"), "ann", time.Time{}), "the date": by(entry("a", "one\n  two", "r1"), "", time.Unix(9, 0))} {
		if shown(es) == was {
			t.Errorf("%s changed, and the yes still holds", why)
		}
	}
	lines := strings.Join(publishing(entry("a", "one\x1b[2J\r\u202e\n  two", "r\x1b[1A"), nil, nil, "").Lines(), "\n")
	if strings.ContainsAny(lines, "\x1b\r\u202e") || !strings.Contains(lines, "\n  two\n") {
		t.Errorf("printed: %q", lines)
	}
	const removed = "were removed from what you read here. They are published too."
	if plain := strings.Join(publishing(entry("a", "one\n\ttwo é", "r1"), nil, nil, "").Lines(), "\n"); !strings.Contains(lines, removed) || strings.Contains(plain, removed) {
		t.Errorf("what was removed, said or not:\n%s\n%s", lines, plain)
	}
}

// Undo never takes a published finding away: its file is gone, so an open
// high one would vanish and the merge would go. An answer to it too.
func TestUndoKeepsWhatIsPublished(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	b, id, _, _ := twoKept(t)
	p, err := b.WhatToPublish(ctx, id, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.Act(ctx, CycleAct{Name: id, Action: "publish-findings", Shown: p.Shown}); err != nil {
		t.Fatal(err)
	}
	for _, force := range []bool{false, true} {
		if _, err := b.Issues.Undo(ctx, id, force); !errors.Is(err, issues.ErrCantUndo) || !strings.Contains(err.Error(), "published security finding") {
			t.Errorf("force %v: %v", force, err)
		}
	}
	if n := len(publishedOf(t, b, id)); n != 4 {
		t.Errorf("%d of 4 are left", n)
	}
}

// An answer that got here while its finding was published, and a look, are
// not stuck: they are counted, said, and can be published.
func TestPublishALateAnswer(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	b, id, one, two := twoKept(t)
	publish := func(finding string) CycleView {
		t.Helper()
		p, err := b.WhatToPublish(ctx, id, finding)
		if err != nil {
			t.Fatal(err)
		}
		v, err := b.Act(ctx, CycleAct{Name: id, Action: "publish-findings", Comment: finding, Shown: p.Shown})
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	publish("")
	note := func(body string, meta map[string]string) {
		keepHere(t, b, id, findingEntry{ID: newEntryID(), Time: time.Now().UTC().Truncate(time.Second), Body: body, Meta: meta})
	}
	note("Fixed one.", map[string]string{"security:of": one.ID, "security:state": "accepted"})
	note("Fixed two.", map[string]string{"security:of": two.ID, "security:state": "fixed"})
	st, err := b.State(ctx)
	if err != nil || len(st.Findings) != 1 || st.Findings[0].Findings != 0 || st.Findings[0].Notes != 2 {
		t.Errorf("the state: %+v, %v", st.Findings, err)
	}
	v, err := b.Cycle(ctx, id, "")
	if err != nil || len(v.Publish) != 3 || v.Publish[0].Finding != one.ID || len(v.Publish[0].Entries) != 1 || !v.Evidence.Security.Findings[0].AnswerHere {
		t.Fatalf("%+v, %v", v.Publish, err)
	}
	if p := v.Publish[0]; p.Question != "Publish this comment about a security finding?" || p.Open {
		t.Errorf("asked: %+v", p)
	}
	if v = publish(one.ID); len(v.Publish) != 1 || v.Publish[0].Finding != two.ID || v.Evidence.Security.Findings[0].AnswerHere {
		t.Fatalf("one of them: %+v", v.Publish)
	}
	if v = publish(""); v.Publish != nil {
		t.Fatalf("both: %+v", v.Publish)
	}
	note("I read it again.", map[string]string{"security:look": "1"})
	if v, err = b.Cycle(ctx, id, ""); err != nil || len(v.Publish) != 1 || v.Publish[0].Finding != "" || len(v.Publish[0].Entries) != 1 {
		t.Fatalf("a look alone: %+v, %v", v.Publish, err)
	}
	publish("")
	if st, err := b.State(ctx); err != nil || st.Findings != nil {
		t.Errorf("the state after it: %+v, %v", st.Findings, err)
	}
}

package app

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/guilbep/git-board/domain/cycle"
	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/domain/issues/issuesync"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/fake"
)

// boardFinding is an issue whose board has a finding, an answer to it and a
// look, as an older git-board wrote them, and a plain comment.
func boardFinding(t *testing.T, b *Board) *issuesync.Issue {
	t.Helper()
	me := string(b.Issues.Me)
	is := newIssue(t, b, issuesync.NewCreate(me, "Safe", "text"), issuesync.NewComment(me, "a plain one"),
		issuesync.NewCommentMeta(me, "**Security finding, high**\n\nSECRET hole", map[string]string{"security:severity": "high"}))
	return doIssue(t, b, is.ID,
		issuesync.NewCommentMeta(me, "**Security finding fixed:** SECRET hole", map[string]string{"security:of": is.Comments[1].ID, "security:state": "fixed"}),
		issuesync.NewCommentMeta(me, "I read the SECRET part.", map[string]string{"security:look": "1"}))
}

func onForge(f *fake.Forge) (out string) {
	for _, is := range f.All() {
		for _, c := range is.Comments {
			out += c.Body + "\n"
		}
	}
	return out
}

// A sync takes no finding of the board, no answer and no look to a forge
// that others than the team read, until a person published them: in the
// check and in the run, asked or not. The rest goes, and what waits is
// counted apart from what is newer.
func TestSyncHoldsBoardFindings(t *testing.T) {
	t.Parallel()
	for _, vis := range []forge.Visibility{forge.Public, forge.Internal, forge.Private} {
		for _, asked := range []bool{true, false} {
			b := sendingBoard(t)
			is := boardFinding(t, b)
			f := fake.New("example.com/p")
			f.SetVisibility(vis)
			var told []string
			run := ForgeRun{Forges: []NamedForge{{Name: "p", Kind: "github", Project: "o/r", Forge: f}}, AllowCreate: true,
				See: func(e SyncEvent) {
					if e.What == "findings" {
						told = append(told, e.Text(false, ""))
					}
				}}
			held := vis != forge.Private
			if asked {
				s := checked(t, b, run)
				lines := strings.Join(append(s.Lines(), s.Details()...), "\n")
				if strings.Contains(lines, "SECRET") == held || strings.Contains(lines, "1 security finding in the board waits: this does not send them") != held {
					t.Errorf("%s: the summary:\n%s", vis, lines)
				}
				run.Sending = s
				told = nil
			}
			syncRun(t, b, run)
			if got := onForge(f); strings.Contains(got, "SECRET") == held || !strings.Contains(got, "a plain one") {
				t.Errorf("%s, asked %v: the forge has %q", vis, asked, got)
			}
			if !held {
				if len(told) != 0 {
					t.Errorf("private: %q", told)
				}
				continue
			}
			want := "1 security finding in the board waits: p is " + audience(vis) + ". publish-findings on the issue sends them, once a person read them: " + is.ID[:7]
			if !slices.Equal(told, []string{want}) {
				t.Errorf("told %q, want %q", told, want)
			}
			if asked && (run.Sending.Waiting() != 0 || len(EndWords(run.Sending, nil)) != 0) {
				t.Errorf("counted as newer: %d, %q", run.Sending.Waiting(), EndWords(run.Sending, nil))
			}
			// the next check has nothing to ask, and says it still
			if s := checked(t, b, run); !s.Nothing() || len(told) != 2 {
				t.Errorf("again: nothing %v, told %q", s.Nothing(), told)
			}
			// a change of a comment that waits waits too
			doIssue(t, b, is.ID, issuesync.EditText(string(b.Issues.Me), is.Comments[1].ID, "SECRET, with more"))
			run.Sending = nil
			syncRun(t, b, run)
			if strings.Contains(onForge(f), "SECRET") {
				t.Errorf("%s: an edit went", vis)
			}
		}
	}
}

// A finding of the board that the forge has already, from before: its new
// text waits, as the finding does.
func TestSyncHoldsTheEditOfASentFinding(t *testing.T) {
	t.Parallel()
	b := sendingBoard(t)
	is := boardFinding(t, b)
	f := fake.New("example.com/p")
	f.SetVisibility(forge.Private)
	run := ForgeRun{Forges: []NamedForge{{Name: "p", Forge: f}}, AllowCreate: true}
	syncRun(t, b, run)
	f.SetVisibility(forge.Public)
	doIssue(t, b, is.ID, issuesync.EditText(string(b.Issues.Me), is.Comments[1].ID, "MORE of it"))
	syncRun(t, b, run)
	if strings.Contains(onForge(f), "MORE") {
		t.Error("the edit went to a public forge")
	}
}

// publish-findings on the issue marks the findings the board has, with
// their answers and looks, and the next sync sends them. The page is
// offered none of them.
func TestPublishBoardFindings(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	b, id, _, _ := twoKept(t)
	_, _, err := b.Issues.CommentMeta(ctx, id, "**Security finding, low**\n\nOLD hole", map[string]string{"security:severity": "low"})
	if err != nil {
		t.Fatal(err)
	}
	v, err := b.Cycle(ctx, id, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Publish) != 3 {
		t.Fatalf("the page: %d ways", len(v.Publish))
	}
	var inBoard string
	for _, f := range v.Evidence.Security.Findings {
		if !f.Here {
			inBoard = f.ID
		}
	}
	p, err := b.WhatToPublish(ctx, id, inBoard)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Join(p.Lines(), "\n")
	if !strings.Contains(text, "OLD hole") || !strings.Contains(text, "in the board already") || strings.Contains(text, "shell") || !p.Open {
		t.Errorf("the board's one:\n%s", text)
	}
	if _, err := b.Act(ctx, CycleAct{Name: id, Action: "publish-findings", Comment: inBoard, Shown: p.Shown}); err != nil {
		t.Fatal(err)
	}
	if got := publishedOf(t, b, id); len(got) != 1 || got[0].ID != inBoard {
		t.Fatalf("published: %+v", got)
	}
	if _, err := b.WhatToPublish(ctx, id, inBoard); err == nil || !strings.Contains(err.Error(), "waits to be published") {
		t.Errorf("twice: %v", err)
	}
	// what the page shows, all that is here, is a yes of its own while the
	// board has another one
	if _, _, err := b.Issues.CommentMeta(ctx, id, "**Security finding, low**\n\nOLDER hole", map[string]string{"security:severity": "low"}); err != nil {
		t.Fatal(err)
	}
	if v, err = b.Cycle(ctx, id, ""); err != nil {
		t.Fatal(err)
	}
	all, err := b.WhatToPublish(ctx, id, "")
	page := v.Publish[len(v.Publish)-1]
	if err != nil || all.Shown == page.Shown || len(all.Entries) != len(page.Entries)+2 { // the look secured made in the board waits with it
		t.Fatalf("all, %d entries, and the page's %d: %v", len(all.Entries), len(page.Entries), err)
	}
	if _, err := b.Act(ctx, CycleAct{Name: id, Action: "publish-findings", Shown: page.Shown}); err != nil {
		t.Fatal(err)
	}
	for _, e := range publishedOf(t, b, id) {
		if strings.Contains(e.Body, "OLDER") {
			t.Error("published what the page did not show")
		}
	}
	if all, err = b.WhatToPublish(ctx, id, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Act(ctx, CycleAct{Name: id, Action: "publish-findings", Shown: all.Shown}); err != nil {
		t.Fatal(err)
	}
	f := fake.New("example.com/p")
	f.SetVisibility(forge.Public)
	syncRun(t, b, ForgeRun{Forges: []NamedForge{{Name: "p", Forge: f}}, AllowCreate: true})
	for _, has := range []string{"OLD hole", "OLDER hole", "The name goes to the shell", "Read a.go."} {
		if !strings.Contains(onForge(f), has) {
			t.Errorf("not sent: %s", has)
		}
	}
}

func TestUnpublished(t *testing.T) {
	t.Parallel()
	c := func(id string, meta ...string) issues.Event {
		m := map[string]string{}
		for i := 0; i < len(meta); i += 2 {
			m[meta[i]] = meta[i+1]
		}
		return issues.Event{Kind: "comment", ID: id, Meta: m}
	}
	const sev, of, mark, sid, look = "security:severity", "security:of", "security:published", "security:id", "security:look"
	for name, x := range map[string]struct {
		in   []issues.Event
		want string
	}{
		"a look alone goes":                    {[]issues.Event{c("l", look, "1"), c("p")}, ""},
		"a finding, its answer, a look":        {[]issues.Event{c("l", look, "1"), c("a", of, "f"), c("f", sev, "high"), c("p")}, "a f l"},
		"a published one, answered since":      {[]issues.Event{c("f", sev, "high", mark, "me", sid, "x"), c("a", of, "x"), c("l", look, "1")}, ""},
		"one of two published":                 {[]issues.Event{c("f", sev, "high", mark, "me", sid, "x"), c("a", of, "x"), c("g", sev, "low"), c("b", of, "g"), c("l", look, "1")}, "b g l"},
		"an answer to nothing known":           {[]issues.Event{c("a", of, "gone")}, "a"},
		"another one that took a published id": {[]issues.Event{c("f", sev, "high", mark, "me", sid, "x"), c("g", sev, "high", sid, "x"), c("a", of, "x")}, "a g"},
		"a reply":                              {[]issues.Event{c("f", sev, "high"), c("r", "thread:reply-to", "f"), c("q", "thread:reply-to", "p")}, "f r"},
		"a published look beside an open one":  {[]issues.Event{c("f", sev, "high"), c("l", look, "1", mark, "me")}, "f"},
	} {
		var got []string
		for id := range cycle.Unpublished(x.in) {
			got = append(got, id)
		}
		slices.Sort(got)
		if strings.Join(got, " ") != x.want {
			t.Errorf("%s: %v, want %s", name, got, x.want)
		}
	}
}

// A push of the board goes through, and says that it sends findings nobody
// published and who can read them there: once, for those it sends. It asks
// who reads the remote only when it sends one. Serial: it swaps OpenForge.
func TestPushWarnsOfFindings(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	orig := OpenForge
	t.Cleanup(func() { OpenForge = orig })
	vis, asked := forge.Public, 0
	OpenForge = func(_ context.Context, f forge.Table) (forge.Forge, error) {
		asked++
		if vis == "" {
			return nil, forge.ErrNoToken
		}
		x := fake.New(f.Host + "/" + f.Project)
		x.SetVisibility(vis)
		return x, nil
	}
	b := pushBoard(t, "https://github.com/acme/pub.git", "")
	me, err := b.People.New(t.Context(), "me", "")
	if err != nil {
		t.Fatal(err)
	}
	b.Issues.Me = me.ID
	push := func() string {
		t.Helper()
		asked = 0
		note, err := b.Push(t.Context(), "pub")
		if err != nil {
			t.Fatal(err)
		}
		return note
	}
	newIssue(t, b, issuesync.NewCreate(string(me.ID), "Plain", ""))
	if note := push(); note != "" || asked != 0 {
		t.Errorf("no finding: %q, asked %d times", note, asked)
	}
	for _, x := range []struct {
		vis  forge.Visibility
		want string
	}{
		{forge.Public, "This push sends 1 security finding, and everyone can read pub."},
		{"", "This push sends 1 security finding, and nobody can say who reads pub."},
	} {
		vis = x.vis
		is := boardFinding(t, b)
		s := NewSending()
		if err := b.SyncWhole(t.Context(), Whole{Remote: "pub", DryRun: true, Sending: s}); err != nil {
			t.Fatal(err)
		}
		if warns := strings.Contains(strings.Join(s.Lines(), "\n"), "1 security finding among them"); warns != (x.want != "") {
			t.Errorf("%q: the summary:\n%s", x.vis, strings.Join(s.Lines(), "\n"))
		}
		if note := push(); note != x.want {
			t.Errorf("%q: %q, want %q", x.vis, note, x.want)
		}
		// the issue changes, its finding is there already
		doIssue(t, b, is.ID, issuesync.SetTitle(string(me.ID), "Safer"))
		if note := push(); note != "" || asked != 0 {
			t.Errorf("%q, sent before: %q, asked %d times", x.vis, note, asked)
		}
	}
	// a remote that is a forge alone (pub's pushes land in a folder)
	gitT(t, b.Dir, "remote", "add", "forge", "https://github.com/acme/team.git")
	b.forges = forgeCache{}
	g, err := b.remoteOf(t.Context(), "", "forge")
	if err != nil {
		t.Fatal(err)
	}
	for v, want := range map[forge.Visibility]string{forge.Private: "", forge.Internal: "This push sends 2 security findings, and everyone signed in there can read forge."} {
		if vis = v; b.pushWarns(t.Context(), g, "forge") != want {
			t.Errorf("%s: %q, want %q", v, b.pushWarns(t.Context(), g, "forge"), want)
		}
	}

	vis = forge.Public
	doIssue(t, b, newIssue(t, b, issuesync.NewCreate(string(me.ID), "Published", "")).ID,
		issuesync.NewCommentMeta(string(me.ID), "known", map[string]string{"security:severity": "high", "security:published": "me"}))
	if note := push(); note != "" {
		t.Errorf("a published one: %q", note)
	}
}

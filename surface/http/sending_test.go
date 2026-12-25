package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/fake"
	"github.com/guilbep/git-board/kernel"
)

// summaryOf is the summary a run ended with, as the page reads it.
func summaryOf(t *testing.T, r Run) (s struct {
	ID     string `json:"id"`
	Forges []struct {
		Counts app.SendingCounts `json:"counts"`
		Writes []app.SendingWrite
	} `json:"forges"`
	Unknown string           `json:"unknown"`
	Words   app.SendingWords `json:"words"`
}) {
	t.Helper()
	if r.State != "asks" || !r.Checking || len(r.Sending) == 0 {
		t.Fatalf("the run asks nothing: %s %s, %s", r.State, r.Error, r.Sending)
	}
	if err := json.Unmarshal(r.Sending, &s); err != nil {
		t.Fatal(err)
	}
	return s
}

// saidYes is a run that asks, then goes on after a yes, once it ended.
func saidYes(t *testing.T, a *api, body map[string]any) Run {
	t.Helper()
	return ran(t, a, map[string]any{"confirm": summaryOf(t, ran(t, a, body)).ID})
}

// openedForge is a fake forge under app.OpenForge: hold blocks its opening
// until the run stops, and before hears each opening.
type openedForge struct {
	*fake.Forge
	hold   atomic.Bool
	held   chan struct{} // an opening waits
	before atomic.Pointer[func()]
}

// sendingAPI is a server on a board whose issues are on a fake forge
// already. It swaps app.OpenForge: serial.
func sendingAPI(t *testing.T) (*api, *openedForge, []kernel.ID) {
	t.Helper()
	dir, ids := newBoard(t)
	toml := boardToml + "\n[forges.gh]\nkind = \"github\"\nproject = \"o/r\"\nsync = true\n"
	if err := os.WriteFile(filepath.Join(dir, ".git-board.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	f := &openedForge{Forge: fake.New("github.com/o/r"), held: make(chan struct{}, 1)}
	was := app.OpenForge
	app.OpenForge = func(ctx context.Context, _ forge.Table) (forge.Forge, error) {
		if fn := f.before.Load(); fn != nil {
			(*fn)()
		}
		if f.hold.Load() {
			f.held <- struct{}{}
			<-ctx.Done()
			return nil, ctx.Err()
		}
		return f.Forge, nil
	}
	t.Cleanup(func() { app.OpenForge = was })
	b, err := app.Open(ctx, dir, app.Options{Who: true})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if _, err := b.SyncForges(ctx, app.WaySync, app.ForgeRun{Forges: []app.NamedForge{{Name: "gh", Forge: f.Forge}}, AllowCreate: true}); err != nil {
		t.Fatal(err)
	}
	return newAPI(t, dir), f, ids
}

func (a *api) comment(t *testing.T, id kernel.ID, text string) {
	t.Helper()
	want[map[string]any](t, a.do("POST", "/api/issues/"+string(id)+"/comments", map[string]any{"body": text}), 201)
}

// A run that would send ends in asks, nothing written; a confirm sends what
// its summary shows, once; yes sends all with no question; a pull and a
// check ask nothing.
func TestSyncAsksBeforeItSends(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	a, f, ids := sendingAPI(t)
	before := len(f.Writes())
	a.comment(t, ids[0], "first")

	both := map[string]any{"scope": "forges"}
	for name, body := range map[string]map[string]any{"a check": {"dry_run": true}, "a pull": {"way": "pull"}, "a whole pull": {"scope": "all", "way": "pull"}, "the parts that receive": {"only": []string{"pull-new"}}} {
		if r := ran(t, a, body); r.State != "done" || r.Checking || r.Sending != nil {
			t.Errorf("%s: %s %s, checking %v, %s", name, r.State, r.Error, r.Checking, r.Sending)
		}
	}
	asks := ran(t, a, both)
	s := summaryOf(t, asks)
	if len(asks.Steps)+len(asks.Tallies)+len(asks.Parts) != 0 || asks.Report != nil {
		t.Errorf("the look's own steps are told: %+v", asks)
	}
	if len(s.Forges) != 1 || s.Forges[0].Counts.CommentsPosted != 1 || len(s.Words.Places) != 1 ||
		s.Words.Places[0].Where != "gh · GitHub · o/r" || s.Words.Places[0].Readers != "private" || s.Words.Places[0].Says[0] != "1 comment posted" || s.Words.Question != "Send?" {
		t.Fatalf("the summary: %+v", s)
	}
	if n := len(f.Writes()); n != before {
		t.Fatalf("%d writes before a yes", n-before)
	}

	// newer than the summary: it waits, and the run says so
	a.comment(t, ids[1], "second")
	r := ran(t, a, map[string]any{"confirm": s.ID})
	sent := f.Writes()[before:]
	if r.State != "done" || r.Checking || r.Scope != "forges" || r.Report == nil || len(sent) != 1 || sent[0].Op != "create-comment" {
		t.Fatalf("the confirmed run: %s %s, writes %+v", r.State, r.Error, sent)
	}
	if len(r.Unsent) != 1 || r.Unsent[0] != "1 newer change waits: the next sync asks about it" {
		t.Errorf("what waits: %q", r.Unsent)
	}

	// used once, and one nobody made: 409 ask, nothing sent
	for _, id := range []string{s.ID, "nope"} {
		if e := want[apiError](t, a.do("POST", "/api/sync", map[string]any{"confirm": id}), http.StatusConflict); e.Code != "ask" {
			t.Errorf("confirm %s: %+v", id, e)
		}
	}
	if e := want[apiError](t, a.do("POST", "/api/sync", map[string]any{"confirm": s.ID, "scope": "all"}), 400); e.Field != "confirm" {
		t.Errorf("a confirm of another run: %+v", e)
	}
	if n := len(f.Writes()); n != before+1 {
		t.Fatalf("%d writes, want 1", n-before)
	}

	if r := ran(t, a, map[string]any{"yes": true}); r.State != "done" || len(f.Writes()) != before+2 || r.Sending != nil {
		t.Fatalf("yes: %s %s, %d writes", r.State, r.Error, len(f.Writes())-before)
	}
	// nothing to send: no question
	if r := ran(t, a, both); r.State != "done" || r.Checking || r.Report == nil || len(f.Writes()) != before+2 {
		t.Fatalf("nothing to send: %s %s", r.State, r.Error)
	}
}

// With nothing to send a run goes on at once, and still sends nothing: what
// is made between its look and its end waits.
func TestSyncWithNothingToSendSendsNothingNewer(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	a, f, ids := sendingAPI(t)
	before, opened := len(f.Writes()), 0
	late := func() {
		if opened++; opened == 2 { // the look opened it first
			a.comment(t, ids[0], "late")
		}
	}
	f.before.Store(&late)
	r := ran(t, a, map[string]any{"scope": "all"})
	f.before.Store(nil)
	if r.State != "done" || opened != 2 || len(f.Writes()) != before || len(r.Unsent) != 1 {
		t.Fatalf("%s %s, opened %d times, %d writes, unsent %q", r.State, r.Error, opened, len(f.Writes())-before, r.Unsent)
	}
}

// Two pages, and a server that forgets: a yes while another run goes is
// busy and keeps its summary, two yeses at once send once, the oldest
// summary goes past maxAsked, and a board opened again drops them.
func TestSyncSummariesAreFewAndUsedOnce(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	a, f, ids := sendingAPI(t)
	before := len(f.Writes())
	a.comment(t, ids[0], "first")
	ask := func() string { return summaryOf(t, ran(t, a, map[string]any{})).ID }
	refused := func(id, code string) {
		t.Helper()
		if e := want[apiError](t, a.do("POST", "/api/sync", map[string]any{"confirm": id}), http.StatusConflict); e.Code != code {
			t.Errorf("confirm: %+v, want %s", e, code)
		}
	}
	oldest, kept := ask(), ask()
	for range maxAsked - 1 {
		ask()
	}
	if len(a.s.asked) != maxAsked {
		t.Errorf("%d summaries wait, want %d", len(a.s.asked), maxAsked)
	}
	refused(oldest, "ask")

	// another tab's run goes
	f.hold.Store(true)
	want[Run](t, a.do("POST", "/api/sync", map[string]any{"dry_run": true}), 202)
	<-f.held
	refused(kept, "busy")
	f.hold.Store(false)
	want[none](t, a.do("DELETE", "/api/sync", nil), 202)
	a.s.syncs.Wait()

	// two yeses at once
	codes := make(chan int, 2)
	for range 2 {
		go func() {
			res, err := http.Post(a.srv.URL+"/api/sync", "application/json", strings.NewReader(`{"confirm":"`+kept+`"}`))
			if err != nil {
				codes <- 0
				return
			}
			res.Body.Close()
			codes <- res.StatusCode
		}()
	}
	if x, y := <-codes, <-codes; x+y != http.StatusAccepted+http.StatusConflict {
		t.Errorf("two yeses answer %d and %d", x, y)
	}
	a.s.syncs.Wait()
	if n := len(f.Writes()); n != before+1 {
		t.Fatalf("two yeses made %d writes", n-before)
	}

	a.comment(t, ids[0], "second")
	id := ask()
	old := a.s.boards.get() // a request that began before the board opened again
	defer a.s.boards.release(old)
	if err := a.s.boards.reopen(ctx); err != nil {
		t.Fatal(err)
	}
	refused(id, "ask")
	before = len(f.Writes())
	_, err := a.s.startSync(context.WithValue(ctx, boardKey{}, old.b), syncReq{Confirm: id})
	a.s.syncs.Wait()
	if err == nil || len(f.Writes()) != before {
		t.Errorf("a summary of the board before went out on the one opened again: %v, %d writes", err, len(f.Writes())-before)
	}
}

// Stop, and the server's Close, during the look: the run ends stopped,
// nothing written, no summary left to say yes to.
func TestSyncStoppedAtItsLook(t *testing.T) {
	a, f, ids := sendingAPI(t)
	before := len(f.Writes())
	a.comment(t, ids[0], "first")
	f.hold.Store(true)
	look(t, a, f, func() { want[none](t, a.do("DELETE", "/api/sync", nil), 202); a.s.syncs.Wait() }, "stop")
	look(t, a, f, a.s.endSyncs, "close")
	if len(f.Writes()) != before || len(a.s.asked) != 0 {
		t.Errorf("%d writes, %d summaries", len(f.Writes())-before, len(a.s.asked))
	}
}

func look(t *testing.T, a *api, f *openedForge, stop func(), name string) {
	t.Helper()
	if r := want[Run](t, a.do("POST", "/api/sync", map[string]any{"scope": "all"}), 202); r.State != "running" || !r.Checking {
		t.Fatalf("%s: the run at its look: %+v", name, r)
	}
	select {
	case <-f.held:
	case <-time.After(10 * time.Second):
		t.Fatalf("%s: the run never opened the forge", name)
	}
	stop()
	if r := a.s.lastRun(); r.State != "stopped" || !r.Checking || r.Error != "" || r.Sending != nil {
		t.Fatalf("%s: the run ended %s %q, checking %v", name, r.State, r.Error, r.Checking)
	}
}

// noReleases is a forge that fails once its issues are read.
type noReleases struct{ *fake.Forge }

func (noReleases) Releases(context.Context) ([]forge.Release, error) {
	return nil, errors.New("GET /releases: 502")
}

// A board that can't be looked at says so, and asks; a forge that can't be
// read is named, and what fails before a question wrote nothing.
func TestSyncAsksOnWhatItCannotList(t *testing.T) {
	a, f, ids := sendingAPI(t)
	a.comment(t, ids[0], "first")
	folder := filepath.Join(t.TempDir(), "issues")
	want[copiedRes](t, a.do("POST", "/api/datastore/copy", map[string]any{"to": "markdown:" + folder}), 200)
	before := len(f.Writes())
	id := summaryOf(t, ran(t, a, map[string]any{})).ID
	want[keptRes](t, a.do("PUT", "/api/datastore", map[string]any{"value": "markdown:" + folder}), 200)
	if e := want[apiError](t, a.do("POST", "/api/sync", map[string]any{"confirm": id}), http.StatusConflict); e.Code != "ask" {
		t.Errorf("a summary of the board before: %+v", e)
	}
	s := summaryOf(t, ran(t, a, map[string]any{}))
	if s.Unknown == "" || !strings.HasPrefix(s.Words.Question, "git-board can't list what this sends: ") || !strings.HasSuffix(s.Words.Question, ". Send anyway?") || len(f.Writes()) != before {
		t.Errorf("a board in Markdown: %+v, %d writes", s, len(f.Writes())-before)
	}
	want[keptRes](t, a.do("PUT", "/api/datastore", map[string]any{"value": "git"}), 200)
	was := app.OpenForge
	app.OpenForge = func(context.Context, forge.Table) (forge.Forge, error) { return noReleases{f.Forge}, nil }
	t.Cleanup(func() { app.OpenForge = was })
	for _, scope := range []string{"forges", "all"} { // half of it planned: no question
		if r := ran(t, a, map[string]any{"scope": scope}); r.State != "failed" || !r.Checking || !strings.HasPrefix(r.Error, "nothing written: ") || r.Sending != nil || len(f.Writes()) != before {
			t.Errorf("a forge that fails halfway, scope %s: %s %q", scope, r.State, r.Error)
		}
	}
	if r := ran(t, a, map[string]any{"forges": []string{"nope"}}); r.State != "failed" || !r.Checking {
		t.Errorf("a forge that isn't: %s %q, checking %v", r.State, r.Error, r.Checking)
	}
}

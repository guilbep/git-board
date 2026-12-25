package httpapi

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/fake"
)

// One issue's run (da3bdbf), POST /api/sync with issue, on the fake
// forge: a prefix names the issue, and the run sends its waiting comment
// alone, the other issue's waits. A dry run writes nothing. A whole sync
// of one issue, an issue that is not, a login known bad and a run going
// are refused. It swaps app.OpenForge: serial.
func TestSyncOneIssue(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	dir, ids := newBoard(t)
	toml := boardToml + "\n[forges.gh]\nkind = \"github\"\nproject = \"o/r\"\nlogin = \"bot\"\nsync = true\n"
	if err := os.WriteFile(filepath.Join(dir, ".git-board.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	f := fake.New("github.com/o/r")
	was := app.OpenForge
	app.OpenForge = func(context.Context, forge.Table) (forge.Forge, error) { return f, nil }
	t.Cleanup(func() { app.OpenForge = was })

	// both issues on the forge, then a comment waits on each
	b, err := app.Open(ctx, dir, app.Options{Who: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.SyncForges(ctx, app.WaySync, app.ForgeRun{Forges: []app.NamedForge{{Name: "gh", Forge: f}}, AllowCreate: true}); err != nil {
		t.Fatal(err)
	}
	created := len(f.All())
	for _, id := range ids[:2] {
		if _, _, err := b.Issues.Comment(ctx, string(id), "waiting"); err != nil {
			t.Fatal(err)
		}
	}
	b.Close()
	if created < 2 {
		t.Fatalf("%d forge issues after the first sync", created)
	}
	a := newAPI(t, dir)
	one := string(ids[0])
	ended := func() Run {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for {
			st := want[syncRes](t, a.do("GET", "/api/sync", nil), 200)
			if st.Run != nil && st.Run.State != "running" {
				return *st.Run
			}
			if time.Now().After(deadline) {
				t.Fatalf("the run did not end: %+v", st.Run)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	writes := func() []fake.Write { return f.Writes() }

	// a dry run of One: counted, nothing written
	before := len(writes())
	run := want[Run](t, a.do("POST", "/api/sync", map[string]any{"scope": "forges", "way": "push", "issue": one[:8], "dry_run": true}), 202)
	if run.Issue != one {
		t.Fatalf("the run's issue = %q, want %q", run.Issue, one)
	}
	if r := ended(); r.State != "done" || r.Report == nil || r.Report.Pushed != 1 || len(writes()) != before {
		t.Fatalf("a dry run of One: %+v, %d writes", r, len(writes())-before)
	}

	// the run of One sends One's comment, and nothing of Two
	r := saidYes(t, a, map[string]any{"scope": "forges", "way": "push", "issue": one[:8]})
	if r.Issue != one {
		t.Fatalf("the confirmed run's issue = %q, want %q", r.Issue, one)
	}
	sent := writes()[before:]
	if r.State != "done" || r.Report == nil || r.Report.Pushed != 1 || len(sent) != 1 || sent[0].Op != "create-comment" {
		t.Fatalf("the run of One: %+v, writes %+v", r, sent)
	}
	if fi, ok := f.Get("1"); !ok || sent[0].Issue != fi.ID {
		t.Fatalf("sent to %s, want One's forge issue %+v", sent[0].Issue, fi)
	}

	if e := want[apiError](t, a.do("POST", "/api/sync", map[string]any{"scope": "all", "issue": one}), 400); e.Field != "issue" {
		t.Fatalf("a whole sync of one issue = %+v", e)
	}
	if e := want[apiError](t, a.do("POST", "/api/sync", map[string]any{"scope": "forges", "issue": "ffffffffff"}), 404); e.Message == "" {
		t.Fatalf("an issue that is not = %+v", e)
	}

	// a login known bad: 409 login, before anything runs
	a.s.logins.mu.Lock()
	a.s.logins.bad = []Login{{Forge: "gh", Kind: "github", Host: "github.com", Login: "bot", State: "refused"}}
	a.s.logins.mu.Unlock()
	if e := want[apiError](t, a.do("POST", "/api/sync", map[string]any{"scope": "forges", "issue": one}), 409); e.Code != "login" {
		t.Fatalf("a run of one issue with a refused login = %+v", e)
	}
	a.s.logins.mu.Lock()
	a.s.logins.bad = nil
	a.s.logins.mu.Unlock()

	// a run going: busy
	a.s.runMu.Lock()
	a.s.run = &Run{ID: "99", State: "running"}
	a.s.runMu.Unlock()
	if e := want[apiError](t, a.do("POST", "/api/sync", map[string]any{"scope": "forges", "issue": one}), 409); e.Code != "busy" {
		t.Fatalf("a run of one issue while one runs = %+v", e)
	}
	if n := len(writes()); n != before+1 {
		t.Fatalf("%d writes after the refusals, want %d", n, before+1)
	}
}

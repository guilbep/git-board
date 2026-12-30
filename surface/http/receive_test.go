package httpapi

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/fake"
)

// A whole sync with way pull takes the forge's issues and writes nothing
// there; push, and a part that sends, are still refused. It swaps
// app.OpenForge: serial.
func TestSyncAllReceives(t *testing.T) {
	dir, _ := newBoard(t)
	toml := boardToml + "\n[forges.gh]\nkind = \"github\"\nproject = \"o/r\"\nsync = true\n"
	if err := os.WriteFile(filepath.Join(dir, ".git-board.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	f := fake.New("github.com/o/r")
	f.Add(forge.Issue{Author: forge.Account{ID: "7", Login: "ann"}, Title: "Theirs"})
	was := app.OpenForge
	app.OpenForge = func(context.Context, forge.Table) (forge.Forge, error) { return f, nil }
	t.Cleanup(func() { app.OpenForge = was })
	a := newAPI(t, dir)

	for field, body := range map[string]map[string]any{
		"way":  {"scope": "all", "way": "push"},
		"only": {"scope": "all", "way": "pull", "only": []string{"send"}},
	} {
		if e := want[apiError](t, a.do("POST", "/api/sync", body), 400); e.Field != field {
			t.Errorf("%v: %+v, want the field %s", body, e, field)
		}
	}
	r := ran(t, a, map[string]any{"scope": "all", "way": "pull", "allow_create": true})
	if r.State != "done" || r.Way != "pull" || r.Report == nil || r.Report.Created != 1 || len(f.Writes()) != 0 {
		t.Fatalf("run %+v, report %+v, forge writes %+v", r, r.Report, f.Writes())
	}
}

// POST /api/sync/read reads a forge that is due, and is no run. PUT
// /api/sync/alone turns it off. It swaps app.OpenForge: serial.
func TestReadsByItself(t *testing.T) {
	dir, _ := newBoard(t)
	toml := boardToml + "\n[forges.gh]\nkind = \"github\"\nproject = \"o/r\"\nsync = true\n"
	if err := os.WriteFile(filepath.Join(dir, ".git-board.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	f := fake.New("github.com/o/r")
	was := app.OpenForge
	app.OpenForge = func(context.Context, forge.Table) (forge.Forge, error) { return f, nil }
	t.Cleanup(func() { app.OpenForge = was })
	a := newAPI(t, dir)
	run := ran(t, a, map[string]any{"scope": "all", "way": "pull", "allow_create": true})
	f.Add(forge.Issue{Author: forge.Account{ID: "7", Login: "ann"}, Title: "Theirs"})
	note := filepath.Join(dir, ".git", "board", "forge-read.json")
	data, err := os.ReadFile(note)
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	data = regexp.MustCompile(`"at": *"[^"]*"`).ReplaceAll(data, []byte(`"at":"`+old+`"`))
	if err := os.WriteFile(note, data, 0o600); err != nil {
		t.Fatal(err)
	}
	status := func() syncRes { return want[syncRes](t, a.do("GET", "/api/sync", nil), 200) }
	if st := status(); !st.Alone || len(st.Forges) != 1 || st.Forges[0].ReadAt != old {
		t.Fatalf("before: %+v", st)
	}
	if r := want[readRes](t, a.do("POST", "/api/sync/read", nil), 202); !r.Reading {
		t.Fatal("not reading")
	}
	for end := time.Now().Add(20 * time.Second); status().Forges[0].ReadAt == old; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("it did not read")
		}
	}
	a.s.syncs.Wait()
	if st := status(); st.Run == nil || st.Run.ID != run.ID || len(f.Writes()) != 0 {
		t.Errorf("after: run %+v, writes %v", st.Run, f.Writes())
	}
	if w := a.do("PUT", "/api/sync/alone", map[string]any{"on": false}); w.StatusCode != 204 {
		t.Fatalf("off: %s", w.Status)
	}
	if r := want[readRes](t, a.do("POST", "/api/sync/read", nil), 200); r.Reading || status().Alone {
		t.Error("turned off, and it reads")
	}
}

package httpapi

import (
	"context"
	"os"
	"path/filepath"
	"testing"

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

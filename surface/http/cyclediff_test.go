package httpapi

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/guilbep/git-board/app"
)

// The Review's two routes: the files with an ETag (304 again), one
// file's diff, and a path the list does not have refused.
func TestCycleChangesRoutes(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	dir, ids := newBoard(t)
	id := string(ids[1])
	toml := boardToml + "\n[experimental]\nfeatures = [\"cycle\"]\n"
	if err := os.WriteFile(filepath.Join(dir, ".git-board.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, dir, "config", "user.name", "ada")
	gitRun(t, dir, "config", "user.email", "ada@example.com")
	gitRun(t, dir, "config", "commit.gpgsign", "false")
	gitRun(t, dir, "checkout", "-q", "-b", "main")
	gitRun(t, dir, "add", ".git-board.toml")
	gitRun(t, dir, "commit", "-q", "-m", "board")
	gitRun(t, dir, "switch", "-q", "-c", "fix/"+id[:7]+"-x")
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte("package a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, dir, "add", "a.go")
	gitRun(t, dir, "commit", "-q", "-m", "a")
	gitRun(t, dir, "switch", "-q", "main")
	a := newAPI(t, dir)
	base := "/api/issues/" + id + "/cycle/changes"
	res := a.do("GET", base, nil)
	c := want[app.Changes](t, res, 200)
	if len(c.Files) != 1 || c.Files[0].Path != "a.go" || c.Files[0].Added != 1 || res.Header.Get("ETag") == "" {
		t.Fatalf("changes %+v, etag %q", c, res.Header.Get("ETag"))
	}
	if again := a.do("GET", base, nil, "If-None-Match", res.Header.Get("ETag")); again.StatusCode != 304 {
		t.Errorf("a second read: %d", again.StatusCode)
	}
	d := want[app.FileDiff](t, a.do("GET", base+"/file?path=a.go", nil), 200)
	if len(d.Hunks) != 1 || d.Hunks[0].Lines[0].Text != "package a" || d.Hunks[0].Lines[0].New != 1 {
		t.Errorf("diff %+v", d)
	}
	want[apiError](t, a.do("GET", base+"/file?path=.git-board.toml", nil), 404)
	want[apiError](t, a.do("GET", base+"/file", nil), 400)
}

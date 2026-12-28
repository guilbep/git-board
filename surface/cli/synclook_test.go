package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/fake"
)

// sync --look writes nothing, here or there; --as-looked, another process,
// sends what it showed, and what is newer waits. It swaps app.OpenForge: serial.
func TestSyncAsLooked(t *testing.T) {
	dir, _ := newBoard(t)
	t.Chdir(dir)
	origin := filepath.Join(t.TempDir(), "origin.git")
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return string(out)
	}
	git("init", "-q", "--bare", origin)
	git("-C", dir, "remote", "add", "origin", origin)
	f := fake.New("github.com/o/r")
	f.Add(forge.Issue{Author: forge.Account{ID: "7", Login: "ann"}, Title: "Theirs"})
	was := app.OpenForge
	app.OpenForge = func(context.Context, forge.Table) (forge.Forge, error) { return f, nil }
	t.Cleanup(func() { app.OpenForge = was })
	sync := func(stdin []byte, how string, into any) (errs string, code int) {
		t.Helper()
		var out, said bytes.Buffer
		root := newRoot()
		root.SetIn(bytes.NewReader(stdin))
		root.SetOut(&out)
		root.SetErr(&said)
		if err := runRoot(root, []string{"sync", how}); err != nil {
			return err.Error(), exitCode(err)
		}
		if err := json.Unmarshal(out.Bytes(), into); err != nil {
			t.Fatalf("%s: %v in %q", how, err, out.String())
		}
		return "", 0
	}

	// with no forge there is nothing to ask, and git is not written either
	var looked app.Looked
	if errs, code := sync(nil, "--look", &looked); code != 0 || looked.Sends || len(looked.Lines) != 0 {
		t.Fatalf("a look without a forge: %d %s %+v", code, errs, looked)
	}
	toml, err := os.OpenFile(filepath.Join(dir, ".git-board.toml"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := toml.WriteString("\n[forges.gh]\nkind = \"github\"\nproject = \"o/r\"\nsync = true\n"); err != nil {
		t.Fatal(err)
	}
	toml.Close()
	// linked once: from now on an issue is created without --allow-create
	if out, errs, code := run(t, "sync", "--yes", "--allow-create"); code != 0 {
		t.Fatalf("the first sync: %d %s %s", code, out, errs)
	}
	add := func(title string) {
		t.Helper()
		if _, errs, code := run(t, "new", title); code != 0 {
			t.Fatalf("new: %s", errs)
		}
	}
	add("Shown to the person")
	before, sent := git("-C", origin, "for-each-ref"), len(f.Writes())
	if errs, code := sync(nil, "--look", &looked); code != 0 || !looked.Sends || !strings.Contains(strings.Join(looked.Lines, "\n"), "o/r") || !strings.Contains(strings.Join(looked.Details, "\n"), "Shown to the person") {
		t.Fatalf("a look: %d %s %+v", code, errs, looked)
	}
	if git("-C", origin, "for-each-ref") != before || len(f.Writes()) != sent {
		t.Fatal("the look wrote")
	}
	add("Newer than the look")
	var notes []string
	if errs, code := sync(looked.Promise, "--as-looked", &notes); code != 0 || len(notes) != 1 || !strings.Contains(notes[0], "newer change") {
		t.Fatalf("the sync: %d %s %q", code, errs, notes)
	}
	there := ""
	for _, w := range f.Writes()[sent:] {
		data, _ := json.Marshal(w)
		there += string(data)
	}
	if !strings.Contains(there, "Shown to the person") || strings.Contains(there, "Newer than the look") {
		t.Errorf("the forge took %s", there)
	}
	if git("-C", origin, "for-each-ref") == before {
		t.Error("nothing went to origin")
	}
	for _, bad := range []string{"", "yes"} { // no look: nothing is sent
		sent := len(f.Writes())
		if errs, code := sync([]byte(bad), "--as-looked", &notes); code == 0 || len(f.Writes()) != sent {
			t.Errorf("%q for a look: %d %s", bad, code, errs)
		}
	}
}

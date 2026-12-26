package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/guilbep/git-board/domain/issues"
	bsync "github.com/guilbep/git-board/sync"
)

// What the repository answers to: origin as git resolves it and as it is
// written, and the settings' forges. Nothing is asked of a forge.
func TestSites(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	toml := "[forges.lab]\nkind = \"gitlab\"\nhost = \"gitlab.lab.ch\"\nproject = \"42\"\nway = \"push\"\n"
	if err := os.WriteFile(filepath.Join(dir, ".git-board.toml"), []byte(toml), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q"}, {"remote", "add", "origin", "https://code.lab.ch/o/r.git"},
		{"config", "url.git@github.com:.insteadOf", "https://code.lab.ch/"}} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	b, err := Open(t.Context(), dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	got := b.sites(t.Context())
	want := []issues.Site{
		{Place: issues.Place{Host: "github.com", Path: "o/r"}, Sync: bsync.StateID("github.com/o/r"), Origin: true},
		{Place: issues.Place{Host: "code.lab.ch", Path: "o/r"}, Origin: true},
		{Sync: bsync.StateID("gitlab.lab.ch/42"), Backup: true},
	}
	if len(got) != len(want) {
		t.Fatalf("sites %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("site %d: %+v, want %+v", i, got[i], want[i])
		}
	}
}

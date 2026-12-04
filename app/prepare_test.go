package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/BurntSushi/toml"
)

// [release] prepare is a script of several lines, as a workflow writes it:
// a save from the page keeps each line.
func TestPrepareKeepsItsLines(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".git-board.toml"), []byte("[release]\nenvironments = [\"dev\"]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	script := "ref=dev\nif [[ \"$GITHUB_REF\" == refs/tags/v* ]]; then ref='main'; fi\nDATA_REF=$ref bash fetch.sh >&2"
	if _, err := SetConfigKeys(dir, map[string]any{"release": map[string]any{"environments": []any{"dev"}, "prepare": script}}, "", false); err != nil {
		t.Fatal(err)
	}
	var c struct {
		Release struct{ Prepare string }
	}
	if _, err := toml.DecodeFile(filepath.Join(dir, ".git-board.toml"), &c); err != nil || c.Release.Prepare != script {
		t.Fatalf("prepare = %q, %v", c.Release.Prepare, err)
	}
}

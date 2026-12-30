package home

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// serial: it changes HOME
func TestFolder(t *testing.T) {
	own, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", own)
	t.Setenv("USERPROFILE", own)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(own, ".config"))
	repo := filepath.Join(own, "works", "git", "app")
	for _, dir := range []string{repo, own} { // settings kept in git: no repository of the kind
		if out, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil {
			t.Fatalf("%v, %s", err, out)
		}
	}
	if err := os.WriteFile(filepath.Join(own, "file"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	works := filepath.Join(own, "works")
	f, err := FolderAt(repo)
	if err != nil || f.Inside != repo || len(f.Others) != 2 || f.Others[0] != filepath.Join(works, "git") || f.Others[1] != works {
		t.Errorf("a repository: %+v, %v", f, err)
	}
	if f, err = FolderAt("~/works"); err != nil || f.Folder != works || f.Inside != "" || f.New {
		t.Errorf("a folder: %+v, %v", f, err)
	}
	for _, bad := range []string{"", "works", "~/no/such", "~/file"} {
		if f, err := FolderAt(bad); err == nil {
			t.Errorf("%q: %+v; want it refused", bad, f)
		}
	}
	if f, err = FolderAt("~/code"); err != nil || !f.New {
		t.Fatalf("a new one: %+v, %v", f, err)
	}
	if kept, err := KeptFolder(); err != nil || kept != "" {
		t.Errorf("kept before: %q, %v", kept, err)
	}
	if err := KeepFolder(t.Context(), f); err != nil {
		t.Fatal(err)
	}
	if kept, err := KeptFolder(); err != nil || kept != filepath.Join(own, "code") {
		t.Errorf("kept: %q, %v", kept, err)
	}
	if st, err := os.Stat(filepath.Join(own, "code")); err != nil || !st.IsDir() {
		t.Errorf("not made: %v", err)
	}
	if o, err := ParseOrganization("lab-a", ""); err != nil || o.Place != "github.com/lab-a" {
		t.Errorf("a name alone: %+v, %v", o, err)
	}
}

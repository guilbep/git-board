package ship

import (
	"bytes"
	"maps"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Two builds of one commit pack the same bytes, whenever and by whoever
// they are made: an archive keeps no file's own date, owner or umask.
func TestArchivesAreReproducible(t *testing.T) {
	t.Parallel()
	when := time.Unix(1_700_000_000, 0)
	pack := func(mtime time.Time, mode os.FileMode) (tgz, zip []byte) {
		t.Helper()
		dir := filepath.Join(t.TempDir(), "app_v1")
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for name, m := range map[string]os.FileMode{"app": mode | 0o100, "README.md": mode} {
			f := filepath.Join(dir, name)
			if err := os.WriteFile(f, []byte(name), m); err != nil {
				t.Fatal(err)
			}
			if err := os.Chtimes(f, mtime, mtime); err != nil {
				t.Fatal(err)
			}
		}
		if err := tarDir(dir+".tar.gz", dir, when); err != nil {
			t.Fatal(err)
		}
		if err := zipDir(dir+".zip", dir, when); err != nil {
			t.Fatal(err)
		}
		tgz, _ = os.ReadFile(dir + ".tar.gz")
		zip, _ = os.ReadFile(dir + ".zip")
		return tgz, zip
	}
	tgz1, zip1 := pack(time.Unix(1_600_000_000, 0), 0o644)
	tgz2, zip2 := pack(time.Unix(1_650_000_000, 0), 0o600)
	if len(tgz1) == 0 || !bytes.Equal(tgz1, tgz2) {
		t.Error("two builds made two .tar.gz")
	}
	if len(zip1) == 0 || !bytes.Equal(zip1, zip2) {
		t.Error("two builds made two .zip")
	}
}

// trivy's report counts by severity, the four that matter there even at 0.
func TestCountFindings(t *testing.T) {
	t.Parallel()
	report := `{"Results":[{"Vulnerabilities":[{"Severity":"HIGH"},{"Severity":"LOW"}]},{"Target":"no finding"},{"Vulnerabilities":[{"Severity":"HIGH"},{"Severity":"UNKNOWN"}]}]}`
	got, err := countFindings([]byte(report))
	want := map[string]int{"CRITICAL": 0, "HIGH": 2, "MEDIUM": 0, "LOW": 1, "UNKNOWN": 1}
	if err != nil || !maps.Equal(got, want) {
		t.Errorf("countFindings = %v, %v, want %v", got, err, want)
	}
	if _, err := countFindings([]byte("not json")); err == nil {
		t.Error("a report that isn't JSON was counted")
	}
}

package gitboard_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// install.sh against a fake release in a local folder (file://, through
// GIT_BOARD_INSTALL_BASE), on a machine a fake uname describes: it
// installs the right archive's git-board, and nothing when the sum is
// wrong, the download fails or the platform has no release.
func TestInstallScript(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	if _, err := exec.LookPath("curl"); err != nil {
		t.Skip("install.sh's tests use curl for file:// addresses")
	}
	const name = "git-board_v9.9.9_linux_amd64"
	archive := tarGz(t, name+"/git-board", "#!/bin/sh\necho git-board version v9.9.9\n")
	good := fmt.Sprintf("%x  %s.tar.gz\n%x  git-board_v9.9.9_darwin_arm64.tar.gz\n", sha256.Sum256(archive), name, sha256.Sum256(nil))
	release := func(t *testing.T, sub, sums string) string {
		base := t.TempDir()
		d := filepath.Join(base, sub)
		must(t, os.MkdirAll(d, 0o755))
		must(t, os.WriteFile(filepath.Join(d, name+".tar.gz"), archive, 0o644))
		must(t, os.WriteFile(filepath.Join(d, "checksums.txt"), []byte(sums), 0o644))
		return base
	}
	for _, c := range []struct {
		name, sub, sums, system string
		args                    []string
		want                    string // in the output; "" means it installs
	}{
		{name: "latest", sub: "latest/download", sums: good, system: "Linux"},
		{name: "a version", sub: "download/v9.9.9", sums: good, system: "Linux", args: []string{"-v", "v9.9.9"}},
		{name: "wrong checksum", sub: "latest/download", sums: strings.Repeat("0", 64) + "  " + name + ".tar.gz\n", system: "Linux", want: "wrong checksum"},
		{name: "failed download", sub: "elsewhere", sums: good, system: "Linux", want: "cannot download"},
		{name: "unsupported system", sub: "latest/download", sums: good, system: "Plan9", want: "no release for the system Plan9"},
		{name: "no archive for the platform", sub: "latest/download", sums: good, system: "Darwin", want: "no archive for darwin/amd64"},
	} {
		t.Run(c.name, func(t *testing.T) {
			fake := t.TempDir()
			must(t, os.WriteFile(filepath.Join(fake, "uname"), []byte("#!/bin/sh\ncase $1 in -s) echo "+c.system+" ;; -m) echo x86_64 ;; esac\n"), 0o755))
			dir := filepath.Join(t.TempDir(), "bin")
			cmd := exec.Command("sh", append([]string{"install.sh", "-d", dir}, c.args...)...)
			cmd.Env = append(os.Environ(), "PATH="+fake+string(os.PathListSeparator)+os.Getenv("PATH"),
				"GIT_BOARD_INSTALL_BASE=file://"+release(t, c.sub, c.sums))
			out, err := cmd.CombinedOutput()
			_, statErr := os.Stat(filepath.Join(dir, "git-board"))
			if c.want == "" {
				if err != nil || statErr != nil || !strings.Contains(string(out), "git-board version v9.9.9") || !strings.Contains(string(out), "is not on your PATH") {
					t.Fatalf("err %v, stat %v, output:\n%s", err, statErr, out)
				}
				return
			}
			if err == nil || !strings.Contains(string(out), c.want) {
				t.Errorf("err %v, output:\n%s\nwant %q", err, out, c.want)
			}
			if statErr == nil {
				t.Error("git-board installed")
			}
		})
	}
}

func tarGz(t *testing.T, path, body string) []byte {
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	tw := tar.NewWriter(gz)
	must(t, tw.WriteHeader(&tar.Header{Name: path, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg}))
	_, err := tw.Write([]byte(body))
	must(t, err)
	must(t, tw.Close())
	must(t, gz.Close())
	return b.Bytes()
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

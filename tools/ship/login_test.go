package ship

import (
	"os"
	"path/filepath"
	"testing"
)

// Docker's file names the hosts it has a login for, also when the secret
// is in the keychain; with no file there is none.
func TestLogin(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("DOCKER_CONFIG", dir)
	if (execTools{}).Login("ghcr.io") {
		t.Fatal("no file, and a login")
	}
	cfg := `{"auths": {"ghcr.io": {}, "https://index.docker.io/v1/": {}}, "credsStore": "desktop", "credHelpers": {"quay.example.org": "x"}}`
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	for host, want := range map[string]bool{"ghcr.io": true, "index.docker.io": true, "quay.example.org": true, "harbor.example.org": false} {
		if got := (execTools{}).Login(host); got != want {
			t.Errorf("Login(%s) = %v, want %v", host, got, want)
		}
	}
	r := &Runner{Tools: execTools{}}
	if why := r.noLogin("harbor.example.org/team/app"); why == "" || r.noLogin("ghcr.io/acme/app") != "" {
		t.Errorf("noLogin = %q", why)
	}
}

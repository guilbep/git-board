package ship

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// logins is a Tools that says whether docker has a login for a registry
// host on this machine. The real tools do; a Tools that does not is not
// asked, and nothing is checked.
type logins interface {
	Login(host string) bool
}

// Login reads docker's own file ($DOCKER_CONFIG, else ~/.docker), which
// names each host it holds a login for, in auths (also when the secret
// itself is in the system's keychain) or in credHelpers. A file that
// can't be read says nothing, so the answer is yes: a build then tells.
// It says that a login exists, not that its account can push.
func (execTools) Login(host string) bool {
	dir := os.Getenv("DOCKER_CONFIG")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return true
		}
		dir = filepath.Join(home, ".docker")
	}
	raw, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if os.IsNotExist(err) {
		return false // docker never logged in anywhere
	}
	var c struct {
		Auths       map[string]json.RawMessage `json:"auths"`
		CredHelpers map[string]string          `json:"credHelpers"`
	}
	if err != nil || json.Unmarshal(raw, &c) != nil {
		return true
	}
	for k := range c.Auths {
		if registryHost(strings.TrimPrefix(strings.TrimPrefix(k, "https://"), "http://")) == host {
			return true
		}
	}
	_, ok := c.CredHelpers[host]
	return ok
}

// registryHost is a registry's host: ghcr.io of ghcr.io/acme/app.
func registryHost(registry string) string {
	host, _, _ := strings.Cut(strings.TrimPrefix(registry, "oci://"), "/")
	return host
}

// noLogin is why a push to registry would be refused before it is
// tried, "" when docker has a login for its host or the tools don't say.
func (r *Runner) noLogin(registry string) string {
	l, ok := r.Tools.(logins)
	if host := registryHost(registry); ok && !l.Login(host) {
		how := "Log Docker in to " + host + " with an account that can push"
		if host == "ghcr.io" {
			how = `In Settings › Sync, "Log in, and log Docker in to ghcr.io" does it`
		}
		return fmt.Sprintf("Docker has no login for %s on this machine, so it can't push there. %s, then try again.", host, how)
	}
	return ""
}

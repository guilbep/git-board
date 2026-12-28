package forge

import (
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The forges a repository's git remotes name, when .git-board.toml has no
// [forges.<name>] table: v1's internal/config/discover.go.

// glPath is a GitLab project's path: a namespace, then the project.
var glPath = regexp.MustCompile(`^[A-Za-z0-9_.-]+(/[A-Za-z0-9_.-]+)+$`)

// scpURL is git's scp-like form, [user@]host:path, with no / before the
// colon.
var scpURL = regexp.MustCompile(`^(?:[^@/:]+@)?([^@/:]+):(.+)$`)

// FromRemote is the forge a git remote's URL names: git@host:path,
// ssh://[user@]host[:port]/path or https://host/path, each with or without
// .git. skip says why a URL with a host names none; both are empty for a
// local path.
//
// The web host is the URL's, less a first label ssh, or a first label's
// -ssh: gitlab-ssh.epfl.ch is gitlab.epfl.ch. github.com is GitHub;
// gitlab.com, or a host whose first label holds gitlab, is GitLab; codeberg.org,
// or one whose first label holds forgejo or gitea, is Forgejo.
func FromRemote(raw string) (f Table, skip string) {
	host, path, scheme, _ := remoteAt(raw)
	switch {
	case scheme == "":
		return Table{}, ""
	case scheme != "ssh" && scheme != "https":
		return Table{}, "not git@host:path, ssh:// or https://"
	}
	kind := KindOf(host)
	switch {
	case !forgeHost.MatchString(host):
		return Table{}, "not a host name"
	case kind == GitHub:
		if !ghProject.MatchString(path) {
			return Table{}, "not owner/repo on github.com"
		}
		f = Table{Kind: "github", Host: host, Project: path}
	case kind == GitLab:
		if !glPath.MatchString(path) {
			return Table{}, "not a GitLab project's path"
		}
		f = Table{Kind: "gitlab", Host: host, Project: path, Path: path}
	case kind == Forgejo:
		if !ghProject.MatchString(path) {
			return Table{}, "not owner/repo on a Forgejo"
		}
		f = Table{Kind: "forgejo", Host: host, Project: path}
	default:
		return Table{}, "not github.com, nor a GitLab or Forgejo host"
	}
	f.Sync, f.Discovered = true, true
	return f, ""
}

// remoteAt is the web host and the path a remote's URL names, .git and the
// first label ssh gone; scheme is "" when it names no host. port is the web
// page's, for http and https alone: an ssh port is never one.
func remoteAt(raw string) (host, path, scheme, port string) {
	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" {
			return "", "", "", ""
		}
		host, path, scheme = u.Hostname(), u.Path, u.Scheme
		if p := u.Port(); scheme == "https" && p != "443" || scheme == "http" && p != "80" {
			port = p
		}
	} else if m := scpURL.FindStringSubmatch(raw); m != nil {
		host, path, scheme = m[1], m[2], "ssh"
	} else {
		return "", "", "", ""
	}
	host = strings.ToLower(host)
	path = strings.TrimSuffix(strings.Trim(path, "/"), ".git")
	if first, rest, ok := strings.Cut(host, "."); ok {
		if first == "ssh" && strings.Contains(rest, ".") {
			host = rest
		} else if s, ok := strings.CutSuffix(first, "-ssh"); ok && s != "" {
			host = s + "." + rest
		}
	}
	return host, path, scheme, port
}

// WebPlace is the web host, with its port, and the path of the project a
// remote's URL names, a known forge's or not; ok is false for a local path.
func WebPlace(raw string) (host, path string, ok bool) {
	host, path, scheme, port := remoteAt(raw)
	if port != "" {
		host += ":" + port
	}
	return host, path, scheme == "ssh" || scheme == "https" || scheme == "http"
}

// Discover are the forges of a repository's remote URLs, each project
// once: named by their kind, then github-2, github-3… as a kind repeats.
// skipped are the URLs with a host that name none, and why.
func Discover(urls []string) (forges []Table, skipped []string) {
	seen, kinds := map[string]bool{}, map[string]int{}
	for _, u := range urls {
		f, skip := FromRemote(u)
		if line := u + ": " + skip; skip != "" && !slices.Contains(skipped, line) {
			skipped = append(skipped, line)
		}
		key := strings.ToLower(f.Kind + " " + f.Host + "/" + f.Project)
		if f.Kind == "" || seen[key] {
			continue
		}
		seen[key] = true
		kinds[f.Kind]++
		f.Name = f.Kind
		if n := kinds[f.Kind]; n > 1 {
			f.Name += "-" + strconv.Itoa(n)
		}
		forges = append(forges, f)
	}
	return forges, skipped
}

// Package argocd reads what Argo CD says runs: the sync and the health of
// the application that deploys an overlay (ADR 0024). It only reads: one
// GET, with the token sent to the configured server and nowhere else.
package argocd

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
)

// App is an Argo CD application, as far as a deployment's state goes.
type App struct {
	Name     string
	Sources  []Source
	Sync     string // Synced, OutOfSync or Unknown
	Revision string // the commit of the config repository it compared with
	Health   string // Healthy, Progressing, Degraded, Suspended, Missing or Unknown
}

// Source is where an application reads its manifests.
type Source struct{ Repo, Path string }

// CheckURL refuses a server address a token must not go to: https only,
// but for this machine, and nothing beside the host.
func CheckURL(server string) error {
	u, err := url.Parse(server)
	local := err == nil && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1")
	switch {
	case err != nil || u.Host == "":
		return fmt.Errorf("%q isn't a server's address, like https://argocd.example.org", server)
	case u.Scheme != "https" && !(u.Scheme == "http" && local):
		return fmt.Errorf("%q: https only, the token goes there", server)
	case u.User != nil || u.RawQuery != "" || u.Fragment != "":
		return fmt.Errorf("%q: the address alone, no user, query or fragment", server)
	}
	return nil
}

// the words this package passes on: anything else a server says reads Unknown
var (
	syncs   = []string{"Synced", "OutOfSync"}
	healths = []string{"Healthy", "Progressing", "Degraded", "Suspended", "Missing"}
)

func known(word string, words []string) string {
	for _, w := range words {
		if w == word {
			return w
		}
	}
	return "Unknown"
}

// Apps lists the server's applications the token can see.
// ponytail: every application in one answer, a few MB on a server of a
// hundred; the list's repo filter when that is too slow, once its match
// of ssh and https addresses is known.
func Apps(ctx context.Context, client *http.Client, server, token string) ([]App, error) {
	if err := CheckURL(server); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(server, "/")+"/api/v1/applications", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	// a redirect to another host would carry the token there
	c := *client
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden:
		return nil, fmt.Errorf("Argo CD refused the token (%d)", res.StatusCode)
	case res.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("Argo CD answered %d", res.StatusCode)
	}
	type source struct {
		RepoURL string `json:"repoURL"`
		Path    string `json:"path"`
	}
	var list struct {
		Items []struct {
			Metadata struct{ Name string }
			Spec     struct {
				Source  *source
				Sources []source
			}
			Status struct {
				Sync struct {
					Status    string
					Revision  string
					Revisions []string
				}
				Health struct{ Status string }
			}
		}
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 64<<20)).Decode(&list); err != nil {
		return nil, fmt.Errorf("Argo CD's answer: %w", err)
	}
	var apps []App
	for _, it := range list.Items {
		a := App{Name: it.Metadata.Name, Sync: known(it.Status.Sync.Status, syncs), Health: known(it.Status.Health.Status, healths)}
		srcs, revs := it.Spec.Sources, it.Status.Sync.Revisions
		if len(srcs) == 0 && it.Spec.Source != nil {
			srcs, revs = []source{*it.Spec.Source}, []string{it.Status.Sync.Revision}
		}
		for i, s := range srcs {
			a.Sources = append(a.Sources, Source{Repo: s.RepoURL, Path: s.Path})
			if i < len(revs) && a.Revision == "" {
				a.Revision = revs[i]
			}
		}
		apps = append(apps, a)
	}
	return apps, nil
}

// For is the application that reads the overlay at dir of the config
// repository repo, and the commit it compared that source with: ok is
// false when none does. Two addresses of one repository are one: ssh or
// https, with .git or without.
func For(apps []App, repo, dir string) (App, bool) {
	want, dir := repoKey(repo), path.Clean(dir)
	for _, a := range apps {
		for _, s := range a.Sources {
			if repoKey(s.Repo) == want && path.Clean(s.Path) == dir {
				return a, true
			}
		}
	}
	return App{}, false
}

// repoKey is a repository's host and path, lower case: what
// git@github.com:acme/cfg.git, ssh://git@github.com/acme/cfg and
// https://github.com/acme/cfg.git share.
func repoKey(repo string) string {
	r := strings.TrimSuffix(strings.TrimSuffix(strings.TrimSpace(repo), "/"), ".git")
	if u, err := url.Parse(r); err == nil && u.Host != "" {
		return strings.ToLower(u.Hostname() + "/" + strings.Trim(u.Path, "/"))
	}
	if _, rest, ok := strings.Cut(r, "@"); ok { // scp-like: git@host:path
		host, p, _ := strings.Cut(rest, ":")
		return strings.ToLower(host + "/" + strings.Trim(p, "/"))
	}
	return strings.ToLower(r)
}

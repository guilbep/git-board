package app

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/guilbep/git-board/tools/argocd"
	"github.com/guilbep/git-board/tools/ship"
)

// ArgoTokenEnv is the variable holding the Argo CD token, the argocd
// command's own: never in a file of the repository.
const ArgoTokenEnv = "ARGOCD_AUTH_TOKEN"

// ArgoServerEnv is the variable naming the server the token is for, the
// argocd command's own: a host, with its port when it has one.
const ArgoServerEnv = "ARGOCD_SERVER"

// argoHost is the host[:port] of what ARGOCD_SERVER holds, an address or
// a bare host.
func argoHost(server string) string {
	if u, err := url.Parse(server); err == nil && u.Host != "" {
		return u.Host
	}
	return strings.Trim(server, "/")
}

// Deployment is what Argo CD says of one overlay: the application that
// reads it, its sync and its health.
type Deployment struct {
	Env    string `json:"env"`
	Target string `json:"target"` // the config repo's name, as the environment's target has it
	App    string `json:"app"`    // "": no application reads this overlay
	Sync   string `json:"sync"`   // Synced, OutOfSync, Unknown
	Health string `json:"health"` // Healthy, Progressing, Degraded, Suspended, Missing, Unknown
	// Behind: the commit Argo CD compared with doesn't hold the overlay's
	// newest commit, so it hasn't seen the last deploy yet.
	Behind bool `json:"behind"`
}

// Deployments is what Argo CD says of every overlay. Problem is why it
// says nothing, as a person reads it: it is never an error of the page.
type Deployments struct {
	Configured bool         `json:"configured"` // [release] argocd is set
	Problem    string       `json:"problem"`
	Targets    []Deployment `json:"targets"`
}

// Deployments reads the real state of envs' overlays from the Argo CD
// server of [release] argocd, with the token of ARGOCD_AUTH_TOKEN, sent
// only when ARGOCD_SERVER names that server: one
// GET, five seconds at most. cacheDir holds the config repos' clones,
// which tell whether Argo CD has seen an overlay's newest commit. It
// writes nothing, there or here.
func (b *Board) Deployments(ctx context.Context, envs []ship.EnvState, cacheDir string) Deployments {
	d := Deployments{Configured: b.Config.Release.Argocd != "", Targets: []Deployment{}}
	if !d.Configured {
		return d
	}
	token := os.Getenv(ArgoTokenEnv)
	if token == "" {
		d.Problem = "set " + ArgoTokenEnv + " to a read-only Argo CD token where git-board runs"
		return d
	}
	// the address is the working tree's file, which a branch can change:
	// the token goes only to the server the environment names too
	if u, err := url.Parse(b.Config.Release.Argocd); err != nil || !strings.EqualFold(u.Host, argoHost(os.Getenv(ArgoServerEnv))) {
		d.Problem = "the Argo CD token isn't sent: " + ArgoServerEnv + " doesn't name the server of [release] argocd. Set it to that server's host where git-board runs"
		return d
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	apps, err := argocd.Apps(ctx, http.DefaultClient, b.Config.Release.Argocd, token)
	if err != nil {
		d.Problem = "Argo CD not reached: " + err.Error()
		return d
	}
	for _, e := range envs {
		for _, t := range e.Targets {
			dep := Deployment{Env: e.Name, Target: t.Name}
			if a, ok := argocd.For(apps, t.Repo, t.Path); ok {
				dep.App, dep.Sync, dep.Health = a.Name, a.Sync, a.Health
				if c, err := ship.OpenConfigRepo(ctx, cacheDir, t.Repo); err == nil && t.Since != nil && a.Revision != "" {
					has, err := ship.IsAncestor(ctx, c.Dir, t.Since.Commit, a.Revision)
					dep.Behind = err == nil && !has
				}
			}
			d.Targets = append(d.Targets, dep)
		}
	}
	return d
}

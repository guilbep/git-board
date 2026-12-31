package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/forgejo"
	"github.com/guilbep/git-board/forge/github"
	"github.com/guilbep/git-board/forge/gitlab"
)

// The login of a forge's host, for what is no board: home (ADR 0026). The
// token is found and kept as a board's is (tokens.go, ADR 0010).

// HostLogin is who a forge says you are, or why it does not say.
type HostLogin struct {
	Host    string `json:"host"`
	Kind    string `json:"kind"`
	Login   string `json:"login,omitempty"`
	Source  string `json:"source,omitempty"`  // where the token is
	Problem string `json:"problem,omitempty"` // it was refused, or the forge did not answer
	Device  bool   `json:"device,omitempty"`  // it can log in in the browser
}

// hostPatience is how long a forge has to say who a token is.
const hostPatience = 10 * time.Second

// noLogin is the reason of a host without a token.
type noLogin struct{ error }

// hostForge is the host as a forge of no project.
func hostForge(host, kind string) forge.Table {
	return forge.Table{Name: host, Kind: kind, Host: host, Project: "-/-"}
}

// LoginAt asks the host who you are there.
func LoginAt(ctx context.Context, host, kind string) HostLogin {
	f := hostForge(host, kind)
	out := HostLogin{Host: host, Kind: kind, Device: DeviceLogin(f)}
	ctx, cancel := context.WithTimeout(ctx, hostPatience)
	defer cancel()
	o, err := OpenOrganization(ctx, issues.Place{Host: host, Path: "-"}, kind)
	if errors.As(err, &noLogin{}) {
		return out
	}
	out.Source = tokenSource(f, "")
	switch {
	case ctx.Err() != nil:
		out.Problem = host + " did not answer"
	case err != nil:
		out.Problem = err.Error()
	default:
		out.Login = o.Login
	}
	return out
}

// KeepToken asks the host whose a token is, and keeps it for that login in
// git's credential helper. One that the host refuses is not kept.
func KeepToken(ctx context.Context, host, kind, token string) (string, error) {
	token = strings.TrimSpace(token)
	if token == "" || strings.ContainsAny(token, "\r\n\x00") {
		return "", &Error{Class: Usage, Code: "invalid", Err: errors.New("a token is one line of text")}
	}
	f := hostForge(host, kind)
	ask, cancel := context.WithTimeout(ctx, hostPatience)
	defer cancel()
	var me forge.Account
	var err error
	switch kind {
	case "gitlab":
		me, err = gitlab.Whose(ask, baseURL(f), token)
	case "forgejo":
		me, err = forgejo.Whose(ask, baseURL(f), token)
	default:
		o := githubAt(host)
		o.Project = f.Project
		o.Token = func(context.Context, forge.Account) (string, error) { return token, nil }
		var g *github.Forge
		if g, err = github.New(ask, o); err == nil {
			me, err = g.Me(ask)
		}
	}
	if err != nil {
		if github.Refused(err) || strings.Contains(err.Error(), ": 401 ") {
			err = &Error{Class: Usage, Code: "invalid", Err: fmt.Errorf("%s refuses this token", host)}
		}
		return "", err
	}
	return me.Login, StoreToken(ctx, f, me.Login, token)
}

// githubAt is how a GitHub host is reached.
func githubAt(host string) github.Options {
	o := github.Options{Host: host}
	if base := baseURL(forge.Table{Kind: "github", Host: host}); strings.HasPrefix(base, "http://") { // a loopback host: a test's
		o.API = base + "/api/v3"
	} else if host == "github.com" {
		o.API = GitHubAPI
	}
	return o
}

// CanLogInAt says whether a host has the device flow.
func CanLogInAt(host, kind string) bool { return DeviceLogin(hostForge(host, kind)) }

// StartDeviceAt starts the device flow for a host (device.go).
func StartDeviceAt(ctx context.Context, host, kind string) (*Device, error) {
	return startDevice(ctx, hostForge(host, kind), false)
}

// ParseHost reads the host of a forge, and its kind: named, or what the host
// says.
func ParseHost(name, kind string) (string, string, error) {
	host := strings.ToLower(strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(name), "https://"), "/"))
	if _, ok := issues.NewPlace(host, "x"); !ok {
		return "", "", &Error{Class: Usage, Err: fmt.Errorf("%s: name the forge's host, as gitlab.example.org", PlainLine(name))}
	}
	kind, err := OrganizationKind(host, kind)
	return host, kind, err
}

// LoginsAt asks each host, all at once.
func LoginsAt(ctx context.Context, hosts []HostLogin) []HostLogin {
	out := slices.Clone(hosts)
	var wg sync.WaitGroup
	for i := range out {
		wg.Go(func() { out[i] = LoginAt(ctx, out[i].Host, out[i].Kind) })
	}
	wg.Wait()
	return out
}

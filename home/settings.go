package home

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/forge"
)

// Notifies says whether home shows a notification of what is new: as the
// person chose, else as it was started.
func Notifies(started bool) bool {
	if on := NotifiesSet(); on != nil {
		return *on
	}
	return started
}

// NotifiesSet is the person's choice, nil for none.
func NotifiesSet() *bool {
	s, err := readSettings()
	if err != nil {
		return nil
	}
	return s.Notify
}

// SetNotifies keeps that choice.
func SetNotifies(ctx context.Context, on bool) error {
	return changeSettings(ctx, func(s *homeSettings) { s.Notify = &on })
}

// Logins asks each forge of this folder who you are there: those of the
// organizations, then those that the clones come from; GitHub without any.
func (h *Home) Logins(ctx context.Context) ([]app.HostLogin, error) {
	settings, err := readSettings()
	if err != nil {
		return nil, err
	}
	var out []app.HostLogin
	add := func(host, kind string) {
		if host != "" && kind != "" && !slices.ContainsFunc(out, func(l app.HostLogin) bool { return l.Host == host }) {
			out = append(out, app.HostLogin{Host: host, Kind: kind})
		}
	}
	for _, o := range settings.Organizations {
		host, _, _ := strings.Cut(o.Place, "/")
		add(host, o.Kind)
	}
	for _, r := range h.Now().Repositories {
		host, _, _ := strings.Cut(r.Origin, "/")
		add(host, forge.KindOf(host))
	}
	if len(out) == 0 {
		add("github.com", "github")
	}
	var wg sync.WaitGroup
	for i := range out {
		wg.Go(func() { out[i] = app.LoginAt(ctx, out[i].Host, out[i].Kind) })
	}
	wg.Wait()
	return out, nil
}

// ParseHost reads the host of a forge, and its kind: named, or what the host
// says.
func ParseHost(name, kind string) (string, string, error) {
	host := strings.ToLower(strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(name), "https://"), "/"))
	if _, ok := issues.NewPlace(host, "x"); !ok {
		return "", "", &app.Error{Class: app.Usage, Err: fmt.Errorf("%s: name the forge's host, as gitlab.example.org", app.PlainLine(name))}
	}
	kind, err := app.OrganizationKind(host, kind)
	return host, kind, err
}

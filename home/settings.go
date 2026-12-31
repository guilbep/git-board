package home

import (
	"context"
	"slices"
	"strings"

	"github.com/guilbep/git-board/app"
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
	out, err := h.hosts()
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		out = []app.HostLogin{{Host: "github.com", Kind: "github"}}
	}
	return app.LoginsAt(ctx, out), nil
}

// hosts are those forges, not asked.
func (h *Home) hosts() ([]app.HostLogin, error) {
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
	return out, nil
}

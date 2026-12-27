package home

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/domain/issues"
)

// Fork is a copy of a repository in the person's own account.
type Fork struct {
	From string `json:"from"` // host/path
	To   string `json:"to"`
	Dir  string `json:"dir,omitempty"` // its code, once it is here
}

// Fork says where a repository of the list would be forked to, and with do
// forks it on its forge and gets the fork's code, whose remote "upstream" is
// the first one.
func (h *Home) Fork(ctx context.Context, repository string, do bool) (Fork, error) {
	usage := func(format string, a ...any) error {
		return &app.Error{Class: app.Usage, Err: fmt.Errorf(format, a...)}
	}
	from := ""
	for _, r := range h.Now().Repositories {
		if r.Path == repository {
			from = cmp.Or(r.Address, r.Origin)
		}
	}
	host, at, _ := strings.Cut(from, "/")
	p, ok := issues.NewPlace(host, at)
	if !ok || !strings.Contains(at, "/") {
		return Fork{}, usage("it has no forge that home knows")
	}
	kind := ""
	_, all, err := h.organizations()
	if err != nil {
		return Fork{}, err
	}
	for _, o := range all {
		if strings.EqualFold(o.at().Host, host) {
			kind = o.Kind
		}
	}
	if kind, err = app.OrganizationKind(host, kind); err != nil {
		return Fork{}, err
	}
	if do {
		release, err := h.alone(ctx, "forks "+from)
		if err != nil {
			return Fork{}, err
		}
		defer release()
	}
	ctx, org, end, err := h.open(ctx, Organization{Place: host + "/" + path.Dir(at), Kind: kind})
	if err != nil {
		return Fork{}, err
	}
	defer end()
	out := Fork{From: p.String(), To: host + "/" + org.Login + "/" + path.Base(at)}
	if strings.EqualFold(out.From, out.To) {
		return out, usage("%s is in your own account already", from)
	}
	if !do {
		return out, nil
	}
	fork, err := org.Fork(ctx, at)
	if err != nil {
		return out, app.Waited(ctx, err)
	}
	to, ok := issues.NewPlace(host, fork)
	if !ok || unsafe(fork) != "" {
		return out, fmt.Errorf("%s named the fork %s: home makes no folder for that", host, app.PlainLine(fork))
	}
	out.To = to.String()
	url, login := org.Git(fork)
	// the forge copies the code after it answers
	for wait := time.Second; ; wait *= 2 {
		text, err := h.asPersonSays(ctx, h.o.Cache, login, "ls-remote", "--quiet", url, "HEAD")
		if err == nil && len(text) > 0 {
			break
		}
		if ctx.Err() != nil || wait > 16*time.Second {
			return out, errors.Join(ctx.Err(), err, fmt.Errorf("%s is made, and its code is not there yet: get it in a moment", out.To))
		}
		select {
		case <-time.After(wait):
		case <-ctx.Done():
		}
	}
	if out.Dir, err = h.cloneTo(ctx, to, url, login); err != nil {
		return out, fmt.Errorf("%s is made. Its code did not come: %w", out.To, err)
	}
	return out, h.asPerson(ctx, out.Dir, nil, "remote", "add", "upstream", app.CloneURL(host, at))
}

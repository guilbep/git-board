package home

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/domain/issues"
)

// Shown is one issue, read here without opening its board
// (docs/plans/257-home.md, 16).
type Shown struct {
	Repository string `json:"repository"`
	issues.Thread
	// Read: its repository has no board, and home read it on its forge
	Read bool `json:"read,omitempty"`
	// Branch is the name that a branch for it gets, by its repository's rule
	Branch string `json:"branch,omitempty"`
	// Later says that its comments are not read yet
	Later  string         `json:"later,omitempty"`
	Schema *issues.Schema `json:"-"` // its board's fields
}

// Issue finds an issue by its full address, or by its repository's path in
// the list, # and its number or id: an issue that is on no forge has no
// address.
func (h *Home) Issue(ctx context.Context, name string) (Shown, error) {
	repos, _, err := h.repos(ctx)
	if err != nil {
		return Shown{}, err
	}
	now := time.Now()
	show := func(r Repo, name string) (out Shown, err error) {
		err = h.with(ctx, r, now, func(ctx context.Context, b *app.Reader, k keptRows) error {
			th, err := b.Show(ctx, name)
			out = Shown{Repository: r.Path, Thread: th, Schema: b.Schema()}
			if err == nil {
				out.Branch = b.BranchName(th.Issue)
			}
			if k.rows.repo.Issues && err == nil {
				out.fromForge(r)
			}
			return err
		})
		return out, err
	}
	if at := strings.LastIndex(name, "#"); at > 0 {
		for _, r := range repos {
			// a number at a name that is another repository's now is that one's
			if r.Path == name[:at] && !(r.unnamed && len(name)-at < 40) {
				if out, err := show(r, name[at+1:]); err == nil || !errors.Is(err, issues.ErrNotFound) {
					return out, err
				}
			}
		}
	}
	a, err := issues.ParseAddress(name)
	if err != nil {
		return Shown{}, fmt.Errorf("%w: %s: name it by its full address, as github.com/lab-a/project#12", issues.ErrNotFound, app.PlainLine(name))
	}
	// the repositories that answer to the place; with none, those that know
	// the issue by a link: a board can be on two forges
	has, unread := make([]bool, len(repos)), make([]bool, len(repos))
	h.each(len(repos), func(i int) {
		err := h.with(ctx, repos[i], now, func(ctx context.Context, b *app.Reader, k keptRows) error {
			has[i] = b.Has(ctx, a.Place)
			if k.rows.repo.Issues && repos[i].unnamed {
				return issues.ErrNotFound // the address is another one's
			}
			return nil
		})
		unread[i] = err != nil
	})
	var first error
	ask := func(among func(i int) bool) (Shown, bool) {
		for i, r := range repos {
			if !among(i) || unread[i] {
				continue
			}
			out, err := show(r, name)
			if err == nil {
				return out, true
			}
			if e := (*issues.ElsewhereError)(nil); first == nil && !errors.As(err, &e) {
				first = err
			}
		}
		return Shown{}, false
	}
	if out, ok := ask(func(i int) bool { return has[i] }); ok {
		return out, nil
	}
	if first == nil {
		if out, ok := ask(func(i int) bool { return !has[i] }); ok {
			return out, nil
		}
	}
	if err := ctx.Err(); err != nil {
		return Shown{}, err
	}
	if first != nil {
		return Shown{}, first
	}
	return Shown{}, fmt.Errorf("%w: no repository of this folder that can be read has %s", issues.ErrNotFound, a)
}

// fromForge completes an issue of a repository without a board.
func (s *Shown) fromForge(r Repo) {
	s.Read = true
	number := s.Number
	if len(s.Forges) > 0 {
		number = s.Forges[0].Number
	}
	if at, _ := readIssuesState(r.issues); at.Wait[number] != (waiting{}) {
		s.Later = "its comments are not read yet: a refresh reads them"
	}
	if r.unnamed { // its page and its address are another repository's
		s.Address, s.Link, s.Forges = "", "", nil
	}
}

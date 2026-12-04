package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/guilbep/git-board/domain/people"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/github"
	"github.com/guilbep/git-board/kernel"
)

// ErrNoSuchServer is an account asked on a server git-board can't ask:
// not one of the board's forges, and not github.com.
var ErrNoSuchServer = errors.New("not a forge of this board, nor github.com")

// AccountServers are the servers an account can be found on: the hosts
// of the board's forges, and github.com, whose users are public.
func (b *Board) AccountServers(ctx context.Context) ([]string, error) {
	tables, err := b.FoundForges(ctx, func(string) {})
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, f := range tables {
		if !slices.Contains(out, f.Host) {
			out = append(out, f.Host)
		}
	}
	if !slices.Contains(out, "github.com") {
		out = append(out, "github.com")
	}
	return out, nil
}

// FindAccount asks server who login is there: one request, nothing
// written. A forge of the board answers with its posting account's token;
// github.com, when the board has no forge there, with none.
func (b *Board) FindAccount(ctx context.Context, server, login string) (people.Account, error) {
	login = strings.TrimPrefix(strings.TrimSpace(login), "@")
	if login == "" || strings.ContainsAny(login, "/?#\\ \r\n\x00") {
		return people.Account{}, fmt.Errorf("%w: a login, like ada", people.ErrBadValue)
	}
	tables, err := b.FoundForges(ctx, func(string) {})
	if err != nil {
		return people.Account{}, err
	}
	var a forge.Account
	i := slices.IndexFunc(tables, func(f forge.Table) bool { return f.Host == server })
	switch {
	case i >= 0:
		f, err := OpenForge(ctx, tables[i])
		if err != nil {
			return people.Account{}, fmt.Errorf("forge %s: %w", tables[i].Name, err)
		}
		u, ok := f.(forge.UserFinder)
		if !ok {
			return people.Account{}, fmt.Errorf("%w: %s", ErrNoSuchServer, server)
		}
		if a, err = u.User(ctx, login); err != nil {
			return people.Account{}, fmt.Errorf("%s on %s: %w", login, server, err)
		}
	case server == "github.com":
		if a, err = github.PublicUser(ctx, GitHubAPI, login); err != nil {
			return people.Account{}, fmt.Errorf("%s on github.com: %w", login, err)
		}
	default:
		return people.Account{}, fmt.Errorf("%w: %s", ErrNoSuchServer, server)
	}
	return people.Account{Server: server, ID: a.ID, Login: a.Login, Avatar: people.AvatarOn(server, a.Avatar)}, nil
}

// AddAccountByLogin gives person id the account login has on server.
func (b *Board) AddAccountByLogin(ctx context.Context, id kernel.ID, server, login string) (people.Account, error) {
	a, err := b.FindAccount(ctx, server, login)
	if err != nil {
		return people.Account{}, err
	}
	return a, b.People.AddAccount(ctx, id, a)
}

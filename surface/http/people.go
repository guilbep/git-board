package httpapi

import (
	"context"
	"errors"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/domain/people"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/kernel"
)

// Settings › People: every person with its accounts, an account added by
// its login, one removed, and two persons said to be one human
// (data-model.md, One human).

type everyoneRes struct {
	Items []people.Listed `json:"items"`
	// Servers are where an account can be found by its login.
	Servers []string `json:"servers"`
}

func everyone(ctx context.Context, _ none) (everyoneRes, error) {
	b := board(ctx)
	ps, err := b.People.Everyone(ctx)
	if err != nil {
		return everyoneRes{}, err
	}
	servers, err := b.AccountServers(ctx)
	if err != nil {
		servers = []string{"github.com"} // the list still shows
	}
	return everyoneRes{Items: ps, Servers: servers}, nil
}

// personID is the person a path names, by its id or a prefix of it.
func personID(ctx context.Context, field, prefix string) (kernel.ID, error) {
	id, err := people.Kind.Resolve(ctx, board(ctx).People.Board, prefix)
	return id, on(field, err)
}

// usage makes the request's own mistakes its own: a bad value, a server
// git-board can't ask, a login the forge doesn't know.
func usage(field string, err error) error {
	if errors.Is(err, people.ErrBadValue) || errors.Is(err, people.ErrNoAccount) || errors.Is(err, app.ErrNoSuchServer) || errors.Is(err, forge.ErrNotFound) {
		return invalid(field, err)
	}
	return on(field, err)
}

type addAccountReq struct {
	ID     string `path:"id"`
	Server string `json:"server"`
	Login  string `json:"login"`
}

func addAccount(ctx context.Context, r addAccountReq) (everyoneRes, error) {
	id, err := personID(ctx, "id", r.ID)
	if err != nil {
		return everyoneRes{}, err
	}
	if _, err := board(ctx).AddAccountByLogin(ctx, id, r.Server, r.Login); err != nil {
		return everyoneRes{}, usage("login", err)
	}
	return everyone(ctx, none{})
}

type removeAccountReq struct {
	ID      string `path:"id"`
	Server  string `path:"server"`
	Account string `path:"account"`
}

func removeAccount(ctx context.Context, r removeAccountReq) (everyoneRes, error) {
	id, err := personID(ctx, "id", r.ID)
	if err != nil {
		return everyoneRes{}, err
	}
	if err := board(ctx).People.RemoveAccount(ctx, id, r.Server, r.Account); err != nil {
		return everyoneRes{}, usage("account", err)
	}
	return everyone(ctx, none{})
}

type samePersonReq struct {
	ID    string `path:"id"`
	Other string `json:"other"`
	Name  string `json:"name"` // the name the two show under; "" keeps the first's
}

func samePerson(ctx context.Context, r samePersonReq) (everyoneRes, error) {
	id, err := personID(ctx, "id", r.ID)
	if err != nil {
		return everyoneRes{}, err
	}
	other, err := personID(ctx, "other", r.Other)
	if err != nil {
		return everyoneRes{}, err
	}
	if err := board(ctx).People.Join(ctx, id, other, r.Name); err != nil {
		return everyoneRes{}, usage("other", err)
	}
	return everyone(ctx, none{})
}

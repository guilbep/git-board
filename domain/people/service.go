package people

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/guilbep/git-board/kernel"
)

// ErrNoMe is a write with no one chosen to write as.
var ErrNoMe = errors.New("choose who you write as first")

// Service is the people domain on an open board.
type Service struct {
	Board   *kernel.Board
	Avatars Avatars
	Me      kernel.ID // board.me; "" for no one
	// SetMe writes board.me, the clone's own choice.
	SetMe func(ctx context.Context, id kernel.ID) error
}

// Whom is who writes: their id, or ErrNoMe.
func (s *Service) Whom() (kernel.ID, error) {
	if s.Me == "" {
		return "", ErrNoMe
	}
	return s.Me, nil
}

// WhoAmI is the person who writes, as a surface shows them; false when no
// one is chosen.
func (s *Service) WhoAmI(ctx context.Context) (Who, bool, error) {
	if s.Me == "" {
		return Who{}, false, nil
	}
	d, err := Read(ctx, s.Board, s.Avatars)
	if err != nil {
		return Who{}, false, err
	}
	if _, ok := d.ByID[s.Me]; !ok {
		return Who{}, false, fmt.Errorf("%w: you, person %s", kernel.ErrNotFound, s.Me)
	}
	return d.Who(s.Me), true, nil
}

// List is everyone on the board, by name then id.
func (s *Service) List(ctx context.Context) ([]Who, error) {
	d, err := Read(ctx, s.Board, s.Avatars)
	if err != nil {
		return nil, err
	}
	out := make([]Who, 0, len(d.ByID))
	for id := range d.ByID {
		if d.First(id) == id { // one human once
			out = append(out, d.Who(id))
		}
	}
	slices.SortFunc(out, func(x, y Who) int { return cmp.Or(cmp.Compare(x.Name, y.Name), cmp.Compare(x.ID, y.ID)) })
	return out, nil
}

// ErrExists is a person made twice.
var ErrExists = errors.New("on the board already")

// New makes a person and writes as them. Who writes now makes them, or
// no one: the first person of a board. One with the same name and email
// is refused, and named.
func (s *Service) New(ctx context.Context, name, email string) (Who, error) {
	if name == "" {
		return Who{}, errors.New("no name: pass --name, or set git config user.name")
	}
	d, err := Read(ctx, s.Board, s.Avatars)
	if err != nil {
		return Who{}, err
	}
	for id, p := range d.ByID {
		if p.Name == name && strings.EqualFold(p.Email, email) {
			return Who{}, fmt.Errorf("%s <%s> is %w, as %.8s: git board me %.8s", name, email, ErrExists, id, id)
		}
	}
	data, _ := json.Marshal(struct {
		Name  string `json:"name"`
		Email string `json:"email"`
	}{name, email})
	e, err := Kind.Create(ctx, s.Board, "", kernel.Op{Kind: "create", Author: string(s.Me), Time: time.Now().Unix(), Data: data})
	if err != nil {
		return Who{}, err
	}
	if err := s.SetMe(ctx, e.ID); err != nil {
		return Who{}, err
	}
	s.Me = e.ID
	return Directory{ByID: map[kernel.ID]Person{e.ID: e.State}, Avatars: s.Avatars}.Who(e.ID), nil
}

// Adopt writes as the person a prefix names.
func (s *Service) Adopt(ctx context.Context, prefix string) error {
	id, err := Kind.Resolve(ctx, s.Board, prefix)
	if err != nil {
		return err
	}
	if err := s.SetMe(ctx, id); err != nil {
		return err
	}
	s.Me = id
	return nil
}

// Listed is a person in the list that manages people: every person, each
// with its own accounts, and the one it is shown as when it shares an
// account with another (data-model.md, One human). The email stays out.
type Listed struct {
	Who
	Accounts []Account `json:"accounts"`
	ShownAs  kernel.ID `json:"shown_as,omitempty"` // the first of its group, when it isn't it
	You      bool      `json:"you,omitempty"`
}

// Everyone is every person, by name then id, each with its own name and
// accounts, and its group's picture.
func (s *Service) Everyone(ctx context.Context) ([]Listed, error) {
	d, err := Read(ctx, s.Board, s.Avatars)
	if err != nil {
		return nil, err
	}
	out := make([]Listed, 0, len(d.ByID))
	for id, p := range d.ByID {
		l := Listed{Who: d.Who(id), Accounts: p.Accounts, You: id == s.Me}
		l.ID, l.Name = id, p.Name
		if ls := p.Logins(); len(ls) > 0 {
			l.Login = ls[0]
		}
		if f := d.First(id); f != id {
			l.ShownAs = f
		}
		if l.Accounts == nil {
			l.Accounts = []Account{}
		}
		out = append(out, l)
	}
	slices.SortFunc(out, func(x, y Listed) int { return cmp.Or(cmp.Compare(x.Name, y.Name), cmp.Compare(x.ID, y.ID)) })
	return out, nil
}

// do writes ops on person id as who writes now.
func (s *Service) do(ctx context.Context, id kernel.ID, ops ...kernel.Op) error {
	me, err := s.Whom()
	if err != nil {
		return err
	}
	if len(ops) == 0 {
		return nil
	}
	now := time.Now().Unix()
	for i := range ops {
		ops[i].Author, ops[i].Time = string(me), now
	}
	_, err = Kind.Do(ctx, s.Board, id, func(kernel.Entity[Person]) ([]kernel.Op, error) { return ops, nil })
	return err
}

func accountOp(kind string, a Account) kernel.Op {
	data, _ := json.Marshal(a)
	return kernel.Op{Kind: kind, Data: data}
}

// AddAccount gives person id an account, or follows its login.
func (s *Service) AddAccount(ctx context.Context, id kernel.ID, a Account) error {
	if a.Server == "" || a.ID == "" || a.Login == "" {
		return fmt.Errorf("%w: an account needs its server, id and login", ErrBadValue)
	}
	a.Avatar = AvatarOn(a.Server, a.Avatar)
	return s.do(ctx, id, accountOp("add-account", a))
}

// RemoveAccount takes an account from person id.
func (s *Service) RemoveAccount(ctx context.Context, id kernel.ID, server, account string) error {
	return s.do(ctx, id, accountOp("remove-account", Account{Server: server, ID: account}))
}

// ErrNoAccount is a join of two persons with no forge account between
// them: nothing says they are one.
var ErrNoAccount = errors.New("neither has a forge account: add one first")

// Join says that persons x and y are one human: each takes the accounts
// of the other, so they share them, and every surface shows both as the
// one whose id sorts first. name, when given, becomes that one's name.
// Nothing is lost: each keeps its operations, and removing the shared
// accounts from one parts them again.
func (s *Service) Join(ctx context.Context, x, y kernel.ID, name string) error {
	if x == y {
		return fmt.Errorf("%w: a person is already themselves", ErrBadValue)
	}
	d, err := Read(ctx, s.Board, s.Avatars)
	if err != nil {
		return err
	}
	px, okx := d.ByID[x]
	py, oky := d.ByID[y]
	if !okx {
		return fmt.Errorf("%w: person %s", kernel.ErrNotFound, x)
	}
	if !oky {
		return fmt.Errorf("%w: person %s", kernel.ErrNotFound, y)
	}
	if len(px.Accounts)+len(py.Accounts) == 0 {
		return ErrNoAccount
	}
	missing := func(from, to Person) []kernel.Op {
		var ops []kernel.Op
		for _, a := range from.Accounts {
			if !slices.ContainsFunc(to.Accounts, func(b Account) bool { return a.Server == b.Server && a.ID == b.ID }) {
				ops = append(ops, accountOp("add-account", a))
			}
		}
		return ops
	}
	toX, toY := missing(py, px), missing(px, py)
	if first := min(d.First(x), d.First(y)); name != "" && name != d.ByID[first].Name {
		data, _ := json.Marshal(struct {
			Name string `json:"name"`
		}{name})
		op := kernel.Op{Kind: "set-name", Data: data}
		switch first {
		case x:
			toX = append(toX, op)
		case y:
			toY = append(toY, op)
		default: // the first of a group either is already in
			if err := s.do(ctx, first, op); err != nil {
				return err
			}
		}
	}
	if err := s.do(ctx, x, toX...); err != nil {
		return err
	}
	return s.do(ctx, y, toY...)
}

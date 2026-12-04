// Package people is the person kind: who makes operations, their name,
// email and forge accounts (docs/spec/data-model.md, People), and how a
// person shows on a surface.
package people

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/guilbep/git-board/kernel"
	"github.com/guilbep/git-board/kernel/pack"
)

// Account is one user on one forge server, named by (Server, ID). Avatar
// is the address of its picture as the forge gave it, kept only when it
// is on the forge's own host (AvatarOn).
type Account struct {
	Server string `json:"server"`
	ID     string `json:"id"`
	Login  string `json:"login"`
	Avatar string `json:"avatar,omitempty"`
}

// AvatarOn is raw when it is a picture's address on server itself, over
// https, else "". An address elsewhere is refused: GitLab answers with a
// Gravatar address for a user with no picture, and that holds a hash of
// their email. It is checked when written and again when read, as a
// record comes from any clone.
func AvatarOn(server, raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host != server || u.User != nil || len(raw) > 2000 {
		return ""
	}
	return raw
}

// Person is a person's state, and its row: small, every list reads all.
type Person struct {
	ID       kernel.ID `json:"id"`
	Name     string    `json:"name"`
	Email    string    `json:"email"`
	Accounts []Account `json:"accounts"` // sorted by (Server, ID), unique by both
	made     bool      // a create was applied
}

// Kind is the person kind.
var Kind = kernel.Define(kernel.Spec[Person, Person]{
	Name:  "person",
	Rev:   2,
	New:   func(id kernel.ID) Person { return Person{ID: id} },
	Apply: apply,
	Index: func(p *Person) kernel.Doc[Person] {
		d := kernel.Doc[Person]{Row: *p}
		for _, a := range p.Accounts {
			d.Terms = append(d.Terms, "account:"+a.Server+"/"+a.ID)
		}
		return d
	},
})

var (
	ErrUnknownOp = errors.New("people: unknown operation")
	ErrBadValue  = errors.New("people: bad value")
)

var ops = []string{"create", "set-name", "set-email", "add-account", "remove-account"}

// data is the union of every operation's data.
type data struct {
	Name   string `json:"name"`
	Email  string `json:"email"`
	Server string `json:"server"`
	ID     string `json:"id"`
	Login  string `json:"login"`
	Avatar string `json:"avatar"`
}

// apply is one operation, as data-model.md › Person state says. Only an
// operation of the first pack, whose hash is the person's id, may have no
// author.
func apply(p *Person, e kernel.Entry) error {
	if !slices.Contains(ops, e.Kind) {
		return fmt.Errorf("%w: %q, operation %s", ErrUnknownOp, e.Kind, e.ID)
	}
	var d data
	ok := pack.Fields(e.Data, func(k string, r *pack.Reader) error {
		switch strings.ToLower(k) {
		case "name":
			return r.String(&d.Name)
		case "email":
			return r.String(&d.Email)
		case "server":
			return r.String(&d.Server)
		case "id":
			return r.String(&d.ID)
		case "login":
			return r.String(&d.Login)
		case "avatar":
			return r.String(&d.Avatar)
		}
		return r.Skip()
	})
	if !ok && len(e.Data) > 0 { // not plain: as v1's encoding/json reads it
		d = data{}
		if err := json.Unmarshal(e.Data, &d); err != nil {
			return fmt.Errorf("people: operation %s: %w", e.ID, err)
		}
	}
	if !p.made && e.Kind != "create" {
		return fmt.Errorf("people: the first operation is %q, want create", e.Kind)
	}
	if e.Author == "" && e.ID.Pack() != p.ID {
		return fmt.Errorf("people: operation %s has no author", e.ID)
	}
	bad := func(field string) error { return fmt.Errorf("%w: empty %s, operation %s", ErrBadValue, field, e.ID) }
	switch e.Kind {
	case "create", "set-name":
		if d.Name == "" {
			return bad("name")
		}
	case "add-account", "remove-account":
		if d.Server == "" {
			return bad("server")
		}
		if d.ID == "" {
			return bad("id")
		}
		if e.Kind == "add-account" && d.Login == "" {
			return bad("login")
		}
	}
	same := func(a Account) bool { return a.Server == d.Server && a.ID == d.ID }
	switch e.Kind {
	case "create":
		if p.made {
			return fmt.Errorf("people: second create, operation %s", e.ID)
		}
		p.made, p.Name, p.Email, p.Accounts = true, d.Name, d.Email, []Account{}
	case "set-name":
		p.Name = d.Name
	case "set-email":
		p.Email = d.Email
	case "add-account":
		a := Account{Server: d.Server, ID: d.ID, Login: d.Login, Avatar: AvatarOn(d.Server, d.Avatar)}
		if i := slices.IndexFunc(p.Accounts, same); i >= 0 {
			if a.Avatar == "" { // an operation that names no picture keeps the one known
				a.Avatar = p.Accounts[i].Avatar
			}
			p.Accounts[i] = a
			break
		}
		i, _ := slices.BinarySearchFunc(p.Accounts, a, func(x, y Account) int {
			return cmp.Or(strings.Compare(x.Server, y.Server), strings.Compare(x.ID, y.ID))
		})
		p.Accounts = slices.Insert(p.Accounts, i, a)
	case "remove-account":
		p.Accounts = slices.DeleteFunc(p.Accounts, same)
	}
	return nil
}

// Logins are a person's logins on forges, each once, in their accounts'
// order.
func (p Person) Logins() []string {
	var res []string
	for _, a := range p.Accounts {
		if !slices.Contains(res, a.Login) {
			res = append(res, a.Login)
		}
	}
	return res
}

// Who is a person as a surface shows them: their first forge login, and
// their picture. The email stays out.
type Who struct {
	ID        kernel.ID `json:"id"`
	Name      string    `json:"name"`
	Login     string    `json:"login,omitempty"`
	AvatarURL string    `json:"avatar_url,omitempty"`
}

// Avatars is where pictures come from: git config board.avatars.
type Avatars string

const (
	Forge    Avatars = "forge"    // github.com accounts (the default)
	Gravatar Avatars = "gravatar" // github.com accounts, then Gravatar
	None     Avatars = "none"     // initials only
)

// ParseAvatars reads board.avatars: forge for anything else.
func ParseAvatars(s string) Avatars {
	switch m := Avatars(strings.ToLower(strings.TrimSpace(s))); m {
	case Gravatar, None:
		return m
	}
	return Forge
}

// avatarSize is the pictures' size, in pixels.
const avatarSize = 88

// Avatar is the person's picture's URL as m allows, "" for none: their
// GitHub account's (its numeric id, never a login), else the one another
// forge gave for an account of theirs, else with Gravatar their email's.
func (p Person) Avatar(m Avatars) string {
	if m == None {
		return ""
	}
	if u := forgeAvatar(p.Accounts); u != "" {
		return u
	}
	email := strings.ToLower(strings.TrimSpace(p.Email))
	if m != Gravatar || email == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(email))
	q := url.Values{"s": {strconv.Itoa(avatarSize)}, "d": {"404"}}
	return "https://gravatar.com/avatar/" + hex.EncodeToString(sum[:]) + "?" + q.Encode()
}

// forgeAvatar is the picture of the first github.com account, else the
// first one a forge gave, on its own host.
func forgeAvatar(as []Account) string {
	for _, a := range as {
		if a.Server != "github.com" {
			continue
		}
		if _, err := strconv.ParseUint(a.ID, 10, 64); err != nil {
			continue
		}
		return "https://avatars.githubusercontent.com/u/" + a.ID + "?s=" + strconv.Itoa(avatarSize)
	}
	for _, a := range as {
		if u := AvatarOn(a.Server, a.Avatar); u != "" {
			return u
		}
	}
	return ""
}

// Directory is every person of a board, by id, as a surface names them.
//
// Two persons that hold the same account are one human (data-model.md,
// One human): a surface shows them as the one whose id sorts first, with
// the accounts of all.
type Directory struct {
	ByID    map[kernel.ID]Person
	Avatars Avatars
	logins  map[kernel.ID][]string    // each one's Logins with its group's, read once
	names   map[kernel.ID][]string    // its name, then its logins
	first   map[kernel.ID]kernel.ID   // a person that isn't its group's first: the first
	group   map[kernel.ID][]kernel.ID // a first of several: all of them, sorted
}

// First is the person id is shown as: the one of its group whose id sorts
// first, id itself when it is alone.
func (d Directory) First(id kernel.ID) kernel.ID {
	if f, ok := d.first[id]; ok {
		return f
	}
	return id
}

// Group is every person of id's group, sorted, id's first among them.
func (d Directory) Group(id kernel.ID) []kernel.ID {
	f := d.First(id)
	if g, ok := d.group[f]; ok {
		return g
	}
	return []kernel.ID{f}
}

// accounts are the accounts of id's whole group, the first's first.
func (d Directory) accounts(id kernel.ID) []Account {
	g := d.Group(id)
	if len(g) == 1 {
		return d.ByID[g[0]].Accounts
	}
	var out []Account
	for _, m := range g {
		for _, a := range d.ByID[m].Accounts {
			if !slices.ContainsFunc(out, func(x Account) bool { return x.Server == a.Server && x.ID == a.ID }) {
				out = append(out, a)
			}
		}
	}
	return out
}

// groups joins the persons that share an account.
func (d *Directory) groups() {
	root := map[kernel.ID]kernel.ID{}
	var find func(kernel.ID) kernel.ID
	find = func(x kernel.ID) kernel.ID {
		if r, ok := root[x]; ok && r != x {
			root[x] = find(r)
			return root[x]
		}
		return x
	}
	owner := map[[2]string]kernel.ID{}
	for id, p := range d.ByID {
		for _, a := range p.Accounts {
			k := [2]string{a.Server, a.ID}
			o, ok := owner[k]
			if !ok {
				owner[k] = id
				continue
			}
			if x, y := find(id), find(o); x != y { // the smaller id is the root
				root[max(x, y)] = min(x, y)
			}
		}
	}
	if len(root) == 0 {
		return
	}
	d.first, d.group = map[kernel.ID]kernel.ID{}, map[kernel.ID][]kernel.ID{}
	for id := range d.ByID { // the root of a group is its smallest id
		d.group[find(id)] = append(d.group[find(id)], id)
	}
	for r, g := range d.group {
		if len(g) == 1 {
			delete(d.group, r)
			continue
		}
		slices.Sort(g)
		for _, m := range g[1:] {
			d.first[m] = r
		}
	}
}

// Logins are a person's logins, as Person.Logins, shared: read them,
// never write them.
func (d Directory) Logins(id kernel.ID) []string { return d.logins[id] }

// Names are a person's name then logins, shared: what author: matches.
func (d Directory) Names(id kernel.ID) []string { return d.names[id] }

// Read is the board's people, fresh.
func Read(ctx context.Context, b *kernel.Board, m Avatars) (Directory, error) {
	ls, err := Kind.List(ctx, b, kernel.Query{})
	if err != nil {
		return Directory{}, err
	}
	d := Directory{ByID: make(map[kernel.ID]Person, len(ls)), Avatars: m,
		logins: make(map[kernel.ID][]string, len(ls)), names: make(map[kernel.ID][]string, len(ls))}
	for _, l := range ls {
		d.ByID[l.ID] = l.Row
	}
	d.groups()
	for id := range d.ByID {
		d.logins[id] = Person{Accounts: d.accounts(id)}.Logins()
		names := []string{}
		for _, m := range d.Group(id) { // the first's name first
			if n := d.ByID[m].Name; !slices.Contains(names, n) {
				names = append(names, n)
			}
		}
		d.names[id] = append([]string{names[0]}, d.logins[id]...)
		d.names[id] = append(d.names[id], names[1:]...)
	}
	return d, nil
}

// Who is id as a surface shows them; one not known (not fetched yet)
// shows by its id's first 7 digits.
func (d Directory) Who(id kernel.ID) Who {
	if _, ok := d.ByID[id]; !ok {
		return Who{ID: id, Name: string(id[:min(7, len(id))])}
	}
	p := d.ByID[d.First(id)]
	p.Accounts = d.accounts(id)
	return who(p, d.Avatars)
}

// Own is person id as themselves, whatever group they are in: the list
// one chooses who to write as from names every person.
func (d Directory) Own(id kernel.ID) Who {
	p, ok := d.ByID[id]
	if !ok {
		return d.Who(id)
	}
	return who(p, d.Avatars)
}

func who(p Person, m Avatars) Who {
	w := Who{ID: p.ID, Name: p.Name, AvatarURL: p.Avatar(m)}
	if ls := p.Logins(); len(ls) > 0 {
		w.Login = ls[0]
	}
	return w
}

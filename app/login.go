package app

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/guilbep/git-board/domain/cycle"
	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/domain/people"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/kernel"
)

// What a server that people log in to needs of the board (docs/spec/forge.md,
// Three questions).

// OriginForge is the project of origin: where people log in. The settings name
// it when its address does not.
func (b *Board) OriginForge(ctx context.Context) (forge.Table, error) {
	found, err := b.foundForges(ctx, func(string) {})
	if err != nil {
		return forge.Table{}, err
	}
	syncs := func(t forge.Table) bool { return t.Sync }
	if i := slices.IndexFunc(found, syncs); i >= 0 {
		return found[i], nil
	}
	// a host whose name does not say what it is: the settings do
	named := slices.DeleteFunc(slices.Clone(b.Config.Forges.List), func(t forge.Table) bool { return !syncs(t) })
	if len(named) != 1 {
		return forge.Table{}, errors.New("origin's address does not say which forge it is: name it in one [forges.<name>] table with sync = true, in .git-board.toml")
	}
	return named[0], nil
}

// ForgeURL is a forge's address: http on this computer alone.
func ForgeURL(t forge.Table) string { return baseURL(t) }

// PersonAt is the person of the board who has the account a, "" for none.
// With make, one is made: a login is always the same person, and never one
// that they choose.
func (b *Board) PersonAt(ctx context.Context, a people.Account, name string, make bool) (kernel.ID, error) {
	d, err := people.Read(ctx, b.Kernel, b.People.Avatars)
	if err != nil {
		return "", err
	}
	var has []kernel.ID
	for id, p := range d.ByID {
		if slices.ContainsFunc(p.Accounts, func(x people.Account) bool { return x.Server == a.Server && x.ID == a.ID }) {
			has = append(has, d.First(id))
		}
	}
	if len(has) > 0 || !make {
		slices.Sort(has)
		return append(has, "")[0], nil
	}
	if name == "" {
		name = a.Login
	}
	a.Avatar = people.AvatarOn(a.Server, a.Avatar)
	now := time.Now().Unix()
	who, _ := json.Marshal(map[string]string{"name": name, "email": ""})
	acc, _ := json.Marshal(a)
	e, err := people.Kind.Create(ctx, b.Kernel, "", kernel.Op{Kind: "create", Time: now, Data: who}, kernel.Op{Kind: "add-account", Time: now, Data: acc})
	return e.ID, err
}

// HasRole says that the project gives login a role ([roles]), itself or by a
// team.
func (b *Board) HasRole(login string) bool {
	for _, who := range b.Issues.Schema.Roles {
		if issues.Holds(b.Issues.Schema.Teams, who, login) {
			return true
		}
	}
	return false
}

// WithoutCode is the view for a person who does not see the code: what the
// issue and its people say, and nothing that a branch does. It names what it
// keeps, so that a part made later is hidden until someone thinks about it.
func (v CycleView) WithoutCode() CycleView {
	e := v.Evidence
	c := v.Cycle
	c.Note, c.SecurityLeft = "", ""
	c.Evidence = cycle.Input{Stages: e.Stages, Status: e.Status, Closed: e.Closed, Criteria: e.Criteria, CriteriaProblems: e.CriteriaProblems,
		NoCriteria: e.NoCriteria, Risk: e.Risk, Kind: e.Kind, Author: e.Author, Assignees: e.Assignees, People: e.People, Teams: e.Teams,
		PlanApproval: e.PlanApproval, Solo: e.Solo, PlanReturn: e.PlanReturn, Signoffs: e.Signoffs, Runs: e.Runs, Checks: e.Checks,
		Signed: e.Signed, Uncounted: e.Uncounted}
	return CycleView{Cycle: c, ID: v.ID, Version: v.Version, BodyVersion: v.BodyVersion, Environments: []IssueEnv{}, Reviews: v.Reviews}
}

// KeepTo makes t the only forge that the board knows, whatever its settings
// say: on a server the login is for many projects, and the settings of one
// must not reach another. What they say of its fields there stays.
func (b *Board) KeepTo(t forge.Table) {
	for _, f := range b.Config.Forges.List {
		if f.Kind == t.Kind && f.Host == t.Host && (f.Project == t.Project || f.Project == t.Path) {
			t.Name, t.Fields, t.Way, t.Types = f.Name, f.Fields, f.Way, f.Types
			break
		}
	}
	b.Config.Forges.List, b.Config.Forges.Discover = []forge.Table{t}, false
	b.place.off = true
}

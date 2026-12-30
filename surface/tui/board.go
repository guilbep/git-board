package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/domain/issues"
)

// board is the Backend over an open board: every read and write is the
// application's, as the CLI's.
type board struct {
	ctx context.Context
	b   *app.Board
	me  string // --me, for @me
}

// Over is the Backend of an open board; me is what @me means ("": the
// person who writes). The TUI closes the board when it quits. ctx is no
// snapshot (kernel.Board.Snapshot): each read is of the board as it is now.
func Over(ctx context.Context, b *app.Board, me string) Backend { return &board{ctx, b, me} }

func (o *board) Match(filter string, among []issues.Issue) ([]issues.Issue, error) {
	list, err := o.b.Issues.List(o.ctx, issues.ListReq{Filter: filter, Me: o.me})
	if err != nil {
		return nil, err
	}
	in := map[string]bool{}
	for _, is := range list {
		in[string(is.ID)] = true
	}
	return slices.DeleteFunc(slices.Clone(among), func(is issues.Issue) bool { return !in[string(is.ID)] }), nil
}

func (o *board) Set(id, field, value string) ([]string, string, error) {
	said, err := o.b.Issues.Set(o.ctx, issues.SetReq{Name: id, Assign: []string{field + "=" + value}, MeName: o.me})
	if err != nil {
		return nil, "", err
	}
	labels, err := o.Labels(id)
	return labels, strings.Join(said, "; "), err
}

func (o *board) Labels(id string) ([]string, error) {
	th, err := o.b.Issues.Show(o.ctx, id)
	return th.Labels, err
}

func (o *board) Forges(id string) ([]issues.Forge, error) {
	th, err := o.b.Issues.Show(o.ctx, id)
	return th.Forges, err
}

func (o *board) KeptOff(id string) []string { return o.b.Issues.KeptOff(o.ctx)[id] }

func (o *board) List(filter string) ([]issues.Issue, error) {
	return o.b.Issues.List(o.ctx, issues.ListReq{Filter: filter, Me: o.me})
}

func (o *board) ReadDue() (string, bool) {
	rep, read, _ := o.b.ReadDue(o.ctx) // one that fails says it by the age
	if !read {
		return "", false
	}
	return fmt.Sprintf("the forges were read just now: %d new, %d changed", rep.Created, rep.Updated), rep.Created+rep.Updated > 0
}

func (o *board) Age() string { return o.b.ReadWords(o.ctx, time.Now()) }

func (o *board) Close() error { return o.b.Close() }

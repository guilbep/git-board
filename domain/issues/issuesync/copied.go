package issuesync

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/kernel"
	bsync "github.com/guilbep/git-board/sync"
)

// A copy of a project's issues, filled a page at a time by one who only
// reads there (docs/plans/257-home.md, 15): a Pull of what a list has, and
// its comments after that.

// errReads is what a Source answers to a write.
var errReads = errors.New("a copy of a forge's issues writes nothing there")

// Source is a project whose issues were read already. It asks nobody, and
// has no way to write.
type Source struct {
	Host, Path string
	List       []forge.Issue
}

var _ forge.Forge = Source{}

func (s Source) Key() string    { return s.Host + "/" + s.Path }
func (s Source) Server() string { return s.Host }

// Me is nobody: no text of a copy is one that a sync wrote.
func (s Source) Me(context.Context) (forge.Account, error) {
	return forge.Account{ID: "nobody"}, nil
}
func (s Source) Visibility(context.Context) (forge.Visibility, error) { return forge.Private, nil }
func (s Source) As(context.Context, forge.Account) (forge.Forge, error) {
	return nil, forge.ErrNoToken
}
func (s Source) Issues(context.Context, int64) ([]forge.Issue, error) { return s.List, nil }
func (s Source) Complete(_ context.Context, is forge.Issue) (forge.Issue, error) {
	is.Partial = false
	return is, nil
}
func (s Source) Issue(context.Context, forge.Ref) (forge.Issue, error) {
	return forge.Issue{}, forge.ErrNotFound
}
func (s Source) CreateIssue(context.Context, string, string) (forge.Issue, error) {
	return forge.Issue{}, errReads
}
func (s Source) CreateComment(context.Context, forge.Ref, string) (forge.Comment, error) {
	return forge.Comment{}, errReads
}
func (s Source) EditComment(context.Context, forge.Ref, string, string) error { return errReads }
func (s Source) SetTitle(context.Context, forge.Ref, string) error            { return errReads }
func (s Source) SetBody(context.Context, forge.Ref, string) error             { return errReads }
func (s Source) SetStatus(context.Context, forge.Ref, string) error           { return errReads }
func (s Source) ChangeLabels(context.Context, forge.Ref, []string, []string) error {
	return errReads
}
func (s Source) SetAssignees(context.Context, forge.Ref, []forge.Account) ([]forge.Account, error) {
	return nil, errReads
}

// Numbers are the numbers of the issues that the copy has of a project.
func Numbers(b *kernel.Board, key string) (map[string]bool, error) {
	st, err := loadState(b, key)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for n := range st.numbers {
		out[n] = true
	}
	return out, nil
}

// PullComments adds comments to issues that the copy has, by their numbers.
// One that is there already is compared, never added twice, and one that is
// not among them stays: they can be a part of an issue's.
func PullComments(ctx context.Context, b *kernel.Board, s Source, by map[string][]forge.Comment) error {
	now := time.Now().Unix()
	j, err := bsync.Lock(b.Store(), now)
	if err != nil {
		return err
	}
	defer j.Unlock()
	r := &run{ctx: ctx, s: b, opt: Options{ForgeOnly: true, Assignees: func(string) bool { return false }}, now: now, j: j, states: map[string]*state{}, issues: map[string]*Issue{}, pull: true}
	if r.au, err = loadAuthors(b); err != nil {
		return err
	}
	p := &project{f: s, key: s.Key(), way: bsync.Both, pull: true, putBack: map[string]bool{}, relist: map[string]bool{}, older: map[string]map[string]bool{},
		compared: map[string]string{}, again: map[string]string{}, vis: forge.Private, listed: map[string]forge.Issue{}, tokens: map[string]forge.Forge{}, acc: map[string]forge.Account{}}
	if p.me, err = s.Me(ctx); err != nil {
		return err
	}
	if p.st, err = loadState(b, p.key); err != nil {
		return err
	}
	p.st.began, p.st.told = now, func(v string) { j.Wrote(p.key, v) }
	j.At(p.key, string(p.st.version))
	r.states[p.key], r.projects = p.st, []*project{p}
	numbers := make([]string, 0, len(by))
	for n := range by {
		numbers = append(numbers, n)
	}
	slices.SortFunc(numbers, strings.Compare)
	p.st.hold = true
	for _, n := range numbers {
		if err := ctx.Err(); err != nil {
			return err
		}
		id := p.st.numbers[n]
		if id == "" || len(by[n]) == 0 {
			continue // a pull request's, or an issue that is left out
		}
		fi := r.virtual(p, id)
		fi.Comments, fi.Author = by[n], by[n][0].Author // of what is not a comment nothing differs: no change has an author
		if _, _, _, err := r.reconcile(p, id, fi, true, false); err != nil {
			return err
		}
	}
	return p.st.flush(ctx, b, p.key)
}

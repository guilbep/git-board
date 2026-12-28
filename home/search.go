package home

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/domain/issues"
)

// One search over all the boards (ADR 0026): each board
// answers from its own view with its own fields, and the answers are
// joined. There is no common index.

// SearchReq asks for the issues that a filter matches.
type SearchReq struct {
	// Filter is ls's grammar, and repo:<folder>: the repositories of a
	// folder, or one.
	Filter        string
	Offset, Limit int // Limit 0: all
	// Wait reads the boards that no look has read yet; without it they are
	// counted in Left.
	Wait bool
}

// Results are the issues found, the last changed first.
type Results struct {
	Issues  []Hit        `json:"issues"`
	Total   int          `json:"total"`
	Missing []Repository `json:"missing"`            // not searched: each says why
	NoBoard int          `json:"no_board,omitempty"` // repositories without a board
	Left    int          `json:"left,omitempty"`     // not read yet
	// Comments is how many issues of the forges have comments that home did
	// not read yet: in:comments misses them
	Comments int `json:"comments,omitempty"`
}

// Hit is an issue found.
type Hit struct {
	Repository string    `json:"repository"`
	ID         string    `json:"id"`
	Address    string    `json:"address"` // as Waiting's
	Title      string    `json:"title"`
	Status     string    `json:"status"`
	Updated    time.Time `json:"updated"`
}

// Search answers a filter over the repositories of the last look, or of a
// first walk.
func (h *Home) Search(ctx context.Context, req SearchReq) (Results, error) {
	now := time.Now()
	filter, in, err := inFolder(req.Filter, now)
	if err != nil {
		return Results{}, err
	}
	repos, reading, err := h.repos(ctx)
	if err != nil {
		return Results{}, err
	}
	out := Results{Issues: []Hit{}, Missing: []Repository{}}
	type answer struct {
		found  []*issues.Issue
		kept   keptRows
		issues bool // of a forge
		err    error
	}
	all := make([]answer, len(repos))
	h.each(len(repos), func(i int) {
		if r := repos[i]; in(r.Path) && (req.Wait || !reading[i]) && ctx.Err() == nil {
			all[i].err = h.with(ctx, r, now, func(ctx context.Context, b *app.Reader, k keptRows) error {
				found, err := b.Search(ctx, filter, now)
				all[i] = answer{found: found, kept: k, issues: k.rows.repo.Issues}
				return err
			})
		}
	})
	if err := ctx.Err(); err != nil {
		return Results{}, err
	}
	type hit struct { // its row is made when it is shown: a word has 100,000 of them
		*issues.Issue
		in int
	}
	n := 0
	for _, a := range all {
		n += len(a.found)
	}
	hits := make([]hit, 0, n)
	for i, a := range all {
		if !in(repos[i].Path) {
			continue
		}
		if !req.Wait && reading[i] {
			out.Left++
		}
		if a.err == nil && a.issues {
			out.Comments += repos[i].comments
			if repos[i].lacks != "" {
				out.Missing = append(out.Missing, Repository{Path: repos[i].Path, State: NotRead, Reason: repos[i].lacks})
			}
		}
		if a.err != nil {
			if m := missing(repos[i].Path, a.err); (m.State == NoBoard || m.State == Listed) && m.Later != "" {
				out.Missing = append(out.Missing, Repository{Path: m.Path, State: NotRead, Reason: m.Later})
			} else if m.State == NoBoard || m.State == Listed {
				out.NoBoard++
			} else {
				out.Missing = append(out.Missing, m)
			}
			continue
		}
		for _, is := range a.found {
			hits = append(hits, hit{is, i})
		}
	}
	slices.SortFunc(hits, func(a, b hit) int {
		if c := b.UpdatedAt.Compare(a.UpdatedAt); c != 0 {
			return c
		}
		return cmp.Or(cmp.Compare(repos[a.in].Path, repos[b.in].Path), cmp.Compare(a.ID, b.ID))
	})
	seen := make(map[string]bool, n) // two clones of one board: once
	hits = slices.DeleteFunc(hits, func(x hit) bool {
		again := seen[x.ID]
		seen[x.ID] = true
		return again
	})
	out.Total = len(hits)
	from := min(max(req.Offset, 0), out.Total)
	to := out.Total
	if req.Limit > 0 { // a sum of two could be too large a number
		to = from + min(req.Limit, out.Total-from)
	}
	for _, x := range hits[from:to] {
		r := repos[x.in]
		out.Issues = append(out.Issues, Hit{r.Path, x.ID, all[x.in].kept.name(r, *x.Issue), x.Shown, x.Status, x.UpdatedAt})
	}
	return out, nil
}

// inFolder takes repo: out of a filter, home's own word: the rest is each
// board's to read.
func inFolder(filter string, now time.Time) (rest string, in func(path string) bool, err error) {
	is := func(c issues.Condition) bool { return c.Kind == issues.QField && c.Field == "repo" }
	conds := issues.ParseFilter(filter)
	if err := issues.CheckFilter(conds, now); err != nil {
		return "", nil, &issues.FilterError{Err: err}
	}
	conds = slices.DeleteFunc(conds, func(c issues.Condition) bool { return !is(c) })
	for _, c := range conds {
		if strings.Trim(c.Value, "/, ") == "" {
			return "", nil, &issues.FilterError{Err: errors.New("repo: a folder of the list, as repo:lab-a/project")}
		}
	}
	return issues.Without(filter, is), func(path string) bool {
		at := "/" + strings.ToLower(path) + "/"
		for _, c := range conds {
			has := slices.ContainsFunc(strings.Split(strings.ToLower(c.Value), ","), func(v string) bool {
				v = strings.Trim(v, "/ ")
				return v != "" && strings.Contains(at, "/"+v+"/")
			})
			if has == c.Negated {
				return false
			}
		}
		return true
	}, nil
}

// repos are the repositories of the last look, and which of them no look
// has read yet; without one, the folder is walked.
func (h *Home) repos(ctx context.Context) (repos []Repo, reading []bool, err error) {
	h.mu.Lock()
	if l := h.last; l != nil {
		for i, r := range l.all {
			reading = append(reading, r.repo.State == Reading || h.kept[l.found.Repos[i].Common].asleep)
		}
		h.mu.Unlock()
		return l.found.Repos, reading, nil
	}
	h.mu.Unlock()
	f, err := h.all(ctx)
	reading = make([]bool, len(f.Repos))
	for i := range reading {
		reading[i] = true
	}
	return f.Repos, reading, err
}

// notRead is a repository that has no board to ask.
type notRead struct{ Repository }

func (e *notRead) Error() string { return e.Path + ": " + e.Reason }

// missing is why a repository did not answer.
func missing(path string, err error) Repository {
	if e := (*notRead)(nil); errors.As(err, &e) {
		return e.Repository
	}
	if errors.Is(err, issues.ErrNoMe) {
		return Repository{Path: path, State: NotRead, Reason: nobody}
	}
	return Repository{Path: path, State: Broken, Reason: app.PlainLine(app.NoCredentials(err.Error()))}
}

// with asks a repository's board, read again first when it moved. The board
// is f's alone meanwhile, and rests after.
func (h *Home) with(ctx context.Context, r Repo, now time.Time, f func(context.Context, *app.Reader, keptRows) error) error {
	for range 3 { // a look may read it again in between
		if got := h.rowsOf(ctx, r, now, false); !got.repo.lists() {
			return &notRead{got.repo}
		}
		h.mu.Lock()
		k := h.kept[r.Common]
		h.mu.Unlock()
		if k.board == nil {
			continue
		}
		if done, err := k.board.ask(ctx, h.patience, func(ctx context.Context, b *app.Reader) error { return f(ctx, b, k) }); done {
			return err
		}
	}
	return errors.New("it changes too fast to be read")
}

func (b *resting) ask(ctx context.Context, patience time.Duration, f func(context.Context, *app.Reader) error) (done bool, err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.r == nil {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(ctx, patience)
	defer cancel()
	b.r.Wake()
	defer b.restLater()
	defer func() { // as a look's
		if p := recover(); p != nil {
			done, err = true, fmt.Errorf("git-board broke on it: %v", p)
		}
	}()
	return true, f(ctx, b.r)
}

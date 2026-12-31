package home

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/guilbep/git-board/app"
)

// The copies of many repositories (docs/spec/sync.md, Copies): home says which
// have one, and makes them on a forge, each with the clone's own
// "git board copy add", as the person would there.

// Copied is when the copies of a clone were last up to date.
type Copied struct {
	Copies  int       `json:"copies"`
	SentAt  time.Time `json:"sent_at,omitzero"`  // the last that was filled
	Problem string    `json:"problem,omitempty"` // of one that is behind
}

// copiedOf reads it from the clone's notes and its config, where one that was
// never filled is alone; nil for none. It runs no git: the page asks for all
// of them again and again.
func copiedOf(common string) *Copied {
	notes := map[string]struct {
		SentAt  time.Time `json:"sent_at"`
		Problem string    `json:"problem"`
	}{}
	if text, _ := readSmall(filepath.Join(common, "board", app.CopiesFile)); text != "" {
		_ = json.Unmarshal([]byte(text), &notes) // broken: the next sync writes it again
	}
	if len(notes) == 0 {
		if ownConfig(common, "[board]", "copy") == "" {
			return nil
		}
		return &Copied{Copies: 1}
	}
	out := Copied{Copies: len(notes)}
	for _, n := range notes {
		if n.SentAt.After(out.SentAt) {
			out.SentAt = n.SentAt
		}
		out.Problem = cmp.Or(out.Problem, n.Problem)
	}
	return &out
}

// CopyHosts are the forges where copies can be made, and who you are there:
// those that home knows, and the big ones.
func (h *Home) CopyHosts(ctx context.Context) ([]app.HostLogin, error) {
	known, err := h.hosts()
	if err != nil {
		return nil, err
	}
	return app.LoginsAt(ctx, app.WithCopyHosts(known)), nil
}

// MakeCopies makes a private copy on host of each repository, and fills it.
// Without a host it fills the copies that they have. One that fails holds no
// other up.
func (h *Home) MakeCopies(ctx context.Context, host, kind string, repositories []string, tell func(done, total int)) error {
	release, err := h.alone(ctx, "copies repositories")
	if err != nil {
		return err
	}
	defer release()
	var all []*syncOf
	names := map[string]int{}
	for _, p := range repositories {
		r, ok := h.Repo(p)
		if !ok || !cloned(r) {
			return &app.Error{Class: app.NotFound, Err: fmt.Errorf("%s: no code of it is here to copy", app.PlainLine(p))}
		}
		if at, _, _ := strings.Cut(r.Origin, "/"); host != "" && strings.EqualFold(at, host) {
			return &app.Error{Class: app.Usage, Err: fmt.Errorf("%s is on %s already: a copy there goes down with it", r.Path, host)}
		}
		all = append(all, &syncOf{Repo: r})
		names[strings.ToLower(path.Base(h.nameOf(r)))]++
	}
	var mu sync.Mutex
	var failed []string
	err = syncEach(ctx, all, tell, func(x *syncOf) error {
		args := []string{"copy", "fill"}
		if host != "" {
			args = []string{"copy", "add", host, "--kind", kind, "--yes"}
			// two of one name, of two organizations: each has its own name there
			if at := h.nameOf(x.Repo); names[strings.ToLower(path.Base(at))] > 1 {
				args = append(args, "--name", path.Base(path.Dir(at))+"-"+path.Base(at))
			}
		}
		_, err := h.boardRuns(ctx, x.Repo, nil, args...)
		if err != nil {
			mu.Lock()
			failed = append(failed, x.Path+": "+err.Error())
			mu.Unlock()
		}
		return err
	})
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if len(failed) > 0 {
		slices.Sort(failed)
		more := ""
		if n := len(failed) - 3; n > 0 {
			more = fmt.Sprintf(". And %d more", n)
		}
		return errors.New(count(len(failed), "repository", "repositories") + " not copied. " + strings.Join(failed[:min(3, len(failed))], ". ") + more)
	}
	return err
}

// nameOf is a clone's organization and name: its origin's, else its folder's.
func (h *Home) nameOf(r Repo) string { return cmp.Or(r.Origin, filepath.ToSlash(r.Dir)) }

// Wants says that a copy on host is worth making without being asked for by
// name: its code is here, and it is a project of its own that has none.
func (r Repository) Wants(host string) bool {
	at, _, _ := strings.Cut(r.Origin, "/")
	return r.Level == Code && r.State != Broken && r.Origin != "" && r.Copied == nil && !r.Fork && !r.Archived && !strings.EqualFold(at, host)
}

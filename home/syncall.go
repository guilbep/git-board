package home

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/guilbep/git-board/app"
)

// Syncing is what a sync of all the boards of an organization does, for a
// person to say yes to. Nothing was written yet, here or there.
type Syncing struct {
	Place  string     `json:"place"`
	Boards int        `json:"boards"` // that it syncs, both ways, with git and their forges
	Sends  []SyncSend `json:"sends"`  // of those, the ones that write on a forge
	Failed []string   `json:"failed"` // those that could not be looked at: left out
	Left   int        `json:"left"`   // archived, or kept outside git: left out

	todo []*syncOf
}

// SyncSend is what one of them writes on its forge.
type SyncSend struct {
	Repository string   `json:"repository"`
	Lines      []string `json:"lines"`   // where it goes, who can read it there, and how much
	Details    []string `json:"details"` // the first writes
}

// mostDetails is how many writes of a board a question about all of them has.
const mostDetails = 50

// syncOf is one board in it.
type syncOf struct {
	Repo
	looked app.Looked
	why    string // why the look failed
}

// Says is that in sentences.
func (s Syncing) Says() string {
	var out []string
	if s.Boards == 0 {
		out = append(out, "No board of "+s.Place+" can be synced.")
	} else {
		out = append(out, fmt.Sprintf("This syncs %s of %s with git, both ways: what is new there comes here, and your changes go to everyone who can read the repository.", count(s.Boards, "board", "boards"), s.Place))
		if len(s.Sends) == 0 {
			out = append(out, "None of them writes on the issues of its forge.")
		} else {
			out = append(out, count(len(s.Sends), "of them also writes", "of them also write")+" on the issues of a forge, as listed.")
		}
	}
	if n := len(s.Failed); n > 0 {
		out = append(out, count(n, "board could not be looked at: left as it is.", "boards could not be looked at: left as they are."))
	}
	if s.Left > 0 {
		out = append(out, count(s.Left, "is", "are")+" left out: archived, or not kept in git.")
	}
	return strings.Join(out, " ")
}

// syncsAtOnce is how many boards are synced at once: each is a process that
// asks the same forge.
const syncsAtOnce = 4

// LookAtSync looks at what a sync of each board of an organization would
// send. It writes nothing.
func (h *Home) LookAtSync(ctx context.Context, place string, tell func(done, total int)) (*Syncing, error) {
	release, err := h.alone(ctx, "looks at what a sync of "+app.PlainLine(place)+" sends")
	if err != nil {
		return nil, err
	}
	defer release()
	l, err := h.ofPlace(place)
	if err != nil {
		return nil, err
	}
	found, err := h.find(ctx, l)
	if err != nil {
		return nil, err
	}
	out := &Syncing{Place: l.Place, Sends: []SyncSend{}, Failed: []string{}}
	here := clonesOf(found.Repos)
	var all []*syncOf
	for _, r := range l.Repos {
		if r.Gone || !r.Board {
			continue
		}
		for _, c := range l.clones(r, here) {
			if r.Archived || !c.gitBoard() {
				out.Left++
				continue
			}
			all = append(all, &syncOf{Repo: c})
		}
	}
	err = syncEach(ctx, all, tell, func(x *syncOf) error {
		said, err := h.syncs(ctx, x.Repo, nil, "--look")
		if err == nil {
			err = json.Unmarshal(said, &x.looked)
		}
		if err != nil {
			x.why = err.Error()
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	for _, x := range all {
		if x.why != "" {
			out.Failed = append(out.Failed, x.Path+": "+x.why)
			continue
		}
		out.todo = append(out.todo, x)
		if x.looked.Sends {
			d := x.looked.Details
			if len(d) > mostDetails {
				d = append(slices.Clone(d[:mostDetails]), fmt.Sprintf("and %d more: the board's own Sync lists them", len(d)-mostDetails))
			}
			out.Sends = append(out.Sends, SyncSend{Repository: x.Path, Lines: x.looked.Lines, Details: d})
		}
	}
	out.Boards = len(out.todo)
	return out, nil
}

// SyncAll syncs the boards of a Syncing, once a person said yes to it. Each
// sends what was shown, and nothing newer. One that fails holds no other up;
// notes say what of the others waits for the next sync.
func (h *Home) SyncAll(ctx context.Context, s *Syncing, tell func(done, total int)) (notes []string, err error) {
	release, err := h.alone(ctx, "syncs "+s.Place)
	if err != nil {
		return nil, err
	}
	defer release()
	var mu sync.Mutex
	notes, failed := []string{}, []string{}
	err = syncEach(ctx, s.todo, tell, func(x *syncOf) error {
		said, err := h.syncs(ctx, x.Repo, x.looked.Promise, "--as-looked")
		var waits []string
		if err == nil {
			err = json.Unmarshal(said, &waits)
		}
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			failed = append(failed, x.Path+": "+err.Error())
		}
		for _, w := range waits {
			notes = append(notes, x.Path+": "+app.PlainLine(w))
		}
		return err
	})
	slices.Sort(notes)
	slices.Sort(failed)
	if ctx.Err() != nil {
		return notes, ctx.Err()
	}
	if len(failed) > 0 {
		more := ""
		if n := len(failed) - 3; n > 0 {
			more = fmt.Sprintf(". And %d more", n)
		}
		return notes, errors.New(count(len(failed), "board", "boards") + " did not sync. " + strings.Join(failed[:min(3, len(failed))], ". ") + more)
	}
	return notes, err
}

// syncEach runs f for each board, some at once. It ends before when many fail
// in a row: the forge or the network is why.
func syncEach(ctx context.Context, all []*syncOf, tell func(done, total int), f func(*syncOf) error) error {
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	next := make(chan *syncOf)
	var mu sync.Mutex
	done, row := 0, 0
	var wg sync.WaitGroup
	for range min(syncsAtOnce, len(all)) {
		wg.Go(func() {
			for x := range next {
				if ctx.Err() != nil {
					continue
				}
				err := f(x)
				mu.Lock()
				if row++; err == nil {
					row = 0
				}
				if row == inARow {
					stop(fmt.Errorf("%d in a row failed, the last one %s: %w", row, x.Path, err))
				}
				done++
				if tell != nil {
					tell(done, len(all))
				}
				mu.Unlock()
			}
		})
	}
	for _, x := range all {
		next <- x
	}
	close(next)
	wg.Wait()
	return context.Cause(ctx)
}

// syncs runs git board sync in a repository, in the person's own environment,
// as they would there: this process only reads (SealGit).
func (h *Home) syncs(ctx context.Context, r Repo, stdin []byte, how string) ([]byte, error) {
	return h.boardRuns(ctx, r, stdin, "sync", how)
}

// boardRuns runs a git board command there, in the same way.
func (h *Home) boardRuns(ctx context.Context, r Repo, stdin []byte, args ...string) ([]byte, error) {
	if h.o.Program == "" {
		return nil, errors.New("home does not know its own program")
	}
	cmd := exec.CommandContext(ctx, h.o.Program, args...)
	cmd.Dir, cmd.Stdin = r.Dir, bytes.NewReader(stdin)
	cmd.Env = append(slices.Clip(h.Before), "GIT_BOARD_NO_PROMPT=1", "GIT_TERMINAL_PROMPT=0")
	cmd.Cancel = func() error {
		if err := cmd.Process.Signal(os.Interrupt); err != nil { // Windows has none
			return cmd.Process.Kill()
		}
		return nil
	}
	cmd.WaitDelay = 8 * time.Second
	var out, said bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &said
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		why := said.String()
		if i := strings.LastIndex(why, "error: "); i >= 0 { // cli.Main
			why, _, _ = strings.Cut(why[i+len("error: "):], "\nhint: ")
		}
		return nil, errors.New(app.PlainLine(app.NoCredentials(cmp.Or(strings.TrimSpace(why), err.Error()))))
	}
	return out.Bytes(), nil
}

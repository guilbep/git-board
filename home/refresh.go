package home

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/store"
	gitstore "github.com/guilbep/git-board/store/git"
)

// The refresh of the organizations (ADR 0026): their
// lists, and the boards of their repositories, fetched. Only reads go to a
// forge, and home writes in the folders that it made and in its copies.

const (
	// lookEach is how often a repository without a board is asked for one.
	lookEach = 24 * time.Hour
	// inARow is how many repositories of a forge fail one after the other
	// before the others are left for the next time.
	inARow = 8
)

// Refreshed is what a refresh did for an organization.
type Refreshed struct {
	Place   string    `json:"place"`
	Boards  int       `json:"boards"`  // its repositories with a board
	Moved   int       `json:"moved"`   // boards that something came for
	Failed  int       `json:"failed"`  // repositories that did not answer
	Problem string    `json:"problem"` // why it ended before; "" when it did not
	Since   time.Time `json:"since"`   // of when the state is that is shown
	// Later is what of the issues without a board is not read yet, and why;
	// "" for nothing
	Later string `json:"later"`
}

// Says is what the refresh did.
func (r Refreshed) Says() string {
	return fmt.Sprintf("%s: %s, %d with something new", r.Place, counted(r.Boards, "board", "boards"), r.Moved)
}

// Wrong is what it did not do, and how old the state is that is shown; ""
// when it did all.
func (r Refreshed) Wrong() string {
	switch {
	case r.Problem != "" && r.Since.IsZero():
		return fmt.Sprintf("%s: %s. Its boards were never all read", r.Place, r.Problem)
	case r.Problem != "":
		at := r.Since.Local()
		form := "15:04"
		if at.Format(time.DateOnly) != time.Now().Format(time.DateOnly) {
			form = "2006-01-02 15:04"
		}
		return fmt.Sprintf("%s: %s. You see the state of %s", r.Place, r.Problem, at.Format(form))
	case r.Failed > 0:
		return fmt.Sprintf("%s: %s not refreshed: the list says why", r.Place, counted(r.Failed, "repository", "repositories"))
	}
	return ""
}

// Refresh asks the forges of this folder's organizations what is new: of
// all, or of the one at place. An organization that fails keeps what it
// had, says why, and stops no other. tell hears how far each is.
func (h *Home) Refresh(ctx context.Context, place string, tell func(place string, done, total int)) ([]Refreshed, error) {
	release, err := h.alone(ctx, "refreshes "+cmp.Or(place, "your organizations"))
	if err != nil {
		return nil, err
	}
	defer release()
	_, all, err := h.organizations() // under the lock: one can have been taken out meanwhile
	if err != nil {
		return nil, err
	}
	if place != "" {
		all = slices.DeleteFunc(all, func(o Organization) bool { return !strings.EqualFold(o.Place, place) })
		if len(all) == 0 {
			return nil, &app.Error{Class: app.NotFound, Err: fmt.Errorf("%s is not one of this folder's organizations: git board home add", app.PlainLine(place))}
		}
	}
	out := make([]Refreshed, len(all))
	hosts := map[string][]int{} // one after the other on a host, several hosts at once
	for i, o := range all {
		hosts[o.at().Host] = append(hosts[o.at().Host], i)
	}
	var wg sync.WaitGroup
	for _, on := range hosts {
		wg.Go(func() {
			for _, i := range on {
				l := h.list(all[i])
				out[i] = h.refresh(ctx, l, func(done, total int) {
					if tell != nil {
						tell(l.Place, done, total)
					}
				})
			}
		})
	}
	wg.Wait()
	return out, errors.Join(h.handOver(), ctx.Err())
}

// handOver gives what an organization knows of a repository that it has no
// more, its folder too, to the other one of this folder that has it now.
func (h *Home) handOver() error {
	_, all, err := h.organizations()
	if err != nil || len(all) < 2 {
		return err
	}
	lists := make([]*listed, len(all))
	for i, o := range all {
		lists[i] = h.list(o)
	}
	for _, to := range lists {
		got := map[*listed][]*listedRepo{}
		for _, r := range to.Repos {
			if r.Gone || r.Refused == notIn+to.Place {
				continue
			}
			for _, from := range lists {
				i := slices.IndexFunc(from.Repos, func(x *listedRepo) bool {
					return from != to && from.key(x) == to.key(r) && (x.Gone || x.Refused == notIn+from.Place) && (x.Made == "" || r.Made == "" && from.Root == to.Root)
				})
				if i < 0 {
					continue
				}
				x := from.Repos[i]
				for _, was := range append(x.Was, x.Path) {
					if was != r.Path && !slices.Contains(r.Was, was) {
						r.Was = append(r.Was, was)
					}
				}
				if x.Made != "" {
					r.Made, r.Config, r.Coming, r.Settings = x.Made, x.Config, x.Coming, x.Settings
				}
				got[from] = append(got[from], x)
			}
		}
		if len(got) == 0 {
			continue
		}
		// in both for a moment, never in none
		if err := h.save(to); err != nil {
			return err
		}
		for from, gone := range got {
			from.Repos = slices.DeleteFunc(from.Repos, func(x *listedRepo) bool { return slices.Contains(gone, x) })
			if err := h.save(from); err != nil {
				return err
			}
		}
		if err := h.moves(to); err != nil {
			return err
		}
	}
	return nil
}

func (h *Home) refresh(ctx context.Context, l *listed, tell func(done, total int)) Refreshed {
	out := Refreshed{Place: l.Place}
	l.Tried = time.Now()
	err := h.refreshOne(ctx, l, &out, tell)
	for _, r := range l.Repos {
		if r.Board {
			out.Boards++
		}
	}
	if err != nil && ctx.Err() == nil { // one that a person stopped has no fault
		l.Problem = app.PlainLine(app.NoCredentials(err.Error()))
	}
	if serr := h.save(l); serr != nil && l.Problem == "" {
		l.Problem = serr.Error()
	}
	out.Problem, out.Since, out.Later = l.Problem, l.Refreshed, l.Later
	return out
}

func (h *Home) refreshOne(ctx context.Context, l *listed, out *Refreshed, tell func(done, total int)) (err error) {
	asked := ctx
	// a forge that is silent for everything holds nobody up for its retries
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	limit := time.AfterFunc(h.listing, func() { cancel(app.ErrSilent) })
	heard := func() error {
		if limit.Stop(); errors.Is(context.Cause(ctx), app.ErrSilent) {
			return fmt.Errorf("%s: %w in %s", l.at().Host, app.ErrSilent, h.listing)
		}
		return nil
	}
	in, org, end, err := h.open(ctx, l.Organization)
	if err != nil {
		return cmp.Or(heard(), err)
	}
	ctx = in
	defer end()
	ctx, half := app.HalfOf(ctx, l.at().Host)
	defer func() { h.askList(asked, org, l.Kind, err) }() // after the boards, whatever came of them
	l.Login = org.Login
	repos, err := org.Repositories(ctx)
	if e := heard(); e != nil {
		return e
	}
	if err != nil {
		return app.Waited(ctx, err)
	}
	now := time.Now()
	l.merge(repos, now)
	if err := h.moves(l); err != nil {
		return err
	}
	first := h.makeFolders(ctx, l, nil)
	found, err := h.find(ctx, l)
	if err != nil {
		return cmp.Or(app.Waited(ctx, first), err)
	}
	here := clonesOf(found.Repos)
	if first == nil {
		first = h.refreshBoards(ctx, org, l, here, now, out, tell)
	}
	if ctx.Err() == nil { // the issues don't wait for the boards
		first = cmp.Or(first, h.readIssues(ctx, org, l, here, half, tell))
	}
	return app.Waited(ctx, first)
}

// refreshBoards fetches the boards of an organization's repositories.
func (h *Home) refreshBoards(ctx context.Context, org *app.Organization, l *listed, here map[string][]Repo, now time.Time, out *Refreshed, tell func(done, total int)) error {
	type job struct {
		r        *listedRepo
		into     []Repo // the clones, or the folder that home made
		got      []fetched
		asked    bool   // for its settings
		settings []byte // nil for none
		note     string // why they were not read
		has      string // the state of its board on the forge; "" when it was not told
	}
	var todo []*job
	for _, r := range l.Repos {
		if r.Gone || r.Refused != "" || !r.Board && now.Sub(r.Looked) < lookEach {
			continue
		}
		into := slices.DeleteFunc(l.clones(r, here), func(c Repo) bool { return !c.gitBoard() })
		if len(into) > 0 {
			todo = append(todo, &job{r: r, into: into})
		}
	}
	failed := func(r *listedRepo, err error) {
		r.Problem = app.PlainLine(app.NoCredentials(err.Error()))
		h.mu.Lock()
		out.Failed++
		h.mu.Unlock()
	}
	all := len(todo)
	// most have nothing new: one request each says so, where git makes a
	// connection for each
	_ = eachAt(ctx, app.AsksAtOnce, all, nil, func(i int) error {
		if has, _, err := org.Refs(ctx, todo[i].r.Path, boardPrefixes()...); err == nil {
			todo[i].has = has
		}
		return nil
	})
	todo = slices.DeleteFunc(todo, func(j *job) bool {
		r := j.r
		if ctx.Err() != nil || r.Problem != "" || r.Board && (r.Settings != r.Pushed || r.Pushed == "") || !allTaken(j.into, j.has) {
			return false
		}
		r.Looked = now
		return true
	})
	same := all - len(todo)
	reading := func(done, _ int) {
		if tell != nil && same+done < all { // the last is told when all of it is in its board
			tell(same+done, all)
		}
	}
	ended := h.eachOf(ctx, len(todo), reading, func(i int) error {
		j := todo[i]
		var got []fetched
		var errs []error
		for _, c := range j.into {
			f, err := h.fetch(ctx, org, j.r, c, j.has)
			got, errs = append(got, f), append(errs, err)
		}
		if err := errors.Join(errs...); err != nil {
			if ctx.Err() == nil {
				failed(j.r, err)
				if noByGit(err) {
					j.r.Looked = now
				}
			}
			return err
		}
		j.got = got
		return nil
	})
	todo = slices.DeleteFunc(todo, func(j *job) bool { return j.got == nil })
	if len(todo) == 0 {
		if ended == nil {
			l.Refreshed = now
			if tell != nil {
				tell(all, all)
			}
		}
		return ended
	}
	// the settings of the boards whose code is not here: the forge's API is
	// asked one thing at a time
	for _, j := range todo {
		if c := j.into[0]; !c.made || j.r.Settings == j.r.Pushed && j.r.Pushed != "" || !j.r.Board && !h.cameWith(ctx, c.Common) {
			continue
		}
		data, err := org.Settings(ctx, j.r.Repository)
		if err != nil {
			if err = app.Waited(ctx, err); ctx.Err() != nil {
				return err
			}
			j.note = "its settings were not read: " + app.PlainLine(app.NoCredentials(err.Error()))
			continue
		}
		j.asked, j.settings = true, data
	}
	// all of it was asked for by name. The list again says whose the names
	// were: only what is sure is taken into a board
	repos, err := org.Repositories(ctx)
	if err != nil {
		return app.Waited(ctx, errors.Join(ended, err))
	}
	called := map[string]string{}
	for _, r := range repos {
		called[r.ID] = r.Path
	}
	err = h.eachOf(ctx, len(todo), nil, func(i int) error {
		j := todo[i]
		if called[j.r.ID] != j.r.Path {
			failed(j.r, errors.New("its name changed on its forge while it was read: the next refresh reads it"))
			return nil
		}
		has := false
		for _, f := range j.got {
			board, moved, err := h.take(ctx, f)
			if err != nil {
				failed(j.r, err)
				return nil
			}
			if err := keepTaken(f, j.has); err != nil {
				failed(j.r, err)
				return nil
			}
			has = has || board
			if moved {
				h.mu.Lock()
				out.Moved++
				h.mu.Unlock()
			}
		}
		j.r.Board, j.r.Looked, j.r.Problem = has, now, j.note
		if !j.asked {
			return nil
		}
		at := app.HomeSettings(j.into[0].Common)
		var err error
		if j.settings == nil {
			err = os.Remove(at)
		} else {
			err = replace(at, j.settings)
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		j.r.Settings = j.r.Pushed
		return nil
	})
	if err = cmp.Or(ended, err); err != nil {
		return app.Waited(ctx, err)
	}
	l.Refreshed = now
	if tell != nil {
		tell(all, all)
	}
	return nil
}

// eachOf runs f for 0 to n-1, 8 at a time, beside the reads of the page. It
// ends before when many fail in a row: a forge that doesn't answer is not
// waited for 294 times.
func (h *Home) eachOf(ctx context.Context, n int, tell func(done, total int), f func(i int) error) error {
	return eachAt(ctx, atOnce, n, tell, f)
}

// eachAt is eachOf, so many at a time.
func eachAt(ctx context.Context, most, n int, tell func(done, total int), f func(i int) error) error {
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	next := make(chan int)
	var mu sync.Mutex
	done, row := 0, 0
	var wg sync.WaitGroup
	for range min(most, n) {
		wg.Go(func() {
			for i := range next {
				if ctx.Err() != nil {
					continue
				}
				err := f(i)
				mu.Lock()
				done++
				if row++; !errors.Is(err, app.ErrSilent) { // a no is an answer
					row = 0
				}
				if row == inARow {
					stop(fmt.Errorf("%d repositories in a row did not answer: %w", inARow, err))
				}
				if tell != nil {
					tell(done, n)
				}
				mu.Unlock()
			}
		})
	}
	for i := range n {
		next <- i
	}
	close(next)
	wg.Wait()
	return context.Cause(ctx)
}

// lookForBoards asks which repositories have a board, and fetches none.
func (h *Home) lookForBoards(ctx context.Context, org *app.Organization, repos []*listedRepo, tell func(done, total int)) {
	_ = eachAt(ctx, app.AsksAtOnce, len(repos), tell, func(i int) error {
		r := repos[i]
		if r.Refused != "" {
			return nil
		}
		return h.lookForBoard(ctx, org, r)
	})
}

func (h *Home) lookForBoard(ctx context.Context, org *app.Organization, r *listedRepo) error {
	if _, n, err := org.Refs(ctx, r.Path, "refs/board/issue/", "refs/board/person/"); err == nil {
		r.Board, r.Problem = n > 0, ""
		return nil
	}
	url, login := org.Git(r.Path)
	out, err := h.git(ctx, fromForge, login, "ls-remote", "--refs", url, "refs/board/issue/*", "refs/board/person/*")
	if err != nil {
		r.Problem = app.PlainLine(err.Error())
		return err
	}
	r.Board, r.Problem = len(out) > 0, ""
	return nil
}

// fromForge are the protocols that a forge is asked with. http is for a
// loopback host alone: the address is app.CloneURL's.
const fromForge = "https:ssh:http"

// gitBoard says that the clone keeps its board in git, as its own config
// has it.
func (r Repo) gitBoard() bool {
	d := ownConfig(r.Common, "[board]", "datastore")
	return d == "" || d == "git"
}

// fetched is what came for a repository by its name, and is in no board yet.
type fetched struct {
	c      Repo
	into   string       // the git directory: the folder's that home made, or home's copy
	before []store.Head // of its board
	sent   bool         // all that the board had came from the forge
}

// uncheckedFile is in a copy while what came last can be another
// repository's: caughtUp then joins the clone's alone.
const uncheckedFile = "unchecked"

// fetch brings the board of a repository from its forge: into the folder
// that home made for it, or beside a person's clone, into home's copy. It
// is kept as the origin's, and take joins it. A copy that has this state of it
// already asks for nothing.
func (h *Home) fetch(ctx context.Context, org *app.Organization, r *listedRepo, c Repo, state string) (out fetched, err error) {
	out = fetched{c: c, into: c.Common, sent: true}
	if !c.made {
		if err := h.readsFor(c, org.Place.Host+" "+r.ID); err != nil {
			return out, err
		}
		if out.into, err = h.makeCopy(ctx, c.Common); err != nil {
			return out, err
		}
		if err := os.WriteFile(filepath.Join(out.into, uncheckedFile), nil, 0o600); err != nil {
			return out, err
		}
	}
	s, err := gitstore.OpenGitDir(out.into)
	if err != nil {
		return out, err
	}
	defer s.Close()
	if out.before, err = s.Heads(ctx, app.Kinds...); err != nil {
		return out, err
	}
	if c.made {
		n, err := unsent(ctx, out.into)
		if err != nil {
			return out, err
		}
		out.sent = n == 0
	}
	if had, _, _ := taken(out); !c.made && state != "" && had == state {
		return out, nil
	}
	if err := os.Remove(takenAt(c, out.into)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return out, err
	}
	url, login := org.Git(r.Path)
	_, err = h.git(ctx, fromForge, login, append([]string{"--git-dir=" + out.into}, fetchArgs(url, "origin")...)...)
	return out, err
}

// takenAt is the file with the state of the forge's board (app.Refs) that is
// in this git directory's, written when it is, and for a folder of home's also
// with the state of the board there (boardMark).
func takenAt(c Repo, into string) string {
	if c.made {
		return filepath.Join(into, "board", "home-taken")
	}
	return filepath.Join(into, "taken")
}

func taken(f fetched) (forge, here string, err error) {
	data, err := os.ReadFile(takenAt(f.c, f.into))
	forge, here, _ = strings.Cut(string(data), " ")
	return forge, here, err
}

func keepTaken(f fetched, state string) error {
	if state == "" {
		return nil
	}
	if f.c.made {
		state += " " + boardMark(f.into)
	}
	at := takenAt(f.c, f.into)
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		return err
	}
	return replace(at, []byte(state))
}

// allTaken says that nothing is to be done for these folders: home made them,
// what the forge has is in their boards, and nothing moved there since. A
// person's clone is always looked at.
func allTaken(into []Repo, state string) bool {
	return state != "" && !slices.ContainsFunc(into, func(c Repo) bool {
		has, here, err := taken(fetched{c: c, into: c.Common})
		return !c.made || err != nil || has != state || here != boardMark(c.Common)
	})
}

// boardPrefixes are the refs that fetchArgs fetches.
func boardPrefixes() []string {
	out := []string{startedOver[:len(startedOver)-1]}
	for _, k := range app.Kinds {
		out = append(out, "refs/board/"+k+"/")
	}
	return out
}

// cameWith says that a board came from the origin of a git directory.
func (h *Home) cameWith(ctx context.Context, gitDir string) bool {
	out, err := h.git(ctx, "", nil, "--git-dir="+gitDir, "for-each-ref", "--count=1", "--format=%(refname)", "refs/board-remotes/origin/")
	return err == nil && len(out) > 0
}

// take joins what fetch brought into the board.
func (h *Home) take(ctx context.Context, f fetched) (has, moved bool, err error) {
	s, err := gitstore.OpenGitDir(f.into)
	if err != nil {
		return false, false, err
	}
	defer s.Close()
	if f.c.made {
		sent := f.before
		if !f.sent {
			sent = nil
		}
		err = h.settle(ctx, s, f.into, sent, "origin")
	} else if err = h.join(ctx, s, f.into, f.c, f.before, "origin", "clone"); err == nil {
		err = os.Remove(filepath.Join(f.into, uncheckedFile))
	}
	if err != nil {
		return false, false, err
	}
	after, err := s.Heads(ctx, app.Kinds...)
	return len(after) > 0, !slices.Equal(f.before, after), err
}

// startedOver are the marks of a board that was started over (git board
// reset): a pull never joins two boards that differ in it.
const startedOver = "refs/board/reset"

// fetchArgs fetch a board alone, to the copies that a clone keeps of its
// remotes' (store/git/remote.go).
func fetchArgs(from, remote string) []string {
	args := []string{"fetch", "--quiet", "--prune", "--no-tags", "--no-write-fetch-head", from,
		"+" + startedOver[:len(startedOver)-1] + "*:refs/board-remotes/" + remote + "/rese*"} // a pattern: a board without one is no error
	for _, k := range app.Kinds {
		args = append(args, "+refs/board/"+k+"/*:refs/board-remotes/"+remote+"/"+k+"/*")
	}
	return args
}

// settle joins what was fetched into the board of a git directory of
// home's. sent are heads that came from the remotes: of them, what none of
// the remotes has any more goes. What a person wrote since is not in it.
func (h *Home) settle(ctx context.Context, s *gitstore.Store, gitDir string, sent []store.Head, remotes ...string) error {
	for _, from := range remotes {
		if _, err := s.Merge(ctx, from, app.Kinds...); err != nil {
			return err
		}
	}
	if len(sent) == 0 {
		return nil
	}
	out, err := h.git(ctx, "", nil, "--git-dir="+gitDir, "for-each-ref", "--format=%(refname)", "refs/board-remotes/")
	if err != nil {
		return err
	}
	theirs := map[string]bool{}
	for line := range strings.Lines(string(out)) {
		_, name, _ := strings.Cut(strings.TrimPrefix(strings.TrimSpace(line), "refs/board-remotes/"), "/")
		theirs[name] = true
	}
	now, err := s.Heads(ctx, app.Kinds...)
	if err != nil {
		return err
	}
	var gone strings.Builder
	for _, x := range sent {
		if name := x.Kind + "/" + x.ID; !theirs[name] && slices.Contains(now, x) {
			fmt.Fprintf(&gone, "delete refs/board/%s %s\n", name, x.Version)
		}
	}
	if gone.Len() == 0 {
		return nil
	}
	_, err = app.HomeGit(ctx, h.o.Cache, "", nil, gone.String(), "--git-dir="+gitDir, "update-ref", "--stdin")
	return err
}

// OrganizationRow is an organization as a page shows it.
type OrganizationRow struct {
	Place        string    `json:"place"`
	Repositories int       `json:"repositories"`
	Boards       int       `json:"boards"`
	Archived     int       `json:"archived"`
	Refreshed    time.Time `json:"refreshed"` // zero: never to the end
	Tried        time.Time `json:"tried"`     // when a refresh last began
	Problem      string    `json:"problem,omitempty"`
	Later        string    `json:"later,omitempty"` // what of the issues without a board is not read yet
}

// withOrganizations gives each row what its forge says of it, and adds a
// row for each repository that has no folder.
func (h *Home) withOrganizations(out *Rows, repos []Repo) {
	out.Organizations = []OrganizationRow{}
	_, all, err := h.organizations()
	if err != nil {
		out.Organizations = append(out.Organizations, OrganizationRow{Place: "home.toml", Problem: app.PlainLine(err.Error())})
		return
	}
	at := map[string]*Repository{}
	for i := range out.Repositories {
		at[out.Repositories[i].Path] = &out.Repositories[i]
	}
	for _, r := range repos {
		if x := at[r.Path]; x != nil && r.doubt != "" {
			x.Reason = strings.TrimPrefix(x.Reason+"; "+r.doubt, "; ")
		}
	}
	here := clonesOf(repos)
	of := map[string]string{}
	for _, r := range repos {
		of[r.Path] = r.of
	}
	var more []Repository
	lists := make([]*listed, len(all))
	for i, o := range all {
		lists[i] = h.list(o)
	}
	names := namesOf(lists)
	for i, o := range all {
		l := lists[i]
		row := OrganizationRow{Place: o.Place, Repositories: len(l.Repos), Refreshed: l.Refreshed, Tried: l.Tried, Problem: l.Problem, Later: l.Later}
		for _, r := range l.Repos {
			if r.Board {
				row.Boards++
			}
			if r.Archived {
				row.Archived++
			}
			why := func() string {
				switch {
				case r.Gone:
					return "not in the list of " + o.at().Host + " any more: deleted, or your login can't read it"
				case r.Refused != "":
					return "no folder: " + r.Refused
				case r.Problem != "":
					return "not refreshed: " + r.Problem
				}
				return ""
			}()
			about, changed := saidBy(r)
			clones := l.clones(r, here)
			for _, c := range clones {
				x := at[c.Path]
				if x == nil {
					continue
				}
				x.Address, x.Archived, x.Fork, x.Made = l.path(r), r.Archived, r.Fork, c.made
				x.About, x.Changed = about, changed
				why := why
				switch moved := !c.only && !strings.EqualFold(c.Origin, l.path(r)); {
				case c.taken && r.Gone:
					why = "its repository is gone from " + o.at().Host + ", and " + c.Origin + " is another one now: send nothing there"
				case c.made && r.Gone && names.others(c.Path, l.key(r)):
					why += ", and " + c.Path + " is another repository now"
				case c.taken:
					why = cmp.Or(why, "it is called "+l.path(r)+" now, and "+c.Origin+" is another repository. Before you push or pull: git remote set-url origin "+originURL(l, r))
				case !c.made && moved && !r.Gone:
					why = cmp.Or(why, "it is called "+l.path(r)+" now: git remote set-url origin "+originURL(l, r))
				case c.made && c.Path != l.path(r) && !r.Gone:
					why = cmp.Or(why, "it is called "+l.path(r)+" now: its folder moves there when its board is closed and nothing is in the way")
				}
				if why != "" {
					x.Reason = strings.TrimPrefix(x.Reason+"; "+why, "; ")
				}
			}
			if len(clones) == 0 {
				x := Repository{Path: l.path(r), State: Listed, Reason: why, Address: l.path(r), Archived: r.Archived, Fork: r.Fork, About: about, Changed: changed}
				if r.Refused != "" { // its name is no path
					x.Path, x.Address = o.at().Host+"/"+app.PlainLine(r.Path), ""
				}
				switch {
				case at[x.Path] != nil && of[x.Path] != "" && of[x.Path] != l.key(r):
					x.Reason = "no folder: the one at " + x.Path + " is of another repository. Move or delete that one, then refresh"
				case x.Reason != "" || r.Archived:
				case r.Made != "" && filepath.Base(r.Made)[0] == '.':
					x.Reason = "its folder is in " + r.Made + ": its place is not free"
				default:
					x.Reason = "no folder yet: refresh makes it"
				}
				if at[x.Path] != nil { // another repository is there
					x.Path += " (on " + o.at().Host + ")"
				}
				more = append(more, x)
			}
		}
		out.Organizations = append(out.Organizations, row)
	}
	out.Repositories = append(out.Repositories, more...)
	slices.SortStableFunc(out.Repositories, func(a, b Repository) int { return cmp.Compare(a.Path, b.Path) })
}

// find is the walk, and what home knows of each repository. now are lists
// newer than those that are kept.
func (h *Home) find(ctx context.Context, now ...*listed) (Found, error) {
	f, err := h.finder.find(ctx, h.o.Folder)
	if err != nil {
		return f, err
	}
	_, all, _ := h.organizations() // the page says what is wrong with it
	lists := now
	for _, o := range all {
		if !slices.ContainsFunc(now, func(l *listed) bool { return l.at().Same(o.at()) }) {
			lists = append(lists, h.list(o))
		}
	}
	names := namesOf(lists)
	type of struct {
		r   *listedRepo
		key string
	}
	made := map[string]of{}
	logins := map[string]string{}
	for _, l := range lists {
		for _, r := range l.Repos {
			if r.Made != "" {
				made[r.Made] = of{r, l.key(r)}
			}
			logins[l.key(r)] = l.Login
		}
	}
	root, err := os.OpenRoot(f.Root)
	if err != nil {
		return f, err
	}
	defer root.Close()
	for i := range f.Repos {
		r := &f.Repos[i]
		if r.Problem != "" {
			continue
		}
		if m, ok := made[r.Path]; ok && r.Common == filepath.Join(f.Root, filepath.FromSlash(r.Path), ".git") {
			if why, err := plain(root, r.Path, m.r); why == "" && err == nil {
				r.made, r.of, r.login = true, m.key, logins[m.key]
				continue
			}
		}
		r.of, r.doubt = h.whose(names, *r)
		r.taken = r.of != "" && names.others(r.Origin, r.of)
		r.login = logins[r.of]
		if at := h.copyOf(r.Common); r.of != "" && h.readFor(*r) == r.of && isGitDir(at) {
			r.copy = at
		}
	}
	for _, l := range lists {
		for _, r := range l.Repos {
			of := l.key(r)
			for i := range f.Repos {
				if f.Repos[i].of == of {
					h.fromForge(names, l, r, &f.Repos[i])
				}
			}
		}
	}
	f.only = h.withoutFolder(names, lists, f.Repos)
	return f, nil
}

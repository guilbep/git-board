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

// The refresh of the organizations (docs/plans/257-home.md, 14): their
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
	return out, ctx.Err()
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

func (h *Home) refreshOne(ctx context.Context, l *listed, out *Refreshed, tell func(done, total int)) error {
	ctx, org, end, err := h.open(ctx, l.Organization)
	if err != nil {
		return err
	}
	defer end()
	ctx, half := app.HalfOf(ctx, l.at().Host)
	l.Login = org.Login
	repos, err := org.Repositories(ctx)
	if err != nil {
		return app.Waited(ctx, err)
	}
	now := time.Now()
	l.merge(repos, now)
	if err := h.moves(l); err != nil {
		return err
	}
	if err := h.makeFolders(ctx, l, nil); err != nil {
		return app.Waited(ctx, err)
	}
	found, err := h.find(ctx, l)
	if err != nil {
		return err
	}
	here := clonesOf(found.Repos)
	type job struct {
		r    *listedRepo
		into []Repo // the clones, or the folder that home made
	}
	var todo []job
	for _, r := range l.Repos {
		if r.Gone || r.Refused != "" || !r.Board && now.Sub(r.Looked) < lookEach {
			continue
		}
		into := slices.DeleteFunc(l.clones(r, here), func(c Repo) bool { return !c.gitBoard() })
		if len(into) > 0 {
			todo = append(todo, job{r, into})
		}
	}
	err = h.eachOf(ctx, len(todo), tell, func(i int) error {
		r := todo[i].r
		var errs []error
		has := false
		for _, c := range todo[i].into {
			board, moved, err := h.fetch(ctx, org, r, c)
			errs = append(errs, err)
			has = has || board
			if moved {
				h.mu.Lock()
				out.Moved++
				h.mu.Unlock()
			}
		}
		if err := errors.Join(errs...); err != nil {
			if ctx.Err() == nil {
				r.Problem = app.PlainLine(app.NoCredentials(err.Error()))
				h.mu.Lock()
				out.Failed++
				h.mu.Unlock()
			}
			return err
		}
		r.Board, r.Looked, r.Problem = has, now, ""
		return nil
	})
	if err != nil {
		return app.Waited(ctx, err)
	}
	// the settings of the boards whose code is not here: the forge's API is
	// asked one thing at a time
	for _, j := range todo {
		if !j.r.Board || !j.into[0].made || j.r.Settings == j.r.Pushed && j.r.Pushed != "" {
			continue
		}
		data, err := org.Settings(ctx, j.r.Repository)
		if err != nil {
			if err = app.Waited(ctx, err); ctx.Err() != nil {
				return err
			}
			j.r.Problem = "its settings were not read: " + app.PlainLine(app.NoCredentials(err.Error()))
			continue
		}
		at := app.HomeSettings(j.into[0].Common)
		if data == nil {
			err = os.Remove(at)
		} else {
			err = replace(at, data)
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		j.r.Settings = j.r.Pushed
	}
	l.Refreshed = now
	return h.readIssues(ctx, org, l, here, half, tell)
}

// eachOf runs f for 0 to n-1, 8 at a time, beside the reads of the page. It
// ends before when many fail in a row: a forge that doesn't answer is not
// waited for 294 times.
func (h *Home) eachOf(ctx context.Context, n int, tell func(done, total int), f func(i int) error) error {
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	next := make(chan int)
	var mu sync.Mutex
	done, row := 0, 0
	var wg sync.WaitGroup
	for range min(atOnce, n) {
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
	_ = h.eachOf(ctx, len(repos), tell, func(i int) error {
		r := repos[i]
		if r.Refused != "" {
			return nil
		}
		return h.lookForBoard(ctx, org, r)
	})
}

func (h *Home) lookForBoard(ctx context.Context, org *app.Organization, r *listedRepo) error {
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

// fetch brings the board of a repository from its forge: into the folder
// that home made for it, or beside a person's clone, into home's copy.
func (h *Home) fetch(ctx context.Context, org *app.Organization, r *listedRepo, c Repo) (has, moved bool, err error) {
	into := c.Common
	if !c.made {
		if err := h.readsFor(c, org.Place.Host+" "+r.ID); err != nil {
			return false, false, err
		}
		if into, err = h.makeCopy(ctx, c.Common); err != nil {
			return false, false, err
		}
	}
	s, err := gitstore.OpenGitDir(into)
	if err != nil {
		return false, false, err
	}
	defer s.Close()
	before, err := s.Heads(ctx, app.Kinds...)
	if err != nil {
		return false, false, err
	}
	sent := before
	if c.made {
		if n, err := unsent(ctx, into); err != nil {
			return false, false, err
		} else if n > 0 {
			sent = nil
		}
	}
	url, login := org.Git(r.Path)
	if _, err := h.git(ctx, fromForge, login, append([]string{"--git-dir=" + into}, fetchArgs(url, "origin")...)...); err != nil {
		return false, false, err
	}
	if c.made {
		err = h.settle(ctx, s, into, sent, "origin")
	} else {
		err = h.join(ctx, s, into, c, before)
	}
	if err != nil {
		return false, false, err
	}
	after, err := s.Heads(ctx, app.Kinds...)
	return len(after) > 0, !slices.Equal(before, after), err
}

// fetchArgs fetch a board alone, to the copies that a clone keeps of its
// remotes' (store/git/remote.go).
func fetchArgs(from, remote string) []string {
	args := []string{"fetch", "--quiet", "--prune", "--no-tags", "--no-write-fetch-head", from}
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
	var more []Repository
	for _, o := range all {
		l := h.list(o)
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
			clones := l.clones(r, here)
			for _, c := range clones {
				x := at[c.Path]
				if x == nil {
					continue
				}
				x.Address, x.Archived, x.Fork, x.Made = l.path(r), r.Archived, r.Fork, c.made
				why := why
				switch moved := !c.only && !strings.EqualFold(c.Origin, l.path(r)); {
				case c.taken && r.Gone:
					why = "its repository is gone from " + o.at().Host + ", and " + c.Origin + " is another one now: send nothing there"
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
				x := Repository{Path: l.path(r), State: Listed, Reason: why, Address: l.path(r), Archived: r.Archived, Fork: r.Fork}
				if r.Refused != "" { // its name is no path
					x.Path, x.Address = o.at().Host+"/"+app.PlainLine(r.Path), ""
				}
				switch {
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
			if why, err := plain(root, r.Path, m.r.Config); why == "" && err == nil {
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

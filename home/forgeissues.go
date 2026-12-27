package home

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/forge"
)

// The issues of an organization's repositories that have no board
// (docs/plans/257-home.md, 15): read from the forge into a copy in home's
// cache, so that lists, news and search work as for a board, offline. A copy
// is of a repository by the forge's id for it (listed.key), and of no other.
// Every request is a read. The lists come first, then the comments; what a
// limit or a stop leaves is noted, and the next refresh goes on there.

const (
	// mostPages is how many pages of one repository a refresh reads: a huge
	// one doesn't hold the others.
	mostPages = 100
	// pagesAtOnce are taken in together.
	pagesAtOnce = 10
	// mostAlone is how many issues a refresh asks the comments of one by one.
	mostAlone = 1000
	// late is how much later than it says a forge can date a change, and how
	// wrong this computer's clock may be, in seconds.
	late = 5 * 60
	// askedEach is how often a repository is asked itself, whatever its
	// organization's list says, or a refusal said.
	askedEach = 24 * time.Hour
)

// round is how far a list was read, and the reading that goes on.
type round struct {
	forge.Cursor
	Had   int64 // Since, before the reading that goes on
	Going bool  // cut: it goes on from Cursor
	Once  bool  // it was read to its end before
}

// begin is where to read on from.
func (r *round) begin() {
	if !r.Going {
		r.Going, r.Had, r.Since = true, r.Since, max(r.Since-late, 0)
	}
	r.Page = 0
}

// keep notes where the reading is: at a first page, as a later one does not
// hold, and not after now, or nothing that comes until then would be read.
func (r *round) keep(at forge.Cursor, now time.Time) {
	r.Cursor = forge.Cursor{Since: min(at.Since, now.Unix())}
}

// end keeps the place when nothing came: the next reading asks the same, which
// costs nothing where the forge says that nothing changed.
func (r *round) end(now time.Time) {
	r.Going, r.Once, r.Since = false, true, min(max(r.Since, r.Had), now.Unix())
}

// walk goes through a list. What changes while a second of several pages is
// read leaves it, and the rest moves to pages that were read: so such a second
// is read again from its first page, until nothing new comes.
type walk struct {
	at    forge.Cursor
	seen  map[string]bool // in that second; nil outside
	news  bool            // in this pass
	again int
}

// mostAgain is how often a second is read again.
const mostAgain = 10

// step takes a page in, by what tells its things apart, and the place after
// it. isNew are those that this second did not have.
func (w *walk) step(keys []string, next forge.Cursor, more bool) (isNew []bool, goesOn bool) {
	from := w.at
	w.at = next
	several := from.Page > 1 || next.Page > 1
	if several && w.seen == nil {
		w.seen = map[string]bool{}
	}
	for _, k := range keys {
		isNew = append(isNew, !w.seen[k])
		if several && !w.seen[k] {
			w.seen[k], w.news = true, true
		}
	}
	switch {
	case next.Page > 1:
		return isNew, more
	case several && w.news && w.again < mostAgain:
		w.at, w.news = forge.Cursor{Since: from.Since}, false
		w.again++
		return isNew, true
	}
	w.seen, w.news, w.again = nil, false, 0
	return isNew, more
}

// goes says that a refresh reads on after so many pages: a second is not cut,
// or it would be begun again each time.
func (w *walk) goes(pages, most int) bool {
	return pages < most || w.seen != nil && pages < 10*most
}

// issuesState is what home knows of a copy.
type issuesState struct {
	Path     string // what its repository was called: a copy has its addresses
	Issues   round
	Comments round              // where a forge has one list for a repository
	Changed  bool               // since it was read
	Any      bool               // it has an issue
	Wait     map[string]waiting // the issues whose comments are not read, by number
	Asked    time.Time
	Problem  string // why the forge does not give them
	No       bool   // that is a no: asked again after a day, not at the next refresh
}

type waiting struct {
	First bool  // it concerns the person, or no list will have them
	None  bool  // the forge has none at its address: not asked again until it changes
	At    int64 // when it last changed
}

// lacks is what of the issues is not there; "" for nothing.
func (s *issuesState) lacks() string {
	switch {
	case s.Problem != "" && s.Issues.Once:
		return "what is new in its issues was not all read: " + s.Problem
	case s.Problem != "":
		return "its issues were not read: " + s.Problem
	case !s.Issues.Once && !s.Any:
		return "its issues are not read yet"
	case !s.Issues.Once:
		return "not all its issues are read yet"
	}
	return ""
}

// issuesAt is where the copy of a repository is.
func (h *Home) issuesAt(key string) string {
	sum := sha256.Sum256([]byte(key))
	return filepath.Join(h.o.Cache, "issues", hex.EncodeToString(sum[:16]))
}

func issuesStateFile(dir string) string { return filepath.Join(dir, "state.json") }

func readIssuesState(dir string) (s *issuesState, ok bool) {
	s = &issuesState{}
	data, err := os.ReadFile(issuesStateFile(dir))
	if err != nil || json.Unmarshal(data, s) != nil {
		s = &issuesState{}
	}
	ok = s.Path != ""
	if s.Wait == nil {
		s.Wait = map[string]waiting{}
	}
	return s, ok
}

// sure says that the forge has the repository at an address that is its
// alone, inside the organization.
func (l *listed) sure(r *listedRepo) bool {
	_, ok := issues.NewPlace(l.at().Host, r.Path)
	return ok && !r.Gone && !strings.HasSuffix(r.Refused, byCapitals) && strings.HasPrefix(strings.ToLower(r.Path), strings.ToLower(l.at().Path)+"/")
}

// mayRead says that home reads the issues of a repository on its forge:
// what has a board is read from its board alone.
func (l *listed) mayRead(r *listedRepo) bool {
	return l.sure(r) && !r.Board && !r.Looked.IsZero() && !r.NoIssues
}

// ownBoard says that a clone has a board, sent to its forge or not.
func (r Repo) ownBoard() bool { return !r.gitBoard() || hasBoard(r.Common) }

// fromForge gives a repository what home read of its forge.
func (h *Home) fromForge(n names, l *listed, r *listedRepo, to *Repo) {
	dir := h.issuesAt(l.key(r))
	to.archived = r.Archived
	s, ok := readIssuesState(dir)
	if r.Board || !ok && !l.mayRead(r) {
		return
	}
	if s.Any && isGitDir(dir) {
		to.issues = dir
	}
	to.lacks, to.comments = s.lacks(), len(s.Wait)
	to.unnamed = n.others(l.path(r), l.key(r))
}

// withoutFolder are the repositories that have issues, or lack them, and no
// folder here.
func (h *Home) withoutFolder(n names, lists []*listed, repos []Repo) (out []Repo) {
	here := clonesOf(repos)
	used := map[string]bool{}
	for _, r := range repos {
		used[r.Path] = true
	}
	for _, l := range lists {
		for _, r := range l.Repos {
			if len(l.clones(r, here)) > 0 {
				continue
			}
			x := Repo{Path: l.at().Host + "/" + app.PlainLine(r.Path), of: l.key(r), login: l.Login, only: true}
			x.Common = h.issuesAt(x.of)
			x.Dir = x.Common
			h.fromForge(n, l, r, &x)
			if x.issues == "" && x.lacks == "" {
				continue
			}
			if used[x.Path] { // another repository is there
				x.Path += " (id " + app.PlainLine(r.ID) + ")"
			}
			used[x.Path] = true
			out = append(out, x)
		}
	}
	return out
}

// all are the repositories of the walk, and those without a folder whose
// issues home reads.
func (h *Home) all(ctx context.Context) (Found, error) {
	f, err := h.find(ctx)
	f.Repos = append(slices.Clip(f.Repos), f.only...)
	return f, err
}

// asking is the reading of an organization's issues.
type asking struct {
	h      *Home
	org    *app.Organization
	l      *listed
	half   *app.Half
	silent int // how many repositories in a row did not answer
}

// issuesOf is one repository in it.
type issuesOf struct {
	*issuesState
	r   *listedRepo
	dir string
}

// save writes what is known, when it changed.
func (x *issuesOf) save() error {
	data, err := json.Marshal(x.issuesState)
	if err != nil {
		return err
	}
	if had, _ := os.ReadFile(issuesStateFile(x.dir)); string(had) == string(data) {
		return nil
	}
	return replace(issuesStateFile(x.dir), data)
}

// open opens the copy, made when it isn't there: a folder with a state alone
// is in the way. What it says is in x, which is saved again.
func (a *asking) open(ctx context.Context, x *issuesOf) (*app.IssuesCopy, error) {
	if !isGitDir(x.dir) {
		if err := os.RemoveAll(x.dir); err != nil {
			return nil, err
		}
	}
	if err := a.h.makeBare(ctx, x.dir, [2]string{"board.datastore", "forge"}, [2]string{"remote.origin.url", originURL(a.l, x.r)}); err != nil {
		return nil, err
	}
	return app.OpenIssuesCopy(ctx, x.dir, issues.Place{Host: a.l.at().Host, Path: x.r.Path})
}

// failed notes why a repository's issues did not come. Its error ends the
// reading of all.
func (a *asking) failed(ctx context.Context, x *issuesOf, err error) error {
	if w := (*app.ForgeWait)(nil); errors.As(err, &w) || ctx.Err() != nil {
		return cmp.Or(x.save(), app.Waited(ctx, err))
	}
	host, silent := a.l.at().Host, a.silent
	a.silent, x.No = 0, true
	switch {
	case errors.Is(err, forge.ErrMoved):
		x.Problem = host + " says that they are at another address"
	case errors.Is(err, forge.ErrNotFound):
		x.Problem = host + " says that they are not there, or not for your login (404)"
	case errors.Is(err, forge.ErrRefused):
		x.Problem = host + " does not let your login read them (403)"
	default:
		x.No = false
		x.Problem = app.PlainLine(app.NoCredentials(err.Error()))
		if a.silent = silent + 1; a.silent == 3 {
			return cmp.Or(x.save(), fmt.Errorf("%d repositories in a row did not answer: %w", a.silent, err))
		}
	}
	return x.save()
}

// readIssues reads what changed in the issues of the repositories without a
// board. here are the clones (clonesOf). What it left is in l.Later. Its
// error is one of this computer, or a person's stop.
func (h *Home) readIssues(ctx context.Context, org *app.Organization, l *listed, here map[string][]Repo, half *app.Half, tell func(done, total int)) error {
	a := &asking{h: h, org: org, l: l, half: half}
	now := time.Now()
	if err := h.lookWithoutFolder(ctx, org, l, here, now); err != nil {
		return err
	}
	var all, due []*issuesOf
	for _, r := range l.Repos {
		dir := h.issuesAt(l.key(r))
		if r.Board || slices.ContainsFunc(l.clones(r, here), Repo.ownBoard) {
			_ = os.RemoveAll(dir) // its board has them
			continue
		}
		if !l.mayRead(r) {
			continue
		}
		s, ok := readIssuesState(dir)
		if ok && s.Path != r.Path { // its addresses are the ones of before
			if err := os.RemoveAll(dir); err != nil {
				return err
			}
			s, _ = readIssuesState(dir)
		}
		s.Path = r.Path
		all = append(all, &issuesOf{s, r, dir})
	}
	err := a.changed(ctx, all, now)
	if err == nil {
		for _, x := range all {
			switch old := now.Sub(x.Asked) >= askedEach; {
			case x.No && !old:
			case x.Problem != "", x.Changed, !x.Issues.Once, x.Issues.Going, old && !x.r.Archived:
				due = append(due, x)
			}
		}
		// who waits the longest, then the last changed: one that never
		// answers doesn't hold the others the next time
		slices.SortStableFunc(due, func(x, y *issuesOf) int {
			return cmp.Or(x.Asked.Compare(y.Asked), cmp.Compare(y.r.Pushed, x.r.Pushed))
		})
		for i, x := range due {
			if err = a.list(ctx, x, now); err != nil {
				break
			}
			if tell != nil {
				tell(i+1, len(due))
			}
		}
	}
	if err == nil {
		err = a.comments(ctx, all, now)
	}
	unread, waits := 0, 0
	for _, x := range all {
		if waits += len(x.Wait); x.Problem == "" && !x.Issues.Once {
			unread++
		}
	}
	var left []string
	if unread > 0 {
		left = append(left, "the issues of "+counted(unread, "repository", "repositories"))
	}
	if waits > 0 {
		left = append(left, "the comments of "+counted(waits, "issue", "issues"))
	}
	if l.Later = strings.Join(left, " and "); l.Later != "" {
		l.Later = "not read yet: " + l.Later + ". The next refresh goes on"
	}
	if w := (*app.ForgeWait)(nil); err != nil && (errors.As(err, &w) || ctx.Err() == nil) {
		l.Later = strings.TrimSuffix(app.PlainLine(app.NoCredentials(err.Error()))+"; "+l.Later, "; ")
		return nil
	}
	return err
}

// noByGit says that git may not read a repository: that is an answer, and the
// login may read its issues.
func noByGit(err error) bool { return strings.Contains(err.Error(), "returned error: 403") }

// lookWithoutFolder asks for the boards of the repositories that no folder
// or clone is fetched for: an archived one once, the others once a day.
func (h *Home) lookWithoutFolder(ctx context.Context, org *app.Organization, l *listed, here map[string][]Repo, now time.Time) error {
	var todo []*listedRepo
	for _, r := range l.Repos {
		if l.sure(r) && !r.Board && len(l.clones(r, here)) == 0 && (r.Looked.IsZero() || !r.Archived && now.Sub(r.Looked) >= lookEach) {
			todo = append(todo, r)
		}
	}
	err := h.eachOf(ctx, len(todo), nil, func(i int) error {
		err := h.lookForBoard(ctx, org, todo[i])
		if err == nil || noByGit(err) {
			todo[i].Looked = now
		}
		return err
	})
	if ctx.Err() != nil {
		return app.Waited(ctx, err)
	}
	return nil // the ones that did not answer are asked the next time
}

// changed marks the repositories whose issues changed, from the one list of
// the organization. Without such a list, as for an account, all are asked.
func (a *asking) changed(ctx context.Context, all []*issuesOf, now time.Time) error {
	at := &a.l.Changes
	if !slices.ContainsFunc(all, func(x *issuesOf) bool { return x.Issues.Once }) {
		*at = round{Cursor: forge.Cursor{Since: now.Unix()}} // all are read now
		return nil
	}
	if at.Since == 0 {
		at.Since = now.Add(-askedEach).Unix()
	}
	at.begin()
	by := map[string]*issuesOf{}
	for _, x := range all {
		by[x.r.ID] = x
	}
	w := walk{at: at.Cursor}
	for pages := 0; w.goes(pages, a.h.pages); pages++ {
		if err := a.half.Used(); err != nil {
			return err
		}
		ids, next, more, err := a.org.Changed(ctx, w.at)
		if errors.Is(err, forge.ErrNotFound) || errors.Is(err, forge.ErrRefused) {
			for _, x := range all {
				x.Changed = !x.r.Archived
			}
			return nil
		}
		if err != nil {
			return app.Waited(ctx, err)
		}
		for _, id := range ids {
			if x := by[id]; x != nil && !x.Changed {
				x.Changed = true
				if err := x.save(); err != nil { // before the place in the list
					return err
				}
			}
		}
		_, more = w.step(ids, next, more)
		if at.keep(w.at, now); !more {
			at.end(now)
			return nil
		}
	}
	return nil
}

// list reads what changed in a repository's issues, without comments.
func (a *asking) list(ctx context.Context, x *issuesOf, now time.Time) error {
	x.Asked, x.Problem, x.No = now, "", false
	x.Issues.begin()
	var to *app.IssuesCopy
	defer func() {
		if to != nil {
			to.Close()
		}
	}()
	var has map[string]bool
	w := walk{at: x.Issues.Cursor}
	for pages, more := 0, true; more && w.goes(pages, a.h.pages); {
		var got []forge.Listed
		var err error
		for i := 0; more && i < pagesAtOnce && err == nil && w.goes(pages, a.h.pages); i++ {
			if err = a.half.Used(); err != nil {
				break
			}
			page, next, further, perr := a.org.Issues(ctx, x.r.Repository, w.at)
			if err = perr; err == nil {
				keys := make([]string, len(page))
				for i, g := range page {
					keys[i] = fmt.Sprint(g.Number, " ", g.Updated)
				}
				var isNew []bool
				isNew, more = w.step(keys, next, further)
				for i, g := range page {
					if isNew[i] {
						got = append(got, g)
					}
				}
				pages++
			}
		}
		if len(got) > 0 && ctx.Err() == nil {
			var terr error
			if to == nil {
				if to, terr = a.open(ctx, x); terr == nil {
					has, terr = to.Has()
				}
			}
			if terr == nil {
				terr = a.take(ctx, x, to, got, has)
			}
			if terr != nil {
				return a.failed(ctx, x, terr)
			}
			x.Any = true
		}
		if ctx.Err() == nil {
			x.Issues.keep(w.at, now) // after the last page that came
		}
		if err != nil {
			return a.failed(ctx, x, err)
		}
		a.silent = 0
		if !more {
			x.Issues.end(now)
			x.Changed = false
		}
		if err := x.save(); err != nil {
			return err
		}
	}
	return nil
}

// take brings a part of a list in the copy, and notes whose comments wait.
func (a *asking) take(ctx context.Context, x *issuesOf, to *app.IssuesCopy, got []forge.Listed, has map[string]bool) error {
	list := make([]forge.Issue, len(got))
	for i, g := range got {
		list[i] = g.Issue
	}
	if err := to.Take(ctx, list); err != nil {
		return err
	}
	me := strings.ToLower(a.l.Login)
	for _, g := range got {
		if g.Comments == 0 {
			delete(x.Wait, g.Number)
			continue
		}
		first := me != "" && (strings.EqualFold(g.Author.Login, me) || strings.Contains(strings.ToLower(g.Body), "@"+me) ||
			slices.ContainsFunc(g.Assignees, func(u forge.Account) bool { return strings.EqualFold(u.Login, me) }))
		if a.org.ListsComments() && x.Comments.Once {
			// the list goes on from where it was: an issue that is new here,
			// as one moved from another repository, has older ones
			first = !has[g.Number]
		}
		x.Wait[g.Number] = waiting{First: first || x.Wait[g.Number].First, At: g.Updated}
	}
	for _, g := range got {
		has[g.Number] = true
	}
	return nil
}

// comments reads those that wait: first of the issues that concern the
// person, then the rest, the repository that changed last first.
func (a *asking) comments(ctx context.Context, all []*issuesOf, now time.Time) error {
	last := map[*issuesOf]int64{}
	for _, x := range all {
		for _, w := range x.Wait {
			last[x] = max(last[x], w.At)
		}
	}
	all = slices.DeleteFunc(slices.Clone(all), func(x *issuesOf) bool { return len(x.Wait) == 0 })
	slices.SortStableFunc(all, func(x, y *issuesOf) int { return cmp.Compare(last[y], last[x]) })
	alone := mostAlone
	for _, first := range []bool{true, false} {
		for _, x := range all {
			if x.Problem != "" || len(x.Wait) == 0 {
				continue
			}
			// their list drops those of an issue that is not here yet
			if !first && a.org.ListsComments() && !x.Issues.Once {
				continue
			}
			if !first && a.org.ListsComments() && !slices.ContainsFunc(slices.Collect(maps.Values(x.Wait)), func(w waiting) bool { return !w.None }) {
				continue
			}
			var err error
			if first || !a.org.ListsComments() {
				err = a.oneByOne(ctx, x, first, &alone)
			} else {
				err = a.together(ctx, x, now)
			}
			if err != nil {
				if err = a.failed(ctx, x, err); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// oneByOne asks each issue for its comments, the last changed first.
func (a *asking) oneByOne(ctx context.Context, x *issuesOf, first bool, most *int) error {
	numbers := slices.SortedFunc(maps.Keys(x.Wait), func(m, n string) int {
		return cmp.Or(cmp.Compare(x.Wait[n].At, x.Wait[m].At), cmp.Compare(m, n))
	})
	if first {
		numbers = slices.DeleteFunc(numbers, func(n string) bool { return !x.Wait[n].First })
	}
	numbers = slices.DeleteFunc(numbers, func(n string) bool { return x.Wait[n].None })
	numbers = numbers[:min(len(numbers), *most)]
	if len(numbers) == 0 {
		return nil
	}
	to, err := a.open(ctx, x)
	if err != nil {
		return err
	}
	defer to.Close()
	for some := range slices.Chunk(numbers, 50) {
		by := map[string][]forge.Comment{}
		for _, n := range some {
			if err = a.half.Used(); err != nil {
				break
			}
			*most--
			got, cerr := a.org.Comments(ctx, x.r.Repository, n)
			if errors.Is(cerr, forge.ErrNotFound) { // gone since, or a wrong answer: it stays among those not read
				w := x.Wait[n]
				w.None = true
				x.Wait[n] = w
				continue
			}
			if cerr != nil {
				err = cerr
				break
			}
			by[n] = got
		}
		if ctx.Err() == nil {
			if terr := to.Comments(ctx, by); terr != nil {
				return terr
			}
			for n := range by {
				delete(x.Wait, n)
			}
			err = cmp.Or(x.save(), err)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// together reads the repository's one list of comments on from where it was.
func (a *asking) together(ctx context.Context, x *issuesOf, now time.Time) error {
	to, err := a.open(ctx, x)
	if err != nil {
		return err
	}
	defer to.Close()
	x.Comments.begin()
	w := walk{at: x.Comments.Cursor}
	for pages, more := 0, true; more && w.goes(pages, a.h.pages); {
		by := map[string][]forge.Comment{}
		for i := 0; more && i < pagesAtOnce && err == nil && w.goes(pages, a.h.pages); i++ {
			if err = a.half.Used(); err != nil {
				break
			}
			got, next, further, perr := a.org.AllComments(ctx, x.r.Repository, w.at)
			if err = perr; err != nil {
				break
			}
			pages++
			keys := make([]string, len(got))
			for i, c := range got {
				keys[i] = fmt.Sprint(c.ID, " ", c.Edited, " ", c.Body)
			}
			var isNew []bool
			isNew, more = w.step(keys, next, further)
			for i, c := range got {
				if !isNew[i] {
					continue
				}
				had := slices.DeleteFunc(by[c.Number], func(had forge.Comment) bool { return had.ID == c.ID }) // on two pages
				by[c.Number] = append(had, c.Comment)
			}
		}
		if ctx.Err() == nil {
			if terr := to.Comments(ctx, by); terr != nil {
				return terr
			}
			if x.Comments.keep(w.at, now); err == nil && !more {
				x.Comments.end(now)
				maps.DeleteFunc(x.Wait, func(_ string, w waiting) bool { return !w.First }) // those are asked alone
			}
			err = cmp.Or(x.save(), err)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// dropIssues deletes the copies of an organization that is taken out, but
// for those that another one here reads too.
func (h *Home) dropIssues(l *listed) {
	others := map[string]bool{}
	s, err := readSettings()
	if err != nil {
		return
	}
	for _, o := range s.Organizations {
		if o != l.Organization {
			x := h.list(o)
			for _, r := range x.Repos {
				others[x.key(r)] = true
			}
		}
	}
	for _, r := range l.Repos {
		if key := l.key(r); !others[key] {
			_ = os.RemoveAll(h.issuesAt(key))
		}
	}
}

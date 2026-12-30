package issues

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/guilbep/git-board/domain/people"
	"github.com/guilbep/git-board/kernel"

	"github.com/guilbep/git-board/obs"

	"sync"

	bsync "github.com/guilbep/git-board/sync"
)

// Service is the issue domain on an open board.
type Service struct {
	Board   *kernel.Board
	Schema  *Schema        // never nil: an empty one without a config
	Avatars people.Avatars // board.avatars
	Me      kernel.ID      // who writes: board.me; "" for no one
	// MeName is what @me means when a request doesn't say: serve's --me,
	// GIT_BOARD_ME; "" for the person who writes.
	MeName string
	// Notice, when set, is told what a read leaves aside (an entity
	// broken, a counter that doesn't read), as v1 logs it.
	Notice Notice
	// Marks, when set, are what a person has read outside this clone: their
	// inbox counts it as seen.
	Marks func(InboxMe) Marks
	// Folder is the clone's own folder, the inbox's files' (v1's).
	Folder string
	// ReadOnly refuses a write to a file of Folder, as the datastore of such
	// a board refuses the others.
	ReadOnly bool
	// Views are .git-board.toml's, which an inbox follows by name.
	Views map[string]View
	// StatusGate, when set, may refuse a move of an issue's status from
	// one value to another (the development cycle's gates). A context
	// from Ungated skips it: the cycle's own actions, a close, a rename.
	StatusGate func(ctx context.Context, is Issue, from, to string) error
	// Signer, when set, signs what a person writes here; a sync's writes
	// do not pass by it. Seals, when set, reads the signatures; it answers
	// nil in a project where nobody can sign.
	Signer kernel.Signer
	Seals  func(ctx context.Context) Seals
	// Writing, when set, brackets each write (a Markdown folder's).
	Writing Writing
	// GitHub is the board's github.com repository, owner/repo, from its
	// forges: whose numbers below the counter's start are the issues'
	// own when the counter doesn't name one (Counter.GitHub).
	GitHub string
	// Held, when set, says which labels the sync keeps off the forge of
	// a key (forge.Forges.Held): none of them waits for that forge.
	Held func(key, label string) bool
	// Left, when set, says which forges the last sync left out, by their
	// sync entity, and why (Forge.Left).
	Left func(ctx context.Context) map[kernel.ID]string
	// CameIn, when set, says what the last whole sync with each forge brought
	// in (Forge.CameIn).
	CameIn func(ctx context.Context) CameIn
	// KeptOff are the places that the last sync kept something of each issue
	// off, as it came from a project that is not public (Thread.KeptOff).
	KeptOff func(ctx context.Context) map[string][]string
	// Sites, when set, are the projects this repository answers to, origin's
	// first: an address on another one is elsewhere (ElsewhereError).
	Sites func(ctx context.Context) []Site
	// Kept, when set, keeps the issues List builds while the board stays
	// (KeptList): a board's lanes and counts filter one build, not one
	// each. Nil builds them each time.
	Kept *KeptList
	// Records, when set, keeps the forges' records while the sync
	// entities stay (KeptRecords). Nil reads them each time.
	Records *KeptRecords
	// RecordRows, when set, keeps the records across processes, by the
	// sync heads' sum (the view's, kernel.Records). Nil: none kept.
	RecordRows kernel.Records
	// Long is a long-lived process (the server): it reads RecordRows whole
	// once per sum and keeps them in Records; else each reading reads the
	// rows it is asked for.
	Long bool
}

// KeptList is the issues a List built, and the board's version they were
// built at: the issues', the people's, the forges' records' and the
// counter's. Its issues are shared: a list filters a copy.
// ponytail: one board's issues in memory, as the view holds them; a
// 50,000-issue board keeps ~50 MB.
type KeptList struct {
	mu      sync.Mutex
	version string
	dir     people.Directory
	list    []Issue

	history map[kernel.ID]keptHistory // History's
}

// built is the people and the list kept at version; ok false when none is.
func (k *KeptList) built(version string) (people.Directory, []Issue, bool) {
	if k == nil || version == "" {
		return people.Directory{}, nil, false
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.version != version {
		return people.Directory{}, nil, false
	}
	return k.dir, k.list, true
}

func (k *KeptList) keep(version string, dir people.Directory, list []Issue) {
	if k == nil || version == "" {
		return
	}
	k.mu.Lock()
	k.version, k.dir, k.list = version, dir, list
	k.mu.Unlock()
}

// Version is the board's version as a list reads it (version): a reply
// built from it holds while it stays; "" when it can't be told.
func (s *Service) Version(ctx context.Context) string { return s.version(s.Board.Snapshot(ctx)) }

// version is what a built list depends on: the issues and the people (the
// view's marks), the forges' records and the counter (the store's); ""
// when it can't be told, and nothing is kept.
func (s *Service) version(ctx context.Context) string {
	if s.Kept == nil {
		return ""
	}
	if o, _ := ctx.Value(readOnceKey{}).(*readOnce); o != nil { // a batch: once for its lists
		o.mu.Lock()
		defer o.mu.Unlock()
		if o.version == nil {
			v := s.version1(ctx)
			o.version = &v
		}
		return *o.version
	}
	return s.version1(ctx)
}

func (s *Service) version1(ctx context.Context) string {
	v, err := s.Board.Version(ctx, Kind, people.Kind)
	if err != nil {
		return ""
	}
	// the forges' records aren't in the view: their heads, as the store
	// lists them (ThreadsMark's)
	heads, err := s.Board.Store().Heads(ctx, bsync.Kind.Name())
	if err != nil {
		return ""
	}
	for _, h := range heads {
		v += "sync " + h.ID + " " + h.Version + "\n"
	}
	if c := s.Board.Store().Caps().Counter; c != nil {
		_, cv, err := c.Count(ctx)
		if err != nil {
			return ""
		}
		v += "counter " + cv
	}
	return v
}

// notice tells s.Notice, if any.
func (s *Service) notice(format string, args ...any) {
	if s.Notice != nil {
		s.Notice(format, args...)
	}
}

// DefaultFilter is ls's filter when none is given.
const DefaultFilter = "is:open"

// FilterError is a filter that can't be answered as written, whatever the
// board holds: @me when it means nobody, a date that isn't one.
type FilterError struct{ Err error }

func (e *FilterError) Error() string { return e.Err.Error() }
func (e *FilterError) Unwrap() error { return e.Err }

// ErrNoMe is @me with no one to mean.
var ErrNoMe = errors.New("@me is the person you write as: choose one (git board me --new, Settings › You), or pass --me / set GIT_BOARD_ME")

// ListReq asks for the issues a filter matches.
type ListReq struct {
	Filter string    // ls's grammar; "" matches every issue
	Me     string    // what @me means: --me, GIT_BOARD_ME; "" for the person who writes
	Today  time.Time // what @today and sprints mean; zero is now
}

// List answers the issues r.Filter matches, oldest first (by creation,
// then id), as v1's ls lists them before its --sort.
func (s *Service) List(ctx context.Context, r ListReq) ([]Issue, error) {
	list, _, err := s.list(ctx, r, false)
	return list, err
}

// Refs is List without a copy: the issues are those that Kept shares, to
// read and not to change.
func (s *Service) Refs(ctx context.Context, r ListReq) ([]*Issue, error) {
	a, err := s.ask(ctx, r, false)
	if err != nil {
		return nil, err
	}
	var out []*Issue
	for i := range a.all {
		if Matches(a.all[i], a.conds, s.Schema, a.me, a.today) {
			out = append(out, &a.all[i])
		}
	}
	return out, nil
}

// Still marks ctx as reads of a board that the caller knows not to have
// moved since the list that Kept has was built: it is not asked again.
func (s *Service) Still(ctx context.Context) context.Context {
	if s.Kept == nil {
		return ctx
	}
	s.Kept.mu.Lock()
	version := s.Kept.version
	s.Kept.mu.Unlock()
	if version == "" {
		return ctx
	}
	return context.WithValue(s.Board.Still(ctx, Kind, people.Kind), readOnceKey{}, &readOnce{kept: map[bool]reading{}, version: &version})
}

// ListLate is List for a caller that sorts, cuts and prints: when the
// filter reads no forge (free text, number:), the issues come without
// what their forges give (Forges, GithubURL, Shown, a Number from a
// forge), and forge gives it to the issues the caller keeps, before it
// reads any of it. forge does nothing when the issues came with theirs.
func (s *Service) ListLate(ctx context.Context, r ListReq) (list []Issue, forge func([]Issue), err error) {
	return s.list(ctx, r, true)
}

// forgesRead says a filter reads an issue's forges: free text (its
// number, itself), number:, follows: (a followed view's filter).
func forgesRead(conds []Condition) bool {
	return slices.ContainsFunc(conds, func(c Condition) bool { return c.Kind == QText || c.Kind == QNumber || c.Kind == QFollows })
}

func (s *Service) list(ctx context.Context, r ListReq, late bool) ([]Issue, func([]Issue), error) {
	a, err := s.ask(ctx, r, late)
	if err != nil {
		return nil, nil, err
	}
	out := []Issue{}
	for i := range a.all {
		if Matches(a.all[i], a.conds, s.Schema, a.me, a.today) {
			out = append(out, a.all[i])
		}
	}
	return out, a.forge, nil
}

// asked is a filter made ready, and the issues to hold against it: they are
// shared (KeptList).
type asked struct {
	all   []Issue
	conds []Condition
	me    string
	today time.Time
	forge func([]Issue) // ListLate's
}

func (s *Service) ask(ctx context.Context, r ListReq, late bool) (asked, error) {
	forge := func([]Issue) {}
	ctx = s.Board.Snapshot(ctx)
	if r.Today.IsZero() {
		r.Today = time.Now()
	}
	version := s.version(ctx)
	dir, list, kept := s.Kept.built(version)
	if !kept {
		var err error
		if dir, err = people.Read(ctx, s.Board, s.Avatars); err != nil {
			return asked{}, err
		}
	}
	// the free text's hits first: a first build then indexes as it reads
	conds, me, err := s.prepare(ctx, dir, r, true)
	if err != nil {
		return asked{}, err
	}
	switch {
	case kept:
	case late && !forgesRead(conds): // without forges: not kept
		rd := s.reading(ctx, s.notice, true)
		bare := rd
		bare.bare = true
		if list, err = s.build(ctx, dir, bare); err != nil {
			return asked{}, err
		}
		// ponytail: every link in one read, for -L 10 too; read by issue
		// when a short list shows slow
		forge = func(l []Issue) {
			links := rd.links()
			for i := range l {
				l[i].forged(links[l[i].ID])
				l[i].Shown = l[i].ShownTitle()
				l[i].numbered(rd.cnt)
			}
		}
	default:
		if list, err = s.build(ctx, dir, s.reading(ctx, s.notice, true)); err != nil {
			return asked{}, err
		}
		s.Kept.keep(version, dir, list)
	}
	if slices.ContainsFunc(conds, func(c Condition) bool { return c.Kind == QFollows }) {
		f, err := s.following(ctx, dir, me, slices.Clone(list), r.Today)
		if err != nil {
			return asked{}, err
		}
		for i := range conds {
			if conds[i].Kind == QFollows {
				conds[i].Followed = f
			}
		}
	}
	return asked{list, conds, me, r.Today, forge}, nil
}

// build is every issue, as a list shows it, oldest first, from the
// view's rows.
func (s *Service) build(ctx context.Context, dir people.Directory, rd reading) ([]Issue, error) {
	rows, err := Kind.List(ctx, s.Board, kernel.Query{Sort: "created"})
	if err != nil {
		return nil, fmt.Errorf("listing the issues: %w", err)
	}
	broken, err := s.Board.Broken(ctx)
	if err != nil {
		return nil, err
	}
	for _, b := range broken {
		s.notice("%s %s: %v", b.Kind, b.ID, b.Err)
	}
	if !rd.bare {
		rd.links() // every issue's, in one read
	}
	_, end := obs.Start(ctx, "issues build", obs.Int("issues", int64(len(rows))))
	defer end(nil)
	list := make([]Issue, 0, len(rows))
	for _, l := range rows {
		is := s.issue(l.ID, &l.Row, dir, rd)
		is.Version = l.Version
		is.Inherited = s.Schema.RolesFor(is.Labels) // a list's alone, as v1's
		list = append(list, is)
	}
	return list, nil
}

// keep keeps the issues conds match, each with what it inherits.
func (s *Service) keep(list []Issue, conds []Condition, me string, today time.Time) []Issue {
	out := list[:0]
	for _, is := range list {
		is.Inherited = s.Schema.RolesFor(is.Labels) // a list's alone, as v1's
		if Matches(is, conds, s.Schema, me, today) {
			out = append(out, is)
		}
	}
	return out
}

// prepare parses a filter, refuses what can't be answered, finds who @me
// is, and asks the view for each free text's hits (queries.md, Text).
func (s *Service) prepare(ctx context.Context, dir people.Directory, r ListReq, search bool) ([]Condition, string, error) {
	conds := ParseFilter(r.Filter)
	if err := CheckFilter(conds, r.Today); err != nil {
		return nil, "", &FilterError{err}
	}
	me := cmp.Or(r.Me, s.MeName)
	if RequiresMe(conds) && me == "" {
		mine := s.myNames(dir)
		if len(mine) > 0 {
			who := dir.Who(s.Me)
			me = cmp.Or(who.Login, who.Name)
		}
		for i := range conds {
			conds[i].Mine = mine
		}
	}
	if RequiresMe(conds) && me == "" {
		return nil, "", &FilterError{ErrNoMe}
	}
	in := TextsIn(conds)
	for i, c := range conds {
		switch {
		case c.Kind != QText || !search:
		case in != nil && len(in) == 0: // -in: of every text: nowhere
			conds[i].Hits = map[string]bool{}
		default:
			hits, err := Kind.Match(ctx, s.Board, kernel.Query{Text: c.Value, In: in})
			if err != nil {
				return nil, "", err
			}
			conds[i].Hits = idSet(hits)
		}
	}
	for i, c := range conds {
		if c.Kind == QFollows || (c.Kind == QInvolves && c.Value == "@me") {
			conds[i].MeID = string(s.Me)
		}
	}
	for i, c := range conds {
		if c.Kind != QInvolves && c.Kind != QFollows {
			continue
		}
		login := c.Value
		if c.Kind == QFollows || login == "@me" {
			login = me
		}
		var err error
		if conds[i].Mentions, err = s.mentioning(ctx, login); err != nil {
			return nil, "", err
		}
	}
	return conds, me, nil
}

// myNames are every name a label may name the person who writes by: each
// forge login, then their name. None when no one is chosen.
func (s *Service) myNames(dir people.Directory) []string {
	p, ok := dir.ByID[s.Me]
	if s.Me == "" || !ok {
		return nil
	}
	names := slices.Clone(dir.Logins(s.Me)) // with those of the persons they are one human with
	if len(names) == 0 {
		names = p.Logins()
	}
	if p.Name != "" && !slices.ContainsFunc(names, func(l string) bool { return strings.EqualFold(l, p.Name) }) {
		names = append(names, p.Name)
	}
	return names
}

// mentioning are the issues whose description or a comment mentions
// @login.
func (s *Service) mentioning(ctx context.Context, login string) (map[string]bool, error) {
	res := map[string]bool{}
	if login == "" {
		return res, nil
	}
	hits, err := Kind.Match(ctx, s.Board, kernel.Query{Text: login})
	if err != nil {
		return nil, err
	}
	for _, id := range hits {
		e, err := Kind.Get(ctx, s.Board, id)
		if err != nil {
			return nil, err
		}
		m := Mentions(e.State.Body, login)
		for _, c := range e.State.Comments {
			m = m || Mentions(c.Body, login)
		}
		if m {
			res[string(id)] = true
		}
	}
	return res, nil
}

func idSet(ids []kernel.ID) map[string]bool {
	m := make(map[string]bool, len(ids))
	for _, id := range ids {
		m[string(id)] = true
	}
	return m
}

// issue is a row as every surface lists it: its labels as git-board reads
// them, who opened it and who commented. A list adds what it inherits.
func (s *Service) issue(id kernel.ID, r *Row, dir people.Directory, rd reading) Issue {
	is := Issue{ID: string(id), Title: r.Title, Status: string(r.Status), Labels: s.Schema.Shown(r.Labels),
		UpdatedAt: time.Unix(r.Updated, 0), CreatedAt: time.Unix(r.Created, 0), AuthorID: string(r.Author),
		Comments: r.Comments}
	if is.Labels == nil {
		is.Labels = []string{}
	}
	if r.Status == Closed {
		is.ClosedAt = time.Unix(r.Closed, 0)
	}
	is.forged(rd.of(string(id), false))
	is.Shown = is.ShownTitle()
	is.numbered(rd.cnt)
	is.AuthorLogins = dir.Names(r.Author)
	if len(is.AuthorLogins) > 0 {
		is.Author = is.AuthorLogins[0]
	}
	if len(r.Commenters) > 0 {
		is.CommenterIDs = make([]string, 0, len(r.Commenters))
		is.CommenterLogins = make([]string, 0, len(r.Commenters))
	}
	for _, c := range r.Commenters {
		is.CommenterIDs = append(is.CommenterIDs, string(c))
		is.CommenterLogins = append(is.CommenterLogins, dir.Logins(c)...)
	}
	return is
}

// numberName is an issue named by a number: a forge's, #2518, or its
// project number, CO2-3075.
var numberName = regexp.MustCompile(`^(#[0-9]+|[A-Za-z][A-Za-z0-9]*-[0-9]+)$`)

// ErrNotFound is no such issue.
var ErrNotFound = kernel.ErrNotFound

// ErrDeleted is an issue a delete hid (ADR 0002): a not found.
var ErrDeleted = fmt.Errorf("%w: deleted", kernel.ErrNotFound)

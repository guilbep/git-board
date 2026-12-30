package issuesync

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	gosync "sync"
	"time"

	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/kernel"
	bsync "github.com/guilbep/git-board/sync"
)

// Options are git-board's settings for a run.
type Options struct {
	killed bool // a test's: a run that stops writes nothing more

	// Readers is how many issues a pull reads from a forge at once, ahead
	// of the pull, which takes them in order; 0 is 4 (DefaultReaders).
	Readers int
	// ForgeOnly is a board kept on the forges alone, in a copy pull fills
	// (ADR 0002, section 4): a marker from sync's accounts naming an id that
	// isn't here is pulled as new, as anyone's text is, since that id has
	// nowhere to arrive from.
	ForgeOnly bool
	// AdoptBefore is a Unix time, 0 for none: a forge issue or comment
	// created before it whose marker, from sync's accounts, names an id that
	// isn't here is pulled as new, as ForgeOnly does. It is the board's reset
	// mark: the reset guard refuses any board that holds the old ids, so
	// they never arrive.
	AdoptBefore int64
	// NewHere says that this board has met no forge yet. When a forge then
	// holds issues whose marker, from sync's accounts, names ids that are not
	// here, they are another board's: the run stops with an OtherBoard before
	// it writes, as it would make each a second time.
	NewHere bool
	// PublishPrivate lets what was pulled from a project that isn't public
	// go to one that is.
	PublishPrivate bool
	// Issue, when set, syncs that issue alone.
	Issue string
	// Check is a run on a copy of the board (a check): it records no run
	// in the copy, so its journal keeps the issues its pull found the
	// board holding as listed, for bsync.Adopt to hand to the board's.
	Check bool
	// Warn hears each refusal once, when it is recorded. Nil drops them.
	Warn func(string)
	// Local keeps a comment in git-board: one whose metadata it says true
	// for is never posted. Nil posts every comment.
	Local func(meta map[string]string) bool
	// Carry is what a comment's marker carries after its id: "k=v" pairs,
	// space-separated, no value holding a space or a ">". It is rebuilt
	// from the comment's metadata each run. Nil carries none.
	Carry func(meta map[string]string) string
	// Restore is the metadata a forge edit of a comment sync posted sets,
	// from its marker's pairs (marked), or with the marker deleted (not
	// marked); a key given "" is cleared. Nil or empty restores nothing.
	Restore func(carried string, marked bool, meta map[string]string) map[string]string
	// Quote is the line a comment is posted under, after its header: a
	// Markdown quote, one line starting "> ". It is the one posted from
	// then on, as the header is. Nil or "" posts none.
	Quote func(issueID string, c Comment) string
	// Published is the note sync posts after pushing a new body: before is
	// the forge's last body, after git-board's; id names the version (an
	// operation's id), posted once. id "" posts none. It goes with the body:
	// May is asked of the body alone, and one held holds the note.
	Published func(issueID, before, after string) (id, note string)
	// ReplyTo is the comment a comment replies to, "" for none: on a forge
	// with threads (forge.Replier), it is posted in its root's. Nil is none.
	ReplyTo func(meta map[string]string) string
	// Held keeps a label in git-board on the project named by key: never
	// sent there, and the project's own copy of it neither pulled nor
	// removed. Nil holds none.
	Held func(key, label string) bool
	// Assignees says whether the assignees live natively on the project
	// named by key: false plans no assignee write or read there — the
	// field's mapping gives them another home on that forge, and a field
	// is read from its home alone. Nil is true everywhere.
	Assignees func(key string) bool
	// Did hears each issue the run wrote for, as Report counts them, on the
	// project named by its key: "created" and "updated" with the number of
	// operations pulled, "linked" for a forge issue found by its marker or
	// its origin, "joined" for a mirror the fork posted, "posted" and
	// "pushed". name is the issue's forge number and title, "#12 Export
	// CSV", as the run holds them. Nil hears nothing.
	Did func(forge, what, issue, name string, ops int)
	// CameIn hears how many changes the pull brought into an issue from the
	// project named by its key, once they are written: its title, its
	// description, its status, its labels and its assignees count one each,
	// and so does each comment, new or edited. Not an issue pulled as new. Nil
	// hears nothing.
	CameIn func(key, issue string, n int)
	// Pulled hears each project whose issues a whole run pulled to the end,
	// as it did, whatever comes after: another project's pull, or the fork's
	// mirrors, which CameIn still tells. Nil hears nothing.
	Pulled func(key string)
	// Only are the parts the run writes (Part): nil is every part. A part
	// left out is left for the next run: its issues are not written, not
	// journaled as read, and the run records no run, so the next one lists
	// them again.
	Only []Part
	// Ways is each forge's own way, by its key ([forges.<name>] way, ADR
	// 0008): a pull-only forge is written to never, and a push-only one, a
	// backup, is read from only to put the board's values back there. A
	// forge it names not is both.
	Ways map[string]bsync.Way
	// Mirrors are forge issues the fork made one issue, from its own data,
	// each group's places as "<key>#<number>", keys in any case (sync.md's
	// "Switching from the fork"). Nil leaves the fork's texts to say.
	Mirrors [][]string
	// Create, when set, is asked before the push creates issues on a
	// project: its key, how many it would create, and whether the run
	// started with no sync entity for it (first). False creates none of
	// them there, and the rest of the push goes on. Nil creates them.
	Create func(key string, n int, first bool) bool
	// May is asked before each write a push would make on a forge, once
	// nothing else keeps it back. False holds it: it is not sent, and not
	// recorded, as refused or as sent, so the next run finds it again. It is
	// asked more than once for a write, so it answers the same each time and
	// counts nothing: Report.Waiting counts those held. Nil holds none.
	May func(Write) bool
	// Wrote hears each write that landed. Nil hears nothing.
	Wrote func(Write)
	// Progress hears each forge issue the pull reaches, and each issue the
	// push walks: done of total, the total known before the first, and the
	// issue's name ("#43 Export CSV"). Nil hears nothing.
	Progress func(key, way string, done, total int, name string)
	// Kept hears, after the push to a project, how many issues kept
	// something off it, as sync.md's "Nothing private published" says: an
	// issue, a field, a comment that came from a project that isn't public,
	// held back from one read beyond its members. publish-private lifts it.
	// Nil hears nothing.
	Kept func(key string, issues int)
	// KeptOff hears which issues those are, after each push that went over all
	// of them: none too, as what was kept off can go now.
	KeptOff func(key string, issues []string)
	// Left hears each project left out of the run, by its key, with why:
	// its visibility, its posting account or its issues couldn't be read.
	// The run goes on with the others. Nil returns them all, joined, as
	// the run's error, after the others are synced.
	Left func(key string, why error)
}

// Part is one part of what a run writes, which a person can leave for the
// next run (docs/guide/cli.md, sync).
type Part string

// The parts: the forge issues that changed, pulled into their issues; the
// forge issues new to the board, pulled as issues; the issues created on
// a forge; the changes sent to the forge issues linked.
const (
	PullChanges Part = "pull-changes"
	PullNew     Part = "pull-new"
	Create      Part = "create"
	Send        Part = "send"
)

// Parts are the parts, in a run's order.
var Parts = []Part{PullChanges, PullNew, Create, Send}

// PartOf is the part a Did's what counts in, "" for none.
func PartOf(what string) Part {
	return map[string]Part{"updated": PullChanges, "created": PullNew, "posted": Create, "pushed": Send}[what]
}

// runs says the run writes part.
func (o Options) runs(part Part) bool { return o.Only == nil || slices.Contains(o.Only, part) }

// every says the run writes every part.
func (o Options) every() bool {
	return !slices.ContainsFunc(Parts, func(p Part) bool { return !o.runs(p) })
}

// Report counts what a run did. Created, Updated and Unchanged count the
// forge issues the pull read: made into issues, written to, or left as they
// were. Posted counts the issues created on forges, and Pushed the linked
// forge issues the push wrote to.
// Restored counts the issues of a backup (a forge whose way is push)
// that the run put back to the board's values: changed there, never taken.
// Waiting counts the writes Options.May held for a later run.
type Report struct{ Created, Updated, Unchanged, Posted, Pushed, Restored, Waiting int }

// Sync pulls from every forge, then pushes to every forge, as sync.md's "A
// run" says. A failed write stops it with the error; what was written stays
// written, and recorded.
func Sync(ctx context.Context, s *kernel.Board, opt Options, forges ...forge.Forge) (Report, error) {
	return start(ctx, s, opt, forges, true, true)
}

// Pull is a run's pull alone.
func Pull(ctx context.Context, s *kernel.Board, opt Options, forges ...forge.Forge) (Report, error) {
	return start(ctx, s, opt, forges, true, false)
}

// Push is a run's push alone. It reads each forge issue it writes to, and
// takes nothing from it.
func Push(ctx context.Context, s *kernel.Board, opt Options, forges ...forge.Forge) (Report, error) {
	return start(ctx, s, opt, forges, false, true)
}

// run is one sync run's working state.
type run struct {
	ctx        context.Context
	s          *kernel.Board
	opt        Options
	now        int64
	au         *authors
	projects   []*project
	states     map[string]*state // by forge key, the run's projects' and others read for a header or a reference
	issues     map[string]*Issue
	pull, push bool
	receives   bool           // a pull alone
	j          *bsync.Journal // what a cut run read, and what this one does
	report     Report
	mirrors    map[string][]string        // a place, in lower case -> the others of its group
	pulled     map[kernel.Origin][]string // the issues by the forge issue they were pulled from (match)
	later      []listed                   // the fork's mirrors, pulled once every original is
	forkIDs    map[string]string          // the fork's marker id -> the issue it went to
}

// listed is a forge issue a project listed.
type listed struct {
	p  *project
	fi forge.Issue
}

// project is one forge project in a run.
type project struct {
	f   forge.Forge
	key string
	way bsync.Way // the forge's own way (Options.Ways)
	// pull and push are this run's, for this forge: the run's way and the
	// forge's, both. Every step reads these, never the run's alone.
	pull, push bool
	putBack    map[string]bool // issue id -> a backup's own edit the push puts back
	// issue id -> Options.May held a write over an edit the forge made: only
	// the listing shows that edit, so the next run lists it again
	relist map[string]bool
	// issue id -> the pull found an edit of the forge's older than
	// git-board's: it takes nothing, and the push is to write over it. By
	// field, those the push did not write over yet
	older map[string]map[string]bool
	// issue id -> its version here as this run last compared it with the
	// forge, and as it was when the listing read it again (unsent)
	compared, again map[string]string
	vis             forge.Visibility
	me              forge.Account
	st              *state
	first           bool                     // no sync entity when the run started
	list            []forge.Issue            // the pull's listing, read before any write
	listed          map[string]forge.Issue   // forge id -> as read this run
	tokens          map[string]forge.Forge   // account id -> its view, nil when it has no token
	acc             map[string]forge.Account // person id -> their account on this server
	kept            map[string]bool          // issue id -> something of it held back (blocked)
	waits           map[string]bool          // forge id -> skipped: its marker names an id not here
}

func start(ctx context.Context, s *kernel.Board, opt Options, forges []forge.Forge, pull, push bool) (_ Report, err error) {
	now := time.Now().Unix()
	j, err := bsync.Lock(s.Store(), now)
	if err != nil {
		return Report{}, err
	}
	defer j.Unlock()
	wayOf := func(f forge.Forge) bsync.Way { return cmp.Or(opt.Ways[f.Key()], bsync.Both) }
	if opt.Issue == "" { // every forge whose sync is on takes part
		var keys []string
		for _, f := range forges {
			if wayOf(f).Pulls() { // a push-only forge's pull reads the journal never: its lines go
				keys = append(keys, f.Key())
			}
		}
		j.Keep(keys)
	}
	var unread error // the projects left out of the run, when no one hears them (Left)
	defer func() { err = errors.Join(unread, err) }()
	leave := func(key string, why error) error {
		if ctx.Err() != nil {
			return ctx.Err() // stopped, not unreadable
		}
		if opt.Left != nil {
			opt.Left(key, why)
		} else {
			unread = errors.Join(unread, fmt.Errorf("syncer: %s: %w", key, why))
		}
		return nil
	}
	r := &run{ctx: ctx, s: s, opt: opt, now: now, j: j, states: map[string]*state{}, pull: pull, push: push, receives: pull && !push,
		mirrors: map[string][]string{}, forkIDs: map[string]string{}}
	for _, g := range opt.Mirrors {
		for _, place := range g {
			for _, other := range g {
				if other != place {
					r.mirrors[strings.ToLower(place)] = append(r.mirrors[strings.ToLower(place)], other)
				}
			}
		}
	}
	// ponytail: the directory loads every person once per run; the index's ForAccount when people get many
	if r.au, err = loadAuthors(s); err != nil {
		return r.report, err
	}
	for _, f := range forges {
		// a project that can't be read is left out before anything is
		// written: as not public, it would take what is private, and a
		// listing missed would make its issues look new
		vis, verr := f.Visibility(ctx)
		if verr != nil {
			if err := leave(f.Key(), fmt.Errorf("visibility: %w", verr)); err != nil {
				return r.report, err
			}
			continue
		}
		way := wayOf(f)
		p := &project{f: f, key: f.Key(), way: way, pull: pull && way.Pulls(), push: push && way.Pushes(), putBack: map[string]bool{}, relist: map[string]bool{}, older: map[string]map[string]bool{}, compared: map[string]string{}, again: map[string]string{}, vis: vis, listed: map[string]forge.Issue{}, tokens: map[string]forge.Forge{}, acc: map[string]forge.Account{}}
		var merr error
		if p.me, merr = f.Me(ctx); merr != nil {
			if err := leave(p.key, fmt.Errorf("posting account: %w", merr)); err != nil {
				return r.report, err
			}
			continue
		}
		if p.st, err = loadState(s, p.key); err != nil {
			return r.report, err
		}
		p.st.began, p.st.told = now, func(v string) { j.Wrote(p.key, v) }
		j.At(p.key, string(p.st.version))
		p.first = !p.st.exists
		{
			var lerr error
			if p.list, lerr = r.listing(p); lerr != nil {
				if err := leave(p.key, fmt.Errorf("its issues: %w", lerr)); err != nil {
					return r.report, err
				}
				continue
			}
		}
		r.states[p.key] = p.st
		r.projects = append(r.projects, p)
	}
	if err := r.loadIssues(); err != nil {
		return r.report, err
	}
	if opt.NewHere && !opt.ForgeOnly && opt.AdoptBefore == 0 {
		for _, p := range r.projects {
			if n := r.anothers(p); n > 0 {
				return r.report, OtherBoard{Key: p.key, Issues: n}
			}
		}
	}
	if pull {
		for _, p := range r.projects {
			if !p.pull {
				continue // push-only: writes go there, and nothing is read from it as truth
			}
			if err := r.pullFrom(p); err != nil {
				return r.report, err
			}
			if opt.Issue == "" && opt.Pulled != nil {
				opt.Pulled(p.key)
			}
		}
		for _, x := range r.later {
			if err := r.pullReached(x.p, x.fi, true); err != nil {
				return r.report, err
			}
		}
		for _, p := range r.projects {
			if p.pull && opt.Issue == "" && !opt.Check { // a check's copy is dropped: the real run asks
				r.pictures(p)
			}
		}
	}
	if push {
		for _, p := range r.projects {
			if !p.pull {
				// a push alone links by marker first, and so does a forge
				// the run never pulls: its listing is read to be written to
				if err := r.relink(p); err != nil {
					return r.report, err
				}
			}
			if !p.push {
				continue // pull-only: the run reads it, and writes nothing there
			}
			if err := r.pushTo(p); err != nil {
				return r.report, err
			}
			if len(p.kept) > 0 && opt.Kept != nil {
				opt.Kept(p.key, len(p.kept))
			}
			if opt.KeptOff != nil && opt.Issue == "" && opt.every() {
				opt.KeptOff(p.key, slices.Sorted(maps.Keys(p.kept)))
			}
		}
	}
	if r.receives && opt.runs(PullChanges) && opt.runs(PullNew) && !opt.Check {
		for _, p := range r.projects {
			// not a first pull, as below, nor one that left something for the next
			if p.pull && p.st.exists && !p.first && !p.st.moved && len(p.waits) == 0 && len(p.relist) == 0 {
				j.Pulled(p.key, now)
			}
		}
	}
	if !pull || !push || opt.Issue != "" || !opt.every() {
		return r.report, nil // a part left out: the next run lists its issues again
	}
	for _, p := range r.projects {
		if err := r.recordUnsent(p); err != nil {
			return r.report, err
		}
	}
	var recorded []string
	defer func() { j.Drop(recorded) }() // listed from this run's start next time: what the journal says of them is older
	for _, p := range r.projects {
		if len(p.relist) > 0 {
			// neither recorded nor quiet: the next run lists from the same time
			// again. Without that, a value held then undone here would leave
			// the forge's edit there, never seen
			continue
		}
		if p.st.moved {
			continue // another clone's records came in: the next run lists from its mark, or before
		}
		// where clones synced apart, a run is recorded even when quiet: it saw
		// what each did not, and no clone lists from before it again
		if !p.st.wrote && !p.st.forked {
			// a quiet run doesn't grow the entity: the journal says when it
			// was, and the next lists from then. Not a first pull, which may
			// have held back what it read: the next reads it all again.
			if p.st.exists && p.pull {
				j.Quiet(p.key, r.now)
			}
			continue
		}
		if r.opt.Check {
			continue // a copy's run: its journal is what the check hands on
		}
		who, err := r.au.person(ctx, p.f.Server(), p.me)
		if err != nil {
			return r.report, err
		}
		if err := p.st.write(ctx, s, p.key, []kernel.Op{runOp(who.ID, time.Now().Unix(), r.now)}); err != nil {
			return r.report, err
		}
		recorded = append(recorded, p.key)
	}
	return r.report, nil
}

// OtherBoard is a forge that holds the issues of another git-board board, met
// by one that knows none of them. Nothing was written.
type OtherBoard struct {
	Key    string
	Issues int
}

func (e OtherBoard) Error() string {
	what := "issues of a board that is"
	if e.Issues == 1 {
		what = "issue of a board that is"
	}
	return fmt.Sprintf("%s holds %d %s not in this clone: a sync would make them twice, so nothing was written", e.Key, e.Issues, what)
}

// anothers counts the listed issues whose marker names an id that is not here.
func (r *run) anothers(p *project) (n int) {
	for _, fi := range p.list {
		if w := bsync.Unwrap(fi.Body); w.Kind == "issue" && r.isSync(p, fi.Author) && r.issues[w.ID] == nil {
			n++
		}
	}
	return n
}

// loadIssues reads every issue.
// ponytail: every run loads every issue; the index when repositories get big.
func (r *run) loadIssues() error {
	heads, err := r.s.Store().Heads(r.ctx, issues.Kind.Name())
	if err != nil {
		return err
	}
	list := make([]kernel.Head, len(heads))
	for i, h := range heads {
		list[i] = kernel.Head{ID: kernel.ID(h.ID), Version: kernel.Version(h.Version)}
	}
	r.issues = make(map[string]*Issue, len(list))
	broken := map[string]error{}
	var mu gosync.Mutex
	err = issues.Kind.LogsOf(r.ctx, r.s, list, func(id kernel.ID, v kernel.Version, log []kernel.Entry, err error) {
		var is *Issue
		if err == nil {
			is, err = issueFold(string(id), log)
		}
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			broken[string(id)] = err
			return
		}
		is.Version = string(v)
		r.issues[string(id)] = is
	})
	if err != nil {
		return err
	}
	for _, id := range slices.Sorted(maps.Keys(broken)) {
		return fmt.Errorf("syncer: issue %s: %w", id, broken[id])
	}
	return nil
}

// oldestFirst is the issues' ids, by creation time, then id.
func (r *run) oldestFirst() []string {
	ids := slices.Collect(maps.Keys(r.issues))
	slices.SortFunc(ids, func(a, b string) int {
		return cmp.Or(cmp.Compare(r.issues[a].Created, r.issues[b].Created), strings.Compare(a, b))
	})
	return ids
}

func (r *run) did(key, what, id string, ops int) {
	if r.opt.Did == nil {
		return
	}
	name := ""
	if is := r.issues[id]; is != nil {
		name = is.Title
	}
	if n := r.stateOf(key).link[id].Number; n != "" {
		name = "#" + n + " " + name
	}
	r.opt.Did(key, what, id, name, ops)
}

func (r *run) warn(msg string) {
	if r.opt.Warn != nil {
		r.opt.Warn(msg)
	}
}

// stateOf is a project's sync state, read once.
func (r *run) stateOf(key string) *state {
	if st, ok := r.states[key]; ok {
		return st
	}
	st, err := loadState(r.s, key)
	if err != nil {
		st = emptyState() // ponytail: an unreadable project translates nothing
	}
	r.states[key] = st
	return st
}

// isPublic says whether a project of this run is public. Others aren't,
// nor is an internal one: everyone may not read what came from it.
func (r *run) isPublic(key string) bool {
	for _, p := range r.projects {
		if p.key == key {
			return p.vis == forge.Public
		}
	}
	return false
}

// blocked says whether an operation of issue id from origin may not go to
// p: p is read beyond its members, as a public or an internal project is,
// and origin names a project that isn't public. It counts the issue as
// kept off p (Options.Kept).
func (r *run) blocked(p *project, id string, origins ...*kernel.Origin) bool {
	if !Blocked(p.vis, r.opt.PublishPrivate, r.isPublic, origins...) {
		return false
	}
	if p.kept == nil {
		p.kept = map[string]bool{}
	}
	p.kept[id] = true
	return true
}

// Blocked says whether an operation from origins may not go to a
// destination of visibility dest: one read beyond its members (public or
// internal) takes nothing whose origin names a project isPublic says
// isn't, unless publishPrivate. A forge run asks it of each project, a
// push of the board of the git remote's forge (app/remote.go).
func Blocked(dest forge.Visibility, publishPrivate bool, isPublic func(key string) bool, origins ...*kernel.Origin) bool {
	if dest == forge.Private || publishPrivate {
		return false
	}
	for _, o := range origins {
		if o != nil && !isPublic(o.Forge) {
			return true
		}
	}
	return false
}

// token is p through the account's own token, or nil.
func (r *run) token(p *project, a forge.Account) forge.Forge {
	if f, ok := p.tokens[a.ID]; ok {
		return f
	}
	f, err := p.f.As(r.ctx, a)
	if err != nil {
		f = nil // ponytail: any failure to get a token counts as none
	}
	p.tokens[a.ID] = f
	return f
}

// isSync says whether an account is one of sync's on p: the posting
// account, or one with a token.
func (r *run) isSync(p *project, a forge.Account) bool {
	return a.ID == p.me.ID || r.token(p, a) != nil
}

// account is a person's account on p's server.
func (r *run) account(p *project, person string) (forge.Account, bool) {
	if a, ok := p.acc[person]; ok {
		return a, a.ID != ""
	}
	var a forge.Account
	if pe := r.au.byID(person); pe != nil {
		for _, x := range pe.Accounts {
			if x.Server == p.f.Server() {
				a = forge.Account{ID: x.ID, Login: x.Login}
				break
			}
		}
	}
	p.acc[person] = a
	return a, a.ID != ""
}

// writer is who writes a change by person on p: the person, with their own
// token, or the posting account. direct is the former.
func (r *run) writer(p *project, person string) (f forge.Forge, direct bool) {
	if a, ok := r.account(p, person); ok {
		if f := r.token(p, a); f != nil {
			return f, true
		}
	}
	return p.f, false
}

// form puts a text written on project from in p's form. A text written in
// git-board (from "") and one going back to its own project stay as they
// are.
func (r *run) form(p *project, text, from string, title bool) string {
	if from == "" || from == p.key {
		return text
	}
	q := r.stateOf(from)
	return bsync.Translate(text, title, func(n string) string {
		id, ok := q.numbers[n]
		if ok {
			if l, ok := p.st.link[id]; ok {
				return "#" + l.Number
			}
			if !title {
				return "[" + from + "#" + n + "](" + q.link[id].URL + ")"
			}
		}
		return "`#" + n + "`"
	})
}

// header names a text's author, its day, and where it was written: in
// git-board, or on the forge of origin, linking the original issue.
func (r *run) header(author string, written int64, origin *kernel.Origin, issueID string) string {
	name := author
	if pe := r.au.byID(author); pe != nil {
		name = pe.Name
	}
	where := "in git-board"
	if origin != nil {
		where = "on " + origin.Forge
		if l, ok := r.stateOf(origin.Forge).link[issueID]; ok {
			where = "on [" + origin.Forge + "#" + l.Number + "](" + l.URL + ")"
		}
	}
	return bsync.HeaderLine(name, written, where)
}

func origin(c Change) string {
	if c.Origin == nil {
		return ""
	}
	return c.Origin.Forge
}

// listing is p's issues a run reads: those updated since its last run, or
// those of the issue synced alone. A pull alone lists from the last one that
// took everything.
func (r *run) listing(p *project) ([]forge.Issue, error) {
	if r.opt.Issue != "" {
		return r.alone(p)
	}
	since := r.since(p)
	if r.receives {
		since = max(since, r.j.PulledSince(p.key))
	}
	list, err := p.f.Issues(r.ctx, since)
	if err != nil {
		return nil, err
	}
	return r.withUnsent(p, list)
}

// unsent is the seen field of an issue with a value that p's forge did not
// take (refused, private, or a forge that is only read) over an edit made
// there. No later listing shows that edit, and it is due again when the
// value here goes back. Its value is the issue's version here when the two
// were compared, "" once nothing waits.
const unsent = "unsent"

// withUnsent adds to a listing the issues with a value unsent that moved
// here since. One that did not move is not read: it can wait for ever.
func (r *run) withUnsent(p *project, list []forge.Issue) ([]forge.Issue, error) {
	var ids []string
	for id, seen := range p.st.seen {
		if _, linked := p.st.link[id]; linked && seen[unsent] != "" {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return list, nil
	}
	heads, err := r.s.Store().Heads(r.ctx, issues.Kind.Name())
	if err != nil {
		return nil, err
	}
	at := make(map[string]string, len(heads))
	for _, h := range heads {
		at[h.ID] = h.Version
	}
	inList := make(map[string]bool, len(list))
	for _, fi := range list {
		inList[fi.ID] = true
	}
	slices.Sort(ids)
	for _, id := range ids {
		if at[id] == "" || at[id] == p.st.seen[id][unsent] {
			continue
		}
		p.again[id] = at[id]
		l := p.st.link[id]
		if inList[l.ForgeID] {
			continue
		}
		fi, err := p.f.Issue(r.ctx, forge.Ref{ID: l.ForgeID, Number: l.Number})
		if errors.Is(err, forge.ErrNotFound) || errors.Is(err, forge.ErrConfidential) {
			continue
		}
		if err != nil {
			return nil, err
		}
		list = append(list, fi)
	}
	return list, nil
}

// recordUnsent records, at the end of a whole run, which issues have a
// value unsent. Not one whose write Options.May held: the next run lists it
// again (project.relist).
func (r *run) recordUnsent(p *project) error {
	now := maps.Clone(p.again) // read again and not compared: deleted, or gone
	for id, version := range p.compared {
		now[id] = version
		if len(p.older[id]) == 0 {
			now[id] = ""
		}
	}
	var ops []kernel.Op
	for _, id := range slices.Sorted(maps.Keys(now)) {
		if is := r.issues[id]; is != nil && !p.relist[id] && p.st.seen[id][unsent] != now[id] {
			ops = append(ops, seenOp(is.Author, time.Now().Unix(), id, unsent, now[id]))
		}
	}
	return p.st.write(r.ctx, r.s, p.key, ops)
}

// since is when p's last run was: the last recorded in its sync entity that
// counts for all of it (bsync.Since), or a later one that left it quiet
// (Journal.Quiet).
func (r *run) since(p *project) int64 { return max(p.st.since, r.j.QuietSince(p.key)) }

// pullFrom reads p's issues and pulls each, as sync.md's pull says. Each
// is completed first, the one place a listed issue is: what follows, and
// the push's plan, read its comments. One a cut run read, unchanged
// since, is skipped (goesOn).
//
// The records of 100 issues are written at once: written with each issue, the
// whole sync entity was read again each time, and 500 issues took 29 s. A run
// that stops writes those it holds, for the next to go on from there. After one
// that was killed, the next finds what it wrote by its origin.
func (r *run) pullFrom(p *project) (err error) {
	if r.opt.Issue == "" {
		r.j.Listed(p.key, len(p.list))
	}
	// the reads ahead: an issue goes on or is read (goesOn's answer for
	// one doesn't move while the others are pulled), Options.Readers at a time
	// ahead of the pull, which takes them in order
	skip := make([]bool, len(p.list))
	for i, fi := range p.list {
		skip[i] = r.goesOn(p, fi)
	}
	read := r.readAhead(p, skip)
	defer read.stop()
	p.st.hold = true
	defer func() {
		p.st.hold = false
		if err != nil && !r.opt.killed {
			err = errors.Join(err, p.st.flush(context.WithoutCancel(r.ctx), r.s, p.key))
		}
	}()
	for i, fi := range p.list {
		if err := r.ctx.Err(); err != nil {
			return err
		}
		if skip[i] {
			// counted done by the next issue read, so the rate is the reads';
			// out of p.listed too: a push that writes to it reads it
			if w := bsync.Unwrap(fi.Body); w.ForkID != "" && r.isSync(p, fi.Author) {
				r.forkIDs[w.ForkID] = p.st.links[fi.ID] // the issue its mirrors join, as pullOne would say
			}
			r.report.Unchanged++
			continue
		}
		r.progress(p.key, "pull", i+1, len(p.list), fi.Number, fi.Title)
		whole, err := read.take(i)
		if errors.Is(err, forge.ErrNotFound) || errors.Is(err, forge.ErrConfidential) {
			r.report.Unchanged++
			continue // gone or made confidential since the listing: as if not listed
		}
		if err != nil {
			return fmt.Errorf("syncer: forge issue #%s: %w", fi.Number, err)
		}
		fi = whole
		if fi.Status != "open" && fi.Status != "closed" {
			return fmt.Errorf("syncer: forge issue %s: bad status %q", fi.ID, fi.Status)
		}
		p.listed[fi.ID] = fi
		if err := r.pullReached(p, fi, r.opt.Issue != ""); err != nil {
			return err
		}
	}
	if err := p.st.flush(r.ctx, r.s, p.key); err != nil {
		return err
	}
	if r.opt.Issue == "" {
		r.j.Finished(p.key) // walked to its end: not cut, though some issues weren't reached
		switch n := len(p.waits); {
		case n == 1:
			r.warn(p.key + " has 1 issue that carries git-board's marker for an issue this board does not have")
		case n > 1:
			r.warn(fmt.Sprintf("%s has %d issues that carry git-board's marker for an issue this board does not have", p.key, n))
		}
	}
	return nil
}

// goesOn says a listed forge issue was read by a run that didn't record
// its run, and is as that run read it: linked, its issue here, and not
// updated since a margin before that run started. A run of one issue
// reads all it lists.
func (r *run) goesOn(p *project, fi forge.Issue) bool {
	read, ok := r.j.Since(p.key, fi.ID)
	if !ok || r.opt.Issue != "" {
		return false
	}
	id, linked := p.st.links[fi.ID]
	_, here := r.issues[id]
	return linked && here && fi.Updated < read-bsync.GoOnMargin
}

// DefaultReaders is how many issues a pull reads at once when Options
// say none: a forge answers each in a round trip, and a board of a
// thousand issues waited a thousand in a row.
// ponytail: 4, reads alone (writes stay one at a time, paced); fewer if a
// forge's secondary limits answer 403s to it.
const DefaultReaders = 4

// readAhead reads the issues of p.list not skipped, Options.Readers at a time:
// a read waits for its slot, which the pull frees as it takes an answer,
// so no more than Readers answers wait.
type readAhead struct {
	got    []chan completed
	slots  chan struct{}
	cancel context.CancelFunc
	// one reader is none ahead: the pull reads each issue as it takes it,
	// and nothing past one that fails
	direct func(i int) (forge.Issue, error)
}

type completed struct {
	is  forge.Issue
	err error
}

func (r *run) readAhead(p *project, skip []bool) *readAhead {
	n := r.opt.Readers
	if n <= 0 {
		n = DefaultReaders
	}
	if n == 1 {
		return &readAhead{cancel: func() {}, direct: func(i int) (forge.Issue, error) { return p.f.Complete(r.ctx, p.list[i]) }}
	}
	ctx, cancel := context.WithCancel(r.ctx)
	ra := &readAhead{got: make([]chan completed, len(p.list)), slots: make(chan struct{}, n), cancel: cancel}
	for i := range p.list {
		if !skip[i] {
			ra.got[i] = make(chan completed, 1)
		}
	}
	go func() {
		for i, fi := range p.list {
			if skip[i] {
				continue
			}
			select {
			case ra.slots <- struct{}{}:
			case <-ctx.Done():
				return
			}
			go func() {
				whole, err := p.f.Complete(ctx, fi)
				ra.got[i] <- completed{whole, err}
			}()
		}
	}()
	return ra
}

// take is issue i as read, and frees its slot.
func (ra *readAhead) take(i int) (forge.Issue, error) {
	if ra.direct != nil {
		return ra.direct(i)
	}
	c := <-ra.got[i]
	<-ra.slots
	return c.is, c.err
}

// stop drops the reads not taken: the pull ended, or failed.
func (ra *readAhead) stop() { ra.cancel() }

// pullReached pulls a listed forge issue (pullOne) and journals it once
// pulled, for a run that goes on after this one is cut; same, when the
// pull wrote nothing, neither to the issue nor to the sync entity: the
// board held it as listed (bsync.Adopt hands those of a check on). One whose
// edit the push is to write over isn't journaled: until it has, a run that
// skips it would miss the edit if git-board's own value goes back.
func (r *run) pullReached(p *project, fi forge.Issue, final bool) error {
	writes := p.st.writes
	reached, wrote, err := r.pullOne(p, fi, final)
	if err != nil {
		return err
	}
	if reached && r.opt.Issue == "" && len(p.older[p.st.links[fi.ID]]) == 0 {
		same := !wrote && p.st.writes == writes
		note := func() { r.j.Reached(p.key, fi.ID, r.now, same) }
		if len(p.st.held) > 0 { // not before the records are
			p.st.after = append(p.st.after, note)
		} else {
			note()
		}
	}
	return nil
}

// pullOne pulls a listed forge issue. A mirror the fork posted waits for
// every original to be pulled, unless final. reached says it is pulled: not
// waiting, nor skipped; wrote, that the issue was written.
func (r *run) pullOne(p *project, fi forge.Issue, final bool) (reached, wrote bool, _ error) {
	id, err := r.match(p, fi, final)
	if err != nil {
		return false, false, err
	}
	if r.opt.Issue != "" && id != r.opt.Issue {
		r.report.Unchanged++
		return false, false, nil
	}
	switch id {
	case "":
		r.report.Unchanged++
		return false, false, nil
	case "later":
		r.later = append(r.later, listed{p, fi})
		return false, false, nil
	case "new":
		if !r.opt.runs(PullNew) {
			return false, false, nil // left for the next run
		}
		id, err := r.pullNew(p, fi)
		if err != nil {
			return false, false, err
		}
		if w := bsync.Unwrap(fi.Body); w.ForkID != "" && r.isSync(p, fi.Author) {
			r.forkIDs[w.ForkID] = id
		}
		r.report.Created++
		return true, true, nil
	}
	if r.issues[id].Deleted {
		// deleted here: its forge issue stays linked to it, so that no pull
		// brings it back, and nothing goes either way (docs/adr/0019)
		r.report.Unchanged++
		return true, false, nil
	}
	if !r.opt.runs(PullChanges) {
		return false, false, nil // left for the next run
	}
	wrote, _, pulled, err := r.reconcile(p, id, fi, true, false)
	if err != nil {
		return false, false, err
	}
	if wrote {
		r.report.Updated++
		r.did(p.key, "updated", id, pulled)
	} else {
		r.report.Unchanged++
	}
	return true, wrote, nil
}

// progress tells Progress where a way is, the issue named by its number
// on the forge, when it has one, and its title.
func (r *run) progress(key, way string, done, total int, number, title string) {
	if r.opt.Progress == nil {
		return
	}
	name := title
	if number != "" {
		name = "#" + number + " " + title
	}
	r.opt.Progress(key, way, done, total, name)
}

// alone lists what concerns the issue synced alone on p: its forge issue
// where it is linked, else the issues listed since the last run that carry
// its marker or are its origin.
func (r *run) alone(p *project) ([]forge.Issue, error) {
	id := r.opt.Issue
	if l, ok := p.st.link[id]; ok {
		fi, err := p.f.Issue(r.ctx, forge.Ref{ID: l.ForgeID, Number: l.Number})
		if errors.Is(err, forge.ErrNotFound) || errors.Is(err, forge.ErrConfidential) {
			return nil, nil
		}
		return []forge.Issue{fi}, err
	}
	list, err := p.f.Issues(r.ctx, r.since(p))
	if err != nil {
		return nil, err
	}
	// read here: the run loads its issues once every project is listed
	is, err := LoadIssue(r.s, id)
	if err != nil && !errors.Is(err, kernel.ErrNotFound) {
		return nil, err
	}
	return slices.DeleteFunc(list, func(fi forge.Issue) bool {
		w := bsync.Unwrap(fi.Body)
		mine := w.Kind == "issue" && w.ID == id && r.isSync(p, fi.Author)
		from := is != nil && is.Origin != nil && *is.Origin == kernel.Origin{Forge: p.key, Event: "issue:" + fi.ID}
		return !mine && !from
	}), nil
}

// match finds the issue a listed forge issue is: its link, else the issue
// its marker names (a push that stopped before its link), else the issue
// pulled from it (a pull that stopped before its link), else the issue a
// mirror the fork posted mirrors. It links the last three. It returns "new"
// for none, "" for one to skip, and "later" for a mirror that waits.
func (r *run) match(p *project, fi forge.Issue, final bool) (string, error) {
	if id, ok := p.st.links[fi.ID]; ok {
		if _, here := r.issues[id]; !here {
			return "", nil // the issue may arrive with a fetch, or isn't one
		}
		return id, nil
	}
	if id, ok, err := r.byMarker(p, fi); ok || err != nil {
		return id, err
	}
	from := kernel.Origin{Forge: p.key, Event: "issue:" + fi.ID}
	if r.pulled == nil { // those that this run pulls are linked as they come
		r.pulled = map[kernel.Origin][]string{}
		for _, id := range slices.Sorted(maps.Keys(r.issues)) {
			if o := r.issues[id].Origin; o != nil {
				r.pulled[*o] = append(r.pulled[*o], id)
			}
		}
	}
	for _, id := range r.pulled[from] {
		if is := r.issues[id]; !p.st.anyLink[id] {
			r.did(p.key, "linked", id, 0)
			return id, p.st.write(r.ctx, r.s, p.key, []kernel.Op{linkOp(is.Author, r.now, id, fi.ID, fi.Number, fi.URL)})
		}
	}
	return r.mirror(p, fi, final)
}

// byMarker links an unlinked forge issue whose marker, from sync's
// accounts, names an issue: a push stopped before its link. Last seen is
// what the push sent. ok says it has such a marker; id is "" when its
// issue isn't here, or is linked already.
func (r *run) byMarker(p *project, fi forge.Issue) (id string, ok bool, err error) {
	w := bsync.Unwrap(fi.Body)
	if w.Kind != "issue" || !r.isSync(p, fi.Author) {
		return "", false, nil
	}
	is, here := r.issues[w.ID]
	if !here && (r.opt.ForgeOnly || fi.Created < r.opt.AdoptBefore) {
		return "", false, nil // its id never arrives: pulled as new (ADR 0002)
	}
	if !here {
		if p.waits == nil {
			p.waits = map[string]bool{}
		}
		p.waits[fi.ID] = true
		return "", true, nil
	}
	if p.st.anyLink[w.ID] {
		if l, ok := p.st.link[w.ID]; ok && p.pull {
			r.warn(fmt.Sprintf("%s has issue #%s twice, as #%s: two clones made it before they exchanged the board. The sync leaves #%s as it is", p.key, l.Number, fi.Number, fi.Number))
		}
		return "", true, nil
	}
	title, body, err := r.sentBefore(p, is, fi)
	if err != nil {
		return "", true, err
	}
	ops := append([]kernel.Op{linkOp(is.Author, r.now, is.ID, fi.ID, fi.Number, fi.URL)}, createdSeen(is.Author, r.now, is.ID, title, body)...)
	r.did(p.key, "linked", is.ID, 0)
	return is.ID, true, p.st.write(r.ctx, r.s, p.key, ops)
}

// sentBefore is the title and body the create of fi sent, for a push
// stopped before its link, or another clone's. The issue may have changed
// here since, so each is the forge's when some state of the issue sends it:
// the forge still shows what the create sent. Else what was sent can't be
// told, as when the forge says that the field changed after the create: it
// may be another clone's, not exchanged yet, or a value that the forge's
// users set back. It is left empty, so both sides changed, and the later
// wins.
func (r *run) sentBefore(p *project, is *Issue, fi forge.Issue) (title, body string, err error) {
	_, direct := r.writer(p, is.Author)
	nowTitle, nowBody := r.sent(p, is, direct)
	sentTitle, sentBody := nowTitle == fi.Title, nowBody == fi.Body
	if !sentTitle || !sentBody {
		log, _, err := issues.Kind.Log(r.ctx, r.s, kernel.ID(is.ID))
		if err != nil {
			return "", "", err
		}
		for k := len(log) - 1; k > 0 && !(sentTitle && sentBody); k-- {
			was, err := issueFold(is.ID, log[:k])
			if err != nil {
				return "", "", err
			}
			t, b := r.sent(p, was, direct)
			sentTitle = sentTitle || t == fi.Title
			sentBody = sentBody || b == fi.Body
		}
	}
	if sentTitle && fi.Changed["title"] <= fi.Created {
		title = fi.Title
	}
	switch w := bsync.Unwrap(fi.Body); {
	case sentBody && fi.Changed["body"] <= fi.Created:
		body = fi.Body
	case w.Body == "":
		body = nowBody // emptied there: empty would say that nothing changed
	default:
		w.Body = "" // its header and marker stay the ones it has
		body = w.String()
	}
	return title, body, nil
}

// relink is a push alone's first step: it links, by their marker, the
// forge issues a push created and stopped before linking, so that it
// never creates one twice. It takes nothing else from the forge.
func (r *run) relink(p *project) error {
	for _, fi := range p.list {
		if _, linked := p.st.links[fi.ID]; linked {
			continue
		}
		if _, _, err := r.byMarker(p, fi); err != nil {
			return err
		}
	}
	return nil
}

// mirror finds the issue a forge issue mirrors, as sync.md's "Switching
// from the fork" says: a text in the fork's form waits until final, so
// that the originals come first; its header's link and its marker id join
// from sync's accounts only (trusted); the fork's data, Mirrors, names the
// others of its group, mirror or original. It joins the first issue found
// that isn't linked to p yet.
func (r *run) mirror(p *project, fi forge.Issue, final bool) (string, error) {
	w := bsync.Unwrap(fi.Body)
	trusted := w.Forked() && r.isSync(p, fi.Author)
	places := slices.Clone(r.mirrors[strings.ToLower(p.key+"#"+fi.Number)])
	switch {
	case !trusted && len(places) == 0:
		return "new", nil
	case w.Forked() && !final:
		return "later", nil
	}
	var found []string
	if trusted {
		found = append(found, r.linkedAt(p, w.Link), r.forkIDs[w.ForkID])
	}
	for _, place := range places {
		i := strings.LastIndex(place, "#")
		for _, q := range r.projects {
			if i > 0 && q != p && strings.EqualFold(q.key, place[:i]) {
				found = append(found, q.st.numbers[place[i+1:]])
			}
		}
	}
	for _, id := range found {
		if _, here := r.issues[id]; here && !p.st.anyLink[id] {
			if trusted && w.ForkID != "" {
				r.forkIDs[w.ForkID] = id
			}
			return id, r.join(p, fi, id)
		}
	}
	return "new", nil
}

// linkedAt is the issue linked, on a project of the run other than p, to
// the forge issue at u, a comment's fragment aside; "" for none.
// ponytail: a scan of every link per mirror, for a switch's one pull
func (r *run) linkedAt(p *project, u string) string {
	u, _, _ = strings.Cut(u, "#")
	for _, q := range r.projects {
		for id, l := range q.st.link {
			if q != p && u != "" && l.URL == u {
				return id
			}
		}
	}
	return ""
}

// join links a mirror the fork posted to the issue it mirrors. Its title,
// body and status are last seen as the forge has them, so that git-board's,
// the original's, win. Labels and assignees aren't, so that both sides'
// sets merge.
func (r *run) join(p *project, fi forge.Issue, id string) error {
	a := r.issues[id].Author
	r.did(p.key, "joined", id, 0)
	return p.st.write(r.ctx, r.s, p.key, []kernel.Op{linkOp(a, r.now, id, fi.ID, fi.Number, fi.URL),
		seenOp(a, r.now, id, "title", fi.Title), seenOp(a, r.now, id, "body", fi.Body), seenOp(a, r.now, id, "status", fi.Status)})
}

// createdSeen are the seen values of a forge issue sync just created.
func createdSeen(author string, now int64, id, title, body string) []kernel.Op {
	return []kernel.Op{
		seenOp(author, now, id, "title", title),
		seenOp(author, now, id, "body", body),
		seenOp(author, now, id, "status", "open"),
		seenOp(author, now, id, "labels", ""),
		seenOp(author, now, id, "assignees", ""),
	}
}

// pushTo sends git-board's changes to p: it creates the issues p hasn't,
// oldest first, when Create lets it, then writes to each linked one
// git-board changed.
func (r *run) pushTo(p *project) error {
	ids := r.oldestFirst()
	if r.opt.Issue != "" {
		ids = []string{r.opt.Issue}
	}
	if p.way == bsync.Push {
		// a backup: what changed there since its last run is read whole, so
		// the plan sees it and puts the board's values back
		for _, fi := range p.list {
			if _, linked := p.st.links[fi.ID]; !linked {
				continue
			}
			whole, err := p.f.Complete(r.ctx, fi)
			if errors.Is(err, forge.ErrNotFound) || errors.Is(err, forge.ErrConfidential) {
				continue
			}
			if err != nil {
				return fmt.Errorf("syncer: forge issue #%s: %w", fi.Number, err)
			}
			p.listed[whole.ID] = whole
		}
	}
	var todo []*Issue
	for _, id := range ids {
		if is, ok := r.issues[id]; ok && r.opt.runs(Create) && r.mayCreate(p, is) {
			todo = append(todo, is)
		}
	}
	created := map[string]bool{} // what follows a creation is the create's
	done, total := 0, len(ids)
	if len(todo) > 0 && (r.opt.Create == nil || r.opt.Create(p.key, len(todo), p.first)) {
		total += len(todo)
		for _, is := range todo {
			done++
			r.progress(p.key, "push", done, total, "", is.Title)
			if err := r.create(p, is); err != nil {
				return err
			}
			created[is.ID] = true
		}
	}
	for _, id := range ids {
		if !r.opt.runs(Send) && !created[id] {
			continue // the linked issues' changes are left for the next run
		}
		done++
		if is, ok := r.issues[id]; ok {
			r.progress(p.key, "push", done, total, p.st.link[id].Number, is.Title)
		}
		l, ok := p.st.link[id]
		if is, here := r.issues[id]; !ok || !here {
			continue
		} else if is.Deleted {
			if err := r.closeDeleted(p, is, l); err != nil {
				return err
			}
			continue
		}
		fi, listed := p.listed[l.ForgeID]
		if !listed {
			virtual := r.virtual(p, id)
			pl, err := r.plan(p, r.issues[id], virtual, nil, false, true)
			if err != nil {
				return err
			}
			if len(pl.pushes()) == 0 && pl.waits == 0 {
				continue
			}
			got, err := p.f.Issue(r.ctx, forge.Ref{ID: l.ForgeID, Number: l.Number})
			if errors.Is(err, forge.ErrNotFound) || errors.Is(err, forge.ErrConfidential) {
				continue // gone or confidential: nothing goes to it
			}
			if err != nil {
				return err
			}
			fi = got
			p.listed[fi.ID] = fi
		}
		_, pushed, _, err := r.reconcile(p, id, fi, p.pull && r.opt.runs(PullChanges), true)
		switch {
		case pushed && p.putBack[id] && !p.relist[id]:
			r.report.Restored++
			r.did(p.key, "restored", id, 0)
		case pushed:
			r.report.Pushed++
			r.did(p.key, "pushed", id, 0)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// DeletedNote is the comment sync posts on a forge copy of an issue
// deleted in git-board, when it closes it.
const DeletedNote = "Deleted in git-board. This issue no longer syncs."

// closeDeleted closes p's copy of an issue deleted here, one time, with
// one note (sync.md, "Deletions"). The outcome is recorded as seen
// "deleted": closed, or gone when the copy is no more. A refusal is
// recorded too. None of them is asked again.
func (r *run) closeDeleted(p *project, is *Issue, l bsync.LinkData) error {
	if p.st.seen[is.ID]["deleted"] != "" || p.st.refused[[3]string{is.ID, "deleted", ""}] {
		return nil
	}
	record := func(v string) error {
		return p.st.write(r.ctx, r.s, p.key, []kernel.Op{seenOp(is.Author, time.Now().Unix(), is.ID, "deleted", v)})
	}
	// the pull skips a deleted issue, so its seen status is old: the copy
	// is read as the forge has it now
	fi, listed := p.listed[l.ForgeID]
	if !listed {
		got, err := p.f.Issue(r.ctx, forge.Ref{ID: l.ForgeID, Number: l.Number})
		if errors.Is(err, forge.ErrNotFound) || errors.Is(err, forge.ErrConfidential) {
			return record("gone")
		}
		if err != nil {
			return err
		}
		fi = got
	}
	says := writeOf(p, is, WriteClose, "", "", DeletedNote)
	if !r.may(says) {
		r.report.Waiting++
		return nil
	}
	var err error
	if fi.Status != "closed" {
		err = p.f.SetStatus(r.ctx, fi.Ref(), "closed")
	}
	if err == nil {
		// ponytail: a crash between the note and the record posts the note
		// again on the next run; a posted op first if it ever shows
		_, err = p.f.CreateComment(r.ctx, fi.Ref(), DeletedNote)
	}
	switch {
	case errors.Is(err, forge.ErrNotFound):
		return record("gone")
	case errors.Is(err, forge.ErrRefused):
		return r.refuse(p, is, "deleted", "", err)
	case err != nil:
		return err
	}
	r.report.Pushed++
	r.wrote(says)
	r.did(p.key, "pushed", is.ID, 0)
	return record("closed")
}

// virtual is the forge issue as last seen: what the forge shows when it
// changed nothing. Comparing with it tells what the push would send.
func (r *run) virtual(p *project, id string) forge.Issue {
	seen := p.st.seen[id]
	fi := forge.Issue{ID: p.st.link[id].ForgeID, Number: p.st.link[id].Number, Title: seen["title"], Body: seen["body"], Status: seen["status"],
		Labels: split(seen["labels"])}
	for _, a := range split(seen["assignees"]) {
		fi.Assignees = append(fi.Assignees, forge.Account{ID: a})
	}
	for _, field := range slices.Sorted(maps.Keys(seen)) {
		if cid, ok := strings.CutPrefix(field, "comment:"); ok {
			fi.Comments = append(fi.Comments, forge.Comment{ID: cid, Body: seen[field]})
		}
	}
	return fi
}

// mayCreate says whether an issue not linked to p goes there, as sync.md's
// "A new forge issue" says. Its title and body go with it, so their
// origins count as its create's. One Options.May holds counts as waiting.
func (r *run) mayCreate(p *project, is *Issue) bool {
	if is.Deleted || p.st.anyLink[is.ID] || p.st.refused[[3]string{is.ID, "issue", ""}] {
		return false
	}
	if o := is.Origin; o != nil {
		if o.Forge == p.key {
			return false
		}
		if fid, ok := strings.CutPrefix(o.Event, "issue:"); ok {
			if other, ok := r.stateOf(o.Forge).links[fid]; ok && other != is.ID {
				return false // a duplicate
			}
		}
	}
	if r.blocked(p, is.ID, is.Origin, is.Changes["title"].Origin, is.Changes["body"].Origin) {
		return false
	}
	if !r.may(creation(p, is)) {
		r.report.Waiting++
		return false
	}
	return true
}

// creation describes the issue's creation on p.
func creation(p *project, is *Issue) Write { return writeOf(p, is, WriteCreate, "", "", is.Body) }

// sent is what creating the issue on p sends: its title and body in p's
// form, the body with its marker, and with a header unless its author
// posts it with their own token (direct).
func (r *run) sent(p *project, is *Issue, direct bool) (title, body string) {
	w := bsync.Wrapped{Body: r.form(p, is.Body, origin(is.Changes["body"]), false), Marker: bsync.MarkerOf("issue", is.ID, false, "")}
	if !direct {
		w.Header = r.header(is.Author, is.Created, is.Origin, is.ID)
	}
	return r.form(p, is.Title, origin(is.Changes["title"]), true), w.String()
}

// create makes the issue on p with its title and body, and links it.
func (r *run) create(p *project, is *Issue) error {
	if err := p.st.refresh(r.ctx, r.s, p.key); err != nil || p.st.anyLink[is.ID] {
		return err // another clone made it, and its records just came in
	}
	fw, direct := r.writer(p, is.Author)
	title, body := r.sent(p, is, direct)
	fi, err := fw.CreateIssue(r.ctx, title, body)
	if errors.Is(err, forge.ErrRefused) {
		return r.refuse(p, is, "issue", "", err)
	}
	if err != nil {
		return err
	}
	r.wrote(creation(p, is))
	ops := append([]kernel.Op{linkOp(is.Author, time.Now().Unix(), is.ID, fi.ID, fi.Number, fi.URL)},
		createdSeen(is.Author, time.Now().Unix(), is.ID, title, body)...)
	if err := p.st.write(r.ctx, r.s, p.key, ops); err != nil {
		return err
	}
	fi.Title, fi.Body, fi.Status, fi.Labels, fi.Assignees, fi.Comments = title, body, "open", nil, nil, nil
	p.listed[fi.ID] = fi
	r.report.Posted++
	r.did(p.key, "posted", is.ID, 0)
	return nil
}

// refuse records a refused value, and warns once.
func (r *run) refuse(p *project, is *Issue, field, value string, why error) error {
	if p.st.refused[[3]string{is.ID, field, value}] {
		return nil
	}
	reason := why.Error()
	if err := p.st.write(r.ctx, r.s, p.key, []kernel.Op{refusedOp(is.Author, time.Now().Unix(), is.ID, field, value, reason)}); err != nil {
		return err
	}
	shown := value
	if len(shown) > 60 {
		shown = shown[:60] + "…"
	}
	r.warn(fmt.Sprintf("%s refused %s %q of issue %s: %s", p.key, field, shown, is.ID, reason))
	return nil
}

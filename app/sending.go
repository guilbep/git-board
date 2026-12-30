package app

import (
	"crypto/rand"
	"crypto/sha256"
	"slices"
	"strings"

	"github.com/guilbep/git-board/domain/issues/issuesync"
	"github.com/guilbep/git-board/domain/releases/releasesync"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/kernel"
	"github.com/guilbep/git-board/tools/ghproject"
)

// What a send writes, said before it writes (ADR 0008, section 8): the summary a
// person says yes to, and the promise that goes with it, a run sends only
// what its summary showed.

// The most a summary shows of one forge's writes, and of one text. Its
// counts are complete.
const (
	maxSendingWrites = 200
	maxSendingText   = 240
)

// Sending is what a run would send, and then what it may. It is given to
// two runs, in ForgeRun, Whole or ProjectSend. The check (DryRun) writes in
// it what the run would send. The run then sends only that: anything newer
// waits for the next one, and so does all of a forge that more people may
// read by then. Waiting counts them. It is read between the
// two, and once the second ended: never while one goes on.
//
// It doesn't say what the git pull of a whole sync will bring, nor what a
// forge will refuse; the Project's edits also depend on what the forges
// bring. What differs from it in the run waits.
type Sending struct {
	ID string `json:"id"` // random: a server's run ids start again with it
	// Unknown says why a check can't list what the run sends, "" when it
	// can. A run with one sends all.
	Unknown string          `json:"unknown,omitempty"`
	Forges  []*SendingForge `json:"forges"`            // those it writes to, or that hold creations
	Project *SendingProject `json:"project,omitempty"` // nil: nothing goes to the Project
	Git     *SendingGit     `json:"git,omitempty"`     // nil: no issue goes to the git remote
	Left    []SendingLeft   `json:"left"`              // what the check couldn't read: nothing goes there

	named   []NamedForge
	public  map[string]forge.Visibility // forge key -> who may read it, as shown
	now     map[string]forge.Visibility // the same, as the run reads it
	keys    map[string]bool             // the writes shown (writeKey, releaseKey, editKey)
	counted map[string]bool             // forge key and issue: created, or counted as changed
	unread  map[string]bool             // forge key -> the check left it out
	told    map[string]bool             // of those, the ones it said name a private project
	waiting int
}

// SendingForge is what goes to one forge.
type SendingForge struct {
	Name       string           `json:"name"`
	Kind       string           `json:"kind"`
	Project    string           `json:"project"`
	Visibility forge.Visibility `json:"visibility"`
	Counts     SendingCounts    `json:"counts"`
	Writes     []SendingWrite   `json:"writes"` // the first maxSendingWrites
	Held       int              `json:"held"`   // creations that wait for --allow-create

	key      string
	findings int    // the security findings among the comments posted
	unsaid   string // what of the board's findings waits: findingRule.says
	names    string // the texts that name a private project: nameRule.says
	writes   int    // how many, those past maxSendingWrites too
}

// SendingLeft is a forge a run left out, or a step of a sync that failed,
// and why.
type SendingLeft struct {
	Name string `json:"name"`
	Why  string `json:"why"`
}

// SendingCounts counts every write to a forge. An issue created counts
// there alone, its labels and status with it; its comments count too.
type SendingCounts struct {
	IssuesCreated   int `json:"issues_created"`
	IssuesChanged   int `json:"issues_changed"`
	CommentsPosted  int `json:"comments_posted"`
	CommentsEdited  int `json:"comments_edited"`
	ReleasesCreated int `json:"releases_created"`
	ReleasesEdited  int `json:"releases_edited"`
}

// SendingWrite is one write, its texts cut at maxSendingText characters.
// What is an issuesync.Write's, or release, its Title the tag and its Field
// created or edited. Issue is the check's id: an issue the check pulled has
// another one on the board.
type SendingWrite struct {
	Issue   string `json:"issue,omitempty"`
	Title   string `json:"title"`
	What    string `json:"what"`
	Field   string `json:"field,omitempty"`
	Old     string `json:"old,omitempty"`
	New     string `json:"new,omitempty"`
	Comment string `json:"comment,omitempty"`
}

// SendingProject is how many values go to the GitHub Project.
type SendingProject struct {
	Name  string `json:"name"` // owner/number
	Edits int    `json:"edits"`
}

// SendingGit is how many issues the git push of a whole sync sends, before
// those the forges bring in. Visibility is "" when no forge says it.
type SendingGit struct {
	Remote     string           `json:"remote"`
	Visibility forge.Visibility `json:"visibility"`
	Issues     int              `json:"issues"`

	findings int    // the security findings among their comments
	copies   string // the copies, which get them too, ", " between them
}

// NewSending is an empty summary, for a check to fill.
func NewSending() *Sending {
	return &Sending{ID: rand.Text(), Forges: []*SendingForge{}, Left: []SendingLeft{}, public: map[string]forge.Visibility{}, now: map[string]forge.Visibility{}, keys: map[string]bool{}, told: map[string]bool{}, counted: map[string]bool{}, unread: map[string]bool{}}
}

// Nothing says the run writes to no forge and no Project: there is nothing
// to ask.
func (s *Sending) Nothing() bool {
	return s.Unknown == "" && s.Project == nil &&
		!slices.ContainsFunc(s.Forges, func(f *SendingForge) bool { return f.Counts != (SendingCounts{}) })
}

// Waiting is how many writes the run didn't send: the summary doesn't show
// them, or not to as many readers.
func (s *Sending) Waiting() int { return s.waiting }

// The rest is the runs' side. Each takes a nil Sending: a run with none
// sends all, and tells nothing.

// begin takes the forges a run is given.
func (s *Sending) begin(fs []NamedForge) {
	if s != nil {
		s.named, s.now = fs, map[string]forge.Visibility{}
	}
}

// visible hears who may read each forge, as the check or the run reads it.
func (s *Sending) visible(dry bool) func(string, forge.Visibility) {
	switch {
	case s == nil:
		return nil
	case dry:
		return func(key string, v forge.Visibility) { s.public[key] = v }
	}
	return func(key string, v forge.Visibility) { s.now[key] = v }
}

// width orders who may read a project; one that isn't known counts as
// public.
func width(v forge.Visibility) int {
	switch v {
	case forge.Private:
		return 0
	case forge.Internal:
		return 1
	}
	return 2
}

// wider says more people may read a forge now than the summary said: the
// person said yes to fewer, so all of it waits for the next question.
func (s *Sending) wider(key string) bool {
	return s.Unknown == "" && width(s.now[key]) > width(s.public[key])
}

// forge is the summary's part for the forge of key, made when missing.
func (s *Sending) forge(key string) *SendingForge {
	if i := slices.IndexFunc(s.Forges, func(f *SendingForge) bool { return f.key == key }); i >= 0 {
		return s.Forges[i]
	}
	f := &SendingForge{key: key, Visibility: s.public[key], Writes: []SendingWrite{}}
	if i := slices.IndexFunc(s.named, func(n NamedForge) bool { return n.Key() == key }); i >= 0 {
		f.Name, f.Kind, f.Project = s.named[i].Name, s.named[i].Kind, s.named[i].Project
	}
	s.Forges = append(s.Forges, f)
	return f
}

// leave records what the check couldn't read.
func (s *Sending) leave(name string, why error) {
	if s != nil {
		s.Left = append(s.Left, SendingLeft{Name: name, Why: NoCredentials(why.Error())})
	}
}

// hold records the creations a check found to wait for consent.
func (s *Sending) hold(key string, n int) {
	if s != nil {
		s.forge(key).Held = n
	}
}

// keeps records what the check held off each forge: the findings nobody
// published.
func (s *Sending) keeps(r *findingRule) {
	if s == nil {
		return
	}
	for key := range r.held {
		if !s.unread[key] {
			s.forge(key).unsaid, _ = r.says(key)
		}
	}
}

// tells records the texts a check found to name a private project: they go
// with a person's yes.
func (s *Sending) tells(r *nameRule) {
	if s == nil {
		return
	}
	for key := range r.found {
		if !s.unread[key] {
			s.forge(key).names = r.says(key)
		}
	}
}

// heldOn says the summary showed a forge's creations as waiting for
// consent, all of them.
func (s *Sending) heldOn(key string) bool {
	return s != nil && slices.ContainsFunc(s.Forges, func(f *SendingForge) bool { return f.key == key && f.Held > 0 })
}

// newer counts writes the run held.
func (s *Sending) newer(n int) {
	if s != nil {
		s.waiting += n
	}
}

// shows says a run sends the write of key.
func (s *Sending) shows(key string) bool { return s.Unknown != "" || s.keys[key] }

// hooks are the issues' run's: a check's writes shown, or a run's asked.
func (s *Sending) hooks(dry bool) (may func(issuesync.Write) bool, wrote func(issuesync.Write)) {
	switch {
	case s == nil:
		return nil, nil
	case dry:
		return nil, s.wrote
	}
	return func(w issuesync.Write) bool {
		// the creations that wait for consent are no newer ones: Create
		// says no to them, and tells it
		return s.shows(writeKey(w)) && !s.wider(w.Forge) || w.What == issuesync.WriteCreate && s.heldOn(w.Forge)
	}, nil
}

// wrote shows a write the check would make.
func (s *Sending) wrote(w issuesync.Write) {
	s.keys[writeKey(w)] = true
	f := s.forge(w.Forge)
	on := key(w.Forge, w.Issue)
	switch w.What {
	case issuesync.WriteCreate:
		f.Counts.IssuesCreated++
		s.counted[on] = true
	case issuesync.WriteComment, issuesync.WriteNote:
		f.Counts.CommentsPosted++
		if w.Meta["security:severity"] != "" {
			f.findings++
		}
	case issuesync.WriteEdit:
		f.Counts.CommentsEdited++
	default:
		if !s.counted[on] {
			f.Counts.IssuesChanged++
			s.counted[on] = true
		}
	}
	f.show(SendingWrite{Issue: w.Issue, Title: w.Title, What: w.What, Field: w.Field, Old: w.Old, New: w.New, Comment: w.Comment})
}

// show adds a write to those shown, its texts cut.
func (f *SendingForge) show(w SendingWrite) {
	f.writes++
	if len(f.Writes) == maxSendingWrites {
		return
	}
	w.Title, w.Old, w.New = cutText(w.Title), cutText(w.Old), cutText(w.New)
	f.Writes = append(f.Writes, w)
}

// cutText is a text's first maxSendingText characters.
func cutText(s string) string {
	if r := []rune(s); len(r) > maxSendingText {
		return string(r[:maxSendingText-1]) + "…"
	}
	return s
}

// releaseHooks are the releases' run's, as hooks.
func (s *Sending) releaseHooks(dry bool) (may func(releasesync.Write) bool, wrote func(releasesync.Write)) {
	switch {
	case s == nil:
		return nil, nil
	case dry:
		return nil, func(w releasesync.Write) {
			if s.unread[w.Forge] {
				return // its readers aren't known: the summary says nothing goes there
			}
			s.keys[releaseKey(w)] = true
			f := s.forge(w.Forge)
			if w.What == "created" {
				f.Counts.ReleasesCreated++
			} else {
				f.Counts.ReleasesEdited++
			}
			f.show(SendingWrite{Title: w.Tag, What: "release", Field: w.What, Old: w.Old, New: w.New})
		}
	}
	return func(w releasesync.Write) bool { return s.shows(releaseKey(w)) && !s.wider(w.Forge) }, nil
}

// mayEdit is asked before each edit a run makes to the Project.
func (s *Sending) mayEdit() func(ghproject.Edit) bool {
	if s == nil {
		return nil
	}
	return func(e ghproject.Edit) bool { return s.shows(editKey(e)) }
}

// project takes a Project run's report: a check's edits, shown, or how many
// a run held.
func (s *Sending) project(r ghproject.Report) {
	if s == nil {
		return
	}
	s.newer(r.Waiting)
	if r.Applied || !r.Write || len(r.Plan.Edits) == 0 { // no write = true: none of them goes
		return
	}
	s.Project = &SendingProject{Name: r.Project, Edits: len(r.Plan.Edits)}
	for _, e := range r.Plan.Edits {
		s.keys[editKey(e)] = true
	}
}

// key joins what names a write: no two lists of parts give one key.
func key(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		sum := sha256.Sum256([]byte(p))
		h.Write(sum[:])
	}
	return string(h.Sum(nil))
}

// place names an issue or a comment in two runs: where it was pulled from,
// as one the check pulled gets another id in the run, else its id.
func place(id string, from *kernel.Origin) string {
	if from != nil {
		return from.Forge + " " + from.Event
	}
	return id
}

// writeKey names a write by what the board holds, never by the text sent:
// that one names the issues a check only made up. A creation sends the
// title too, a comment what its marker carries, and a label or an assignee
// removed is its Old.
func writeKey(w issuesync.Write) string {
	parts := []string{"issue", w.Forge, w.What, w.Field, place(w.Issue, w.Origin), place(w.Comment, w.CommentOrigin), w.New, issuesync.Carry(w.Meta)}
	switch {
	case w.What == issuesync.WriteCreate:
		parts = append(parts, w.Title)
	case w.Field == "label" || w.Field == "assignee":
		parts = append(parts, w.Old)
	}
	return key(parts...)
}

func releaseKey(w releasesync.Write) string { return key("release", w.Forge, w.What, w.Tag, w.New) }

// editKey names a Project edit by what is sent: its item, its field and
// its argument.
func editKey(e ghproject.Edit) string {
	return key("project", e.ItemID, e.Field, e.Kind, e.Arg, strings.Join(e.Add, "\n"), strings.Join(e.Remove, "\n"))
}

package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/forge"

	"github.com/guilbep/git-board/obs"
)

// Sync: the forges' runs, in the background, and the git remotes, at
// once (docs/rewrite/api.md, Sync).

// Run is one sync run.
type Run struct {
	ID        string    `json:"id"`
	Scope     string    `json:"scope"` // forges or all
	Way       string    `json:"way"`   // sync, pull or push
	DryRun    bool      `json:"dry_run"`
	Only      []string  `json:"only"`            // the parts it writes, empty for every one
	Issue     string    `json:"issue,omitempty"` // the one issue it syncs, its full id
	StartedAt time.Time `json:"started_at"`
	EndedAt   time.Time `json:"ended_at,omitzero"`
	State     string    `json:"state"` // running, done, failed, stopped, or asks: nothing written, Sending waits for a yes
	// Checking: the run is at the look at what it would send, or ended
	// there. Nothing was written, here or there.
	Checking bool `json:"checking,omitempty"`
	// Sending is the summary a person says yes to (app.Sending, with its
	// words), once the run ended in asks. Kept as sent: the run that
	// confirms it goes on using the summary itself.
	Sending json.RawMessage `json:"sending,omitempty"`
	// Unsent says, a line each, what the run left for the next question.
	Unsent  []string `json:"unsent,omitempty"`
	Steps   []Step   `json:"steps"`
	Tallies []Tally  `json:"tallies"`
	Report  *report  `json:"report,omitempty"`
	// Parts are the issues of each part (pull-changes, pull-new, create,
	// send), every one: a check's lists, which the choice of parts reads.
	// GET /api/sync answers them; the progress events, the tallies alone.
	Parts   map[string][]Step `json:"parts"`
	Error   string            `json:"error,omitempty"`
	told    time.Time         // the last count told
	stop    context.CancelFunc
	stopped bool // asked to stop (DELETE /api/sync)
}

// Step is one thing a run did: a whole sync's step (pull, forges,
// push), or a forge's event.
type Step struct {
	Name  string `json:"name,omitempty"`  // a whole sync's step
	State string `json:"state,omitempty"` // running, done, skipped, failed
	Forge string `json:"forge,omitempty"`
	Way   string `json:"way,omitempty"`
	What  string `json:"what,omitempty"`
	Issue string `json:"issue,omitempty"`
	Line  string `json:"line,omitempty"`
	Done  int    `json:"done,omitempty"`
	Total int    `json:"total,omitempty"`
	Part  string `json:"part,omitempty"`  // an issue's part, for one it counts in
	Title string `json:"title,omitempty"` // the issue's forge number and title
}

// Tally is how many of one thing a run did on one forge, one way: a
// write (create-comment, set-status…), an issue pulled or pushed, or a
// warning of one reason. A check of 1,000 issues is a few tallies, not
// 5,000 steps.
type Tally struct {
	Forge    string `json:"forge,omitempty"`
	Way      string `json:"way,omitempty"`
	What     string `json:"what"`
	N        int    `json:"n"`
	Examples []Step `json:"examples"` // the first few, as they came
}

// maxExamples is how many steps a tally keeps.
const maxExamples = 5

// tallied says whether a run's step goes into a tally, not the steps: a
// write, an issue's change, a warning. The steps keep what a person reads
// whole: notes, holds, a forge left out, waits, a whole sync's steps.
func tallied(st Step) bool {
	switch st.What {
	case "", "progress", "note", "held", "kept", "findings", "names", "left", "waiting":
		return false
	}
	return st.Name == ""
}

var (
	quoted = regexp.MustCompile(`"[^"]*"`)
	hexID  = regexp.MustCompile(`\b[0-9a-f]{7,40}\b`)
)

// tallyOf is the tally a step counts in: a write by its operation, a
// warning by its reason (its ids and quoted values masked).
func tallyOf(st Step) (way, what string) {
	switch {
	case st.What == "warning":
		return st.Way, "warning: " + hexID.ReplaceAllString(quoted.ReplaceAllString(st.Line, `"…"`), "…")
	case st.Line != "" && st.What != "release":
		return st.Way, st.Line // a write's operation
	}
	return st.Way, st.What
}

// tally counts st in run's tallies.
func (run *Run) tally(st Step) {
	way, what := tallyOf(st)
	for i := range run.Tallies {
		t := &run.Tallies[i]
		if t.Forge == st.Forge && t.Way == way && t.What == what {
			t.N++
			if len(t.Examples) < maxExamples {
				t.Examples = append(t.Examples, st)
			}
			return
		}
	}
	run.Tallies = append(run.Tallies, Tally{Forge: st.Forge, Way: way, What: what, N: 1, Examples: []Step{st}})
}

type report struct {
	Created   int `json:"created"`
	Updated   int `json:"updated"`
	Unchanged int `json:"unchanged"`
	Posted    int `json:"posted"`
	Pushed    int `json:"pushed"`
	Restored  int `json:"restored"` // a backup's own edits, put back
}

// maxSteps is how many steps a run keeps; the writes and the issues'
// changes are tallied instead (Tally).
const maxSteps = 500

type syncRes struct {
	Forges  []forgeRes `json:"forges"`
	Remotes []string   `json:"remotes"`
	Run     *Run       `json:"run"`
	// Logins are the tokens known bad (logins.go): none, when every one
	// is good or unknown
	Logins []Login `json:"logins,omitempty"`
	// Alone: this clone reads the forges by itself (readalone.go)
	Alone bool `json:"alone"`
}

type forgeRes struct {
	Name       string `json:"name"`
	Kind       string `json:"kind"`
	Project    string `json:"project"`
	Host       string `json:"host"`
	Login      string `json:"login,omitempty"`
	Sync       bool   `json:"sync"`
	Way        string `json:"way"` // push (a backup), pull (read-only), or both
	Discovered bool   `json:"discovered,omitempty"`
	ReadAt     string `json:"read_at,omitempty"` // when this clone last read its issues
}

func (s *Server) syncStatus(ctx context.Context, _ none) (syncRes, error) {
	b := board(ctx)
	res := syncRes{Forges: []forgeRes{}, Run: s.lastRun(), Logins: s.badLoginsNow(), Alone: b.ReadsAlone(ctx)}
	tables, err := b.Forges(ctx, func(string) {})
	if err != nil {
		return res, err
	}
	res.Logins = slices.DeleteFunc(res.Logins, func(l Login) bool { // a forge removed or switched off since the look
		return !slices.ContainsFunc(tables, func(t forge.Table) bool { return t.Name == l.Forge && t.Sync })
	})
	if len(res.Logins) == 0 {
		res.Logins = nil
	}
	for _, t := range tables {
		f := forgeRes{Name: t.Name, Kind: t.Kind, Project: t.Project, Host: t.Host, Login: t.Login, Sync: t.Sync, Way: t.Direction(), Discovered: t.Discovered}
		if at := b.ReadAt(ctx, t); !at.IsZero() {
			f.ReadAt = at.Format(time.RFC3339)
		}
		res.Forges = append(res.Forges, f)
	}
	if res.Remotes, err = b.Remotes(ctx); res.Remotes == nil {
		res.Remotes = []string{}
	}
	return res, err
}

// state is route 60: the board's state, named (app.State), with this
// server's own run, which it knows first.
func (s *Server) state(ctx context.Context, _ none) (app.State, error) {
	st, err := board(ctx).State(ctx)
	if r := s.lastRun(); r != nil && r.State == "running" {
		st.Run = app.RunState{State: "running"}
	}
	return st, err
}

// lastRun is a copy of the run running, or the last one.
func (s *Server) lastRun() *Run {
	s.runMu.Lock()
	defer s.runMu.Unlock()
	if s.run == nil {
		return nil
	}
	r := *s.run
	r.Steps = slices.Clone(r.Steps)
	r.Tallies = cloneTallies(r.Tallies)
	r.Parts = maps.Clone(r.Parts)
	for k, v := range r.Parts {
		r.Parts[k] = slices.Clone(v)
	}
	return &r
}

func cloneTallies(ts []Tally) []Tally {
	out := slices.Clone(ts)
	for i := range out {
		out[i].Examples = slices.Clone(out[i].Examples)
	}
	return out
}

type syncReq struct {
	Scope       string   `json:"scope"`
	Way         string   `json:"way"`
	Forges      []string `json:"forges"`
	DryRun      bool     `json:"dry_run"`
	AllowCreate bool     `json:"allow_create"`
	Remote      string   `json:"remote"`
	// Only are the parts the run writes (app.Parts), empty for every one:
	// a part left out is left for the next sync.
	Only []string `json:"only"`
	// Issue limits a forge run to one issue, by id or a prefix of it: its
	// changes sent, its copy created where creation is allowed, the forge's
	// side of it pulled. Nothing of another issue moves.
	Issue string `json:"issue"`
	// Confirm is the id of a summary a run ended with (asks): the run it
	// was made for goes on, and sends what it shows. It goes alone.
	Confirm string `json:"confirm"`
	// Yes sends all, with no summary: a script's.
	Yes bool `json:"yes"`
}

// looks says the run could send, and no one said yes: it looks at what it
// would send first. A check writes nothing, and a pull sends nothing.
func (r syncReq) looks(only []app.Part) bool {
	return r.Scope != "copies" && !r.DryRun && !r.Yes && r.Way != string(app.WayPull) && (only == nil || app.ReceivesOnly(only) != nil)
}

// asked is a summary that waits for a yes, and the run it was made for.
type asked struct {
	sending *app.Sending
	req     syncReq
	board   *app.Board // the one it looked at: opened again, by another file or datastore, the summary no longer holds
}

// maxAsked is how many summaries wait at most: a page that never answers
// leaves one, and the oldest goes.
const maxAsked = 8

// askedAt is where the summary of id waits, -1 for none. runMu is held.
func (s *Server) askedAt(id string, b *app.Board) int {
	return slices.IndexFunc(s.asked, func(a asked) bool { return a.sending.ID == id && sameBoard(a.board, b) })
}

// sameBoard says that two are one open board, whoever each is for (As).
func sameBoard(a, b *app.Board) bool { return a.Kernel == b.Kernel }

// errAsk refuses a confirm whose summary isn't there: used once already,
// pushed out by newer ones, or of a server or a board opened again since.
func errAsk() error {
	return &coded{code: "ask", status: http.StatusConflict, err: errors.New("this summary no longer holds, and nothing was sent: look again at what the sync sends")}
}

// errWaits ends a run that looked, and waits for a yes.
var errWaits = errors.New("the run waits for a yes")

// stopSync is DELETE /api/sync: this server's run stops at its next
// step. What a sync wrote stays, and the next run goes on from its journal;
// a check wrote nothing. A run of the CLI's or another server's is not
// this server's to stop.
func (s *Server) stopSync(ctx context.Context, _ none) (Reply, error) {
	s.runMu.Lock()
	defer s.runMu.Unlock()
	if s.run == nil || s.run.State != "running" {
		return Reply{}, &app.Error{Class: app.Busy, Err: errors.New("no sync of this server runs: one the CLI or another server started stops there")}
	}
	s.run.stopped = true
	s.run.stop()
	return Reply{Status: http.StatusAccepted}, nil
}

// endSyncs is Close's: no run starts after it, the one running stops,
// and it waits for its end: a run writes to the repository until then.
func (s *Server) endSyncs() {
	s.runMu.Lock()
	s.syncsEnded = true
	if s.reading != nil {
		s.reading()
	}
	if s.run != nil && s.run.State == "running" {
		s.run.stopped = true
		if s.run.stop != nil {
			s.run.stop()
		}
	}
	s.runMu.Unlock()
	s.syncs.Wait()
}

// startSync starts a run, which goes on after the request: it holds a
// board of its own until it ends. A run that could send looks first, and
// ends in asks when it would (looks); confirm starts it again, once.
func (s *Server) startSync(ctx context.Context, r syncReq) (Reply, error) {
	confirm := r.Confirm
	if confirm != "" {
		if r.Confirm = ""; !reflect.DeepEqual(r, syncReq{}) {
			return Reply{}, invalid("confirm", errors.New("confirm goes alone: it runs the sync its summary was made for"))
		}
		s.runMu.Lock()
		i := s.askedAt(confirm, board(ctx))
		if i >= 0 {
			r = s.asked[i].req
		}
		s.runMu.Unlock()
		if i < 0 {
			return Reply{}, errAsk()
		}
	}
	if r.Scope == "" {
		r.Scope = "forges"
	}
	if r.Way == "" || r.Way == "both" { // the forge table's word for it
		r.Way = string(app.WaySync)
	}
	switch {
	case r.Scope == "copies": // the copies alone: no forge is asked, and none is written to
		if !reflect.DeepEqual(r, syncReq{Scope: r.Scope, Way: string(app.WaySync)}) {
			return Reply{}, invalid("scope", errors.New("scope copies goes alone"))
		}
	case r.Scope != "forges" && r.Scope != "all":
		return Reply{}, invalid("scope", fmt.Errorf("scope %q: forges, all or copies", r.Scope))
	case r.Way != "sync" && r.Way != "pull" && r.Way != "push":
		return Reply{}, invalid("way", fmt.Errorf("way %q: both (or sync), pull or push", r.Way))
	case r.Scope == "all" && r.Way == "push":
		return Reply{}, invalid("way", errors.New("a whole sync goes both ways, or only receives (pull): only chooses its parts"))
	}
	only, err := app.ParseParts(r.Only)
	if err != nil {
		return Reply{}, invalid("only", err)
	}
	if r.Scope == "all" && r.Way == string(app.WayPull) {
		if err := app.ReceivesOnly(only); err != nil {
			return Reply{}, invalid("only", err)
		}
	}
	if r.Issue != "" {
		if r.Scope != "forges" {
			return Reply{}, invalid("issue", errors.New("one issue syncs with the forges alone: scope forges"))
		}
		th, err := board(ctx).Issues.Show(ctx, r.Issue)
		if err != nil {
			return Reply{}, on("issue", err)
		}
		r.Issue = th.ID
	}
	if r.Scope != "copies" {
		if err := s.loginBlocks(ctx, r.Forges); err != nil { // a token known bad: the run stops on it
			return Reply{}, err
		}
	}
	s.stopReading(ctx)        // someone asks: that goes first
	if board(ctx).Syncing() { // this server's run, the CLI's, or another server's
		return Reply{}, &app.Error{Class: app.Busy, Err: errors.New("a sync runs: try again once it ends")}
	}
	// the board it runs on is the one its summary is of: one opened again
	// just now gets a new question
	h, started := s.boards.get(), false
	mine := s.as(ctx, h.b) // whoever asked: the run outlives the request
	defer func() {
		if !started {
			s.boards.release(h)
		}
	}()
	if confirm != "" && !sameBoard(h.b, board(ctx)) {
		return Reply{}, errAsk()
	}
	s.runMu.Lock()
	if s.syncsEnded {
		s.runMu.Unlock()
		return Reply{}, &app.Error{Class: app.Busy, Err: errors.New("the server is closing")}
	}
	if s.run != nil && s.run.State == "running" {
		s.runMu.Unlock()
		return Reply{}, &app.Error{Class: app.Busy, Err: errors.New("a sync runs: try again once it ends")}
	}

	var sending *app.Sending
	if confirm != "" { // taken here, where one run starts: two yeses send once
		i := s.askedAt(confirm, board(ctx))
		if i < 0 {
			s.runMu.Unlock()
			return Reply{}, errAsk()
		}
		sending = s.asked[i].sending
		s.asked = slices.Delete(s.asked, i, i+1)
	}

	s.syncs.Add(1)
	s.runs++
	// the run's context: the server's, not the request's (it answered), cut
	// by DELETE /api/sync
	runCtx, stop := context.WithCancel(context.WithValue(s.base, logKey{}, s.log))
	run := &Run{ID: strconv.Itoa(s.runs), Scope: r.Scope, Way: r.Way, DryRun: r.DryRun, Only: nonNil(r.Only), Issue: r.Issue, StartedAt: time.Now(), State: "running", Checking: sending == nil && r.looks(only),
		Steps: []Step{}, Tallies: []Tally{}, Parts: map[string][]Step{}, stop: stop}
	s.run = run
	started = true
	reply := *run // the reply's: the run's own goes on changing as it runs
	s.runMu.Unlock()

	by := clientOf(ctx)
	from := ctx // its trace: the run's spans are the request's, after it answered
	go func() {
		defer s.syncs.Done()
		defer s.boards.release(h)
		defer stop()
		ctx := context.WithValue(runCtx, clientKey{}, by)
		ctx, end := obs.Start(obs.Carry(ctx, from), "sync run", obs.String("scope", run.Scope), obs.String("way", run.Way), obs.Bool("dry_run", run.DryRun))
		s.log.Info("sync started", "run", run.ID, "scope", run.Scope, "way", run.Way, "dry_run", run.DryRun)
		rep, sending, err := s.runSync(ctx, mine, run, r, only, sending)
		waits := errors.Is(err, errWaits)
		if waits {
			end(nil)
		} else {
			end(err)
		}
		s.runMu.Lock()
		run.EndedAt, run.State = time.Now(), "done"
		if rep != nil {
			run.Report = rep
		}
		// asked to stop, and it ended in an error: the stop. The error is
		// context.Canceled from a forge call, "signal: killed" from a git
		// the stop killed
		stopped := run.stopped && err != nil
		switch {
		case stopped:
			run.State = "stopped"
		case waits:
			run.State = "asks"
			run.Sending, _ = json.Marshal(sendingRes{sending, sending.Words()}) // plain fields: it can't fail
			if s.asked = append(s.asked, asked{sending, r, h.b}); len(s.asked) > maxAsked {
				s.asked = slices.Delete(s.asked, 0, len(s.asked)-maxAsked)
			}
		case err != nil:
			run.State, run.Error = "failed", app.NoCredentials(err.Error())
		}
		if !run.Checking {
			run.Unsent = unsent(run, sending)
		}
		s.runMu.Unlock()
		if !waits {
			s.pulls.Stale() // the branches and the forge moved: each PR is read again
		}
		if waits {
			s.log.Info("sync waits for a yes", "run", run.ID, "took", run.EndedAt.Sub(run.StartedAt).Round(time.Millisecond))
		} else if stopped {
			s.log.Info("sync stopped", "run", run.ID, "took", run.EndedAt.Sub(run.StartedAt).Round(time.Millisecond))
		} else if err != nil {
			s.log.Error("sync failed", "run", run.ID, "code", app.Code(err), "error", run.Error)
		} else {
			s.log.Info("sync ended", "run", run.ID, "took", run.EndedAt.Sub(run.StartedAt).Round(time.Millisecond))
		}
		s.publish(ctx, Event{Kind: "sync", ID: run.ID, By: by})
	}()
	s.publish(ctx, Event{Kind: "sync", ID: run.ID, By: by})
	return Reply{Status: http.StatusAccepted, Body: &reply}, nil
}

// progressEvery is how often a run's counts and tallies are told: a page
// falls behind on one event an issue.
var progressEvery = 250 * time.Millisecond

// step records a run's step, and tells the pages: a step a person reads
// at once; a count (progress) or a tallied step at most every
// progressEvery, with the tallies, and the last count.
func (s *Server) step(ctx context.Context, run *Run, st Step) {
	s.runMu.Lock()
	var tallies []Tally
	switch {
	case st.What == "progress" || tallied(st):
		if tallied(st) {
			run.tally(st)
		}
		if st.Part != "" {
			run.Parts[st.Part] = append(run.Parts[st.Part], st)
		}
		now := time.Now()
		last := st.What == "progress" && st.Done >= st.Total
		if now.Sub(run.told) < progressEvery && !last {
			s.runMu.Unlock()
			return
		}
		run.told = now
		tallies = cloneTallies(run.Tallies)
		if st.What != "progress" {
			st = Step{} // the tallies say it
		}
	case len(run.Steps) < maxSteps:
		run.Steps = append(run.Steps, st)
	}
	s.runMu.Unlock()
	switch st.What {
	case "left", "held", "kept", "findings", "names":
		s.log.LogAttrs(ctx, slog.LevelWarn, "sync", slog.String("run", run.ID), slog.String("forge", st.Forge), slog.String("what", st.What), slog.String("line", app.NoCredentials(st.Line)))
	}
	if st.State == "failed" {
		s.log.LogAttrs(ctx, slog.LevelWarn, "sync step failed", slog.String("run", run.ID), slog.String("step", st.Name), slog.String("line", app.NoCredentials(st.Line)))
	}
	e := Event{Kind: "progress", ID: run.ID, Issue: st.Issue, Tallies: tallies, By: clientOf(ctx)}
	if st != (Step{}) {
		e.Step = &st
	}
	s.publish(ctx, e)
}

// sendingRes is a summary on the wire: what a run sends, and the same in
// words, those of the command line.
type sendingRes struct {
	*app.Sending
	Words app.SendingWords `json:"words"`
}

// unsent says what a run that ended left for the next question. The forges
// it left out are in its steps already.
func unsent(run *Run, sending *app.Sending) []string {
	var left []app.SendingLeft
	for _, st := range run.Steps {
		if st.What == "left" {
			left = append(left, app.SendingLeft{Name: st.Forge, Why: st.Line})
		}
	}
	return app.EndWords(sending, left)[len(left):]
}

// runSync is the run r. With no summary, one that looks says what it would
// send first: with something to send it answers the summary and errWaits;
// with nothing it goes on, and what is new since waits.
func (s *Server) runSync(ctx context.Context, b *app.Board, run *Run, r syncReq, only []app.Part, sending *app.Sending) (*report, *app.Sending, error) {
	if r.Scope == "copies" {
		return nil, nil, b.FillCopies(ctx, func(name, state, note string) {
			s.step(ctx, run, Step{Name: name, State: state, Line: note})
		}, func(done, total int) {
			s.step(ctx, run, Step{What: "progress", Line: "Sending the code:", Done: done, Total: total})
		})
	}
	tables, err := b.Forges(ctx, func(line string) { s.step(ctx, run, Step{What: "note", Line: line}) })
	if err != nil {
		return nil, nil, err
	}
	if len(r.Forges) > 0 {
		tables = slices.DeleteFunc(tables, func(t forge.Table) bool { return !slices.Contains(r.Forges, t.Name) })
		if len(tables) == 0 {
			return nil, nil, errUsage(fmt.Errorf("no forge named %v", r.Forges))
		}
	}
	if r.Scope == "forges" && len(tables) == 0 {
		return nil, nil, errUsage(errors.New("no forge: name one in .git-board.toml [forges], or add a remote on one"))
	}
	job := syncJob{s: s, b: b, run: run, req: r, only: only, tables: tables, sending: sending}
	if sending == nil && r.looks(only) {
		if r.Scope == "forges" || b.MaySend(job.whole(ctx)) {
			job.sending = app.NewSending()
			look := job
			look.req.DryRun = true
			if _, err := look.do(ctx); err != nil {
				return nil, nil, fmt.Errorf("nothing written: %w", err)
			}
			if err := ctx.Err(); err != nil { // stopped at its very end: no question
				return nil, nil, err
			}
			if !job.sending.Nothing() {
				return nil, job.sending, errWaits
			}
		}
		s.runMu.Lock()
		run.Checking = false
		s.runMu.Unlock()
		s.publish(ctx, Event{Kind: "sync", ID: run.ID, By: clientOf(ctx)})
	}
	rep, err := job.do(ctx)
	return rep, job.sending, err
}

// syncJob is a run on its forges: what it does, or with DryRun says it
// would do.
type syncJob struct {
	s       *Server
	b       *app.Board
	run     *Run
	req     syncReq
	only    []app.Part
	tables  []forge.Table
	sending *app.Sending
	rep     *report
}

// step tells a step of the job. Of a look, only how far it is: its summary
// says the rest.
func (j *syncJob) step(ctx context.Context, st Step) {
	if j.looking() && st.What != "progress" {
		return
	}
	j.s.step(ctx, j.run, st)
}

// looking: a look, not a check someone asked for.
func (j *syncJob) looking() bool { return j.sending != nil && j.req.DryRun }

// whole is the job as a whole sync.
func (j *syncJob) whole(ctx context.Context) app.Whole {
	w := app.Whole{Remote: cmpString(j.req.Remote, "origin"), DryRun: j.req.DryRun, Only: j.only, Receive: j.req.Way == string(app.WayPull), Sending: j.sending, Step: func(name, state, note string) {
		j.step(ctx, Step{Name: name, State: state, Line: note})
	}}
	if !j.looking() { // the Project's check or run is the one its page shows, and fits from
		w.Project = j.s.project.keep
	}
	if slices.ContainsFunc(j.tables, func(t forge.Table) bool { return t.Sync }) {
		w.Forges = j.forges
	}
	return w
}

// forges is the job's forge run.
func (j *syncJob) forges(ctx context.Context) error {
	see := func(e app.SyncEvent) {
		if e.What == "held" || e.What == "kept" { // how many: the creations a check counts, left for consent, or the issues kept off
			e.Line = e.Text(j.req.DryRun, "")
		}
		j.step(ctx, Step{Forge: e.Forge, Way: e.Way, What: e.What, Issue: e.Issue, Line: e.Line, Done: e.Done, Total: e.Total,
			Part: string(e.Part), Title: e.Name})
	}
	fs, err := j.b.OpenForges(ctx, j.tables)
	if err != nil {
		return err
	}
	got, err := j.b.SyncForges(ctx, app.Way(j.req.Way), app.ForgeRun{Forges: fs, AllowCreate: j.req.AllowCreate, DryRun: j.req.DryRun, Only: j.only, Issue: j.req.Issue, Sending: j.sending, See: see})
	j.rep = &report{Created: got.Created, Updated: got.Updated, Unchanged: got.Unchanged, Posted: got.Posted, Pushed: got.Pushed, Restored: got.Restored}
	return err
}

func (j *syncJob) do(ctx context.Context) (*report, error) {
	if j.req.Scope == "forges" {
		err := j.forges(ctx) // it sets the report
		return j.rep, err
	}
	err := j.b.SyncWhole(ctx, j.whole(ctx))
	return j.rep, err
}

// remoteReq: quiet is the page's fetch on open (GB-42): a bounded look
// with no prompt first, and the PRs are not read again
type remoteReq struct {
	Name   string `path:"name"`
	Action string `path:"action"`
	Quiet  bool   `query:"quiet"`
}

// remoteRes: a fetch answers what waits (issues, people, releases)
type remoteRes struct {
	Remote string `json:"remote"`
	Action string `json:"action"`
	Note   string `json:"note,omitempty"`
	*app.Waiting
}

func remote(ctx context.Context, r remoteReq) (remoteRes, error) {
	b := board(ctx)
	res := remoteRes{Remote: r.Name, Action: r.Action}
	var err error
	switch r.Action {
	case "fetch":
		fetch := b.Fetch
		if r.Quiet {
			fetch = b.FetchQuiet
		}
		var w app.Waiting
		w, err = fetch(ctx, r.Name)
		res.Waiting = &w
	case "pull":
		res.Note, err = b.Pull(ctx, r.Name)
	case "push":
		res.Note, err = b.Push(ctx, r.Name)
	default:
		return res, invalid("action", fmt.Errorf("%q: fetch, pull or push", r.Action))
	}
	if b.PRs != nil && r.Action != "push" && !(r.Quiet && r.Action == "fetch") {
		b.PRs.Stale() // the branches moved: each PR is read again
	}
	return res, err
}

// startOverReq is route 75: a board started over between this clone and
// a remote, settled from the page. take makes this clone's board the
// remote's (git board reset --hard <remote>). give makes the remote's
// board this clone's (git board push --prune). empty is the start-over's
// first step, before a give: it empties this clone's board (git board
// reset --hard). The remote must exist, and nothing is sent to it.
type startOverReq struct {
	Name string `path:"name"`
	Way  string `json:"way"`
}

// startOverRes is app.ResetReport: the refs deleted or moved, the bundle
// that keeps the old board, board.me unset, the publish guard's warning.
type startOverRes struct {
	Remote  string `json:"remote"`
	Way     string `json:"way"`
	Deleted int    `json:"deleted"`
	Backup  string `json:"backup,omitempty"`
	Me      bool   `json:"me"`
	Warn    string `json:"warn,omitempty"`
}

// startOver refuses while a sync runs, as a run does. The board then
// opens again on the refs as they are now, and the pages hear a config
// event.
// ponytail: a sync started between the look and the reset still meets
// ResetHard's own refusal (sync.Forget takes the sync's lock), not
// PushPrune's. Take the sync's lock here if a give races a run.
func (s *Server) startOver(ctx context.Context, r startOverReq) (startOverRes, error) {
	res := startOverRes{Remote: r.Name, Way: r.Way}
	if r.Way != "take" && r.Way != "give" && r.Way != "empty" {
		return res, invalid("way", fmt.Errorf("way %q: take (this clone takes the remote's board), give (the remote takes this clone's) or empty (this clone's board goes)", r.Way))
	}
	b := board(ctx)
	s.runMu.Lock()
	running := s.run != nil && s.run.State == "running"
	s.runMu.Unlock()
	if running || b.Syncing() {
		return res, &app.Error{Class: app.Busy, Err: errors.New("a sync runs: try again once it ends")}
	}
	start, remote := b.ResetHard, r.Name
	switch r.Way {
	case "give":
		start = b.PushPrune
	case "empty":
		names, err := b.Remotes(ctx)
		if err != nil {
			return res, err
		}
		if !slices.Contains(names, r.Name) {
			return res, fmt.Errorf("no remote %q", r.Name)
		}
		remote = ""
	}
	rep, err := start(ctx, remote)
	res.Deleted, res.Backup, res.Me, res.Warn = rep.Deleted, rep.Backup, rep.Me, rep.Warn
	if rep.Backup != "" || err == nil { // the refs moved: the board opens again on them
		if rerr := s.boards.reopen(ctx); rerr != nil {
			return res, cmpErr(err, rerr)
		}
		s.pulls.Stale()
		s.publish(ctx, Event{Kind: "config", By: clientOf(ctx)})
	}
	if err == nil { // the first open's refusal, if any, is settled
		s.firstMu.Lock()
		s.first = nil
		s.firstMu.Unlock()
	}
	if err != nil && rep.Backup != "" { // written before the failure: say where
		err = fmt.Errorf("%w (the old board is kept in %s)", err, rep.Backup)
	}
	return res, err
}

// addRemoteReq adds a git remote, from the Sync page: a name in the
// path, its URL in the body.
type addRemoteReq struct {
	Name string `path:"name"`
	URL  string `json:"url"`
}

// addRemote is the git remote the sync steps want, added from the web
// app. It answers 204: the page reads GET /api/sync again.
func (s *Server) addRemote(ctx context.Context, r addRemoteReq) (Reply, error) {
	if err := board(ctx).AddRemote(ctx, r.Name, strings.TrimSpace(r.URL)); err != nil {
		return Reply{}, on("url", err)
	}
	return Reply{Status: http.StatusNoContent}, nil
}

type numbersReq struct {
	Prefix string `json:"prefix"`
	Start  int    `json:"start"`
}

type numbersRes struct {
	Where    string `json:"where,omitempty"`
	Numbered int    `json:"numbered"`
}

// numbersNow is where the project's own numbers stand.
func numbersNow(ctx context.Context, _ none) (app.Numbers, error) { return board(ctx).Numbers(ctx) }

func numbers(ctx context.Context, r numbersReq) (numbersRes, error) {
	b := board(ctx)
	if r.Prefix != "" || r.Start != 0 {
		where, err := b.InitNumbers(ctx, r.Prefix, r.Start)
		return numbersRes{Where: where}, on("prefix", err)
	}
	n, err := b.Number(ctx)
	return numbersRes{Numbered: n}, err
}

type keptRes struct {
	Name    string `json:"name"`
	Where   string `json:"where"`
	Replica bool   `json:"replica"`
	Counter bool   `json:"counter"`
}

func datastore(ctx context.Context, _ none) (keptRes, error) {
	b := board(ctx)
	k, err := app.Datastore(ctx, b.Dir)
	return keptRes{Name: b.DatastoreName(), Where: k.Where, Replica: k.Replica, Counter: k.Counter}, err
}

type copyReq struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type copiedRes struct {
	To       string `json:"to"`
	Entities int    `json:"entities"`
	Counter  bool   `json:"counter"`
}

func copyDatastore(ctx context.Context, r copyReq) (copiedRes, error) {
	c, err := app.CopyDatastore(ctx, board(ctx).Dir, r.From, r.To)
	return copiedRes{To: c.To, Entities: c.Entities, Counter: c.Counter}, on("to", err)
}

// putDatastoreReq is the datastore this clone keeps its board in, as
// board.datastore in its own git config: "" or "git" for git, else the
// value, a postgres:// URL or markdown:<dir>. A loopback request alone:
// a URL can hold a password, and the key is the clone's own.
type putDatastoreReq struct {
	Value string `json:"value"`
}

// putDatastore is route 28: the datastore choice, made from the web app.
// The value is opened first, so a name no datastore understands is
// refused and the clone's board still opens; the board then opens again,
// and the pages hear a config event. No restart, no terminal.
func (s *Server) putDatastore(ctx context.Context, r putDatastoreReq) (keptRes, error) {
	if err := board(ctx).SetDatastore(ctx, strings.TrimSpace(r.Value)); err != nil {
		return keptRes{}, on("value", err)
	}
	if err := s.boards.reopen(ctx); err != nil {
		return keptRes{}, err
	}
	s.publish(ctx, Event{Kind: "config", By: clientOf(ctx)})
	h := s.boards.get()
	defer s.boards.release(h)
	return datastore(context.WithValue(ctx, boardKey{}, s.as(ctx, h.b)), none{})
}

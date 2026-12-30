package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/guilbep/git-board/conf"
	"github.com/guilbep/git-board/domain/cycle"
	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/domain/people"
	"github.com/guilbep/git-board/domain/releases/proof"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/kernel"
	"github.com/guilbep/git-board/obs"
	"github.com/guilbep/git-board/store/pg"
)

// Which private place the project's machines share their security findings
// in, whether it is private, and the exchange with it.

// Security is the [security] table.
type Security struct {
	// Findings is the place: the address of a git repository or of a
	// PostgreSQL database, with no login in it.
	Findings string `toml:"findings"`
	// Private is a person's word that the place is private, for one that
	// git-board can't ask.
	Private bool `toml:"findings-private"`
}

// FindingsEnv names the place for one machine, over the clone's git config
// (FindingsKey); of a database it is the whole URL, with its login.
const (
	FindingsEnv = "GIT_BOARD_FINDINGS"
	FindingsKey = "board.findings"
)

func declareSecurity(f *conf.File) *conf.Handle[Security] {
	return conf.Declare(f, conf.Table[Security]{Name: "security", Check: func(s *Security) error { return goodAddress(s.Findings) }})
}

// goodAddress takes the address of a repository over HTTPS or SSH, a folder's
// or a PostgreSQL database's, with no login in it: the file is for everyone
// who reads the project. SSH's user is no login. Nothing else goes: git knows
// addresses that run a command, and some send without encryption.
func goodAddress(address string) error {
	if !strings.Contains(address, "://") {
		scp := scpAddress.MatchString(address)
		if address == "" || scp || filepath.IsAbs(address) && !strings.Contains(address, "::") {
			return nil
		}
		return errors.New("findings is no address of a git repository (https://, ssh://, git@host:path) or of a PostgreSQL database")
	}
	u, err := url.Parse(address)
	if err != nil {
		return errors.New("findings is not an address that reads") // the error would show it
	}
	_, password := u.User.Password()
	switch {
	case u.User != nil && (u.Scheme != "ssh" || password):
		return fmt.Errorf("findings has a login in it: write the address alone. A repository takes git's own login, a database the whole URL in %s, or in git config %s", FindingsEnv, FindingsKey)
	case u.Host == "" || strings.HasPrefix(u.Host, "-"),
		!slices.Contains([]string{"https", "ssh", "postgres", "postgresql"}, u.Scheme):
		return errors.New("findings is https:// or ssh:// for a git repository, postgres:// for a database")
	}
	return nil
}

// CheckFindings takes a machine's own value of the place (FindingsKey): of a
// database the whole URL, with its login.
func CheckFindings(v string) error {
	if pg.IsURL(v) {
		if _, err := pg.Address(v); err != nil {
			return errors.New(pg.Redact(err.Error()))
		}
		return nil
	}
	return goodAddress(v)
}

// FindingsSetup is the private place in the project's settings: what this
// checkout's file says, and what counts, which the base branch says.
type FindingsSetup struct {
	Findings string         `json:"findings"`
	Private  bool           `json:"private"`
	Asked    bool           `json:"asked"` // its forge says who reads it: nobody's word is needed
	Counts   *FindingsPlace `json:"counts,omitempty"`
}

func (b *Board) findingsSetup(ctx context.Context) (*FindingsSetup, error) {
	if !b.Config.Cycle.Stages(nil).Lists(cycle.Security) {
		return nil, nil
	}
	s := &FindingsSetup{Findings: b.Config.Security.Findings, Private: b.Config.Security.Private}
	t, _ := forge.FromRemote(s.Findings)
	s.Asked = t.Kind != ""
	var err error
	s.Counts, _, err = b.placeNow(ctx)
	return s, err
}

// SetFindings writes the place in .git-board.toml; no address takes it out.
func (b *Board) SetFindings(address string, private bool) error {
	address = strings.TrimSpace(address)
	if err := goodAddress(address); err != nil {
		return usagef("%v", err)
	}
	_, v, err := ConfigText(b.Dir)
	if err != nil {
		return err
	}
	set := map[string]any{"security.findings": nil, "security.findings-private": nil}
	if address != "" {
		set["security.findings"] = address
		if private {
			set["security.findings-private"] = true
		}
	}
	_, err = SetConfigKeys(b.Dir, set, v, false)
	return err
}

var scpAddress = regexp.MustCompile(`^[A-Za-z0-9._]+@[A-Za-z0-9][A-Za-z0-9.-]*:[^:]+$`)

// placeSet is the place as the settings name it; no address, no place.
type placeSet struct {
	address, login string
	private        bool
}

// findingsPlace reads the setting: the base branch's file as origin has it,
// never the files checked out, as a branch could send the findings to
// someone else's place. The machine's own setting gives the login, or the
// place when the file names none.
func (b *Board) findingsPlace(ctx context.Context) (placeSet, error) {
	if b.place.off {
		return placeSet{}, nil
	}
	var file Security
	if b.inGit() || b.Dir != "" {
		base := b.BaseRef(ctx, b.Config.Branches.Base)
		if data, err := proof.Show(ctx, b.Dir, base, conf.FileName); err == nil && data != nil {
			f, err := conf.Parse(conf.FileName, data)
			if err == nil {
				var probs []conf.Problem
				if file, probs = declareSecurity(f).Get(); len(probs) > 0 {
					err = probs[0]
				}
			}
			if err != nil {
				return placeSet{}, fmt.Errorf("%s on %s: %w", conf.FileName, base, err)
			}
		}
	}
	own := os.Getenv(FindingsEnv)
	if own == "" {
		out, _ := gitRun(ctx, b.Dir, "config", "--local", "--get", FindingsKey) // unset is no error
		own = strings.TrimSpace(out)
	}
	if file.Findings == "" && own == "" {
		return placeSet{}, nil
	}
	s := placeSet{address: file.Findings, private: file.Private}
	bare := own
	if pg.IsURL(own) {
		where, err := pg.Address(own)
		if err != nil {
			return s, fmt.Errorf("%s does not read: %s", FindingsEnv, pg.Redact(err.Error()))
		}
		bare, s.login = where, own
	} else if err := goodAddress(own); err != nil {
		return s, err
	}
	if s.address == "" {
		s.address = bare
		out, _ := gitRun(ctx, b.Dir, "config", "--local", "--type=bool", "--get", FindingsKey+"-private")
		s.private = strings.TrimSpace(out) == "true"
		return s, nil
	}
	if pg.IsURL(s.address) {
		where, err := pg.Address(s.address)
		if err != nil {
			return s, fmt.Errorf("findings does not read: %s", pg.Redact(err.Error()))
		}
		s.address = where
	}
	if own != "" && bare != s.address {
		return s, fmt.Errorf("%s, or git config %s, names another place than %s on the base branch: they must be the same", FindingsEnv, FindingsKey, conf.FileName)
	}
	return s, nil
}

// wordOnly says that a person's word alone says that the place is private.
func (s placeSet) wordOnly() bool {
	f, _ := forge.FromRemote(s.address)
	return s.private && f.Kind == ""
}

// name is the place as a person knows it.
func (s placeSet) name() string {
	if f, _ := forge.FromRemote(s.address); f.Kind != "" {
		return f.Project
	}
	return NoCredentials(s.address)
}

// whyNotSend says why no finding may go to the place, "" when it is
// private: its forge says so, now, or a person's word in the settings for a
// place that is no forge's.
func (b *Board) whyNotSend(ctx context.Context, s placeSet, p findingPlace) string {
	var hosts []string // those that git-board can't ask
	if p.remote == "" {
		if why := pg.Exposed(cmp.Or(s.login, s.address)); why != "" {
			return why
		}
		hosts = append(hosts, s.name())
	} else {
		urls := []string{s.address}
		// as git goes there: an insteadOf of the machine can change it
		for _, push := range [][]string{{"--push"}, nil} {
			out, err := gitRun(ctx, b.Dir, append([]string{"--git-dir", p.gitDir, "remote", "get-url", "--all"}, append(push, p.remote)...)...)
			if err != nil {
				return "git does not say where it is"
			}
			urls = append(urls, strings.Fields(out)...)
		}
		slices.Sort(urls)
		var asked []forge.Table
		for _, u := range slices.Compact(urls) {
			t, _ := forge.FromRemote(u)
			if port, named := b.portOf(u); port && t.Kind != "" {
				if named == "" {
					t.Kind = ""
				} else {
					t.Host = named
				}
			}
			if t.Kind == "" {
				hosts = append(hosts, NoCredentials(u))
				continue
			}
			if slices.ContainsFunc(asked, func(o forge.Table) bool { return sameProject(o, t) }) {
				continue
			}
			asked = append(asked, t)
			if why := (boardPlace{s.name(), t}).why(ctx, OpenForge); why != "" {
				return why
			}
		}
	}
	if len(hosts) > 0 && !s.private {
		return fmt.Sprintf("nobody said that %s is private, and git-board can't ask it: findings-private = true in [security] says so", hosts[0])
	}
	return ""
}

// The waits for the place: after a finding is kept, and before an answer.
var (
	placeSendWait = 5 * time.Second
	placeReadWait = 3 * time.Second
	placeSyncWait = time.Minute
)

// placeAgain is how long an answer goes without asking the place again.
const placeAgain = 30 * time.Second

// FindingsPlace is the private place, as the surfaces show it.
type FindingsPlace struct {
	Name   string    `json:"name"`
	ReadAt time.Time `json:"read_at,omitzero"` // when it was last read whole
	// Word is true when a person's word alone says that it is private.
	Word bool `json:"word,omitempty"`
	// Problem says why it could not be read or written the last time.
	Problem string `json:"problem,omitempty"`
}

func (p *FindingsPlace) wordOnly() string {
	return "The settings say that " + p.Name + " is private. git-board can't check it."
}

// placeKept is the setting as it was read a moment ago: a page reads it with
// each issue, and it costs a few git processes. What sends reads it anew.
type placeKept struct {
	off   bool // a server with logins: no project's file makes it call an address
	mu    sync.Mutex
	at    time.Time
	set   placeSet
	err   error
	asked time.Time // SyncPlace
}

const placeSettingFor = 10 * time.Second

func (b *Board) placeSetting(ctx context.Context) (placeSet, error) {
	k := &b.place
	k.mu.Lock()
	defer k.mu.Unlock()
	if time.Since(k.at) >= placeSettingFor {
		k.set, k.err = b.findingsPlace(ctx)
		if ctx.Err() != nil {
			return k.set, k.err
		}
		k.at = time.Now()
	}
	return k.set, k.err
}

// placeNow is the place as this clone last met it, and which entries it
// has: no network. nil without one.
func (b *Board) placeNow(ctx context.Context) (*FindingsPlace, placeNote, error) {
	if elsewhere(ctx) || !b.CycleOn() {
		return nil, placeNote{}, nil
	}
	set, err := b.placeSetting(ctx)
	if err != nil {
		return &FindingsPlace{Problem: err.Error()}, placeNote{}, nil
	}
	if set.address == "" {
		return nil, placeNote{}, nil
	}
	n, err := b.securityFolder().note(set.address)
	return &FindingsPlace{Name: set.name(), Word: set.wordOnly(), ReadAt: n.ReadAt, Problem: n.Problem}, n, err
}

// WhereItIs says who sees a finding that is not in the board.
func (v CycleView) WhereItIs(shared bool) string {
	switch {
	case v.Place == nil:
		return "Only in this clone. Your team does not see it."
	case shared:
		return "In the private place " + v.Place.Name + ". Who can read it sees this."
	}
	return "Only in this clone until the private place answers."
}

// has says the place has the entry.
func (n placeNote) has(issue, id string) bool { return slices.Contains(n.Issues[issue].Seen, id) }

// ReadPlace brings what the other machines found, before an answer: it asks
// nothing when the place was asked a moment ago, and what goes wrong is told
// by the answer (FindingsPlace.Problem).
func (b *Board) ReadPlace(ctx context.Context) {
	if place, n, err := b.placeNow(ctx); place == nil || err != nil || time.Since(n.TriedAt) < placeAgain {
		return
	}
	_, _ = b.shareFindings(ctx, "", placeReadWait)
}

// placeEach is how often a server that shows a page asks the place.
const placeEach = time.Minute

// SyncPlace is an exchange in the background, once in placeEach: what comes
// is told by the clone's own files, which the server watches.
func (b *Board) SyncPlace(ctx context.Context) {
	b.place.mu.Lock()
	due := time.Since(b.place.asked) >= placeEach
	if due {
		b.place.asked = time.Now()
	}
	b.place.mu.Unlock()
	if !due {
		return
	}
	if place, n, err := b.placeNow(ctx); place == nil || err != nil || time.Since(n.TriedAt) < placeEach {
		return
	}
	_, _ = b.shareFindings(ctx, "", placeSyncWait)
}

// placeAsked is for what can't be undone, a merge or a publish: the place
// must answer, as nobody else knows if a high finding is open.
func (b *Board) placeAsked(ctx context.Context, issue string) error {
	place, err := b.shareFindings(ctx, issue, placeSendWait)
	if err == nil {
		return nil
	}
	if elsewhere(ctx) { // what is kept here is not told
		return errUnproven("waits for the security step")
	}
	last := ""
	if place != nil {
		if _, n, err := b.placeNow(ctx); err == nil && !n.ReadAt.IsZero() {
			last = " Last read: " + n.ReadAt.Local().Format("2006-01-02 15:04") + "."
		}
	}
	return errUnproven("waits: %s. So nobody knows if a high finding is open.%s", strings.TrimSuffix(err.Error(), "."), last)
}

// shareFindings brings this clone's findings and the place's to the same,
// for one issue or all with "". No place is no error: the answer is nil. An
// error says why something of it did not happen; the findings kept here stay
// as they are.
func (b *Board) shareFindings(ctx context.Context, issue string, wait time.Duration) (place *FindingsPlace, err error) {
	if !b.CycleOn() || b.readOnly {
		return nil, nil
	}
	set, err := b.findingsPlace(ctx)
	if err != nil || set.address == "" {
		return nil, err
	}
	files := b.securityFolder()
	place = &FindingsPlace{Name: set.name(), Word: set.wordOnly()}
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	ctx, end := obs.Start(ctx, "the private place")
	defer func() {
		if err != nil {
			why := err
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				why = errors.New("it did not answer in time")
			}
			place.Problem = inWords(why)
			err = errPlace{fmt.Errorf("the private place %s does not work: %s", place.Name, place.Problem)}
		}
		end(err)
		// told by its own words, whatever the end of the wait cut
		_ = files.tried(context.WithoutCancel(ctx), set.address, place.Problem)
	}()
	p, err := files.openPlace(ctx, set.address, set.login)
	if err != nil {
		return place, err
	}
	defer p.store.Close()
	why := b.whyNotSend(ctx, set, p)
	x := findingExchange{files: files, place: p, issues: b.issueIDs, published: b.isPublished(), noSend: why != ""}
	_, err = x.run(ctx, issue)
	if err == nil && why != "" {
		err = errors.New(why)
	}
	return place, err
}

// inWords is why the place failed, for a person: git's own words only where
// none of ours says the same.
func inWords(err error) string {
	text := err.Error()
	has := func(words ...string) bool {
		return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(text, w) })
	}
	switch {
	case has("git push") && has("denied", "403", "not allowed", "hook declined", "protected"):
		return "this machine may not write to it"
	case has("could not read Username", "Authentication failed", "Permission denied", "terminal prompts disabled"):
		return "git has no login for it on this machine"
	case has("Could not resolve host", "Connection refused", "Connection timed out", "Failed to connect", "Network is unreachable"):
		return "no connection to it"
	case has("not appear to be a git repository", "Repository not found", "not found", "Could not read from remote repository"):
		return "there is no such repository, or this machine may not read it"
	}
	return PlainLine(NoCredentials(pg.Redact(text)))
}

// errPlace is a private place that does not answer, or may not be sent to.
type errPlace struct{ error }

func (e errPlace) Unwrap() error { return e.error }

func (b *Board) issueIDs(ctx context.Context) (map[string]bool, error) {
	heads, err := b.Kernel.Store().Heads(ctx, "issue")
	out := make(map[string]bool, len(heads))
	for _, h := range heads {
		out[h.ID] = true
	}
	return out, err
}

// isPublished says that the board has an entry as a comment, reading each
// issue once.
func (b *Board) isPublished() func(context.Context, string, findingEntry) (bool, error) {
	read := map[string]issues.Thread{}
	return func(ctx context.Context, issue string, e findingEntry) (bool, error) {
		th, ok := read[issue]
		if !ok {
			var err error
			if th, err = b.Issues.Show(ctx, issue); err != nil && !errors.Is(err, kernel.ErrNotFound) {
				return false, err
			}
			read[issue] = th
		}
		c := issues.Event{ID: e.ID, Author: people.Who{ID: e.Author}, Body: e.Body, Meta: e.Meta}
		return slices.ContainsFunc(th.Events, func(o issues.Event) bool { return cycle.SamePublished(o, c) }), nil
	}
}

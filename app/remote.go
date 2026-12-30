package app

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"slices"
	"strings"
	gosync "sync"
	"time"

	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/domain/issues/issuesync"
	"github.com/guilbep/git-board/domain/releases"
	"github.com/guilbep/git-board/domain/releases/proof"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/github"
	"github.com/guilbep/git-board/kernel"
	"github.com/guilbep/git-board/store/git"
	bsync "github.com/guilbep/git-board/sync"
)

// A git remote's board: fetch, pull and push (storage.md, Fetch and
// push), as v1's git board fetch, pull and push.
// From origin, a pull takes the numbers and a push numbers what origin
// then has (origin.go).
// Between two boards that started over apart, both refuse (reset.go).

// remoteOf is the board's git store, refusing another datastore and a
// remote the repository doesn't have.
func (b *Board) remoteOf(ctx context.Context, what, remote string) (*git.Store, error) {
	g, ok := b.Kernel.Store().(*git.Store)
	if !ok {
		return nil, missing(what + " needs a board kept in git; this board is kept in " + b.DatastoreName())
	}
	out, err := gitRun(ctx, b.Dir, "remote")
	if err != nil {
		return nil, err
	}
	if !slices.Contains(strings.Fields(out), remote) {
		return nil, fmt.Errorf("no remote %q", remote)
	}
	return g, nil
}

// AddRemote adds a git remote to the clone, as `git remote add` does:
// a name, origin most of the time, and its URL. A name the clone has
// already is refused, and a URL with a space in it too.
func (b *Board) AddRemote(ctx context.Context, name, url string) error {
	if name == "" || url == "" {
		return usage(fmt.Errorf("a remote is a name and its URL: %q %q", name, url))
	}
	if strings.ContainsAny(name+url, " \t\r\n") {
		return usage(fmt.Errorf("a remote's name and URL hold no spaces: %q %q", name, url))
	}
	out, err := gitRun(ctx, b.Dir, "remote")
	if err != nil {
		return err
	}
	if slices.Contains(strings.Fields(out), name) {
		return usage(fmt.Errorf("remote %q is there already", name))
	}
	_, err = gitRun(ctx, b.Dir, "remote", "add", name, url)
	return err
}

// Ahead is what a pull would receive and a push would send, of one kind.
type Ahead struct {
	Receive int `json:"receive"`
	Send    int `json:"send"`
}

// Waiting is what waits between this clone and a remote, by kind.
type Waiting struct {
	Issues   Ahead `json:"issues"`
	People   Ahead `json:"people"`
	Releases Ahead `json:"releases"`
}

// Fetch brings the remote's board to its copies here, and says what a
// pull receives and a push sends, of issues, people and release
// records. Nothing of this clone's board changes. Between two boards
// that started over apart it refuses as Pull does: its counts mean
// nothing then.
func (b *Board) Fetch(ctx context.Context, remote string) (w Waiting, err error) {
	g, err := b.remoteOf(ctx, "fetching the board from a remote", remote)
	if err != nil {
		return w, err
	}
	ctx = exchanging(ctx)
	if err := b.resetGuard(ctx, remote, false); err != nil { // it fetched the board
		return w, err
	}
	for _, k := range []struct {
		a    *Ahead
		kind string
	}{{&w.Issues, "issue"}, {&w.People, "person"}, {&w.Releases, releases.Kind.Name()}} {
		if k.a.Receive, k.a.Send, err = g.Ahead(ctx, remote, k.kind); err != nil {
			return w, err
		}
	}
	return w, nil
}

// FetchQuiet is Fetch for the page's open (GB-42): a look at the remote
// first, bounded and with no prompt (remoteHasBoard), so a remote that
// does not answer, or asks for a password, fails at once.
// ponytail: the fetch itself runs as Fetch's, unbounded. The look proved
// the remote answers without a prompt, which covers the common cases.
// Bound the fetch too if a remote answers the look and then stalls.
func (b *Board) FetchQuiet(ctx context.Context, remote string) (Waiting, error) {
	if _, err := b.remoteOf(ctx, "fetching the board from a remote", remote); err != nil {
		return Waiting{}, err
	}
	if _, err := remoteHasBoard(ctx, b.Dir, remote); err != nil {
		return Waiting{}, err
	}
	return b.Fetch(ctx, remote)
}

// Pull fetches the remote's board, then merges it into this clone's,
// every clone's operations kept; from origin, it takes the numbers too.
// It answers a note: the numbers it sent.
func (b *Board) Pull(ctx context.Context, remote string) (string, error) {
	return b.pull(ctx, remote, false)
}

// pull is Pull; with receive, it sends the remote nothing, the numbers
// neither.
func (b *Board) pull(ctx context.Context, remote string, receive bool) (string, error) {
	g, err := b.remoteOf(ctx, "git board pull", remote)
	if err != nil {
		return "", err
	}
	ctx = exchanging(ctx)
	if err := b.resetGuard(ctx, remote, true); err != nil { // it fetched the board
		return "", err
	}
	if err := exchangeOf(ctx).broughtProofs(remote); err != nil {
		return "", err
	}
	if _, err := g.Merge(ctx, remote, Kinds...); err != nil {
		return "", err
	}
	if err := b.switched(ctx); err != nil {
		return "", err
	}
	return b.pullNumbers(ctx, remote, receive)
}

// Push pushes this clone's board to the remote, not forced: a remote that
// holds changes this clone doesn't have refuses it. On origin, it then
// numbers the issues origin has, and its note says how many.
func (b *Board) Push(ctx context.Context, remote string) (string, error) {
	g, err := b.remoteOf(ctx, "git board push", remote)
	if err != nil {
		return "", err
	}
	ctx = exchanging(ctx)
	if err := b.resetGuard(ctx, remote, true); err != nil {
		return "", err
	}
	warn, err := b.publishGuard(ctx, remote, true)
	if err != nil {
		return "", err
	}
	if note := b.pushWarns(ctx, g, remote); note != "" {
		warn = strings.TrimPrefix(warn+"; "+note, "; ")
	}
	if err := b.push(ctx, g, remote); err != nil {
		if originMoved(err) {
			return "", behind{remote}
		}
		return "", err
	}
	if note := b.pushProofs(ctx, remote); note != "" {
		warn = strings.TrimPrefix(warn+"; "+note, "; ")
	}
	if remote != NumbersRemote {
		return warn, nil
	}
	n, err := b.numberIssues(ctx, remote)
	note := ""
	switch {
	case err != nil:
		return warn, err
	case n == 1:
		note = "numbered 1 issue"
	case n > 1:
		note = fmt.Sprintf("numbered %d issues", n)
	}
	if warn != "" && note != "" {
		return warn + "; " + note, nil
	}
	return warn + note, nil
}

// behind is the push that the remote refused: it holds changes this clone
// doesn't have.
type behind struct{ remote string }

func (e behind) Error() string {
	return e.remote + " has changes this repository doesn't have: git board pull first"
}

// originMoved says that a push failed as another clone pushed: before it, or
// at the very same time.
func originMoved(err error) bool {
	return slices.ContainsFunc([]string{"non-fast-forward", "fetch first", "failed to update ref", "reference already exists", "cannot lock ref"},
		func(s string) bool { return strings.Contains(err.Error(), s) })
}

// pushTries is how often a sync pulls and pushes again when other clones
// push at the same time.
const pushTries = 5

// pushAfter is Push at the end of a sync: when another clone pushed since
// the pull, it pulls again and pushes again.
func (b *Board) pushAfter(ctx context.Context, remote string) (string, error) {
	for try := 1; ; try++ {
		note, err := b.Push(ctx, remote)
		if moved := (behind{}); !errors.As(err, &moved) || try == pushTries {
			return note, err
		}
		exchangeOf(ctx).forget(remote)
		if _, err := b.pull(ctx, remote, false); err != nil {
			return "", err
		}
	}
}

// fetchProofs fetches every writer's proofs on remote into
// refs/notes/remotes/<remote>/ci/* (ADR 0001, section 2). Nothing with
// the cycle off. A remote with none fetches none, and says nothing.
func (b *Board) fetchProofs(ctx context.Context, remote string) error {
	if !b.CycleOn() {
		return nil
	}
	if _, err := gitRun(ctx, b.Dir, "fetch", "--quiet", "--no-tags", remote, proof.FetchSpec(remote)); err != nil {
		return fmt.Errorf("fetching the proofs from %s: %w", remote, err)
	}
	return nil
}

// pushProofs pushes this clone's own proofs, refs/notes/ci/<writer>, to
// remote, never forced. Push calls it past its guards, the reset mark's
// and the publish guard. A push that doesn't fast-forward, or fails, is
// its note: the board was pushed, and the proofs go with the next sync.
// Nothing with the cycle off or no proof written here.
func (b *Board) pushProofs(ctx context.Context, remote string) (note string) {
	if !b.CycleOn() {
		return ""
	}
	writer := b.GitConfig(ctx, "git-board.writer")
	if writer == "" {
		return ""
	}
	if _, err := gitRun(ctx, b.Dir, "rev-parse", "--verify", "--quiet", proof.Ref(writer)); err != nil {
		return ""
	}
	if _, err := gitRun(ctx, b.Dir, "push", "--quiet", remote, proof.PushSpec(writer)); err != nil {
		if strings.Contains(err.Error(), "rejected") {
			return fmt.Sprintf("proofs not pushed: %s's %s has lines this clone doesn't have, and it is never forced", remote, proof.Ref(writer))
		}
		return "proofs not pushed: " + NoCredentials(err.Error())
	}
	return ""
}

// pushOwnProofs is pushProofs to origin after a run, on one line: no
// origin is a note too. 15 s at most: the verdict waits for it.
func (b *Board) pushOwnProofs(ctx context.Context) string {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if out, err := gitRun(ctx, b.Dir, "remote"); err != nil || !slices.Contains(strings.Fields(out), "origin") {
		return "proofs not pushed: no remote origin"
	}
	return strings.Join(strings.Fields(b.pushProofs(ctx, "origin")), " ")
}

// publishGuard refuses a push of the board to remote that would publish
// what came from a forge that isn't public (sync.md, Nothing private
// published): the remote's forge, found from its URLs, is public or
// internal, and an operation's origin names a project that isn't public,
// or isn't configured; the remote's own project doesn't count.
// publish-private lifts it. A board with no sync
// entity holds nothing of a forge: no check. A local path is allowed; a
// host that names no forge too, warn saying so; a forge whose visibility
// can't be read is refused. issues false is the releases' push
// (Book.Push): the records alone are sent, so they alone are checked.
func (b *Board) publishGuard(ctx context.Context, remote string, issues bool) (warn string, err error) {
	if b.Config.Forges.PublishPrivate {
		return "", nil
	}
	synced, err := b.Kernel.Store().Heads(ctx, bsync.Kind.Name())
	if err != nil {
		return "", err
	}
	recorded, err := b.Kernel.Store().Heads(ctx, releases.Kind.Name())
	if err != nil || (!issues || len(synced) == 0) && len(recorded) == 0 {
		return "", err
	}
	goes := b.pushPlaces(ctx, remote)
	if len(goes.odd) > 0 {
		warn = "pushed to a host that names no forge, its visibility unread: " + strings.Join(goes.odd, "; ")
	}
	var origins, public map[string]bool
	for _, t := range goes.forges {
		f, err := OpenForge(ctx, t)
		var vis forge.Visibility
		if err == nil {
			vis, err = f.Visibility(ctx)
		}
		if err != nil && (errors.Is(err, forge.ErrNoToken) || github.Refused(err)) {
			return "", fmt.Errorf("pushing the board to %s: %s/%s's visibility can't be read (%w): %s refused the token, or none was found: Settings › Sync › Tokens says which token is used", remote, t.Host, t.Project, err, t.Host)
		}
		if err != nil {
			return "", fmt.Errorf("pushing the board to %s: %s/%s's visibility can't be read (%w), and the board holds what forges synced: set publish-private under [forges] in .git-board.toml to push it anyway", remote, t.Host, t.Project, err)
		}
		if vis == forge.Private {
			continue
		}
		if origins == nil {
			if origins, err = b.originForges(ctx, issues); err != nil {
				return "", err
			}
			public = b.publicForges(ctx)
		}
		// the remote's own project's issues go back where they came from,
		// to the same audience: they don't count
		isPublic := func(key string) bool { return public[key] || key == f.Key() }
		for key := range origins {
			if issuesync.Blocked(vis, false, isPublic, &kernel.Origin{Forge: key}) {
				return "", fmt.Errorf("pushing the board to %s: %s/%s is %s, and the board holds what %s, which isn't public, synced; nothing private is published: set publish-private under [forges] in .git-board.toml to push it anyway", remote, t.Host, t.Project, vis, key)
			}
		}
	}
	return warn, nil
}

// pushGoes is where a push to a remote goes, every URL of it told: none is
// left out in silence, as the place left out is the one to tell a person.
type pushGoes struct {
	forges  []forge.Table
	folders []string // paths and file:// URLs: who reads them, no one can say
	odd     []string // the URLs that name no forge, and why
	ports   []string // the URLs whose port no forge of the settings names: another server than the one asked may answer there
}

// pushPlaces are where a push to remote goes, by every push URL: as
// resolved (insteadOf, pushInsteadOf) and as written, so that an alias is
// checked both ways, failing closed; the fetch URL only with no pushurl.
func (b *Board) pushPlaces(ctx context.Context, remote string) pushGoes {
	read := func(args ...string) []string {
		out, _ := gitRun(ctx, b.Dir, args...) // no pushurl is no error of the push's
		return slices.DeleteFunc(strings.Split(out, "\n"), func(l string) bool { return strings.TrimSpace(l) == "" })
	}
	var g pushGoes
	resolved := read("remote", "get-url", "--push", "--all", remote)
	if len(resolved) == 0 {
		g.odd = append(g.odd, remote+": git does not say its URL")
	}
	written := read("config", "--get-all", "remote."+remote+".pushurl")
	if len(written) == 0 {
		written = read("config", "--get-all", "remote."+remote+".url")
	}
	var hosts []string
	for _, u := range append(resolved, written...) {
		f, skip := forge.FromRemote(u)
		port, on := b.portOf(u)
		switch {
		case f.Kind != "" && on != "":
			f.Name, f.Host = f.Kind, on
			if !slices.ContainsFunc(g.forges, func(t forge.Table) bool { return sameProject(t, f) }) {
				g.forges = append(g.forges, f)
			}
			continue
		case f.Kind != "" && port:
			g.ports = append(g.ports, NoCredentials(u))
		}
		switch {
		case f.Kind != "" || skip != "":
			hosts = append(hosts, NoCredentials(u))
		case strings.Contains(u, "://") && !strings.HasPrefix(u, "file://"):
			g.odd = append(g.odd, NoCredentials(u)+": not a URL git-board can read")
		case !slices.Contains(g.folders, u):
			g.folders = append(g.folders, u)
		}
	}
	found, skips := forge.Discover(hosts)
	g.forges = append(g.forges, found...)
	g.odd = append(g.odd, skips...)
	return g
}

// portOf says that a remote URL has a port that is not its scheme's own,
// and the host with it that a forge of the settings names, "" for none. An
// SSH port says nothing of the web's: a forge with that host names it.
func (b *Board) portOf(raw string) (port bool, named string) {
	u, err := url.Parse(raw)
	if err != nil || !strings.Contains(raw, "://") || u.Port() == "" || u.Port() == map[string]string{"https": "443", "ssh": "22"}[u.Scheme] {
		return false, ""
	}
	host := strings.ToLower(u.Hostname())
	if host == "ssh.github.com" || host == "altssh.gitlab.com" { // the forges' own SSH over 443
		return false, ""
	}
	for _, t := range b.Config.Forges.List {
		th := strings.ToLower(t.Host)
		bare, _, _ := strings.Cut(th, ":")
		if u.Scheme == "https" && th == host+":"+u.Port() || u.Scheme == "ssh" && bare == host {
			return true, th
		}
	}
	return true, ""
}

// remoteVisibility is who may read what a push to remote sends, the widest
// of its forges; "" when one doesn't say, or a URL of it names no forge,
// unless another is public: no place is wider.
func (b *Board) remoteVisibility(ctx context.Context, remote string) forge.Visibility {
	goes := b.pushPlaces(ctx, remote)
	widest, known := forge.Private, len(goes.forges) > 0 && len(goes.folders)+len(goes.odd)+len(goes.ports) == 0
	for _, t := range goes.forges {
		f, err := OpenForge(ctx, t)
		var vis forge.Visibility
		if err == nil {
			vis, err = f.Visibility(ctx)
		}
		switch {
		case err != nil:
			known = false
		case vis == forge.Public:
			return vis
		case width(vis) > width(widest):
			widest = vis
		}
	}
	if !known {
		return ""
	}
	return widest
}

// strayPushes are the git config keys that send a push to a place which is
// no named remote: a URL written there is in no remote's list.
func (b *Board) strayPushes(ctx context.Context, remotes []string) ([]string, error) {
	out, err := gitRun(ctx, b.Dir, "config", "-z", "--get-regexp", `^(remote\.pushdefault|branch\..*\.(pushremote|remote)|remotes\..*)$`)
	if ee := (*exec.ExitError)(nil); errors.As(err, &ee) && ee.ExitCode() == 1 {
		return nil, nil // none is set
	}
	if err != nil {
		return nil, err
	}
	var keys []string
	for entry := range strings.SplitSeq(strings.TrimSuffix(out, "\x00"), "\x00") {
		key, v, _ := strings.Cut(entry, "\n")
		names := []string{v}
		if strings.HasPrefix(key, "remotes.") { // a group of them
			names = strings.Fields(v)
		}
		if slices.ContainsFunc(names, func(n string) bool { return n != "" && n != "." && !slices.Contains(remotes, n) }) && !slices.Contains(keys, key) {
			keys = append(keys, key)
		}
	}
	return keys, nil
}

// originForges are the forges the board's releases' operations came
// from, and with withIssues its issues' too.
func (b *Board) originForges(ctx context.Context, withIssues bool) (map[string]bool, error) {
	var mu gosync.Mutex
	keys := map[string]bool{}
	var errs []error
	read := func(_ kernel.ID, log []kernel.Entry, err error) {
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			errs = append(errs, err)
			return
		}
		for _, e := range log {
			if e.Origin != nil {
				keys[e.Origin.Forge] = true
			}
		}
	}
	var err error
	if withIssues {
		err = issues.Kind.Logs(ctx, b.Kernel, read)
	}
	rerr := releases.Kind.Logs(ctx, b.Kernel, read)
	return keys, errors.Join(append(errs, err, rerr)...)
}

// publicForges are the keys of the configured forges read public: one
// that can't be opened or read counts as not public.
// ponytail: opens every configured forge on a push to a public remote; a
// key kept in the sync entity would spare the calls if that grows slow
func (b *Board) publicForges(ctx context.Context) map[string]bool {
	public := map[string]bool{}
	for _, t := range b.Config.Forges.List {
		f, err := OpenForge(ctx, t)
		if err != nil {
			continue
		}
		if vis, err := f.Visibility(ctx); err == nil && vis == forge.Public {
			public[f.Key()] = true
		}
	}
	return public
}

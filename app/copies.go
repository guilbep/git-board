package app

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/guilbep/git-board/conf"
	"github.com/guilbep/git-board/domain/releases/proof"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/store/pg"
)

// The copies (docs/spec/sync.md, Copies): the places beside origin that hold
// the whole project, its board and its code. Clones still meet at origin. A
// sync reads each copy after origin and writes it last, so what was sent to a
// copy while origin was down comes back by itself; when origin does not
// answer, the copies stand in for it.

// Copies is the [copies] table: the team's.
type Copies struct {
	// Places are addresses of git repositories, with no login in them.
	Places []string `toml:"places"`
}

// CopiesKey is the git config key, with a value each, of the copies of one
// clone alone: a disk, or a server that the team does not reach.
const CopiesKey = "board.copy"

func declareCopies(f *conf.File) *conf.Handle[Copies] {
	return conf.Declare(f, conf.Table[Copies]{Name: "copies", Check: func(c *Copies) error {
		for _, p := range c.Places {
			if err := goodCopy(p); err != nil {
				return err
			}
		}
		return nil
	}})
}

// goodCopy takes the address of a git repository, as the findings' place
// does, and no database's.
func goodCopy(address string) error {
	err := goodAddress(address)
	if u, uerr := url.Parse(address); uerr == nil && u.Scheme == "http" && u.User == nil && u.Host != "" && baseURL(forge.Table{Host: u.Host}) == "http://"+u.Host {
		err = goodAddress("https" + strings.TrimPrefix(address, "http")) // a forge on this computer: nothing leaves it
	}
	if address == "" || pg.IsURL(address) || err != nil {
		return fmt.Errorf("%s is no address of a git repository: https://, ssh://, git@host:path or a folder's whole path, with no login in it", cmp.Or(PlainLine(NoCredentials(address)), "the copy"))
	}
	return nil
}

// CopyPlace is one copy, as the surfaces show it.
type CopyPlace struct {
	Address string `json:"address"`
	Team    bool   `json:"team"` // the project's file names it, else this clone alone
	// Waits says that the file names it here, and not on the base branch yet:
	// no sync uses it.
	Waits bool `json:"waits,omitempty"`
	// Remote is the git remote for it, "" until a sync made one.
	Remote string `json:"remote,omitempty"`
	// SentAt is when a sync last left it with all that this clone had.
	SentAt  time.Time `json:"sent_at,omitzero"`
	Problem string    `json:"problem,omitempty"` // of the last sync with it
	// Soon says that this clone uses it, and the team once the file is on
	// the base branch.
	Soon bool `json:"soon,omitempty"`
	// Pull is the address of the pull request that offers it to the team.
	Pull string `json:"pull,omitempty"`
}

// copyNote is what the last sync kept of a copy, by its address.
type copyNote struct {
	SentAt  time.Time `json:"sent_at,omitzero"`
	Problem string    `json:"problem,omitempty"`
	Pull    string    `json:"pull,omitempty"`
}

// CopiesFile holds them, in the board's folder of the clone's git directory.
const CopiesFile = "copies.json"

func (b *Board) copiesFile() string { return filepath.Join(b.Kernel.Store().Folder(), CopiesFile) }

func (b *Board) copyNotes() map[string]copyNote {
	out := map[string]copyNote{}
	if data, err := os.ReadFile(b.copiesFile()); err == nil && json.Unmarshal(data, &out) != nil {
		return map[string]copyNote{}
	}
	return out
}

// Copies are the copies that a sync writes: those of the project's file as
// the base branch has it, never the files checked out, as a branch could send
// the project elsewhere; then this clone's own. origin is none.
func (b *Board) Copies(ctx context.Context) ([]CopyPlace, error) {
	out := []CopyPlace{}
	if !b.inGit() || b.place.off {
		return out, nil
	}
	remotes, err := b.remoteURLs(ctx)
	if err != nil {
		return nil, err
	}
	var team []string
	base := b.BaseRef(ctx, b.Config.Branches.Base)
	if data, err := proof.Show(ctx, b.Dir, base, conf.FileName); err == nil && data != nil {
		f, err := conf.Parse(conf.FileName, data)
		if err != nil {
			return nil, fmt.Errorf("%s on %s: %w", conf.FileName, base, err)
		}
		c, probs := declareCopies(f).Get()
		if len(probs) > 0 {
			return nil, fmt.Errorf("%s on %s: %w", conf.FileName, base, probs[0])
		}
		team = c.Places
	}
	own, _ := gitRun(ctx, b.Dir, "config", "--local", "--get-all", CopiesKey) // unset is no error
	notes := b.copyNotes()
	for i, address := range append(slices.Clone(team), strings.Split(own, "\n")...) {
		address = strings.TrimSpace(address)
		if address == "" || goodCopy(address) != nil || samePlace(address, remotes[BoardRemote]) ||
			slices.ContainsFunc(out, func(c CopyPlace) bool { return samePlace(address, c.Address) }) {
			continue
		}
		c := CopyPlace{Address: address, Team: i < len(team), SentAt: notes[address].SentAt, Problem: notes[address].Problem}
		if !c.Team {
			c.Pull = notes[address].Pull
		}
		for name, url := range remotes {
			if name != BoardRemote && samePlace(address, url) && (c.Remote == "" || name < c.Remote) {
				c.Remote = name
			}
		}
		out = append(out, c)
	}
	return out, nil
}

// ListCopies are Copies, and those that this checkout's file names and the
// base branch does not yet.
func (b *Board) ListCopies(ctx context.Context) ([]CopyPlace, error) {
	out, err := b.Copies(ctx)
	if err != nil || !b.inGit() || b.place.off {
		return out, err
	}
	for _, p := range b.Config.Copies.Places {
		if i := slices.IndexFunc(out, func(c CopyPlace) bool { return samePlace(p, c.Address) }); i < 0 {
			out = append(out, CopyPlace{Address: p, Team: true, Waits: true})
		} else {
			out[i].Soon = !out[i].Team
		}
	}
	return out, nil
}

// remoteURLs are the clone's remotes, as its config writes them.
func (b *Board) remoteURLs(ctx context.Context) (map[string]string, error) {
	out, err := gitRun(ctx, b.Dir, "config", "--get-regexp", `^remote\..*\.url$`)
	if ee := (*exec.ExitError)(nil); errors.As(err, &ee) && ee.ExitCode() == 1 {
		return map[string]string{}, nil // no remote
	}
	if err != nil {
		return nil, err
	}
	urls := map[string]string{}
	for line := range strings.Lines(out) {
		key, url, _ := strings.Cut(strings.TrimSpace(line), " ")
		name := strings.TrimSuffix(strings.TrimPrefix(key, "remote."), ".url")
		if _, ok := urls[name]; !ok {
			urls[name] = url
		}
	}
	return urls, nil
}

// samePlace says that two addresses are of one repository: one forge project,
// however it is reached, or the same text.
func samePlace(a, b string) bool {
	trim := func(s string) string { return strings.TrimSuffix(strings.TrimRight(NoCredentials(s), "/"), ".git") }
	if trim(a) == trim(b) {
		return true
	}
	x, _ := forge.FromRemote(a)
	y, _ := forge.FromRemote(b)
	return x.Kind != "" && y.Kind != "" && sameProject(x, y)
}

// AddCopy names a copy, of this clone, or with team in the project's file,
// which counts once it is on the base branch.
func (b *Board) AddCopy(ctx context.Context, address string, team bool) error {
	address = strings.TrimSpace(address)
	if err := goodCopy(address); err != nil {
		return usagef("%v", err)
	}
	if !b.inGit() {
		return missing("a copy needs a board kept in git; this board is kept in " + b.DatastoreName())
	}
	remotes, err := b.remoteURLs(ctx)
	if err != nil {
		return err
	}
	if samePlace(address, remotes[BoardRemote]) {
		return usagef("%s is origin itself: a copy is another place", address)
	}
	if team {
		places := b.Config.Copies.Places
		if slices.ContainsFunc(places, func(p string) bool { return samePlace(p, address) }) {
			return usagef("%s is a copy already", address)
		}
		return b.writeCopies(append(slices.Clone(places), address))
	}
	all, err := b.Copies(ctx)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(all, func(c CopyPlace) bool { return samePlace(c.Address, address) }) {
		return usagef("%s is a copy already", address)
	}
	_, err = gitRun(ctx, b.Dir, "config", "--local", "--add", CopiesKey, address)
	return err
}

func (b *Board) writeCopies(places []string) error {
	_, v, err := ConfigText(b.Dir)
	if err != nil {
		return err
	}
	set := map[string]any{"copies.places": nil}
	if len(places) > 0 {
		set["copies.places"] = places
	}
	_, err = SetConfigKeys(b.Dir, set, v, false)
	return err
}

// RemoveCopy forgets a copy. What the place holds stays there.
func (b *Board) RemoveCopy(ctx context.Context, address string) error {
	out, _ := gitRun(ctx, b.Dir, "config", "--local", "--get-all", CopiesKey)
	found := false
	for own := range strings.Lines(out) {
		if own = strings.TrimSpace(own); samePlace(own, address) {
			if _, err := gitRun(ctx, b.Dir, "config", "--local", "--fixed-value", "--unset-all", CopiesKey, own); err != nil {
				return err
			}
			found = true
		}
	}
	places := b.Config.Copies.Places
	left := slices.DeleteFunc(slices.Clone(places), func(p string) bool { return samePlace(p, address) })
	if len(left) < len(places) {
		found = true
		if err := b.writeCopies(left); err != nil {
			return err
		}
	}
	if !found {
		return usagef("%s is no copy of this project: git board copy lists them", PlainLine(NoCredentials(address)))
	}
	notes := b.copyNotes()
	had := len(notes)
	maps.DeleteFunc(notes, func(p string, _ copyNote) bool { return samePlace(p, address) })
	if len(notes) == had {
		return nil
	}
	return writeNote(b.copiesFile(), notes)
}

// copyRemote is the git remote of a copy, made when there is none: the board
// is read and sent by a remote's name. git fetch --all leaves it out.
func (b *Board) copyRemote(ctx context.Context, c *CopyPlace) error {
	if c.Remote != "" {
		return nil
	}
	have, err := b.Remotes(ctx)
	if err != nil {
		return err
	}
	name := "copy"
	for i := 2; slices.Contains(have, name); i++ {
		name = fmt.Sprintf("copy%d", i)
	}
	if err := b.AddRemote(ctx, name, c.Address); err != nil {
		return err
	}
	c.Remote = name
	_, err = gitRun(ctx, b.Dir, "config", "remote."+name+".skipFetchAll", "true")
	return err
}

// remoteRefs are the refs of a remote, asked with no prompt and within
// ProbeTimeout.
func remoteRefs(ctx context.Context, dir, remote string) (map[string]string, error) {
	ctx, cancel := context.WithTimeout(ctx, ProbeTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "ls-remote", "--refs", remote)
	cmd.Env = noPrompt()
	cmd.WaitDelay = time.Second
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, fmt.Errorf("no answer within %s", ProbeTimeout)
		}
		return nil, errors.New(PlainLine(NoCredentials(gitSaid(stderr.String(), err))))
	}
	refs := map[string]string{}
	for line := range strings.Lines(out.String()) {
		if h, name, ok := strings.Cut(strings.TrimSpace(line), "\t"); ok {
			refs[name] = h
		}
	}
	return refs, nil
}

// gitSaid is what git said first, else the error itself.
func gitSaid(said string, err error) string {
	for line := range strings.Lines(said) {
		if line = strings.TrimSpace(line); line != "" {
			return line
		}
	}
	return err.Error()
}

func hasBoard(refs map[string]string) bool {
	for name := range refs {
		if strings.HasPrefix(name, "refs/board/issue/") {
			return true
		}
	}
	return false
}

// copying is a sync's work with the copies.
type copying struct {
	b      *Board
	all    []CopyPlace
	refs   []map[string]string // what each has; nil: it does not answer
	down   string              // why origin does not answer, "" when it does
	forNow bool                // a check: nothing is written
}

// named are the copies' addresses, for a person to read.
func (c *copying) named() string {
	var out []string
	for _, p := range c.all {
		out = append(out, PlainLine(NoCredentials(p.Address)))
	}
	return strings.Join(out, ", ")
}

// errOriginDown is a push that waits: origin does not answer.
var errOriginDown = errors.New("origin does not answer, and gets it with the next sync")

// step is the sync's last one: the copies are left with all that is here.
func (c *copying) step(w Whole) (s stage) {
	s = stage{name: StepCopies, skip: "a check sends the copies nothing"}
	if w.Receive {
		s.skip = "only receiving"
	}
	if !w.DryRun && !w.Receive {
		s.do = func(ctx context.Context) (string, error) { return strings.Join(c.write(ctx), "; "), nil }
	}
	return s
}

// pullFirst is the sync's first step: origin's board, then what the copies
// have beside it. When origin does not answer and a copy does, the sync goes
// on from the copy. A board that origin refuses to merge still stops it.
func (c *copying) pullFirst(w Whole, origin func(context.Context) (string, error)) func(context.Context) (string, error) {
	return func(ctx context.Context) (string, error) {
		note, err := "", error(nil)
		if origin != nil {
			if note, err = origin(ctx); err != nil {
				if _, gone := remoteRefs(ctx, c.b.Dir, w.Remote); gone == nil {
					return note, err // it answers: something else is wrong
				} else {
					c.down = gone.Error()
				}
			}
		}
		c.read(ctx)
		if ctx.Err() != nil {
			return note, ctx.Err()
		}
		if c.down == "" {
			return note, nil
		}
		from := c.answered()
		if from == "" {
			return note, err
		}
		if c.forNow {
			return fmt.Sprintf("%s does not answer (%s): a sync takes the board from %s", w.Remote, c.down, from), nil
		}
		return fmt.Sprintf("%s does not answer (%s): the board is taken from %s", w.Remote, c.down, from), nil
	}
}

// read asks each copy what it has, and takes its board: what others sent
// there while origin was down.
func (c *copying) read(ctx context.Context) {
	c.refs = make([]map[string]string, len(c.all))
	for i := range c.all {
		p := &c.all[i]
		at := p.Remote
		if c.forNow {
			at = cmp.Or(at, p.Address)
		} else if err := c.b.copyRemote(ctx, p); err != nil {
			p.Problem = PlainLine(NoCredentials(err.Error()))
			continue
		} else {
			at = p.Remote
		}
		refs, err := remoteRefs(ctx, c.b.Dir, at)
		p.Problem = ""
		if err != nil {
			p.Problem = err.Error()
			continue
		}
		if c.refs[i] = refs; c.forNow || !hasBoard(refs) {
			continue
		}
		if _, err := c.b.pull(ctx, at, true); err != nil {
			p.Problem = PlainLine(NoCredentials(err.Error()))
			continue
		}
		c.takeNumbers(ctx, at)
	}
}

// takeNumbers takes a copy's counter when this clone's is behind it: the
// numbers that origin handed out before it went.
func (c *copying) takeNumbers(ctx context.Context, remote string) {
	theirs, err := c.b.remoteSeq(ctx, remote)
	if err != nil || theirs == "" {
		return
	}
	if ours, err := c.b.ref(ctx, seqRef); err == nil && ours != theirs && c.b.behind(ctx, ours, theirs) {
		_ = c.b.setSeq(ctx, theirs) // it comes with origin, or the next time
	}
}

// answered is the first copy whose board was read, "" for none.
func (c *copying) answered() string {
	for i, p := range c.all {
		if c.refs[i] != nil && p.Problem == "" && hasBoard(c.refs[i]) {
			return NoCredentials(p.Address)
		}
	}
	return ""
}

// write leaves each copy with the board and the code that this clone has. It
// answers a line for each; a copy that fails is a line, and no error of the
// sync: the next one goes on.
func (c *copying) write(ctx context.Context) (said []string) {
	notes := c.b.copyNotes()
	if c.down == "" { // what is new at origin goes to the copies too
		if has, err := c.b.hasRemote(ctx, BoardRemote); err == nil && has {
			_, _ = gitRun(ctx, c.b.Dir, "fetch", "--quiet", BoardRemote) // the branches as they are here, else
		}
	}
	keep := map[string]copyNote{}
	for i, p := range c.all {
		name, n := NoCredentials(p.Address), notes[p.Address]
		what, err := "", error(nil)
		if p.Problem != "" {
			err = errors.New(p.Problem)
		} else {
			what, err = c.b.fill(ctx, p.Remote, c.refs[i])
		}
		if n.Problem = ""; err != nil {
			n.Problem = cut(PlainLine(NoCredentials(err.Error())), 300)
			said = append(said, name+" is behind: "+n.Problem)
		} else {
			n.SentAt = time.Now().UTC().Truncate(time.Second)
			said = append(said, name+": "+what)
		}
		keep[p.Address] = n
	}
	if err := writeNote(c.b.copiesFile(), keep); err != nil {
		said = append(said, "noting the copies: "+err.Error())
	}
	return said
}

// fill sends a copy the board, its counter and the code.
func (b *Board) fill(ctx context.Context, remote string, theirs map[string]string) (string, error) {
	mark, err := b.ref(ctx, resetRef)
	if err != nil {
		return "", err
	}
	if _, err := b.publishGuard(ctx, remote, true); err != nil { // before the mark; Push asks again
		return "", err
	}
	if mark != "" && !hasBoard(theirs) && theirs[resetRef] == "" { // a new copy of a board that started over once
		if _, err := gitRun(ctx, b.Dir, "push", "--quiet", "--no-verify", remote, resetRef+":"+resetRef); err != nil {
			return "", err
		}
	}
	warn, err := b.Push(ctx, remote)
	if err != nil {
		return "", err
	}
	seq, err := b.ref(ctx, seqRef)
	if err != nil {
		return "", err
	}
	if seq != "" && seq != theirs[seqRef] && b.behind(ctx, theirs[seqRef], seq) {
		if _, err := gitRun(ctx, b.Dir, "push", "--quiet", "--no-verify", remote, seqRef+":"+seqRef); err != nil {
			return "", err
		}
	}
	said, err := b.copyCode(ctx, remote, theirs)
	if err != nil {
		return "", err
	}
	return strings.Join(slices.DeleteFunc([]string{"the board", said, warn}, func(s string) bool { return s == "" }), ", "), nil
}

// copyCode sends a copy the branches as origin has them, and the tags. None
// is forced and none is deleted: a branch that was rewritten at origin keeps
// its old commits there, and is told.
func (b *Board) copyCode(ctx context.Context, remote string, theirs map[string]string) (string, error) {
	out, err := gitRun(ctx, b.Dir, "for-each-ref", "--format=%(objectname) %(refname)%(if)%(symref)%(then) sym%(end)", "refs/remotes/"+BoardRemote+"/", "refs/tags/")
	if err != nil {
		return "", err
	}
	var specs, first []string
	branches, tags := 0, 0
	empty := true
	for name := range theirs {
		empty = empty && !strings.HasPrefix(name, "refs/heads/")
	}
	for line := range strings.Lines(out) {
		f := strings.Fields(line)
		if len(f) != 2 { // origin/HEAD names another
			continue
		}
		to := f[1]
		if branch, ok := strings.CutPrefix(to, "refs/remotes/"+BoardRemote+"/"); ok {
			to = "refs/heads/" + branch
		}
		if theirs[to] == f[0] {
			continue
		}
		if empty && to == "refs/heads/"+b.Config.Branches.Base { // a forge shows the first branch that it gets
			first = append(first, f[0]+":"+to)
			branches++
			continue
		}
		if specs = append(specs, f[0]+":"+to); strings.HasPrefix(to, "refs/tags/") {
			tags++
		} else {
			branches++
		}
	}
	if len(specs)+len(first) == 0 {
		return "", nil
	}
	if why := b.whyNoCode(ctx, remote); why != "" {
		return "not the code: " + why, nil
	}
	var kept []string
	groups := slices.Collect(slices.Chunk(specs, 200))
	if len(first) > 0 {
		groups = slices.Insert(groups, 0, first)
	}
	for _, some := range groups {
		out, err := b.pushSome(ctx, remote, some)
		for line := range strings.Lines(out) { // "!\t<from>:<to>\t[rejected] (non-fast-forward)"
			if f := strings.Split(strings.TrimSpace(line), "\t"); len(f) >= 3 && f[0] == "!" {
				if !strings.Contains(f[2], "rejected") {
					return "", errors.New(PlainLine(f[1] + " " + f[2]))
				}
				_, to, _ := strings.Cut(f[1], ":")
				kept = append(kept, strings.TrimPrefix(strings.TrimPrefix(to, "refs/heads/"), "refs/tags/"))
				err = nil
			}
		}
		if err != nil {
			return "", err
		}
	}
	said := fmt.Sprintf("%s and %s", count(branches, "branch", "branches"), count(tags, "tag", "tags"))
	if len(kept) > 0 {
		said += fmt.Sprintf(", %s kept as there: %s", count(len(kept), "of them", "of them"), cut(strings.Join(kept, ", "), 100))
	}
	return said, nil
}

// pushSome pushes refs, not forced, and answers git's word on each, also when
// one was refused.
func (b *Board) pushSome(ctx context.Context, remote string, specs []string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", b.Dir, "push", "--porcelain", "--progress", "--no-verify", remote}, specs...)...)
	cmd.Env = noPrompt()
	var out bytes.Buffer
	stderr := pushWords{see: seesPush(ctx)}
	cmd.Stdout, cmd.Stderr = &out, &stderr
	err := cmd.Run()
	stderr.end()
	if err != nil {
		err = errors.New(PlainLine(NoCredentials(gitSaid(stderr.said.String(), err))))
	}
	return out.String(), err
}

// whyNoCode says why the code may not go to a copy, "" when it may: more
// people read the copy than origin. A folder or a server of one's own is no
// forge to ask: the person named it.
func (b *Board) whyNoCode(ctx context.Context, remote string) string {
	if len(b.pushPlaces(ctx, remote).forges) == 0 {
		return ""
	}
	to := b.remoteVisibility(ctx, remote)
	if to == forge.Private {
		return ""
	}
	if from := b.remoteVisibility(ctx, BoardRemote); to != "" && from != "" && width(to) <= width(from) {
		return ""
	}
	if to == "" {
		return "nobody can say who reads the copy"
	}
	return fmt.Sprintf("the copy is %s, and %s is not known to be as open", to, BoardRemote)
}

// UseCopy makes a copy the main place: origin is its address from now on, and
// the place that was origin is a copy of this clone, so what it holds comes
// back when it answers again. It answers a note.
func (b *Board) UseCopy(ctx context.Context, address string) (string, error) {
	all, err := b.Copies(ctx)
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(all, func(c CopyPlace) bool { return samePlace(c.Address, address) })
	if i < 0 {
		return "", usagef("%s is no copy of this project: git board copy lists them", PlainLine(NoCredentials(address)))
	}
	c := all[i]
	refs, err := remoteRefs(ctx, b.Dir, c.Address)
	if err != nil {
		return "", fmt.Errorf("%s does not answer: %w", NoCredentials(c.Address), err)
	}
	if !hasBoard(refs) {
		return "", usagef("%s has no board yet: a sync sends it", NoCredentials(c.Address))
	}
	remotes, err := b.remoteURLs(ctx)
	if err != nil {
		return "", err
	}
	was, there := remotes[BoardRemote]
	if there {
		if _, err := gitRun(ctx, b.Dir, "remote", "set-url", BoardRemote, c.Address); err != nil {
			return "", err
		}
		if goodCopy(was) == nil {
			if _, err := gitRun(ctx, b.Dir, "config", "--local", "--add", CopiesKey, was); err != nil {
				return "", err
			}
		}
	} else if err := b.AddRemote(ctx, BoardRemote, c.Address); err != nil {
		return "", err
	}
	if !c.Team {
		_, _ = gitRun(ctx, b.Dir, "config", "--local", "--fixed-value", "--unset-all", CopiesKey, c.Address)
	}
	if strings.HasPrefix(c.Remote, "copy") { // git-board made it
		if _, err := gitRun(ctx, b.Dir, "remote", "remove", c.Remote); err != nil {
			return "", err
		}
	}
	if _, err := b.Pull(ctx, BoardRemote); err != nil {
		return "", err
	}
	if _, err := gitRun(ctx, b.Dir, "fetch", "--quiet", BoardRemote); err != nil {
		return "", err
	}
	note := "origin is " + NoCredentials(c.Address)
	if there && goodCopy(was) == nil {
		note += "; " + NoCredentials(was) + " is a copy now, and is brought up to date when it answers"
	}
	return note, nil
}

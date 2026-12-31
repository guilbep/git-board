package app

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/forge"
)

// A copy on another forge in one step (docs/spec/sync.md, Copies): its
// repository is made there, in the person's own account, and filled.

// NewCopy is a copy to make on the forge at Host.
type NewCopy struct {
	Host   string `json:"host"`
	Kind   string `json:"kind"` // "" where the host says it
	Name   string `json:"name"` // of the repository, "" for the project's own
	Public bool   `json:"public"`
	Team   bool   `json:"team"` // the project's file names it too
}

// CopyChoices are where a copy can be made with one press.
type CopyChoices struct {
	Name  string      `json:"name"`
	Open  bool        `json:"open"` // anyone reads origin: a copy may be public too
	Hosts []HostLogin `json:"hosts"`
}

// copyName is what a repository's name may be on each kind of forge.
var copyName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,99}$`)

// copyHosts are offered beside the forges of the settings.
var copyHosts = []HostLogin{{Host: "gitlab.com", Kind: "gitlab"}, {Host: "github.com", Kind: "github"}, {Host: "codeberg.org", Kind: "forgejo"}}

// WithCopyHosts adds them to those that are known.
func WithCopyHosts(known []HostLogin) []HostLogin {
	out := []HostLogin{}
	for _, l := range slices.Concat(known, copyHosts) {
		if l.Kind != "" && !slices.ContainsFunc(out, func(x HostLogin) bool { return strings.EqualFold(x.Host, l.Host) }) {
			out = append(out, l)
		}
	}
	return out
}

// CopyChoices asks each forge who you are there. Origin's own is none: a copy
// there goes down with it.
func (b *Board) CopyChoices(ctx context.Context) (CopyChoices, error) {
	out := CopyChoices{Hosts: []HostLogin{}}
	if !b.inGit() || b.place.off {
		return out, nil
	}
	remotes, err := b.remoteURLs(ctx)
	if err != nil {
		return out, err
	}
	out.Name = b.ownName(remotes[BoardRemote])
	at, _ := forge.FromRemote(remotes[BoardRemote])
	var known []HostLogin
	for _, f := range b.Config.Forges.List {
		known = append(known, HostLogin{Host: f.Host, Kind: f.Kind})
	}
	hosts := slices.DeleteFunc(WithCopyHosts(known), func(l HostLogin) bool { return strings.EqualFold(l.Host, at.Host) })
	var wg sync.WaitGroup
	wg.Go(func() { out.Hosts = LoginsAt(ctx, hosts) })
	wg.Go(func() { out.Open = remotes[BoardRemote] != "" && b.remoteVisibility(ctx, BoardRemote) == forge.Public })
	wg.Wait()
	return out, nil
}

// ownName is the project's name: origin's, else the folder's.
func (b *Board) ownName(origin string) string {
	name := strings.TrimSuffix(path.Base(strings.TrimRight(NoCredentials(origin), "/")), ".git")
	if i := strings.LastIndexByte(name, ':'); i >= 0 { // git@host:maps.git
		name = name[i+1:]
	}
	if origin == "" || !copyName.MatchString(name) {
		name = filepath.Base(b.Dir)
	}
	return name
}

// MakeCopy makes an empty repository on a forge and names it as a copy of this
// clone, and with Team of the project too. It answers its address. An empty
// one that has the name already is taken: an earlier press made it. One that
// holds something is not. FillCopies, or the next sync, fills it.
func (b *Board) MakeCopy(ctx context.Context, r NewCopy) (string, error) {
	if !b.inGit() {
		return "", missing("a copy needs a board kept in git; this board is kept in " + b.DatastoreName())
	}
	remotes, err := b.remoteURLs(ctx)
	if err != nil {
		return "", err
	}
	name := cmp.Or(strings.TrimSpace(r.Name), b.ownName(remotes[BoardRemote]))
	if !copyName.MatchString(name) || strings.HasSuffix(name, ".git") {
		return "", usagef("%s: a repository's name has letters, digits, - _ and . alone", PlainLine(name))
	}
	kind, err := OrganizationKind(r.Host, r.Kind)
	if err != nil {
		return "", err
	}
	if r.Public && b.remoteVisibility(ctx, BoardRemote) != forge.Public {
		return "", usagef("origin is not known to be public, so its copy is private")
	}
	at, err := OpenOrganization(ctx, issues.Place{Host: r.Host, Path: "-"}, kind)
	if err != nil {
		return "", err
	}
	made, err := at.o.Create(ctx, name, r.Public)
	taken := errors.Is(err, forge.ErrTaken)
	switch {
	case taken:
	case errors.Is(err, forge.ErrRefused) || errors.Is(err, forge.ErrNotFound):
		return "", fmt.Errorf("%s does not let this login make a repository: its token can lack the right (on GitLab the scopes api and write_repository, on Forgejo write:repository and write:user): %w", r.Host, err)
	case err != nil:
		return "", refusedLogin(err, r.Host)
	}
	if _, ok := issues.NewPlace(r.Host, made); !ok {
		return "", fmt.Errorf("%s named the repository %s: that is no address", r.Host, PlainLine(made))
	}
	address, has, err := b.reaches(ctx, r.Host, made)
	if err != nil {
		return "", err
	}
	known, err := b.Copies(ctx)
	if err != nil {
		return "", err
	}
	is := func(p string) bool { return samePlace(p, address) }
	own := slices.ContainsFunc(known, func(c CopyPlace) bool { return is(c.Address) })
	if taken && len(has) > 0 && !own {
		return "", usagef("%s/%s is there already and holds something. Choose another name, or add it by its address when it is a copy of this project", r.Host, made)
	}
	if !own {
		if err := b.AddCopy(ctx, address, false); err != nil {
			return "", err
		}
	}
	if r.Team {
		return address, b.TeamCopy(ctx, address)
	}
	return address, nil
}

// TeamCopy writes a copy in the project's file, when it is not there.
func (b *Board) TeamCopy(ctx context.Context, address string) error {
	if slices.ContainsFunc(b.Config.Copies.Places, func(p string) bool { return samePlace(p, address) }) {
		return nil
	}
	return b.AddCopy(ctx, address, true)
}

// reaches is the address by which git gets in at a forge's repository, with
// the login that it has, and what is there: over https, else by SSH.
func (b *Board) reaches(ctx context.Context, host, made string) (string, map[string]string, error) {
	https := CloneURL(host, made)
	refs, err := remoteRefs(ctx, b.Dir, https)
	if err == nil {
		return https, refs, nil
	}
	ssh := "git@" + host + ":" + made + ".git"
	if refs, serr := remoteRefs(ctx, b.Dir, ssh); serr == nil {
		return ssh, refs, nil
	}
	return "", nil, fmt.Errorf("%s/%s is there, and git can't get in with the login that it has: %w. Log in to %s again, with a token that also writes repositories, then try again: what is made is used", host, made, err, host)
}

// FillCopies brings the copies up to date, and nothing else: no forge gets an
// issue, and origin gets nothing. step hears it as a sync's step, see how far
// the code is. A copy that stays behind is an error.
func (b *Board) FillCopies(ctx context.Context, step func(name, state, note string), see func(done, total int)) error {
	c := &copying{b: b}
	var err error
	if c.all, err = b.Copies(ctx); err != nil {
		return err
	}
	if len(c.all) == 0 {
		return usagef("no copy to fill")
	}
	step(StepCopies, "running", "")
	c.read(ctx)
	said := strings.Join(c.write(context.WithValue(ctx, pushSeen{}, see)), "; ")
	if err := ctx.Err(); err != nil {
		step(StepCopies, "failed", "stopped")
		return err
	}
	all, err := b.Copies(ctx)
	if err != nil {
		return err
	}
	for _, p := range all {
		if p.Problem != "" {
			step(StepCopies, "failed", said)
			return fmt.Errorf("%s: %s", NoCredentials(p.Address), p.Problem)
		}
	}
	step(StepCopies, "done", said)
	return nil
}

// pushSeen is the context key of who hears how far a push is.
type pushSeen struct{}

func seesPush(ctx context.Context) func(done, total int) {
	see, _ := ctx.Value(pushSeen{}).(func(done, total int))
	return see
}

// pushWords is what git push says on its error output: how far it is goes to
// see, and the rest is kept.
type pushWords struct {
	see  func(done, total int)
	line []byte
	said bytes.Buffer
}

var pushFar = regexp.MustCompile(`^(?:remote: )?(Enumerating|Counting|Compressing|Writing|Resolving|Delta|Total|Everything)\b(?:.*\((\d+)/(\d+)\))?`)

func (w *pushWords) Write(p []byte) (int, error) {
	for _, c := range p {
		if c != '\r' && c != '\n' {
			w.line = append(w.line, c)
			continue
		}
		w.end()
	}
	return len(p), nil
}

func (w *pushWords) end() {
	line := w.line
	w.line = w.line[:0]
	m := pushFar.FindSubmatch(line)
	if m == nil {
		w.said.Write(line)
		w.said.WriteByte('\n')
		return
	}
	if string(m[1]) != "Writing" || w.see == nil || len(m[3]) == 0 {
		return
	}
	done, _ := strconv.Atoi(string(m[2]))
	total, _ := strconv.Atoi(string(m[3]))
	w.see(done, total)
}

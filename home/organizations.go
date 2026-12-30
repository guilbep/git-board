package home

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/sync"
)

// The organizations that a person added (ADR 0026).
// Two files: home.toml beside their settings says which, and is
// theirs; what the forge said of each, and the folders that home made, are
// in home's cache. When that is lost, the folders count as the person's
// own clones, and nothing breaks.

// Organization is one that a person added to a folder.
type Organization struct {
	Place  string `toml:"place" json:"place"` // github.com/EPFL-ENAC
	Kind   string `toml:"kind" json:"kind"`   // github, gitlab
	Folder string `toml:"folder" json:"-"`
}

func (o Organization) at() issues.Place {
	host, path, _ := strings.Cut(o.Place, "/")
	return issues.Place{Host: host, Path: path}
}

type homeSettings struct {
	Folder        string            `toml:"folder,omitempty"` // folder.go
	Editor        string            `toml:"editor,omitempty"` // programs.go
	Terminal      string            `toml:"terminal,omitempty"`
	Kinds         map[string]string `toml:"kinds,omitempty"` // a person's word on what a repository is (about.go)
	Look          string            `toml:"look,omitempty"`  // looks.go
	ByHand        bool              `toml:"refresh-by-hand,omitempty"`
	Notify        *bool             `toml:"notifications,omitempty"` // settings.go
	Organizations []Organization    `toml:"organization"`
}

// listed is what a forge said of an organization.
type listed struct {
	Organization
	Root      string // the folder, as Organization's
	Login     string
	Listed    time.Time // when its forge last said what it has
	Refreshed time.Time // when all its boards were last asked for
	Tried     time.Time // when that was last begun
	Problem   string    // why the last try ended before
	Repos     []*listedRepo
	Changes   round    // of the organization's list of changed issues
	Later     string   // what of the issues without a board is not read yet
	Dirs      []string // the folders between that home made
}

// listedRepo is a repository of it. It is known by ID: its path changes.
type listedRepo struct {
	forge.Repository
	Was      []string  `json:",omitempty"` // its paths from before a rename
	Refused  string    `json:",omitempty"` // why its name is no folder
	Gone     bool      `json:",omitempty"` // not in the last list
	Board    bool      `json:",omitempty"` // it has one on its forge
	Looked   time.Time // when that was last asked
	Problem  string    `json:",omitempty"` // why the last fetch failed
	Made     string    `json:",omitempty"` // the folder that home made, from the root, with /
	Config   string    `json:",omitempty"` // configMark of the config home wrote there
	Coming   string    `json:",omitempty"` // configMark of the config that home is about to write
	Settings string    `json:",omitempty"` // Pushed when its settings were read
}

func settingsFile() (string, error) {
	p := app.GlobalPath()
	if p == "" {
		return "", errors.New("no home folder to keep your organizations")
	}
	return filepath.Join(filepath.Dir(p), "home.toml"), nil
}

func readSettings() (homeSettings, error) {
	var s homeSettings
	p, err := settingsFile()
	if err != nil {
		return s, err
	}
	data, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err == nil {
		err = toml.Unmarshal(data, &s)
	}
	if err != nil {
		err = fmt.Errorf("%s: %w", p, err)
	}
	return s, err
}

// changeSettings writes what change makes of them, one writer at a time.
func changeSettings(ctx context.Context, change func(*homeSettings)) error {
	p, err := settingsFile()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	release, err := sync.HoldFile(ctx, p+".lock")
	if err != nil {
		return err
	}
	defer release()
	s, err := readSettings()
	if err != nil {
		return err
	}
	change(&s)
	var out strings.Builder
	out.WriteString("# git board home: your folder, your programs, the kinds you corrected and your organizations. Written by git board home folder, programs, kind, theme, refresh, add and rm.\n")
	if err := toml.NewEncoder(&out).Encode(s); err != nil {
		return err
	}
	return replace(p, []byte(out.String()))
}

// RefreshesAlone says whether the organizations are refreshed every 15 minutes, by
// a page that is seen and by the app.
func RefreshesAlone() bool { s, err := readSettings(); return err == nil && !s.ByHand }

// RefreshAlone turns that on or off.
func RefreshAlone(ctx context.Context, on bool) error {
	return changeSettings(ctx, func(s *homeSettings) { s.ByHand = !on })
}

// replace writes a file of the person's alone, whole or not at all.
func replace(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+"-*.tmp") // 0600
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err = errors.Join(err, f.Close()); err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		_ = os.Remove(f.Name())
	}
	return err
}

// StandAside leaves the folder that the process was started in for home's
// cache: that folder can be one that home deletes, and no git runs in a
// folder that is gone.
func (h *Home) StandAside() error {
	if err := os.MkdirAll(h.o.Cache, 0o700); err != nil {
		return err
	}
	return os.Chdir(h.o.Cache)
}

// Organizations are those of this folder.
func (h *Home) organizations() (root string, out []Organization, err error) {
	if root, err = real(h.o.Folder); err != nil {
		return "", nil, err
	}
	s, err := readSettings()
	for _, o := range s.Organizations {
		if _, ok := issues.NewPlace(o.at().Host, o.at().Path); ok && o.Folder == root {
			out = append(out, o)
		}
	}
	return root, out, err
}

// Places are the names of this folder's organizations.
func (h *Home) Places() (out []string) {
	_, all, _ := h.organizations()
	for _, o := range all {
		out = append(out, o.Place)
	}
	return out
}

func (h *Home) listFile(o Organization) string {
	sum := sha256.Sum256([]byte(o.Folder + "\n" + strings.ToLower(o.Place)))
	return filepath.Join(h.o.Cache, "organizations", hex.EncodeToString(sum[:8])+".json")
}

// list is what is known of an organization; a new one's is empty.
func (h *Home) list(o Organization) *listed {
	out := &listed{}
	data, err := os.ReadFile(h.listFile(o))
	if err != nil || json.Unmarshal(data, out) != nil {
		out = &listed{}
	}
	out.Organization, out.Root = o, o.Folder
	return out
}

func (h *Home) save(l *listed) error {
	data, err := json.Marshal(l)
	if err != nil {
		return err
	}
	return replace(h.listFile(l.Organization), data)
}

// alone is the lock of who changes the organizations: one at a time on
// this computer. Its files are read without it. what is what they do, for who waits.
func (h *Home) alone(ctx context.Context, what string) (release func(), err error) {
	dir := filepath.Join(h.o.Cache, "organizations")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	let, err := sync.HoldFile(ctx, filepath.Join(dir, "lock"))
	if err != nil {
		if ctx.Err() == nil {
			err = h.busy()
		}
		return nil, err
	}
	at := filepath.Join(dir, "at-work") // a help: one that is not written costs a word
	_ = replace(at, fmt.Appendf(nil, "%s since %s (process %d)", app.PlainLine(what), time.Now().Format("15:04"), os.Getpid()))
	return func() { _ = os.Remove(at); let() }, nil
}

// busy says what holds the lock, and how to stop it.
func (h *Home) busy() error {
	what, _ := os.ReadFile(filepath.Join(h.o.Cache, "organizations", "at-work"))
	return &app.Error{Class: app.Busy, Err: fmt.Errorf("another git board home of yours %s. Wait for its end, or stop it: Ctrl-C there, or Stop on its page. Nothing is lost, and the next refresh goes on", cmp.Or(string(what), "is at work on your organizations"))}
}

// ParseOrganization reads github.com/EPFL-ENAC, or its page's address.
func ParseOrganization(name, kind string) (Organization, error) {
	bad := &app.Error{Class: app.Usage, Err: fmt.Errorf("%s: name an organization, a group or your account with its host, as github.com/EPFL-ENAC", app.PlainLine(name))}
	name = strings.TrimSuffix(strings.TrimPrefix(name, "https://"), "/")
	if name != "" && !strings.ContainsAny(name, "/.:") { // a login has no dot, a host has one
		name = "github.com/" + name
	}
	host, path, _ := strings.Cut(name, "/")
	host = strings.ToLower(host)
	p, ok := issues.NewPlace(host, path)
	if !ok || unsafe(path) != "" {
		return Organization{}, bad
	}
	kind, err := app.OrganizationKind(host, kind)
	if err != nil {
		return Organization{}, err
	}
	if kind != "gitlab" && strings.Contains(path, "/") {
		return Organization{}, bad
	}
	return Organization{Place: p.String(), Kind: kind}, nil
}

// Adding is what adding an organization would do, for the person to say
// yes to.
type Adding struct {
	Place    string   `json:"place"`
	Folder   string   `json:"folder"`   // where its folders go
	Total    int      `json:"total"`    // its repositories
	Boards   int      `json:"boards"`   // with a board
	Unasked  int      `json:"unasked"`  // that did not answer whether they have one
	Archived int      `json:"archived"` // which get no folder
	Forks    int      `json:"forks"`
	Here     int      `json:"here"`    // cloned already: left as they are
	Folders  int      `json:"folders"` // to make
	Refused  []string `json:"refused"` // each that gets no folder, and why

	l *listed
}

// Says is the sentence that a person says yes to.
func (a *Adding) Says() string {
	has := []string{fmt.Sprintf("%d with a board", a.Boards)}
	for _, x := range []struct {
		n    int
		what string
	}{{a.Archived, "archived"}, {a.Forks, "forks"}, {a.Here, "cloned here already"}} {
		if x.n > 0 {
			has = append(has, fmt.Sprintf("%d %s", x.n, x.what))
		}
	}
	out := fmt.Sprintf("%s: %s. ", counted(a.Total, "repository", "repositories"), strings.Join(has, ", "))
	if a.Folders == 0 {
		out += "This makes no folder."
	} else {
		out += fmt.Sprintf("This makes %s in %s, without code.", counted(a.Folders, "folder", "folders"), app.PlainLine(a.Folder))
	}
	if a.Unasked > 0 {
		out += fmt.Sprintf(" %d did not say whether they have a board: the refresh asks again.", a.Unasked)
	}
	if n := len(a.Refused); n > 0 {
		out += fmt.Sprintf(" %d can't have a folder: the list says why.", n)
	}
	return out
}

func counted(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// LookAt asks a forge what an organization has, and what adding it would do.
// Nothing is written. tell hears how far it is.
func (h *Home) LookAt(ctx context.Context, o Organization, tell func(done, total int)) (*Adding, error) {
	root, had, err := h.organizations()
	if err != nil {
		return nil, err
	}
	for _, x := range had {
		if x.at().Same(o.at()) {
			return nil, &app.Error{Class: app.Usage, Err: fmt.Errorf("%s is added already: git board home refresh reads it again", x.Place)}
		}
	}
	o.Folder = root
	ctx, org, end, err := h.open(ctx, o)
	if err != nil {
		return nil, err
	}
	defer end()
	repos, err := org.Repositories(ctx)
	if err != nil {
		return nil, app.Waited(ctx, err)
	}
	l := &listed{Organization: o, Root: root, Login: org.Login}
	l.merge(repos, time.Now())
	found, err := h.find(ctx, l)
	if err != nil {
		return nil, err
	}
	out := &Adding{Place: o.Place, Folder: filepath.Join(root, filepath.FromSlash(o.Place)), Total: len(l.Repos), Refused: []string{}, l: l}
	h.lookForBoards(ctx, org, l.Repos, tell)
	if err := app.Waited(ctx, ctx.Err()); err != nil {
		return nil, err
	}
	here := clonesOf(found.Repos)
	for _, r := range l.Repos {
		switch {
		case r.Board:
			out.Boards++
		case r.Problem != "":
			out.Unasked++
		}
		if r.Fork {
			out.Forks++
		}
		switch {
		case len(l.clones(r, here)) > 0:
			out.Here++
		case r.Archived:
			out.Archived++
		default:
			why := r.Refused
			if why == "" {
				_, why = freePlace(root, l.path(r), nil)
			}
			if why == "" {
				out.Folders++
			} else {
				out.Refused = append(out.Refused, app.PlainLine(r.Path)+": "+why)
			}
		}
	}
	return out, nil
}

// open is the organization's forge, asked with the person's own git
// environment, outside any repository: one can name a program for logins.
func (h *Home) open(ctx context.Context, o Organization) (context.Context, *app.Organization, func(), error) {
	if err := os.MkdirAll(h.o.Cache, 0o700); err != nil {
		return ctx, nil, nil, err
	}
	ctx, end := app.Hurried(forge.WithGit(ctx, h.o.Cache, append(slices.Clip(h.Before), "GIT_CEILING_DIRECTORIES="+filepath.Dir(h.o.Cache))))
	org, err := app.OpenOrganization(ctx, o.at(), o.Kind)
	if err != nil {
		err = app.Waited(ctx, err)
		end()
		return ctx, nil, nil, err
	}
	return ctx, org, end, nil
}

// merge takes a whole list of the forge's: a repository keeps what is
// known of it, whatever it is called now, and one that is not in the list
// stays, marked.
func (l *listed) merge(repos []forge.Repository, now time.Time) {
	by := map[string]*listedRepo{}
	for _, r := range l.Repos {
		by[r.ID], r.Gone = r, true
	}
	for _, r := range repos {
		had, ok := by[r.ID]
		if !ok {
			had = &listedRepo{}
			l.Repos = append(l.Repos, had)
			by[r.ID] = had
		} else if had.Path != r.Path && !slices.Contains(had.Was, had.Path) {
			had.Was = append(had.Was, had.Path)
		}
		had.Repository, had.Gone = r, false
	}
	slices.SortFunc(l.Repos, func(a, b *listedRepo) int { return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.ID, b.ID)) })
	small := map[string]string{} // two names that differ by capitals are one folder on some computers
	for _, r := range l.Repos {
		if r.Made != "" && !r.Gone { // who was here first stays
			small[strings.ToLower(r.Path)] = r.Path
		}
	}
	for _, r := range l.Repos {
		p, ok := issues.NewPlace(l.at().Host, r.Path)
		k := strings.ToLower(r.Path)
		switch {
		case r.Gone:
			continue
		case !ok:
			r.Refused = "its name is not one that an address can hold"
		case !strings.HasPrefix(k, strings.ToLower(l.at().Path)+"/"):
			r.Refused = notIn + l.Place
		case unsafe(p.Path) != "":
			r.Refused = unsafe(p.Path)
		case small[k] != "" && small[k] != r.Path:
			r.Refused = "its name differs from " + small[k] + byCapitals
		default:
			small[k], r.Refused = r.Path, ""
		}
	}
	l.Listed, l.Problem = now, ""
}

const (
	byCapitals = " by capitals only"
	notIn      = "it is not in "
)

// path is the repository's folder, from the root.
func (l *listed) path(r *listedRepo) string { return l.at().Host + "/" + r.Path }

// clonesOf are the clones of a walk by the repository that they are of.
func clonesOf(repos []Repo) map[string][]Repo {
	out := map[string][]Repo{}
	for _, r := range repos {
		if r.of != "" {
			out[r.of] = append(out[r.of], r)
		}
	}
	return out
}

// clones are the repository's among here (clonesOf).
func (l *listed) clones(r *listedRepo, here map[string][]Repo) []Repo { return here[l.key(r)] }

// Add adds what a person said yes to: it makes the folders. Stopped on the
// way, the next refresh goes on.
func (h *Home) Add(ctx context.Context, a *Adding, tell func(done, total int)) error {
	release, err := h.alone(ctx, "adds "+a.Place)
	if err != nil {
		return err
	}
	defer release()
	_, had, err := h.organizations() // again: another home can have added it since the look
	if err != nil {
		return err
	}
	if slices.ContainsFunc(had, func(o Organization) bool { return o.at().Same(a.l.at()) }) {
		return &app.Error{Class: app.Usage, Err: fmt.Errorf("%s is added already: git board home refresh reads it again", a.Place)}
	}
	for _, r := range a.l.Repos { // of the question alone: the refresh asks again
		r.Problem = ""
	}
	if err := h.save(a.l); err != nil {
		return err
	}
	if err := changeSettings(ctx, func(s *homeSettings) {
		if !slices.ContainsFunc(s.Organizations, func(o Organization) bool { return o.Folder == a.l.Folder && o.at().Same(a.l.at()) }) {
			s.Organizations = append(s.Organizations, a.l.Organization)
		}
	}); err != nil {
		return err
	}
	return h.makeFolders(ctx, a.l, tell)
}

// Removing is what taking an organization out would do.
type Removing struct {
	Place   string `json:"place"`
	Folders int    `json:"folders"` // that home made, and deletes
	Kept    []Kept `json:"kept"`
	// Stays is why the organization is still in the list: a folder could
	// not be looked at, so home does not forget that it made it
	Stays string `json:"stays,omitempty"`
}

// Says is the sentence that a person says yes to.
func (r Removing) Says() string {
	out := fmt.Sprintf("This deletes %s without code that home made for %s, and what home read of it.", counted(r.Folders, "folder", "folders"), r.Place)
	if n := len(r.Kept); n > 0 {
		out += fmt.Sprintf(" %s of home's stay, with what is yours.", counted(n, "folder", "folders"))
	}
	return out + " Your clones stay as they are."
}

// Kept is a folder that home made and leaves, and why.
type Kept struct {
	Path string `json:"path"`
	Why  string `json:"why"`
}

// Remove takes an organization out: its copies, and the folders that home
// made, but for those that hold something of the person's. Without really,
// it says what it would do. tell hears how far it is.
func (h *Home) Remove(ctx context.Context, place string, really bool, tell func(done, total int)) (Removing, error) {
	out := Removing{Place: place, Kept: []Kept{}}
	release, err := h.alone(ctx, "takes out "+place)
	if err != nil {
		return out, err
	}
	defer release()
	_, had, err := h.organizations()
	if err != nil {
		return out, err
	}
	want, _ := ParseOrganization(place, "github") // the kind is not asked for
	i := slices.IndexFunc(had, func(o Organization) bool {
		return strings.EqualFold(o.Place, place) || want.Place != "" && strings.EqualFold(o.Place, want.Place)
	})
	if i < 0 {
		return out, &app.Error{Class: app.NotFound, Err: fmt.Errorf("%s is not one of this folder's organizations", app.PlainLine(place))}
	}
	out.Place = had[i].Place
	l := h.list(had[i])
	root, err := os.OpenRoot(l.Root)
	if err != nil {
		return out, err
	}
	defer root.Close()
	failed := 0
	for n, r := range l.Repos {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		if tell != nil {
			tell(n, len(l.Repos))
		}
		at := locate(root, l, r)
		if at == "" { // deleted by hand, or on the way
			if r.Made != "" && really {
				if why, err := h.clear(root, r.Made, r.ID); why != "" || err != nil {
					out.Kept = append(out.Kept, Kept{r.Made, cmp.Or(why, fmt.Sprint(err))})
				}
			}
			continue
		}
		why, err := h.mine(ctx, root, at, r)
		if why == "" && err == nil && really {
			why, err = h.drop(ctx, root, at, r)
		}
		if err != nil {
			if ctx.Err() != nil {
				return out, ctx.Err()
			}
			failed++
			why = app.PlainLine(err.Error())
		}
		if why != "" {
			out.Kept = append(out.Kept, Kept{at, why})
			continue
		}
		out.Folders++
	}
	if failed > 0 {
		out.Stays = fmt.Sprintf("%s could not be looked at, so %s stays in the list: remove it again when that is right", counted(failed, "folder", "folders"), out.Place)
		return out, nil
	}
	if !really {
		return out, nil
	}
	if found, err := h.find(ctx); err == nil {
		here := clonesOf(found.Repos)
		for _, r := range l.Repos {
			for _, c := range l.clones(r, here) {
				_ = os.RemoveAll(h.copyOf(c.Common))
				_ = os.Remove(h.forFile(c.Common))
			}
		}
	}
	h.dropIssues(l)
	slices.Reverse(l.Dirs)
	for _, d := range l.Dirs {
		_ = root.Remove(filepath.FromSlash(d)) // one with something in it stays
	}
	if err := changeSettings(ctx, func(s *homeSettings) {
		s.Organizations = slices.DeleteFunc(s.Organizations, func(o Organization) bool { return o == had[i] })
	}); err != nil {
		return out, err
	}
	h.dropLists(had[i].at().Host)
	return out, os.Remove(h.listFile(had[i]))
}

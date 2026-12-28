// Package hosted keeps the clones of a server that many people log in to
// (docs/spec/forge.md, The hosted Library): the repositories of the
// organizations that it is told, those that have a board. The clones are the
// server's own, so it brings them to what the forge has. Nobody works in them.
package hosted

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/home"
)

// Project is a repository with a board, and its clone here.
type Project struct {
	ID     string `json:"id"`   // the forge's, for good
	Path   string `json:"path"` // lab/maps, as the forge spells it now
	About  string `json:"about,omitempty"`
	Branch string `json:"branch"`
	Dir    string `json:"dir"`
}

// Forge is the project as a [forges] table says it: the only one that its
// board may ask with the server's login.
func (p Project) Forge(kind, host string) forge.Table {
	t := forge.Table{Name: "origin", Kind: kind, Host: host, Project: p.Path, Path: p.Path, Sync: true}
	if kind == "gitlab" {
		t.Project = p.ID // a rename keeps it
	}
	return t
}

// Disk is the server's folder.
type Disk struct {
	Dir  string
	Host string // one forge: people log in there
	Kind string
	orgs []home.Organization

	mu   sync.Mutex
	bare map[string]bare // the repositories without a board, by their id
}

// bare is a repository without a board, as last looked at.
type bare struct {
	of     Project
	pushed string
}

// New is the folder dir for organizations such as gitlab.example.com/lab, all
// of one forge. kind is github, gitlab or forgejo, "" where the host says it.
func New(dir string, organizations []string, kind string) (*Disk, error) {
	d := &Disk{Dir: dir}
	for _, name := range organizations {
		o, err := home.ParseOrganization(name, kind)
		if err != nil {
			return nil, err
		}
		host, _, _ := strings.Cut(o.Place, "/")
		if d.Host != "" && d.Host != host {
			return nil, fmt.Errorf("the organizations are at %s and at %s: people log in at one forge, so all are of one", d.Host, host)
		}
		d.Host, d.Kind = host, o.Kind
		d.orgs = append(d.orgs, o)
	}
	if len(d.orgs) == 0 {
		return nil, errors.New("no organization: name one, as gitlab.example.com/lab")
	}
	return d, nil
}

func (d *Disk) listFile() string { return filepath.Join(d.Dir, "projects.json") }

// Known are the projects of the last List, for a start while the forge is down.
func (d *Disk) Known() []Project {
	var out []Project
	if data, err := os.ReadFile(d.listFile()); err == nil {
		_ = json.Unmarshal(data, &out)
	}
	return slices.DeleteFunc(out, func(p Project) bool { _, err := os.Stat(p.Dir); return err != nil })
}

// atOnce is how many repositories are asked for at a time.
const atOnce = 4

// List asks the forge for the repositories of the organizations, and clones
// those that have a board and are not here. One that fails is told and holds
// no other up; one that fails and is here already stays. A list that does not
// come is an error, and the last one holds. A repository that had no board is
// asked again when it changed since, or with all.
func (d *Disk) List(ctx context.Context, all bool, told func(path string, err error)) ([]Project, error) {
	var repos []forge.Repository
	for _, o := range d.orgs {
		host, path, _ := strings.Cut(o.Place, "/")
		org, err := app.OpenOrganization(ctx, issues.Place{Host: host, Path: path}, o.Kind)
		if err != nil {
			return nil, err
		}
		got, err := org.Repositories(ctx)
		if err != nil {
			return nil, err
		}
		repos = append(repos, got...)
	}
	was := map[string]Project{}
	for _, p := range d.Known() {
		was[p.ID] = p
	}
	var (
		mu   sync.Mutex
		out  []Project
		wg   sync.WaitGroup
		room = make(chan struct{}, atOnce)
		seen = map[string]bool{} // an organization and its subgroup can both be named
		none = map[string]bare{}
	)
	d.mu.Lock()
	before := d.bare
	d.mu.Unlock()
	for _, r := range repos {
		if r.Archived || r.Branch == "" || seen[r.ID] {
			continue
		}
		seen[r.ID] = true
		wg.Go(func() {
			room <- struct{}{}
			defer func() { <-room }()
			p, has, err := d.projectOf(r, was[r.ID]), false, error(nil)
			if b, ok := before[r.ID]; all || !ok || r.Pushed == "" || b.pushed != r.Pushed {
				p, has, err = d.bring(ctx, r, was[r.ID], nil)
			}
			if err != nil {
				told(r.Path, err)
			}
			mu.Lock()
			defer mu.Unlock()
			switch {
			case has:
				out = append(out, p)
			case err == nil:
				none[r.ID] = bare{p, r.Pushed}
			}
		})
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	d.mu.Lock()
	d.bare = none
	d.mu.Unlock()
	return out, d.keep(out)
}

// keep sorts the projects, and writes them down for the next start.
func (d *Disk) keep(all []Project) error {
	slices.SortFunc(all, byPath)
	data, err := json.MarshalIndent(all, "", "  ")
	if err == nil {
		err = os.WriteFile(d.listFile()+".new", data, 0o600)
	}
	if err == nil {
		err = os.Rename(d.listFile()+".new", d.listFile())
	}
	return err
}

func byPath(a, b Project) int {
	return strings.Compare(strings.ToLower(a.Path), strings.ToLower(b.Path))
}

// Bare are the repositories without a board, as last listed. They have no
// clone here.
func (d *Disk) Bare() []Project {
	d.mu.Lock()
	defer d.mu.Unlock()
	var out []Project
	for _, b := range d.bare {
		out = append(out, b.of)
	}
	slices.SortFunc(out, byPath)
	return out
}

// Start gives the repository of Bare with this id a board: first writes the
// first thing there, and it goes to the forge. Until it is there, nothing is
// here either. One List or Start at a time.
func (d *Disk) Start(ctx context.Context, id string, first func(*app.Board) error) (Project, error) {
	d.mu.Lock()
	b, ok := d.bare[id]
	d.mu.Unlock()
	if !ok {
		return Project{}, errors.New("no such repository without a board")
	}
	p, _, err := d.bring(ctx, forge.Repository{ID: id, Path: b.of.Path, About: b.of.About, Branch: b.of.Branch}, Project{}, first)
	if err != nil {
		return p, err
	}
	d.mu.Lock()
	delete(d.bare, id)
	d.mu.Unlock()
	return p, d.keep(append(d.Known(), p))
}

func (d *Disk) projectOf(r forge.Repository, was Project) Project {
	return Project{ID: r.ID, Path: r.Path, About: r.About, Branch: r.Branch, Dir: was.Dir}
}

// a folder's name comes from the forge: no part of it is a way out
var plain = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*$`)

// bring is the project of a repository, cloned when it has a board and is not
// here. first gives it one.
func (d *Disk) bring(ctx context.Context, r forge.Repository, was Project, first func(*app.Board) error) (p Project, has bool, err error) {
	url := app.CloneURL(d.Host, r.Path)
	p = d.projectOf(r, was)
	if was.Dir != "" {
		if was.Path != r.Path {
			_, err = git(ctx, was.Dir, "remote", "set-url", "origin", url)
		}
		return p, true, err
	}
	refs, err := git(ctx, d.Dir, "ls-remote", "--refs", url, "refs/board/issue/*", "refs/board/person/*")
	if err != nil || strings.TrimSpace(refs) == "" && first == nil {
		return p, false, err
	}
	name := path.Base(r.Path)
	if !plain.MatchString(name) || !plain.MatchString(r.ID) {
		return p, false, fmt.Errorf("%q can't be the name of a folder", name)
	}
	p.Dir = filepath.Join(d.Dir, r.ID, name)
	if _, err := os.Stat(p.Dir); err == nil {
		return p, true, nil // here from before, and the list was lost
	}
	// beside its place, then moved there: one that was stopped is made again
	making, err := os.MkdirTemp(d.Dir, "cloning-")
	if err != nil {
		return p, false, err
	}
	defer os.RemoveAll(making)
	at := filepath.Join(making, name)
	// no symbolic link: a file of the repository could name one of the server's,
	// and a page that shows it would show that
	if _, err := git(ctx, d.Dir, "clone", "--quiet", "--template=", "-c", "core.symlinks=false", "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", "--", url, at); err != nil {
		return p, false, err
	}
	// with its issues: a board never shows without them
	b, err := app.Open(ctx, at, app.Options{Server: true})
	if err != nil {
		return p, false, err
	}
	_, err = b.Pull(ctx, app.NumbersRemote)
	if err == nil && first != nil {
		if err = first(b); err == nil {
			_, err = b.Push(ctx, app.NumbersRemote)
		}
	}
	if err = errors.Join(err, b.Close()); err != nil {
		return p, false, err
	}
	if err := os.MkdirAll(filepath.Dir(p.Dir), 0o700); err != nil {
		return p, false, err
	}
	return p, true, os.Rename(at, p.Dir)
}

// Code brings the clone's branches, its tags and its files to what the forge
// has: its settings and its releases are read there.
func (d *Disk) Code(ctx context.Context, p Project) error {
	if _, err := git(ctx, p.Dir, "fetch", "--quiet", "--prune", "--no-tags", "origin", "+refs/heads/*:refs/remotes/origin/*", "+refs/tags/*:refs/tags/*"); err != nil {
		return err
	}
	now, _ := git(ctx, p.Dir, "rev-parse", "HEAD")
	on, _ := git(ctx, p.Dir, "symbolic-ref", "--short", "HEAD")
	want, err := git(ctx, p.Dir, "rev-parse", "--verify", "refs/remotes/origin/"+p.Branch+"^{commit}")
	if err != nil || now == want && on == p.Branch {
		return err
	}
	_, err = git(ctx, p.Dir, "checkout", "--quiet", "--force", "--no-track", "-B", p.Branch, "refs/remotes/origin/"+p.Branch)
	return err
}

// git runs git, which finds the server's login with its own settings, as the
// boards' own git does. It asks nobody and ends.
func git(ctx context.Context, dir string, args ...string) (string, error) {
	ctx, stop := context.WithTimeout(ctx, 10*time.Minute)
	defer stop()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_SSH_COMMAND=ssh -o BatchMode=yes", "GCM_INTERACTIVE=never", "GIT_ASKPASS=", "GIT_LFS_SKIP_SMUDGE=1")
	cmd.WaitDelay = time.Second
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w: %s", args[0], err, app.NoCredentials(strings.TrimSpace(stderr.String())))
	}
	return strings.TrimSpace(out.String()), nil
}

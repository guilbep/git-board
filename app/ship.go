package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/guilbep/git-board/domain/releases"
	"github.com/guilbep/git-board/domain/releases/proof"
	"github.com/guilbep/git-board/domain/releases/releasesync"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/tools/ship"
	"github.com/guilbep/git-board/tools/uploads"
)

// The release runner (tools/ship), wired: the board's records, the
// tools it runs, and the forge it publishes on, whose token is here.

// ErrNoRelease is a release command on a project without releases.
var ErrNoRelease = errors.New("no [release] table with environments or binaries in .git-board.toml")

// ShipTools makes the tools a runner runs from its publisher: a var, for
// the tests to swap in fakes.
var ShipTools = ship.Exec

// Runner is the release runner of the board's repository: [release] and
// [branches], its records written as the clone's board.me, its commits
// signed by their login, and its binaries published on the authority
// remote's forge.
func (b *Board) Runner(ctx context.Context) (*ship.Runner, error) {
	if !b.Config.Release.Enabled() {
		return nil, ErrNoRelease
	}
	who := ""
	if me, ok, err := b.People.WhoAmI(ctx); err == nil && ok {
		who = me.Login
	}
	name, open := b.releaseForge(ctx)
	publish := func(ctx context.Context, tag, notes string, files []string) ([]releases.Asset, error) {
		f, err := open(ctx)
		if err != nil {
			return nil, err
		}
		v, _ := releases.ParseTag(tag)
		return releasesync.Publish(ctx, f, forge.Release{Tag: tag, Name: tag, Body: strings.TrimSpace(notes), Prerelease: v.RC != 0}, files)
	}
	r, err := ship.New(ctx, b.Config.Release, b.Config.Branches, b.Dir, b.Book(), ShipTools(publish), who)
	if err != nil {
		return nil, err
	}
	r.Forge = name
	// the key is read when a cut signs, not at each read of the releases
	r.Sign = func(ctx context.Context, payload []byte) (string, error) {
		key, err := proof.SigningKey(ctx, b.Dir)
		if err != nil {
			return "", err
		}
		return proof.SignAs(ctx, proof.ReleaseNamespace, key, payload)
	}
	if st, ok := b.uploadStore(); ok {
		r.Places = append(r.Places, &s3Place{st: st, open: open})
	}
	if b.Config.Release.Deliver != "" {
		r.Places = append(r.Places, ship.Command{Run: b.Config.Release.Deliver})
	}
	return r, nil
}

// s3Place is the S3 bucket of [uploads] as a release's place (ADR 0024):
// each file at a fixed key, never replaced. The bucket's files are public
// to anyone with their address, as an issue's are: a private repository's
// archives go there too, and the step says so.
type s3Place struct {
	st      *uploads.Store
	open    func(context.Context) (forge.Releaser, error)
	once    sync.Once
	private bool
}

func (*s3Place) Name() string { return "s3" }

func (p *s3Place) Deliver(ctx context.Context, _, tag, file, sum string) (url, there, note string, err error) {
	p.once.Do(func() {
		if f, err := p.open(ctx); err == nil {
			if v, ok := f.(interface {
				Visibility(context.Context) (forge.Visibility, error)
			}); ok {
				vis, err := v.Visibility(ctx)
				p.private = err == nil && vis == forge.Private
			}
		}
	})
	if p.private {
		note = "this repository is private: the bucket may serve these files to anyone who has the address"
	}
	key := p.st.ReleaseKey(tag, filepath.Base(file))
	there, ok, err := p.st.Stat(ctx, key)
	switch {
	case err != nil:
		return "", "", "", err
	case ok && there != sum:
		return p.st.URL(key), there, strings.TrimPrefix(note+"; a different file is there already, kept", "; "), nil
	case ok:
		return p.st.URL(key), there, note, nil
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return "", "", "", err
	}
	if url, err = p.st.PutAt(ctx, key, data, "application/octet-stream"); err != nil {
		return "", "", "", err
	}
	return url, sum, note, nil
}

// releaseForge is the forge of the authority remote, as people name it
// ("" when the remote is on none), and how to open it: a token is asked
// for only when a release is published.
func (b *Board) releaseForge(ctx context.Context) (string, func(context.Context) (forge.Releaser, error)) {
	remote := b.Config.Release.RemoteName()
	out, _ := gitRun(ctx, b.Dir, "remote", "get-url", remote)
	t, _ := forge.FromRemote(NoCredentials(strings.TrimSpace(out)))
	open := func(ctx context.Context) (forge.Releaser, error) {
		if t.Kind == "" {
			return nil, fmt.Errorf("%s isn't on github.com nor a GitLab host: git-board publishes releases there only", remote)
		}
		t.Name, t.Sync = t.Kind, true
		project, err := resolveProject(ctx, t)
		if err != nil {
			return nil, fmt.Errorf("opening %s %s: %w", t.Host, t.Project, err)
		}
		t.Project = project
		fs, err := b.OpenForges(ctx, []forge.Table{t})
		if err != nil {
			return nil, err
		}
		rel, ok := fs[0].Forge.(forge.Releaser)
		if !ok {
			return nil, fmt.Errorf("%s carries no releases", t.Host)
		}
		return rel, nil
	}
	switch t.Kind {
	case "github":
		return "GitHub", open
	case "gitlab":
		return "GitLab", open
	}
	return "", open
}

// releaseMapper is the releases' mapper over the board's records and the
// repository's tags. A clone with no board.me takes nothing in: it has no
// one to write as.
func (b *Board) releaseMapper(dry bool, did func(key, what, tag string)) *releasesync.Mapper {
	m := &releasesync.Mapper{Dry: dry, Did: did,
		Records: b.Book().Records,
		Tags:    func(ctx context.Context) ([]releases.Tag, error) { return ship.ReleaseTags(ctx, b.Dir) },
	}
	if b.Issues.Me != "" {
		m.Book = b.Book()
	}
	return m
}

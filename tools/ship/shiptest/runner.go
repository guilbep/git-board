package shiptest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/domain/issues/issuesync"
	"github.com/guilbep/git-board/domain/releases"
	"github.com/guilbep/git-board/kernel"
	bsync "github.com/guilbep/git-board/sync"
	"github.com/guilbep/git-board/tools/ship"
)

// Fixture is the repositories behind a NewRunner Runner.
type Fixture struct {
	App        string   // the app's work tree, on dev: the Runner's Dir and B
	AppBare    string   // App's origin, the authority: tags and release records go there
	ConfigBare []string // one bare config repo per Runner.Cfg.Deploy target, default branch main
	cfg        releases.Config
	overlays   []*ship.ConfigRepo // SetOverlay's clones, a target each
}

// NewRunner returns a Runner for a co2-like app, the fake tools it runs and
// its repositories. environments default to dev, stage, prod; dev, when
// listed, follows the trunk, dev.
//
// The app builds frontend (./frontend) and backend (./backend) and has a
// chart (./helm, oci://ghcr.test/app/helm) whose valuesInline
// backend.env.APP_VERSION carries the version. It deploys to two targets,
// local bare config repos with an overlay per environment in
// app/overlays/{env}: target 0 pulls from ghcr.test/app, target 1 from
// quay.test/app. Each overlay lists <registry>/frontend and
// <registry>/backend and the chart, and isn't adopted (no git-board
// annotations). B opens App with a user identity; CacheDir is a temp dir.
//
// It needs the git identity in Identity (hermetic.Run already keeps the
// user's and the system's config out): a package that sets it in its
// TestMain (SetIdentity) runs these tests in parallel, else NewRunner sets
// it for the test, which then can't be parallel.
//
// The repositories are made once for a binary, and copied for each test.
func NewRunner(t *testing.T, environments ...string) (*ship.Runner, *Tools, *Fixture) {
	t.Helper()
	return NewRunnerAfter(t, "", nil, environments...)
}

// NewRunnerAfter is NewRunner on repositories where before ran: it runs
// once for a binary, under this name, and each test has a copy of what it
// left in them.
func NewRunnerAfter(t *testing.T, name string, before func(*ship.Runner, *Fixture), environments ...string) (*ship.Runner, *Tools, *Fixture) {
	t.Helper()
	if len(environments) == 0 {
		environments = []string{"dev", "stage", "prod"}
	}
	for k, v := range Identity {
		if os.Getenv(k) != v {
			t.Setenv(k, v)
		}
	}
	root := t.TempDir()
	base := "runner " + strings.Join(environments, " ")
	kept.To(t, strings.TrimSpace(base+" "+name), root, func(dir string) {
		if before == nil {
			newRepos(t, dir, environments)
			return
		}
		kept.To(t, base, dir, func(dir string) { newRepos(t, dir, environments) })
		r, _, fx := runnerAt(t, dir, environments)
		before(r, fx)
		if err := r.B.(*app.Book).Board().Close(); err != nil {
			t.Fatal(err)
		}
	})
	return runnerAt(t, root, environments)
}

// registries are the targets', target 0's first.
var registries = []string{"ghcr.test/app", "quay.test/app"}

const chartRegistry = "oci://ghcr.test/app/helm"

func target(root string, i int) string { return filepath.Join(root, fmt.Sprintf("target%d", i)) }

// newRepos makes in root NewRunner's repositories, and the person who
// writes.
func newRepos(t *testing.T, root string, environments []string) {
	t.Helper()
	work, _ := newRemote(t, root)
	// git-bug's identity comes from the repo's config, not the environment
	Git(t, work, "config", "user.name", "dev")
	Git(t, work, "config", "user.email", "dev@example.com")
	for i, reg := range registries {
		files := map[string]string{}
		for _, env := range environments {
			files["app/overlays/"+env+"/kustomization.yaml"] = overlay(reg, chartRegistry)
		}
		if err := os.Mkdir(target(root, i), 0o755); err != nil {
			t.Fatal(err)
		}
		newConfigRepo(t, target(root, i), files)
	}
	if err := OpenBook(t, work).Board().Close(); err != nil {
		t.Fatal(err)
	}
}

// runnerAt is the runner of newRepos's repositories in root.
func runnerAt(t *testing.T, root string, environments []string) (*ship.Runner, *Tools, *Fixture) {
	t.Helper()
	work := filepath.Join(root, "work")
	fx := &Fixture{App: work, AppBare: filepath.Join(root, "bare.git"), overlays: make([]*ship.ConfigRepo, len(registries)), cfg: releases.Config{
		Environments:  environments,
		Images:        []releases.Image{{Name: "frontend", Context: "./frontend"}, {Name: "backend", Context: "./backend"}},
		Chart:         &releases.Chart{Path: "./helm", Registry: chartRegistry},
		VersionValues: []string{"backend.env.APP_VERSION"},
	}}
	for i, reg := range registries {
		b := filepath.Join(target(root, i), "config.git")
		fx.ConfigBare = append(fx.ConfigBare, b)
		fx.cfg.Deploy = append(fx.cfg.Deploy, releases.Target{Repo: b, Path: "app/overlays/{env}", Registry: reg})
	}
	b := OpenBook(t, work)
	tools := NewTools()
	r := &ship.Runner{Cfg: fx.cfg, Base: "dev", Dir: work, B: b, Tools: tools, CacheDir: t.TempDir(), Who: "dev", Forge: "GitHub"}
	return r, tools, fx
}

// Identity is the git environment NewRunner's repositories commit with.
var Identity = map[string]string{
	"GIT_AUTHOR_NAME": "dev", "GIT_AUTHOR_EMAIL": "dev@example.com",
	"GIT_COMMITTER_NAME": "dev", "GIT_COMMITTER_EMAIL": "dev@example.com",
}

// SetIdentity sets Identity for the whole test binary: call it from
// TestMain, before hermetic.Run.
func SetIdentity() {
	for k, v := range Identity {
		os.Setenv(k, v)
	}
}

func overlay(registry, chart string) string {
	return fmt.Sprintf(`apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
resources:
  - ../../base
images:
  - name: %[1]s/frontend
    newTag: latest
  - name: %[1]s/backend
    newTag: latest
helmCharts:
  - name: app
    releaseName: app
    repo: %[2]s
    version: 0.1.0
    valuesInline:
      backend:
        env:
          APP_VERSION: "latest"
`, registry, chart)
}

// SetOverlay writes d into target's overlay of env, straight into its bare
// repo through a clone of the fixture's, as a deploy would: d.Images keys are
// <registry>/<image>; the chart and version values are written only when
// d.Version is set, the chart's version being d.Chart, else d.Version; the
// commit's subject names d.Version, for History.
func (fx *Fixture) SetOverlay(t *testing.T, target int, env string, d releases.Deployed) {
	t.Helper()
	ctx := context.Background()
	if fx.overlays[target] == nil {
		c, err := ship.OpenConfigRepo(ctx, t.TempDir(), fx.ConfigBare[target])
		if err != nil {
			t.Fatal(err)
		}
		fx.overlays[target] = c
	}
	chart := ""
	if d.Version != "" {
		chart = fx.cfg.Chart.Registry
		if d.Chart == "" {
			d.Chart = d.Version
		}
	}
	path := strings.ReplaceAll(fx.cfg.Deploy[target].Path, "{env}", env)
	msg := fmt.Sprintf("chore(manifest): update app (%s) %s [by fixture via shiptest]", env, d.Version)
	if _, err := fx.overlays[target].Update(ctx, path, msg, func(o *releases.Overlay) (bool, error) {
		return o.Set(d, chart, fx.cfg.VersionValues)
	}); err != nil {
		t.Fatalf("SetOverlay %d %s: %v", target, env, err)
	}
}

// Commit makes an empty commit on the trunk, pushes it and returns it.
func (fx *Fixture) Commit(t *testing.T, msg string) string {
	t.Helper()
	c := Commit(t, fx.App, msg)
	Git(t, fx.App, "push", "-q", "origin", "dev")
	return c
}

// Merge merges a new branch holding one commit into the trunk, --no-ff,
// with subject ("": git's "Merge branch '<branch>' into dev"), pushes it
// and returns the merge commit.
func (fx *Fixture) Merge(t *testing.T, branch, subject string) string {
	t.Helper()
	if subject == "" {
		subject = "Merge branch '" + branch + "' into dev"
	}
	Git(t, fx.App, "checkout", "-q", "-b", branch)
	Commit(t, fx.App, branch)
	Git(t, fx.App, "checkout", "-q", "dev")
	Git(t, fx.App, "merge", "-q", "--no-ff", "-m", subject, branch)
	Git(t, fx.App, "push", "-q", "origin", "dev")
	return Git(t, fx.App, "rev-parse", "HEAD")
}

// MergeOf merges a new branch holding a commit of each message into the
// trunk as Merge does, with this message.
func (fx *Fixture) MergeOf(t *testing.T, branch, message string, commits ...string) string {
	t.Helper()
	Git(t, fx.App, "checkout", "-q", "-b", branch)
	for _, c := range commits {
		Commit(t, fx.App, c)
	}
	Git(t, fx.App, "checkout", "-q", "dev")
	Git(t, fx.App, "merge", "-q", "--no-ff", "-m", message, branch)
	Git(t, fx.App, "branch", "-q", "-D", branch)
	Git(t, fx.App, "push", "-q", "origin", "dev")
	return Git(t, fx.App, "rev-parse", "HEAD")
}

// Tag puts annotated tags on commit and pushes them.
func (fx *Fixture) Tag(t *testing.T, commit string, names ...string) {
	t.Helper()
	for _, n := range names {
		Git(t, fx.App, "tag", "-a", n, "-m", n, commit)
		Git(t, fx.App, "push", "-q", "origin", "refs/tags/"+n)
	}
}

// Config is the fixture's [release] table as a .git-board.toml, for a CLI
// run in App.
func (fx *Fixture) Config(t *testing.T) string {
	t.Helper()
	var b bytes.Buffer
	if err := toml.NewEncoder(&b).Encode(map[string]any{"release": fx.cfg}); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// GoMain writes a Go module with a main package at pkg (cmd/app) and a
// LICENSE, commits and pushes them, and returns the commit.
func (fx *Fixture) GoMain(t *testing.T, pkg string) string {
	t.Helper()
	for p, c := range map[string]string{
		"go.mod":         "module app\n\ngo 1.22\n",
		pkg + "/main.go": "package main\n\nimport \"fmt\"\n\nfunc main() { fmt.Println(\"hi\") }\n",
		"LICENSE":        "MIT\n",
	} {
		full := filepath.Join(fx.App, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	Git(t, fx.App, "add", ".")
	return fx.Commit(t, "a main package")
}

// OpenBook opens the board of the repository at dir, makes a person,
// dev, who writes, when it has none, and gives its release records as a runner keeps them.
func OpenBook(t *testing.T, dir string) *app.Book {
	t.Helper()
	b, err := app.Open(context.Background(), dir, app.Options{Who: true})
	if err != nil {
		t.Fatalf("app.Open: %v", err)
	}
	t.Cleanup(func() { _ = b.Close() })
	if b.People.Me == "" {
		if _, err := b.People.New(context.Background(), "dev", "dev@example.com"); err != nil {
			t.Fatalf("a person: %v", err)
		}
	}
	b.Issues.Me = b.People.Me
	return b.Book()
}

// Issue makes an issue on the runner's board, linked as the forge's issue
// #n of github.com/org/app, with labels; its id.
func Issue(t *testing.T, book ship.Book, n int, title string, labels ...string) string {
	t.Helper()
	ctx := context.Background()
	b := book.(*app.Book).Board()
	me := string(b.Issues.Me)
	ops := []kernel.Op{issuesync.NewCreate(me, title, "")}
	if len(labels) > 0 {
		ops = append(ops, issuesync.ChangeLabels(me, labels, nil))
	}
	is, err := issuesync.CreateIssue(ctx, b.Kernel, ops...)
	if err != nil {
		t.Fatal(err)
	}
	u := fmt.Sprintf("https://github.com/org/app/issues/%d", n)
	data, _ := json.Marshal(map[string]string{"issue": is.ID, "forge_id": u, "number": fmt.Sprint(n), "url": u})
	op := kernel.Op{Kind: "link", Author: me, Time: time.Now().Unix(), Data: data}
	id := bsync.StateID("github.com/org/app")
	if _, none := bsync.Kind.Get(ctx, b.Kernel, id); none == nil {
		_, err = bsync.Kind.Do(ctx, b.Kernel, id, func(kernel.Entity[bsync.State]) ([]kernel.Op, error) { return []kernel.Op{op}, nil })
	} else {
		_, err = bsync.Kind.Create(ctx, b.Kernel, id, op)
	}
	if err != nil {
		t.Fatalf("link %s: %v", u, err)
	}
	return is.ID
}

// Close closes an issue of the runner's board.
func Close(t *testing.T, book ship.Book, id string) {
	t.Helper()
	b := book.(*app.Book).Board()
	if _, err := issuesync.DoIssue(context.Background(), b.Kernel, id, issuesync.SetStatus(string(b.Issues.Me), "closed")); err != nil {
		t.Fatal(err)
	}
}

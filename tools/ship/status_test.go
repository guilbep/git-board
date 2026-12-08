package ship_test

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guilbep/git-board/domain/releases"
	"github.com/guilbep/git-board/tools/ship"
	"github.com/guilbep/git-board/tools/ship/shiptest"
)

func status(t *testing.T, r *ship.Runner) ship.Status {
	t.Helper()
	st, err := r.Status(ctx)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	return st
}

func envOf(t *testing.T, st ship.Status, name string) ship.EnvState {
	t.Helper()
	for _, e := range st.Envs {
		if e.Name == name {
			return e
		}
	}
	t.Fatalf("no environment %s in %+v", name, st.Envs)
	return ship.EnvState{}
}

// both writes d into every target's overlay of env.
func both(t *testing.T, fx *shiptest.Fixture, env string, d releases.Deployed) {
	t.Helper()
	for i := range fx.ConfigBare {
		fx.SetOverlay(t, i, env, d)
	}
}

func TestStatusAgreeingTargets(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	r, _, fx := shiptest.NewRunner(t, "preview", "dev", "stage", "prod")
	c := fx.Commit(t, "feat")
	both(t, fx, "stage", releases.Deployed{Commit: c, Version: "v1.0.0-rc.1"})
	st := status(t, r)
	e := envOf(t, st, "stage")
	if e.Commit != c || e.Version != "v1.0.0-rc.1" || e.Split || !e.Adopted {
		t.Errorf("stage = %+v", e)
	}
	if len(e.Targets) != 2 {
		t.Fatalf("targets = %+v", e.Targets)
	}
	tg := e.Targets[1]
	if tg.Repo != fx.ConfigBare[1] || tg.Path != "app/overlays/stage" || tg.Deployed.Chart != "v1.0.0-rc.1" ||
		tg.Since == nil || tg.Since.Version != "v1.0.0-rc.1" || tg.Deployed.Images["quay.test/app/backend"].Tag != "latest" {
		t.Errorf("target 1 = %+v, since %+v", tg, tg.Since)
	}
	var roles []string
	for _, e := range st.Envs {
		roles = append(roles, e.Name+":"+e.Role)
	}
	if got := strings.Join(roles, " "); got != "preview: dev:follow stage:candidate prod:last" {
		t.Errorf("roles = %s", got)
	}
	if st.Head != c {
		t.Errorf("head = %.7s, want %.7s", st.Head, c)
	}
}

func TestStatusSplit(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	r, _, fx := shiptest.NewRunner(t)
	c1 := fx.Commit(t, "one")
	c2 := fx.Commit(t, "two")
	fx.SetOverlay(t, 0, "prod", releases.Deployed{Commit: c2, Version: "v1.0.1"})
	fx.SetOverlay(t, 1, "prod", releases.Deployed{Commit: c1, Version: "v1.0.0"})
	e := envOf(t, status(t, r), "prod")
	if !e.Split || e.Commit != "" || e.Version != "" || !e.Adopted {
		t.Errorf("prod = %+v", e)
	}
	if e.Targets[0].Deployed.Commit != c2 || e.Targets[1].Deployed.Commit != c1 {
		t.Errorf("targets = %+v", e.Targets)
	}
}

func TestStatusBehind(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	r, _, fx := shiptest.NewRunner(t)
	c1 := fx.Commit(t, "deployed")
	both(t, fx, "dev", releases.Deployed{Commit: c1, Version: "1.0.1-dev.1.g" + c1[:7]})
	both(t, fx, "stage", releases.Deployed{Commit: c1, Version: "v1.0.1-rc.1"})
	fx.Merge(t, "fix/1-a", "")
	head := fx.Merge(t, "feat/2-b", "Merge pull request #9 from org/feat/2-b")
	st := status(t, r)
	want := []string{"Merge branch 'fix/1-a' into dev", "Merge pull request #9 from org/feat/2-b"}
	if got := envOf(t, st, "dev").Behind; !slices.Equal(got, want) {
		t.Errorf("dev behind = %q, want %q", got, want)
	}
	if got := envOf(t, st, "stage").Behind; got != nil {
		t.Errorf("stage behind = %q, want none: follow only", got)
	}
	if st.Head != head {
		t.Errorf("head = %.7s, want %.7s", st.Head, head)
	}
}

func TestStatusNotAdopted(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	r, _, fx := shiptest.NewRunner(t)
	fx.SetOverlay(t, 0, "prod", releases.Deployed{Commit: fx.Commit(t, "x"), Version: "v1.0.0"})
	st := status(t, r)
	if e := envOf(t, st, "dev"); e.Adopted || e.Commit != "" || e.Split || e.Behind != nil {
		t.Errorf("dev = %+v", e)
	}
	// one target adopted, the other not: not adopted, and split
	if e := envOf(t, st, "prod"); e.Adopted || !e.Split || e.Commit != "" {
		t.Errorf("prod = %+v", e)
	}
}

// Status fetches the app remote and the config repos, unless Offline.
func TestStatusFetchesUnlessOffline(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	r, _, fx := shiptest.NewRunner(t)
	status(t, r) // clones the config repos
	other := cloneOf(t, fx.AppBare)
	theirs := shiptest.Commit(t, other, "theirs")
	shiptest.Git(t, other, "push", "-q", "origin", "dev")
	fx.SetOverlay(t, 0, "dev", releases.Deployed{Commit: theirs, Version: "1.0.1-dev.1.g" + theirs[:7]})
	r.Offline = true
	st := status(t, r)
	if d := envOf(t, st, "dev").Targets[0].Deployed; st.Head == theirs || d.Commit != "" {
		t.Errorf("offline: head %.7s, dev %+v; want neither fetched", st.Head, d)
	}
	r.Offline = false
	st = status(t, r)
	if d := envOf(t, st, "dev").Targets[0].Deployed; st.Head != theirs || d.Commit != theirs {
		t.Errorf("online: head %.7s, dev %+v; want both fetched", st.Head, d)
	}
}

func TestReleaseRowsRunsIn(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	r, _, fx := shiptest.NewRunner(t)
	fx.Tag(t, shiptest.Git(t, fx.App, "rev-parse", "HEAD"), "v0.9.0")
	c := fx.Commit(t, "fix")
	fx.Tag(t, c, "v1.0.0-rc.2", "v1.0.0")
	both(t, fx, "prod", releases.Deployed{Commit: c, Version: "v1.0.0"})
	st := status(t, r)
	var tags []string
	for _, row := range st.Releases {
		tags = append(tags, row.Tag.Name)
	}
	if got := strings.Join(tags, " "); got != "v1.0.0 v1.0.0-rc.2 v0.9.0" {
		t.Fatalf("rows = %s", got)
	}
	names := []string{"v1.0.0", "v1.0.0-rc.2"}
	// two tags on one commit: prod runs the one its overlay names
	for i, row := range st.Releases[:2] {
		var runs []string
		if i == 0 {
			runs = []string{"prod"}
		}
		if !slices.Equal(row.Names, names) || !slices.Equal(row.RunsIn, runs) || row.Record != nil {
			t.Errorf("%s = %+v, want it to run in %v", row.Tag.Name, row, runs)
		}
	}
	// a dev build of the commit is no tag: it counts for the newest one
	both(t, fx, "dev", releases.Deployed{Commit: c, Version: "1.0.1-dev.0.g" + c[:7]})
	st = status(t, r)
	if a, b := st.Releases[0].RunsIn, st.Releases[1].RunsIn; !slices.Contains(a, "dev") || !slices.Contains(a, "prod") || b != nil {
		t.Errorf("with a dev build: v1.0.0 in %v, v1.0.0-rc.2 in %v", a, b)
	}
	if old := st.Releases[2]; !slices.Equal(old.Names, []string{"v0.9.0"}) || old.RunsIn != nil {
		t.Errorf("v0.9.0 = %+v", old)
	}
}

func TestReconcileCreatesMissing(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	r, tools, fx := shiptest.NewRunner(t)
	first := shiptest.Git(t, fx.App, "rev-parse", "HEAD")
	oldTag(t, fx, first, "v0.9.0") // no image found: recorded all the same
	c := fx.Commit(t, "fix")
	oldTag(t, fx, c, "v1.0.0-rc.1")
	tools.Images["ghcr.test/app/frontend:v1.0.0-rc.1"] = shiptest.FakeImage{Digest: "sha256:fe", Revision: c}
	// kept though built for another commit (legacy reuse_unchanged_images)
	tools.Images["quay.test/app/frontend:v1.0.0-rc.1"] = shiptest.FakeImage{Digest: "sha256:qfe", Revision: first}
	// not tagged yet: the image under the commit, when built for it
	tools.Images["ghcr.test/app/backend:"+c] = shiptest.FakeImage{Digest: "sha256:be", Revision: c}
	tools.Images["quay.test/app/backend:"+c] = shiptest.FakeImage{Digest: "sha256:qbe", Revision: first}
	if err := r.Reconcile(ctx); err != nil {
		t.Fatalf("Reconcile: %v", err)
	}
	if recs, err := r.B.Records(ctx); err != nil || len(recs) != 2 {
		t.Fatalf("Releases = %+v, %v; want v0.9.0's and v1.0.0-rc.1's", recs, err)
	}
	rec, ok, err := r.B.For(ctx, c)
	want := []releases.Artifact{
		{Image: "frontend", Registry: "ghcr.test/app", Digest: "sha256:fe"},
		{Image: "frontend", Registry: "quay.test/app", Digest: "sha256:qfe"},
		{Image: "backend", Registry: "ghcr.test/app", Digest: "sha256:be"},
	}
	if err != nil || !ok || rec.Previous != "v0.9.0" || !slices.Equal(rec.Artifacts, want) {
		t.Errorf("record = %+v, %v, %v", rec, ok, err)
	}
	if old, _, _ := r.B.For(ctx, first); old.Previous != "" {
		t.Errorf("v0.9.0's previous = %q", old.Previous)
	}
	if got := shiptest.Git(t, fx.AppBare, "for-each-ref", "refs/board/release"); got == "" {
		t.Error("the records weren't pushed")
	}
	fx.Tag(t, c, "v1.0.0") // the final on the rc's commit: same record
	if err := r.Reconcile(ctx); err != nil {
		t.Fatalf("second Reconcile: %v", err)
	}
	if recs, _ := r.B.Records(ctx); len(recs) != 2 {
		t.Errorf("second Reconcile made records: %+v", recs)
	}
	if row := status(t, r).Releases[0]; row.Tag.Name != "v1.0.0" || row.Record == nil || row.Record.ID != rec.ID {
		t.Errorf("row = %+v", row)
	}
}

// Deploy targets sharing a registry record each image there once.
func TestReconcileRecordsOncePerRegistry(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	r, tools, fx := shiptest.NewRunner(t)
	r.Cfg.Deploy[1].Registry = r.Cfg.Deploy[0].Registry
	c := shiptest.Git(t, fx.App, "rev-parse", "HEAD")
	oldTag(t, fx, c, "v1.0.0")
	tools.Images["ghcr.test/app/frontend:v1.0.0"] = shiptest.FakeImage{Digest: "sha256:fe", Revision: c}
	if err := r.Reconcile(ctx); err != nil {
		t.Fatalf("Reconcile: %v", err)
	}
	rec, _, err := r.B.For(ctx, c)
	if want := []releases.Artifact{{Image: "frontend", Registry: "ghcr.test/app", Digest: "sha256:fe"}}; err != nil || !slices.Equal(rec.Artifacts, want) {
		t.Errorf("artifacts %+v, %v, want %+v", rec.Artifacts, err, want)
	}
}

// oldTag is fx.Tag two hours ago, past Reconcile's grace for a cut in
// flight.
func oldTag(t *testing.T, fx *shiptest.Fixture, commit string, names ...string) {
	t.Helper()
	t.Setenv("GIT_COMMITTER_DATE", time.Now().Add(-2*time.Hour).Format(time.RFC3339))
	fx.Tag(t, commit, names...)
	if err := os.Unsetenv("GIT_COMMITTER_DATE"); err != nil {
		t.Fatal(err)
	}
}

// R20: a tag younger than an hour may be a cut in flight, which makes its
// own record: Reconcile leaves it. An older one is recorded with what is
// found, even nothing.
func TestReconcileWaitsForYoungTags(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	r, _, fx := shiptest.NewRunner(t)
	legacy := fx.Commit(t, "legacy")
	oldTag(t, fx, legacy, "v0.9.0")
	c := fx.Commit(t, "fix")
	fx.Tag(t, c, "v1.0.0-rc.1")
	if err := r.Reconcile(ctx); err != nil {
		t.Fatalf("Reconcile: %v", err)
	}
	if rec, ok, _ := r.B.For(ctx, c); ok {
		t.Errorf("a young tag was recorded: %+v", rec)
	}
	if rec, ok, _ := r.B.For(ctx, legacy); !ok || len(rec.Artifacts) != 0 {
		t.Errorf("old tag's record = %+v, %v; want one without artifacts", rec, ok)
	}
}

// Reconcile pushes the records an earlier push missed; offline it does
// nothing.
func TestReconcilePushesOnlineOnly(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	r, _, fx := shiptest.NewRunner(t)
	c := fx.Commit(t, "fix")
	fx.Tag(t, c, "v1.0.0")
	r.Offline = true
	if err := r.Reconcile(ctx); err != nil {
		t.Fatalf("offline Reconcile: %v", err)
	}
	if recs, _ := r.B.Records(ctx); len(recs) != 0 {
		t.Errorf("offline Reconcile recorded %+v", recs)
	}
	if _, err := r.B.Create(ctx, releases.Record{Commit: c}); err != nil { // its push failed
		t.Fatal(err)
	}
	if err := r.Reconcile(ctx); err != nil {
		t.Fatalf("offline Reconcile: %v", err)
	}
	if got := shiptest.Git(t, fx.AppBare, "for-each-ref", "refs/board/release"); got != "" {
		t.Errorf("offline Reconcile pushed %s", got)
	}
	r.Offline = false
	if err := r.Reconcile(ctx); err != nil {
		t.Fatalf("Reconcile: %v", err)
	}
	if got := shiptest.Git(t, fx.AppBare, "for-each-ref", "refs/board/release"); got == "" {
		t.Error("the record made before wasn't pushed")
	}
}

func TestStatusNamesSharedTargets(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	r, _, fx := shiptest.NewRunner(t)
	c := fx.Commit(t, "feat")
	both(t, fx, "stage", releases.Deployed{Commit: c, Version: "v1.0.0-rc.1"})
	e := envOf(t, status(t, r), "stage")
	// both config repos are called config.git: the registry tells them apart
	if e.Targets[0].Name != "config (ghcr.test)" || e.Targets[1].Name != "config (quay.test)" {
		t.Errorf("names = %q, %q", e.Targets[0].Name, e.Targets[1].Name)
	}
}

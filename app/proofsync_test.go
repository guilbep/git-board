package app

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guilbep/git-board/domain/releases/proof"
)

// syncOf runs the whole sync on remote origin and answers its notes.
func syncOf(t *testing.T, b *Board) string {
	t.Helper()
	var notes []string
	err := b.SyncWhole(t.Context(), Whole{Remote: "origin", Step: func(name, state, note string) {
		if note != "" && state != "skipped" {
			notes = append(notes, name+": "+note)
		}
	}})
	if err != nil {
		t.Fatalf("sync: %v", err)
	}
	return strings.Join(notes, "\n")
}

// A check proven in clone A reads as proven in clone B once both have
// synced (ADR 0001, section 2). A's own ref is never forced: a push that
// doesn't fast-forward is a note of the sync. A pull pushes no proof.
func TestProofsSync(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	dirA, a := checksRepo(t, "[cycle.checks.good]\nrun = [\"true\"]\n")
	bare := filepath.Join(t.TempDir(), "o.git")
	gitT(t, dirA, "init", "-q", "--bare", "-b", "main", bare)
	gitT(t, dirA, "remote", "add", "origin", bare)
	gitT(t, dirA, "push", "-q", "origin", "main")
	dirB := filepath.Join(t.TempDir(), "b")
	if out, err := exec.Command("git", "clone", "-q", bare, dirB).CombinedOutput(); err != nil {
		t.Fatalf("clone: %v\n%s", err, out)
	}
	gitT(t, dirB, "config", "board.experimental", "cycle")
	b, err := Open(ctx, dirB, Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { b.Close() })

	if _, err := a.RunChecks(ctx, "", "", nil, nil); err != nil {
		t.Fatal(err)
	}
	writer := a.GitConfig(ctx, "git-board.writer")
	head := gitT(t, dirA, "rev-parse", "HEAD")
	if err := proof.Append(ctx, dirA, writer, head, "early"); err != nil {
		t.Fatal(err)
	}
	if n := syncOf(t, a); n != "" {
		t.Errorf("A's sync said %q", n)
	}
	// A's run pushed its ref already (RunChecks): the sync fetches that copy
	if got := gitT(t, dirA, "for-each-ref", "--format=%(refname)", "refs/notes/remotes/"); got != "refs/notes/remotes/origin/ci/"+writer {
		t.Errorf("A's fetched proofs: %q", got)
	}
	if n := syncOf(t, b); n != "" {
		t.Errorf("B's sync said %q", n)
	}
	if got := gitT(t, dirB, "for-each-ref", "--format=%(refname)", "refs/notes/"); got != "refs/notes/remotes/origin/ci/"+writer {
		t.Fatalf("B's notes refs: %q", got)
	}
	_, _, g, err := b.Verify(ctx, "", "")
	if err != nil || !g.Proven || len(g.Checks) != 1 || g.Checks[0].Signer != "alice" {
		t.Fatalf("B's verify: %+v %v", g, err)
	}

	// A line written in A past its second sync, which fetched a copy of
	// A's ref: A's own ref wins over that copy
	if n := syncOf(t, a); n != "" {
		t.Errorf("A's second sync said %q", n)
	}
	if err := proof.Append(ctx, dirA, writer, head, "late"); err != nil {
		t.Fatal(err)
	}
	if ls, err := proof.Lines(ctx, dirA, head); err != nil || strings.Join(ls[writer], ",") != "early,late" {
		t.Errorf("A's lines at HEAD: %v %v", ls, err)
	}

	// B's pull pushes nothing of B's
	if err := proof.Append(ctx, dirB, "bob", head, "b"); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Pull(ctx, "origin"); err != nil {
		t.Fatal(err)
	}
	if got := gitT(t, bare, "for-each-ref", "--format=%(refname)", "refs/notes/"); got != proof.Ref(writer) {
		t.Errorf("the remote's notes refs past B's pull: %q", got)
	}

	// the remote's copy of A's ref rewritten: A's push is refused, told, not forced
	tree := gitT(t, bare, "rev-parse", proof.Ref(writer)+"^{tree}")
	other := gitT(t, bare, "commit-tree", "-m", "rewritten", tree)
	gitT(t, bare, "update-ref", proof.Ref(writer), other)
	if n := syncOf(t, a); !strings.Contains(n, "push: proofs not pushed") || !strings.Contains(n, "never forced") {
		t.Errorf("A's sync past the rewrite said %q", n)
	}
	if got := gitT(t, bare, "rev-parse", proof.Ref(writer)); got != other {
		t.Errorf("the remote's ref was forced: %s", got)
	}
}

// A sync with no proof anywhere makes no notes ref and says nothing.
// With the cycle off, a proof written here stays here.
func TestProofsSyncSilent(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	dir, b := checksRepo(t, "[cycle.checks.good]\nrun = [\"true\"]\n")
	bare := filepath.Join(t.TempDir(), "o.git")
	gitT(t, dir, "init", "-q", "--bare", "-b", "main", bare)
	gitT(t, dir, "remote", "add", "origin", bare)
	if n := syncOf(t, b); n != "" {
		t.Errorf("sync said %q", n)
	}
	for _, d := range []string{dir, bare} {
		if got := gitT(t, d, "for-each-ref", "refs/notes/"); got != "" {
			t.Errorf("%s has notes refs: %q", d, got)
		}
	}
	gitT(t, dir, "config", "git-board.writer", "alice-a-0001")
	if err := proof.Append(t.Context(), dir, "alice-a-0001", gitT(t, dir, "rev-parse", "HEAD"), "x"); err != nil {
		t.Fatal(err)
	}
	gitT(t, dir, "config", "--unset", "board.experimental")
	off, err := Open(t.Context(), dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { off.Close() })
	if n := syncOf(t, off); n != "" {
		t.Errorf("sync with the cycle off said %q", n)
	}
	if got := gitT(t, bare, "for-each-ref", "refs/notes/"); got != "" {
		t.Errorf("the cycle off pushed %q", got)
	}
}

// A run that writes a line pushes this clone's proofs to origin, never
// forced. With no origin the run passes, and says so in one line.
func TestRunPushesProofs(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	dir, b := checksRepo(t, "[cycle.checks.good]\nrun = [\"true\"]\n[cycle.tests.slow]\nrun = [\"true\"]\n")
	r, err := b.PrepareChecks(ctx, "", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if res, err := r.Run(ctx, nil); err != nil || len(res) != 1 || r.Pushed != "proofs not pushed: no remote origin" {
		t.Fatalf("no origin: %v %v %q", res, err, r.Pushed)
	}
	bare := filepath.Join(t.TempDir(), "o.git")
	gitT(t, dir, "init", "-q", "--bare", "-b", "main", bare)
	gitT(t, dir, "remote", "add", "origin", bare)
	if r, err = b.PrepareChecks(ctx, "", "", []string{"slow"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Run(ctx, nil); err != nil || r.Pushed != "" {
		t.Fatalf("with origin: %v %q", err, r.Pushed)
	}
	ref := proof.Ref(b.GitConfig(ctx, "git-board.writer"))
	if got, want := gitT(t, bare, "rev-parse", ref), gitT(t, dir, "rev-parse", ref); got != want {
		t.Errorf("origin's %s is %s, want %s", ref, got, want)
	}
}

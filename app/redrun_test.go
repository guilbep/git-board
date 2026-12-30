package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guilbep/git-board/domain/issues"
)

// A bug's test must fail where it was added and pass at the head: the read
// says both, the run is done at the commit asked for, and what a run printed
// is there to read.
func TestRedBeforeGreen(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("no ssh-keygen")
	}
	t.Parallel()
	ctx := t.Context()
	dir, b, _ := cycleBoardWith(t, "\n[branches.kinds]\nbug = \"bug\"\n[cycle.tests.unit]\nrun = [\"sh\", \"-c\", \"test -f fix.go || { echo no fix; exit 1; }\"]\n")
	key := filepath.Join(t.TempDir(), "key")
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "dev", "-f", key).CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen: %v\n%s", err, out)
	}
	pub, err := os.ReadFile(key + ".pub")
	if err != nil {
		t.Fatal(err)
	}
	gitT(t, dir, "config", "user.name", "dev")
	gitT(t, dir, "config", "user.email", "dev@example.com")
	gitT(t, dir, "config", "user.signingkey", key)
	commitFile(t, dir, ".allowed_signers", `dev namespaces="git-board-ci" `+string(pub))
	gitT(t, dir, "push", "-q", "origin", "dev")
	is, err := b.Issues.New(ctx, issues.NewReq{Title: "It loses the text", Assign: []string{"status=in-progress"}, Labels: []string{"bug"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.PrepareIssueChecks(ctx, is.ID, []string{"unit"}, true); err == nil {
		t.Error("before any test is written there is nothing to run")
	}
	gitT(t, dir, "switch", "-q", "-c", "fix/"+is.ID[:7]+"-text")
	red := commitFile(t, dir, "text_test.go", "package text\n")
	head := commitFile(t, dir, "fix.go", "package text\n")
	gitT(t, dir, "switch", "-q", "dev")

	for _, before := range []bool{true, false} {
		r, err := b.PrepareIssueChecks(ctx, is.ID, []string{"unit"}, before)
		if err != nil {
			t.Fatal(err)
		}
		if want := map[bool]string{true: red, false: head}[before]; r.Commit != want {
			t.Fatalf("before %v: runs at %s, want %s", before, r.Commit, want)
		}
		if _, err := r.Run(ctx, nil); err != nil {
			t.Fatal(err)
		}
	}
	v, err := b.cycleRead(ctx, is.ID, "", true)
	if err != nil {
		t.Fatal(err)
	}
	if v.Red == nil || v.Red.Commit != red || len(v.Red.Checks) != 1 || v.Red.Checks[0].Verdict != "FAILED" {
		t.Fatalf("before the fix, at step %d: %+v", v.Step, v.Red)
	}
	if len(v.Suites) != 1 || v.Suites[0].Verdict != "PASSED" {
		t.Fatalf("at the head: %+v", v.Suites)
	}
	l, err := b.CheckLog(ctx, v.Red.Checks[0].Result.Log)
	if err != nil || strings.TrimSpace(l.Text) != "no fix" {
		t.Errorf("what it printed: %+v, %v", l, err)
	}
	if _, err := b.CheckLog(ctx, "sha256:"+strings.Repeat("0", 64)); Classify(err) != NotFound {
		t.Errorf("a run of another computer: %v", err)
	}
	if _, err := b.CheckLog(ctx, "../../config"); Classify(err) != NotFound {
		t.Errorf("a path is no log: %v", err)
	}
}

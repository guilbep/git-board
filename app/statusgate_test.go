package app

import (
	"errors"
	"strings"
	"testing"

	"github.com/guilbep/git-board/domain/issues"
)

// With the cycle on, a status moved outside the cycle's own actions is
// held at a gate not passed, with the cycle's reason (dc39549): by set
// (the page's stepper and dropdown, the CLI) and by a label change (a
// board drag). Backward is free, and so is everything with the cycle off.
func TestStatusGate(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	dir, b, _ := cycleBoard(t)
	is, err := b.Issues.New(ctx, issues.NewReq{Title: "Gated", Body: "## Done when\n- one\n", Assign: []string{"status=ready", "risk=normal"}, Force: true})
	if err != nil {
		t.Fatal(err)
	}
	set := func(status string) error {
		_, err := b.Issues.Set(ctx, issues.SetReq{Name: is.ID, Assign: []string{"status=" + status}})
		return err
	}
	held := func(err error, why string) {
		t.Helper()
		var e *Error
		if !errors.As(err, &e) || e.Code != "gated" || Code(err) != "invalid" || !strings.Contains(err.Error(), why) {
			t.Fatalf("want held (%s): %v (%s)", why, err, Code(err))
		}
	}
	held(set("in-progress"), "the cycle holds the move to in-progress: the plan is not approved")
	_, err = b.Issues.ChangeLabels(ctx, is.ID, []string{"status:in-progress"}, []string{"status:ready"})
	held(err, "the plan is not approved")

	// the plan accepted: the gate is passed
	commitFile(t, dir, "docs/src/implementation-plans/gated.md", "---\nissue: "+is.ID[:7]+"\nstatus: accepted\n---\n# Plan\n")
	gitT(t, dir, "push", "-q", "origin", "dev")
	if err := set("in-progress"); err != nil {
		t.Fatalf("plan accepted: %v", err)
	}
	if err := set("ready"); err != nil {
		t.Fatalf("backward: %v", err)
	}
	for _, s := range []string{"in-review", "qa"} { // no branch: nothing to prove
		if err := set(s); err != nil {
			t.Fatalf("to %s: %v", s, err)
		}
	}
	held(set("validated"), "qa is not signed off")
	if _, _, err := b.Issues.CommentMeta(ctx, is.ID, "Signed off qa", map[string]string{"signoff:status": "qa"}); err != nil {
		t.Fatal(err)
	}
	if err := set("validated"); err != nil {
		t.Fatalf("signed off: %v", err)
	}
}

func TestStatusGateCycleOff(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	_, b := co2Board(t) // no cycle
	is, err := b.Issues.New(ctx, issues.NewReq{Title: "Free", Body: "## Done when\n- one\n", Assign: []string{"status=ready", "risk=normal"}, Force: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.Issues.Set(ctx, issues.SetReq{Name: is.ID, Assign: []string{"status=validated"}}); err != nil {
		t.Fatalf("cycle off: %v", err)
	}
}

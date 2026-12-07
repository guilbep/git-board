package cycle

import (
	"testing"
	"time"
)

// A status moved outside the cycle's own actions crosses no gate the
// cycle defines (dc39549): forward over a gate not passed, it is held
// with the cycle's reason. Backward, or within a stage, it is free.
func TestHeld(t *testing.T) {
	t.Parallel()
	unproven := func() (bool, string) { return false, "checks not proven at 1234567: ok not run" }
	proven := func() (bool, string) { return true, "" }
	head := func(in *Input) { in.Head = "1234567890" }
	signed := func(status string) func(*Input) {
		return func(in *Input) {
			in.Signoffs = append(in.Signoffs, Signoff{Status: status, By: "alice", At: time.Unix(1, 0)})
		}
	}
	both := func(mods ...func(*Input)) func(*Input) {
		return func(in *Input) {
			for _, m := range mods {
				m(in)
			}
		}
	}
	for _, tc := range []struct {
		name     string
		in       Input
		from, to string
		proof    func() (bool, string)
		want     string
	}{
		{"no risk", input("ready", nil), "ready", "in-progress", nil, "the risk class is not set"},
		{"plan not approved", input("ready", risk("normal")), "ready", "in-progress", nil, "the plan is not approved"},
		{"plan approved", input("ready", approved("normal")), "ready", "in-progress", nil, ""},
		{"low risk", input("ready", risk("low")), "ready", "in-progress", nil, ""},
		{"a jump over the plan", input("backlog", risk("normal")), "backlog", "in-review", proven, "the plan is not approved"},
		{"unproven", input("in-progress", both(approved("normal"), head)), "in-progress", "in-review", unproven, "checks not proven at 1234567: ok not run"},
		{"proven", input("in-progress", both(approved("normal"), head)), "in-progress", "in-review", proven, ""},
		{"no branch, nothing to prove", input("in-progress", approved("normal")), "in-progress", "in-review", unproven, ""},
		{"into validation", input("in-review", approved("normal")), "in-review", "ready-for-validation", nil, ""},
		{"not signed off", input("qa", approved("normal")), "qa", "tests-metier", nil, "qa is not signed off"},
		{"signed off", input("qa", both(approved("normal"), signed("qa"))), "qa", "tests-metier", nil, ""},
		{"closing over two", input("qa", both(approved("normal"), signed("qa"))), "qa", "validated", nil, "tests-metier is not signed off"},
		{"backward", input("in-review", risk("normal")), "in-review", "in-progress", nil, ""},
		{"backward to ready", input("in-progress", nil), "in-progress", "ready", nil, ""},
		{"before ready", input("backlog", nil), "backlog", "comite", nil, ""},
	} {
		if got := Held(tc.in, tc.from, tc.to, tc.proof); got != tc.want {
			t.Errorf("%s: Held(%s → %s) = %q, want %q", tc.name, tc.from, tc.to, got, tc.want)
		}
	}
	// no validation status: in-review is left by its own sign-off
	in := input("in-review", approved("normal"))
	in.Stages = noValidation
	if got := Held(in, "in-review", "done", nil); got != "in-review is not signed off" {
		t.Errorf("no validation: %q", got)
	}
}

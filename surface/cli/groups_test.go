package cli

import (
	"strings"
	"testing"
)

// The help has every command in a group, and the groups name no other.
func TestEveryCommandHasAGroup(t *testing.T) {
	t.Parallel()
	in := map[string]bool{}
	for _, g := range groups {
		for name := range strings.FieldsSeq(g.commands) {
			in[name] = true
		}
	}
	for _, c := range newRoot().Commands() {
		if c.GroupID == "" && !c.Hidden {
			t.Errorf("%s is in no group", c.Name())
		}
		delete(in, c.Name())
	}
	for name := range in {
		t.Errorf("%s is no command", name)
	}
}

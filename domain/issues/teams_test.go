package issues

import (
	"slices"
	"strings"
	"testing"
)

func TestTeams(t *testing.T) {
	t.Parallel()
	s := &Schema{Roles: map[string]string{"pm": "claire", "reviewer": "maps"}, Teams: map[string][]string{"maps": {"alice", "bob"}}}
	if got := s.RolesFor(nil); !slices.Equal(got, []string{"pm:claire", "reviewer:alice", "reviewer:bob"}) {
		t.Errorf("an issue without its own: %v", got)
	}
	if got := s.RolesFor([]string{"reviewer:dan"}); !slices.Equal(got, []string{"pm:claire"}) {
		t.Errorf("an issue with its own reviewer: %v", got)
	}
	for _, c := range []struct {
		who, login string
		want       bool
	}{{"claire", "Claire", true}, {"claire", "bob", false}, {"maps", "BOB", true}, {"maps", "claire", false}, {"maps", "maps", false}, {"", "bob", false}, {"claire", "", false}} {
		if got := Holds(s.Teams, c.who, c.login); got != c.want {
			t.Errorf("%q is held by %q: %v", c.who, c.login, got)
		}
	}
	for wrong, teams := range map[string]map[string][]string{
		"lower-case":     {"Maps": {"alice"}},
		"one login":      {"maps": {}},
		"without @":      {"maps": {"@alice"}},
		"not \"a, b\"":   {"maps": {"a, b"}},
		"name of a team": {"maps": {"alice", "forms"}, "forms": {"bob"}},
	} {
		if err := (&Schema{Teams: teams}).checkTeams(); err == nil || !strings.Contains(err.Error(), wrong) {
			t.Errorf("%v: %v, want %q", teams, err, wrong)
		}
	}
	if err := s.checkTeams(); err != nil {
		t.Error(err)
	}
}

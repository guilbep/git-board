package forge

import (
	"testing"
)

// A table's way states the mirror's direction (ADR 0022): push, pull, or
// both; both is the empty key's value, and anything else is refused.
func TestCheckForgeWay(t *testing.T) {
	t.Parallel()
	for way, ok := range map[string]bool{"": true, "push": true, "pull": true, "both": true, "send": false, "PUSH": false, "push-pull": false} {
		f := Table{Name: "gh", Kind: "github", Project: "o/r", Way: way}
		err := checkForge(&f)
		if ok != (err == nil) {
			t.Errorf("way %q: err = %v, want ok = %v", way, err, ok)
		}
		want := way
		if want == "" {
			want = WayBoth
		}
		if err == nil && f.Direction() != want {
			t.Errorf("way %q: Direction = %q, want %q", way, f.Direction(), want)
		}
	}
}

// issue-type is GitHub's, for a select field, one field per forge, with
// values that name each value's type, two values never the same type.
func TestCheckIssueType(t *testing.T) {
	t.Parallel()
	fields := anyValue{"kind": "select", "prio": "select", "due": "date"}
	check := func(kind string, m map[string]FieldMapping) error {
		return checkMappings([]Table{{Name: "f", Kind: kind, Fields: m}}, fields)
	}
	if err := check("github", map[string]FieldMapping{"kind": {To: TargetIssueType, Values: map[string]string{"feat": "Feature"}}}); err != nil {
		t.Errorf("kind to issue-type with values: %v", err)
	}
	for name, m := range map[string]map[string]FieldMapping{
		"gitlab": {"kind": {To: TargetIssueType}},
		"date":   {"due": {To: TargetIssueType}},
		"two":    {"kind": {To: TargetIssueType}, "prio": {To: TargetIssueType}},
		"same":   {"kind": {To: TargetIssueType, Values: map[string]string{"bug": "Bug", "fix": "bug"}}},
	} {
		kind := "github"
		if name == "gitlab" {
			kind = "gitlab"
		}
		if err := check(kind, m); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// anyValue is a Fields that knows a field's type, and takes any value.
type anyValue map[string]string

func (f anyValue) Field(name string) (string, func(string) bool, bool) {
	t, ok := f[name]
	return t, func(string) bool { return true }, ok
}

// dependencies is GitHub's, for an issue field, and one field per forge
// holds the parent (sub-issues) or the blockers (dependencies).
func TestCheckLinks(t *testing.T) {
	t.Parallel()
	fields := anyValue{"parent": "issue", "blocked-by": "issue", "epic": "issue", "kind": "select"}
	check := func(kind string, m map[string]FieldMapping) error {
		return checkMappings([]Table{{Name: "f", Kind: kind, Fields: m}}, fields)
	}
	if err := check("github", map[string]FieldMapping{"parent": {To: TargetSubIssues}, "blocked-by": {To: TargetDependencies}}); err != nil {
		t.Errorf("parent to sub-issues, blocked-by to dependencies: %v", err)
	}
	for name, m := range map[string]map[string]FieldMapping{
		"gitlab":   {"blocked-by": {To: TargetDependencies}},
		"select":   {"kind": {To: TargetDependencies}},
		"two deps": {"blocked-by": {To: TargetDependencies}, "epic": {To: TargetDependencies}},
		"two subs": {"parent": {To: TargetSubIssues}, "epic": {To: TargetSubIssues}},
	} {
		kind := "github"
		if name == "gitlab" {
			kind = "gitlab"
		}
		if err := check(kind, m); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

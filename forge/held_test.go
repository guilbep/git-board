package forge

import "testing"

// fieldTypes is a Fields that knows a field's type only.
type fieldTypes map[string]string

func (f fieldTypes) Field(name string) (string, func(string) bool, bool) {
	t, ok := f[name]
	return t, nil, ok
}

// A number field named rank stays off every forge by default (GB-69): a
// select named rank, or a number of another name, keeps its type's default.
func TestDefaultTargetRank(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ kind, field, typ, want string }{
		{"github", "rank", "number", TargetNone},
		{"gitlab", "rank", "number", TargetNone},
		{"github", "rank", "select", TargetLabel},
		{"github", "est", "number", TargetLabel},
	} {
		if got := DefaultTarget(c.kind, c.field, c.typ); got != c.want {
			t.Errorf("DefaultTarget(%s, %s, %s) = %q, want %q", c.kind, c.field, c.typ, got, c.want)
		}
	}
}

// Held keeps a rank label off the forge, unless a written mapping puts the
// field back on the labels.
func TestHeldRank(t *testing.T) {
	t.Parallel()
	fields := fieldTypes{"rank": "number"}
	fs := Forges{List: []Table{{Kind: "github", Host: "github.com"}}}
	if !fs.Held(fields, nil, "github.com/o/r", "rank:1024") {
		t.Error("rank:1024 reaches GitHub by default")
	}
	fs.List[0].Fields = map[string]FieldMapping{"rank": {To: TargetLabel}}
	if fs.Held(fields, nil, "github.com/o/r", "rank:1024") {
		t.Error("a written mapping to label does not win")
	}
}

// A field whose home is the issue type keeps its label: the GitHub adapter
// turns it into the type.
func TestHeldIssueType(t *testing.T) {
	t.Parallel()
	fs := Forges{List: []Table{{Kind: "github", Host: "github.com", Fields: map[string]FieldMapping{"kind": {To: TargetIssueType}}}}}
	if fs.Held(fieldTypes{"kind": "select"}, nil, "github.com/o/r", "kind:bug") {
		t.Error("kind:bug is held off GitHub")
	}
}

// A field written as GitHub's links is held at the config: the app's sync
// decides per value. LinksOf takes the table of the exact repository. An
// issue field's default target writes nothing.
func TestHeldLinks(t *testing.T) {
	t.Parallel()
	types := fieldTypes{"parent": "issue", "blocked-by": "issue"}
	fs := Forges{List: []Table{
		{Kind: "github", Host: "github.com", Project: "o/r", Fields: map[string]FieldMapping{"parent": {To: TargetSubIssues}, "blocked-by": {To: TargetDependencies}}},
		{Kind: "github", Host: "github.com", Project: "o/other"},
	}}
	for _, l := range []string{"parent:#12", "blocked-by:GB-3", "parent:a1b2c3d4"} {
		if !fs.Held(types, nil, "github.com/o/r", l) || !fs.Held(types, nil, "github.com/o/other", l) {
			t.Errorf("%s is not held", l)
		}
	}
	if got := fs.LinksOf("github.com/o/r"); len(got) != 2 || fs.LinksOf("github.com/o/other") != nil {
		t.Errorf("LinksOf %v, the other table %v", got, fs.LinksOf("github.com/o/other"))
	}
	if got := DefaultTarget("github", "parent", "issue"); got != TargetNone {
		t.Errorf("an issue field's default on GitHub is %s, want none", got)
	}
}

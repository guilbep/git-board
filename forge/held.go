package forge

import "strings"

// ForgeOf is the forge a sync key names ("github.com/o/r"): the table
// whose host starts the key. No table for the host: a synthetic one, the
// kind from the host's first label, so that the type defaults hold for a
// project the file never named, as for one it did.
func (fs Forges) ForgeOf(key string) Table {
	for _, f := range fs.List {
		if strings.HasPrefix(strings.ToLower(key), strings.ToLower(f.Host)+"/") {
			return f
		}
	}
	kind := "github"
	if !strings.HasPrefix(strings.ToLower(key), "github.com/") {
		kind = "gitlab"
	}
	return Table{Kind: kind, Host: strings.SplitN(key, "/", 2)[0]}
}

// Target is where a field lives on forge f: its mapping's target, else,
// on GitHub, the Project when inProject says the field is there, else the
// default for its type.
func Target(fields Fields, inProject func(field string) bool, f Table, field string) string {
	if m, ok := f.Fields[field]; ok && m.To != "" {
		return m.To
	}
	if f.Kind == "github" && inProject != nil && inProject(field) {
		return TargetProject
	}
	typ, _, _ := fields.Field(field)
	return DefaultTarget(f.Kind, field, typ)
}

// DefaultTarget is the target a field of that type uses on a forge of
// that kind when nothing is written: each a free feature. The assignees
// slot is the field named assignee's; another person field lives in the
// labels. A number field named rank is the board's own order, set by a
// drag: it stays off the forge, or each drag makes a label there.
func DefaultTarget(kind, field, fieldType string) string {
	if field == "assignee" && fieldType == typePerson {
		return TargetAssignees
	}
	if field == "rank" && fieldType == typeNumber {
		return TargetNone
	}
	switch kind {
	case "gitlab":
		switch fieldType {
		case typeIteration:
			return TargetMilestone
		case typeDate:
			return TargetDueDate
		}
	default: // github, and the shape any other adapter would take
		switch fieldType {
		case typeIssue:
			return TargetSubIssues
		case typeText:
			return TargetNone
		}
	}
	return TargetLabel
}

// Links are the fields written as GitHub's own links on f, by field: an
// explicit to = "sub-issues" (the field names the parent) or "dependencies"
// (the field names the blockers). The default sub-issues target writes
// nothing: it holds the label. nil off GitHub.
func (f Table) Links() map[string]string {
	if f.Kind != "github" {
		return nil
	}
	var out map[string]string
	for name, m := range f.Fields {
		if m.To == TargetSubIssues || m.To == TargetDependencies {
			if out == nil {
				out = map[string]string{}
			}
			out[name] = m.To
		}
	}
	return out
}

// LinksOf are the Links of the table whose key is key exactly: another
// table on the same host keeps its own.
func (fs Forges) LinksOf(key string) map[string]string {
	for _, f := range fs.List {
		if strings.EqualFold(f.Host+"/"+strings.Trim(f.Project, "/"), key) {
			return f.Links()
		}
	}
	return nil
}

// IsNumberRef says whether v names an issue by its number on the same
// repository: #12.
func IsNumberRef(v string) bool {
	n, ok := strings.CutPrefix(v, "#")
	return ok && n != "" && strings.Trim(n, "0123456789") == ""
}

// typeText is a text field's type, as the issue domain spells it.
const typeText = "text"

// Held says whether the sync keeps a label off the forge of key: when its
// field's home there (Target) is not a label. The milestone is the
// forge's own, never ours. A label without a namespace is never held. The
// issue type is not held: the GitHub adapter turns its label into the type.
// A value #N of a field in Links is not held either: the adapter writes it
// as a sub-issue or a dependency. Another value of it stays here.
func (fs Forges) Held(fields Fields, inProject func(field string) bool, key, label string) bool {
	field, value, ok := strings.Cut(label, ":")
	if !ok {
		return false
	}
	field = strings.ToLower(field) // GitHub's label names ignore case
	if field == "milestone" {
		return true
	}
	if _, ok := fs.LinksOf(key)[field]; ok {
		return !IsNumberRef(value)
	}
	switch Target(fields, inProject, fs.ForgeOf(key), field) {
	case TargetLabel, TargetScopedLabel, TargetIssueType:
		return false
	}
	return true
}

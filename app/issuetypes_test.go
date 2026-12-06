package app

import (
	"maps"
	"testing"

	"github.com/guilbep/git-board/conf"
)

// IssueTypes maps each kind's stored label to its GitHub type. Flat kinds
// are plain labels, [fields.kind] options namespaced. values names a type,
// else the kind takes a capital. No issue-type target: none.
func TestIssueTypes(t *testing.T) {
	t.Parallel()
	const forges = `
[forges.gh]
kind = "github"
project = "o/r"
sync = true
[forges.gh.fields.kind]
to = "issue-type"
values = { feat = "Feature" }
`
	for _, c := range []struct {
		name, text string
		want       map[string]string
	}{
		{"flat", "[branches]\nkinds = { bug = \"bug\", feat = \"feat\" }\n" + forges, map[string]string{"bug": "Bug", "feat": "Feature"}},
		{"options", "[fields.kind]\noptions = [\"bug\", \"feat\"]\n" + forges, map[string]string{"kind:bug": "Bug", "kind:feat": "Feature"}},
		{"none", "[fields.kind]\noptions = [\"bug\"]\n[forges.gh]\nkind = \"github\"\nproject = \"o/r\"\n", nil},
	} {
		f, err := conf.Parse(conf.FileName, []byte(c.text))
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := ReadConfig(f, nil)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		// lint --create-labels makes no repository label for a kind whose
		// home is the type, and still makes the others
		key := tableKey(cfg.Forges.List[0])
		for label := range c.want {
			if !cfg.NoRepoLabel(key, label) {
				t.Errorf("%s: NoRepoLabel(%s) = false, the type replaces the label", c.name, label)
			}
		}
		if cfg.NoRepoLabel(key, "docs") || (c.want == nil && cfg.NoRepoLabel(key, "kind:bug")) {
			t.Errorf("%s: NoRepoLabel is true for a label with no type", c.name)
		}
		if got := cfg.IssueTypes(cfg.Forges.List[0]); !maps.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	if (*Config)(nil).IssueTypes(Config{}.Forges.ForgeOf("github.com/o/r")) != nil {
		t.Error("a nil Config has types")
	}
}

// A parent written as GitHub's sub-issue: a #N value goes to the adapter,
// which makes no repository label for it. Another value stays here.
func TestLinksConfig(t *testing.T) {
	t.Parallel()
	const text = `
[fields.parent]
type = "issue"
[forges.gh]
kind = "github"
project = "o/r"
sync = true
[forges.gh.fields.parent]
to = "sub-issues"
`
	f, err := conf.Parse(conf.FileName, []byte(text))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := ReadConfig(f, nil)
	if err != nil {
		t.Fatal(err)
	}
	gh := cfg.Forges.List[0]
	key := tableKey(gh)
	if got := gh.Links(); !maps.Equal(got, map[string]string{"parent": "sub-issues"}) {
		t.Errorf("Links %v", got)
	}
	if cfg.Held(key, "parent:#3") || !cfg.NoRepoLabel(key, "parent:#3") {
		t.Error("parent:#3 is held, or lint makes a repository label for it")
	}
	if !cfg.Held(key, "parent:a1b2c3d4") {
		t.Error("an id value goes to GitHub")
	}
}

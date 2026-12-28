package conf

import (
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
)

func TestPart(t *testing.T) {
	t.Parallel()
	const file = `# a comment
[views.mine]
filter = "is:open"
[release]
command = "make secret"
[views."a view"]
columns = ["id",
  "title"]
[fields.status]
options = ["b", "a"]
  [fields.status.colors]
  b = "red"
[cycle.checks.vet]
command = "make secret"
[board]
name = """
[release]
two"""
`
	got, err := Part(file, "views", "fields", "board")
	if err != nil {
		t.Fatal(err)
	}
	var all, part map[string]any
	if _, err := toml.Decode(got, &part); err != nil {
		t.Fatalf("%v in\n%s", err, got)
	}
	_, _ = toml.Decode(file, &all)
	for _, k := range []string{"views", "fields", "board"} {
		if Literal(all[k]) != Literal(part[k]) {
			t.Errorf("%s: %s, want %s", k, Literal(part[k]), Literal(all[k]))
		}
	}
	if len(part) != 3 || strings.Contains(got, "secret") || strings.Contains(got, "comment") {
		t.Errorf("more than its part:\n%s", got)
	}
	if strings.Index(got, "views.mine") > strings.Index(got, "a view") {
		t.Errorf("not in the file's order:\n%s", got)
	}
}

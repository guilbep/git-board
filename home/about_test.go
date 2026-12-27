package home

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/guilbep/git-board/forge"
)

// What a repository is, from its files alone.
func TestDescribe(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		files map[string]string
		kind  string
		text  string
		langs string
		stack string // some of it
	}{
		{"a map with a server", map[string]string{
			"frontend/package.json": `{"dependencies":{"vue":"3","maplibre-gl":"5"}}`, "frontend/src/App.vue": strings.Repeat("<p>\n", 90),
			"backend/pyproject.toml": "[project]\ndependencies = [\"fastapi[standard]>=0.1\", \"asyncpg\"]\n", "backend/app.py": strings.Repeat("x = 1\n", 90),
			"compose.yaml": "services:\n  db:\n    image: \"timescale/timescaledb:latest-pg17\"\n", "README.md": "# Heat\n\n[![ci](x)](y)\n\nHeat demand of **each** [building](https://x.example), on a map.\n",
		}, "map", "Heat demand of each building, on a map.", "Python Vue", "FastAPI MapLibre PostgreSQL TimescaleDB Vue Docker Compose"},
		{"a command with a page", map[string]string{"go.mod": "module x\n\nrequire (\n\tgithub.com/spf13/cobra v1.9.0\n)\n", "main.go": strings.Repeat("package main\n", 9), "web/package.json": `{"dependencies":{"vue":"3"}}`}, "cli", "", "Go", "Cobra Vue"},
		{"a library", map[string]string{"package.json": `{"main":"x.js","description":"Buttons for our sites","peerDependencies":{"vue":"3"}}`, "x.ts": "export {}"}, "library", "Buttons for our sites", "TypeScript", "Vue"},
		{"servers", map[string]string{"main.tf": "resource {}", "site/ansible.cfg": "[defaults]"}, "infra", "", "HCL", "Terraform Ansible"},
		{"prose", map[string]string{"README.md": "# First week\n\nWhat to do in the first week.\n"}, "docs", "What to do in the first week.", "Markdown", ""},
		{"others' code", map[string]string{"node_modules/leaflet/package.json": `{"dependencies":{"leaflet":"1"}}`, "x.py": "1"}, "", "", "Python", ""},
		{"nothing", nil, "", "", "", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got := describe(files(t, c.files))
			if got.Kind != c.kind || got.Text != c.text || strings.Join(got.Languages, " ") != c.langs {
				t.Errorf("%+v", got)
			}
			if missing := slices.DeleteFunc(strings.Fields(c.stack), func(tag string) bool {
				return slices.ContainsFunc(append(got.Languages, got.Stack...), func(s string) bool { return strings.Contains(s, tag) })
			}); len(missing) > 0 {
				t.Errorf("not in %v: %v", got.Stack, missing)
			}
		})
	}
}

func files(t *testing.T, all map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range all {
		at := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// The picture is the one its page names, and never a file from outside, a
// link, or what is no picture.
func TestIcon(t *testing.T) {
	t.Parallel()
	const svg = `<svg xmlns="http://www.w3.org/2000/svg"/>`
	out := files(t, map[string]string{"secret.svg": svg})
	for name, c := range map[string]struct {
		files map[string]string
		link  string // a link to out's file
		want  string
	}{
		"named":     {files: map[string]string{"web/index.html": `<link rel="shortcut icon" href="/icons/a.svg?v=2">`, "web/public/icons/a.svg": svg, "favicon.svg": svg}, want: "web/public/icons/a.svg"},
		"by name":   {files: map[string]string{"public/favicon.svg": svg}, want: "public/favicon.svg"},
		"outside":   {files: map[string]string{"index.html": `<link rel="icon" href="../../secret.svg">`}},
		"elsewhere": {files: map[string]string{"index.html": `<link rel="icon" href="https://x.example/a.svg">`}},
		"no svg":    {files: map[string]string{"favicon.svg": "password", "favicon.png": "password"}},
		"a link":    {link: "favicon.svg"},
	} {
		dir := files(t, c.files)
		if c.link != "" {
			if err := os.Symlink(filepath.Join(out, "secret.svg"), filepath.Join(dir, c.link)); err != nil {
				t.Skip(err)
			}
		}
		if got := describe(dir).icon; got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// What a forge says is on one line, and a topic of it is a tag that filters.
func TestSaidBy(t *testing.T) {
	t.Parallel()
	a, at := saidBy(&listedRepo{Repository: forge.Repository{About: "Soil\nof the \u202eAlps", Language: "Python", Topics: []string{"leaflet", "postgresql", "soil"}, Pushed: "2026-05-01T10:00:00Z"}})
	if a.Text != "Soil of the Alps" || a.Kind != "map" || strings.Join(a.Stack, " ") != "Leaflet PostgreSQL soil" || at.Year() != 2026 {
		t.Errorf("%+v, %s", a, at)
	}
	r := Repository{Path: "github.com/lab/soil-atlas", Level: OnlyListed, About: a}
	if !r.Matches([]string{"SOIL", "python", "postgres"}) || r.Matches([]string{"python", "go"}) || !r.Matches(nil) {
		t.Error("the words")
	}
}

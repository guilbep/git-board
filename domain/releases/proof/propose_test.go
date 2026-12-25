package proof

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

func TestPropose(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name   string
		files  map[string]string
		source string
		checks map[string]Suite
		tests  map[string]Suite
		skips  []string
	}{
		{
			name: "lefthook, as git-board's own",
			files: map[string]string{"lefthook.yml": `pre-commit:
  commands:
    gofmt:
      glob: "*.go"
      run: gofmt -l {staged_files}
    vet:
      run: go vet ./...
    typecheck:
      root: web/
      run: npm run typecheck
    both:
      run: go vet ./... && npm test
commit-msg:
  commands:
    lint:
      run: commitlint
`},
			source: "lefthook.yml",
			checks: map[string]Suite{
				"vet":       {Run: []string{"go", "vet", "./..."}},
				"typecheck": {Run: []string{"npm", "run", "typecheck"}, Dir: "web", Files: []string{"web/**"}},
			},
			skips: []string{"lint", "both", "gofmt"},
		},
		{
			name:   "co2-calculator's lefthook.yml",
			files:  map[string]string{"lefthook.yml": string(must(os.ReadFile("testdata/co2-calculator/lefthook.yml")))},
			source: "lefthook.yml",
			checks: map[string]Suite{"type-check": {Run: []string{"make", "type-check"}}},
			skips:  []string{"commitlint", "issue-from-branch", "check-secrets", "format-lint-staged", "ci-validation-protected-branches"},
		},
		{
			name:   "a Makefile",
			files:  map[string]string{"Makefile": "lint: ## lint\n\tgolangci-lint run\ntypecheck:\n\ttsc\nLINT:=x\nfmt:\n\tgofmt -w .\n"},
			source: "Makefile",
			checks: map[string]Suite{"lint": {Run: []string{"make", "lint"}}, "typecheck": {Run: []string{"make", "typecheck"}}},
		},
		{
			name:   "web/package.json",
			files:  map[string]string{"web/package.json": `{"scripts": {"typecheck": "vue-tsc", "dev": "vite"}}`, "Makefile": "build:\n\tgo build\n"},
			source: "web/package.json",
			checks: map[string]Suite{"typecheck": {Run: []string{"npm", "run", "typecheck"}, Dir: "web", Files: []string{"web/**"}}},
		},
		{
			name:   "test suites, npm init's own aside",
			files:  map[string]string{"package.json": `{"scripts": {"test": "echo \"Error: no test specified\" && exit 1"}}`, "web/package.json": `{"scripts": {"lint": "eslint", "test": "vitest"}}`},
			source: "web/package.json",
			checks: map[string]Suite{"lint": {Run: []string{"npm", "run", "lint"}, Dir: "web", Files: []string{"web/**"}}},
			tests:  map[string]Suite{"test": {Run: []string{"npm", "run", "test"}, Dir: "web", Files: []string{"web/**"}}},
		},
		{name: "nothing", checks: map[string]Suite{}},
	} {
		dir := t.TempDir()
		for p, body := range c.files {
			_ = os.MkdirAll(filepath.Dir(filepath.Join(dir, p)), 0o755)
			if err := os.WriteFile(filepath.Join(dir, p), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		p, err := Propose(dir)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		var skipped []string
		for _, s := range p.Skipped {
			skipped = append(skipped, s.Name)
		}
		slices.Sort(skipped)
		slices.Sort(c.skips)
		if c.tests != nil && !reflect.DeepEqual(p.Tests, c.tests) {
			t.Errorf("%s: suites %+v", c.name, p.Tests)
		}
		if p.Source != c.source || !reflect.DeepEqual(p.Checks, c.checks) || !slices.Equal(skipped, c.skips) {
			t.Errorf("%s: %+v", c.name, p)
		}
	}
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

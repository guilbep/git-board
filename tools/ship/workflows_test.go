package ship

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

// A workflow runs on a tag when pushed tags, a created ref or a release
// trigger it; a GitLab pipeline when a job's rule or only names tags.
func TestOnTags(t *testing.T) {
	t.Parallel()
	for raw, want := range map[string]bool{
		"on:\n  push:\n    tags: ['v*']\n":                   true,
		"on:\n  push:\n    branches: [main]\n":               false,
		"on: [push, release]\n":                              true,
		"on: create\n":                                       true,
		"on:\n  release:\n    types: [published]\n":          true,
		"on:\n  pull_request:\n  push:\n    branches: [x]\n": false,
		"not: [yaml": false,
	} {
		if got := githubOnTags(raw); got != want {
			t.Errorf("github %q = %v, want %v", raw, got, want)
		}
	}
	for raw, want := range map[string]bool{
		"build:\n  rules:\n    - if: $CI_COMMIT_TAG\n": true,
		"build:\n  only:\n    - tags\n":                true,
		"build:\n  only: [tags, main]\n":               true,
		"build:\n  only:\n    - main\n":                false,
	} {
		if got := gitlabOnTags(raw); got != want {
			t.Errorf("gitlab %q = %v, want %v", raw, got, want)
		}
	}
}

// TagBuilds reads the CI files of a commit, not of the work tree.
func TestTagBuilds(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".github/workflows/release.yml", "on:\n  push:\n    tags: ['v*']\n")
	write(".github/workflows/ci.yml", "on: [pull_request]\n")
	write(".gitlab-ci.yml", "build:\n  rules:\n    - if: $CI_COMMIT_TAG\n")
	for _, args := range [][]string{{"init", "-q"}, {"add", "."}, {"-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "ci"}} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write(".github/workflows/later.yml", "on: release\n") // not committed
	got, err := TagBuilds(t.Context(), dir, "HEAD")
	if err != nil || !slices.Equal(got, []string{".github/workflows/release.yml", ".gitlab-ci.yml"}) {
		t.Errorf("TagBuilds = %v, %v", got, err)
	}
}

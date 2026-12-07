package ship_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/guilbep/git-board/domain/releases"
	"github.com/guilbep/git-board/tools/ship"
)

func write(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for p, c := range files {
		os.MkdirAll(filepath.Dir(filepath.Join(dir, p)), 0o755)
		if err := os.WriteFile(filepath.Join(dir, p), []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// A repository's files say its images, its chart and its checks; where
// to deploy is not in them, and Discover says so.
func TestDiscover(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"frontend/Dockerfile": "FROM scratch\n", "backend/Dockerfile": "FROM scratch\n",
		"helm/Chart.yaml": "name: app\n", "Makefile": "test:\n\ttrue\n\nci: test\n",
	})
	f, err := ship.Discover(context.Background(), dir)
	want := []releases.Image{{Name: "backend", Context: "./backend"}, {Name: "frontend", Context: "./frontend"}}
	if err != nil || !reflect.DeepEqual(f.Images, want) || f.ChartPath != "./helm" || f.Checks != "make ci" || len(f.Deploy) != 0 || len(f.Environments) != 0 {
		t.Fatalf("%+v, %v", f, err)
	}
	if !strings.Contains(strings.Join(f.Missing, "\n"), "Where to deploy") {
		t.Errorf("missing = %q, want where to deploy", f.Missing)
	}
	if f, _ := ship.Discover(context.Background(), t.TempDir()); len(f.Notes) != 0 || len(f.Missing) != 1 {
		t.Errorf("an empty folder: %+v", f)
	}
}

// A workflow that uses the EPFL-ENAC deploy action names the deploy
// target, the registry, the environments, and the folders it builds.
func TestDiscoverDeployWorkflow(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"frontend/Dockerfile": "FROM scratch\n", "backend/Dockerfile": "FROM scratch\n", "docs/Dockerfile": "FROM scratch\n",
		".github/workflows/ci.yml": "jobs:\n  test:\n    runs-on: ubuntu-latest\n",
		".github/workflows/deploy.yml": `name: deploy
on:
  push:
    branches: [dev]
jobs:
  deploy:
    uses: EPFL-ENAC/epfl-enac-build-push-deploy-action/.github/workflows/deploy.yml@abc # v4
    with:
      org: epfl-acme
      repo: app
      build_context: '["./backend", "./frontend"]'
      build_args_script: |
        bash scripts/fetch-data.sh >&2
        echo "DATA_REF=dev"
`,
	})
	f, err := ship.Discover(context.Background(), dir)
	if f.Prepare != "bash scripts/fetch-data.sh >&2\necho \"DATA_REF=dev\"" {
		t.Errorf("prepare = %q, want the workflow's script", f.Prepare)
	}
	deploy := []releases.Target{{Repo: "git@github.com:EPFL-ENAC/enack8s-app-config.git", Path: "epfl-acme/app/overlays/{env}", Registry: "ghcr.io/epfl-enac/epfl-acme/app"}}
	images := []releases.Image{{Name: "backend", Context: "./backend"}, {Name: "frontend", Context: "./frontend"}}
	if err != nil || !reflect.DeepEqual(f.Deploy, deploy) || !reflect.DeepEqual(f.Images, images) || !reflect.DeepEqual(f.Environments, []string{"dev", "prod"}) {
		t.Fatalf("%+v, %v", f, err)
	}
	for _, m := range f.Missing {
		if strings.Contains(m, "Where to deploy") {
			t.Errorf("missing = %q, though the workflow says where", f.Missing)
		}
	}
}

// The same on GitLab: a CI file that includes the EPFL-ENAC component
// names the target, its registry, and the environment its job deploys to.
func TestDiscoverGitLabComponent(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"frontend/Dockerfile": "FROM scratch\n", "backend/Dockerfile": "FROM scratch\n", "docs/Dockerfile": "FROM scratch\n",
		".gitlab-ci.yml": `include:
  - component: $CI_SERVER_FQDN/EPFL-ENAC/build-push-deploy/deploy@0.5.2
    inputs:
      org: epfl-acme
      repo: app
      build_contexts: [backend, frontend]
      registries: |
        [{"prefix": "harbor.example.org/public/epfl-acme/app",
          "argo_repositories": ["EPFL-ENAC/enack8s-app-config"]}]

enac-update-manifest:
  rules:
    - if: $CI_COMMIT_BRANCH == "main"
      variables: { DEPLOY_ENV: prod }
`,
	})
	f, err := ship.Discover(context.Background(), dir)
	deploy := []releases.Target{{Repo: "git@github.com:EPFL-ENAC/enack8s-app-config.git", Path: "epfl-acme/app/overlays/{env}", Registry: "harbor.example.org/public/epfl-acme/app"}}
	images := []releases.Image{{Name: "backend", Context: "./backend"}, {Name: "frontend", Context: "./frontend"}}
	if err != nil || !reflect.DeepEqual(f.Deploy, deploy) || !reflect.DeepEqual(f.Images, images) || !reflect.DeepEqual(f.Environments, []string{"prod"}) || len(f.Missing) != 0 {
		t.Fatalf("%+v, %v", f, err)
	}
}

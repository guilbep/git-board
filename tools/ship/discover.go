package ship

import (
	"context"
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/guilbep/git-board/domain/releases"
)

// Found is what Discover proposes for [release] from a repository's
// files. A part it did not find is empty: the form keeps its own. Notes
// say where each part comes from, Missing what it could not tell.
type Found struct {
	Environments []string          `json:"environments"`
	Checks       string            `json:"checks"`
	Images       []releases.Image  `json:"images"`
	ChartPath    string            `json:"chart_path"`
	Prepare      string            `json:"prepare"`
	Remote       string            `json:"remote"` // another remote, when the configured one refuses a push
	Deploy       []releases.Target `json:"deploy"`
	Binaries     []string          `json:"binaries"`
	Notes        []string          `json:"notes"`
	Missing      []string          `json:"missing"`
}

// enacAction is the reusable workflow of EPFL-ENAC that builds the
// images of a repository and writes their digests in the overlays of
// enacConfig, at <org>/<repo>/overlays/<env>: a workflow that uses it
// names everything a deploy target needs.
// ponytail: one convention, in the code; a table in git config when a
// second team wants its own
const (
	enacAction   = "EPFL-ENAC/epfl-enac-build-push-deploy-action"
	enacConfig   = "git@github.com:EPFL-ENAC/enack8s-app-config.git"
	enacRegistry = "ghcr.io/epfl-enac"
	// the same on GitLab: a CI component, included with the same inputs
	enacComponent = "/EPFL-ENAC/build-push-deploy/"
)

var deployEnv = regexp.MustCompile(`DEPLOY_ENV:\s*["']?([A-Za-z0-9_-]+)`)

// Discover reads dir and writes nothing: the images from its
// Dockerfiles (the root's, and each folder's), the chart from helm/ or
// chart/, "make ci" when the Makefile has a ci target, the main packages
// (Infer), and from a GitHub workflow that uses enacAction the deploy
// target, the registry and the two environments it deploys to.
func Discover(ctx context.Context, dir string) (Found, error) {
	var f Found
	abs, _ := filepath.Abs(dir)
	if _, err := os.Stat(filepath.Join(dir, "Dockerfile")); err == nil {
		f.Images = append(f.Images, releases.Image{Name: filepath.Base(abs), Context: "."})
	}
	subs, _ := filepath.Glob(filepath.Join(dir, "*", "Dockerfile"))
	sort.Strings(subs)
	for _, d := range subs {
		name := filepath.Base(filepath.Dir(d))
		f.Images = append(f.Images, releases.Image{Name: name, Context: "./" + name})
	}
	if len(f.Images) > 0 {
		f.Notes = append(f.Notes, "Images: one for each Dockerfile.")
	}
	for _, c := range []string{"helm", "chart"} {
		if _, err := os.Stat(filepath.Join(dir, c, "Chart.yaml")); err == nil {
			f.ChartPath = "./" + c
			f.Notes = append(f.Notes, "Helm chart: "+c+"/Chart.yaml.")
			f.Missing = append(f.Missing, "The chart's OCI registry.")
			break
		}
	}
	if mk, err := os.ReadFile(filepath.Join(dir, "Makefile")); err == nil {
		for _, l := range strings.Split(string(mk), "\n") {
			if strings.HasPrefix(l, "ci:") {
				f.Checks = "make ci"
				f.Notes = append(f.Notes, "Checks: the Makefile has a ci target.")
			}
		}
	}
	if s, err := Infer(ctx, dir); err == nil && len(s.Binaries) > 0 {
		f.Binaries = s.Binaries
		f.Notes = append(f.Notes, "Binaries: the main packages.")
	}
	flows, _ := filepath.Glob(filepath.Join(dir, ".github", "workflows", "*.y*ml"))
	sort.Strings(flows)
	for _, w := range flows {
		if enac(&f, w) {
			break
		}
	}
	if len(f.Deploy) == 0 {
		enacGitLab(&f, filepath.Join(dir, ".gitlab-ci.yml"))
	}
	if len(f.Deploy) == 0 && len(f.Images) > 0 {
		f.Missing = append(f.Missing, "Where to deploy: the config repository, its path and the registry of the images.")
	}
	if len(f.Notes) == 0 {
		f.Missing = append(f.Missing, "Nothing to release: no Dockerfile, no chart, no main package.")
	}
	return f, nil
}

// enac fills f from the workflow file w when one of its jobs uses
// enacAction, and says whether it did.
func enac(f *Found, w string) bool {
	src, err := os.ReadFile(w)
	if err != nil {
		return false
	}
	var flow struct {
		Jobs map[string]struct {
			Uses string `yaml:"uses"`
			With struct {
				Org      string `yaml:"org"`
				Repo     string `yaml:"repo"`
				Contexts string `yaml:"build_context"`
				Script   string `yaml:"build_args_script"`
			} `yaml:"with"`
		} `yaml:"jobs"`
	}
	if yaml.Unmarshal(src, &flow) != nil {
		return false
	}
	for _, j := range flow.Jobs {
		if !strings.HasPrefix(j.Uses, enacAction+"/") || j.With.Org == "" || j.With.Repo == "" {
			continue
		}
		app := j.With.Org + "/" + j.With.Repo
		f.Deploy = []releases.Target{{Repo: enacConfig, Path: app + "/overlays/{env}", Registry: enacRegistry + "/" + app}}
		f.Environments = []string{"dev", "prod"}
		var contexts []string
		if json.Unmarshal([]byte(j.With.Contexts), &contexts) == nil && len(contexts) > 0 {
			f.Images = nil // the workflow says which folders it builds
			for _, c := range contexts {
				f.Images = append(f.Images, releases.Image{Name: path.Base(c), Context: c})
			}
		}
		f.Notes = append(f.Notes, "Deploy, registry and environments: "+filepath.Base(w)+" uses "+enacAction+" for "+app+".")
		if s := strings.TrimSpace(j.With.Script); s != "" {
			f.Prepare = s
			f.Notes = append(f.Notes, "Before the build: the build_args_script of "+filepath.Base(w)+". Read it before you save: it runs on this machine, where GITHUB_REF is empty, and its output is not given to docker as build arguments.")
		}
		return true
	}
	return false
}

// enacGitLab fills f from the GitLab CI file w when it includes
// enacComponent, and says whether it did. The registry is the first of
// the component's registries, and the config repository the first that
// registry names; a job that sets DEPLOY_ENV names an environment, and
// with none set the component's own are dev and prod.
// ponytail: an include list with a bare string in it is not read
func enacGitLab(f *Found, w string) bool {
	src, err := os.ReadFile(w)
	if err != nil {
		return false
	}
	var ci struct {
		Include []struct {
			Component string `yaml:"component"`
			Inputs    struct {
				Org        string   `yaml:"org"`
				Repo       string   `yaml:"repo"`
				Contexts   []string `yaml:"build_contexts"`
				Registries string   `yaml:"registries"`
			} `yaml:"inputs"`
		} `yaml:"include"`
	}
	if yaml.Unmarshal(src, &ci) != nil {
		return false
	}
	for _, in := range ci.Include {
		if !strings.Contains(in.Component, enacComponent) || in.Inputs.Org == "" || in.Inputs.Repo == "" {
			continue
		}
		app := in.Inputs.Org + "/" + in.Inputs.Repo
		t := releases.Target{Repo: enacConfig, Path: app + "/overlays/{env}", Registry: enacRegistry + "/" + app}
		var regs []struct {
			Prefix string   `json:"prefix"`
			Repos  []string `json:"argo_repositories"`
		}
		if json.Unmarshal([]byte(in.Inputs.Registries), &regs) == nil && len(regs) > 0 && regs[0].Prefix != "" {
			t.Registry = regs[0].Prefix
			if len(regs[0].Repos) > 0 {
				t.Repo = "git@github.com:" + regs[0].Repos[0] + ".git"
			}
		}
		f.Deploy = []releases.Target{t}
		f.Environments = nil
		for _, m := range deployEnv.FindAllStringSubmatch(string(src), -1) {
			if !slices.Contains(f.Environments, m[1]) {
				f.Environments = append(f.Environments, m[1])
			}
		}
		if len(f.Environments) == 0 {
			f.Environments = []string{"dev", "prod"}
		}
		if len(in.Inputs.Contexts) > 0 {
			f.Images = nil // the file says which folders it builds
			for _, c := range in.Inputs.Contexts {
				f.Images = append(f.Images, releases.Image{Name: path.Base(c), Context: "./" + strings.TrimPrefix(c, "./")})
			}
		}
		f.Notes = append(f.Notes, "Deploy, registry and environments: "+filepath.Base(w)+" includes the EPFL-ENAC build-push-deploy component for "+app+".")
		return true
	}
	return false
}

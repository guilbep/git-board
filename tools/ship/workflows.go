package ship

import (
	"context"
	"path"
	"regexp"
	"slices"
	"strings"

	yaml "go.yaml.in/yaml/v3"
)

// TagBuilds are the CI files at rev, in the repository at dir, that run on
// a tag (ADR 0024): a GitHub workflow on a pushed tag, a created ref or a
// published release, and a GitLab pipeline whose jobs run for tags. CI
// there builds what a cut builds: git-board doesn't compete, it says so
// before a cut. A file that doesn't parse is left out.
func TagBuilds(ctx context.Context, dir, rev string) ([]string, error) {
	out, err := Git(ctx, dir, "ls-tree", "--name-only", rev, ".github/workflows/", ".gitlab-ci.yml")
	if err != nil {
		return nil, err
	}
	var found []string
	for _, f := range strings.Fields(out) {
		raw, err := Git(ctx, dir, "show", rev+":"+f)
		if err != nil {
			return nil, err
		}
		switch ext := path.Ext(f); {
		case f == ".gitlab-ci.yml":
			if gitlabOnTags(raw) {
				found = append(found, f)
			}
		case ext == ".yml" || ext == ".yaml":
			if githubOnTags(raw) {
				found = append(found, f)
			}
		}
	}
	return found, nil
}

// githubOnTags tells whether a GitHub workflow runs on a tag: on push with
// tags, on create, or on a release.
func githubOnTags(raw string) bool {
	var wf struct {
		On yaml.Node `yaml:"on"`
	}
	if yaml.Unmarshal([]byte(raw), &wf) != nil {
		return false
	}
	tagEvent := func(name string) bool { return name == "create" || name == "release" }
	switch n := wf.On; n.Kind {
	case yaml.ScalarNode:
		return tagEvent(n.Value)
	case yaml.SequenceNode:
		return slices.ContainsFunc(n.Content, func(c *yaml.Node) bool { return tagEvent(c.Value) })
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			key, val := n.Content[i].Value, n.Content[i+1]
			if tagEvent(key) {
				return true
			}
			if key == "push" && val.Kind == yaml.MappingNode {
				for j := 0; j+1 < len(val.Content); j += 2 {
					if val.Content[j].Value == "tags" {
						return true
					}
				}
			}
		}
	}
	return false
}

// gitlabTags is a GitLab job's rule or only for tags.
var gitlabTags = regexp.MustCompile(`\$CI_COMMIT_TAG|(?m)^\s*only:\s*\n\s*-\s*tags\s*$|(?m)^\s*only:\s*\[[^\]]*\btags\b`)

// gitlabOnTags tells whether a GitLab pipeline runs a job for tags.
func gitlabOnTags(raw string) bool { return gitlabTags.MatchString(raw) }

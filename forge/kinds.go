package forge

import (
	"strings"
)

// The kinds of forge that git-board has a connector for. Gitea answers as
// Forgejo does, and is one here.
const (
	GitHub  = "github"
	GitLab  = "gitlab"
	Forgejo = "forgejo"
)

// Kinds, as a message lists them.
const Kinds = "github, gitlab or forgejo"

// Kind is the kind that a person names: gitea is forgejo. "" for none.
func Kind(named string) string {
	switch named {
	case GitHub, GitLab, Forgejo:
		return named
	case "gitea":
		return Forgejo
	}
	return ""
}

// KindOf is the kind that a host's name says, "" when it says none.
func KindOf(host string) string {
	host = strings.ToLower(host)
	first, _, _ := strings.Cut(host, ".")
	switch {
	case host == "github.com":
		return GitHub
	case strings.Contains(first, "gitlab"): // gitlab.com too
		return GitLab
	case host == "codeberg.org", strings.Contains(first, "forgejo"), strings.Contains(first, "gitea"):
		return Forgejo
	}
	return ""
}

// KindName is a kind as a person reads it.
func KindName(kind string) string {
	switch kind {
	case GitHub:
		return "GitHub"
	case GitLab:
		return "GitLab"
	case Forgejo:
		return "Forgejo"
	}
	return kind
}

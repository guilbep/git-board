package home

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/guilbep/git-board/app"
)

// Whose board a folder has. A path on a forge is no answer alone: when a
// repository is renamed, another can take the name it had. So a repository
// is known by the forge's id for it, a folder that home made is the one of
// the repository it was made for, and a person's clone the one that home
// read for it before. What is not sure is of nobody: nothing is fetched for
// it, and its row says so.

// key names a repository of an organization's host for good.
func (l *listed) key(r *listedRepo) string { return l.at().Host + " " + r.ID }

type names struct {
	now map[string]map[string]string // a path, host/path in lower case: who has it, and what it is called
	old map[string]map[string]string // who had it, or is gone with it; and what it is called now
	id  map[string]bool
}

func namesOf(lists []*listed) names {
	out := names{map[string]map[string]string{}, map[string]map[string]string{}, map[string]bool{}}
	add := func(to map[string]map[string]string, path, key, called string) {
		path = strings.ToLower(path)
		if to[path] == nil {
			to[path] = map[string]string{}
		}
		to[path][key] = called
	}
	for _, l := range lists {
		for _, r := range l.Repos {
			key := l.key(r)
			out.id[key] = true
			switch {
			case strings.HasSuffix(r.Refused, byCapitals): // its clones are the other one's
			case r.Gone:
				add(out.old, l.path(r), key, "")
			default:
				add(out.now, l.path(r), key, l.path(r))
			}
			for _, was := range r.Was {
				if !strings.EqualFold(was, r.Path) {
					add(out.old, l.at().Host+"/"+was, key, l.path(r))
				}
			}
		}
	}
	return out
}

// others says that a repository that is not key has the name now.
func (n names) others(path, key string) bool {
	for k := range n.now[strings.ToLower(path)] {
		if k != key {
			return true
		}
	}
	return false
}

// whose finds the repository of a person's clone: of, or doubt, why none
// is sure.
func (h *Home) whose(n names, c Repo) (of, doubt string) {
	if c.Origin == "" {
		return "", ""
	}
	if key := h.readFor(c); n.id[key] {
		return key, ""
	}
	path := strings.ToLower(c.Origin)
	now, old := n.now[path], n.old[path]
	all := map[string]string{}
	for _, m := range []map[string]string{old, now} {
		for k, called := range m {
			all[k] = called
		}
	}
	if len(all) == 1 {
		for k := range all {
			return k, ""
		}
	}
	if len(all) == 0 {
		return "", ""
	}
	doubt = "nothing is fetched for it: " + c.Origin + " was the name of another repository before, and this clone can be of either"
	for k, called := range old {
		if _, too := now[k]; !too && called != "" {
			doubt += ". If it is of the one called " + called + " now, set its origin to that: git remote set-url origin " + cloneURL(called)
			break
		}
	}
	return "", doubt
}

// cloneURL is app.CloneURL of host/path.
func cloneURL(called string) string {
	host, path, _ := strings.Cut(called, "/")
	return app.CloneURL(host, path)
}

func (h *Home) forFile(common string) string { return filepath.Join(h.cacheOf(common), "for") }

// readFor is the repository that home read for a clone; "" when its origin
// was changed since.
func (h *Home) readFor(c Repo) string {
	data, _ := os.ReadFile(h.forFile(c.Common))
	key, origin, _ := strings.Cut(string(data), "\n")
	if origin == "" || !strings.EqualFold(origin, c.Origin) {
		return ""
	}
	return key
}

// readsFor notes that a clone is of the repository key. What home kept
// beside it for another one goes.
func (h *Home) readsFor(c Repo, key string) error {
	data, _ := os.ReadFile(h.forFile(c.Common))
	want := key + "\n" + c.Origin
	if string(data) == want {
		return nil
	}
	if had, _, _ := strings.Cut(string(data), "\n"); had != key {
		if err := os.RemoveAll(h.copyOf(c.Common)); err != nil {
			return err
		}
	}
	return replace(h.forFile(c.Common), []byte(want))
}

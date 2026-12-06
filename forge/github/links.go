package github

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/guilbep/git-board/forge"
)

// GitHub's own links between two issues of the repository: a field whose
// home is sub-issues names the parent, one whose home is dependencies
// names the blockers (Options.Links). The value is what the field stores
// here. Options.LinkOut turns it into the other issue's number on this
// repository, and LinkIn turns a number back. The sync holds a value that
// names no issue with a copy here.

// linkOf is the target of a label's field in Options.Links, "" for
// another field, and the number on this repository of the issue its value
// names, "" for none.
func (f *Forge) linkOf(ctx context.Context, l string) (target, n string) {
	field, v, _ := strings.Cut(l, ":")
	target = f.s.links[strings.ToLower(field)]
	if target == "" {
		return "", ""
	}
	return target, f.s.linkOut(ctx, v)
}

// changeLinks writes the links that the added and removed labels stand for,
// removals first (a parent's swap), and is add and remove without them.
// A link GitHub refuses, or whose other issue it does not know or has no
// copy here, is in refused: the sync warns for that issue and goes on.
func (f *Forge) changeLinks(ctx context.Context, issue forge.Ref, n string, add, remove []string) (restAdd, restRemove, refused []string, err error) {
	if len(f.s.links) == 0 {
		return add, remove, nil, nil
	}
	self := func() (int64, error) {
		if v, err := strconv.ParseInt(issue.ID, 10, 64); err == nil {
			return v, nil
		}
		return f.dbID(ctx, n)
	}
	write := func(l string, adding bool) error {
		target, other := f.linkOf(ctx, l)
		var err error
		switch {
		case other == "": // the sync holds it: a value read before its issue went
			err = forge.ErrNotFound
			if !adding {
				err = forge.ErrRefused
			}
		case target == forge.TargetSubIssues:
			var me int64
			if me, err = self(); err != nil {
				return err
			}
			path, method := f.s.repo+"/issues/"+other+"/sub_issue", http.MethodDelete
			if adding {
				path, method = f.s.repo+"/issues/"+other+"/sub_issues", http.MethodPost
			}
			err = f.call(ctx, method, path, map[string]int64{"sub_issue_id": me}, nil)
		default: // dependencies
			var blocker int64
			if blocker, err = f.dbID(ctx, other); err == nil {
				path := f.s.repo + "/issues/" + n + "/dependencies/blocked_by"
				if adding {
					err = f.call(ctx, http.MethodPost, path, map[string]int64{"issue_id": blocker}, nil)
				} else {
					err = f.call(ctx, http.MethodDelete, path+"/"+strconv.FormatInt(blocker, 10), nil, nil)
				}
			}
		}
		switch {
		case !adding && errors.Is(err, forge.ErrNotFound): // already gone
		case errors.Is(err, forge.ErrNotFound), errors.Is(err, forge.ErrRefused):
			refused = append(refused, l)
		case err != nil:
			return err
		}
		return nil
	}
	ours := func(l string) bool {
		field, _, _ := strings.Cut(l, ":")
		return f.s.links[strings.ToLower(field)] != ""
	}
	for _, l := range remove {
		if ours(l) {
			if err := write(l, false); err != nil {
				return add, remove, nil, err
			}
		}
	}
	for _, l := range add {
		if ours(l) {
			if err := write(l, true); err != nil {
				return add, remove, nil, err
			}
		}
	}
	return slices.DeleteFunc(slices.Clone(add), ours), slices.DeleteFunc(slices.Clone(remove), ours), refused, nil
}

// dbID is the database id of issue number n, which GitHub's links take: as
// last read, else read now.
func (f *Forge) dbID(ctx context.Context, n string) (int64, error) {
	f.s.mu.Lock()
	v, ok := f.s.ids[n]
	f.s.mu.Unlock()
	if ok {
		return v, nil
	}
	var gi ghIssue
	if err := f.call(ctx, http.MethodGet, f.s.repo+"/issues/"+n, nil, &gi); err != nil {
		return 0, err
	}
	f.s.mu.Lock()
	f.s.ids[n] = gi.ID
	f.s.mu.Unlock()
	return gi.ID, nil
}

// readLinks puts the issue's links in its labels, in place of any real
// label of those fields. The parent comes from parent_issue_url, with no
// request. The blockers come through one listing, only when the summary
// counts some.
func (f *Forge) readLinks(ctx context.Context, gi ghIssue, is *forge.Issue) error {
	is.Labels = slices.DeleteFunc(is.Labels, func(l string) bool {
		field, _, _ := strings.Cut(l, ":")
		return f.s.links[strings.ToLower(field)] != ""
	})
	for field, target := range f.s.links {
		switch target {
		case forge.TargetSubIssues:
			if n, ok := f.numberHere(gi.ParentURL); ok {
				is.Labels = append(is.Labels, field+":"+f.s.linkIn(ctx, field, strconv.Itoa(gi.Number), n))
			}
		case forge.TargetDependencies:
			if gi.Deps == nil || gi.Deps.BlockedBy == 0 {
				continue
			}
			bs, err := pages(ctx, f, f.s.repo+"/issues/"+strconv.Itoa(gi.Number)+"/dependencies/blocked_by", func(b ghIssue) int64 { return b.ID })
			if err != nil {
				return err
			}
			for _, b := range bs {
				if f.inRepo(b.APIURL) { // a blocker elsewhere has no #N here
					is.Labels = append(is.Labels, field+":"+f.s.linkIn(ctx, field, strconv.Itoa(gi.Number), strconv.Itoa(b.Number)))
				}
			}
		}
	}
	return nil
}

// numberHere is the number an issue's API URL names, when the issue is in
// this repository: a parent elsewhere has no #N here.
func (f *Forge) numberHere(u string) (string, bool) {
	base, n, ok := strings.Cut(u, "/issues/")
	if !ok || n == "" || strings.Trim(n, "0123456789") != "" || !f.inRepo(base+"/issues/") {
		return "", false
	}
	return n, true
}

// inRepo says whether an issue's API URL is under this repository.
func (f *Forge) inRepo(u string) bool {
	base, _, _ := strings.Cut(u, "/issues/")
	return strings.HasSuffix(strings.ToLower(base), "/"+strings.ToLower(f.s.project))
}

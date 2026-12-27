package gitlab

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/guilbep/git-board/forge"
)

// The issues of a group's projects, to read: a page is one GET. Pages are
// asked for by time and number, never by a link of an answer.

func (g *Group) page(ctx context.Context, at string, c forge.Cursor) (got []glIssue, last int64, more bool, err error) {
	q := url.Values{"scope": {"all"}, "order_by": {"updated_at"}, "sort": {"asc"},
		"per_page": {strconv.Itoa(forge.PerPage)}, "page": {strconv.Itoa(max(c.Page, 1))}}
	if c.Since > 0 {
		q.Set("updated_after", time.Unix(c.Since, 0).UTC().Format(time.RFC3339))
	}
	h, err := g.f.call(ctx, http.MethodGet, g.f.p.root+at, q, nil, &got)
	var times []time.Time
	for _, x := range got {
		times = append(times, x.UpdatedAt)
	}
	return got, forge.Last(times), h.Get("X-Next-Page") != "" || len(got) >= forge.PerPage, err
}

// Changed is a page of the ids of the projects with an issue that changed.
func (g *Group) Changed(ctx context.Context, c forge.Cursor) (ids []string, next forge.Cursor, more bool, err error) {
	got, last, more, err := g.page(ctx, "/groups/"+url.PathEscape(g.path)+"/issues", c)
	if err != nil {
		return nil, c, false, err
	}
	for _, x := range got {
		if x.Project == 0 {
			return nil, c, false, fmt.Errorf("gitlab: the list of %s does not say whose its issues are: %w", g.path, forge.ErrNotFound)
		}
		ids = append(ids, strconv.FormatInt(x.Project, 10))
	}
	return ids, c.After(last, more), more, nil
}

func projectAt(r forge.Repository) string { return "/projects/" + url.PathEscape(r.ID) + "/issues" }

// Issues is a page of a project's issues, without the confidential ones.
func (g *Group) Issues(ctx context.Context, r forge.Repository, c forge.Cursor) (out []forge.Listed, next forge.Cursor, more bool, err error) {
	got, last, more, err := g.page(ctx, projectAt(r), c)
	if err != nil {
		return nil, c, false, err
	}
	for _, x := range got {
		if x.Confidential {
			continue
		}
		is := x.issue()
		if err := forge.Belongs(r, is, x.UpdatedAt); err != nil {
			return nil, c, false, err
		}
		if x.Closed != nil && is.Status == "closed" {
			is.Changed = map[string]int64{"status": x.Closed.Unix()}
		}
		out = append(out, forge.Listed{Issue: is, Comments: x.Notes})
	}
	return out, c.After(last, more), more, nil
}

// Comments are an issue's, without system and internal notes, a GET for a
// hundred notes.
func (g *Group) Comments(ctx context.Context, r forge.Repository, number string) ([]forge.Comment, error) {
	var out []forge.Comment
	for page := 1; page <= forge.MostComments/forge.PerPage; page++ {
		var got []note
		h, err := g.f.call(ctx, http.MethodGet, g.f.p.root+projectAt(r)+"/"+url.PathEscape(number)+"/notes",
			url.Values{"sort": {"asc"}, "order_by": {"created_at"}, "per_page": {strconv.Itoa(forge.PerPage)}, "page": {strconv.Itoa(page)}}, nil, &got)
		if err != nil {
			return nil, err
		}
		for _, n := range got {
			if !n.System && !n.Internal && !n.Confidential {
				out = append(out, n.comment())
			}
		}
		if h.Get("X-Next-Page") == "" {
			break
		}
	}
	return out, nil
}

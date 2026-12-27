package github

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/guilbep/git-board/forge"
)

// The issues of an owner's repositories, to read: a page is one GET. A
// repository is asked for by its id, as its name can be another one's by
// now. Pages are asked for by time and number, never by a link of an answer.

// quiet are the small answers, for all owners of the process: what did not
// change costs nothing of the limit when it is asked again.
var quiet = taggedAnswers{most: 16 << 10}

func (o *Owner) page(ctx context.Context, at string, q url.Values, c forge.Cursor, out any) (more bool, err error) {
	q.Set("sort", "updated")
	q.Set("direction", "asc")
	q.Set("per_page", strconv.Itoa(forge.PerPage))
	q.Set("page", strconv.Itoa(max(c.Page, 1)))
	if c.Since > 0 {
		// "after the given time", the documentation says: a second before is
		// right whether that second is in or not
		q.Set("since", time.Unix(c.Since-1, 0).UTC().Format(time.RFC3339))
	}
	h, err := o.f.ask(ctx, http.MethodGet, o.f.s.api+at+"?"+q.Encode(), nil, out)
	return strings.Contains(h.Get("Link"), `rel="next"`), err // a page can be short of what the token can't see
}

// Changed is a page of the ids of the repositories with an issue that
// changed. It can lack some: those of an organization that the account is no
// member of.
func (o *Owner) Changed(ctx context.Context, c forge.Cursor) (ids []string, next forge.Cursor, more bool, err error) {
	var got []struct {
		Updated     time.Time `json:"updated_at"`
		PullRequest *struct{} `json:"pull_request"`
		Repository  struct {
			ID int64 `json:"id"`
		} `json:"repository"`
	}
	more, err = o.page(ctx, "/orgs/"+url.PathEscape(o.login)+"/issues", url.Values{"filter": {"all"}, "state": {"all"}}, c, &got)
	if err != nil {
		return nil, c, false, err
	}
	var times []time.Time
	for _, x := range got {
		times = append(times, x.Updated)
		if x.Repository.ID == 0 || x.Updated.IsZero() {
			return nil, c, false, fmt.Errorf("github: the list of %s does not say whose its issues are: %w", o.login, forge.ErrNotFound)
		}
		if x.PullRequest == nil {
			ids = append(ids, id(x.Repository.ID))
		}
	}
	return ids, c.After(forge.Last(times), more), more, nil
}

// in asks for something of a repository by its id: do hears the address. That
// address is in GitHub's guide to its pages, and not in its reference. Where
// it answers that there is nothing, the repository is asked for by its name,
// and each time only once that name was seen to be the one of the same id:
// it can be another's by now.
func (o *Owner) in(ctx context.Context, r forge.Repository, do func(at string) error) error {
	var err error
	if !o.byName {
		if err = do("/repositories/" + url.PathEscape(r.ID)); !errors.Is(err, forge.ErrNotFound) || errors.Is(err, forge.ErrMoved) {
			return err
		}
	}
	owner, repo, _ := strings.Cut(r.Path, "/")
	at := "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo)
	var now struct {
		ID int64 `json:"id"`
	}
	if serr := o.f.call(ctx, http.MethodGet, o.f.s.api+at, nil, &now); serr != nil {
		return cmp.Or(err, serr)
	}
	if id(now.ID) != r.ID {
		return fmt.Errorf("github: %s is another repository now: %w", r.Path, forge.ErrNotFound)
	}
	nerr := do(at)
	o.byName = o.byName || nerr == nil
	return nerr
}

// Issues is a page of a repository's issues, without pull requests.
func (o *Owner) Issues(ctx context.Context, r forge.Repository, c forge.Cursor) (out []forge.Listed, next forge.Cursor, more bool, err error) {
	var got []ghIssue
	err = o.in(ctx, r, func(at string) (err error) {
		got = nil
		more, err = o.page(ctx, at+"/issues", url.Values{"state": {"all"}}, c, &got)
		return err
	})
	if err != nil {
		return nil, c, false, err
	}
	var times []time.Time
	for _, gi := range got {
		times = append(times, gi.Updated)
		if gi.PullRequest != nil {
			continue
		}
		is := gi.issue(ghTimes{})
		if err := forge.Belongs(r, is, gi.Updated); err != nil {
			return nil, c, false, err
		}
		// when these changed is a request more: at the last change at the
		// latest
		delete(is.Changed, "title")
		delete(is.Changed, "body")
		if gi.State == "open" {
			delete(is.Changed, "status")
		}
		out = append(out, forge.Listed{Issue: is, Comments: gi.Comments})
	}
	return out, c.After(forge.Last(times), more), more, nil
}

// Comments are an issue's, a GET for a hundred.
func (o *Owner) Comments(ctx context.Context, r forge.Repository, number string) (out []forge.Comment, err error) {
	err = o.in(ctx, r, func(at string) (err error) {
		out, err = o.comments(ctx, at+"/issues/"+url.PathEscape(number)+"/comments")
		return err
	})
	return out, err
}

func (o *Owner) comments(ctx context.Context, of string) ([]forge.Comment, error) {
	var out []forge.Comment
	for page := 1; ; page++ {
		var got []ghComment
		at := fmt.Sprintf("%s%s?per_page=%d&page=%d", o.f.s.api, of, forge.PerPage, page)
		if err := o.f.call(ctx, http.MethodGet, at, nil, &got); err != nil {
			return nil, err
		}
		for _, x := range got {
			out = append(out, x.comment())
		}
		if len(got) < forge.PerPage || len(out) >= forge.MostComments {
			return out, nil
		}
	}
}

// AllComments is a page of the comments of a repository, of its pull
// requests too: GitHub does not say which is which.
func (o *Owner) AllComments(ctx context.Context, r forge.Repository, c forge.Cursor) (out []forge.CommentOn, next forge.Cursor, more bool, err error) {
	var got []struct {
		ghComment
		Issue string `json:"issue_url"`
	}
	err = o.in(ctx, r, func(at string) (err error) {
		got = nil
		more, err = o.page(ctx, at+"/issues/comments", url.Values{}, c, &got)
		return err
	})
	if err != nil {
		return nil, c, false, err
	}
	var times []time.Time
	for _, x := range got {
		times = append(times, x.Updated)
		n := path.Base(x.Issue)
		if _, err := strconv.Atoi(n); err != nil || x.ID == 0 || x.Updated.IsZero() {
			return nil, c, false, fmt.Errorf("github: comment %d of %s names no issue", x.ID, r.Path)
		}
		out = append(out, forge.CommentOn{Number: n, Comment: x.comment()})
	}
	return out, c.After(forge.Last(times), more), more, nil
}

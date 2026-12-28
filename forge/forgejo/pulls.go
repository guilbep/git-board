package forgejo

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/guilbep/git-board/forge"
)

// The pull requests that the cycle's gate reads and moves (forge.Puller), in
// forge.PR's words.

var _ forge.Puller = (*Forge)(nil)

type side struct {
	Branch string `json:"label"` // stays when the branch is gone: ref is then refs/pull/<n>/head
	SHA    string `json:"sha"`
	Repo   int64  `json:"repo_id"`
}

type pull struct {
	Number      int       `json:"number"`
	URL         string    `json:"html_url"`
	State       string    `json:"state"`
	Draft       bool      `json:"draft"`
	Merged      bool      `json:"merged"`
	Mergeable   bool      `json:"mergeable"`
	Title       string    `json:"title"`
	Body        string    `json:"body"`
	User        user      `json:"user"`
	Head        side      `json:"head"`
	Base        side      `json:"base"`
	MergeCommit string    `json:"merge_commit_sha"`
	Requested   []user    `json:"requested_reviewers"`
	Updated     time.Time `json:"updated_at"`
}

func (p pull) key() int64 { return int64(p.Number) }

// justNow is how long the forge can take to try a merge. It says until then
// that the pull request can't be merged, as it does of one with conflicts.
const justNow = 10 * time.Second

func (p pull) pr(now time.Time) *forge.PR {
	out := &forge.PR{Number: p.Number, URL: p.URL, State: strings.ToUpper(p.State), Draft: p.Draft, Title: p.Title, Body: text(p.Body),
		Base: p.Base.Branch, Head: p.Head.SHA, Author: p.User.Login, Mergeable: "CONFLICTING", MergeState: "DIRTY"}
	switch {
	case p.Merged:
		out.State, out.MergeCommit = "MERGED", p.MergeCommit
	case p.Mergeable:
		out.Mergeable, out.MergeState = "MERGEABLE", "CLEAN"
	case p.Draft: // the forge does not try to merge one
		out.Mergeable, out.MergeState = "MERGEABLE", "DRAFT"
	case now.Sub(p.Updated) < justNow:
		out.Mergeable, out.MergeState = "UNKNOWN", "UNKNOWN"
	}
	for _, u := range p.Requested {
		out.Requested = append(out.Requested, u.Login)
	}
	return out
}

// closedPages is how many pages of closed pull requests are looked through, the
// last changed first: the forge has no filter by branch.
const closedPages = 4

// FindPR is the pull request whose head is branch, in this repository: the open
// one, else the newest; nil for none.
func (f *Forge) FindPR(ctx context.Context, branch string) (*forge.PR, error) {
	is := func(p pull) bool { return p.Head.Branch == branch && p.Head.Repo == p.Base.Repo }
	open, err := pages[pull](ctx, f, f.p.api+"/pulls", url.Values{"state": {"open"}}, 0)
	if err != nil {
		return nil, err
	}
	if i := slices.IndexFunc(open, is); i >= 0 {
		return f.gate(ctx, open[i])
	}
	closed, err := pages[pull](ctx, f, f.p.api+"/pulls", url.Values{"state": {"closed"}, "sort": {"recentupdate"}}, closedPages)
	if err != nil {
		return nil, err
	}
	closed = slices.DeleteFunc(closed, func(p pull) bool { return !is(p) })
	if len(closed) == 0 {
		return nil, nil
	}
	newest := slices.MaxFunc(closed, func(a, b pull) int { return cmp.Compare(a.Number, b.Number) })
	out := newest.pr(time.Now())
	forge.Gate(out, nil)
	return out, nil
}

type review struct {
	ID        int64  `json:"id"`
	User      user   `json:"user"`
	State     string `json:"state"`
	Commit    string `json:"commit_id"`
	Official  bool   `json:"official"`
	Dismissed bool   `json:"dismissed"`
}

func (r review) key() int64 { return r.ID }

// gate is an open pull request with its checks, its reviews and the base's
// rules.
func (f *Forge) gate(ctx context.Context, p pull) (*forge.PR, error) {
	out := p.pr(time.Now())
	var st struct {
		Statuses []struct {
			State   string `json:"status"`
			Context string `json:"context"`
			URL     string `json:"target_url"`
		} `json:"statuses"`
	}
	if err := f.call(ctx, http.MethodGet, f.p.api+"/commits/"+url.PathEscape(p.Head.SHA)+"/status", nil, nil, &st); err != nil && !errors.Is(err, forge.ErrNotFound) {
		return nil, err
	}
	for _, s := range st.Statuses {
		c := forge.Check{Name: s.Context, State: "failure"}
		switch s.State {
		case "success", "warning", "skipped":
			c.State = "success"
		case "pending":
			c.State = "pending"
		}
		if u, err := url.Parse(s.URL); err == nil && s.URL != "" { // of an action of its own it is a path
			if u.Host == "" {
				u.Scheme, u.Host = f.p.scheme, f.p.host
			}
			c.URL = u.String()
		}
		out.Checks = append(out.Checks, c)
	}
	reviews, err := pages[review](ctx, f, fmt.Sprintf("%s/pulls/%d/reviews", f.p.api, p.Number), nil, 0)
	if err != nil {
		return nil, err
	}
	approvals := map[string]bool{}
	for _, r := range reviews { // oldest first: the last word of each person counts
		state := map[string]string{"APPROVED": "APPROVED", "REQUEST_CHANGES": "CHANGES_REQUESTED"}[r.State]
		if state == "" {
			continue
		}
		if r.Dismissed {
			state = "DISMISSED"
		}
		out.Reviews = slices.DeleteFunc(out.Reviews, func(x forge.Review) bool { return x.Login == r.User.Login })
		out.Reviews = append(out.Reviews, forge.Review{Login: r.User.Login, State: state, Commit: r.Commit})
		approvals[r.User.Login] = state == "APPROVED" && r.Official
	}
	var base struct {
		Protected bool     `json:"protected"`
		Check     bool     `json:"enable_status_check"`
		Contexts  []string `json:"status_check_contexts"`
		Approvals int      `json:"required_approvals"`
		CanMerge  *bool    `json:"user_can_merge"`
	}
	if err := f.call(ctx, http.MethodGet, f.p.api+"/branches/"+url.PathEscape(p.Base.Branch), nil, nil, &base); err != nil && !errors.Is(err, forge.ErrNotFound) {
		return nil, err
	}
	var required []string
	if base.Check {
		required = requiredOf(base.Contexts, out.Checks)
	}
	if base.Approvals > 0 {
		n := 0
		for _, yes := range approvals {
			if yes {
				n++
			}
		}
		out.Decision = "REVIEW_REQUIRED"
		if n >= base.Approvals {
			out.Decision = "APPROVED"
		}
		if slices.ContainsFunc(out.Reviews, func(r forge.Review) bool { return r.State == "CHANGES_REQUESTED" }) {
			out.Decision = "CHANGES_REQUESTED"
		}
	}
	good := func(name string) bool {
		return slices.ContainsFunc(out.Checks, func(c forge.Check) bool { return c.Name == name && c.State == "success" })
	}
	if out.MergeState == "CLEAN" && (out.Decision != "" && out.Decision != "APPROVED" || base.CanMerge != nil && !*base.CanMerge ||
		slices.ContainsFunc(required, func(name string) bool { return !good(name) })) {
		out.MergeState = "BLOCKED"
	}
	forge.Gate(out, required)
	return out, nil
}

// requiredOf are the names of the checks that the base asks for. It can ask by
// a pattern, as ci/*: those are the checks that it matches, else itself.
func requiredOf(patterns []string, checks []forge.Check) []string {
	var out []string
	for _, p := range patterns {
		any := false
		for _, c := range checks {
			if ok, _ := path.Match(p, c.Name); ok || c.Name == p {
				any = true
				if !slices.Contains(out, c.Name) {
					out = append(out, c.Name)
				}
			}
		}
		if !any {
			out = append(out, p)
		}
	}
	return out
}

// OpenPR opens a pull request from head into base.
func (f *Forge) OpenPR(ctx context.Context, head, base, title, body string) (*forge.PR, error) {
	var p pull
	in := map[string]string{"head": head, "base": base, "title": title, "body": body}
	if err := f.call(ctx, http.MethodPost, f.p.api+"/pulls", nil, in, &p); err != nil {
		return nil, err
	}
	out := p.pr(time.Now())
	forge.Gate(out, nil)
	return out, nil
}

// EditPR sets a pull request's title and description.
func (f *Forge) EditPR(ctx context.Context, number int, title, body string) error {
	return f.call(ctx, http.MethodPatch, fmt.Sprintf("%s/pulls/%d", f.p.api, number), nil, map[string]string{"title": title, "body": body}, nil)
}

// MergePR merges a pull request with a merge commit if its head is still sha.
// The forge asks to try again while it still looks whether it can: nothing is
// merged then.
func (f *Forge) MergePR(ctx context.Context, number int, sha string) error {
	for try := 0; ; try++ {
		err := f.call(ctx, http.MethodPost, fmt.Sprintf("%s/pulls/%d/merge", f.p.api, number), nil, map[string]string{"Do": "merge", "head_commit_id": sha}, nil)
		if err == nil || try == 5 || !errors.Is(err, forge.ErrRefused) || !strings.Contains(err.Error(), "try again later") {
			return err
		}
		if err := f.p.sleep(ctx, time.Second); err != nil {
			return err
		}
	}
}

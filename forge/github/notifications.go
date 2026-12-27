package github

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/guilbep/git-board/forge"
)

// noticeReasons are GitHub's, in words. "subscribed" is not among them: a
// repository that one only watches says nothing to them.
var noticeReasons = map[string]string{
	"review_requested": "asks for your review", "assign": "assigned to you", "mention": "mentioned you", "team_mention": "mentioned your team",
	"author": "something new on yours", "comment": "something new where you wrote", "state_change": "something new on what you closed or opened",
}

// Notices are the login's unread notifications on issues and pull requests.
// It asks once, and never again after a failure: a refresh comes back. since
// is what the last answer said, and an unchanged list then costs no rate
// limit. Nothing is marked as read there.
func (o *Owner) Notices(ctx context.Context, since string) (forge.Notices, error) {
	var out forge.Notices
	for page := 1; ; page++ {
		h, got, err := o.notifications(ctx, page, since)
		if err != nil {
			return forge.Notices{}, err
		}
		if page == 1 {
			seconds, _ := strconv.Atoi(h.Get("X-Poll-Interval"))
			out.Wait = time.Duration(min(max(seconds, 60), 24*60*60)) * time.Second
			if out.Since = h.Get("Last-Modified"); got == nil {
				out.Same, out.Since = true, since
				return out, nil
			}
		}
		for _, n := range got {
			number, err := strconv.Atoi(path.Base(n.Subject.URL))
			pull := n.Subject.Type == "PullRequest"
			if err != nil || !pull && n.Subject.Type != "Issue" || n.Reason == "subscribed" {
				continue
			}
			out.Items = append(out.Items, forge.Notice{ID: n.ID, Path: n.Repository.FullName, Pull: pull, Number: number, Title: n.Subject.Title,
				What: cmp.Or(noticeReasons[n.Reason], "something new"), Updated: n.Updated})
		}
		if len(got) == 0 || !strings.Contains(h.Get("Link"), `rel="next"`) {
			return out, nil
		}
		if page == forge.MaxNotices {
			out.Cut = true
			return out, nil
		}
		since = "" // of the first page alone: the others are read with it
	}
}

type notification struct {
	ID      string    `json:"id"`
	Reason  string    `json:"reason"`
	Updated time.Time `json:"updated_at"`
	Subject struct {
		Title string `json:"title"`
		URL   string `json:"url"`
		Type  string `json:"type"`
	} `json:"subject"`
	Repository struct {
		FullName string `json:"full_name"`
	} `json:"repository"`
}

// notifications is one page, nil when nothing changed since.
func (o *Owner) notifications(ctx context.Context, page int, since string) (http.Header, []notification, error) {
	u := fmt.Sprintf("%s/notifications?per_page=50&page=%d", o.f.s.api, page)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+o.f.token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "git-board")
	if since != "" {
		req.Header.Set("If-Modified-Since", since)
	}
	resp, err := o.f.s.client.Do(req) // which follows no redirect
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	switch {
	case err != nil:
		return nil, nil, err
	case resp.StatusCode == http.StatusNotModified && since != "":
		return resp.Header, nil, nil
	case resp.StatusCode != http.StatusOK:
		var e struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(data, &e)
		wait, limited := rateLimited(resp.StatusCode, resp.Header, e.Message, o.f.s.now())
		if limited {
			forge.Waiting(ctx, forge.Wait{Forge: o.f.Key(), Why: "GitHub's rate limit", For: wait})
		}
		err := statusError(http.MethodGet, u, resp.StatusCode, e.Message, limited)
		if errors.Is(err, forge.ErrRefused) || errors.Is(err, forge.ErrNotFound) && !errors.Is(err, forge.ErrMoved) {
			err = fmt.Errorf("%w (%w)", forge.ErrNoList, err)
		}
		return nil, nil, err
	}
	var got []notification
	if err := json.Unmarshal(data, &got); err != nil {
		return nil, nil, fmt.Errorf("github: GET %s: %w", u, err)
	}
	if got == nil { // null
		return nil, nil, fmt.Errorf("github: GET %s: the answer is no list", u)
	}
	return resp.Header, got, nil
}

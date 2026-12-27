package gitlab

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/guilbep/git-board/forge"
)

// actions are why GitLab made a to-do, in words.
var actions = map[string]string{
	"review_requested": "asks for your review", "approval_required": "asks for your approval", "assigned": "assigned to you",
	"mentioned": "mentioned you", "directly_addressed": "mentioned you", "build_failed": "its pipeline failed", "unmergeable": "can't be merged",
	"review_submitted": "was reviewed", "marked": "you added it to your to-dos", "merge_train_removed": "left the merge train",
}

type todo struct {
	ID     int64  `json:"id"`
	Action string `json:"action_name"`
	Type   string `json:"target_type"`
	Target struct {
		IID   int    `json:"iid"`
		Title string `json:"title"`
	} `json:"target"`
	Author struct {
		Username string `json:"username"`
	} `json:"author"`
	Project struct {
		Path string `json:"path_with_namespace"`
	} `json:"project"`
	Created time.Time `json:"created_at"`
	Updated time.Time `json:"updated_at"`
}

// Notices are the login's pending to-dos on issues and merge requests.
// GitLab says neither that nothing changed nor how often to ask (a minute, as
// GitHub's: the groups of one host share the list): since is
// not used. Nothing is marked as done there.
func (g *Group) Notices(ctx context.Context, _ string) (forge.Notices, error) {
	out := forge.Notices{Wait: time.Minute}
	seen := map[int64]bool{} // a page read after a change can repeat the last one's
	for page := 1; ; page++ {
		var got []todo
		h, err := g.f.call(ctx, http.MethodGet, g.f.p.root+"/todos", url.Values{"state": {"pending"}, "per_page": {"100"}, "page": {strconv.Itoa(page)}}, nil, &got)
		if err != nil {
			if errors.Is(err, forge.ErrRefused) || errors.Is(err, forge.ErrNotFound) && !errors.Is(err, forge.ErrMoved) {
				err = fmt.Errorf("%w (%w)", forge.ErrNoList, err)
			}
			return forge.Notices{}, err
		}
		if got == nil { // null, or no body
			return forge.Notices{}, errors.New("gitlab: GET /todos: the answer is no list")
		}
		for _, t := range got {
			pull := t.Type == "MergeRequest"
			if seen[t.ID] || t.Target.IID <= 0 || !pull && t.Type != "Issue" && t.Type != "WorkItem" { // an issue is a work item too
				continue
			}
			seen[t.ID] = true
			at := t.Updated
			if at.IsZero() {
				at = t.Created
			}
			out.Items = append(out.Items, forge.Notice{ID: strconv.FormatInt(t.ID, 10), Path: t.Project.Path, Pull: pull, Number: t.Target.IID, Title: t.Target.Title,
				What: cmp.Or(actions[t.Action], "something new"), Who: t.Author.Username, Updated: at})
		}
		if next, _ := strconv.Atoi(h.Get("X-Next-Page")); next <= page || len(got) == 0 {
			return out, nil
		}
		if page == forge.MaxNotices {
			out.Cut = true
			return out, nil
		}
	}
}

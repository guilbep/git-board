package httpapi

import (
	"context"
	"errors"
	"github.com/guilbep/git-board/app"
	"net/http"
)

// The changes of an issue's branch at Review (docs/rewrite/api.md, route
// 50's neighbours): the files, then one file's diff on a click. A range's
// commits never change, so its head and base are the ETag, and a page
// that read it once gets 304.

type branchChangesReq struct {
	ID          string `path:"id"`
	Commit      string `query:"commit"` // one commit of the branch; none: the whole branch
	Since       string `query:"since"`  // what changed since the commit a review read
	Path        string `query:"path"`   // the file route's: one of the list's paths
	IfNoneMatch string `header:"If-None-Match"`
}

// changesTag is a range's version: from and to name it whole.
func changesTag(from, to string) string {
	return from[:min(12, len(from))] + "." + to[:min(12, len(to))]
}

// cyclePlan is the plan's Markdown, to edit it.
func cyclePlan(ctx context.Context, r struct {
	ID string `path:"id"`
}) (app.PlanText, error) {
	return board(ctx).Plan(ctx, r.ID)
}

func cycleChanges(ctx context.Context, r branchChangesReq) (Reply, error) {
	c, err := board(ctx).CycleChanges(ctx, r.ID, r.Commit, r.Since)
	if err != nil {
		return Reply{}, err
	}
	tag := changesTag(c.From, c.To)
	if c.Since != "" { // its files are the branch's alone, which its base decides
		tag = changesTag(c.From, c.To) + "." + c.Base[:min(12, len(c.Base))]
	}
	if r.IfNoneMatch != "" && version(r.IfNoneMatch) == tag {
		return Reply{Status: http.StatusNotModified, ETag: tag}, nil
	}
	return Reply{ETag: tag, Body: c}, nil
}

func cycleFileDiff(ctx context.Context, r branchChangesReq) (Reply, error) {
	if r.Path == "" {
		return Reply{}, invalid("path", errNoPath)
	}
	d, err := board(ctx).CycleFileDiff(ctx, r.ID, r.Commit, r.Since, r.Path)
	if err != nil {
		return Reply{}, err
	}
	return Reply{Body: d}, nil
}

var errNoPath = errors.New("which file? path names one of the changes' files")

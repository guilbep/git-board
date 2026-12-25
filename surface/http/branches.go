package httpapi

import (
	"context"
	"net/http"
)

// An issue's branches (api.md): the chips of its head, with the cycle on
// or off, and the next one, made and pushed from the page.

type issueBranchesReq struct {
	ID string `path:"id"`
}

func issueBranches(ctx context.Context, r issueBranchesReq) (Reply, error) {
	l, err := board(ctx).ReadIssueBranches(ctx, r.ID)
	return Reply{Body: l}, err
}

type createBranchReq struct {
	ID   string `path:"id"`
	Name string `json:"name"` // "": the one suggested
}

func createBranch(ctx context.Context, r createBranchReq) (Reply, error) {
	l, err := board(ctx).CreateIssueBranch(ctx, r.ID, r.Name)
	return Reply{Status: http.StatusCreated, Body: l}, err
}

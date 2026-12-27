package httpapi

import (
	"context"

	"github.com/guilbep/git-board/home"
)

// The look of the pages, kept at this computer for home and all its boards.
// Who is at another one keeps theirs in the browser.

type looksRes struct {
	Here bool `json:"here"` // the choice is kept here
	home.Looks
}

func looks(ctx context.Context, _ struct{}) (looksRes, error) {
	if !fromHere(ctx) {
		return looksRes{}, nil
	}
	l, err := home.ReadLooks()
	return looksRes{Here: true, Looks: l}, err
}

type lookReq struct {
	Look string `json:"look"` // one of home.LookIDs
}

func keepLook(ctx context.Context, r lookReq) (looksRes, error) {
	if err := runsCode(ctx, "the theme is kept"); err != nil {
		return looksRes{}, err
	}
	if err := home.KeepLook(ctx, r.Look); err != nil {
		return looksRes{}, on("look", err)
	}
	return looks(ctx, struct{}{})
}

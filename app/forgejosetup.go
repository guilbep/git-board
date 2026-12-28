package app

import (
	"context"
	"fmt"
	"regexp"

	"github.com/guilbep/git-board/forge/forgejo"
)

// what a shell reads as it is, between quotes
var plainSecret = regexp.MustCompile(`^[A-Za-z0-9_=.+/-]+$`)

// PrepareForgejo makes what a Library needs at a Forgejo (forgejo.Prepare).
func PrepareForgejo(ctx context.Context, at, admin, password, board string, organizations []string) (forgejo.Prepared, error) {
	got, err := forgejo.Prepare{At: at, Admin: admin, Password: password, Board: board, Organizations: organizations}.Do(ctx)
	if err != nil {
		return forgejo.Prepared{}, err
	}
	for _, s := range []string{got.Token, got.ClientID, got.ClientSecret} {
		if !plainSecret.MatchString(s) {
			return forgejo.Prepared{}, fmt.Errorf("%s gave a secret that is no plain word", at)
		}
	}
	return got, nil
}

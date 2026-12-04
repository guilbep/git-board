package app

import (
	"net/url"
	"testing"
)

// A GitLab account's picture is one of the forge's uploads: the server
// fetches it for the page as it fetches an issue's pictures, from the
// board's GitLab hosts alone.
func TestAvatarIsForgeMedia(t *testing.T) {
	t.Parallel()
	u, _ := url.Parse("https://gitlab.epfl.ch/uploads/-/system/user/avatar/7/avatar.png")
	if !ForgeMedia(u, []string{"gitlab.epfl.ch"}) {
		t.Error("a GitLab avatar on the board's host is not fetched")
	}
	if ForgeMedia(u, nil) {
		t.Error("a GitLab avatar on a host that is no forge of the board is fetched")
	}
}

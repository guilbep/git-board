package ship_test

import (
	"testing"

	"github.com/guilbep/git-board/hermetic"
	"github.com/guilbep/git-board/tools/ship/shiptest"
)

// TestMain keeps the tests off the network and the user's tokens, and
// sets NewRunner's identity once, so its tests run in parallel.
func TestMain(m *testing.M) {
	shiptest.SetIdentity()
	hermetic.Run(m)
}

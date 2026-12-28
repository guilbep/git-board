package issues

import (
	"context"

	"github.com/guilbep/git-board/domain/people"
	"github.com/guilbep/git-board/kernel"
)

// Seal is what a change's signature says (docs/spec/forge.md, Signed
// changes).
type Seal struct {
	State string `json:"state"`
	// By is the signer as the signers file names them; Agent is the agent
	// whose key it is, "" for the person's own.
	By    string `json:"by,omitempty"`
	Agent string `json:"agent,omitempty"`
	Why   string `json:"why,omitempty"` // unlisted, bad: why
}

// A Seal's states.
const (
	SealGood     = "good"     // its author's, by a key the project lists as theirs
	SealUnlisted = "unlisted" // a good signature by a key that the project does not list as theirs
	SealBad      = "bad"      // the signature is not one of this change
	SealNone     = "none"
)

// Taken is the delete of a comment: who made it, and its signature.
type Taken struct {
	Author people.Who
	Seal   *Seal
}

// Seals reads the signatures against the project's signers file.
type Seals interface {
	// Of reads one issue's operations, each in the order of its log: what
	// its signature says. A change copied beside itself counts once.
	Of(issue kernel.ID) func(e kernel.Entry, author people.Who) *Seal
	// Mark names the file read: a thread kept holds while it stays.
	Mark() string
}

func (s *Service) seals(ctx context.Context) Seals {
	if s.Seals == nil {
		return nil
	}
	return s.Seals(ctx)
}

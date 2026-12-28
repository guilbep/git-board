package kernel

import (
	"context"
	"strings"

	"github.com/guilbep/git-board/kernel/pack"
)

// Signer signs the payload of one write, the pack of ops: the signature in
// base64, "" to write it without one. An error refuses the write.
type Signer func(ctx context.Context, ops []Op, payload []byte) (string, error)

// unsigned is a write that its signer refused: the error is the signer's, for
// the person to read as it is.
type unsigned struct{ error }

type signerKey struct{}

// Signing is ctx for the writes of a person who signs. The kernel signs
// nothing by itself: a sync writes what a forge says, and that is nobody's
// signature here.
func Signing(ctx context.Context, s Signer) context.Context {
	if s == nil {
		return ctx
	}
	return context.WithValue(ctx, signerKey{}, s)
}

// Payload is what a signature of a pack signs: the entity, and every byte of
// the pack but the signature. id is "" for the first pack, whose hash is the
// entity's id: a signature never fits another entity.
func Payload(kind string, id ID, body []byte) []byte {
	if id == "" {
		id = "new"
	}
	return append([]byte("git-board-change/v1\n"+kind+" "+string(id)+"\n"), body...)
}

// Signed is what the signature of an operation's pack signs, and the
// signature; "" for an operation without one. id is its entity's.
func Signed(kind string, id ID, e Entry) (payload []byte, sig string) {
	if e.Pack == nil {
		return nil, ""
	}
	body, sig := pack.Unsealed(e.Pack)
	if sig == "" {
		return nil, ""
	}
	if first, _, _ := strings.Cut(string(e.ID), ":"); ID(first) == id {
		id = ""
	}
	return Payload(kind, id, body), sig
}

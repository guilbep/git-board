package kernel

import (
	"bytes"
	"context"
	"slices"
	"strings"

	"github.com/guilbep/git-board/kernel/pack"
)

// Signer signs the payload of one write, the pack of ops: the signature in
// base64, "" to write it without one. A person who is asked, and answers in a
// later request, signed the payload of the first one: the signer then gives
// that one (SameWrite), and it is what is written. An error refuses the write.
type Signer func(ctx context.Context, ops []Op, payload []byte) (sig string, signed []byte, err error)

// SameWrite says two payloads write the same on the same version of an entity,
// at two times: all but the operations' time, and a first pack's nonce.
func SameWrite(a, b []byte) bool {
	ha, pa, ok := cutPayload(a)
	hb, pb, ok2 := cutPayload(b)
	if !ok || !ok2 || !bytes.Equal(ha, hb) {
		return false
	}
	x, err := pack.Decode(pa)
	y, err2 := pack.Decode(pb)
	return err == nil && err2 == nil && x.Clock == y.Clock && slices.EqualFunc(x.Ops, y.Ops, func(m, n Op) bool {
		return m.Kind == n.Kind && m.Author == n.Author && m.Origin == nil && n.Origin == nil && bytes.Equal(m.Data, n.Data)
	})
}

// cutPayload is a payload's head, which names the entity, and its pack.
func cutPayload(p []byte) (head, body []byte, ok bool) {
	i := bytes.IndexByte(p, '\n')
	if i < 0 {
		return nil, nil, false
	}
	j := bytes.IndexByte(p[i+1:], '\n')
	if j < 0 {
		return nil, nil, false
	}
	return p[:i+j+2], p[i+j+2:], true
}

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

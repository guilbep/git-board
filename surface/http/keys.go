package httpapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"

	"github.com/guilbep/git-board/app"
)

// Settings › Keys: who can sign a change, and what this computer signs. A
// write says whose decision counts: it passes the code gate, as the signers
// of the checks do.

func readKeys(ctx context.Context, _ none) (Reply, error) {
	k, err := board(ctx).Keys(ctx)
	return Reply{Body: k}, err
}

func (s *Server) addKey(ctx context.Context, r signerReq) (Reply, error) {
	return s.keys(ctx, "a key is added", func(b *app.Board) error { return b.AddKey(ctx, r.Name, r.Key) })
}

func (s *Server) removeKey(ctx context.Context, r removeSignerReq) (Reply, error) {
	return s.keys(ctx, "a key is removed", func(b *app.Board) error { return b.RemoveKey(r.Key) })
}

type keysReq struct {
	// Key, in base64, counts until the day Until; Signs is what this
	// computer signs; Required is [signing] required.
	Key      string `json:"key"`
	Until    string `json:"until"`
	Signs    string `json:"signs"`
	Required *bool  `json:"required"`
}

func (s *Server) patchKeys(ctx context.Context, r keysReq) (Reply, error) {
	return s.keys(ctx, "what is signed changes", func(b *app.Board) error {
		if r.Key != "" {
			if err := b.EndKey(r.Key, r.Until); err != nil {
				return err
			}
		}
		if r.Signs != "" {
			if err := b.SetSigns(ctx, r.Signs); err != nil {
				return err
			}
		}
		if r.Required != nil {
			return b.SetSignedOnly(*r.Required)
		}
		return nil
	})
}

func (s *Server) keys(ctx context.Context, what string, write func(*app.Board) error) (Reply, error) {
	return s.guarded(ctx, what, write, func(b *app.Board) (any, error) { return b.Keys(ctx) })
}

// passkeyOf reads what a page says of its passkey: X-Git-Board-Passkey is its
// host name, that a passkey belongs to, and X-Git-Board-Signature the answer to
// a 428 "passkey", {id, auth, client, sig} in base64.
func passkeyOf(ctx context.Context, r *http.Request) context.Context {
	host := r.Header.Get("X-Git-Board-Passkey")
	if host == "" || r.Method == http.MethodGet {
		return ctx
	}
	p := app.Passkey{Host: host}
	var a struct {
		ID string `json:"id"`
		app.Assertion
	}
	if raw, err := base64.StdEncoding.DecodeString(r.Header.Get("X-Git-Board-Signature")); err == nil && json.Unmarshal(raw, &a) == nil && a.ID != "" {
		p.ID, p.Answer = a.ID, &a.Assertion
	}
	return app.WithPasskey(ctx, p)
}

package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/guilbep/git-board/domain/people"
	"github.com/guilbep/git-board/domain/sign"
	"github.com/guilbep/git-board/kernel"
)

// Passkeys (docs/spec/forge.md, People without a key): a person without an SSH
// key here signs a decision in the browser. The write is prepared, and refused
// with what to sign (NeedsPasskey); the page asks its person, and sends the
// same request with the answer. What was signed is then what is written. The
// server keeps no key.

// Passkey is what a request says of the browser it comes from.
type Passkey struct {
	Host   string // the page's host name: a passkey belongs to one
	ID     string // Answer's NeedsPasskey
	Answer *sign.Assertion
}

var errOtherPasskey = errors.New("this passkey is not one that the project lists for you")

// Assertion is a passkey's answer.
type Assertion = sign.Assertion

type passkeyKey struct{}

// WithPasskey is ctx for a request of a page that can ask for a passkey.
func WithPasskey(ctx context.Context, p Passkey) context.Context {
	return context.WithValue(ctx, passkeyKey{}, &p)
}

// NeedsPasskey is a write that waits for the passkey of its person. Nothing
// was written.
type NeedsPasskey struct {
	ID        string `json:"id"`
	Challenge []byte `json:"challenge"` // what the passkey signs
	What      string `json:"what"`      // the decision, in words
}

func (n *NeedsPasskey) Error() string { return "this " + n.What + " waits for your passkey" }

// asked are the writes that wait, a few minutes.
type asked struct {
	mu sync.Mutex
	of map[string]askedWrite
}

type askedWrite struct {
	payload []byte
	at      time.Time
}

// askedFor is how long a person has, and askedMost how many writes wait: the
// oldest go.
const (
	askedFor  = 5 * time.Minute
	askedMost = 200
)

func (a *asked) keep(payload []byte) string {
	h := sha256.Sum256(payload)
	id := hex.EncodeToString(h[:])
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.of == nil {
		a.of = map[string]askedWrite{}
	}
	for k, w := range a.of {
		if time.Since(w.at) > askedFor {
			delete(a.of, k)
		}
	}
	for len(a.of) >= askedMost {
		oldest := ""
		for k, w := range a.of {
			if oldest == "" || w.at.Before(a.of[oldest].at) {
				oldest = k
			}
		}
		delete(a.of, oldest)
	}
	a.of[id] = askedWrite{payload, time.Now()}
	return id
}

// take is the write that id names, once; nil when it waited too long.
func (a *asked) take(id string) []byte {
	a.mu.Lock()
	defer a.mu.Unlock()
	w, ok := a.of[id]
	delete(a.of, id)
	if !ok || time.Since(w.at) > askedFor {
		return nil
	}
	return w.payload
}

// passkeysOf are the passkeys of a person that belong to a host, as the base
// lists them.
func (s *seals) passkeysOf(who people.Who, host string) (keys []ssh.PublicKey) {
	for _, l := range s.lines {
		if h := sign.PasskeyHost(l.Key); h == "" || !strings.EqualFold(h, host) || !l.For(sign.Namespace) {
			continue
		}
		for _, n := range l.Names {
			if isWho(n, who) {
				keys = append(keys, l.Key)
				break
			}
		}
	}
	return keys
}

// signInBrowser is the signature of a decision by its person's passkey, and
// the payload signed. ok is false when there is none to ask for.
func (b *Board) signInBrowser(ctx context.Context, what string, payload []byte) (sig string, signed []byte, ok bool, err error) {
	p, _ := ctx.Value(passkeyKey{}).(*Passkey)
	if p == nil || p.Host == "" {
		return "", nil, false, nil
	}
	who, known, err := b.People.WhoAmI(ctx)
	if err != nil || !known {
		return "", nil, false, err
	}
	s := b.signersAtBase(ctx)
	keys := s.passkeysOf(who, p.Host)
	if len(keys) == 0 {
		return "", nil, false, nil
	}
	if p.Answer != nil {
		answer := p.Answer
		p.Answer = nil // one answer signs one write
		if signed := b.asked.take(p.ID); signed != nil && kernel.SameWrite(signed, payload) {
			for _, k := range keys {
				sig, err := answer.Signature(k, sign.Namespace)
				if err != nil {
					return "", nil, false, usagef("%v", err)
				}
				if _, err := sign.Verify(s.lines, sign.Namespace, signed, sig, time.Now()); err == nil {
					return sig, signed, true, nil
				}
			}
			return "", nil, false, &Error{Class: Forbidden, Err: errOtherPasskey}
		}
		// the issue moved meanwhile, or it waited too long: asked again
	}
	return "", nil, false, &NeedsPasskey{ID: b.asked.keep(payload), Challenge: sign.Blob(sign.Namespace, payload), What: what}
}

package app

import (
	"context"
	gosync "sync"
	"time"

	"github.com/guilbep/git-board/store/git"
)

// An exchange is one command's talk with a remote. Its first step brings
// all that the steps read, in one fetch: each connection costs a person
// 0.2 to 0.5 s over ssh, and a sync had seven of them. The steps after read
// the copies here.

// exchangeFor is how long what a fetch brought is not asked again: a sync's
// push comes at once after its pull, or after the forges' minutes.
const exchangeFor = 3 * time.Second

type exchange struct {
	mu     gosync.Mutex
	at     map[string]time.Time // by remote: when its board was fetched
	seq    map[string]bool      // by remote: its numbers' copy is still true
	proofs map[string]error     // by remote: how fetching its proofs went
}

type exchangeKey struct{}

// exchanging is ctx in an exchange: the one it is in already, else a new one.
func exchanging(ctx context.Context) context.Context {
	if exchangeOf(ctx) != nil {
		return ctx
	}
	return context.WithValue(ctx, exchangeKey{}, &exchange{at: map[string]time.Time{}, seq: map[string]bool{}, proofs: map[string]error{}})
}

func exchangeOf(ctx context.Context) *exchange {
	x, _ := ctx.Value(exchangeKey{}).(*exchange)
	return x
}

func (x *exchange) knows(remote string) bool {
	if x == nil {
		return false
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	at, ok := x.at[remote]
	return ok && time.Since(at) < exchangeFor
}

func (x *exchange) knowsSeq(remote string) bool {
	if !x.knows(remote) {
		return false
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.seq[remote]
}

func (x *exchange) setSeq(remote string, known bool) {
	if x != nil {
		x.mu.Lock()
		x.seq[remote] = known
		x.mu.Unlock()
	}
}

// forget has the next step ask the remote again.
func (x *exchange) forget(remote string) {
	if x != nil {
		x.mu.Lock()
		delete(x.at, remote)
		x.mu.Unlock()
	}
}

// bring fetches the remote's whole board to its copies here, unless this
// exchange just did: the kinds, the mark of a board started over, the
// numbers, and beside it the proofs.
func (b *Board) bring(ctx context.Context, x *exchange, g *git.Store, remote string) error {
	if x.knows(remote) {
		return nil
	}
	at := time.Now()
	proofs := make(chan error, 1)
	go func() { proofs <- b.fetchProofs(ctx, remote) }()
	err := g.FetchWith(ctx, remote, []string{resetRef, seqRef}, Kinds...)
	perr := <-proofs
	if err != nil {
		return err
	}
	x.mu.Lock()
	x.at[remote], x.seq[remote], x.proofs[remote] = at, true, perr
	x.mu.Unlock()
	return nil
}

// brought are how the proofs came with the board.
func (x *exchange) broughtProofs(remote string) error {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.proofs[remote]
}

// push sends what this clone has and the remote's copies here lack.
func (b *Board) push(ctx context.Context, g *git.Store, remote string) error {
	x := exchangeOf(ctx)
	if !x.knows(remote) {
		return g.Push(ctx, remote, Kinds...)
	}
	err := g.PushChanged(ctx, remote, Kinds...)
	if err != nil {
		x.forget(remote)
	}
	return err
}

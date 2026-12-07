package forge

import (
	"context"
	"time"

	"github.com/guilbep/git-board/obs"
)

// Outage is how long a read waits out a dropped connection or a server
// error, in waits doubling from a second to OutageStep: a Wi-Fi drop, a
// laptop asleep. A write is never tried again: the forge may have made it.
const (
	Outage     = 5 * time.Minute
	OutageStep = 30 * time.Second
)

// Backoff is the wait before a read's next try after fails failures, and
// whether the outage, with waited already waited, has room for it.
func Backoff(fails int, waited time.Duration) (time.Duration, bool) {
	d := min(time.Second<<min(fails, 5), OutageStep)
	return d, waited+d <= Outage
}

// Wait is an adapter waiting before it asks again: its project's key, why
// ("GitHub doesn't answer"), and for how long.
type Wait struct {
	Forge, Why string
	For        time.Duration
}

type waitsKey struct{}

// WithWaits is ctx, through which the adapters tell hear each wait.
func WithWaits(ctx context.Context, hear func(Wait)) context.Context {
	return context.WithValue(ctx, waitsKey{}, hear)
}

// Waiting tells ctx's hearer, if any, of a wait.
func Waiting(ctx context.Context, w Wait) {
	obs.Event(ctx, "waiting", obs.String("forge", w.Forge), obs.String("why", w.Why), obs.Int("ms", w.For.Milliseconds()))
	if hear, ok := ctx.Value(waitsKey{}).(func(Wait)); ok {
		hear(w)
	}
}

type refusedKey struct{}

// WithRefused is ctx, through which the adapters tell hear each token a
// forge refused (a 401): the host and the login it was looked up for.
func WithRefused(ctx context.Context, hear func(host, login string)) context.Context {
	return context.WithValue(ctx, refusedKey{}, hear)
}

// TokenRefused tells ctx's hearer, if any, that host refused login's token.
func TokenRefused(ctx context.Context, host, login string) {
	if hear, ok := ctx.Value(refusedKey{}).(func(host, login string)); ok {
		hear(host, login)
	}
}

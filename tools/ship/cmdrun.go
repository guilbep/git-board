package ship

import (
	"context"
	"sync"
)

// cmdRun is what one command of the Runner's learns once and keeps till it
// ends: each config repo, opened and fetched once, and the ancestry of two
// commits. A config repo's writes push, which moves its origin/<branch>
// too, so what the command reads after its own write is fresh. The next
// command fetches again.
type cmdRun struct {
	mu        sync.Mutex
	repos     map[string]*ConfigRepo // by URL
	ancestors map[[3]string]bool     // dir, a, b: full commit ids only
}

type runKey struct{}

// withRun starts a command's run in ctx, unless one runs already.
func withRun(ctx context.Context) context.Context {
	if runOf(ctx) != nil {
		return ctx
	}
	return context.WithValue(ctx, runKey{}, &cmdRun{repos: map[string]*ConfigRepo{}, ancestors: map[[3]string]bool{}})
}

func runOf(ctx context.Context) *cmdRun {
	r, _ := ctx.Value(runKey{}).(*cmdRun)
	return r
}

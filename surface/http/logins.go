package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/guilbep/git-board/app"
)

// The logins (7226651): what the server knows of each syncing forge's
// posting token, from Check's own look (ForgeStatuses with check) at
// startup, after a login, and on a page's focus, and from any 401 a forge
// answers meanwhile. Only a bad login is kept. A good one, and one the
// server can't ask (no network), say nothing. GET /api/sync carries
// them, and a change is a sync event, so a page asks nothing more.

// Login is a forge's posting token that the forge refused, or that is
// missing on a forge of .git-board.toml.
type Login struct {
	Forge  string `json:"forge"`
	Kind   string `json:"kind"`
	Host   string `json:"host"`
	Login  string `json:"login,omitempty"`
	State  string `json:"state"`            // refused or missing
	Reason string `json:"reason,omitempty"` // what the forge answered
	Source string `json:"source,omitempty"` // where the refused token came from
	Device bool   `json:"device,omitempty"` // a login in the browser fixes it (the device flow)
}

type logins struct {
	mu      sync.Mutex
	bad     []Login
	forges  []app.ForgeStatus // the last look's forges: a 401 finds its forge here
	at      time.Time         // when the last look started
	running bool
	again   bool           // a look asked while one ran: one more after it
	closed  bool           // the server closed: no look starts
	looks   sync.WaitGroup // the looks started in the background
}

// loginCheckFor bounds a look: offline, a forge's read retries for minutes.
var loginCheckFor = 10 * time.Second

// CheckLogins is the look at startup, in the background: it holds the
// board as a read does, and asks each forge over the network after.
func (s *Server) CheckLogins(ctx context.Context) { s.checkLogins(ctx, true) }

// lookLater looks again in the background, as checkLogins does. Close
// cuts it and waits for it: a look that outlived its server would use a
// closed board, and the package's doors as they are then.
func (s *Server) lookLater(ctx context.Context, force bool) {
	l := &s.logins
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return
	}
	l.looks.Add(1)
	go func() {
		defer l.looks.Done()
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		go func() {
			select {
			case <-s.done:
				cancel()
			case <-ctx.Done():
			}
		}()
		s.checkLogins(ctx, force)
	}()
}

// endLooks is Close's: no look starts after it, and it waits for the
// ones running.
func (s *Server) endLooks() {
	s.logins.mu.Lock()
	s.logins.closed = true
	s.logins.mu.Unlock()
	s.logins.looks.Wait()
}

// checkLogins looks again: force after a login, else at most once a
// minute (a page's focus).
func (s *Server) checkLogins(ctx context.Context, force bool) {
	l := &s.logins
	l.mu.Lock()
	if l.running {
		l.again = l.again || force
		l.mu.Unlock()
		return
	}
	if !force && time.Since(l.at) < time.Minute {
		l.mu.Unlock()
		return
	}
	l.running = true
	l.mu.Unlock()
	for {
		l.mu.Lock()
		l.at, l.again = time.Now(), false
		l.mu.Unlock()
		s.lookAtLogins(ctx)
		l.mu.Lock()
		if !l.again {
			l.running = false
			l.mu.Unlock()
			return
		}
		l.mu.Unlock()
	}
}

func (s *Server) lookAtLogins(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, loginCheckFor)
	defer cancel()
	h := s.boards.get()
	list, err := h.b.ForgeStatuses(ctx, true)
	s.boards.release(h)
	if err != nil {
		return // unknown: nothing is said
	}
	if ctx.Err() != nil { // timed out: unknown, but a later 401 finds its forge
		s.logins.mu.Lock()
		s.logins.forges = list
		s.logins.mu.Unlock()
		return
	}
	s.setLogins(ctx, list, badLogins(list))
}

// noteLogins keeps what Check (GET /api/forges/auth?check=1) saw.
func (s *Server) noteLogins(ctx context.Context, list []app.ForgeStatus) {
	s.setLogins(ctx, list, badLogins(list))
}

// badLogins are the posting tokens of syncing forges that the forge
// refused, or that are missing on a forge the file names.
func badLogins(list []app.ForgeStatus) []Login {
	out := []Login{}
	for _, f := range list {
		if !f.Sync {
			continue
		}
		for _, t := range f.Tokens {
			l := Login{Forge: f.Name, Kind: f.Kind, Host: f.Host, Login: t.Login, Device: f.Device}
			switch {
			case t.Role != "posting":
				continue
			case t.Refused:
				l.State, l.Reason, l.Source = "refused", app.NoCredentials(t.Error), t.Source
			case !t.Found && !f.Discovered:
				l.State = "missing"
			default:
				continue
			}
			out = append(out, l)
		}
	}
	return out
}

func (s *Server) setLogins(ctx context.Context, forges []app.ForgeStatus, bad []Login) {
	l := &s.logins
	l.mu.Lock()
	changed := !slices.Equal(l.bad, bad)
	l.bad, l.forges = bad, forges
	l.mu.Unlock()
	if changed {
		s.publish(ctx, Event{Kind: "sync"})
	}
}

// tokenRefused is a forge's 401 during use: the posting token of each
// syncing forge on host looked up for login is refused, at once.
func (s *Server) tokenRefused(ctx context.Context, host, login string) {
	l := &s.logins
	l.mu.Lock()
	bad := slices.Clone(l.bad)
	for _, f := range l.forges {
		if f.Host != host || !f.Sync || slices.ContainsFunc(bad, func(b Login) bool { return b.Forge == f.Name && b.State == "refused" }) {
			continue
		}
		for _, t := range f.Tokens {
			if t.Role == "posting" && t.Login == login {
				bad = slices.DeleteFunc(bad, func(b Login) bool { return b.Forge == f.Name })
				bad = append(bad, Login{Forge: f.Name, Kind: f.Kind, Host: f.Host, Login: login, State: "refused", Reason: "the forge answered 401 Bad credentials", Source: t.Source, Device: f.Device})
			}
		}
	}
	forges := l.forges
	l.mu.Unlock()
	s.setLogins(ctx, forges, bad)
}

// badLoginsNow is a copy of what the server knows is bad.
func (s *Server) badLoginsNow() []Login {
	s.logins.mu.Lock()
	defer s.logins.mu.Unlock()
	return slices.Clone(s.logins.bad)
}

// errLogin is the sync's early refusal: a forge the run needs has a
// token the server knows is bad. Unknown never refuses.
func errLogin(l Login) error {
	what := "No token for " + kindWord(l.Kind)
	if l.State == "refused" {
		what = kindWord(l.Kind) + " refused your token"
	}
	return &coded{code: "login", status: http.StatusConflict, err: fmt.Errorf("%s (forge %s): log in again in Settings › Sync › Tokens, then sync", what, l.Forge)}
}

func kindWord(k string) string {
	switch k {
	case "github":
		return "GitHub"
	case "gitlab":
		return "GitLab"
	}
	return k
}

// loginBlocks is the first known-bad login of the forges a run needs: the
// ones it names, else every syncing forge.
func (s *Server) loginBlocks(ctx context.Context, named []string) error {
	bad := s.badLoginsNow()
	if len(bad) == 0 {
		return nil
	}
	tables, err := board(ctx).Forges(ctx, func(string) {})
	if err != nil {
		return nil // the run says it
	}
	for _, t := range tables {
		if len(named) > 0 && !slices.Contains(named, t.Name) || len(named) == 0 && !t.Sync {
			continue
		}
		if i := slices.IndexFunc(bad, func(l Login) bool { return l.Forge == t.Name }); i >= 0 {
			return errLogin(bad[i])
		}
	}
	return nil
}

// recheckLogins is POST /api/logins/check: a page got the focus back, a
// minute or more after it opened. The server looks again, in the
// background, at most once a minute. The answer comes as a sync event.
func (s *Server) recheckLogins(ctx context.Context, _ none) (Reply, error) {
	s.lookLater(context.WithoutCancel(ctx), false)
	return Reply{Status: http.StatusAccepted}, nil
}

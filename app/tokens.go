package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/guilbep/git-board/domain/people"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/forgejo"
	"github.com/guilbep/git-board/forge/github"
	"github.com/guilbep/git-board/forge/gitlab"
	"github.com/guilbep/git-board/kernel"

	"sync/atomic"
)

// The forges' tokens (ADR 0010): from the environment, else git's
// credential helper, else (GitHub) gh's login; git-board keeps none. What forge status and forge
// login are, and the settings' Add a forge with a token, as v1's
// cmd/git-board/forgeauth.go.

// TokenStatus is one account's token on a forge: found or not, where,
// and, checked, whose the forge says it is. Never the token.
type TokenStatus struct {
	Login  string `json:"login"`            // the account it is looked up for; "" for any
	Role   string `json:"role"`             // posting (the forge's table's login) or you
	Found  bool   `json:"found"`            // a token was found
	Source string `json:"source,omitempty"` // an environment variable, git's credential helper, or gh's login
	Owner  string `json:"owner,omitempty"`  // checked: the login the forge says the token is
	Error  string `json:"error,omitempty"`  // checked: what the forge answered instead
	// Refused, checked: the forge said the token is bad (GitHub's 401),
	// not a network error or another answer
	Refused bool `json:"refused,omitempty"`
}

// ForgeStatus is a forge and its tokens.
type ForgeStatus struct {
	Name       string        `json:"name"`
	Kind       string        `json:"kind"`
	Host       string        `json:"host"`
	Project    string        `json:"project"`
	Sync       bool          `json:"sync"`
	Way        string        `json:"way"`                  // push, pull, or both
	Discovered bool          `json:"discovered,omitempty"` // found in the git remotes, not in .git-board.toml
	Device     bool          `json:"device,omitempty"`     // can log in in the browser (the device flow, DeviceLogin)
	Tokens     []TokenStatus `json:"tokens"`
}

// The forges' doors, which tests replace: the token git-board finds for
// login on f, the login a forge says f's token for login is, and git
// credential approve.
var (
	FindToken = func(ctx context.Context, f forge.Table, login string) (string, error) {
		switch f.Kind {
		case "gitlab":
			return gitlab.Token(ctx, baseURL(f), login)
		case "forgejo":
			return forgejo.Token(ctx, baseURL(f), login)
		}
		return github.Token(ctx, f.Host, login)
	}
	ForgeOwner = func(ctx context.Context, f forge.Table, login string) (string, error) {
		f.Sync = true
		f.Login = login
		fs, err := (&Board{keeps: &keeps{}}).OpenForges(ctx, []forge.Table{f})
		if err != nil {
			return "", err
		}
		a, err := fs[0].Forge.Me(ctx)
		return a.Login, err
	}
	ApproveToken = func(ctx context.Context, baseURL, login, token string) error {
		u, err := url.Parse(baseURL)
		if err != nil || u.Host == "" || strings.ContainsAny(u.Host+login+token, "\r\n\x00") {
			return errors.New("bad host, login or token")
		}
		_, err = forge.Credential(ctx, "approve", "protocol="+u.Scheme+"\nhost="+u.Host+"\nusername="+login+"\npassword="+token+"\n\n")
		return err
	}
)

// ForgeStatuses lists the forges (FoundForges: nothing asked of a forge)
// and, for each, whether a token is found for its posting account and
// for your own account on its host, and where. check asks each forge
// whose each token is.
func (b *Board) ForgeStatuses(ctx context.Context, check bool) ([]ForgeStatus, error) {
	forges, err := b.FoundForges(ctx, func(string) {})
	if err != nil {
		return nil, err
	}
	out := []ForgeStatus{}
	for _, f := range forges {
		st := ForgeStatus{Name: f.Name, Kind: f.Kind, Host: f.Host, Project: cmp.Or(f.Path, f.Project), Sync: f.Sync, Way: f.Direction(), Discovered: f.Discovered, Device: DeviceLogin(f)}
		logins := [][2]string{{f.Login, "posting"}}
		if mine := b.myLogin(ctx, f.Host); mine != "" && mine != f.Login {
			logins = append(logins, [2]string{mine, "you"})
		}
		for _, l := range logins {
			ts := TokenStatus{Login: l[0], Role: l[1]}
			if b.tokenFound(ctx, f, l[0]) {
				ts.Found, ts.Source = true, tokenSource(f, l[0])
				if check {
					if who, err := ForgeOwner(ctx, f, l[0]); err != nil {
						ts.Error, ts.Refused = err.Error(), github.Refused(err)
					} else {
						ts.Owner = who
					}
				}
			}
			st.Tokens = append(st.Tokens, ts)
		}
		out = append(out, st)
	}
	return out, nil
}

// tokenFound says whether a token is found for login on f, remembered,
// never the token: each GET /api/state asked git's credential helper again
// (~40 ms a forge and login; three on a board whose forge has none, every
// state read). Found, for a minute; not found, for 10 s, or until a token
// is stored here (StoreToken, tokensStored), so one just added shows at
// once.
// ponytail: a token removed still shows found for up to a minute; one
// added outside git-board (git credential approve) shows within 10 s.
func (b *Board) tokenFound(ctx context.Context, f forge.Table, login string) bool {
	c := &b.forges
	key := f.Kind + " " + f.Host + " " + baseURL(f) + " " + login
	stored := tokensStored.Load()
	c.mu.Lock()
	k, ok := c.tokens[key]
	c.mu.Unlock()
	switch {
	case ok && k.found && time.Since(k.at) < time.Minute:
		return true
	case ok && !k.found && k.stored == stored && time.Since(k.at) < 10*time.Second:
		return false
	}
	t, err := FindToken(ctx, f, login)
	found := err == nil && t != ""
	c.mu.Lock()
	if c.tokens == nil {
		c.tokens = map[string]tokenSeen{}
	}
	c.tokens[key] = tokenSeen{at: time.Now(), found: found, stored: stored}
	c.mu.Unlock()
	return found
}

// tokenSeen is what tokenFound last asked of git's credential helper.
type tokenSeen struct {
	at     time.Time
	found  bool
	stored int64 // tokensStored then: a token stored since, it's asked again
}

// tokensStored counts the tokens StoreToken kept: a token not found is
// asked again once one was.
var tokensStored atomic.Int64

// LoginFor is whose token forge name takes by default: login when given,
// else yours on its host, else its posting account. It answers the forge.
func (b *Board) LoginFor(ctx context.Context, name, login string) (forge.Table, string, error) {
	f, err := b.forgeNamed(ctx, name)
	if err != nil {
		return f, "", err
	}
	who := cmp.Or(login, b.myLogin(ctx, f.Host), f.Login)
	if who == "" {
		return f, "", &Error{Class: Usage, Code: "invalid", Err: fmt.Errorf("whose token? --login <your login on %s>", f.Host)}
	}
	return f, who, nil
}

// forgeNamed is forge name, as FoundForges names it.
func (b *Board) forgeNamed(ctx context.Context, name string) (forge.Table, error) {
	forges, err := b.FoundForges(ctx, func(string) {})
	if err != nil {
		return forge.Table{}, err
	}
	i := slices.IndexFunc(forges, func(f forge.Table) bool { return f.Name == name })
	if i < 0 {
		var names []string
		for _, f := range forges {
			names = append(names, f.Name)
		}
		return forge.Table{}, fmt.Errorf("%w: forge %q (the forges: %s)", kernel.ErrNotFound, name, cmp.Or(strings.Join(names, ", "), "none"))
	}
	return forges[i], nil
}

// SetupGit is gh auth setup-git for a host (github.SetupGit), which tests
// replace.
var SetupGit = github.SetupGit

// UseGhLogin makes gh git's credential helper for forge name's host (gh
// auth setup-git, in ~/.gitconfig): for a helper that holds a token GitHub
// refuses while gh's login works. Only a person's click runs it.
func (b *Board) UseGhLogin(ctx context.Context, name string) (forge.Table, error) {
	f, err := b.forgeNamed(ctx, name)
	if err != nil {
		return f, err
	}
	if f.Kind != "github" {
		return f, &Error{Class: Usage, Code: "invalid", Err: fmt.Errorf("forge %s is not on GitHub: gh's login is GitHub's", name)}
	}
	if err := SetupGit(ctx, f.Host); err != nil {
		return f, err
	}
	tokensStored.Add(1) // the helper answers otherwise now
	b.forges.mu.Lock()
	clear(b.forges.tokens)
	b.forges.mu.Unlock()
	return f, nil
}

// StoreToken keeps login's token for f's host in git's credential helper
// (git credential approve, the token on its input only).
func StoreToken(ctx context.Context, f forge.Table, login, token string) error {
	if token == "" {
		return &Error{Class: Usage, Code: "invalid", Err: errors.New("no token")}
	}
	if err := ApproveToken(ctx, tokenURL(f), login, token); err != nil {
		return fmt.Errorf("storing the token with git credential approve: %w", err)
	}
	tokensStored.Add(1)
	return nil
}

// tokenURL is where f's token is kept: its host, over https (http on a
// loopback one that is no GitHub).
func tokenURL(f forge.Table) string {
	if f.Kind != "github" {
		return baseURL(f)
	}
	return "https://" + f.Host
}

// myLogin is your login on host: your person's account there; "" for
// none.
func (b *Board) myLogin(ctx context.Context, host string) string {
	if b.People == nil || b.People.Me == "" {
		return ""
	}
	d, err := people.Read(ctx, b.Kernel, b.People.Avatars)
	if err != nil {
		return ""
	}
	for _, a := range d.ByID[b.People.Me].Accounts {
		if a.Server == host {
			return a.Login
		}
	}
	return ""
}

// tokenSource is where login's token for f comes from: the GitHub
// adapter's last answer (the variable, git's credential helper or gh's
// login, with the variable it passed over), else the environment's
// variable for its host when set, else git's credential helper.
func tokenSource(f forge.Table, login string) string {
	switch {
	case f.Kind == "github" && github.Source(f.Host, login) != "":
		return github.Source(f.Host, login)
	case f.Kind == "github" && f.Host == "github.com" && os.Getenv("GITHUB_TOKEN") != "":
		return "GITHUB_TOKEN"
	case f.Kind == "github" && f.Host == os.Getenv("GITHUB_ENTERPRISE_HOST") && os.Getenv("GITHUB_ENTERPRISE_TOKEN") != "":
		return "GITHUB_ENTERPRISE_TOKEN"
	case f.Kind == "gitlab" && f.Host == cmp.Or(os.Getenv("GITLAB_HOST"), "gitlab.com") && os.Getenv("GITLAB_TOKEN") != "":
		return "GITLAB_TOKEN"
	case f.Kind == "forgejo" && f.Host == os.Getenv("FORGEJO_HOST") && os.Getenv("FORGEJO_TOKEN") != "":
		return "FORGEJO_TOKEN"
	}
	return "git's credential helper"
}

package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/obs"
)

// Token is an account's token on host, as the adapter finds it: for
// git-board's own calls to the host, which follow the same rule.
func Token(ctx context.Context, host, login string) (string, error) { return lookup(ctx, host, login) }

// The sources of a token, as Source names them.
const (
	FromHelper  = "git's credential helper"
	FromGh      = "gh's login"
	FromGhOverA = "git's credential helper holds a refused token, gh's login is used"
)

// Refused says whether err is GitHub's 401: the token is bad or gone.
func Refused(err error) bool { return errors.Is(err, errUnauthorized) }

// apiBase is the REST API of host: api.github.com for github.com, else
// the enterprise host's /api/v3.
func apiBase(host string) string {
	if host == "github.com" {
		return "https://api.github.com"
	}
	return "https://" + host + "/api/v3"
}

func lookup(ctx context.Context, host, login string) (string, error) {
	return lookupAt(ctx, apiBase(host), host, login)
}

// lookupAt is an account's token on host: the first that GitHub accepts
// among the environment variable for that host, what git's credential
// helper holds for the host and login, and gh's login on the host, in
// that order (ea8f70e). GITHUB_TOKEN is for github.com only,
// GITHUB_ENTERPRISE_TOKEN for the host GITHUB_ENTERPRISE_HOST names only,
// so a changed setting can't send either elsewhere. GH_TOKEN is never
// read. With one token, nothing is asked. With more, each is asked of api
// once (GET /user) until one isn't refused: GitHub's 401 sends the next,
// and the last is taken unasked. A token is the account's only when the
// forge says so (As): gh's serves the account gh is logged in as.
func lookupAt(ctx context.Context, api, host, login string) (string, error) {
	envName := ""
	switch host {
	case "github.com":
		envName = "GITHUB_TOKEN"
	case os.Getenv("GITHUB_ENTERPRISE_HOST"):
		envName = "GITHUB_ENTERPRISE_TOKEN"
	}
	helper, err := credential(ctx, host, login)
	type source struct{ token, name string }
	var all []source
	for _, s := range []source{{os.Getenv(envName), envName}, {helper, FromHelper}, {ghToken(ctx, host), FromGh}} {
		if s.token != "" && !slices.ContainsFunc(all, func(o source) bool { return o.token == s.token }) {
			all = append(all, s)
		}
	}
	if len(all) == 0 {
		return "", err
	}
	var passed []string
	for len(all) > 1 && refused(ctx, api, host, all[0].token) {
		passed = append(passed, all[0].name)
		all = all[1:]
	}
	name := all[0].name
	if name == FromGh && slices.Contains(passed, FromHelper) {
		name = FromGhOverA
	}
	if slices.Contains(passed, envName) {
		name += " (" + envName + " is refused)"
	}
	if name == envName {
		// the variable, used as it is: the caller reads the environment,
		// which says the same
		sources.Delete(host + " " + login)
	} else {
		sources.Store(host+" "+login, name)
	}
	return all[0].token, nil
}

// Source is where the last token found for login on host came from: one
// of the From constants, with the variable that was passed over, "" for
// the variable itself and when none was looked up in this process.
func Source(host, login string) string {
	s, _ := sources.Load(host + " " + login)
	src, _ := s.(string)
	return src
}

var sources sync.Map // host and login: the source of the last token found

// ghAnswer is what gh said for a host, and when.
type ghAnswer struct {
	token string
	at    time.Time
}

var (
	ghMu      sync.Mutex
	ghAnswers = map[string]ghAnswer{} // by gh's path and the host
	verdicts  sync.Map                // by API and token: true when GitHub refused it
)

// ghToken is gh's own login on host (gh auth token), "" for none or no gh
// on PATH. gh runs with none of the token variables, so it answers its
// stored login, never a token the shell exports. Its answer is kept a
// minute, so a sync starts gh once. It never prompts, and runs for
// forge.CredentialTimeout at most. Its output is never put in an error.
// ponytail: one lock for every host; gh starts at most once a minute.
func ghToken(ctx context.Context, host string) string {
	gh, err := exec.LookPath("gh")
	if err != nil || host == "" || strings.HasPrefix(host, "-") || strings.ContainsAny(host, "\r\n\x00") {
		return ""
	}
	key := gh + " " + host
	ghMu.Lock()
	defer ghMu.Unlock()
	if a, ok := ghAnswers[key]; ok && time.Since(a.at) < time.Minute {
		return a.token
	}
	run, cancel := context.WithTimeout(ctx, forge.CredentialTimeout)
	defer cancel()
	cmd := exec.CommandContext(run, gh, "auth", "token", "--hostname", host)
	cmd.Dir, _ = forge.Git(ctx)
	cmd.Env = ghEnv()
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	t := ""
	if err == nil {
		t = strings.TrimSpace(string(out))
	}
	if ctx.Err() == nil { // a caller that gave up says nothing of gh
		ghAnswers[key] = ghAnswer{token: t, at: time.Now()}
	}
	return t
}

// ghEnv is gh's environment: none of the token variables, so gh answers
// its stored login, and no prompt.
func ghEnv() []string {
	env := slices.DeleteFunc(os.Environ(), func(kv string) bool {
		k, _, _ := strings.Cut(kv, "=")
		return k == "GH_TOKEN" || k == "GITHUB_TOKEN" || k == "GH_ENTERPRISE_TOKEN" || k == "GITHUB_ENTERPRISE_TOKEN"
	})
	return append(env, "GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1")
}

// SetupGit runs gh auth setup-git for host: git's credential helper for
// host becomes gh, in ~/.gitconfig, so the helper's token is gh's login
// from now on, also after the next gh auth login. Only a person's click
// runs it (Settings › Sync › Tokens). 10 s at most. gh's answer from
// before is forgotten.
func SetupGit(ctx context.Context, host string) error {
	gh, err := exec.LookPath("gh")
	if err != nil {
		return errors.New("gh is not on PATH")
	}
	if host == "" || strings.HasPrefix(host, "-") || strings.ContainsAny(host, "/\r\n\x00 ") {
		return fmt.Errorf("bad host %q", host)
	}
	run, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(run, gh, "auth", "setup-git", "--hostname", host)
	cmd.Env = ghEnv()
	cmd.WaitDelay = time.Second
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("gh auth setup-git: %w: %s", err, strings.TrimSpace(string(out)))
	}
	ghMu.Lock()
	clear(ghAnswers)
	ghMu.Unlock()
	return nil
}

// refused says whether GitHub answers 401 to token on api's /user, asked
// once a process: a network error or another answer is no refusal, and
// isn't kept.
func refused(ctx context.Context, api, host, token string) bool {
	if checkURL(api, host, "api."+host) != nil {
		return false
	}
	key := api + " " + token
	if v, ok := verdicts.Load(key); ok {
		return v.(bool)
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, api+"/user", nil)
	if err != nil {
		return false
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Authorization", "Bearer "+token)
	client := &http.Client{Transport: obs.Transport(nil), CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return false
	}
	res.Body.Close()
	switch res.StatusCode {
	case http.StatusUnauthorized:
		verdicts.Store(key, true)
		return true
	case http.StatusOK:
		verdicts.Store(key, false)
	}
	return false
}

// checkURL refuses a URL that isn't https, loopback hosts aside, and one
// whose host isn't ok (the forge's own), so no token is sent in clear or away.
func checkURL(raw string, ok ...string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return fmt.Errorf("github: bad URL %q", raw)
	}
	loop := u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"
	if u.Scheme != "https" && !(u.Scheme == "http" && loop) {
		return fmt.Errorf("github: %q isn't https", raw)
	}
	if !loop && !slices.Contains(ok, u.Host) {
		return fmt.Errorf("github: %q is not on %s", raw, strings.Join(ok, " or "))
	}
	return nil
}

// credential asks git's credential helper, never prompting.
func credential(ctx context.Context, host, login string) (string, error) {
	t, err := forge.Password(ctx, "https", host, login)
	if err != nil {
		return "", fmt.Errorf("github: no token for %q on %s: %w", login, host, err)
	}
	return t, nil
}

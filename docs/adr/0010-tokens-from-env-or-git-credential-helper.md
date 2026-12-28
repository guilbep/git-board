# ADR 0010: No secret is stored, and the server answers on localhost

- Status: accepted; merged 2026-11-09 from ADR 0010 (decided 2026-10-24)
  and ADR 0013 (decided 2026-09-02, amended 2026-11-05); amended
  2026-11-09 with the login in the browser (section 5, #101); amended
  2026-12-26 with who home answers (section 6, #257), and 2026-12-27 with
  who a board answers (section 7, #257)
- Date: 2026-09-02, 2026-10-24, 2026-11-05, 2026-11-09, 2026-12-26, 2026-12-27
- Absorbs [ADR 0013](0013-local-server-without-auth.md) (a local server
  with no login, and its code gate).
- Spec: [Forges › Accounts and tokens](../spec/forges.md). Guide:
  [Forges](../guide/forges.md).

## Context

The sync and git-board's own forge calls need a token per account and
per forge host. Anyone can edit the committed `.git-board.toml` in a pull
request. CI has its tokens in its environment. Developers usually keep a
token in git's credential helper already.

`git board` starts a server per repository on the developer's machine.
The server reads and writes the board, runs git and posts to the forges
with the user's tokens. A browser on the same machine visits other sites,
and those sites can send requests to `localhost`.

## Decision

### 1. A token comes from the environment, else from git's credential helper

git-board stores no token itself, in git or anywhere.

- An environment variable counts only for its own host. `GITHUB_TOKEN` is
  for `github.com`, `GITHUB_ENTERPRISE_TOKEN` for `GITHUB_ENTERPRISE_HOST`
  and `GITLAB_TOKEN` for `GITLAB_HOST` (default `gitlab.com`).
  `GH_TOKEN` is never read (`forge/github/token.go`).
- Else the token comes from `git credential fill` for the host, with the
  account as `username`. A helper with nothing for that login is asked
  once more for the host alone.
- The helper never prompts, and has 10 seconds at most
  (`forge/credential.go`).
- A person's token counts only when the forge says that it is theirs.
- Settings and `git board forge login` store a new token with
  `git credential approve` (`app/tokens.go`). No page shows a token back.
- A base URL is `https://`, except on loopback.
- The GitHub Project bridge takes the GitHub forge's token. It is the
  posting account's of the first GitHub table, else yours on the host,
  else any account's on `github.com`.

The S3 keys for attachments are plain environment variables of the server
([ADR 0002](0002-datastores.md), section 7).

### 2. The server has no login of its own, and only this machine's pages reach it

The server has no accounts. It trusts whoever reaches its port, and makes
sure that only this machine's own pages can.

- It listens on `127.0.0.1` and `[::1]`, port 8080 by default
  (`surface/http/serve.go`). `--addr` opens it wider, by the user's
  choice.
- Every request names this server in `Host`, reads included. So a page
  that points its own domain at 127.0.0.1 (DNS rebinding) is refused.
  Beyond loopback, the server answers only IP literals and this
  machine's own name.
- A write comes from this server's own origin, and its body is JSON. A
  page of another site cannot send JSON without a CORS preflight, which
  fails. An upload needs the page's `X-Git-Board-Upload` header instead.
- No page can show the server's pages in a frame, home's included
  (`frame-ancestors 'none'`, `X-Frame-Options: DENY`).
- A client without an `Origin` (curl, a script) is the user's own. On Linux,
  the server checks that it is (section 7).
- For the security findings kept in the clone
  ([ADR 0025](0025-security-findings-stay-in-the-clone.md)), a request with
  a `Forwarded`, `X-Forwarded-For` or `X-Real-Ip` header came through a
  proxy, and counts as another machine's. A tunnel or a proxy that adds no
  header is not seen: its requests count as this machine's.
- A proxy that asks people to log in can stand in front (`--public-url`, the
  Helm chart in `helm/`). The server then answers at that https name, and its
  page there writes. It counts each request as another machine's, whatever
  headers it has: no code runs (section 3), and no route of section 4 answers.
  The server does not check that the proxy asks: the chart makes no Service and
  no route without a login.
- Behind such a proxy, `--login-header` names the header that says who logged in.
  Each login writes as the person of the board that it chose, which the server
  keeps in `.git/git-board/logins.json` (`surface/http/person.go`). A request
  without that header is refused. The proxy must drop one that a browser sends:
  oauth2-proxy does. Without the option, all write as `board.me`.
- With `--login`, people log in at the forge of origin instead
  (`surface/http/login.go`), and each may do what the forge lets them
  ([spec](../spec/forge.md#what-can-you-read-and-write)). Each route says what it
  asks of a person; one that says nothing is refused. The flow is OAuth's
  authorization code with PKCE. The person's token and their session are in the
  server's memory alone, and git-board only reads with that token. The browser has
  a cookie that no script reads. The application's id and secret come from
  `GIT_BOARD_LOGIN_ID` and `GIT_BOARD_LOGIN_SECRET`; the secret leaves the
  environment before any program starts.
- Who writes elsewhere is `board.me`, the clone's own setting
  ([ADR 0011](0011-shared-settings-in-git-board-toml.md)).

### 3. No code runs from beyond loopback

A request that makes this machine run code, or changes what code a later
run runs, passes one gate (`surface/http/guard.go`, `runsCode`). The gate
covers the releases' cut, promotion, adoption, deploy and rollback, the run
of an issue's checks, and a configuration write that changes `[release]`,
`[cycle.tests]`, `[cycle.checks]` or `cycle.signers`
(`surface/http/code.go`).

The gate refuses the request when the server listens beyond loopback,
whoever asks. Otherwise the request must come from loopback, with the
board's own page as its `Origin`. A script without an `Origin` is
refused.

### 4. What reaches a secret or another store answers on localhost alone

Some routes answer on a loopback address alone (`localRoutes`,
`loopbackOnly`):

- a datastore's value, which can hold a password, and a copy into one
- a token stored in git's credential helper, pasted or from the login in
  the browser (section 5)
- a git remote added
- a configuration file started from a template's path or URL, which
  reads this machine's files or the network. A built-in template's name
  answers anywhere.

### 5. On github.com, a person logs in in the browser

A pasted token makes a person create a token on the forge, choose its
scopes, and copy it. On `github.com`, git-board also uses the OAuth device
flow (RFC 8628) of its own OAuth App (`forge/github/device.go`,
`app/device.go`).

1. git-board asks GitHub for a code, and shows the code and GitHub's
   address.
2. The person types the code on GitHub and approves the scopes `repo`
   and `project`.
3. git-board asks GitHub whose the token is, and stores it for that login
   with `git credential approve`, as in section 1.

The rules of sections 1 and 4 stay:

- The token goes to git's credential helper only. The device code and the
  token never reach the page, a log or a file.
- The web routes answer on loopback alone (routes 62 and 63).
- The flow uses an OAuth App, not a GitHub App. An OAuth App's token does
  not expire, so git-board keeps no refresh token.
- The app's client id is public, as `gh`'s is, and lives in the source
  (`forge/github/device.go`). A fork sets its own
  (`make dist GITHUB_CLIENT_ID=…`). A build without one shows no button
  and keeps the pasted token.
- A GitHub Enterprise host and GitLab keep the pasted token. An
  Enterprise host needs its own OAuth App. A GitLab token from the flow
  expires within hours, and needs a refresh token, which is a secret to
  keep.
- `git board forge login <forge>` uses the flow on a terminal. `--paste`
  and a token on stdin keep the pasted way.

### 6. Home answers the person who started it

`git board home` shows every repository of a folder, and starts their
boards. So it asks who calls, unlike a board (`surface/http/homedoor.go`).

- Each start makes a random secret, kept in home's server file. The file
  and its folder are their owner's alone, and are not used otherwise. A
  second `git board home` sends the secret.
- The browser is opened on an address with a code. The code works once, for
  2 minutes, and is after the `#`, so that no request or log has it. The page
  gives it back for a session, which ends with home.
- A session is a cookie that no script reads, and a key that the page
  sends in a header. The browser sends the cookie to all ports of this
  computer, so another local server can receive it. The key is kept for home's
  own port, and the cookie is nothing without it.
- One browser has a session at a time. A code used twice ends the session,
  and the page says why.
- Every route under `/api/` is behind this, but the one that takes the code.

What stays:

- Other users can see the arguments of the program that opens the browser,
  and so the code. One who uses it first has a session until the person's page
  gives the same code. That is a moment, but in it they can read the page and
  start a board. If the person's browser never opens, it lasts until the next
  `git board home`, or until home stops.
- A browser keeps one storage for each port. A server that runs on home's port
  after it finds a key that is of no use any more. Home does not guard against
  what a page left there before home started.
- The boards that home starts have no login. On Linux they answer their own
  user only (section 7).

### 7. On Linux and macOS, a board on localhost answers its own user

Linux lists each connection of the computer with the user who made it
(`/proc/net/tcp`). A server that listens on loopback addresses alone looks
there once for each connection (`surface/http/peer.go`), and answers its own
user and root. Another user gets 403 `other-user`.

- The list names a connection by its two addresses. After it answers, the server
  asks the system whether its own end is still open. Only then can no other
  program have had the same port meanwhile, and the answer counts.
- The row must be live and have an inode. Linux lists a connection that its
  program closed as root's. One that is not found is refused.
- The server tries this on a connection of its own as it starts. When the system
  can't tell, it answers every user of the computer, as before, and warns. That is
  so in WSL, where Windows' programs are not listed, without `/proc/net`, and in
  a container that has no number for the server's own user.
- Windows is as before.
- macOS has a table of connections too (`net.inet.tcp.pcblist_n`,
  `surface/http/peer_pcb.go`). Its layout is Apple's own and can change: git-board
  takes the lengths it knows, and can't tell otherwise. The job
  `own-user` proves it on two versions of macOS, by connections of another user.
- `git board serve --any-user` turns it off, for a proxy that runs as another
  user. No setting does: a repository's file could then open the board.
- `--addr` beyond this computer is not checked, and warns.
- A program that a user runs counts as that user, whoever reaches it: a proxy, or
  the other end of `ssh -L`.
- A server started with `sudo` answers root alone, and says so. It runs commands
  as root, so it takes no other user's word.

## Consequences

Good:

- Most developer machines need no configuration. CI sets one variable.
- No file that git-board writes holds a token.
- An edited `.git-board.toml` cannot send a CI token to another host.
- `git board` opens a working board with no setup, and another site
  cannot read or write it through the user's browser.
- A server shown on a network serves the board, and runs no code for
  that network.

Bad, and accepted:

- What a helper holds is opaque. A keychain entry without a username
  serves every login on that host, and only the forge says whose it is.
- A helper that hangs costs 10 seconds, and counts as no token.
- Anyone who reaches the port reads and writes every issue, and posts to
  forges as the user. `--addr 0.0.0.0` on an untrusted network exposes
  all of it.
- Another local user on a shared machine reaches `127.0.0.1`, and so every
  board that runs there, except on Linux and macOS (section 7). Home asks who calls on
  every system (section 6).
- Writes carry a claim (`board.me`), not an identity.
- A hosted git-board needs authentication, which this ADR does not give.
  A reverse proxy that authenticates is the path, with `--any-user` when it
  runs as another user.
- The login in the browser needs an OAuth App that the project owns. Its
  owner can see how many people use it, and can revoke it for all.

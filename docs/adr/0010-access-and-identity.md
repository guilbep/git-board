---
type: Architecture Decision Record
title: "ADR 0010: Access, identity and signing"
description: git-board stores no token. The local server answers its own user and runs code for nobody else. A hosted board takes identity and rights from the forge. Changes are signed with SSH keys or passkeys.
tags: [decision, security, identity, signing, server]
---

# ADR 0010: Access, identity and signing

Rules in full: [Forges › Accounts and
tokens](../spec/forges.md#accounts-and-tokens), [A forge in your
clone](../spec/forge.md). Use: [Forges › Tokens](../guide/forges.md#tokens),
[Signing](../guide/configuration.md#signing), [On a
domain](../guide/deploy.md).

## Why

The sync needs a token per account and per forge. Anyone can change
`.git-board.toml` in a pull request. `git board` starts a server that writes
the board, runs git and posts with the user's tokens, and a browser on the
same machine visits other sites. Someone who can push the board can write
under any name.

## Decision

### 1. git-board stores no token

- A token comes from the environment, else from git's credential helper, else,
  on GitHub, from the login of the `gh` command. When GitHub refuses the
  first, the next is tried.
- A variable counts for its own host only: `GITHUB_TOKEN` for `github.com`,
  `GITHUB_ENTERPRISE_TOKEN` for `GITHUB_ENTERPRISE_HOST`, `GITLAB_TOKEN` for
  `GITLAB_HOST` (`gitlab.com` by default). git-board does not read `GH_TOKEN`.
- The helper never prompts, and has 10 seconds.
- A person's token counts only when the forge says that it is theirs.
- A new token goes to `git credential approve`. No page shows one back.
- A base URL is `https://`, except on loopback.
- The Project bridge takes the token of the first GitHub table's posting
  account, else yours on that host, else any that the helper has there.
- `gh auth setup-git`, which changes `~/.gitconfig`, runs only on a person's
  click.

### 2. The local server has no login, and only this machine's pages reach it

- It listens on `127.0.0.1` and `[::1]`. `--addr` opens it wider, by the
  user's choice.
- Every request names this server in `Host`, reads too, so a page that points
  its domain at 127.0.0.1 is refused. Beyond loopback it answers IP literals
  and this machine's name.
- A write comes from the server's own origin, and its body is JSON. An upload
  needs the header `X-Git-Board-Upload`.
- No page can show the server's pages in a frame.
- A client without an `Origin`, such as curl, is the user's own.
- A request with a `Forwarded`, `X-Forwarded-For` or `X-Real-Ip` header counts
  as another machine's, for the security findings kept in the clone.

**On a domain**, behind a proxy that asks for a login (`--public-url`, the
chart in `helm/`):

- Each request counts as another machine's: no code runs, and no route of
  section 4 answers. The server does not check that the proxy asks. The chart
  makes no Service and no route without a login.
- `--login-header` names the header that says who logged in. A request without
  it is refused. The proxy must drop one that a browser sends. Without the
  option, all write as `board.me`.
- With `--login`, people log in at the forge of origin (OAuth's authorization
  code with PKCE), and each may do what the forge lets them ([the
  table](../spec/forge.md#what-can-you-read-and-write)). A route that does not
  say what it asks of a person is refused. The token and the session are in
  the server's memory alone, and git-board only reads with that token. The
  application's secret leaves the environment before any program starts.
- A Library (`git board library`) serves many projects with one login, and one
  token of the server that covers all. The rights are asked for each project.
  One that a person may not see answers as one that does not exist. A project's
  settings can name no other forge there, its pictures are its own, and the
  routes that ask another server are refused. Who sets no field writes at a pace,
  or not at all with `--members-only` ([the hosted
  Library](../spec/forge.md#the-hosted-library)).
- For a team with no forge, the chart can start a Forgejo beside the board
  ([Forgejo](../spec/forge.md#forgejo)). git-board sets it up with the
  administrator's account, before the server starts. The server itself has an account
  that is no administrator, in a team of each organization. Its token is new at each
  start, and in memory alone.

### 3. No code runs from beyond loopback

One gate (`runsCode`, `surface/http/guard.go`) covers each request that runs
code here, or that changes what a later run does: a release's cut, promotion,
adoption, deploy and rollback, an issue's checks, and a write of `[release]`,
`[cycle.tests]`, `[cycle.checks]` or `cycle.signers`. It refuses when the
server listens beyond loopback, whoever asks. Else the request must come from
loopback, with the board's own page as its `Origin`. A script without an
`Origin` is refused.

### 4. What reaches a secret or another store answers on loopback alone

A datastore's value and a copy into one, a token stored in the helper, a git
remote added, and a settings file started from a path or a URL.

### 5. On github.com, a person logs in in the browser

git-board uses OAuth's device flow with its own OAuth App. The person types a
code on GitHub, and the token goes to git's credential helper under the login
that GitHub names. The device code and the token reach no page, log or file.

- An OAuth App's token does not expire, so there is no refresh token to keep.
- The app's client id is public, in `forge/github/device.go`. A fork sets its
  own.
- GitHub Enterprise and GitLab keep the pasted token.

### 6. Home answers the person who started it

`git board home` starts boards, so it asks who calls
(`surface/http/homedoor.go`).

- Each start makes a random secret, in a file that only its owner can read.
- The browser opens an address with a code that works once, for 2 minutes. The
  code is after the `#`, so no request or log has it. The page gives it back
  for a session.
- A session is a cookie that no script reads and a key that the page sends in
  a header. The cookie is nothing without the key.
- One browser has a session at a time. A code used twice ends the session.

### 7. On Linux and macOS, a board on localhost answers its own user

The server looks each connection up in the system's table (`/proc/net/tcp`,
`net.inet.tcp.pcblist_n`), and answers its own user and root. Another user
gets 403 `other-user`. A connection that is not found is refused.

- The server tries this on itself as it starts. When the system can't tell
  (WSL, no `/proc/net`, some containers), it answers every user of the
  computer, and warns.
- `--any-user` turns it off, for a proxy that runs as another user. No setting
  of a repository does. `--addr` beyond this computer is not checked, and
  warns.
- A server started with `sudo` answers root alone.

### 8. A right is checked at the forge, a decision in the repository

- In your own clone you can write anything. A right to write is checked where
  the change arrives: at the forge.
- A role says who approves, reviews or signs off. It names a login or a team
  in `.git-board.toml`, read from the base branch.
- git-board has no accounts, no passwords and no second list of rights.
- Without a login, `board.me` says who writes. That is a claim, not an
  identity.

### 9. Changes are signed

- git-board signs each change with git's `user.signingkey`, when there is one
  (`domain/sign`). `git config git-board.sign` limits it to decisions, or
  turns it off.
- The keys are in the signers file on the base branch, `.allowed_signers`.
- `[signing] required = true` makes a decision count only with a good
  signature of its author. It is off by default. A comment never needs one.
- A key that is not listed counts as no signature. A signature of another
  change makes a decision void.
- **The server signs for nobody.** A person without an SSH key signs with a
  passkey, in the browser. The server never has the key, and never says whose
  it is.
- An agent has a key of its own, `coder@alice`. It never counts where a person
  has to decide.

### 10. A picture of a person asks few hosts

By default, a person's picture comes from their forge account. Gravatar is
opt-in (`board.avatars`): it sends a hash of each email to a third party. The
email never goes to the page.

### 11. What a repository holds leads no write out of it

A repository can hold a link to a file of the person who cloned it. Where a
name comes from the repository or from an issue, the write goes through
`inside`, which follows a link only when it stays in the folder: a board of
Markdown files, `export --md`, the signers file and a plan. The settings file
is the exception: a person may keep one for several repositories, and what is
written there is theirs.

## What it costs

- What a helper holds is opaque. One that hangs costs 10 seconds, and counts
  as no token.
- **Who reaches the port reads and writes every issue, and posts as the
  user.** `--addr 0.0.0.0` on an untrusted network exposes all of it.
- On Windows and in WSL, another user of the computer reaches the boards that
  run there.
- A program counts as the user who runs it, whoever reaches it: a proxy, or
  the end of `ssh -L`. A tunnel that adds no header is not seen.
- Another user can see the arguments of the program that opens the browser,
  and so home's code. One who uses it first has a session until the person's
  page gives the same code.
- A program that takes home's port after it finds a key of no use. What a page
  left in the browser's storage before home started is not guarded against.
- An agent that runs in your account can use your key. A key that asks for a
  touch closes that.
- With a passkey, the person sees the decision on a page that the server
  gives. Who controls the server can show one thing and have another signed.
- The owner of the OAuth App can see how many people use it, and can revoke it
  for all.

Not tested: the login at a real GitLab or GitHub, or with Keycloak behind
them, and passkeys on real devices ([the
list](../spec/forge.md#to-test-before-we-rely-on-it)).

## Rejected

- **Tokens in a file of git-board's:** one more place to leak from.
- **Accounts in git-board:** a second list of who can read what.
- **A git server of our own:** Forgejo is one, with accounts and rights, and a
  non-profit runs it.
- **The server signs for people without a key:** who breaks into it could
  approve everything.
- **A GitHub App for the local login:** its token expires, and needs a refresh
  token to keep.

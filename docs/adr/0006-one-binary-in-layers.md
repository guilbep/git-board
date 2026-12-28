---
type: Architecture Decision Record
title: "ADR 0006: One binary in layers, tested on real repositories"
description: One static Go binary is the command line, the terminal UI, the server and the page. A test holds its layers. Tests use real repositories and no network. MIT, few dependencies.
tags: [decision, architecture, tests, licences]
---

# ADR 0006: One binary in layers, tested on real repositories

Design: [the architecture](../rewrite/design.md). Work on it:
[CONTRIBUTING.md](https://github.com/guilbep/git-board/blob/main/CONTRIBUTING.md).

## Why

Developers use git-board in a terminal, project managers in a browser, and CI
in a script. A rule that lives beside the web server is written twice. A test
that reaches a real forge can post there with the developer's token.

## Decision

### 1. One static binary

`git-board` is the command line, the terminal UI, the web server and the web
app, so `git board` works as a git subcommand.

- `make dist` builds it with `CGO_ENABLED=0 -trimpath` for Linux and macOS
  (amd64, arm64) and Windows (amd64), with `checksums.txt`.
- The web app is built into `web/dist` and embedded. `make ci`, `make install`
  and `make dist` build it first.
- The HTTP server is the standard library's `net/http`, with no framework.

### 2. The module is built in layers

A package imports only the layers below it. `layers_test.go` holds the table,
and fails on an import outside it, a missing package or a cycle. From the
bottom: datastores, kernel, view, configuration, forges and sync, domains,
tools, application, surfaces. The table of packages is in
[CONTRIBUTING.md](https://github.com/guilbep/git-board/blob/main/CONTRIBUTING.md#layout).

- The kernel knows no domain. Issues know nothing of releases or the cycle.
- The release runner (`tools/ship`) keeps no data and drives tools, so it is
  no domain.
- Every surface calls `app`. No surface holds a rule of its own.

### 3. Git reads and writes git

- The git datastore reads through `git cat-file --batch-command`, one process
  per CPU for a bulk load. It writes loose objects itself.
- It moves refs with `git update-ref <ref> <new> <old>`.
- `git fetch` and `git push` move the board, so each remote, URL and
  credential helper that git knows works.
- git runs with `LC_ALL=C`, as git-board reads its refusals. The binary does
  not use go-git: bulk loads were about five times slower.

### 4. The data and the command line are a contract

- A board of v0.11 opens unchanged. `make compat` holds git-board to the
  recorded outputs of the golden boards ([compat](../rewrite/compat.md)).
- The commands, flags, `--json` fields and exit codes stay. The HTTP API may
  change with the page.
- A write is allowed during a sync: the compare-and-swap keeps it safe.
- The coding agents and `wtx` are a binary of their own, `git-board-agents`
  (`contrib/board-agents`), which uses the command line and the HTTP API
  alone.

### 5. A test is sealed off the network and the user's tokens

Every package's `TestMain` calls `hermetic.Run`. Tokens and proxies are unset,
HTTP reaches loopback only, git reads no user configuration and moves only
between local repositories. `TestEveryPackageIsSealed` fails a package without
it. Live tests run with `BOARD_LIVE`, on the scratch forges only, never on a
real board.

### 6. Real repositories and fakes, not mocks

- Tests run on real repositories on disk and on the real datastores.
- A forge is a fake with state, behind the real adapters. The fake, GitHub's
  and GitLab's pass one suite (`forge/forgetest`). Each datastore passes
  `store/storetest`.
- Speed is held by counts of work in each `go test`, and by budgets that run
  nightly ([Performance](../guide/performance.md)).
- Every bug fix has a test that fails without it.

### 7. MIT, and few dependencies

- git-board is MIT. `TestLicences` fails on a GPL, LGPL or AGPL module in the
  build. The page's packages have an allow-list (`TestLicencesOfTheWebApp`).
- No new dependency for what the standard library, a dependency in place or a
  few lines cover. Who adds one says its licence and the reason.
- Development tools are pinned in `go.mod`.

## What it costs

- A build needs Node as well as Go. A plain `go build` embeds whatever
  `web/dist` holds.
- `git` must be on the `PATH`, and its English messages are a dependency.
- Tests that start git are slower than mocks. The browser tests are not in
  `make ci`.
- The seal covers `http.DefaultTransport`. A client with its own transport
  goes around it.
- The licence scan reads "MIT OR GPL-3.0" as GPL.

## Rejected

- **A hosted service or an HTTP framework:** more to run and to audit.
- **Interface mocks:** they pass when git or a forge behaves otherwise.

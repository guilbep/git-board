---
type: Architecture Decision Record
title: "ADR 0003: The board is the team's, and so are its settings"
description: The team owns its issues and depends on no forge. Shared settings are in .git-board.toml, reviewed as code. Personal choices are in git config.
tags: [decision, scope, configuration]
---

# ADR 0003: The board is the team's, and so are its settings

Use: [`.git-board.toml`](../guide/configuration.md), [The file's schema
version](../guide/config-schema.md), [Owning your
issues](../guide/datastores.md#leaving-a-forge-or-git-board).

## Why

A forge can go away, change its rules or charge for a feature. The team then
loses its issues, their history, or both. A GitHub Project keeps a team's
fields and views in GitHub's database, where they change and nobody sees it.

## Decision

### 1. The core is ownership

A feature belongs to the core when it serves one of these goals:

- The issues, their history and their authors are the team's, in a datastore
  that the team chooses ([ADR 0002](0002-storage.md)).
- A forge is a mirror, never the source of truth ([ADR
  0008](0008-sync-and-mirrors.md)).
- git-board does for issues what a forge's command line or page does.
- To leave a forge, or git-board itself, loses nothing.

Releases and deployments are in the core: which issue went out in which
version is part of owning the issues. The development cycle is opt-in ([ADR
0001](0001-proof-cycle-and-findings.md), section 10). git-board does not run
the forge's CI, and is no git server.

### 2. Its own data model

- The board lives under `refs/board/<kind>/<id>`. git-bug never reads these
  refs, so it can't send an issue to a forge a second time.
- The spec is in git-board's own words. Who implements it reads the spec, and
  never git-bug's code. `go.mod` names no git-bug module.
- A repository that still holds `refs/bugs` is refused. git-board v0.11
  migrates it, by a pull from its forges.

### 3. The forges are GitHub, GitLab and Forgejo

One connector serves Forgejo and Gitea, as they answer almost the same
([A forge in your clone](../spec/forge.md#forgejo)). Jira, Launchpad and review comments
mirrored to pull requests wait until someone asks.

### 4. The project's settings are `.git-board.toml`, committed

- One TOML file at the root of the repository. It is optional.
- Each domain declares and checks its own table. The kernel and the datastores
  never read the file.
- A gate reads it from the base branch, never from the branch under review.
- It never holds a secret: no token, no S3 key and no datastore URL.
- A form or a fit that git-board proposes edits the lines that change, and
  leaves the comments and the order.

### 5. The file has a schema version

A top-level `schema = N`. git-board reads an older file as if it were
upgraded, and writes it upgraded at the next explicit write. It reads a newer
file for what it knows, and never writes it. A change of meaning renames the
key.

### 6. Personal choices are local git config

| Key | What it holds |
| --- | --- |
| `board.me` | who writes |
| `board.datastore` | `git`, `forge`, `markdown:<dir>` or a `postgres://` URL. `GIT_BOARD_DATASTORE` wins over it |
| `board.experimental` | the experimental features of this clone, in place of the file's |
| `board.avatars` | `forge`, `gravatar` or `none` |
| `git-board.writer` | this clone's writer of proof notes |
| `git-board.sign` | what this computer signs: `all`, `decisions` or `none` |

The global file `~/.config/git-board/config.toml` holds one key, `template`,
for new boards. It holds no shared setting: two clones of one repository would
then read different boards.

### 7. A new board works with no file and no question

The first `git board` opens the page. The file is written when a person first
changes a shared setting, or asks for it. `app.State` names the state of each
part of the board and the next actions. The command line, the API and the
Start page read it, and nothing else computes it again.

## What it costs

- git-board owns each forge's quirks ([Forges](../spec/forges.md)).
- What lived only in git-bug is lost at the migration: issues never sent to a
  forge, local labels, comment metadata.
- The GitHub Project bridge is a GitHub-only feature in the core. It stays,
  because many teams come from GitHub Projects.
- The settings differ per branch. The server reads the checkout that it
  started in.
- A value that is shared and private, such as the S3 keys, lives in each
  server's environment.

## Rejected

- **A fork of git-bug:** about 30,000 of its lines were used, its bridges
  misread the sync data and made duplicates, and it is GPL-3.0.
- **Compatibility with git-bug's data:** its bridges would send issues twice.
- **Rust, C or C++ for the core:** Go gives one static binary for each system,
  short builds, and kept the code that existed. The format is the contract, so
  a port stays possible.

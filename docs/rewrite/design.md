---
type: Architecture
title: The architecture
description: The packages and what each one owns, how a read, a write and a sync go through them, the error classes, the tests and the speed targets.
tags: [architecture, performance]
---

# The architecture

This page says how git-board is built. The decision behind it is [ADR
0006](../adr/0006-one-binary-in-layers.md). [How the data
flows](../spec/data-flow.md) shows the same in motion. The interfaces are in
the code: this page names the file, and does not copy them.

git-board v0.12 was a rewrite ("v2") of v0.11 ("v1"). It kept the data byte
for byte. Some comments and tests still name v1: they mean the program whose
outputs [the golden boards](compat.md) hold.

## 1. The contracts

Where the code and one of these documents disagree, the document is right.

| Contract | Defined in |
|---|---|
| Entities, operations, ids, states | [Data model](../spec/data-model.md) |
| The git format | [Storage](../spec/storage.md) |
| PostgreSQL, the Markdown folder, the numbers' counter | [Other datastores and the counter](../spec/datastores.md) |
| What a filter, a text search and a prefix answer | [Queries and search](../spec/queries.md) |
| Links, last seen, markers, the journal | [Sync](../spec/sync.md), [Forges](../spec/forges.md) |
| Check results | [Proof notes](../spec/proof.md) |
| Settings | [Configuration](../guide/configuration.md) |
| Commands, flags, `--json` fields, exit codes | [Issues from the command line](../guide/cli.md) |
| The HTTP API and the change events | [The HTTP API](api.md) |

Not a contract: `--help` texts, log lines, the terminal UI's keys, the view's
tables and the Go API.

## 2. Lessons that the design keeps

- **Compute once, by version.** v1 had caches on caches. Now each row is kept
  by the version that it was folded at, so nothing depends on a time.
- **No rule in a surface.** v1's server was a second implementation. A route
  or a command that needs more than one call and an encoding has a rule in the
  wrong place.
- **A listing can miss an entity that git moves meanwhile.** go-git's walk
  once lost a ref during an update, and the index dropped every issue. So a
  datastore says what a listing guarantees while others write,
  `store/storetest` proves it with git racing the reader, and the view asks
  for an entity before it drops it.
- **Loose refs are read before `packed-refs`,** as git does.
- **Speed has a budget** from the first day (section 4).

## 3. The architecture

### Packages

Each layer imports only the layers above it in this table. `layers_test.go`
enforces it.

| Package | Purpose |
|---|---|
| `kernel` | entities, operations, ids, the order, kinds, the board: open, read, write, watch |
| `kernel/pack` | the format's bytes: encode a pack, hash it as a git blob, sort by (clock, hash) |
| `store` | the `Datastore` interface, its capabilities and errors |
| `store/git`, `pg`, `md`, `forgecopy`, `mem` | the datastores; `mem` for tests |
| `store/storetest` | the conformance suite every datastore runs |
| `view` | the materialized state: rows, terms, text, heads; sqlite and PostgreSQL |
| `conf` | `.git-board.toml`: tables registered by domains, read once, written table by table |
| `forge`, `forge/github`, `forge/gitlab`, `forge/fake`, `forge/forgetest` | the forges' adapters and their conformance suite |
| `sync` | the sync engine, generic over kinds: plan, pull, push, records, journal, lock |
| `domain/people` | the `person` kind; who owns an account; me |
| `domain/issues` | the `issue` kind; fields (ADR 0002), filters, search, the inbox, numbers |
| `domain/releases` | the `release` kind; versions, overlays, proof (ADR 0001) |
| `domain/cycle` | an issue's steps; experimental (ADR 0001) |
| `app` | opens a board, wires the domains, the one API every surface calls, errors |
| `home` | finds the repositories under a folder and reads each board for a moment, writing nothing there (ADR 0026) |
| `surface/cli`, `http`, `tui` | adapters over `app`; `http` serves the web app |
| `tools/…` | the GitHub Project bridge, the release runner, insights, uploads, and more |
| `cmd/git-board` | `main`: the binary |

`domain/*` never imports another domain upward: releases read issues, the
cycle reads both, issues read people. A domain imports `kernel`, `conf`,
`sync` and `forge`; never `view` or `store` directly.

### The kernel

A kind is a registration and its rules (`kernel.Define`, `kernel/kind.go`):
how to make an empty state, how to apply an operation, what to index, and how
to encode a row. `issue`, `person`, `sync` and `release` are defined this way,
each in its domain. A fifth kind changes nothing in the kernel, the view, or
fetch and push.

### One datastore, with capabilities

`store.Datastore` and `store.Caps` are in `store/store.go`. A missing
capability is a nil field, so a wrapper forwards the others by a copy.

The git datastore reads the refs itself. It loads one entity or thousands
through `git cat-file`, one process per CPU for a bulk load, each walking its
share of the entities level by level. It writes objects in process, then runs
`git update-ref`. A fetch moves its refs in one `git update-ref --stdin`.

### The read path: the view

Every list, filter, search and lookup reads the view. It changes by the
entities that moved, and is built again only when a kind's revision or the
view's version changes. It is in SQLite (`.git/board/v2/view.db`) or in the
board's PostgreSQL database (the schema `git_board_view_v1`): `view/view.go`,
`view/pg.go`.

Each query first makes it fresh:

1. `Heads` lists the kinds that the query needs.
2. The listing is compared with the mark of the last one. Equal: the query
   runs. This is the common case.
3. Else the entities that are new or moved are loaded and folded: from the
   stored state when the new packs all sort last, else from the start.
4. One that is missing is dropped only after a read of it answers
   `ErrNotFound`.
5. One transaction writes the rows, and only where the stored version is still
   the one that was read. A row that another process wrote meanwhile is left
   to it.

The server keeps the rows in memory by version, and one poller refreshes them
each second and feeds the change events. A request makes its own check first,
so it never misses a command's write.

### The write path

1. The surface calls `app`, which calls a domain.
2. The domain checks the request against its rules, with the head that it
   writes on.
3. The kernel encodes one pack. Its id is its git blob hash.
4. `Add` stores it if the entity is still at the version read. On `ErrMoved`,
   read and decide again, 5 times at most.
5. The view's row is replaced at once: the new pack sorts last.
6. Observers run: the Markdown files are written, the forge-only board queues
   the issue, the server tells its pages.

No process lock guards a write. A sync is a writer like the others.

### Sync: one engine, kinds and forges as plug-ins

`sync` holds what no kind owns: the records, the forms of a text, the lock and
the journal. A `sync.Mapper` (`sync/mapper.go`) runs one kind over the forges
that carry it. There are three: issues (`domain/issues/issuesync`), releases
(`domain/releases/releasesync`, ours to the forge) and the GitHub Project
(`tools/ghproject`). The adapters implement `forge.Forge` (`forge/forge.go`).

### Config: each domain owns its table

A domain declares its table of `.git-board.toml` (`conf`), with its defaults
and its checks. A broken table breaks its domain alone. A write changes that
table's text and nothing else. A key that no table declares is reported, and
fails no command.

### The application: one API

`app` opens a board, wires the domains and gives every surface one API. A
method takes a context and a request, and returns a result or an `*app.Error`.
The command line's `--json` and the API print the same structs.

### Errors and exit codes

One table, in `app/errors.go`, gives each class its exit code and its HTTP
status:

| Class | When | Exit code | HTTP |
|---|---|---|---|
| `Internal` | anything else | 1 | 500 |
| `Usage` | a wrong flag, value or key | 2 | 400 |
| `NotFound` | no such entity, or an ambiguous name | 3 | 404 |
| `NoMe` | no one to write as | 4 | 409 |
| `Changed` | the text changed meanwhile | 5 | 409 |
| `Stale` | a write from an older version | 5 | 412 |
| `Busy` | a sync or a release runs | 1 | 409 |
| `Missing` | the datastore can't | 1 | 409 |
| `Forbidden` | the server's checks | 1 | 403 |
| `Off` | an experimental feature is off | 1 | 404 |

### Testing

- `store/storetest` runs on every datastore, `forge/forgetest` on every forge
  adapter and the fake, `view/viewtest` on SQLite and PostgreSQL.
- The JSON blocks of [Data model](../spec/data-model.md) are parsed and folded
  by tests, so the spec and the code can't part.
- The golden boards hold the command line's outputs ([compat](compat.md)).
- The browser tests are in `web/e2e`.
- What a test may reach, and why there are no mocks, is in [ADR
  0006](../adr/0006-one-binary-in-layers.md), sections 5 and 6.

## 4. Speed budget

On 20,000 issues, a git board, 2 CPUs (Xeon 2.1 GHz, Linux). These are the
targets. `testdata/perf/budgets.txt` holds what is timed each night, and its
lines say where a target is not met yet.
[Performance](../guide/performance.md) says how to measure.

| Operation | Target |
|---|---|
| `ls`, view fresh | under 100 ms |
| `ls` after a pull that moved 500 issues | under 300 ms |
| `ls`, first on a clone (no view) | under 3 s |
| `ls "free text"`, first on a clone | under 5 s |
| `show <id>` | under 30 ms |
| `new`, `set`, `comment` | under 50 ms |
| server: `GET /api/issues`, all 20,000 | under 60 ms |
| server: one issue's thread | under 10 ms |

The text index is not part of the first `ls`: it is built after the rows, in
the server's background, or by the first query that searches text.

**Limits:**

- A Markdown board looks at each file at every query. It is for a few thousand
  issues.
- A PostgreSQL board adds one query of all heads: 15 to 30 ms for 20,000
  issues over a network.
- The JSON decoder takes a key in any case, and keeps the last of two equal
  keys. The golden boards have such packs.

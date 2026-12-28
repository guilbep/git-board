---
type: Architecture Decision Record
title: "ADR 0002: Storage"
description: A board is a set of operation logs, kept as packs in git, PostgreSQL, a Markdown folder or a copy of the forges. Every field is a label. A delete hides and does not erase.
tags: [decision, storage, data-model]
---

# ADR 0002: Storage

Formats: [Data model](../spec/data-model.md), [Storage](../spec/storage.md),
[Other datastores and the counter](../spec/datastores.md), [Queries and
search](../spec/queries.md). Use: [Where the board is
kept](../guide/datastores.md).

## Why

People write the board offline, on several clones, with no server to say who
wrote first, and with clocks that differ. Every clone must reach the same
state. A team chooses where its board is kept, and may change its mind. An id
that a datastore hands out breaks each link, sync record and forge marker when
the board moves.

## Decision

### 1. A datastore keeps packs, and only packs

A pack is the JSON blob of one or more operations, byte for byte. Every
datastore implements `store.Datastore` (`store/store.go`).

- The kernel computes a pack's hash, the git blob id of its bytes, without
  git. So a board keeps its ids in every datastore, and moves by a copy.
- The kernel orders the packs. A datastore returns them in any order.
- A write is a compare-and-swap on the entity's version. On `store.ErrMoved`
  the writer reads again.

### 2. What every datastore gives

- the packs of the four kinds: `issue`, `person`, `sync` and `release`
- a compare-and-swap on each entity
- a folder of this machine's own, for the view, the sync lock and the caches.
  For a git board it is `<common dir>/board`.

### 3. What a datastore can give up, and how a feature says so

Each capability beyond section 2 is a field of `store.Caps`, nil when it is
missing. A feature reads the field, never the datastore's name. A missing
capability is `store.ErrMissing` in a sentence that the user reads. The table
is in [Other datastores](../spec/datastores.md#capabilities). Branches, diffs,
tags and proof notes stay in git, whatever keeps the board.

### 4. The forges alone keep no board of their own

`board.datastore forge` keeps a disposable copy of what this machine read of
the forges, in `<folder>/forge-copy.git`. Everything in it came from a forge,
so a lost copy costs one full pull and makes no duplicate. It has no counter.
A board that also syncs to a second forge needs git or PostgreSQL.

### 5. Markdown is a datastore, and the files are a view

`board.datastore markdown:<dir>` keeps the packs as JSON lines in
`<dir>/.board/`, merged by git's union driver. After each write git-board
renders a Markdown file per issue, and it reads hand edits before the next
write. The files are never the record.

### 6. Queries read a disposable view

Lists, filters and search read a local view built from the entities (`view/`).
It holds nothing of its own, and can be deleted at any time.

- It is a SQLite file, `<folder>/v2/view.db`, in pure Go. A PostgreSQL board
  keeps it in its own database.
- A view of an older version is built again, never migrated.
- Each query first catches up with the heads that moved.
- A broken entity fails no query. The view leaves it out and lists it apart.

### 7. Attachments go to S3, not into the board

A file in a comment goes to an S3 bucket that a CDN serves, and the comment
gets a Markdown link. The keys are the server's environment (`ACCESS_KEY_ID`,
`ACCESS_KEY_SECRET`, `BUCKET_NAME`, `UPLOADS_ENDPOINT`). Without them,
attaching is off. The bucket is public and not browsable: a random part in
each key is the only protection.

### 8. Project numbers come from one counter on origin

A project numbers its issues itself, `<PREFIX>-<n>`.

- On git the counter is `refs/board/seq`. Only `origin` hands numbers out: a
  fetch, a commit and an unforced push. A refused push means that someone else
  took the number.
- Only issues that `origin` has get a number.
- Below `start`, an issue keeps its GitHub number: `#2518` is `CO2-2518`.
- `#N` is always a forge's number, and `PREFIX-N` the project's.
- PostgreSQL keeps the counter in a row. A Markdown folder keeps it in a file,
  written on the default branch only.

### 9. An entity is a log of operations

This model comes from [git-bug](https://github.com/git-bug/git-bug). An
entity's state is what its operations add up to. Nothing else is stored.

- An id is 40 hex digits. An issue's or a person's is the hash of its first
  pack, which has a random nonce. An operation's id is `<pack hash>:<index>`.
- A pack's clock is 1 + the highest clock of its parents. The order is (clock,
  pack hash) on every clone. An operation's `time` is for people, and never
  orders.
- A merge joins two heads with an empty pack.
- A writer tries again 5 times at most. A bad operation is refused before it
  is written. Only a sync run takes a lock.
- A reader ignores a field that it does not know. It refuses an operation kind
  that it does not know. The release kind is the exception ([ADR
  0024](0024-releases.md), section 4).

### 10. Every field is a label

- Each field besides the title, the text, the open or closed state and the
  comments is a label `ns:value`. Labels merge one by one, so they never
  conflict.
- `.git-board.toml` gives them meaning. A namespace found on issues is a field
  without configuration.
- A single-value field swaps its value. The workflow status is a field too:
  its last option closes the issue.
- On a forge, a field lives where its mapping says ([ADR
  0008](0008-sync-and-mirrors.md), section 5).
- Acceptance criteria are a list in the description, not data of their own.

### 11. A delete hides, and does not erase

- A `delete` operation hides an issue or a comment in every list, search, page
  and export. It is final: undo does not take it back.
- The text stays in the history of every clone. A secret pasted into an issue
  is leaked: revoke it.
- The sync never brings a deleted item back, and deletes nothing on a forge.
  It closes each forge copy of a deleted issue once, with one note.
- Anyone who writes to the board can delete.

### 12. A name opens one issue or none

One reader of names serves the page, the commands and the fields. A name that
can mean two issues is refused, and the answer names both. A full address is
`<host>/<path>#<number>`. To read a name needs no network. A copied link holds
the issue's id, and the id wins over the address that the link shows.

## What it costs

- The winner of a conflict between clones is arbitrary, not the latest edit.
  The other value stays in the history.
- A single-value field can hold two values after a merge. `git board lint`
  reports it.
- Every load replays the entity's operations. Nothing leaves a log. `git board
  reset --hard` starts a board over.
- Two clones that merge each other directly at the same time keep writing
  merge commits. Their states agree. Through one origin they converge.
- The view has two SQL dialects. `make test-pg` is not in `make ci`.
- Attachments are public to anyone with the link, for a private repository
  too, and stay on the CDN up to a year after a delete. An export has the
  links, not the files.
- An issue has no number until `origin` has it.

## Rejected

- **Ids or last-write times from the datastore:** ids then change when a board
  moves, and clocks differ.
- **A forge's number as the only number:** a board can have two forges, or
  none.
- **Numbers for each person, short hashes, or a new number on conflict:**
  people can't say them, or they change after they are in branch names.
- **Files in the datastore:** every clone and backup grows.

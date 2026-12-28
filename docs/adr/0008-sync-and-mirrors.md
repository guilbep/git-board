---
type: Architecture Decision Record
title: "ADR 0008: Sync with the forges"
description: The board is the only truth, and each forge and the GitHub Project are mirrors. The sync records each agreement, moves only the side that changed, and asks before it sends.
tags: [decision, sync, forges, privacy]
---

# ADR 0008: Sync with the forges

Rules in full: [Where a value lives](../spec/places.md),
[Sync](../spec/sync.md), [Forges](../spec/forges.md). Use:
[Forges](../guide/forges.md).

## Why

People outside the team read and write the issues on GitHub and GitLab, and
some managers keep their priorities in a GitHub Project. A sync must survive a
crash at any point, never post twice, never echo what it pulled, and run from
any clone. A team switches a mirror on, off or round, and what then happens
must follow from the settings alone.

## Decision

### 1. The board is the only truth

Every forge and the GitHub Project are mirrors of the board. A mirror can be
where a change starts. Three settings place every value: `board.datastore`,
the `[forges.<name>]` tables (else the projects that `origin` names), and
where each field lives (section 5). "The board" is a clone's board: two clones
meet through git, not through a forge.

`make proved` fails when a test named in [the table of
cases](../spec/places.md#switching-case-by-case) is gone.

### 2. The bookkeeping is operations in a sync entity

Each forge project has one `sync` entity, with `link`, `seen`, `posted`,
`refused` and `run` operations. It merges like any entity, so any clone can
sync next. A `run` is recorded only when it wrote something.

### 3. A three-way compare, field by field

- The sync compares the board's value, the mirror's and the last agreement.
  Only the side that changed since moves.
- Both changed on a forge: the later change wins, the forge's at the same
  second. Both changed on the Project: the field is held on both sides until a
  person decides.
- Labels and assignees are compared one by one.
- What came from a forge is never sent back to it: the echo rule.

### 4. Markers name git-board's ids

Each issue and comment that the sync creates ends with a hidden marker. It
counts only in a text that sync's own accounts posted. After a cut push, the
next run finds the marker and links it. A read is tried again. A write never
is, as the forge may have made it.

### 5. Where a field lives on a mirror

A field lives where `[forges.<name>.fields.<field>] to` says, else at its
type's default ([the
table](../guide/configuration.md#where-a-field-goes-on-a-forge)). With a
GitHub Project, the fields of `[github-project] fields` live in its columns.
The forge sync writes labels and native assignees only. A field with another
home is held: the sync does not send, pull or remove it there. `milestone:` is
always held. A changed home moves no value until `git board sync --migrate
<field>`.

### 6. Each forge table states its way

`way` is `both` (the default), `push` (a backup: an edit made there is put
back) or `pull` (read-only). With no table, the project that `origin` fetches
from syncs both ways. One that only a push URL names is listed with its sync
off.

### 7. What never happens

- No delete goes to a forge, and no delete comes from one ([ADR
  0002](0002-storage.md), section 11).
- Nothing private is published. Confidential issues are skipped. Nothing from
  a project that is not public goes to a public one without `publish-private`.
  A project whose visibility can't be read is left out. An internal project
  counts as public when it receives, and as private when it gives.
- A text that names a project that may be private waits for a person's yes.
  `--yes` does not send it.
- Line comments of a review stay in git-board.
- A posting account posts for people without a token, under a line that names
  them. Who has a token acts as themselves.

### 8. It asks before it sends

- A run that would write on a forge or a Project first shows what it would
  write, where, and who can read it there. It then sends only what it showed.
  A newer change waits.
- With nothing to send there is no question. With no terminal and no `--yes`,
  it writes nothing and exits 2.
- A first sync with a forge, or 50 creations or more in a run, needs
  `--allow-create`.
- The rule is in `app` and the sync engine. The page and the commands only
  ask.

### 9. One run at a time, and a cut run goes on

An OS lock on `<folder>/sync.lock` stops a second run on the machine. A
PostgreSQL board has a lock that all machines share. The file has the journal
of what a cut run read, and the next run goes on from there. Nothing starts
again by itself.

### 10. Each side has git's verbs

`git board fetch|pull|push` is the git remote, `forge pull|push|sync` the
forges, `project pull|push|sync` the Project, and `sync` all of them. Each one
that writes takes `--check`.

### 11. A board starts over with a mark

`reset --hard` and `push --prune` write a bundle first. A reset leaves a mark,
and two boards with different marks refuse to merge: every issue would be
there twice. The numbers' counter stays.

### 12. One interface to a forge

The engine talks to `forge.Forge`. The fake and each adapter pass one suite.
GitHub's Project is a third mapper beside issues and releases.

## What it costs

- The sync entity grows forever. 3,000 issues make about 21,000 operations,
  read in a quarter of a second.
- A conflict with a forge uses wall-clock time, so a wrong clock can pick the
  wrong winner. The other value stays in the history.
- Who can write on the forge can edit a marker. Without it, a comment is plain
  text.
- Pulled operations have the pull's time, not the time of the change.
- A board that is not in plain git can't list what it sends. It asks each
  time.
- The git push of a sync is not held back: it sends the whole board.

## Rejected

- **Sync state in metadata strings:** git-bug's bridges misread it, and made
  duplicates.
- **The later change wins on the Project too:** a manager's priority must not
  disappear.
- **A fingerprint that must match before a send:** a busy team would be asked
  again and again.
- **Pulls in parallel:** GitHub's rate limits punish bursts.

## Still open

- A filter for each forge, for repositories that share one issue project.
- Two boards that share one Project can settle one conflict in two ways. The
  last one stays there.
- A board outside plain git has no list of what a sync sends.

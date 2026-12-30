---
type: Specification
title: Data model
description: Entities, operations and their ids, and the operations and the state of each kind.
tags: [spec, data]
---

# Data model

The core keeps one kind of record, the entity. This page says what an
entity is, what its operations hold, and how each kind of entity turns its
operations into a state. [Storage](storage.md) says how entities live in
git.

## Entities

An entity is a log of operations. Its state is what those operations add
up to, applied in the [order](storage.md#order) every clone agrees on.
Nothing else is kept in git: no snapshot of the state, no cache.

An entity has a kind and an id:

- the kind is `issue`, `person`, `sync` or `release`;
- the id is 40 lowercase hex characters, `^[0-9a-f]{40}$`, and unique
  within its kind. An issue's or a person's id is a pack hash, and a sync
  entity's is the SHA-1 of its forge key (see [Ids](#ids)). A release's is
  a pack hash too.

An entity's ref names both: `refs/board/issue/3f7a9c2e41b6d08a5e1f93c7b2d4a6e8f0c1b3d5`
is the issue `3f7a9c2e41b6d08a5e1f93c7b2d4a6e8f0c1b3d5`.

Any read or write with another kind, or with an id that doesn't match, is
an error. So no id is a name git refuses for a ref.

## Operations

An operation is one change to an entity, as a JSON object:

| Field | Type | What it holds |
|---|---|---|
| `kind` | string | what the operation does, from its entity's list below |
| `author` | string | the id of the person who made it (see [People](#people)) |
| `time` | integer | when it was made, in Unix seconds |
| `origin` | object | where it came from, on an operation pulled from a forge; absent otherwise (see [Origins](#origins)) |
| `data` | object | the operation's own fields, which depend on its `kind` |

```json
{
  "kind": "comment",
  "author": "b7e41c09d2a85f36e1c4a0d7b9f2e5c83a6d1f40",
  "time": 1792836300,
  "data": {
    "body": "It finds them with is:closed."
  }
}
```

- `kind` is read in the context of the entity: `create` opens an issue in
  an issue, and makes a person in a person. `link` is a sync entity's.
- `author` is a person's id. Each kind's rules reject an empty one, except
  in a person's first pack (see [People](#people)). They check nothing else:
  not its form, nor that the person exists, as it may arrive with the next
  fetch. The trial's `forge:<login>` authors are gone: a pull authors its
  operations as persons (see [Authors](sync.md#authors)).
- `time` is for people to read. It never orders operations: the
  [clock](storage.md#clock) does.
- An operation holds no id. Its id comes from where it is stored (see
  [Ids](#ids)).

Reading an operation:

- a field the reader doesn't know, in the operation or in its `data`, is
  ignored;
- a field missing from `data` is its empty value: an empty string, or an
  empty list. So is an absent `author`;
- an operation whose `kind` is empty or absent, or whose `time` is 0 or
  absent, makes the reader reject its commit (see
  [What a reader rejects](storage.md#what-a-reader-rejects));
- a `kind` the reader doesn't know is an error, which names the kind. The
  reader never drops an operation it can't apply;
- keys are case-sensitive, and an object holds each key once: `Kind` isn't
  `kind`. This holds for packs too. The core's reader checks neither: Go's
  decoder takes a key in any case, and keeps the last of two equal keys.
  It is a known ceiling, marked in `oplog`.

## Ids

An entity's operations are stored in packs, one per git commit (see
[Packs](storage.md#packs)). A pack's hash is the git object id of its
blob, in lowercase hex.

- **An entity's id.** An entity created without an id, an issue or a
  person, gets its first pack's hash. An entity created with an id keeps
  it: a sync entity's id is derived from its forge project (see
  [Sync](#sync)), and the id of an issue pulled from a forge, on a board kept
  in git, from where the forge has it: the SHA-1, in hex, of `issue`, the
  project's forge key and the forge's id of the issue, with a zero byte between
  them. So the clones that pull one forge issue before they exchange the board
  make one issue.
- **An operation's id** is `<pack hash>:<index>`, where the index is the
  operation's position in its pack, from 0.

An issue whose first pack has the hash
`3f7a9c2e41b6d08a5e1f93c7b2d4a6e8f0c1b3d5` has that id. Its `create`
operation, the first in that pack, is:

```json
"3f7a9c2e41b6d08a5e1f93c7b2d4a6e8f0c1b3d5:0"
```

A comment appended later, alone in a pack whose hash is
`8c04e5b1d97f2a63c18e0b4d5f6a7928e3b1c0d4`, is:

```json
"8c04e5b1d97f2a63c18e0b4d5f6a7928e3b1c0d4:0"
```

An operation's id is known once its pack is written. A write retried on a
new head writes a new pack, so its operations get new ids (see
[Updating a ref](storage.md#updating-a-ref)).

## Issues

An issue has a title, a body, a status, labels and comments. It has eight
operations:

| `kind` | `data` | What it does |
|---|---|---|
| `create` | `title`, `body` | opens the issue |
| `comment` | `body`, `meta` | adds a comment |
| `edit-text` | `target`, `body` | replaces the body, or a comment's body |
| `set-title` | `title` | replaces the title |
| `set-status` | `status`: `"open"` or `"closed"` | opens or closes the issue |
| `change-labels` | `add`, `remove`: lists of labels | adds and removes labels |
| `set-meta` | `target`, `meta` | sets metadata on the body or a comment |
| `delete` | `target` | hides the issue, or a comment |

### `create`

```json
{
  "kind": "create",
  "author": "b7e41c09d2a85f36e1c4a0d7b9f2e5c83a6d1f40",
  "time": 1792834200,
  "data": {
    "title": "Search ignores closed issues",
    "body": "Searching for a closed issue finds nothing."
  }
}
```

### `comment`

```json
{
  "kind": "comment",
  "author": "b7e41c09d2a85f36e1c4a0d7b9f2e5c83a6d1f40",
  "time": 1792836300,
  "data": {
    "body": "It finds them with is:closed."
  }
}
```

`meta` is optional: an object of string keys and string values, which
git-board reads, like a review comment's `review:path` or a cycle sign-off's
`cycle:step`. The core gives no key a meaning.

### `edit-text`

`target` is an operation's id: the `create` operation's for the issue's
body, or a `comment` operation's for that comment's body. As `create` is
the first operation of an issue's first pack, the body's target is
`<first pack's hash>:0`: the issue's id with `:0`, but for an issue pulled from
a forge ([Ids](#ids)).

```json
{
  "kind": "edit-text",
  "author": "b7e41c09d2a85f36e1c4a0d7b9f2e5c83a6d1f40",
  "time": 1792836400,
  "data": {
    "target": "3f7a9c2e41b6d08a5e1f93c7b2d4a6e8f0c1b3d5:0",
    "body": "Searching for a closed issue finds nothing, unless the query says is:closed."
  }
}
```

### `set-title`

```json
{
  "kind": "set-title",
  "author": "b7e41c09d2a85f36e1c4a0d7b9f2e5c83a6d1f40",
  "time": 1792836500,
  "data": {
    "title": "Search hides closed issues by default"
  }
}
```

### `set-status`

```json
{
  "kind": "set-status",
  "author": "b7e41c09d2a85f36e1c4a0d7b9f2e5c83a6d1f40",
  "time": 1792836600,
  "data": {
    "status": "closed"
  }
}
```

### `change-labels`

Either list can be empty or absent. A label is a string that isn't empty
and holds no line feed (`\n`), as sync writes a set of labels one per line.

```json
{
  "kind": "change-labels",
  "author": "b7e41c09d2a85f36e1c4a0d7b9f2e5c83a6d1f40",
  "time": 1792836700,
  "data": {
    "add": ["bug", "assignee:guilbep"],
    "remove": ["triage"]
  }
}
```

### `set-meta`

`target` is an operation's id, as for `edit-text`: the `create` operation's
for the issue's own metadata, or a `comment` operation's. Each key of `meta`
takes its value; the other keys stay. git-board resolves a review thread
this way, and keeps what a GitHub Project and git-board last agreed on in
the issue's own metadata.

```json
{
  "kind": "set-meta",
  "author": "b7e41c09d2a85f36e1c4a0d7b9f2e5c83a6d1f40",
  "time": 1792836750,
  "data": {
    "target": "8c04e5b1d97f2a63c18e0b4d5f6a7928e3b1c0d4:0",
    "meta": {"review:resolved": "true"}
  }
}
```

### `delete`

`target` is an operation's id, as for `edit-text`: the `create`
operation's hides the issue, a `comment` operation's hides that comment.
A delete is a tombstone: the text it hides stays in the log, in every
clone that has it ([ADR 0002](../adr/0002-storage.md)).

```json
{
  "kind": "delete",
  "author": "b7e41c09d2a85f36e1c4a0d7b9f2e5c83a6d1f40",
  "time": 1792836800,
  "data": {
    "target": "8c04e5b1d97f2a63c18e0b4d5f6a7928e3b1c0d4:0"
  }
}
```

### Labels

Every field of an issue besides its title, body, status and comments is a
label, written `ns:value`: `priority:high`, `type:bug`. Assignees are
labels too, `assignee:<name>`. A label without a colon, like `bug`, is a
plain label.

```json
["assignee:guilbep", "bug", "priority:high"]
```

The core keeps labels as strings and gives no namespace a meaning: git-board
reads them. Assignees are the one field a forge holds as its own: sync makes
`assignee:` labels the forge's assignees, and says how in Settings › Sync.

### State {#issue-state}

An issue's state follows from its operations, applied in order:

1. The first operation must be `create`. A log that starts with anything
   else is an error, and so is a second `create`, but for one whose `origin`
   equals the first's: another clone pulled the same forge issue. It changes
   nothing, and its id becomes another id of the body, as a target.
2. `create` sets the title and the body, and the status to `open`. The
   issue's author, creation time and origin are the `create` operation's.
3. `comment` adds a comment after the others. The comment's id is the
   operation's id, and its author, time and origin are the operation's.
   A `comment` whose `origin` equals an earlier comment's, in both `forge`
   and `event`, is that same comment: it adds none, and its id becomes
   another id of the earlier comment. A `comment` without an `origin` is
   never the same as another.
4. `edit-text` replaces the text of its target. A target that isn't the
   `create` operation, nor the id of a `comment` met earlier in the order,
   is an error.
5. `set-title` replaces the title.
6. `set-status` sets the status. A status other than `open` or `closed` is
   an error.
7. `change-labels` adds the labels in `add`, then removes the labels in
   `remove`. Labels are a set: adding a label already there, or removing one
   that isn't, changes nothing. Operations apply in order, so the later one
   wins. An empty label, or one holding a line feed, in either list, is an
   error.
8. `set-meta` sets each key of `meta` on its target, which is found as
   `edit-text` finds it. A `comment`'s own `meta` is its first. A target
   that isn't the `create` operation, nor a `comment` met earlier, is an
   error.
9. `delete` of the `create` operation marks the issue deleted. `delete`
   of a comment, by any of its ids, takes it out of the comments: its body
   and metadata go with it. An `edit-text` or a `set-meta` of a deleted
   comment changes nothing, and a second delete neither. A target found as
   `edit-text` finds it, else an error.
10. An operation whose `author` is empty is an error.
11. Any other `kind` is an error, which names the kind.

Two clones that pull the same forge comment before fetching each other each
write a `comment` for it, with the same `origin`. Once they merge, the first
in the order is the comment, and an `edit-text` of either id edits it. The
first wins because it follows the order every clone shares, so every clone
keeps the same one, as with a sync entity's [links](#sync).

An issue's state holds:

| Field | What it holds |
|---|---|
| `id` | the issue's id |
| `author` | the `create` operation's author |
| `created` | the `create` operation's time |
| `updated` | the time of the issue's last operation in the order, whatever it does |
| `origin` | the `create` operation's origin; absent if it has none |
| `title`, `body`, `status` | as the operations left them |
| `labels` | the labels, sorted and unique |
| `comments` | the comments, in the order they were added |
| `meta` | the `create` operation's metadata, as `set-meta` left it |
| `deleted` | true once a `delete` hid the issue; absent otherwise |
| `removed` | the deleted comments, in the order they were added, each without `body` and `meta` |
| `changes` | for each field, the operation that last changed it: its `author`, `time` and `origin` |

The fields of `changes` are `title`, `body` and `status`, set first by
`create`; `label:<label>` for each label an operation added or removed,
present or not; and `comment:<comment id>` for each comment, set by its
`comment` and by each `edit-text` of it, and gone once it is deleted;
`deleted`, set by the `delete` of the issue. Sync reads them (see
[Sync](sync.md#what-git-board-took-from-a-forge)).

A comment holds:

| Field | What it holds |
|---|---|
| `id` | the `comment` operation's id |
| `author` | the `comment` operation's author |
| `time` | the `comment` operation's time |
| `edited` | the time of the last `edit-text` of the comment in the order, by any of its ids; 0 if it was never edited |
| `origin` | the `comment` operation's origin; absent if it has none |
| `body` | its text, as the last `edit-text` left it |
| `meta` | its metadata, as its `comment` and each `set-meta` of it left it |

Like every `time`, `updated` and `edited` are for people to read. They are
the last operation's time, not the highest: when wall clocks disagree, an
operation can carry an earlier time than one before it.

The state isn't stored. Shown as JSON, the issue above, closed and with its
labels changed, is:

```json
{
  "id": "3f7a9c2e41b6d08a5e1f93c7b2d4a6e8f0c1b3d5",
  "author": "b7e41c09d2a85f36e1c4a0d7b9f2e5c83a6d1f40",
  "created": 1792834200,
  "updated": 1792836700,
  "title": "Search hides closed issues by default",
  "body": "Searching for a closed issue finds nothing, unless the query says is:closed.",
  "status": "closed",
  "labels": ["assignee:guilbep", "bug"],
  "comments": [
    {
      "id": "8c04e5b1d97f2a63c18e0b4d5f6a7928e3b1c0d4:0",
      "author": "b7e41c09d2a85f36e1c4a0d7b9f2e5c83a6d1f40",
      "time": 1792836300,
      "edited": 0,
      "body": "It finds them with is:closed."
    }
  ],
  "changes": {
    "title": {"author": "b7e41c09d2a85f36e1c4a0d7b9f2e5c83a6d1f40", "time": 1792836500},
    "body": {"author": "b7e41c09d2a85f36e1c4a0d7b9f2e5c83a6d1f40", "time": 1792836400},
    "status": {"author": "b7e41c09d2a85f36e1c4a0d7b9f2e5c83a6d1f40", "time": 1792836600},
    "label:assignee:guilbep": {"author": "b7e41c09d2a85f36e1c4a0d7b9f2e5c83a6d1f40", "time": 1792836700},
    "label:bug": {"author": "b7e41c09d2a85f36e1c4a0d7b9f2e5c83a6d1f40", "time": 1792836700},
    "label:triage": {"author": "b7e41c09d2a85f36e1c4a0d7b9f2e5c83a6d1f40", "time": 1792836700},
    "comment:8c04e5b1d97f2a63c18e0b4d5f6a7928e3b1c0d4:0": {"author": "b7e41c09d2a85f36e1c4a0d7b9f2e5c83a6d1f40", "time": 1792836300}
  }
}
```

It was made in git-board, so it shows no `origin`, in the issue or in its
changes. A pulled issue's state
does (see [Origins](#origins)).

## People

A person is someone who makes operations: a name, an email, and the
accounts they have on forges. Every operation's `author` is a person's id.
A person is created without an id, so its id is its first pack's hash (see
[Ids](#ids)).

That pack makes the person's id, so no operation in it can name the person
itself. The operations of a person's first pack, the pack whose hash is
its id, may have an empty author: a person created by a pull, or the first
person of a repository, has no one else to name. Every later operation's
author is a person's id.

An account is one user on one forge server:

- `server` is the forge's host, like `github.com` or `gitlab.epfl.ch`;
- `id` is the forge's own id for that user, numeric or opaque, as a string.
  It stays when the user renames their login (see [GitHub](forges.md#github));
- `login` is the user's login there;
- `avatar`, optional, is the address of the user's picture, as the forge
  gave it. It is kept only when it is an `https` address on `server`
  itself. GitLab answers with a Gravatar address for a user who uploaded
  no picture, and that address holds a hash of their email: it is never
  written. A github.com account has none, as its picture's address
  follows from its `id`.

An account is named by its `server` and `id`, compared byte for byte.

A person has five operations:

| `kind` | `data` | What it does |
|---|---|---|
| `create` | `name`, `email` | makes the person |
| `set-name` | `name` | replaces the name |
| `set-email` | `email` | replaces the email |
| `add-account` | `server`, `id`, `login`, `avatar` | adds an account, or changes its login or its picture |
| `remove-account` | `server`, `id` | removes an account |

### `create` {#person-create}

`create` is the first operation of a person's first pack, so its author
may be empty. A pull writes a person's `create` and its `add-account` in
that one pack (see [Authors](sync.md#authors)). A person created in
git-board names the person who created it.

The first person of a repository:

```json
{
  "kind": "create",
  "author": "",
  "time": 1792830000,
  "data": {
    "name": "guilbep",
    "email": "guilbep@example.com"
  }
}
```

Its first pack's hash, `b7e41c09d2a85f36e1c4a0d7b9f2e5c83a6d1f40`, is its
id, and the author of its later operations.

### `set-name`

```json
{
  "kind": "set-name",
  "author": "b7e41c09d2a85f36e1c4a0d7b9f2e5c83a6d1f40",
  "time": 1792830100,
  "data": {
    "name": "Pierre"
  }
}
```

### `set-email`

An empty `email` clears it.

```json
{
  "kind": "set-email",
  "author": "b7e41c09d2a85f36e1c4a0d7b9f2e5c83a6d1f40",
  "time": 1792830200,
  "data": {
    "email": "pierre@example.com"
  }
}
```

### `add-account`

An account the person already has, with the same `server` and `id`, takes
the new `login`. That is how a renamed login is followed. It takes the new
`avatar` too, when the operation holds one. An operation with no `avatar`
keeps the one known. An older git-board skips the key.

```json
{
  "kind": "add-account",
  "author": "b7e41c09d2a85f36e1c4a0d7b9f2e5c83a6d1f40",
  "time": 1792830300,
  "data": {
    "server": "github.com",
    "id": "4815162",
    "login": "guilbep"
  }
}
```

### `remove-account`

```json
{
  "kind": "remove-account",
  "author": "b7e41c09d2a85f36e1c4a0d7b9f2e5c83a6d1f40",
  "time": 1792830400,
  "data": {
    "server": "gitlab.com",
    "id": "9910331"
  }
}
```

### State {#person-state}

A person's state follows from its operations, applied in order:

1. The first operation must be `create`. A log that starts with anything
   else is an error, and so is a second `create`.
2. `create` sets the name and the email.
3. `set-name` replaces the name.
4. `set-email` replaces the email. An empty one clears it.
5. `add-account` adds the account. If the person already has one with the
   same `server` and `id`, it replaces that one's login instead, and its
   `avatar` when the operation holds one that is on `server` over `https`.
6. `remove-account` removes the account with that `server` and `id`.
   Removing one the person doesn't have changes nothing.
7. An empty `name`, `server`, `id` or `login`, in any operation that holds
   it, is an error. The email may be empty.
8. An operation whose `author` is empty is an error, except in the person's
   first pack. An operation is in that pack when the pack hash in its id,
   `<pack hash>:<index>`, equals the person's id.
9. Any other `kind` is an error, which names the kind.

A person's state holds its `id`, `name`, `email` and `accounts`. The
accounts are sorted by (`server`, `id`), in byte order, and unique by both.
The state isn't stored. Shown as JSON, the person above, with accounts on
GitHub and gitlab.epfl.ch, is:

```json
{
  "id": "b7e41c09d2a85f36e1c4a0d7b9f2e5c83a6d1f40",
  "name": "Pierre",
  "email": "pierre@example.com",
  "accounts": [
    {
      "server": "github.com",
      "id": "4815162",
      "login": "guilbep"
    },
    {
      "server": "gitlab.epfl.ch",
      "id": "2342",
      "login": "guilbep"
    }
  ]
}
```

### Who owns an account {#account-owner}

Two persons can hold the same account. Two clones that pull the same forge
user before fetching each other each create a person for it. The account
then belongs to the person whose id sorts first, in byte order. A lookup by
account answers that person.

- **Every clone agrees** once it holds both persons, as the rule reads only
  their ids.
- **The other person keeps the account** in its state. Only lookups pass it
  over.
- **Operations keep their author.** Those written with the other person's
  id still name it.

The GitHub account `583231`, held by the persons
`4a9d2e7f1b0c6e38d5a2f9b4c7e1d0a36b8f2c95` and
`d03f6a1c8e5b2f7940a3c6e9d1b4f8a27c5e0b63`, belongs to the first.

### One human {#one-human}

Persons that hold the same account are one human. The rule goes through
every link: if A shares an account with B, and B another with C, the three
are one group.

- **A surface shows a group as one person**: the author of an issue or a
  comment shows as the one whose id sorts first, in byte order, with that
  person's name and the accounts of all. `author:` matches any name or
  login of the group, and `assignee:@me` any login of yours.
- **The list one chooses who to write as from** (`me --ls`, route 17)
  names every person as themselves.
- **Nothing is rewritten.** Each person keeps its operations, and each
  operation keeps its author.
- **Saying that two persons are one** writes `add-account` on each, for
  the accounts of the other. It uses no new kind, so every git-board reads
  it.
- **Parting them** is `remove-account` of the shared accounts on one.

A group's picture is that of its first github.com account, else the first
`avatar` among its accounts.

### Me

Who "I" am is the local git config key `board.me`, holding a person id:

```sh
git config --local board.me b7e41c09d2a85f36e1c4a0d7b9f2e5c83a6d1f40
```

git never fetches nor pushes config, so it is never shared: each clone says
who it is. Unset, it names no one, as in CI: `Me` gives the empty string,
and no error. `SetMe` doesn't check the id it is given. Only the
repository's local config is read and written (`git config --local`),
never the global one.

## Sync

A sync entity records what the core knows of one forge project: which issue
is which forge issue, and the value of each field that git-board and the
forge last agreed on. There is one per forge project.

Its id is the SHA-1 of the project's forge key, in hex. A forge key names one
project on one forge server, like `github.com/guilbep/git-board-test`, whose
sync entity is:

```json
"56f7a8e819f90e968812bac54ae4b06142d8e735"
```

The adapters fix each forge's form of key.

A sync entity has five operations:

| `kind` | `data` | What it records |
|---|---|---|
| `link` | `issue`, `forge_id`, `number`, `url` | an issue and the forge issue it mirrors |
| `seen` | `issue`, `field`, `value` | the value of one field of a linked issue that git-board and the forge last agreed on |
| `posted` | `issue`, `comment`, `forge_id` | a comment sync posted, and the forge comment it became |
| `refused` | `issue`, `field`, `value`, `reason` | a value the forge refused, not to send again |
| `run` | `started`, `ops`, `since` | a run that wrote something, and when it started |

### `link`

`issue` is the issue's id. `forge_id` is the forge's own id for the issue,
`number` its number in the project, and `url` its web page. All four are
strings.

```json
{
  "kind": "link",
  "author": "b7e41c09d2a85f36e1c4a0d7b9f2e5c83a6d1f40",
  "time": 1792836800,
  "data": {
    "issue": "3f7a9c2e41b6d08a5e1f93c7b2d4a6e8f0c1b3d5",
    "forge_id": "2791543210",
    "number": "12",
    "url": "https://github.com/guilbep/git-board-test/issues/12"
  }
}
```

### `seen`

`field` is one of `title`, `body`, `status`, `labels`, `assignees`, or
`comment:<forge comment id>` for a comment. `value` is a string. The Sync
page says how each field's value is written, and how sync uses it. Three
fields are sync's own: `edited:<forge comment id>`, when the text of a comment
pulled as new was made, if later than the comment ([Clones that sync
apart](sync.md#clones-that-sync-apart)), `deleted`, what became of the copy of an issue
[deleted here](sync.md#deletions), and `unsent`, the version of an issue with
a value that the forge did not take ([A run](sync.md#a-run)). A git-board
that doesn't know a field ignores it.

A `seen` is the base sync compares both sides with. When git-board and the
forge both changed a field, its `seen` stays as it was, so the conflict
stays visible to a later rule. Labels are the exception: they merge per
label, and so can't conflict.

```json
{
  "kind": "seen",
  "author": "b7e41c09d2a85f36e1c4a0d7b9f2e5c83a6d1f40",
  "time": 1792836800,
  "data": {
    "issue": "3f7a9c2e41b6d08a5e1f93c7b2d4a6e8f0c1b3d5",
    "field": "title",
    "value": "Search hides closed issues by default"
  }
}
```

### `posted`

`comment` is the git-board comment's id, and `forge_id` the forge's own id
for the comment sync posted. All three are strings.

```json
{
  "kind": "posted",
  "author": "b7e41c09d2a85f36e1c4a0d7b9f2e5c83a6d1f40",
  "time": 1792836900,
  "data": {
    "issue": "3f7a9c2e41b6d08a5e1f93c7b2d4a6e8f0c1b3d5",
    "comment": "8c04e5b1d97f2a63c18e0b4d5f6a7928e3b1c0d4:0",
    "forge_id": "3318822104"
  }
}
```

### `refused`

`field` names what was refused, as the sync's
[Refusals](sync.md#refusals) says, `value` the value sent, and `reason` the
forge's answer. All four are strings.

```json
{
  "kind": "refused",
  "author": "b7e41c09d2a85f36e1c4a0d7b9f2e5c83a6d1f40",
  "time": 1792837000,
  "data": {
    "issue": "3f7a9c2e41b6d08a5e1f93c7b2d4a6e8f0c1b3d5",
    "field": "assignees",
    "value": "+bob",
    "reason": "no account on github.com"
  }
}
```

### `run`

`started` is when the run started, in Unix seconds. Its author is the
posting account's person, as a run belongs to no issue. `ops` is how many
operations come before it in the log that it is written on. When clones that
wrote apart are merged, more come before it, and the sync knows that this run
did not see them ([Clones that sync apart](sync.md#clones-that-sync-apart)).
An older git-board writes no `ops`, and ignores it.

A `run` with `since` and a `started` of 0 is a mark, not a run's end: a run
that started at `since` found that another clone's records had come in. No
`run` before it counts beyond that time.

```json
{
  "kind": "run",
  "author": "4a9d2e7f1b0c6e38d5a2f9b4c7e1d0a36b8f2c95",
  "time": 1792837100,
  "data": {
    "started": 1792837050,
    "ops": 42
  }
}
```

### State {#sync-state}

A sync entity's state follows from its operations, applied in order:

- Its links, each joining an issue to a forge issue. The first link in the
  order wins. For an issue linked twice, and for one forge issue (one
  `forge_id`) linked from two issues, the later link is ignored.
- A link to an issue not present locally is kept, as the issue may arrive
  with the next fetch. It is skipped until then.
- For each linked issue and field, the value of the last `seen`. A `seen`
  for an issue without a link at that point in the order, or with a field
  not listed above, is ignored.
- Its posted comments. As with links, the first `posted` in the order wins:
  for an issue's comment posted twice, and for one forge comment recorded
  for two, the later is ignored. A comment is its issue and its id: two
  issues can hold the same id, the same pack written to each. So is a `posted` for an issue without a
  link at that point in the order.
- Its refusals, each an issue, a field and a value.
- The time of the last run: the highest `started` of its `run` operations,
  0 when there is none. A listing goes from the last `run` that counts
  ([Clones that sync apart](sync.md#clones-that-sync-apart)).
- An operation whose `author` is empty is an error.
- Any other `kind` is an error, which names the kind.

The first link wins because it follows the order every clone shares, so
every clone keeps the same one.

Two clones that pull the same new forge issue before fetching each other
each write the same issue, as its id comes from the forge's ([Ids](#ids)): once
they merge, it is one issue with what both clones wrote. An older git-board, and
a board kept elsewhere than git, make two, each with a link. Then the first link
holds and the other issue is left unlinked. That issue is a **duplicate**:
its `create` has as `origin` a forge issue linked to another issue. Sync
leaves a duplicate alone, on every project, so it is never mirrored
anywhere. It stays in git-board. Joining duplicates is out of version 1.

## Releases

A release is the record of one released commit: what it shipped, and what
was said about it. git-board writes and reads it; the core stores, fetches,
pushes, merges and watches it like the other kinds, and gives its
operations no meaning. A release is created without an id, so its id is its
first pack's hash. Its seven operations, which git-board reads:

| `kind` | `data` | What it does |
|---|---|---|
| `create` | `commit`, `previous`, `artifacts`, `chart`, `assets` | records the commit, the previous final's tag, the images, the Helm chart and the archives it shipped |
| `set-notes` | `notes` | replaces the notes |
| `comment` | `message` | adds a comment |
| `yank` | `reason` | marks the release yanked |
| `named` | `tag`, `source`, and for a forge's release `forge`, `url`, `author`, `date` | says how a tag on the commit came to exist |
| `published` | `type`, `name`, `version`, `digest`, `place`, `url`, `built`, `sig` | says one artifact is at one place, signed by its writer |
| `scanned` | `name`, `digest`, `tool`, `counts` | says what a scan found in the image `name` at `digest` |

- The first operation must be `create`, with a `commit`; a second `create`
  is an error. An empty `message` or `reason` is an error.
- An operation of a `kind` git-board doesn't know, after the `create`, is
  skipped when read, and its data is never parsed: a newer git-board wrote
  it, and the release still reads. git-board never writes one.
- **One record per commit.** Two clones that record one commit before
  fetching each other make two releases. The one whose id sorts first is
  the commit's record; git-board never shows the other.
- `source` is `cut` (git-board cut the tag), `forge` (a person made its
  release on a forge's page) or `tag` (a tag pushed, nothing more). A
  `named` with no `tag`, another `source`, or `forge` as its source and no
  `forge` is an error. A second `named` with the same `tag` and `source`
  adds nothing. `author` and `date` are the forge's: its account's login,
  and the release's time in unix seconds.
- A `published` with no `type`, `name` or `place` is an error. One with the
  same `type`, `name`, `version`, `digest` and `place` as a line the
  release has adds nothing. Two digests of one artifact are two lines,
  both kept. `built` is true when git-board built the artifact from the
  commit.
- `sig` is the writer's SSH signature of the line, in the namespace
  `git-board-release`. It signs `git-board-release/v1`, then one line each
  for the `commit`, `type`, `name`, `version`, `digest`, `place` and
  `built`, as `<field> <value>`. A line keeps one signature per writer,
  the latest. A second `published` of a line the release has adds only
  its signature. A line with no digest is never signed. Nothing in the
  operation names the signer: the signers file on the base branch does.
- `counts` is the number of findings that have a fix, by severity
  (`CRITICAL`, `HIGH`, `MEDIUM`, `LOW`). `tool` is `trivy`. A cut scans
  each image by digest, built or reused. A `scanned` with no `name`,
  `digest` or `tool` is an error. A later `scanned` of the same image and
  digest replaces the counts, and the operation's time is the scan's.
- The `create`'s `artifacts`, `chart` and `assets` read as `published`
  lines, before the others: an image at its registry, the chart at
  `chart`, an archive at `forge` with its `sha256:` digest, built: only a
  cut writes `assets`.
- Nothing in a release is deleted or edited, but its notes. A wrong
  release is yanked, and the next one fixes it.
- Its names are the tags on its commit, read from git, never stored. A
  `named` line says how a tag came to exist. It doesn't make the tag one
  of the release's names: a tag gone from git is no name, and its `named`
  line stays, as history.

## Origins

An operation pulled from a forge has an `origin`, which says where it came
from:

- `forge` is the forge key of its project;
- `event` names what on the forge it came from.

Sync reads no forge events: `event` is `issue:<forge issue id>` for an
issue's own operations, and `comment:<forge comment id>` for a comment.

```json
{
  "kind": "create",
  "author": "4a9d2e7f1b0c6e38d5a2f9b4c7e1d0a36b8f2c95",
  "time": 1792834200,
  "origin": {
    "forge": "github.com/guilbep/git-board-test",
    "event": "issue:2791543210"
  },
  "data": {
    "title": "Search ignores closed issues",
    "body": "Searching for a closed issue finds nothing."
  }
}
```

An operation made in git-board has no `origin`.

The state of the issue that `create` opens shows its origin:

```json
{
  "id": "6e2b9f4a1d7c03e85b6a2f9c4d1e7b0a3c8f5d29",
  "author": "4a9d2e7f1b0c6e38d5a2f9b4c7e1d0a36b8f2c95",
  "created": 1792834200,
  "updated": 1792834200,
  "origin": {
    "forge": "github.com/guilbep/git-board-test",
    "event": "issue:2791543210"
  },
  "title": "Search ignores closed issues",
  "body": "Searching for a closed issue finds nothing.",
  "status": "open",
  "labels": [],
  "comments": []
}
```

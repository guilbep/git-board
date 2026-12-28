---
type: Specification
title: Threads and versions
description: The metadata keys that a comment carries for steps, threads and verdicts, how versions of a description are counted, and what goes to a forge.
tags: [spec, issues, sync]
---

# Threads and versions

A thread on a description, a suggestion, a verdict and a step are comments
with metadata. There is no entity or operation of their own. The core gives a
key no meaning ([Data model](data-model.md#comment)): git-board does, in the
web page (`web/src/sections.ts`, `web/src/flow.ts`), the cycle and the sync
(`domain/issues/issuesync/meanings.go`).

## The keys

| Key | On | Value |
| --- | --- | --- |
| `cycle:step` | a comment | the id of the step it was written in: `intent`, `review`, `qa`. The old values `1` to `7` are read as the default steps |
| `thread:anchor` | a comment | what it is about, an anchor (below) |
| `thread:reply-to` | a comment | the id of the thread's first comment |
| `thread:kind` | a comment | `suggestion`, when its text has a `suggestion` block |
| `thread:resolved` | a thread's first comment, by `set-meta` | the version that resolved it (`v2`), or a person's id |
| `thread:applied` | a thread's first comment, by `set-meta` | the id of the `edit-text` that applied the suggestion |
| `spec:verdict` | a comment | `approve` or `request-changes` |
| `spec:on` | the same comment | the version that the verdict is on, `body@v2` |

A comment with none of these is a plain comment. The `review:*` keys are for
comments on a line of code.

## Anchors

```text
<text>@v<n>/<section>[#<item>]
body@v1/expected#3        the 3rd item of the list under "Expected", in version 1
body@v2/intro             the text before the first heading, in version 2
```

- `<text>` is `body`, the description. No other text has anchors.
- `<section>` is the heading in lower case, with each run of other characters
  as one `-`. When it repeats, it gets an index: `expected-2`.
- `#<item>` counts list items from 1. Without it, the comment is about the
  section.

## Versions

A version is counted, never stored. Version 1 is the `create`. Each
`edit-text` of the description that changes its text is the next one. An edit
that only ticks or unticks a box is not a version.

## The state of a thread

| State | When |
| --- | --- |
| resolved | its first comment has `thread:resolved` |
| current | its anchor names the current version |
| carried | its section is the same in the current version |
| outdated | its section changed since, and nobody resolved it. It stays open |

An anchor is read against the version that it names, never against the current
one.

## What goes to a forge

- A comment on the description is posted as a plain comment, in time order. A
  comment on a line of code stays in git-board.
- The keys travel in the comment's hidden marker, under the short names
  `step`, `anchor`, `reply-to`, `kind`, `resolved`, `applied`, `verdict` and
  `on` ([Sync › Markers](sync.md#markers)). A value with a space or a `>` is
  left out.
- On GitLab, a reply goes to the discussion of its first comment.
- When someone deletes the marker on the forge, the `thread:*` and `spec:*`
  keys go, and the comment is a plain one.
- The engine can also post a line that quotes the anchor, and a note after a
  new version. git-board does not use these two yet.

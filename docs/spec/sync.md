---
type: Specification
title: Sync
description: How an issue stays the same on the board and on each forge, field by field.
tags: [spec, sync]
---

# Sync

Sync keeps an issue the same in git-board and on each forge project it is
linked to. It pulls what changed on the forge, and pushes what changed in
git-board. [Forges](forges.md) says what GitHub and GitLab need.
[Where a value lives](places.md) states the model these rules serve: one
truth, many mirrors, and the agreement that makes a mirror reversible.

Sync runs with git-board's settings: the forge projects, the posting account
and `publish-private`. They live in git-board's `.git-board.toml`, and
git-board gives them to the core as options. The core doesn't read that
file. With no forge table there, git-board finds the projects in the git
remotes; a GitLab one's numeric id is read before the run, so its key is
the one a table naming that id gives.

M1 built one part of pull, in [Pull, the trial's part](#pull-the-trials-part),
and M2 made its authors people. M3 builds the rest on a fake forge: the
push, the conflict rules, the records, and [a run](#a-run). M4 builds the
GitHub and GitLab adapters.

## Links

A link joins one issue to one forge issue. It is a `link` operation in the
`sync` entity of that forge's project (see [Sync](data-model.md#sync)), so a
project's entity holds every link to that project.

- An issue has at most one link per project, and a forge issue at most one
  issue. Which link holds, and what happens to a link to an issue not
  present locally, are the sync entity's [state rules](data-model.md#sync-state).
- A pull writes a link when it makes an issue from a forge issue. A push
  writes one when it creates the issue on the forge.
- Sync mirrors: an issue goes to every project sync runs with, except where
  [nothing private published](#nothing-private-published) forbids it. Each
  of those projects' entities then holds a link to it.
- A link is never removed. `unlink` is out of version 1.
- `Links` lists every sync entity's links, by issue, as its state rules
  hold them: git-board shows where an issue is with them. `Records` adds
  each link's last seen values, texts without header and marker, and the
  entity's `posted` comments: git-board shows what waits for a forge with
  them. A link's forge key isn't in it, as an entity's id is a hash of the
  key; its `url` names the forge, and a record names its entity.

## Last seen

For each linked issue and field, the sync entity holds the value the forge
showed when git-board and the forge last agreed on it: after a pull took the
forge's value, or after a push the forge accepted. Each is a `seen`
operation; for a field, the latest in the order counts.

| `field` | `value` |
|---|---|
| `title` | the title, as the forge shows it |
| `body` | the description, as the forge shows it |
| `status` | `open` or `closed` |
| `labels` | the forge's labels, without its [assignee labels](#assignees), one per line |
| `assignees` | the forge's numeric user ids of the issue's assignees, one per line |
| `comment:<forge comment id>` | that comment's text, as the forge shows it |

- **One per line:** the values are unique, sorted by byte order, and joined
  by a line feed (`\n`), with none after the last. An empty set is the
  empty string.
- **Compared as strings,** byte for byte.
- **A field with no `seen`** has the empty string as its last seen value.
- **Which `seen` counts,** and which is ignored, are the sync entity's
  [state rules](data-model.md#sync-state).

Labels `bug` and `ui`, as last seen:

```json
{
  "kind": "seen",
  "author": "4a9d2e7f1b0c6e38d5a2f9b4c7e1d0a36b8f2c95",
  "time": 1792836800,
  "data": {
    "issue": "3f7a9c2e41b6d08a5e1f93c7b2d4a6e8f0c1b3d5",
    "field": "labels",
    "value": "bug\nui"
  }
}
```

git-board's value is put in [the forge's form](#the-forges-form) before it
is compared with last seen and with the forge's, as sync would send it
there. The trial compared git-board's values as they are.

### The forge's form

A text goes to a project in that project's form:

1. its mentions and references, translated for that project (see
   [Mentions and references](#mentions-and-references));
2. a header first, when sync posted it there for someone without a token
   (see [Posting for people without a token](#posting-for-people-without-a-token));
3. a quote after the header, for a comment the application gives one
   (`Options.Quote`; git-board's says where a thread comment is anchored):
   one Markdown quote line, `> …`;
4. a marker last, when sync created it there (see [Markers](#markers)).

The parts are joined by a blank line (`\n\n`). The header, the quote and
the marker a text has on a project stay the ones it was created with: sync takes them
from its last seen value there. So the form changes only when the text
does, or a comment's keys (see [Markers](#markers)). A title, a status, labels and assignees have no header and no
marker. A title is translated too.

### What git-board took from a forge

When the last operation that changed a field of an issue came from the
forge it is compared with, its `origin` naming that forge's project, the
field's value is what git-board took from that forge. Sync compares with
that value instead of the `seen`: git-board didn't change it.

- **It is never sent back** to that forge as a change: the forge already
  has it (see [Echoes](#echoes)).
- **It settles two pulls of one comment.** Two clones that pull the same
  forge comment, the forge editing it in between, each write a copy and a
  `seen`. Once they merge, the issue keeps the first copy's text, in the
  issue's order, and `seen` the last value, in the sync entity's order. They
  can disagree. The copy came from the forge, so it counts as last seen: a
  forge edit is pulled, and the stale copy is never pushed over it.
- **Per label and per assignee,** for sets: the operation that last added or
  removed that label.

## Assignees

Assignees are the one field a forge holds as its own. In git-board an
assignee is a label, `assignee:<name>`. On GitHub and GitLab it is one of
the issue's assignees, a user of that forge. Sync never sends an
`assignee:` label to a forge as a label.

- **An assignee label** is the prefix `assignee:`, in any case, followed by
  a name. `Assignee:bob` is one. A bare `assignee:`, with no name, is a
  plain label. The name is kept as it is written.
- **Two fields.** git-board's `labels` value leaves its assignee labels
  out. Its `assignees` value is the forge user ids of the people its
  assignee labels name, found through their accounts on that forge (see
  [People](data-model.md#people)).
- **A label names a person** by a login: the person owning an account on
  the forge's server with that login, compared without case. Failing
  that, by a name: the person of that name with an account there. The id
  is that account's.
- **Pulled,** a forge assignee becomes `assignee:<login>`, with the login
  of their account on that forge, and gets a person as an author does (see
  [Authors](#authors)). A removed one takes away every assignee label
  naming them.
- **A label naming the login of one of the forge's assignees** holds that
  assignee, even with no person: it is never sent as a removal.
- **A forge's own label that looks like an assignee label,** as an older
  sync left on some issues, is in neither field. Sync leaves it as it is.
- **A name that matches no account on the forge** is refused there (see
  [Refusals](#refusals)).
- **A forge takes the whole set.** Sync sends the forge's set, plus what
  git-board added and less what it removed, and reads back what the forge
  kept. An assignee it didn't keep is refused.
- **GitLab's free edition takes one assignee per issue.** The others stay
  in git-board, with one warning (see [GitLab](forges.md#gitlab)).

### A person with no forge account

Issue #87, 2026-11-04. On a board that never synced with a forge, nobody
has a login, yet `assignee=+@me` and `involves:@me` must work.

**Decision: an assignee label names such a person by their name, as it
is written (`assignee:Ada Lovelace`).** `@me` is the person you write as:
their forge login, else their name (`MyName`). In a filter, `@me` matches
a label naming you by any of your logins or by your name (`MyNames`), so a
label written before you had an account stays yours after. A sync sends
that label as your account where you have one, by the rule above ("failing
that, by a name"); the label itself stays as written, and a second sync
sends nothing.

Why the name and not a handle derived from it (`ada-lovelace`):

- The rule above already maps a name to an account: a handle would need a
  third rule, here and in the import (`import --md` finds people by name
  or login).
- The fields already offer a person with no login by name (`Logins`), so
  labels made in the web UI are names today.
- A handle collides and changes with the name, and nobody reads it
  anywhere else.

What it costs: a name with a space is quoted in a typed filter
(`"assignee:Ada Lovelace"`); `@me` needs no quotes. A person never gets a
forge account by a sync alone: a pull makes a person of each forge user
it meets, and joining that person to yours is not built.

## The four cases

For each field of a linked issue, sync compares git-board's value (G) and
the forge's (F) with last seen (S):

| G = S | F = S | Case | Sync |
|---|---|---|---|
| yes | yes | nothing changed | does nothing |
| yes | no | the forge changed | pulls: git-board takes F, and last seen takes F |
| no | yes | git-board changed | pushes: the forge takes G, and last seen takes G |
| no | no | both changed | the later change wins, pulled or pushed as above |

- **Both changed, to the same value** (G = F): nothing is sent, and last
  seen takes F. So does any field where G = F and last seen differs.
- **Later** compares the `time` of git-board's last operation on that field
  with the time the forge gives its change: its latest change of that
  field, else what [Forges](forges.md) says for that forge. At the same
  second, the forge's wins: it is already public, and pulling sends no
  notification. This settles a conflict only. The order of a log never
  reads `time` (see [Order](storage.md#order)).
- **The other change stays in the history.** git-board's log keeps its
  operation, and the forge keeps its own history of the issue.
- **Labels and assignees are sets.** Each label and each assignee is
  compared on its own, so changes made on both sides merge. They can't
  conflict: on one label, both changed means both made the same change.
- **A label push is a diff from last seen,** never git-board's whole set.
  So pushing without pulling first keeps whatever labels the forge gained
  since. Last seen then takes S, plus the labels added and less the labels
  removed, not the forge's set: a label the forge gained is left for the
  next pull to bring in.
- **A held label stays in git-board** on that project (`Options.Held`):
  never sent there, and the project's own copy is neither pulled nor
  removed. git-board holds, on GitHub with a Project, the fields the
  Project holds, and on every forge the fields naming issues (`parent:`,
  `blocked-by:`…) and `milestone:`: each fact has one home there.
- **Comments.** Each comment's text is a field. A comment new on one side
  is added to the other. Adding never conflicts.
- **An issue not on a project yet** is created there from its current
  state: its title and body, then its comments, then its status, labels
  and assignees. Issues go oldest first, so the forge's numbers follow
  git-board's order. Its history isn't replayed: that would mean more
  writes and more notifications.
- **A run** reads the issues each forge lists as updated since the last
  run. It can also sync one issue alone, with the same rules (see
  [A run](#a-run)).

A pulled operation names its forge project and the event it came from in
its `origin` (see [Origins](data-model.md#origins)).

## Conflicts

Users meet two rules, one per kind of conflict:

- **Between clones, by the order.** Two clones that change one field
  offline both keep their operation. Once they merge, the operation later
  in the [order](storage.md#order) wins, whatever their times say. Every
  clone agrees, as the order is the same everywhere.
- **Between git-board and a forge, by time.** When both changed a field
  since they last agreed, the later change wins: the times of git-board's
  operation and of the forge's change, as [The four cases](#the-four-cases)
  says. The clones' winner is the operation compared.

## Push

The push sends git-board's changes to each project. For a project, it takes
the issues present locally, oldest first, by creation time and then id.

1. **Create** each issue that may go to the project and isn't linked there:
   [A new forge issue](#a-new-forge-issue).
2. **Then, for each linked issue** whose git-board value differs from last
   seen in some field, in the forge's form, read the forge issue, compare
   each field, and write: [A linked forge issue](#a-linked-forge-issue).

Creating every issue first lets the texts of the others translate their
references to them in the same run.

Each write goes with its author's token when they have one there, else
with the posting account (see
[Posting for people without a token](#posting-for-people-without-a-token)).
Its author is the author of git-board's operation that last changed the
field. For labels and assignees, sent in one write, it is the author of the
latest of their operations.

After each write the forge accepts, sync records it at once: the link, the
`posted` or the `seen` (see [Records](#records)). A run that stops then
loses nothing.

### A new forge issue

An issue may go to a project unless:

- it is linked there, by any link, effective or not;
- its `create` came from that project: it was pulled from there, and a
  forge issue gone from there isn't created again;
- it is [a duplicate](data-model.md#sync-state);
- [nothing private published](#nothing-private-published) forbids it;
- the project [refused](#refusals) to create it.

Sync creates it with its title and body in the forge's form, the body with
the issue's marker. Then it records the link and the `seen` of what a new
forge issue shows: `title` and `body` as sent, `status` `open`, and empty
`labels` and `assignees`. The issue is then linked, and the rest of it is
sent as for a linked issue: comments, then status, labels and assignees.

### A linked forge issue

The push reads the forge issue from the run's listing, else alone. A forge
issue that is gone, as [Deletions](#deletions) says, or confidential, gets
nothing. Then, in this order:

- **title,** **body:** set, when git-board changed it;
- **comments,** in the issue's order:
    - a comment the forge doesn't have, and that sync never posted there,
      is posted with its marker, then recorded with a `posted` and a
      `seen`. A comment whose `origin` names that project is the forge's,
      and isn't posted back. A comment git-board keeps local, its line
      comments (`review:*` metadata), is never posted: the run's `Local`
      option says which, from a comment's metadata;
    - a comment the forge has, whose text git-board changed, is edited;
- **status:** set, when git-board changed it;
- **labels:** one write adds the labels git-board added since last seen and
  the forge hasn't, and removes the ones it removed that the forge still
  has;
- **assignees:** one write of the whole set, as [Assignees](#assignees)
  says.

A field both sides changed is pushed when git-board's change is the later.

## Records

Besides links and last seen values, the sync entity records what a run
needs to remember (see [Sync](data-model.md#sync)):

- **`posted`**, for each comment sync posted: which git-board comment the
  forge comment is. A comment recorded on a project is never posted there
  again, even once deleted on the forge.
- **`refused`**, for each value a forge refused: the field, the value, and
  the forge's reason (see [Refusals](#refusals)).
- **`run`**, at the end of a run that wrote anything: the time the run
  started. The next run lists the issues updated since the latest `run`
  of the project that counts (see
  [Clones that sync apart](#clones-that-sync-apart)). A run that wrote
  nothing records nothing, so a quiet repository's sync entity doesn't
  grow.

## Echoes

A forge shows back what sync sent it: the title it set, the comment it
posted. That echo isn't a change made on the forge, and sync doesn't pull
it again.

- **Fields.** After each write the forge accepts, sync appends a `seen` with
  the value sent. The forge then shows last seen, so there is nothing to
  pull.
- **Origins.** An operation pulled from a forge names that forge in its
  `origin`. Sync never sends it back to that forge as a change: the forge
  already has it (see [What git-board took from a forge](#what-git-board-took-from-a-forge)).
- **Markers.** Each issue and comment sync creates on a forge carries a
  marker, hidden in its text, naming its git-board id. Sync's accounts are
  the posting account and the token owners' it posts as. A forge issue
  or comment that sync's accounts posted with a marker is the git-board
  issue or comment the marker names. Sync links or records it,
  and never pulls it as new. While that issue or comment isn't present
  locally, sync skips it, and says once per forge how many issues it
  skipped.
- **After a start-over, an old marker is adopted.** `Options.AdoptBefore`
  is the time of the board's reset mark, set on a board that syncs one
  forge. A marked forge issue created before it, or a marked comment
  posted before it, whose id isn't here, is pulled as new, as a forge-only
  copy pulls it. The reset guard refuses any board that holds the old ids,
  so they never arrive. One created at the mark's second or later waits.
  With two forges it stays 0: the issue adopted from one has no link on
  the other, and the push posts it there again.
- **A marker counts only from sync's accounts.** In anyone else's text it
  is just text, so no stranger can tie a forge issue to a git-board one.
- **A write is never retried blindly:** one the forge made without
  answering would be made twice. A run that stops after a write and before
  its record leaves the marker, and the next run finds it (see
  [Crash recovery](#crash-recovery)). Sync retries only a write the forge
  turned away for its rate limit (see [Forges](forges.md)).

### Markers

A marker is an HTML comment, which forges don't show, on the text's last
line:

```text
<!-- git-board issue 3f7a9c2e41b6d08a5e1f93c7b2d4a6e8f0c1b3d5 -->
<!-- git-board comment 8c04e5b1d97f2a63c18e0b4d5f6a7928e3b1c0d4:0 -->
```

The first names an issue, in its body. The second names a comment, by its
id. A third kind, `<!-- git-board version <id> -->`, ends the note sync
posts after pushing a new body, when the application gives one
(`Options.Published`; git-board's reads `**Published v2** · § Expected
changed`): it is posted once per id, by the body edit's author, recorded
with a `posted` under that id, and never pulled as a comment. Pulled back, a text sync's accounts posted loses its header, its quote
and its marker.

A comment's marker also carries keys of its metadata, after its id, as
`key=value` pairs separated by spaces; which keys, under which names, is
the application's (`Options.Carry`; git-board's are in
[Threads and versions](threads.md)):

```text
<!-- git-board comment 9c41e5b1d97f2a63c18e0b4d5f6a7928e3b1c0d4:7 step=1 anchor=body@v1/expected#3 -->
```

A comment posted under a quote has the word `quoted` after its id, before
its keys: pulled back, its text loses the quote line only then, so a text
of its own starting with a quote keeps it.

The keys are rebuilt from the comment's metadata each run, so a metadata
change alone edits the forge comment. A forge edit of a comment sync
posted sets the metadata its marker's keys say (`Options.Restore`); with
the marker deleted, the comment is plain text from then on, and Restore
says which keys that clears. A comment never edited on the forge comes
back by its record, its metadata untouched.

A copy of another forge's comment also carries two keys. `of` says of which
comment it is a copy, so that a clone that pulled the same comment knows it.
`at` says when its text was made, and which text that is ([Clones that sync
apart](#clones-that-sync-apart)):

```text
<!-- git-board comment 9c41e5b1d97f2a63c18e0b4d5f6a7928e3b1c0d4:7 of=6cbc5284b28d6412 at=1771405200.5d0f3a91 -->
```

`of` is the first 16 hex digits of the SHA-256 of `comment:<id> <second>`: the
comment's id on its forge, and the Unix second it was made.

- Everyone who reads the copy can read it, so nothing in it names the forge, its
  host, the project or a person, and no guess of such a name can be tested
  with it.
- Two forges can give the same id to two comments. They would pair only if both
  were on this one issue and made in the same second.
- It doesn't change when the text does.

`at` is the Unix second when the text was made, where it was made, then the
first 8 hex digits of the SHA-256 of `<marker's id> <second> <text>`.

- The text is what sync sends, without its header, its quote and its marker, and
  without the spaces at the end of a line or of the text, which a forge can
  drop. The adapters already read `\r\n` as a new line.
- Sync writes `at` again only with another text. While the hash is the text's,
  sync wrote the text, and it counts as made at that second, whenever it was
  sent. When it is not, a person changed the text, at the forge's time of the
  edit. A forge that changes the text itself looks like that person: its text
  is pulled once and goes to the other forges, as for any comment, and that is
  the end of it.
- A text set back by a person to the one that sync sent counts as the old one:
  it wins over nothing that changed elsewhere meanwhile.
- The hash tells nothing of the text beside it. After a person edits the copy,
  it is still the former text's, until sync writes the next. So who can
  read the copy can test a guess of what was there. A salt would not
  help, as it would be in the marker too: the id and the second in the hash only
  keep two equal texts from having one hash. To take a secret back, delete the
  comment, and change the secret. A forge can show the former texts anyway.
- The second is that of the last edit on the first forge. The header already
  names the day.

Neither key is metadata. A copy posted without them stays without them, so
nothing already posted is written again, and taking them out on the forge is no
edit.

On a forge whose comments form threads (GitLab's discussions,
`forge.Replier`), a reply is posted in its root's thread: `Options.ReplyTo`
names the root, and the root's forge comment is its record's. With the
root not posted, or gone from the forge, the reply is a comment like any
other. GitLab can't resolve an issue's thread through its API, so the
thread's state stays in the keys. GitHub's comments are flat: the quote
line says what a reply answers.

## Posting for people without a token

- **A token owner acts directly.** A change goes to a forge with its
  author's own token when they have one there, as them. Their texts carry
  the marker, and no header.
- **Otherwise the posting account posts it.** A text posted that way starts
  with a header naming its author, the date it was written, and where:
  git-board, or the forge it was pulled from, as a link to the original.
- **The link** tells a mirror from its original, for people and for sync.
- **Titles, statuses, labels and assignees** carry no header. The forge
  shows them as the posting account's changes.
- **Read back,** a text sync posted loses its header and its marker.

The header is one line in italics. Its author is the person's name, its
date the text's creation day in UTC, and the link the original issue on
the forge the text came from:

```text
*From ann, 2026-10-24, in git-board.*
*From ann, 2026-10-24, on [github.com/guilbep/git-board-test#12](https://github.com/guilbep/git-board-test/issues/12).*
```

The header is built from the text's operation, never from the time of the
run, so the same text always gets the same header.

[Forges](forges.md#accounts-and-tokens) says where tokens come from.

## Mentions and references

A text names people and issues of the place it was written: the project of
the operation that wrote it, given by its `origin`. A text written in
git-board keeps its mentions and references as they are, and so does a text
sent back to its own project.

- **Mentions are defused.** A mention, `@login`, in a text sent to a forge
  other than its own, goes as code, `` `@login` ``, so that it notifies no
  one there. A lone backtick opens no code span, so a mention after it is
  still defused.
- **`#n` becomes the mirrored issue's number.** A reference, `#n`, names
  issue n of the text's own project. Sent to another project, it becomes
  that project's number for the same issue, when the issue is linked there.
  Otherwise it becomes a link to the original issue, when that one is
  linked on its own project. Otherwise it goes as code, `` `#n` ``, so it
  can't point at the wrong issue.
- **So a reference is never mirrored as it is.** No `#n` reaches another
  project unchanged, where it would name another issue.
- **Titles are translated too,** as a title may hold a number, like a
  workflow's `(#2518)`. A title shows no link, so a reference sync can't
  translate is `` `#n` ``. A title's mentions stay as written.
- **A title naming its own issue** can be translated only once that issue
  exists on the forge. Sync creates the issue, then sets its title again.
- **An edit made on the forge** is that forge's text: git-board takes it as
  the forge shows it, without its header and marker. Sync never pulls back
  what it sent (see [Echoes](#echoes)), so nothing is translated back.

A mention is `@` and a login, of letters, digits, `-`, `_` and `.`, less
any `.` it ends with, not after a letter, a digit or `_`. After a lone
backtick, its code span is sent after a space, so that the two don't make
one run of backticks. A reference is `#` and digits, not after a letter, a
digit, `_`, `&` or `/`, nor followed by a letter, a digit or `_`. Neither
counts inside a code span: a run of backticks and what follows it, up to
the next run as long. A run that no run as long follows is a lone one.

## Refusals

A value a forge refuses stays in git-board, with one warning naming the
value and why.

- **Refused** means for good: the forge answers that the account may not
  do it, or leaves the value out, as GitHub does with an assignee who has
  no access.
- **The rest goes through.** Other values of the same issue are still sent,
  and so are the other labels of the same write: an adapter names the
  labels it refused (`forge.Refused`), sends the others, and sync records
  only those refused.
- **Last seen keeps the forge's value.** The refused value is still
  git-board's change.
- **Once per value.** Sync records the refusal, warns once, and doesn't
  send that value again. A later change of that field is tried.
- **The value** recorded is the one sent, in the forge's form. For labels
  and assignees, each is its own value: `+bug` for adding `bug`, `-bug`
  for removing it, and `+bob` for assigning the name `bob`. For a comment
  not posted yet, the field is `comment:<git-board comment id>`. For an
  issue the project won't create, the field is `issue` and the value
  empty.
- **A rate limit isn't a refusal:** sync waits, and tries again (see
  [Forges](forges.md)).

## Deletions

Sync deletes nothing on a forge, and takes no delete from one. An issue
deleted in git-board closes its forge copies.

- **An issue or a comment deleted on a forge** stays in git-board. A linked
  issue gone from the forge stays linked. Sync writes nothing to it, and
  doesn't create it there again.
- **A comment sync posted** and the forge deleted isn't posted again: its
  `posted` record stays.
- **An issue deleted in git-board** (a `delete` of its `create`, see
  [Data model](data-model.md#delete)) stays linked to its forge issues. A
  pull finds the link and skips it. Nothing is pulled into it, and no new
  issue is made from the forge's. An issue deleted before any push is
  never created on a forge.
- **The push closes each forge copy of a deleted issue, one time.** On a
  forge that it writes to (a `way` other than `"pull"`), it reads the
  copy. An open copy is closed. Then it posts one note: "Deleted in
  git-board. This issue no longer syncs." It records the outcome as the
  seen field `deleted`: `closed`, or `gone` when the copy is not found. A
  refusal is recorded as any refusal is. A copy with an outcome is not
  asked again, even when someone opens it again on the forge. A check
  (`--check`) counts the close and the note, and makes neither. An issue
  deleted before this rule, still linked and open, is closed on the first
  run.
- **A comment deleted in git-board** isn't pulled again: one pulled from
  the project is known by its origin, one sync posted by its `posted`
  record or its marker. Its forge copy isn't edited.
- **git-board deletes nothing on a forge.** A `delete` hides the issue or
  the comment in git-board. The forge keeps its copy, closed for an issue
  ([ADR 0002](../adr/0002-storage.md), section 11).
- **"Not found" is checked twice.** Sync takes a forge issue as deleted only
  when the posting account's token gets "not found" too. A forge gives
  the same answer when a token lacks access to a private project. When
  that account reads the issue, the write is refused; when its read fails
  otherwise, the run stops with that error, and records nothing.

## Nothing private published

- **Confidential issues are skipped.** Sync doesn't list them, pull them or
  push to them. Reading one on its own is an error. An issue that turns
  confidential once mirrored keeps its mirror, which then no longer syncs.
- **A public project gets nothing pulled from one that isn't,** unless
  `publish-private` is set. An operation whose `origin` names a project
  that isn't public is never sent to a public one. An issue whose `create`
  came from such a project isn't created on a public one, so nothing else
  of it goes either. Nor is one whose title or body such a project last
  changed: the create sends them, and nothing creates it with the values
  from before that change. For a field, the operation is the one that last
  changed it; for a comment, its `comment` and its last edit. After each
  push to such a project, the run says how many issues kept something off
  it, and that `publish-private` sends it: one line per project, on the
  command line and on the Sync page.
- **Each run reads the visibility** of every project it syncs with. One
  it can't read is left out of the run, as a destination read as not
  public would take what is private: the others sync, and the run returns
  an error naming it. A project the run doesn't sync with counts as not
  public.
- **An internal project** (GitLab's, or a GitHub Enterprise's), which
  every user of its forge may read, counts as public as a destination and
  as not public as a source. That fails closed both ways: nothing private
  goes to it, and nothing of it goes to a public project, unless
  `publish-private` is set. Between two internal projects, nothing goes
  either. The cost, if that's too strict: private to internal needs
  `publish-private`.
- **A security finding that nobody published goes to a private project
  only** ([ADR 0001](../adr/0001-proof-cycle-and-findings.md), section 12).
  A comment with `security:severity` and without `security:published` is
  not sent to a public or an internal project. An answer to it
  (`security:of`) and a reply to it wait with it, and so do the looks
  (`security:look`) of an issue that has one. A new text of one that is
  there already waits too. `publish-private` and `--yes` do not lift it:
  `publish-findings` does, as it sets the mark. The run counts them for
  each project, apart from the changes made since its summary. A finding
  kept in the clone is no comment, and no sync sees it. The page and `git
  board cycle` say of a finding that it waits when the settings have a forge
  that a sync sends to. They ask no forge who reads it, and say so: "unless
  the forge is private".
- **A push of the board is not held by such a finding: it warns.** It reads
  the issues that differ from this clone's copy of the remote's board, and
  counts the findings that the copy lacks. With one, it asks who reads the
  remote, and says "This push sends 1 security finding, and everyone can
  read origin."
- **The issue says it.** A whole sync notes, for each forge that it pushes to,
  the issues that it kept something of off that forge, in the clone's
  `board/kept-off.json`. An issue's page, `git board show` (`kept_off`) and the
  terminal's page name those places. The next whole sync writes the note again.
  A check, a sync of one issue and one with `--only` leave it as it is.
- **A git remote is a destination too.** `git board push`, Sync's git
  step and `push --prune` send all of `refs/board/*`, so the rule applies
  to the whole push: when the board holds a sync entity, the forge behind
  the remote's push URLs, as resolved and as written (the fetch URL when
  there is no `pushurl`), is read.
  If it is public or internal and any operation's `origin` names a project
  that isn't public (one not configured counts as not public), the push is
  refused, unless `publish-private` is set. An `origin` that names the
  remote's own forge project does not count: those issues go back to the
  project they came from, to the same audience. A board with no sync entity is
  pushed with no check. A remote that is a local path is pushed with no
  check. A host that names no forge is pushed, and the note says its
  visibility went unread. A forge whose visibility can't be read is
  refused, with the reason. A release record's operations that a pull
  took from a forge's release (its `named` line, and its notes when they
  are that release's text) carry an `origin`, whose `event` is
  `release:<tag>`, and count as an issue's do. A board with release
  records and no sync entity is checked too. The releases' own push,
  which a cut and a release's notes make, sends the records and the
  people only. It is refused by the records' `origin` alone: the issues
  stay here, so they don't count. People aren't checked: a
  person carries no `origin`, though a person a pull made holds a forge
  account's login and id.

## Releases

Every repository's releases meet its forges too (ADR 0024), with no
`[release]` table needed. A forge-only board has none.

- **A pull takes in**, with `pull-new`. Each release tag gets a `named`
  line on its commit's release record, made when missing. Its source is
  `cut` when git-board cut the tag, `forge` when a forge has a release of
  it, and `tag` otherwise. A forge's release brings its link, its
  account, its date, and its text when the record has no notes. A draft is
  no release. A tag already named is left alone, but a release made later
  on a forge adds a `forge` line to a plain tag's. A clone with no
  `board.me` takes nothing in. Only a whole sync takes in, past its pull
  (or with no remote): the forge step alone (`git board forge`) takes
  nothing in, so two clones never write two records of one commit
  before they meet.
- **A push publishes**, with `send`, on each forge that isn't a read-only
  mirror. Each release tag with a record is the forge's release of that
  tag: made when missing, its notes and its yank kept the same. A record
  with no notes leaves the forge's text as it is. After a release is
  taken in, the record wins: a push writes its notes over an edit made on
  the forge.
- A forge's release is found by its tag, so no sync record is kept.

## Crash recovery

A run can stop anywhere: a crash, a network error, a write the forge made
without answering. The next run picks up from what is in git and on the
forge, and never makes a thing twice.

- **An issue pulled but not linked.** The pull wrote the issue, then
  stopped before its link. The next pull finds the forge issue unlinked,
  and an issue whose `create` has that forge issue as `origin`: it links
  that one, the first by id, instead of creating another. Its fields are
  then [what git-board took from the forge](#what-git-board-took-from-a-forge).
- **An issue posted but not linked.** The push created the forge issue,
  then stopped before its link. The next pull, or push alone, finds the
  forge issue with a marker from sync's accounts, and links the issue the
  marker names, with the `seen` a new forge issue gets: the title and body
  as the create sent them, header and marker included, so that a forge
  edit made since is the forge's change. The issue may have changed here
  since the create, so each of the two is the forge's when an earlier
  state of the issue sends it: an edit made here since is git-board's change.
  Else, or when the forge says that the field changed there after the create,
  what was sent can't be told, and the last seen value is empty: both sides
  changed, and the later wins
  ([The four cases](#the-four-cases)). The push then sends the rest.
- **A comment posted but not recorded.** The next pull finds the forge
  comment's marker, and records it with a `posted` and a `seen`. It isn't
  posted again.
- **A field written but not seen.** The forge then shows git-board's value:
  G = F, and last seen takes F.

## A run

A run syncs git-board with every project it is given. Each project's
`[forges.<name>]` table states its `way`, the direction the run takes
with it (ADR 0008): `push`, a mirror that only receives (a backup — the
run writes to it, and pulls nothing from it: an edit made there is
put back to the board's value at the next run, which counts it as
restored, and it never reaches the board); `pull`, a read-only mirror (the
run reads its issues, and writes nothing there); or `both`, the
default, which pulls and pushes. The run reads every project's listing
whatever its way: the push compares against it, and a push-only forge's
push links by marker first:

1. It takes the run's lock: an OS lock (`flock`, or `LockFileEx` on
   Windows) on `board/sync.lock` in git's common directory, held while the
   run has the file open. Another run holding it for more than a tenth of
   a second is an error naming its process: a look at the lock (is a run
   going on? where did the last stop?) holds it an instant, and is waited
   out. The OS drops the lock when the process ends, however it ends,
   so a run killed mid-way blocks no other. The file is never removed:
   a run that opened it just before would lock a file no other run sees.
2. It reads each project's visibility, and its posting account. A project
   whose visibility it can't read is left out, and the run returns that
   error at its end; a posting account it can't read stops it.
3. It pulls from each project whose way pulls: the issues listed as
   updated since that project's last `run` that counts
   ([Clones that sync apart](#clones-that-sync-apart)), or since the last run that
   left it quiet when that one is later (the journal's, below), or every
   issue when there is none. A listing reads a request per page: an issue whose comments cost
   a request of their own is listed partial, and the pull completes each
   issue as it reaches it, before anything reads its comments.
4. It pushes to each project whose way pushes. As every project is pulled
   first, an issue pulled from one goes to the others in the same run.
5. It records a `run` in each project's sync entity it wrote to. A
   project it wrote nothing to keeps its entity as it was: the journal
   records that run's start instead (a quiet start), unless the project
   has no sync entity yet, as a first pull may hold back what it read.

**Parts left for the next run.** A run can write some of its parts and
leave the others: `pull-changes`, `pull-new`, `create` and `send` (`git
board sync --only`). If a part is left out, the run records no `run`
and no quiet start. It does not journal the issues of that part. The
next run lists them again.

**Writes held.** A run can be asked to send only some of its writes. One
held is neither sent nor recorded, so the next run finds it again. When a
held write is over an edit made on the forge (a conflict, or a backup's own
edit), the run records no `run` for that project and no quiet start: only
the listing shows that edit.

**Values not sent.** A forge can fail to take a value over an edit made
there: it refused the value, the value is private and the forge is not, or
the forge is only read (`pull`). That run is recorded, so no later listing
shows the edit. When the value here goes back to the one both agreed on, the
forge's edit is the only change left, and the board must take it. So at its
end a whole run records a `seen` for the field `unsent` of that issue. Its
value is the issue's version here when the two were compared. A run compares
it with the issue's version now, which asks the forge nothing:

- the issue did not move here: nothing is read, however long the value waits;
- it moved, by an edit, a fetch or another forge: the run reads that one
  issue as if it were listed, and records the new version;
- nothing waits any more: the value is `""`.

It is in the sync entity, not in the journal, so another clone knows it too.
An issue with such a value, still waiting to go, shows as changed on both
sides (its forge's `conflict`). A new comment that waits does not count, as
it is over no edit. `unsent` does not say which value it was, though: when
that value went back and another change to the issue waits, the issue shows
as changed on both sides until the next run.
A run that is cut records none: the next one lists the issue again.

**Forges left out.** Which forges the last run could not reach, and why, is a
file of the clone, `board/left-out.json`: another clone can reach them. A run
or a check that reaches a forge takes its line out. An issue's page and `git
board show` read it (`left`).

**What came in.** For each forge and issue, a whole sync counts the changes
that it brought into the issue from that forge:

- the title, the description, the status, the labels and the assignees count
  one each, however many labels moved;
- each comment counts one, new or edited;
- an issue pulled as new counts nothing: all of it is new. Nor does what
  git-board sent, nor a forge's edit that lost to a later change here.

The count is in a file of the clone, `board/came-in.json`, as the last sync is
the clone's own. An issue's page and `git board show` read it (`came_in`),
and nothing is asked of the forge. It goes away at the next whole sync that
pulls from that forge, which writes its own count. When a sync stops before
the end of that forge's pull, the next one goes on and adds to its count. What
fails after the pull, as a push or a release, changes nothing. These leave the count as it is: a check, a
sync of one issue, a push alone, a sync that leaves the forges' changes for
the next (`--only`), and a sync that could not reach the forge. The count of a forge whose
sync is off is not shown.

**Going on after a cut.** The lock file also holds the run's journal:
- its first line is the run's own, with its process id and start;
- then comes a line for each forge issue the pull finished, naming the forge, the issue's id, and the start of the run that read it, marked `same` when its pull wrote nothing;
- a line for each listing, with its total;
- a line for each project, with the version of its sync entity as the run started and as it left it;
- and a line for each project a run left quiet, with that run's start.

A run reads the journal it finds and writes it back under its own line. It skips a listed issue, with no read of its comments and no pull, when all three hold:
- the journal has it;
- it is linked, and its issue is here;
- the forge last updated it more than 5 minutes before the start of the run that read it.

That is `since`'s rule, applied to what a cut run reached. A skipped issue stays out of the push's listing, so a push that writes to it reads it.

Nothing is journaled for an issue the pull didn't finish:
- one whose write failed;
- one skipped because its issue isn't here;
- a mirror waiting for the walk's end, until it is pulled.
- one the forge changed before git-board did: the push is to write over
  that edit. If git-board's own value goes back first, the next run must
  still see it.

A run that records its `run` for a project drops the journal's lines for that project: the next run lists from that start. A run that leaves a project quiet does the same, and keeps its start. A run drops, at its start, the lines of a project it isn't given, and of a push-only one (its pull never reads the journal): a forge taken out of the sync, or turned off, takes them along. A pull that walks a listing to its end marks it so: the journal still serves the next run, but that pull isn't cut. A reset of the board (`git board reset --hard`, either form) empties the journal, as what it says was pulled went with the refs; it refuses while a sync runs. A run of one issue alone adds nothing to the journal, and reads only its quiet starts, to list from. A check (a dry run) runs on a copy of the board with a copy of the journal, and records no `run` there. When it ends without error, it hands the board's journal two things: the issues its pull marked `same` (the board holds them as listed, so the next run skips them while unchanged) and the projects it left quiet, with its start. It hands nothing when the board's journal changed since it copied it (a run, a reset), or while a run holds the lock. What it pulled into its copy is not on the board, so the run after it reads those issues again, and lists from the last recorded `run`. Only an added line moves the file's time, which says when a cut run stopped.

It reports how many forge issues it created, updated or left unchanged in
git-board, and how many issues it created or wrote to on the forges. Its
`Did` option hears each of them as it is counted, with its project, plus
each forge issue found by its marker or its origin and linked: git-board
counts them per forge, and shows a run's progress.

- **One issue alone.** Given an issue, a run reads its forge issue on each
  project where it is linked, or looks in each listing for its marker or
  its origin where it isn't, and syncs that issue only. It records no
  `run`, as it didn't read every change.
- **Pull alone and push alone.** Each is its step of a run, with the same
  rules. Neither records a `run`. A push alone still reads each forge issue
  it writes to, and never takes a value from it. Before it creates
  anything, it lists each project's issues as a pull would, and links
  those found by their marker (see [Crash recovery](#crash-recovery)), so
  that it never creates an issue twice.

### Read by itself

A clone notes when it last read each forge, in `board/forge-read.json`. The
Issues page says it ("GitHub read 2 h ago"), and a press reads the forge now. So
do `git board state`, the TUI, and `git board ls` on a terminal when a forge was
read more than a day ago.

An open page or TUI also reads the forges by itself: once it shows, then every
15 minutes. This read:

- pulls what changed and what is new, and sends nothing, on a forge or on origin;
- leaves out a forge that was never read: the first sync is a person's;
- is no run on the Sync page. The last run and its report stay, and what came in
  is added to what the last sync brought;
- gives way to a run that a person starts;
- takes 20 seconds at most. The next one goes on from there;
- lists from the last read that took everything, as every run that only
  receives does (the journal's `pulled`). A run that sends still lists from the
  last one that sent;
- says nothing when it fails. The age that stays says it.

`git board sync --alone off` turns it off in a clone (`board.read-alone` in git
config), and so does the box in Settings › Sync. It does not run on a board kept
in a folder of Markdown files, where it would change files of a commit.

### Copies

A copy is a git repository beside origin that holds the board, its counter, the
branches as origin has them, and the tags. `[copies] places` names the team's,
read from the base branch and never from the files checked out; the git config
`board.copy` names a clone's own. `git board copy use` makes one of them origin.

- **Order.** A whole sync pulls from origin, then from each copy that has a
  board, and writes the copies last, after its push to origin. The pull from a
  copy merges as any pull does: the same operations, by the same ids.
- **Origin that does not answer.** When the pull fails and `git ls-remote` finds
  no origin, the sync goes on if a copy gave its board. The push to origin is
  then skipped and is no error. An origin that answers and refuses, as after a
  start-over, stops the sync as before.
- **The counter.** Origin alone hands out numbers. A copy is given the counter,
  forward only. A clone whose counter is behind a copy's takes it.
- **The code.** A copy's refs are never forced and never deleted. The code goes
  to a forge only when it says that no more people read the copy than origin; an
  answer that is missing is no. The board follows
  [Nothing private published](#nothing-private-published) for each copy.
- **One made in one step.** git-board makes the repository in the person's own
  account, private unless they say otherwise and origin is public, with its
  workflows off. An empty one with the name is used, so a step that stopped
  halfway goes on. One that holds something is left alone. The base branch goes
  first, as a forge shows the first branch that it gets.
- **One offered to the team.** The offer is a pull request on origin's forge. Its
  branch, `git-board/copy-<hash of the address>`, is one commit on origin's base
  branch that adds the address to `[copies] places`, made without the files
  checked out. An open one is used again.
- **A fill alone** (`POST /api/sync`, scope `copies`) reads and writes the copies
  and nothing else.
- **A copy that fails** is told in the sync's report and noted for the page. It
  fails no sync.

### Another board's forge

A board that has no sync entity and no reset mark has met no forge. When a
listing then holds an issue whose marker, from sync's accounts, names an id that
is not here, the issue is another board's. The run stops after the listings and
before its first write, on the board and on every forge. `board.apart true` in
the clone's git config says that it is another board on purpose: such issues
then wait, as they do in a later run.

### Clones that sync apart

Two clones can each sync with a forge before they exchange the board. Git
then merges the two logs of the project's sync entity, and orders them by
clock. The merged records can hold the older last seen value of one clone
after the newer one of the other, and still have the other's `run`, which is
the latest. A listing from that `run` leaves out the forge's edit that only
the other clone read, and the older last seen value says that nothing changed.

So a `run` counts only when nothing in the log was written apart from it:
each operation was known to that run, or was written by one that knew that
run. A run says how many operations it knew (`ops`, see
[`run`](data-model.md#run)), and the clocks say the rest. The next listing goes from the
last `run` that counts: the last one before the clones went apart, or a later
one on the merged log. The run reads again what changed since, compares it
with the merged records, and records a `run`, even when it wrote nothing
else. When a sync follows the merge before the clones part again, the merge
costs one longer listing, on one clone, and the syncs after it cost what they
did.

- **Fetch before a sync, and push after it,** as a whole `git board sync`
  does. When two clones sync apart in every cycle, no new `run` ever counts,
  and each listing goes from the same old one: it grows with each cycle, until
  one clone syncs on the merged board and the other takes that in.
- **A pull alone or a push alone** records no `run`. On a board whose clones
  synced apart, each lists from the old point until one whole sync.
- **Every clone needs this version.** An older git-board on the same board
  lists from the latest `run`, whoever wrote it, so it can still miss an edit
  or send a change again.

- **What the forge showed already is not sent again.** The issue's log and
  the sync entity's are ordered apart. The older change of one clone can come
  after the forge's edit that the other clone pulled, though that change was
  sent before the edit was made. Sync knows it by the records: a last seen
  value equal to the one here, recorded after the change here was made. The
  forge changed since, so sync takes the forge's value. Labels and assignees
  are compared so one by one. This holds only until a `run` saw the merged
  log: after that, a value that comes back here is a new change, and is sent.
  The times are the clones' own: until that `run`, a change made again on a
  clone whose clock is slow can be taken for the older one.
- **A comment of one forge is written once on another.** Two clones that pull
  it each have a copy, with an id of its own. The clone that syncs with the
  second forge later finds there a comment from sync's accounts whose marker
  names an id not here. The marker's key `of` ([Markers](#markers)) says of
  which comment it is the copy. When that comment is here too, sync records the
  copy, and posts nothing. When the two texts differ, the later wins, as for any
  field: the other clone's records may never come. Only a later text that sync
  wrote there waits for them, or for the forge it is of. Once the clones
  exchange the board the two copies are one comment, and a record under either
  id is its own. No request is made for this: the comments are read with the
  issue.
- **A text sent late is no later text.** A clone that can't reach the first
  forge, or reads it just before an edit, sends an older text to the second. The
  forge's time of that edit is later than the last person's. So a copy counts as
  made when its key `at` says, while its text is the one sync sent. A
  copy whose marker lost the keys was written by an older git-board, which says
  no time: it counts as old as the comment when this clone first sees it, and
  then as any text there. So with an older git-board on the board, a text that it
  sends late can still win. A comment pulled as new keeps the time
  it was made, and a `seen` for the field `edited:<forge comment id>` says when
  its text was, if later. This is for copies of another forge's comment. A
  title, the text of an issue and a comment written in git-board have no such
  time, and there a text sent late can win. The same goes for an edit made in
  git-board of a person's comment and sent late to its own forge, and for a copy
  whose words the forge itself changed.
- **The key `of` is trusted from sync's accounts.** Someone whose token this
  clone holds can post a comment with a key copied from another's, and sync then
  takes it for that copy. The header is no proof: it can be copied too, and two
  clones can write it otherwise, for a person that one of them renamed.
- **Words never pair two comments.** Two people can write "+1", and one person
  can write it twice: paired by it, an edit of one comment would change the
  other. So a copy with no `of`, which an older git-board posted, or from which
  someone took the marker, is not recognised, and the second clone posts its
  own.
- **A comment that is there twice stays.** After the exchange, sync keeps one
  of the two in step, leaves the other as it is, and says so when it pulls that
  issue. It deletes nothing on a forge.
- **Two clones that write at the same moment** can each post a comment written
  in git-board, or create an issue on a new forge. Neither can know: no forge
  offers to create a thing only if it is not there. Before each such write, a
  run looks whether another clone's records came in since it started, which
  asks the forge nothing, and does not write what they say is there, under this
  clone's id of the comment or under the other's. An issue
  created twice stays twice: the first link holds, and sync says the number of
  the other. An issue *opened* on one forge and pulled by two clones is one
  issue here ([Ids](data-model.md#ids)). Before they exchange the board, each can
  send it to a second forge, which then has it twice, as above. **Every clone
  needs this version:** an older git-board makes a
  [duplicate](data-model.md#sync-state), and can't read an issue that two clones of
  this version pulled.
- **The same change through a second forge.** A clone can meet the other's
  change to a linked issue on the second forge first, and take it for a new one made there.
  When the first forge's users had undone it meanwhile, it is sent to them
  again. The records that would tell come with the exchange.
- **An older git-board** on the same board posts its copy as it did, so a
  comment can still be there twice, as often as before. It does not know the keys
  `of` and `at`, and takes them out, with one edit that changes no words; this
  version does not put them back.
- **A change not sent yet** follows [Conflicts](#conflicts): between clones,
  the order decides. When it puts such a change after the forge's edit that
  the other clone pulled, it is sent. The edit stays in the issue's history.
- **The journal** keeps, for each project, the version of its sync entity as
  its last run left it. When the entity has another version, a fetch brought
  records in, and the journal's lines for that project are dropped.
- **Records that come in during a run,** by a fetch, can be newer than what
  the run read. Its next write there starts with a `run` that has `since`, the
  run's own start: no earlier `run` counts beyond that time. The run records
  no `run` at its end, nor a quiet start.
- **A `run` of an older git-board** has no `ops`. It counts while the log has
  no operations written apart before it. So the first sync of a board whose
  clones synced apart in the past can list every issue, one time, and it
  finds the edits missed then. An older git-board reads the new records as
  its own, and lists as it did.

## Switching from the fork

A repository switches from the git-bug fork (v0.11.1-sync.10) by pulling
its issues from its forges, with git-board's `switch`. The fork mirrored
each issue and comment to every project, so a forge holds originals and
the fork's copies of the others'. The pull makes one issue of each
mirrored group, never a second.

- **The fork's form,** as the wiki's GitLab and the scratch forges show
  it. A text the fork posted starts with its marker alone on the first
  line, `<!-- git-bug:<64 hex digits> -->`, then the text. A text it posted
  for someone else has a word after the id,
  `<!-- git-bug:<id> attributed -->`, then a header in italics and a blank
  line: `*Originally posted by <name> on <YYYY-MM-DD>, [view on
  <forge>](<url>)*`. The URL is the original issue's, or the original
  comment's: the issue's with `#issuecomment-<id>` (GitHub) or
  `#note_<id>` (GitLab). A header without the marker is text.
- **Pulled,** a text loses the fork's marker and header, whoever wrote it.
  Last seen keeps the forge's text, and a text sent back to that project
  gets them again, as [the forge's form](#the-forges-form) keeps sync's
  own header. The fork's copies end without spaces or blank lines, so a
  text sent in its form ends so too, and a text whose last seen is in its
  form compares without its start and without the space at its end: a
  forge edit that leaves a line end there, as a browser does, is pulled
  once, and the next pull writes nothing. No pull writes a value the
  field already has from that forge.
- **A mirror** is a forge issue whose body is in the fork's form. It
  waits until every project's other issues are pulled, whoever posted it,
  so that the originals come first. Then it joins the issue its group
  already has: from sync's accounts only, the one linked on another
  project at its header's URL (a comment's fragment aside), or pulled from
  a copy with the same marker id. With none, it is a new issue.
- **The fork's data.** git-board gives the run the fork's links, the
  `Mirrors` option: groups of forge issues, by project key (in any case)
  and number, that the fork made one issue. A forge issue in a group joins
  the issue another of the group was pulled into. That covers a copy with
  the marker only, and an original.
- **Joining** links the forge issue to the issue, with last seen as the
  forge has the title, body and status: the issue's values, the
  original's, win. Labels and assignees get no last seen, so the two
  sides' sets merge. A joined issue is never created on that project again.
- **A comment joins** one of the issue's comments that isn't from that
  project nor recorded there. The forge's comment is a copy when in the
  fork's form from sync's accounts; the issue's is one when its text was
  in it on the forge it came from. A copy's header names its original
  exactly: the comment pulled from the forge comment its URL's fragment
  names, on the host the URL names. Failing that, it joins the first with
  the same text, which compares without the fork's start, backticks,
  references (`#n`, or a link to one) and runs of spaces, as either side
  may have translated them. A `posted` records the join. Last seen is the
  forge's text when the forge has the copy, else git-board's, so that the
  original's text is pulled.
- **What a join leaves.** A text the fork translated otherwise than sync
  does shows as an edit waiting for that forge, never as a new issue or
  comment.

## Pull, the trial's part

M1's trial built this part of pull, and nothing else of sync. It reads a
forge's issues as they are now, without their events, and writes into
git-board only. It covers the title, the body, the status, the labels and
the comments.

M3's pull follows these steps, with these changes:

- it lists the issues updated since the project's last `run` (see
  [A run](#a-run));
- before making a new issue, it looks for one to link: by the forge issue's
  marker, or by an issue's origin (see [Crash recovery](#crash-recovery));
- it compares git-board's values in [the forge's form](#the-forges-form),
  and with [what git-board took from the forge](#what-git-board-took-from-a-forge);
- a field both sides changed goes to [the later change](#the-four-cases);
- it pulls assignees, and records the comments it finds by marker;
- a text sync's accounts posted loses its header and marker.

### What the forge gives

For each issue: its id, number and URL, its author (a numeric id and a
login), its creation time, its title, body and status, its labels, and its
comments. A comment has an id, an author, a time and a text.

- The status is `open` or `closed`. Any other value is an error: the pull
  stops there, before writing anything for that issue.
- The labels are the issue's, from which the pull takes its `labels` value:
  without [assignee labels](#assignees), unique and sorted.
- From M3, it also gives the issue's assignees, as accounts, its last
  update, and when its title, body and status last changed, and a comment's
  last edit. Those times serve only [the later change](#the-four-cases).

### Steps

1. Load the forge project's sync entity, whose id is the SHA-1 of the
   forge's key. If there is none, its state is empty.
2. Take the forge's issues in the order the forge gives them. For each one:
    - not linked, as no effective link has its id as `forge_id`, by the
      [state rules](data-model.md#sync-state): [a new issue](#a-new-issue).
      An ignored link doesn't count. The first link for a `forge_id` always
      stays effective, so a pulled issue stays linked;
    - linked to an issue present locally: [a linked issue](#a-linked-issue);
    - linked to an issue not present locally: skip it.
3. Return the counts: `Created`, the new issues; `Updated`, the linked
   issues for which the pull wrote anything; `Unchanged`, every other one,
   skipped ones included.

For each forge issue, the pull writes the persons it needs first (see
[Authors](#authors)), then the issue's operations, in one pack, then the
sync entity's, in one pack. It writes no empty pack. So with nothing to
write, it creates no sync entity.

### A new issue

The issue is created with these operations, in this order:

1. `create`, with the forge's title and body;
2. `set-status` `closed`, if the forge issue is closed;
3. `change-labels`, adding the `labels` value, if it isn't empty;
4. a `comment` for each forge comment, in the forge's order, with its text.

Then the sync entity gets, creating it with its id if it doesn't exist:

1. a `link`: the new issue's id, and the forge issue's id, number and URL;
2. a `seen` of the forge's value for `title`, `body`, `status` and
   `labels`, in that order;
3. a `seen` of `comment:<forge comment id>` for each comment, in the
   forge's order, with its text.

### A linked issue

The pull loads the issue, and compares each field's forge value (F) and
git-board's (G) with last seen (S):

| | Writes |
|---|---|
| F = S | nothing |
| F ≠ S, G = S | the issue takes F; then last seen takes F |
| F ≠ S, G = F | last seen takes F |
| F ≠ S, G ≠ S, G ≠ F | nothing |

Fields are compared in this order, and their operations written in it:

- **title:** `set-title`;
- **body:** `edit-text`, whose target is the `create` operation,
  `<issue id>:0`;
- **status:** `set-status`;
- **labels:** G is git-board's `labels` value, its labels without its
  assignee labels. Each label is compared on its own, so one
  `change-labels` holds them all. It adds the labels in F and not in S
  that G hasn't, and removes the labels in S and not in F that G has. It is
  written if either list isn't empty. Last seen then takes F, whenever
  F ≠ S;
- **each forge comment,** in the forge's order. Its copy in git-board is the
  issue's first comment whose `origin` is this forge's key and
  `comment:<forge comment id>`.
    - No copy: the comment is new. The pull appends a `comment` with its
      text, and a `seen` of it.
    - A copy: its text is compared like the fields above, and written with
      an `edit-text` whose target is the copy's id.

A field the issue changed and the forge didn't (G ≠ S, F = S) is left for
the push. A field both changed to different values goes to the later
change: the pull takes F when the forge's change is the later, and leaves
it for the push otherwise, last seen included. Labels are the exception:
they merge per label, and so can't conflict.

The title, last seen as `Search ignores closed issues`:

| git-board's (G) | the forge's (F) | Writes |
|---|---|---|
| `Search ignores closed issues` | `Search ignores closed issues` | nothing |
| `Search ignores closed issues` | `Search skips closed issues` | `set-title`, then a `seen` |
| `Search hides closed issues` | `Search ignores closed issues` | nothing |
| `Search hides closed issues` | `Search skips closed issues` | the later change: `set-title` and a `seen` when it is the forge's, else nothing |
| `Search skips closed issues` | `Search skips closed issues` | a `seen` |

Labels last seen as `bug`, with `ui` added in git-board and `docs` on the
forge: the pull adds `docs`, and last seen becomes `bug` and `docs`. `ui`
waits for the push.

### The operations' fields

| Operation | `author` | `time` | `origin` `event` |
|---|---|---|---|
| `create` | the issue's author | the issue's creation | `issue:<forge issue id>` |
| the issue's other operations | the issue's author | the pull's | `issue:<forge issue id>` |
| `comment` | the comment's author | the comment's | `comment:<forge comment id>` |
| `edit-text` of a comment | the comment's author | the pull's | `comment:<forge comment id>` |
| `link` and `seen` | the issue's author | the pull's | none |

- An author is a person's id: the person holding the forge account, as
  [Authors](#authors) says.
- An `origin`'s `forge` is the forge's key.
- The pull reads no events, so it can't tell who changed a field on the
  forge. So its operations carry the pull's time, and the issue's author.
- **Why `link` and `seen` take the issue's author.** They record what the
  pull found, so only their time matters, and it is the pull's. They still
  need an author. The pull doesn't read `board.me`, which CI doesn't have,
  so they take the pulled issue's person.

### Authors

The forge gives an issue's or a comment's author as a numeric id and a
login. With the forge's server, like `github.com`, they name an account:
its `id` is the numeric id, as a string (see [People](data-model.md#people)).
The pull loads every person once. A person that fails to load stops the
pull with an error, before it writes anything for the issue at hand:
ownership can't be decided without every person. Issues already pulled
stay pulled, as with any failed write. Then, for each author, and for
each of the issue's assignees when the forge's assignees are pulled (so
the `assignee:<login>` label pulled for one names a person):

- **A person holds the account:** the author is that person, or, when two
  hold it, its [owner](data-model.md#account-owner).
- **Its login changed on the forge:** the pull appends an `add-account`
  with the new login to that person, authored by the person itself. The
  person stays the same.
- **No person holds it:** the pull creates one, in one write. Its first
  pack holds a `create`, with the login as the name and an empty email,
  then an `add-account` of the account. Both have an empty author, as the
  person's id comes from that pack. Later authors in the same pull find it.

### What follows

- **Pulling twice in a row writes nothing.** After a pull, every field has
  F = S, or both changed and the pull writes nothing.
- **A change made in git-board is kept.** Where G ≠ S, the pull writes
  nothing to the issue, unless the forge changed it later.
- **A login renamed on the forge** keeps its person, whose login changes.
- **A pull that stops between an issue's write and its sync entity's**
  leaves a linked issue's field at G = F ≠ S. The next pull then records
  the `seen`. For a new issue, it leaves the issue without its link, and
  the next pull finds it by its `create` operation's `origin`, and links it
  (see [Crash recovery](#crash-recovery)).

# ADR 0025: A security finding stays in the clone until a person publishes it

- Status: accepted
- Date: 2026-12-25

## Context

A security finding was a comment of its issue. A push took it to the git
remote, and a sync to the forges. On a public repository, everyone could
read how to use a problem before it was fixed. Agents record findings, and
their syncs run with `--yes`, so a question before the send stops nobody.

The board itself is no place to hold one back. Every operation of an issue
travels with the issue: git pushes the whole ref, and nothing that was
pushed can be taken back.

## Decision

### 1. A finding has a second place, chosen when it is recorded

When every place the board can go to answers "private", a finding is a
comment of the board, as before. In every other case it stays in this
clone: a place is public or internal, does not answer, has no login, is no
forge, has a port that the settings do not name, or there is no place at
all. An answer goes where its finding is. A
look stays in the clone while the issue has a finding there.

### 2. The second place is a file in the clone

`.git/board/security/<issue>.json`, one file for each issue, which only
its owner can read. It is no git object, so no push, no mirror, no bundle
and no export takes it. Every worktree of the clone reads the same file.

The code reads and writes it through a small interface (`findingStore`,
`app/localfindings.go`). Another kind of private place, and an import from
a scanner, can come behind it. They are not built.

### 3. Every reader merges the two places

The cycle, the Work page, `show`, `state` and the merge gate read the
board and the clone as one list. Each says which findings are only here. A
file that does not read is an error, never "no findings". A request from
another machine is told nothing of them, and cannot record one.

### 4. A person publishes, and only a person

`git board cycle <issue> publish-findings` in a terminal, or **Publish…**
on the page, shows the whole text and asks. A named agent and a script are
refused. The findings become comments with their author and date, marked
`security:published`, and leave with the next push or sync.

### 5. Findings without the mark do not go to a forge that others read

A board can hold findings from before this decision, or from an older
git-board. A sync holds them, with `--yes` too, and says so. A git push is
not blocked: it warns. When a repository turned public, what was pushed
before is public already, and to refuse the push would stop all the work.

### 6. A scanner's findings follow the same rules (#251)

`import-findings` reads a scanner's file. Each finding is kept as a typed
one is, and publishing it is a person's act too. The file's words are in no
error, log or event. In a comment they are in a block of code, so that a
file can show no picture and call nobody there.

A high finding that an agent marked fixed, and that a later scan still
reports, holds the merge until a person confirms. That is recorded beside
the finding, in the same place, and is published with it. The gate believes
the scan more than the agent, and a person more than both.

A hash of a line of code tells the line to someone who can guess it, as a
password. So what is kept in the clone, the finding's id too, is made with a
key of this clone, and a publish leaves the hashes out. The price: after a
publish, another clone sees the same result as a new finding.

## Consequences

- **It guards against accidents. It is no protection against someone who
  can use this account.** The file is not encrypted. Who can use the
  account can read it, or delete it, and a delete leaves no trace. An
  agent that hides what it is can publish.
- **A finding goes with its clone.** Delete the clone, or lose the cloud
  machine, and the finding is lost. git-board keeps no copy.
- **The team does not see it.** The merge waits here, and nowhere else: a
  teammate can merge, and so can anyone on the forge's own site.
- **"Private" is asked when the finding is recorded, and not later.** A
  repository that turns public shows the findings its board has.
- **An older git-board elsewhere still records findings in the board, and
  sends them.**
- **Section 5 covers a sync to a forge, and nothing else.** An export, and
  a plain git push of a board kept as Markdown files, carry the findings
  that the board has already.
- **What a person types elsewhere is not covered:** a comment, a commit, a
  pull request.
- A proxy or a tunnel on this machine that adds no forwarding header looks
  like this machine to the server ([ADR 0010](0010-tokens-from-env-or-git-credential-helper.md)).

## Alternatives

- **A question before the send.** Built, and kept for every send. It does
  not stop an agent with `--yes`, and it does not cover `git push`.
- **A private ref in git.** `git push --mirror`, a bundle or a copy of the
  repository takes it.
- **Refuse to record a finding on a public repository.** Then the person
  or the agent writes it in a comment, where everyone reads it.

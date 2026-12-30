---
type: Architecture Decision Record
title: "ADR 0001: Proof, the development cycle and security findings"
description: Check results are signed lines in git notes. The development cycle that reads them is opt-in. Security findings stay in the clone until a person publishes them.
tags: [decision, proof, cycle, security]
---

# ADR 0001: Proof, the development cycle and security findings

Format: [Proof notes](../spec/proof.md). Use: [Configuration ›
Cycle](../guide/configuration.md#cycle) and [Tests and
checks](../guide/configuration.md#tests-and-checks).

## Why

The proof that a change works usually lives at the forge. CI runs the checks
again on a shared runner, after a push. That proof is slow, online only, and
lost when the project moves. Several agents work in parallel on one machine,
and most of what CI runs already ran there. git-board keeps the proof in git,
beside the commit.

## Decision

### 1. A result is one signed line in a git note

The line names the check, `PASSED` or `FAILED`, the content key, the runner's
platform and tools, the commit, the time, the log's hash and the signature.

### 2. Notes live in one ref per writer

- A clone writes only `refs/notes/ci/<writer>`. Its worktrees share it. `git
  config git-board.writer` names the writer.
- The ref only fast-forwards, so there is no merge step.
- A reader takes the union of its own refs and those under
  `refs/notes/remotes/<remote>/ci/*`.

### 3. The note's address is the content key

The key is a git hash over the check's name, its command, its variables, and
every tracked file that its `files` globs match. A rebase that leaves those
files alone keeps the proof. Two agents with the same content share one
result. `files` lists all that the check reads, embedded files too.

### 4. A proof run happens in a clean checkout

git-board runs the check in a fresh detached worktree of the commit. It runs
only the command from the base branch's file, as an argv, never through a
shell and never with text from the page. The environment holds the variables
that the check declares and the tool caches, and nothing else.

### 5. Each line is signed with SSH, and the base branch gives the rules

`ssh-keygen -Y sign -n git-board-ci` signs. The signers file and the checks
are read from the base branch, never from the branch under review. If not, a
branch could add its own key, or narrow a check's `files`.

### 6. When a commit is proven

1. The key is computed from the commit, with the base branch's file.
2. A line whose signature fails is ignored.
3. In each writer's ref, the last verified line is that writer's verdict.
4. A check is proven when at least one verdict is PASSED and none is FAILED.

Every `[cycle.checks.*]` is required, and every `[cycle.tests.*]` with `where
= "worktree"`, except for an issue whose kind has the rule `none`. A suite
with `where = "ci"` is the forge's to prove. A commit is proven when every
required check is proven and every changed path is in some required check's
`files`.

### 7. What a signature proves

A valid signature means that this account claims to have run the check. Agents
run under the developer's account, so an agent can sign a pass without a run.
By convention, only git-board's runner writes lines. A runner with a user and
a key of its own is not built.

### 8. git-board writes the notes, and anyone can check them

- `domain/releases/proof` holds the record, the key, the signature, the run
  and the gate.
- Every write is a compare-and-swap through a private ref and `git
  update-ref`.
- `notes.rewriteRef` is never set: a rebase must not copy a proof onto content
  that it did not prove.
- A check needs only git and `ssh-keygen`. `git board verify [commit]` runs
  the gate in any clone.

### 9. How the cycle reads the proof

- A bug fix reads two proofs: the suite FAILED at the commit that adds the
  test, and PASSED at the fix.
- A feature's touched suites are proven at the branch's last commit.
- The proven `[cycle.checks.*]` gate *Mark ready for review*.
- The merge uses the full rule of section 6 at the merged head.

### 10. The cycle is opt-in

`[experimental] features = ["cycle"]` in `.git-board.toml` turns it on for the
team. `git config board.experimental cycle` does it for one clone, and
replaces the file's list there. It is off by default.

- Off, its commands are hidden and refuse with a sentence that names the
  switch. Its routes answer 404 `experimental`. The page hides its parts.
- Off, a broken `[cycle]` table is a warning. On, it is refused.
- Turning it off loses nothing: its data are comments.
- A feature leaves `[experimental]` when it has a guide page and no open
  high-severity issue, the core works the same with it on or off, and a team
  used it for a release.

### 11. The rules of the cycle

- **The step is computed, never stored.** The status is the floor. Evidence
  moves the step inside the status's stage, never below it. Evidence that
  disagrees with the status is a note, not another step.
- **To read an issue changes nothing.** A merge seen at the forge moves no
  status by itself: a person presses *Start verification*.
- **The steps are a selection in a fixed order:** intent, risk, plan, tests,
  code, review, then sign-offs. A review needs a branch, and a sign-off needs
  a merge, so another order is refused when the file is read.
- **A comment stores the step's id** (`cycle:step`), not its number, which
  changes with the list.
- **A verdict is on a version of the description.** A new version asks for a
  new verdict, and does not move the status back.
- **git-board reads plans and never writes them.** A plan is code.
- **An agent is named as an agent.** It may review, approve a plan that it did
  not write, and check criteria. The final sign-off is a person's unless the
  project says otherwise.
- **A change of an issue is on branches linked by name.** The forge's pull
  request is the gate for the merge, no more. With several open branches, each
  has its own tests, code and review, and the issue is at the step of the least
  advanced one.

### 12. A security finding stays in the clone until a person publishes it

On a public repository, a finding in a comment tells everyone how to use a
problem before it is fixed.

- **Where it is written.** When every place that the board can go to answers
  "private", a finding is a comment of the board. In every other case it stays
  in this clone: a place is public or internal, does not answer, has no login,
  is no forge, has a port that the settings do not name, or there is no place.
- **The second place** is `.git/board/security/<issue>.json`, that only its
  owner can read. It is no git object, so no push, mirror, bundle or export
  takes it.
- **Every reader merges the two places.** A file that does not read is an
  error, never "no findings". A request from another machine is told nothing
  of them, and cannot record one.
- **Only a person publishes,** in a terminal or on the page, after they see
  the whole text. A named agent and a script are refused.
- **A finding in the board without the mark `security:published`** is not
  synced to a forge that others read, with `--yes` too. A git push is not
  blocked. It warns.
- **A scanner's findings follow the same rules.** The file's words are in no
  error, log or event, and are in a block of code in a comment. An import
  closes nothing, and is no look. A high finding that an agent marked fixed
  and that a later scan still reports holds the merge until a person confirms.
- **What tells a finding again** is made with a key of the clone, and a
  publish leaves it out: a hash of a line can tell a password to someone who
  guesses.

### 13. A project can name a private place that its machines share

A finding that is in one clone is lost with it, and another machine merges
without knowing of it.

- **The clone's own file stays, and every read uses it.** The place is a
  second copy, where entries are only added: a private git repository, or a
  PostgreSQL database. Two copies merge by the entries' ids.
- **The base branch names it,** as `origin` has it, with no login in the file.
  A branch can't send the findings elsewhere.
- **Nothing goes to a place that is not known to be private.** Its forge is
  asked before each send. For a place that git-board can't ask, a person says
  so in the same file.
- **Clocks don't decide.** An answer names the last ones that its writer saw,
  and comes after them. Of two that did not see each other, "open" wins.
- **The merge waits when the place does not answer.** A status and a sign-off
  go on: they are local, and work offline.
- **The machines share the key of the imports there,** so that one scan gives
  the same findings on each.
- **Only on a person's own computer.** A server with logins does not use it: a
  project's file must not make a server call an address.

How it was chosen: [the plan](../plans/252-a-private-place-for-findings.md).

## What it costs

- A reviewer configures one refspec and runs `git board verify`. No forge
  shows or protects `refs/notes/*`. A signature stops a forged line, not a
  deleted ref. A missing proof reads "not proven".
- With the cycle on, a push of the board sends this clone's notes, and a fetch
  takes the others'. A plain `git push` does not.
- **Section 12 guards against accidents, not against someone who can use the
  account.** The file is not encrypted, and a delete leaves no trace.
- Without a private place, a finding is lost with its clone. The team does not
  see it, and a teammate's merge does not wait for it.
- "Private" is asked when something is sent, and not later.
- Section 12 covers a sync to a forge only. An export, and a git push of a
  Markdown board, carry the findings that the board has already.
- An older git-board still records findings in the board, and sends them.
- After a publish, another clone sees the same scan result as a new finding.
- A tunnel that adds no forwarding header looks like this machine.

## Rejected

- **A stored step:** it lies as soon as the evidence moves.
- **A private git ref for findings:** `git push --mirror` takes it.
- **A question before the send alone:** an agent runs with `--yes`, and it
  does not cover `git push`.
- **Refusing a finding on a public repository:** it is then typed in a
  comment.

## Still open

[A private place to share
findings](../plans/252-a-private-place-for-findings.md) between machines is
accepted and not built.

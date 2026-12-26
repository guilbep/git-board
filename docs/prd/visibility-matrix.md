# The visibility matrix: real test repositories

Status: PRD 2026-11-03, issue p1.

## Why

git-board's privacy rules (`docs/spec/sync.md`, "Nothing private
published") are strict and subtle: nothing from a private project reaches a
public one unless `publish-private`; an internal project (GitLab) is public
as a destination and private as a source; a project whose visibility can't
be read is left out. They are tested against a fake forge
(`forge/fake`), never against GitHub and GitLab themselves, and the UX
(what the page says, what it refuses) was never walked through on each case.

## Decisions

| Question | Decision |
|---|---|
| What | a **one-shot run, replayable** after a regression (user): a script that creates the test repositories, runs every scenario, records what happened, and deletes them |
| The cells | GitHub private · public; GitLab (gitlab.epfl.ch) private · internal · public. Pairs: each source → each destination, plus each one alone (git remote + one forge) |
| Each scenario | a fresh clone (the clone-shows-board issue), create, edit, comment, close; sync; then check the other side and the page's words (refused, skipped, "publish-private" offered) |
| How | `scripts/visibility-matrix` (bash or Go, `-run` per cell), tokens from the environment, never from the repository; output a Markdown report, one row per cell |
| UX | each cell also has a written checklist the script prints (what to look at in the page), for a human pass on the first run |
| Accounts | a dedicated bot account on each forge, its own repositories prefixed `gb-matrix-`; never a personal or EPFL-ENAC repository |

## Acceptance

1. One command runs every cell and writes the report; one cell runs alone.
2. The report shows, per pair, what crossed and what didn't, against the
   spec's rule for it; any difference is a failure.
3. Re-running after a teardown gives the same report.
4. No token is ever written to a repository, a log or the report.

## Open

The bot accounts and their tokens (who creates them, where they're kept).

## What is built

The fake mode (GB-45), in `app/matrix_table_test.go` and
`app/matrix_test.go`. It runs in `go test ./app`, so in `make ci`, with no
account and no network.

- The table: five kinds of project (GitHub private and public, GitLab
  private, internal and public). Every source and destination pair, with
  `publish-private` off and on, then each kind alone. That is 55 cells.
  The expected result is written by hand from the spec.
- Each cell opens, edits, comments on and closes an issue on the source
  and in git-board, then runs one forge sync. It checks what reached each
  side, scans a destination that the rule closes for the source's title,
  body, comment and author, and checks that the run says what it kept off.
- A cell alone also pushes the board to its git remote, a local path, and
  checks that a fresh clone's first open pulls both issues.
- One cell runs alone: `go test ./app -run 'TestMatrix/gl-internal-to-gh-public$'`.
  The report prints with `-v`. Two runs give the
  same report: the test asserts each word of a cell's row.

## What waits

- The one command of "How": there is no `scripts/` today. The fake mode
  runs with `go test`, the real run waits.
- The real run on GitHub and GitLab: the bot accounts and their tokens,
  the projects the run makes and deletes, the Markdown report and the
  checklist for a person in the browser. The branch
  `test/77-visibility-matrix` holds a first draft of it.
- The token scrub of the report (acceptance 4), which only the real run
  needs.
- Cells for releases and for a git remote on a forge.
  `TestPushGuard` in `app/remote_guard_test.go` covers a remote on a forge.


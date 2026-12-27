# git-board

Setup, workflow and conventions are in CONTRIBUTING.md. Run `make ci` (what CI
runs) once, when the work is done and verified, before saying it's ready: not
before every commit. Each commit runs lefthook's pre-commit (gofmt, go vet, the
web typecheck); a failing hook is a fix to make, not one to skip.

## Tests

- While developing, and for each commit on the way, run the package's own
  tests: `go test ./surface/http/ -run TestName`. The full `make ci` takes
  minutes: run it once, at the end.
- A new test calls `t.Parallel()` first, unless it chdirs, sets an
  environment variable, or swaps a package-level variable: then it stays
  serial.

## How a change reaches main

Branches, worktrees, pull requests, the board and the directories outside this
repo are in AGENTS.md:

@AGENTS.md

# Contributing

## Setup

- Go 1.27.5+ (`GOTOOLCHAIN=auto` will fetch a newer one automatically if
  `go.mod` needs it).
- Node 22.12+ for the web app (`web/`), which the binary embeds.
- PostgreSQL, optional: the PostgreSQL datastore's tests and its golden
  board run on the server `GIT_BOARD_TEST_POSTGRES` names (a DSN whose
  user may create databases), and are skipped without it.

## Layout

One Go module, `github.com/guilbep/git-board`, in layers ([the
design](docs/rewrite/design.md#packages), [ADR
0006](docs/adr/0006-one-binary-in-layers.md)), from the bottom:

| Path | What |
|---|---|
| `store/` | the datastores: `git`, `pg`, `md`, `forgecopy`, `mem`, and `storetest`, the suite every one passes |
| `kernel/` | entities, operations and packs (`kernel/pack`), the search tokenizer (`kernel/search`) |
| `view/` | the index the lists read (SQLite, or the PostgreSQL datastore's tables) |
| `conf/` | `.git-board.toml`, table by table, and its schema versions |
| `domain/` | the kinds and their rules: `issues` (with `issuesync`, `mdfiles`), `people`, `releases` (with `proof`, `releasesync`), `cycle` |
| `forge/`, `sync/` | the GitHub, GitLab and Forgejo adapters, a fake and their conformance suite; the sync engine |
| `tools/` | the release runner (`ship`), the GitHub Project bridge (`ghproject`), `insights`, `uploads`, `boardgen`, `perfcheck` |
| `app/` | opens a board and wires the domains: the one API every surface calls |
| `home/` | many repositories read for one page, none of them written |
| `surface/` | `cli`, `http` (the server and its API) and `tui`, on `app` |
| `cmd/git-board` | the binary; `cmd/boardgen` makes the boards `make perf` times |
| `web/` | the web app (Vue on Vite), embedded in the binary |
| `golden/`, `testdata/golden/` | the golden boards and the outputs git-board is held to (`make compat`, [compat.md](docs/rewrite/compat.md)) |
| `contrib/board-agents` | `git-board-agents`, a module of its own: agents and wtx, through git-board's CLI and HTTP API |

`layers_test.go`, at the root, holds the layers: each package imports only
what its row of the table names, a new package takes its row first, and
nothing imports `contrib/`.

## Workflow

```bash
make         # make help: every target, in a line each
make build   # go build ./...
make test    # go test ./...
make test-pg # the PostgreSQL datastore's tests, the view's and the golden board's on it (GIT_BOARD_TEST_POSTGRES)
make vet     # go vet ./...
make lint    # go vet, then staticcheck: an error that nothing reads, code that nothing uses
make fmt     # gofmt -l . (lists files needing formatting; run gofmt -w to fix)
make web-check # the web app's typecheck and tests
make web-e2e # the short set of browser tests (web/e2e, Playwright), about 20 s, on this checkout's binary and throwaway boards; first run: cd web && npx playwright install chromium
make web-e2e-full # every browser test, about 1 min: CI runs it on each push to main
make compat  # git-board over the golden boards, against the recorded outputs (docs/rewrite/compat.md)
make golden  # record those outputs again from git-board: a change of the contract, its diff reviewed
make dogfood DIR=<repo> # a real board read by v1 (V1_REF) and by git-board, every issue compared
make perf    # the timed budgets on 5,000 and 20,000 issues (testdata/perf/budgets.txt)
make agents  # build and test contrib/board-agents, its own module
make ci      # the short run, about 30 s: the web app's checks, and beside them its build, then build, lint, the short Go tests, gofmt. CI runs it on a pull request
make ci-full # every check, about 2 min: the slow Go tests and compat too. CI runs it on each push to main
make race    # the Go tests with the race detector: CI runs it at night, not in make ci
make holes   # known security holes in the Go modules and the web app's packages: CI runs it daily
make install # the web app built, then go install the git-board binary
make install-latest # the latest release's binary instead, web app inside
make dist    # a release's archives, in dist/
make image   # the container image: 40 s the first time, then 1 to 7 s, as it keeps its caches. A file that it needs may be left out in .dockerignore
make docs    # the docs site (guide, spec, decisions), in site/: a broken link fails it
make docs-serve # the docs site on localhost, rebuilt on save
```

Run `make ci` and `make web-e2e` once a change is done, before it's pushed:
a pull request runs the same two on GitHub. They leave out the slow tests.
A push to main runs `make ci-full` and `make web-e2e-full`, and a release
waits for a green run of both. Main also keeps what it compiled, and a pull
request on GitHub starts from it: it compiles what it changes. The tests all run. If main is red, fix it before any other work.
`make ci` installs the web app's dependencies
(`npm ci`) only when `web/package-lock.json` is newer than `web/node_modules`.
While working, the package's own tests are enough
(`go test ./surface/http/ -run TestName`).

A Go test that takes over half a second starts with
`if testing.Short() { t.Skip("slow: make ci-full runs it") }`. A browser
spec file that takes over 5 seconds is in the list `slow` of
`web/playwright.config.ts`. If `go test -short ./...` takes over
`GO_SHORT_BUDGET` seconds (the Makefile), `make ci` says so and does not
fail: a busy machine is no bug. `make ci-full` has `GO_TEST_BUDGET`. When a
change makes the tests slower, find the cause first: run
`go test -json ./...` and read the time of each package. Run `make race`
after a change to concurrent code: the nightly job runs it too.

A test must give the same answer on a slow machine:
- It waits on a condition, not on a fixed `time.Sleep`.
- It counts the work (requests, allocations, calls), not the seconds.
- Before you add one, look for a test that would already fail for the same
  bug: add a case there.

`make` uses the Go version of `go.mod`, as CI does. The first run downloads
it. Without a network, `GOTOOLCHAIN=local make ci` uses the one you have.

A page's regression gets an e2e test in `web/e2e/` (we favor them over unit
tests for what the browser shows). `web/e2e/serve.mjs` builds the web app and
the binary, and serves throwaway boards on `E2E_PORT` (18421) and the ports after it:
a git board with a GitHub origin and a fake GitHub, and a Markdown board
beside it. Nothing leaves the machine; `E2E_TOML=<path>` serves another
board's file instead, for a one-off smoke run of `e2e/tabs.spec.ts`. `make web-e2e` is not part of `make ci`, which stays fast:
CI runs it in its own job (`e2e` in `.github/workflows/ci.yml`), Playwright's
Chromium in a cache.

The `web/` frontend (Vue on Vite) has its own toolchain: `make web-dev` /
`make web-build`, or `cd web && npm run dev`/`build`/`typecheck` directly
([web/README.md](web/README.md)).

## Documents

`docs/` is a bundle in the [Open Knowledge
Format](https://github.com/open-knowledge-format/open-knowledge-format) 0.3:
Markdown files that start with YAML front matter (`type`, `title`,
`description`, `tags`), and `index.md` files that list them. `make docs` builds
the site, whose navigation is in `zensical.toml`.

- **`docs/guide`** is for users. The web page shows the `##` sections of
  `configuration.md` and `forges.md` in Settings, found by the first word of the
  heading: keep that word.
- **`docs/spec`** is the format of the data and the rules of the sync. Tests read
  some of these pages.
- **`docs/adr`** is the decisions, a record for each topic. Change the record that
  has the topic ([how](docs/adr/index.md#writing-a-record)).
- **`docs/rewrite`** is the architecture, the HTTP API and the golden boards.
- **`docs/plans`** holds the plan of an issue that is not built yet. When it is
  built, move what still holds to the guide, the spec or a record, and delete the
  plan.

## A new version of the file's format

A change to the format of `.git-board.toml` is a new version:

1. **Code.** Append a `Migration` to `Migrations` in
   `conf/schema.go`, `From` the current version, `To` the next, a
   one-line `Desc`, and raise `Current`. Build `Up` and `Down` from the
   edits in `conf/migrate.go`: `RenameKey`, `MoveKey`,
   `RenameTable`, `MapValue`, `CommentKey` and `UncommentKey`, `DropKey`,
   joined with `Chain`. Each takes a value over several lines (an array,
   a `"""` string) whole: `CommentKey` comments every line of it and
   `UncommentKey` gives them all back; `MapValue` refuses one. Each checks
   the file it gives back, so a key in a form it doesn't edit (an inline
   table, a dotted key) is an error the user reads, never a key left
   behind.
2. **The domain.** The table's domain reads the new form alone: an older
   file reaches it migrated. Don't keep a reader for the old form.
3. **Both directions.** `Down` undoes `Up`. When it can't, keep what it
   would lose in a comment (`CommentKey`), or say what is lost in
   `Lossy`. Keep the lines where they are when you can: a read migrates
   in memory, and an error message names a line.
4. **A changed meaning renames the key.** An older git-board then warns
   of a key it doesn't know, instead of reading a value wrongly.
5. **Tests.** Add a file to `conf/testdata/schema/<name>.v1.toml`
   that has the old form, run
   `GIT_BOARD_GOLDEN_UPDATE=1 go test ./conf -run TestMigrateBothWays`,
   and review the `<name>.v<N>.toml` it writes: `TestMigrateBothWays`
   then checks every fixture up to each version and back, byte for byte
   when no step is lossy. Test the forms the edit refuses beside it.
6. **The guide.** A line in the table of versions of [The file's schema
   version](docs/guide/config-schema.md), and the form in
   [Configuration](docs/guide/configuration.md).
7. **Compatibility.** `make compat`.

`app` gives the versions: `Config.SchemaVersion` is the file's (0
without a file), `app.CurrentSchema` git-board's, `app.ConfigSchema` both
and the pending steps, `app.MigrateConfig` an upgrade or a downgrade,
and `conf.ForWrite` the text a write starts from (upgraded, or refused
when newer). `app.SetConfig` returns the write's `ConfigWrite`, whose
`Notice` is the line to show.

## Commit hooks

Install the hooks once per clone (worktrees share them):

```bash
go tool lefthook install
```

lefthook is pinned by the `tool` line in `go.mod`. Its pre-commit
(`lefthook.yml`) runs gofmt on the staged `.go` files, `go vet ./...`, and the
web typecheck when `.ts` or `.vue` files under `web/` are staged. There is no
pre-push hook: wtx's push guard is `.git/hooks/pre-push`.

## Live tests

The Forgejo connector has live tests, for a Forgejo or a Gitea that you start on
your computer and throw away: `forge/forgejo/live_test.go`,
`forge/forgejo/prepare_test.go` and `forge/login/live_test.go`. Each says what it
needs, and what it leaves there.

**The visibility matrix** proves that nothing private reaches a public project.
Its 55 cells run on a fake forge in every `go test ./app`. `make matrix-real` runs
them on github.com and a GitLab, one after the other. Each cell makes its projects
(`gb-matrix-*`), and deletes them. `CELL=gh-private-to-gl-public` runs one.

- Use an account kept for it on each forge, never a person's own.
- `GB_MATRIX_GITHUB_TOKEN`: a classic token, scopes `repo` and `delete_repo`.
- `GB_MATRIX_GITLAB_TOKEN`: a personal access token, scope `api`.
- `GB_MATRIX_GITLAB_URL`: another GitLab than gitlab.com.
- `GB_MATRIX_KEEP=1` keeps the projects, to look at them.
- The tokens come from the environment alone, and no error or report shows them.
  Without them the run stops before it makes anything.

For the rest, on GitHub and GitLab:

Only on the scratch forges: guilbep/git-board-test, guilbep/git-bug-sync-test,
gitlab.epfl.ch project 42400, GitHub Project #1. Run the server on a scratch
clone (`git board serve --addr localhost:<port>`), never on a real board.

guilbep/git-board-test is set up for the PR gate and review (M3, M4):

- **Public**: rulesets need a public repository or a paid plan.
- **`.github/workflows/tests.yml`** on `main`, a job named `Tests`.
- **`.github/CODEOWNERS`**: `* @guilbep-gbtest`.
- **guilbep-gbtest**, a second account, collaborator with write access
  (GitHub counts a code owner only if they can write).
- **A ruleset on `main`**, enforcement *Active* (not Evaluate), target the
  default branch: require a pull request, with *Require review from Code
  Owners*; require status checks to pass, with `Tests`. Check it took with
  `curl https://api.github.com/repos/guilbep/git-board-test/rules/branches/main`:
  `[]` means nothing is enforced.
- **Each account's token in git's credential helper**, never in a file or
  on the command line: Settings › Sync › Add a forge stores it with
  `git credential approve`, or `GH_TOKEN`/`GITLAB_TOKEN` for their own host
  only (ADR 0010). git-board picks the token whose login is the account of
  the person you write as on that forge, so choosing another person
  (`git board me <id>`) switches accounts.
- Tokens are classic, `repo` scope only: a GraphQL field that needs
  `read:org` fails the whole query.

Write a full sync from a scratch clone with care: git-board-test holds
issues and labels from earlier tests, and a dry run shows what it would
send. The per-issue sync touches only that issue.

## Conventions

- Real fixtures over mocks: tests run on real on-disk git repositories
  (`hermetic`, `store/storetest`, `tools/boardgen`), real datastores, a forge
  kept in memory that passes the adapters' conformance suite
  (`forge/fake`, `forge/forgetest`), and fakes served by `httptest`
  (`tools/ghproject/projectfake`), not hand-rolled mocks ([ADR
  0006](docs/adr/0006-one-binary-in-layers.md)).
- Every bug fix ships with a regression test that fails without the fix.
  A crash fix lands on its own, the day it is found, not with the branch
  it was found on.
- A new feature comes on every surface: the page, a command, and so the
  terminal UI, whose `:` runs any command. [What each surface
  does](docs/spec/surfaces.md) lists where each one is, and `TestSurfaces`
  fails on a route or a command it does not name.
- A new act a person does on a page (open, save, move, sort) adds its
  entry to `web/e2e/interactions.ts` (whether it shows before the server
  answers, how many requests it may make) and its budget line,
  `5k/web/Interaction<Name>`, to `testdata/perf/budgets.txt` ([ADR
  0023](docs/adr/0023-web-page.md)).
- A new cache of the server's keeps its value while a stamp holds, with
  `app/kept.go`'s `kept`, or says in its comment why not (kept by time,
  kept by entry).
- A slow request is asked of its trace before it is read in the code:
  `make obs-up`, serve with `OTEL_EXPORTER_OTLP_ENDPOINT`, and query Tempo
  ([Traces](docs/guide/performance.md#traces)).
- Read [the architecture](docs/rewrite/design.md) and [the
  decisions](docs/adr/index.md) before starting.
- A change to what git-board prints on the golden boards is a change of
  the contract: `make golden`, its diff reviewed and explained in the
  commit ([compat.md](docs/rewrite/compat.md#running-it)).
- A semver tag is a release, and the maintainer decides when: no one else
  tags. `go install ...@latest` resolves to the newest tag, not the newest
  commit, so what is on `main` reaches installs with the next release.
  Actions, release, Run workflow makes one from `main`. It does not wait:
  `main`'s checks must have passed. Its notes are `releases/vX.Y.Z.md`, else
  a draft from the issues. "Only try" builds it and publishes nothing.
- No new dependency for what an already-installed one, the stdlib, or a
  few lines already covers ([ADR 0006](docs/adr/0006-one-binary-in-layers.md),
  section 7).

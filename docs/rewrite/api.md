# v2: the HTTP API

- Status: built in milestone M5 (2026-11-05), in `surface/http`.
  A route marked *later* waits for the command it mirrors (`datastore
  set`, `numbers status`); one marked *M6* comes with
  its domain. Both answer 404 `not-found` until then.
- Decided: [ADR 0006](../adr/0006-one-binary-in-layers.md),
  "The HTTP API: reshaped, with the web UI". Builds on [the
  design](design.md) (section 3: the application, errors, change events),
  [ADR 0006](../adr/0006-one-binary-in-layers.md) (one binary, the
  web app inside) and [ADR 0010](../adr/0010-access-and-identity.md)
  (no login: loopback, host and origin checked).

v1's API grew one route per button: 117 routes, 18,000 lines with their
tests. v2's is designed from what the web app reads and writes, in
nouns the CLI already prints. It has 63 routes.

The server is `surface/http`. Each route decodes a request, calls
one method of `app`, and encodes the answer. No rule lives in the
server.

## The rules every route follows

**JSON in, JSON out.** A write's body is `application/json`, or the
server answers 415 (ADR 0010: a page of another site can't send JSON
without a preflight). An upload is the one exception (`multipart/form-data`
with the page's `X-Git-Board-Upload: 1`). Times are RFC 3339.

**The same nouns as the CLI.** An issue is what `ls --json` prints, a
thread what `show --json` prints, a log entry `log --json`'s, an inbox
`status --json`'s, a person `me --json`'s, a label count `labels
--json`'s, a key `config list --json`'s ([JSON output](../guide/cli.md#json-output)).
The API adds one field to an issue and a thread: `version`, below.

**Lists are paged.** A list answers one page:

```json
{"items": [...], "total": 1234, "next": "MTAwOmE5ZjM..."}
```

`limit` is the page's size: 100 by default, 1,000 at most, `0` for every
item. `cursor` is the `next` of the page before; `next` is absent on the
last page. A cursor is opaque: it names the place of the last item seen
in the list's order (what the list sorts by, as that item was, and its
id), and the next page starts at the first item after that place. Issues
added before it meanwhile don't come again, and the item leaving the list
(closed, moved to another lane) or moving skips nothing after it. A
cursor is the sort's it was given with: another `sort` is `invalid`. `total`
counts every item the request matches.

**Filters are the CLI's grammar.** `filter` is what `ls` takes
([Filters](../guide/configuration.md#filters)). Absent, it is `is:open`, as
`ls`; empty (`filter=`), it matches every issue.

**Versions and compare-and-swap.** Every entity has a version: its head
commit in git, its head in PostgreSQL or a folder. A read answers it, in
the body (`version`) and in the `ETag` header (`"<version>"`). A write
may send it back in `If-Match`. A read of one issue (`GET
/api/issues/{id}`) answers a longer `ETag`, also in the body (`tag`): the
version, a dot, and a mark of the people and the sync state that the
thread shows. `If-None-Match` takes that tag, so a person's new picture is
not answered 304. `If-Match` takes the tag or the version. The write then happens only if the
entity is still at that version, checked where the datastore writes it,
so nothing can slip in between; else it answers **412** `stale`, and
nothing is written. Without `If-Match` a write applies to the entity as
it is now (the last writer wins, field by field). A write answers the
new version. The web app always sends `If-Match`. `.git-board.toml`
works the same way: its version is a hash of its text.

`If-None-Match` on a `GET` of an issue answers **304** when the version
is the same.

**One error shape.** Every error, whatever the route:

```json
{"code": "stale", "message": "the issue changed since you read it", "field": "title"}
```

`message` is a sentence for a person. `field` names the request's field
the error is about, when there is one. `code` is one of a fixed list,
decided by the error's class in `app` (`app.Error`): the same class
that gives the CLI its exit code.

| `code` | HTTP | Class | CLI exit code | When |
|---|---|---|---|---|
| `invalid` | 400 | Usage | 2 | a wrong request: a value, a field, a filter, a key `.git-board.toml` doesn't read |
| `not-json` | 415 | Usage | | a write whose body isn't JSON |
| `not-found` | 404 | NotFound | 3 | no such issue, comment, person or route, or a name of several issues |
| `experimental` | 404 | Off | 1 | a feature behind `[experimental]` that is off |
| `no-identity` | 409 | NoMe | 4 | no one chosen to write as |
| `changed` | 409 | Changed | 5 | a comment's text changed since the edit started (its `base`); the security findings changed since they were shown (`publish-findings`) |
| `stale` | 412 | Stale | 5 | `If-Match` names a version the entity has moved from |
| `passkey` | 428 | | | a decision waits for the passkey of its person: `passkey` says what to sign, and nothing was written |
| `busy` | 409 | Busy | 1 | a sync, a copy or a release runs; try again |
| `ask` | 409 | | | a sync's `confirm` names a summary that no longer holds: nothing was sent, ask for a new one (31) |
| `missing` | 409 | Missing | 1 | the datastore can't do it (ADR 0002 §3): numbers on a folder |
| `login` | 401 | | | on a server with `--login`: no login, or one that ended |
| `no-project` | 403 | | | with `--login`: the forge does not show the project to this person |
| `forge-silent` | 503 | | | with `--login`: the forge has not said for 15 minutes what this person may see, so nobody sees anything |
| `not-connected` | 401 | | | home alone: a request without its session, or a code that no longer works |
| `forbidden` | 403 | Forbidden | 1 | the host or the origin checks (ADR 0010); a cycle's step that waits for someone else |
| `other-user` | 403 | | | on Linux and macOS, on localhost: the connection is not of the user who runs the server, nor of root ([ADR 0010](../adr/0010-access-and-identity.md), section 7) |
| `internal` | 500 | Internal | 1 | anything else; v1 answered 400 |

v1's other codes are gone. `syncing` is the one a page met most: v2
writes during a sync (compare-and-swap keeps it safe, ADR 0006).

**Who writes.** The person the clone's `board.me` names, as the CLI.
`X-Git-Board-Client` names the page that writes; its change events carry
it as `by`, so the page can ignore its own.

**The checks of ADR 0010.** Every request's `Host` must name this
machine (`localhost`, `127.0.0.1`, `[::1]`, or what `--addr` exposes).
A write's `Origin`, when sent, must be this server's own (or, with
`GIT_BOARD_DEV=1`, the dev server's, `localhost:9000`). Both answer 403 `forbidden`, and are logged
as warnings. Every answer forbids to be shown in a frame. Clients without an `Origin` (curl, scripts) are the user's.
For the security findings kept in the clone, a request with `Forwarded`,
`X-Forwarded-For` or `X-Real-Ip` counts as another machine's, as a proxy
sent it. A tunnel that adds no header is not seen.

**The code gate** (ADR 0010, section 3). Reaching the port
writes the board; it must not run code as the user. A request that makes
this machine run code, or changes what code a later run runs, is refused
(403 `forbidden`) when the server listens beyond loopback (`--addr`), and
otherwise asks a same-host `Origin`, the board's own page (or the dev
server's): a script without an `Origin` is refused too. It gates:

- a cut (44), a promotion and an adoption (46: `{state: "promoted"}`,
  `{adopt}`), a deploy and a rollback (48), and an issue's checks: they build (`sh -c` of
  `release.build`, `go build`, `docker build`, `helm`) and push the
  overlays that say what runs;
- a config write (24, 25) whose file changes a key that holds a command
  or says what a run builds, deploys or trusts: `[release]` (any key),
  `[cycle.tests]`, `[cycle.checks]` and `cycle.signers`. The same write
  without such a change, and every dry run, pass.

Notes, yanks and comments on a release are records, and pass. The
datastore's copy (29) answers on loopback alone, as before, and so do
the other routes that write a secret or say where the board goes: 28,
33 and 55 (a token to git's credential helper), 57 (a git remote).
`localRoutes` (`surface/http/guard.go`) lists them, and
`TestLocalRoutes` refuses each from another address.

## Routes

`{id}` is an issue's name as the CLI takes it: its id, a prefix of it,
or its project number (`CO2-3075`).

### The board

| | Route | Request | Response |
|---|---|---|---|
| 1 | `GET /api/board` | | `{git_dir, dir, version, datastore, experimental, first_pull}` |
| 2 | `GET /api/events` | | the change events, Server-Sent Events (below) |

`/api/board` is what a `git board` reads to find the board running for
its repository (`git_dir`), and what a page reads first. `datastore` is
`{name, where}`: `git`, `Markdown files` or `PostgreSQL`, and where it
is (never a password). `experimental` lists the features on.
`first_pull`, there only when the server's first open of a fresh clone
pulled origin's board or couldn't, is `{remote, issues, error, refused}`:
how many issues came, or why none did; `refused` when origin answered and
the pull was refused, one board started over without the other ([ADR
0023](../adr/0023-web-page.md), section 7). The pull runs once the server
serves; a page already open hears it as a `me` event, and an `issue`
event for each issue pulled.

### Issues

| | Route | Request | Response |
|---|---|---|---|
| 3 | `GET /api/issues` | `filter`, `sort`, `limit`, `cursor`, `at` | a page of issues |
| 4 | `POST /api/issues` | `{title, body, labels, set, force}` | 201, the thread |
| 5 | `GET /api/issues/{id}` | `at` | the thread; `address`, its full address, and `markdown`, a link that holds its id, when it has one; each of its `forges` has `left`, why the last sync could not reach it, `conflict`, and `came_in`, how many changes the last whole sync brought in, when so; `kept_off`, the places that did not get all of it, as something of it is not public, when so |
| 6 | `PATCH /api/issues/{id}` | `If-Match`; `{title, body, base, status, reason, duplicate_of, comment, labels, set, force}` | the thread |
| 7 | `DELETE /api/issues/{id}` | `If-Match` | 204 |
| 8 | `GET /api/issues/{id}/log` | `field`, `since` | `{"items": [log entry]}` |
| 9 | `POST /api/issues/{id}/comments` | `If-Match`; `{body}` | 201, the thread; `Location` names the comment |
| 10 | `PATCH /api/issues/{id}/comments/{comment}` | `If-Match`; `{body, base}` | the thread |
| 11 | `DELETE /api/issues/{id}/comments/{comment}` | `If-Match` | the thread |
| 12 | `POST /api/issues/{id}/undo` | `{force}` | `{issue, title, undone, what}`, as `undo --json` |
| 13 | `GET /api/issues/{id}/follow` | | `{following, reasons, set}`, as `follow --json` |
| 14 | `PUT /api/issues/{id}/follow` | `{follow: true, false or null}` | the same |
| 67 | `GET /api/issues/{id}/linked` | | `{out, in}`: by issue field, the issues it names and those that name it, each `{value, id, number, title, status}`; no `id` where no issue here has that name, or several have |
| 64 | `GET /api/snapshot` | `If-None-Match` | `{stamp, cursor, issues}`: every issue, open and closed, as a list shows it; `ETag` its stamp, 304 when held |
| 65 | `GET /api/changes` | `since`: a cursor | `{cursor, put, dropped}`: the issues changed since, as they are now, and those gone; 410 `gone` when the cursor is older than the server holds |
| 66 | `GET /api/issues/ids` | `f` (up to 64), `sort`, `limit` (0: all), `offset` | `{stamp, lists, totals}`: the ids each filter matches, sorted, from `offset`, `limit` of them, and how many it matches, in the order asked |
| 76 | `GET /api/issues/find` | `name`: any name of an issue, a full address too | `{id, title, note}`; an address of another repository is `{elsewhere: true, note}`, no error; 404 for none and for a name of several, its message naming them. `note` with an `id`: the link's own id is not here |

**The board a page keeps (64 to 66; ADR 0023).** A page takes the
snapshot once, then the changes since its cursor, as the change events
say when (an `issue` event carries the cursor after it), and asks which
ids its lists hold (66): the filter grammar stays the server's, and the
page shows its own copies. The server
remembers its last 4,096 issue changes; a cursor older, or of a server
started since, answers 410, and the page takes the snapshot again (a
304 when nothing changed). A stamp is the board's version: its issues',
people's, forges' records' and counter's, and which open of the board it
is. `GET /api/issues`, `/api/issues/batch`, `/api/labels`,
`/api/issues/ids` and `/api/insights` answer an `ETag` too (the stamp,
the query, who `@me` is and the day), and a 304 to a page that holds it,
no list built; `/api/inbox` and `/api/cycle` (the Work page) too, their
names adding what they read beside the board: the inbox's read marks
(its file), the branches and the pull requests read (and the hour).

**List (3).** `sort` is `ls --sort`'s: `created`, `updated`,
`title` or a field, then `asc` or `desc` (`prio desc`); absent, oldest
first. `at` (RFC 3339 or a
date) lists the board as it was then, as `ls --at`. An item is an issue
plus its `version`. No `group`: a board's column is its own list
(`filter=<the view's filter> status:ready`), each paged on its own, and
counted by `GET /api/labels`.

**Create (4).** `labels` are labels to start from (a template's); `set`
is `set`'s assignments, `["status=ready", "assignee=@me"]`, checked
against the config unless `force`. It answers the new thread, its
`ETag`, and `Location: /api/issues/<id>`.

**Show (5).** The thread, as `show --json`, with each text's `html`
rendered, and its `version`. `at` shows it as it was.

**Change (6).** Every change to an issue is this one route. Each field
is optional; those sent are applied in this order, each one a write:

- `title`, `body`: `edit`. `base` is the description the edit started
  from: `changed` if it moved since (v1's 409).
- `labels`: `{"add": [...], "remove": [...]}`, raw labels.
- `set`: assignments, as create's.
- `status`: `open` or `closed`. To close, `reason` (`completed`,
  `not-planned`, `duplicate`), `duplicate_of` and `comment` (a comment
  first, "Close with comment"), as `close`; to reopen, `comment`, as
  `reopen`.

`If-Match` holds for the whole request: the first write checks it, and
the next ones check the version the first wrote. A request that fails
halfway answers the error, and keeps what was written (the change events
say so).

**Delete (7).** A tombstone (ADR 0002): the issue is hidden, its history
kept.

**Comments (9 to 11).** A comment's id is its event's `id` in the thread.
`base` is the text the edit started from: `changed` if someone edited it
since. The cycle's and the review's metadata on a comment (`meta`) come
with their domain (*M6*).

**Undo (12).** Your last change to this issue, as `undo`: refused
(`invalid`) when someone wrote after it, unless `force`.

**Follow (13, 14).** `null` goes back to following automatically (you
opened it, you are assigned).

### Labels, fields, people

| | Route | Request | Response |
|---|---|---|---|
| 15 | `GET /api/labels` | `filter` | `{"items": [label count]}`, as `labels --json` |
| 16 | `GET /api/fields` | | `{name: field}` |
| 17 | `GET /api/people` | | `{"items": [person]}`, as `me --ls --json`: every person, as themselves |
| 70 | `GET /api/people/all` | | `{"items": [listed person], "servers": [host]}`: every person with its own `accounts`, `shown_as` (the person it shows as, when it shares an account with them) and `you`; `servers` are where an account can be found by its login: the board's forges and github.com |
| 71 | `POST /api/people/{id}/accounts` | `{server, login}` | the same as 70. Asks the forge once who the login is: a forge of the board with its posting account's token, github.com with none. Writes `add-account` |
| 72 | `DELETE /api/people/{id}/accounts/{server}/{account}` | | the same as 70. Writes `remove-account` |
| 73 | `POST /api/people/{id}/same` | `{other, name}` | the same as 70. The two persons are one human: each takes the accounts of the other, and `name`, when given, names the one they show as |
| 74 | `GET /api/releases/discover` | | `{environments, checks, images, chart_path, deploy, binaries, notes, missing}`: what the files of the repository say of a `[release]` table. It reads the Dockerfiles, `helm/` or `chart/`, the Makefile, the main packages and the GitHub workflows. It writes nothing. A part that the files do not tell is empty, and `missing` names it. |
| 18 | `GET /api/me` | | `{me, avatars, login, looks}`: `looks` as `GET /api/looks`, for who is at this computer. `login`, with `--login` alone, is `{host, login, code, fields, push, write}`: who logged in, and what they may do; on a Library also `library: true` |
| 18a | `POST /login/out` | | 204: with `--login`, the login ends. `GET /login` starts one, and the forge sends people back to `GET /login/callback` |
| 19 | `PUT /api/me` | `{id}`, or `{name, email}`, or `{avatars, global}` | the same as 18 |
| 54 | `POST /api/fields/{name}/migrate` | `dry_run` | `{plans, error}`, as `sync --migrate` |

**Labels (15)** are the labels in use, each with its open and closed
count, among the issues `filter` matches (every issue when absent): the
filter panel's counts, and every value a filter box suggests.

**A field's migration (54)** is the forge-mapping migration (`sync
--migrate <field>`): once a field's home on a forge changes (its
`[forges.<name>.fields.<field>]` mapping) and a sync ran, it takes the
old labels off the forge's issues, and sets the assignees when they are
the new home. With `dry_run=1` it is the preview Settings › Fields shows
after a mapping changed, and writes nothing. A plan per declared forge:
`{forge, repo, target, issues, labels, note}`. A forge that refuses
keeps its note and the others go on: `error` is the first refusal, and
the plans say what landed. A field nothing configures is `invalid`.

**Fields (16)** are the fields with their types: the configured ones and
those the labels show (`date`, `person`, `issue`…). Each is `{type,
single, numeric, options, unit, current, inherits, team, people, colors}`:
`current` an iteration's sprint today, `inherits` a role's project
value, `team` its people when that is a team, `people` who a person field offers, `colors` each value's color
as `.git-board.toml` sets it. v1's `/api/colors` and `/api/sprints` are
in it. v1 also gave a color to every value the file doesn't color, and
dates red once past: the new web app colors those itself.

**Me (18, 19).** `me` is the person who writes, or `null`. `{id}` writes
as that person (`me <id>`), `{name, email}` makes one and writes as
them (`me --new`), `{avatars}` sets `board.avatars` (`forge`,
`gravatar`, `none`) in the clone's own config; with `global: true` at
git's global level, so every repository of the user reads it, a local
one read over it.

### The inbox

| | Route | Request | Response |
|---|---|---|---|
| 20 | `GET /api/inbox` | | as `status --json`: `{me, assigned, opened, follows}` |
| 21 | `POST /api/inbox/seen` | `{issues}` | `{}` |
| 22 | `PUT /api/inbox/settings` | `{views, fields}` | `{}` |

### Settings: `.git-board.toml`

| | Route | Request | Response |
|---|---|---|---|
| 23 | `GET /api/config` | | `{schema_version, path, version, text, keys, problems}` |
| 24 | `PUT /api/config` | `If-Match`; `dry_run`; `{text}` | the same as 23 |
| 25 | `PATCH /api/config` | `If-Match`; `dry_run`; `{set: {key: value}}` | the same as 23 |
| 26 | `GET /api/docs/{page}` (*later*) | | `{"items": [{title, html}]}` |
| 56 | `POST /api/config/init` | `{template}` (none: the default); a path or a URL on loopback only | 201, `{path, lines}`; an unknown name 400 |

`schema_version` is the file's schema (1 for a file without one; the
versioned schema and its upgrades are built beside this). `keys` are
the keys it sets, `[{key, value}]`, as `config list --json`. `problems`
are what is wrong, each `{table, message}`: a broken table is its own
domain's problem, and the rest answers.

**Whole text (24)** is the file as a person writes it. **Keys (25)** are
dotted keys, as `config set` takes them (`fields.prio.options`,
`views.mine.filter`); a value is JSON (a string, a number, a list, an
object), `null` removes the key. An object is the key's whole table: its
keys set in place, those it leaves out removed, its sub-tables likewise
(`fields.prio`, or a top table, `cycle`), and `null` removes a table with
its sub-tables; a list of objects is an array of tables (`sprints.list`).
A string where the file holds a date stays a date. Only those keys' lines
change: comments and order stay. Both refuse (`invalid`, nothing written) a key git-board
doesn't read or a file left broken. With `dry_run=1` they check and
answer the file they would write, and write nothing: v1's
`/api/config/check`. Views are `[views]`: saving one is a `PATCH`.

**Init (56)** writes the default `.git-board.toml`, as `git board init`
does: the template `template` names (a built-in one, a file, or a URL;
none: the default), seeded with origin's labels and its Project's fields
when it can read them. It never overwrites one: a file there already is
an error, 409. `lines` are what reading the forge said.

**Docs (26)** are the guide's sections the settings show beside a form:
`configuration`, `forges`.

### The datastore

| | Route | Request | Response |
|---|---|---|---|
| 27 | `GET /api/datastore` | | `{name, where, replica, counter}` |
| 28 | `PUT /api/datastore` | `{value}`; loopback only | the same as 27 |
| 29 | `POST /api/datastore/copy` | `{from, to}` | `{to, entities, counter}` |
| 61 | `GET /api/export/markdown` | | a zip of `NNN-slug.md`, one per issue, as `git board export --md` writes them |

`replica` says the board can be pulled and pushed (git), `counter` that
it hands out project numbers. `PUT` (28) points the clone at another
datastore: `board.datastore` in its own git config, `""` or `git` for
git. The value is opened first, so a name no datastore understands is
refused and the clone's board still opens; the board then opens again
and the pages hear a `config` event. `dry_run` (open it and say what it
holds, v1's `/api/datastore/test`) comes later. A copy
(`from` and `to` are `board.datastore` values: `""` is git, and the
datastore the clone names) and `PUT` answer only on loopback (ADR 0010).
A copy's `from` `kept` is the datastore the clone keeps its board in:
the page copies a board back to git with it, and never needs a URL it
does not show.
The export (61) is a copy that the board does not read back. The Datastore
page and the Start page download it.

### Sync: forges and remotes

| | Route | Request | Response |
|---|---|---|---|
| 30 | `GET /api/sync` | | `{forges, remotes, run, alone}`; a forge has `read_at`, when this clone last read it |
| 60 | `GET /api/state` | | the board's state, as `git board state --json`. `findings_here` lists the issues with security findings that are only in this clone, `[{issue, number, findings, notes, gone, problem}]` (`notes`, the answers and looks there about findings of the board), left out for none and for a request from another machine. With a private place, only what it does not have yet; `findings_place` is that place |
| 31 | `POST /api/sync` | `{scope, way, forges, remote, dry_run, allow_create, only, issue, confirm, yes}` | 202, the run |
| 114 | `POST /api/sync/read` | the read by itself: done when it is due, nothing sent; no run | 202 or 200, `{reading}` |
| 115 | `PUT /api/sync/alone` | `{on}`; loopback only | 204 |
| 67 | `DELETE /api/sync` | | 202; 409 `busy` when no run of this server's runs |
| 32 | `POST /api/remotes/{name}/{action}?quiet=` | `action`: `fetch`, `pull`, `push` | `{remote, action, note, issues, people, releases}` |
| 57 | `POST /api/remotes/{name}` | `{url}`; loopback only | 204 |
| 75 | `POST /api/remotes/{name}/start-over` | `{way}`: `take`, `give`, `empty` | `{remote, way, deleted, backup, me, warn}` |
| 110 | `GET /api/copies` | | `{copies: [{address, team, waits, remote, sent_at, problem, pull}]}`. `pull`: the pull request that offers it to the team |
| | `GET /api/copies/choices` | loopback only; asks each forge | `{name, open, hosts: [{host, kind, login, source, problem, device}]}` |
| | `POST /api/copies/make` | `{host, kind, name, public, team}`; loopback only | as 110 |
| | `POST /api/copies/share` | `{address}`: a pull request on origin adds it to `.git-board.toml`; loopback only. When origin is on no forge, the file here gets it | as 110, with `note` |
| | `POST /api/copies/login` | `{host, kind, token}`; loopback only | `{host, kind, login}` |
| | `POST /api/copies/login/device` | `{host, kind}`; loopback only | 202, as 62 |
| 111 | `POST /api/copies` | `{address, team}`; loopback only | as 110 |
| 112 | `DELETE /api/copies?address=` | loopback only | as 110 |
| 113 | `POST /api/copies/use` | `{address}`: the copy becomes origin; loopback only; 409 `busy` during a sync | as 110, with `note` |
| 33 | `POST /api/forges` | `{kind, url, name, login, token, sync, way}`; loopback only | 201, `{name}` |
| 34 | `PATCH /api/forges/{name}` | `{sync, way}` | `{name, sync, way}` |
| 35 | `DELETE /api/forges/{name}` | | 204 |
| 36 | `GET /api/forges/credentials` | | `{"items": [{host, login, source}]}` |
| 37 | `GET /api/numbers` | | `{on, prefix, start, next, numbered, waiting, unpushed, ahead}`: as this clone last read them, no remote is asked |
| 38 | `POST /api/numbers` | `{prefix, start}` or `{}` | `{where, numbered}` |
| 59 | `GET /api/forges/auth?check=` | | `{"items": [forge status]}` |
| 55 | `POST /api/forges/auth` | `{forge, login, token}`; loopback only | 201, `{forge, host, login}` |
| 62 | `POST /api/forges/auth/device` | `{forge, packages}`; loopback only | 202, `{forge, state, user_code, verification_uri, expires_at}`. With `packages`, the flow also asks GitHub for `write:packages`, and when the token is stored the server logs docker in to `ghcr.io` with it: 63 then says `docker` (the registry), or `docker_error` (why not). |
| 63 | `GET /api/forges/auth/device` | loopback only | the last flow: `{state, login, error, …}` |

**Status (30).** `forges` are the forges the board syncs with: its
`[forges]` tables, or those found in origin's URLs (`discovered`), each
`{name, kind, project, host, login, sync}`. `remotes` are the git
remotes' names; `run` the run in progress or the last one (`null` before
any).

**The state (60)** names the state of each part of the board, and the
next actions, each with its command and route: `{phase, file, me,
datastore, forges, project, run, issues, cycle, next}`. It is
`app.State`, which `git board state` prints too
([ADR 0003](../adr/0003-ownership-and-settings.md), section 7). Its `run` is
`running` while this server's run, the CLI's or another server's holds
the lock, and `stopped` when a run stopped before it went through. A
run (31) started while another process holds the lock answers 409.

**A run (31)** is one sync, in the background; its steps come as
`progress` events, and `GET /api/sync` answers it at any time. `scope`
is `forges` (`forge sync`), `all` (fetch, the forges, push: `sync`), or
`copies`, which fills the copies alone and goes with nothing else.
`way` is `sync` (or `both`, the forge table's word), `pull` or `push` (`forge pull|push|sync`); `forges`
limits it to those named; `remote` is the whole sync's git remote
(`origin`); `dry_run` says what the run does and writes nothing (`--check`),
with `allow_create` as the run has it. A whole check is the fetch,
the forges' dry run and the Project's check, in one report. `only` lists
the parts the run writes, empty for every one: `pull-changes`,
`pull-new`, `create`, `send` (`sync --only`). A part left out is left for
the next sync. The Project runs on the side the parts name (labels
with a pull part, the Project with send). A whole sync goes
both ways, or with `way` `pull` only receives (`sync --receive`): the git
pull, the forges' changes and the Project's. It writes on no forge and no
Project, and pushes nothing to the git remote, the numbers neither. There,
`push` answers 400 on field `way`, and a part that sends (`create`,
`send`) with `pull`, 400 on field `only`. `issue` (an id, or the start of one) limits a forge run to
that issue. Its waiting changes are sent. Its copy is created where
creation is allowed. With `way` `pull`, the forges' side of it comes in. Nothing of another issue moves, and the releases wait for a
whole run. It needs `scope` `forges` (400 on field `issue` with `all`),
and an issue that is not on the board answers 404. The guards of a
whole run apply: a login known bad answers 409 `login`. A run with
`issue` carries it, as the full id. A run while another runs answers 409 `busy`.

**A run says what it sends before it sends it.** A run that could write on
a forge or on the GitHub Project looks first, as the command line does:

| Request | What happens |
|---|---|
| `way: pull`, `dry_run`, or an `only` that only receives | it runs, with no question |
| neither `confirm` nor `yes` | the server looks (`checking: true`, a stop works). With nothing to send, the run goes on at once. With something, it ends in the state `asks`, with `sending`: nothing is written, here or there |
| `confirm: <id>`, alone | the run that `sending` was made for goes on, and sends what it showed. With another field beside it, 400 on field `confirm` |
| `yes: true` | it sends all, with no summary: for a script |

`sending` is `{id, unknown, forges, project, git, left, words}`. `forges`
says for each forge its `name`, `kind`, `project`, `visibility`, `counts`,
its first 200 `writes` (`{issue, title, what, field, old, new, comment}`)
and `held`, the creations that wait for `allow_create`. `unknown` says why
the server can't list what it sends, on a board kept outside plain git: a
confirm then sends all. `words` is the same for a person, as `git board
sync` prints it: `{places, left, git, question}`, a place being `{where,
readers, says, writes, more, note}`. `says` warns of the security findings
among the comments, when others than the team can read the place.

A security finding in the board that nobody published is not sent to a forge
that is not private, whatever `confirm` or `yes` says. A step of the run
says it, `what: "findings"`, with its `line`; `unsent` does not count it.
A text that names a private project waits too with `yes: true` (`what:
"names"`): the `says` of its place names the project, and `confirm` sends it.

A summary's `id` is random, and good once. The server keeps the last eight,
in memory. It drops them when the board opens again (another datastore,
another person, a changed `.git-board.toml`). A confirm that comes too late
answers 409 `ask`, and nothing is sent. A confirm while another sync runs
answers 409 `busy`, and its summary still holds. After a yes, a change made
since the look waits, and `unsent` says so, a line each. So does all of a
forge that more people can read by then. When a forge fails halfway through
the look, the run ends `failed`, and nothing is written.
**Stopping one (67)** cuts this server's run at its next step: it ends
`stopped`, with no error. What a sync wrote stays, and its journal lets
the next run go on from there; a check wrote nothing, and its scratch
copy goes. A run the CLI or another server started is theirs to stop.
A run is `{id, scope, way, dry_run, only, issue, started_at, ended_at, state,
checking, sending, unsent, steps, tallies, parts, report, error}`: `parts` are each part's issues, every
one, by part (`{forge, way, what, issue, title, part}`, `title` the
forge number and title), in `GET /api/sync` alone, not in the progress
events. `state` is `running`, `done`, `failed`,
`stopped` or `asks`. `checking` says that the run is at its look, or ended
there: nothing was written. A
step is a whole sync's (`{name, state, line}`: `pull`, `forges`,
`project`, `push`) or a forge's event a person reads whole (`{forge,
way, what, line}`, `what` one of `waiting`, `left`, `held`, `kept`,
`note`: `kept` counts the issues that kept something off a project read
beyond its members, and names `publish-private`).
What a run did to the issues is tallied, never a step each: a tally is
`{forge, way, what, n, examples}`, `what` an issue's change (`created`,
`updated`, `linked`, `posted`, `pushed`, `restored`, `release`), a
write's operation (`create-comment`, `set-status`, `change-labels`…),
or `warning: <reason>`, its ids and quoted values masked, with its first
5 steps as `examples`. `report` counts what the forges' run did,
`{created, updated, unchanged, posted, pushed}`.

**Remotes (32)** run at once. A fetch answers what a pull receives
and a push sends, of `issues`, `people` and `releases`
(the release records), each `{receive, send}`; a pull and a push answer
their `note` (the numbers handed out). A fetch with `quiet=1` is the
page's fetch on open: a look at the remote first (`git ls-remote`, no
prompt, 20 s at most), so a remote that does not answer fails at once,
and the pull requests are not read again from the forge. Adding one (57) is the `git remote add` the sync steps
want, done from the web app: a name in the path and its URL in the
body; a name the clone has already is refused. **Starting over (75)**
settles a board started over on one side, which the reset guard refuses
to pull, push, fetch or check. It answers on a loopback address alone,
as the routes that add a remote do. `take` makes this clone's board the
remote's (`git board reset --hard <remote>`). `give` makes the remote's
board this clone's (`git board push --prune`), and refuses on a clone
that didn't start over, or whose start-over the remote has already.
`empty` is the start-over's first step, before a give: it empties this
clone's board (`git board reset --hard`). The remote in the path must
exist, but nothing is sent to it or read from it.
Each first writes the board it replaces to a bundle in the git
directory: `backup` is its path. `deleted` counts the refs deleted or
moved, `me` says `board.me` was unset with its person, and `warn` is the
publish guard's warning of a give. A failure after the bundle names it
in its message. It answers 409 `busy` while a sync runs. The board then
opens again, and the pages hear a `config` event. **Forges (33 to 36)** are `[forges]` tables, written as
`PATCH /api/config` writes a key: the board opens again and the pages
hear a `config` event. The token goes to git's credential helper (`git
credential approve`, as `forge login`), never the file (ADR 0010), and is
never answered nor logged. Adding one (33): `kind` is `github` or
`gitlab`, `url` the project's address (`https://github.com/o/r`, `.git`
and GitLab's `/-/…` taken off); `name` defaults to `gh`, `gl`, then
`gh2`… the first free; `sync` to on; the token is for `login`, else
your own account on the host; `way` is the mirror's direction, `push`
(a backup), `pull` (read-only) or `both`, the default. A GitLab project
is written by its id, read
from the forge with that token. With no table yet, the forges found in
the remotes get theirs first (a table turns the finding off), read once
through the forge as a sync reads them; one that already names the
project refuses it, 400 `invalid`. 35 removes a table the file
has: a forge found in the remotes has none, 404. 34 on a forge found in
the remotes writes the found forges' tables first, as 33 does, so one
call makes it read-only. A GitHub project is written as the URL names
it, with no token. A GitLab one is read through the forge for its id. 34 takes `sync`, or
`way` (one of the three, `both` removing the key — the file says a
non-default way alone), or both, and answers the state it left. 36 lists
the tokens
`forge status` finds, with nothing asked of a forge; never one's value.

**The tokens (59, 55)** are `forge status`'s, for the web app's Tokens
section: 59 answers each forge, and for each of its accounts (the
posting login, yours on the host) whether a token is found and where,
as `{name, kind, host, project, sync, way, discovered, tokens}` with a
token `{login, role, found, source, owner, error}` — `role` is
`posting` or `you`; with `check=1` the forge is asked whose each token
is, `owner` the login it says (or `error` what it answered instead).
55 stores a token (`forge login`): `forge` is a forge's name, `login`
the account it is for ("" : yours on the host, else the posting
account), the token on the body alone; it goes to git's credential
helper (`git credential approve`, ADR 0010), and is never answered,
kept nor logged. 201 with the forge, its host and the login it was
stored for.

**The login in the browser (62, 63)** is the OAuth device flow on
`github.com` (ADR 0010, section 5), when 59 says `device: true` for the
forge: a build with git-board's OAuth App. 62 starts it and answers the
code the person types at `verification_uri`. The server then waits for
GitHub's answer beyond the request, asks GitHub whose the token is, and
stores it as 55 does. 63 answers the last flow: `waiting`, `done` with
the `login`, or `failed` with the `error`; `none` before any. A new flow
ends the last. The device code and the token stay in the server.

**Numbers (38)** are the project's numbers (ADR 0002). `{prefix, start}`
starts numbering, and answers where the counter is (`on origin`, `in
PostgreSQL`); `{}` numbers the issues that have none, and answers how
many.

### Texts and files

| | Route | Request | Response |
|---|---|---|---|
| 39 | `POST /api/markdown` | `{body}` | `{html}` |
| 40 | `GET /api/uploads` | | `{enabled, where, max_bytes}` (built) |
| 41 | `POST /api/uploads` | multipart, `X-Git-Board-Upload: 1`, the file in `file` | `{url, name, type, markdown}` (built); `missing` without a bucket |
| 42 | `GET /api/media` | `url` | the picture, through this server (built): a forge's alone, with its token (looked up once a host, kept a minute in memory), kept in the board's folder; its `ETag` answers `If-None-Match` with 304; an attachment's or upload's address is `private, max-age=31536000, immutable`, any other `private, max-age=86400` and fetched again after a day |

`POST /api/markdown` previews a text as the thread renders it, cleaned.
Uploads are `[uploads]`'s, a tool's (`tools/uploads`, v1's, ADR
0002): the keys from the server's environment. Media (42) are the
forges' pictures of issue text (GitHub's attachments, GitLab's uploads),
which a private repository's page can't load without the forge's token:
a thread's and a preview's HTML point them at this route, which fetches
them with the token, from a forge's picture addresses alone: GitHub's
(`github.com`'s attachments, `*.githubusercontent.com`, and the one S3
bucket its attachments redirect to, by its exact name), and GitLab's
uploads on the board's GitLab hosts. They are kept in the board's folder,
256 MB at most: a picture unused for 30 days goes, then the least
recently used.

### Domains that come with M6

These routes keep v1's meaning in v2's shapes, and are built with their
domain (`domain/releases`, `domain/cycle`, `tools`).
Until then they answer 404 `not-found`.

| | Route | What |
|---|---|---|
| 43 | `GET /api/releases` | `local`: `{enabled, remote, trunk, environments, binaries, releases, proposals, tagBuilds, job}`, as `release status` reads it, each release row with `missing`, what its project declares and its record lacks, and `tagBuilds` the trunk's CI files that build on a tag; with no `[release]`, `enabled` false and the release tags with their records, fetched from nowhere (ADR 0024) (built) |
| 44 | `POST /api/releases` | `{version, final, hotfix, commit, notes, deploy}`: cut one; 202, the job, its steps as `release` events (built) |
| 45 | `GET /api/releases/{tag}` | one release, `{row, issues, candidates, history, tagSigner, checks}`, `tagSigner` who signed its tag by the base branch's signers file, "" for no one known, `checks` the base branch's checks at its commit, each with its verdict and signer; the tag `next` is the draft (`final`), v1's `/releases/draft`, each issue with `open`, `breaking` and `toDo`, `nameless` the merges that name none, `unlabelled` what a commit calls breaking with no issue that has the label (`{number, title, text, merge}`), `reverted` the issues whose work was reverted since, and `direct` how many commits on the trunk no merge brought; with no `[release]`, `issues` and `history` empty; each signature of the row's `published` lines carries its `signer`, as the base branch's signers file names it, when it verifies (built) |
| 46 | `PATCH /api/releases/{tag}` | `{notes}`, `{state: "yanked", reason}`, `{adopt: [proposal]}`: `{}`; `{state: "promoted"}`: 202, the job; `{state: "finished"}`: 202, the job that builds and records what the release lacks, as `release cut <tag>` does (built) |
| 47 | `POST /api/releases/{tag}/comments` | `{body}`: a comment on its record (built) |
| 48 | `POST /api/environments/{env}/deploy` | `{tag}` (none: the trunk's head, to the followed environment); a rollback is a deploy of an older tag with `reason`; 202, the job (built) |
| 69 | `GET /api/deployments` | what Argo CD says of each overlay, `{configured, problem, targets: [{env, target, app, sync, health, behind}]}`: read-only, from the server of `[release] argocd` with the token of `ARGOCD_AUTH_TOKEN`, sent only when `ARGOCD_SERVER` names that server; a server not reached is `problem`, never an error (built) |
| 49 | `GET /api/issues/{id}/cycle` | the cycle (experimental): its step, gate and evidence (branches, plan, tests, PRs), and the environments, as one read (built); its list, `GET /api/cycle` (`who`: `me`, `team`), is the Work page's `{needs, waiting}` (built). `first=true`: what the page shows at first, 5 rows of each step and wait and 50 waiting on others; the last row kept of each says how many follow it (`more`). A row whose security findings don't read has a `problem`, and its step is not known; the `problem` beside the groups says why no issue's findings read |
| 50 | `POST /api/issues/{id}/cycle/{action}` | a step's action: the risk, a status move, approve the plan, the spec's verdict, review and resolve, open, edit or merge a pull, verify, check, sign off (built; below) |
| 51 | `GET /api/insights` | `field`, `days`, `view`: flow, throughput, cycle time, burn-up, as `insights --json` (built); `sprint` (`@current` or a slug): `{sprint, title, markdown}`, its report |
| 52 | `GET /api/github-project` | the GitHub Project bridge: its last check or run, a whole sync's Project step, and where each field lives (*built*) |
| 53 | `POST /api/github-project/resolve` | `{issue, field, keep}`: a conflict resolved (*built*) |
| 68 | `POST /api/github-project/fit` | `{take, answers}`, `dry_run`: the last check's proposals (`last.fit`) written to `.git-board.toml`, those `take` names (absent: all), the questions settled by `answers` (`{id: "map=<value>" \| "add-kind" \| "unmapped"}`); answers as 52 with `fitted` (`{diff, changes, clears, open, written}`), and `last` `null` once written: the next check reads the file; 412 `stale` when the file moved since the check, or none was made (*built*) |
| 109 | `GET /api/github-project/choices` | `?owner=`: the open Projects of an owner, by default the owner of this repository on GitHub: `{owner, projects: [{number, title}], problem}`; 400 for an owner GitHub does not have (*built*) |
| 58 | `PUT /api/github-project` | `{owner, number}`, refused when GitHub does not have that Project (`unchecked` says why when nobody could ask): `[github-project]` written as `project configure` writes it, the fields it holds stated with it; owner `""` removes it; answers as 52 (*built*) |

**The GitHub Project (52, 53)**, built with the bridge
(`tools/ghproject`). The whole sync (31, `scope: all`) checks and runs
the Project, and Stop (67) stops it: a read answers its last Project
step, which the server keeps. They answer `{project,
write, fields, stated, last, places, problem}`: `fields` are those the
Project holds as its columns, `stated` whether `[github-project] fields`
names them (else they are the default seven); `project` is `owner/number`, `""` when
`[github-project]` names none (and `problem` when the table doesn't
read); `last` the last run, `null` before any, `{project, title,
checked_at, side, applied, write, truncated, items, skipped, columns,
counts, conflicts, unmatched, changes}`. `columns` are the Project's
fields by name, with their type (`SINGLE_SELECT`, `ITERATION`,
`NUMBER`, `DATE`, `TEXT`, GitHub's own). `counts` is `{matched,
label_changes, project_writes, conflicts, warnings, unmatched}`. A
conflict is `{issue, number, url, title, field, base, has_base, local,
project}`: `local` git-board's value, `project` the Project's, `""`
unset. A change is `{issue, number, url, title, added, removed, writes,
warnings}`.

`places` say **where each field lives**, on each forge of the board
(its `[forges]` tables, else GitHub's): `[{field, forge, kind, to,
default, column, on_project}]`. `to` is the field's target (its
mapping's, else the Project's own columns once `[github-project]` names
one, else its type's `default`); `column` the Project's column of a
field that lives there, and `on_project` whether the last run found it
there (absent before any). Settings › Fields shows them.

Writing to the Project needs `write = true`. `resolve` is `{issue, field, keep}`: `issue` is its
number on GitHub, `owner/repo#n` or its URL; `keep` is `git-board`
(written to the Project, with `write`) or `project` (set on the label);
it answers `kept`, the value both now hold, and the last check without
that conflict: it reads nothing again. A
field in no conflict is `not-found`; a value the Project has no option
for, or a number two repositories have in conflict, `invalid`. One
write at a time: another is `busy`.

### The cycle (49, 50)

Experimental (ADR 0001): off, both answer 404 `experimental`. Built in
`app` (`cycle.go`, `cycleact.go`, `pulls.go`) on
`domain/cycle`.

**The read (49)** is `{step, at, of, name, stage, done, gate, risk,
skipped, note, waits, mine, actions, evidence, id, version,
body_version, pr_checked_at, environments}`, with the issue's `version` as `ETag`: an
action's `If-Match`. `evidence` is `cycle.Input`: the status, the
criteria, the people holding each gate, the lanes (each branch's step,
tests and PR chip), `structural` (the changed files that match `[cycle]`
`structural-files`, left out when none do), the plan (its `html` rendered and cleaned as a
thread's texts: a plan comes from any branch), the runs, checks and sign-offs, and `pr`,
the evidence branch's pull request as the forge gates it (`{number, url,
state, draft, title, body, base, head, merge_commit, author, decision,
mergeable, merge_state, checks, reviews, requested, can_merge, checking,
waits}`, GitHub's words; a GitLab merge request in them). `waits` is
`{role, login, team, what, anyone}`: `login` is a team's name with `team`, its
people, any one of whom can act. `actions` are what the viewer can press now. `body_version` is the description's
version, what `spec-verdict`'s `on` names. `pr_checked_at` is when the PR was last
read from the forge. `environments` are `[release]`'s, `[{name, version,
in}]`: `in` when the environment runs one of the issue's merged
branches (the trunk's records, no fetch); `[]` without `[release]`.
`branches` is what `GET /api/issues/{id}/branches` answers, so that the page
asks once.
`threads` are the review's line comments, `[{id, path, side, line, commit,
by, agent, at, body, replies, resolved, head_line, changed}]`: `line` at the
commit it was written on, `head_line` where that line is at the branch's
head, left out when a commit since changed it (`changed`) or when it is not
known. `reviews` are the last verdict of each person and each agent on the
whole change, `[{state, by, agent, at, commit, body, after, on_branch}]`:
`after` counts the branch's commits since.

With the security step in the list, `evidence.security` is `{looks: [{by,
agent, commit, at, body}], findings: [{id, severity, state, text, path,
line, commit, by, agent, at, head_line, changed, settled_by, settled_agent,
settled_at, why, only_here}]}`, and `security_left` says what the step still
waits for, left out for nothing. `only_here`, on a finding or a look, says
that it is kept in this clone and not in the board (ADR 0001). A request
from another machine is told none of those, and its `security_left` says
only what the board holds: its merge is refused all the same. `shared` says
that the project's private place has it too, and `findings_place` is that
place, `{name, read_at, word, problem}`: `word` when a person's word alone says
that it is private, `problem` why it could not be read or written the last
time. It is left out without a place, and for another machine.

`waits`, on a finding in the board that nobody published, is a sentence: a
sync holds it back, and from which forges. It is there when a sync sends to
a forge. No forge is asked who reads it, so it is there for a private one
too, and says so. `answer_here` says that a finding is in the board, and
what became of it in this clone alone.

`publish` is what can be published of the findings that wait for a person,
those `only_here`, and those with `waits` or `answer_here`, each and then all of them: `[{finding, question, open, warnings, entries: [{by, at, text,
also}], shown}]`. The words are those of the terminal, `finding` is left out
for all of them, and `open` says that one is not fixed yet. `kept_here`,
`{path, why, says, place, not_sent}`, is in the answer to an action that kept what it
recorded in this clone: the file, each reason, and the reasons as a
sentence; and the private place that has it, or why that place does not.

**The PRs** are read through the forge layer (`forge.Puller`: GitHub's
GraphQL and REST, GitLab's merge requests) on origin's forge, with the
token of the person who writes, and kept by the server for its life
(`app.PullCache`): a read asks the forge again for a branch's PR once its
answer is 5 minutes old, within 10 seconds, and offline the last answer
stands. A sync's end and a fetch or pull of a remote make every answer
stale; `refresh` asks now. The Work page reads the cache, and asks
nothing.

**An action (50)** is `POST` with `If-Match` (the issue's writes
compare-and-swap from it; 412 `stale`), and a body with the fields its
action reads. It answers the read (49) after it, and its `ETag`.

| Action | Body | Writes |
|---|---|---|
| `edit-plan` | `{body, commit}` | writes the plan's text below its front matter, one commit on the issue's branch by the person whose git this is, at the Plan step and before its approval. A branch checked out in a worktree is written through it, and refused while that file has changes there. `commit`, when given, is the one the text was read at: 412 `changed` when the plan moved since. On localhost only |
| `set-criteria` | `{body}`: one criterion a line | writes them as the description's acceptance criteria, `- [ ]` each: in the place of the list there, else under the first `[cycle] criteria` heading. A line that was there keeps its box and its markers; the rest of the text stays |
| `no-criteria` | | accepts the issue without criteria (`intent:criteria=none`): its author's, the spec role's, or anyone's without one |
| `spec-verdict` | `{verdict: approve or request-changes, on: "body@v<n>", body}` | the spec role's verdict on the description's version (`changed` on another); an approval moves the status to `ready`. The author doesn't approve their own |
| `set-risk` | `{risk: low, normal or structural}` | the `risk` field, by the risk role when one holds it |
| `move-ready`, `start`, `to-validation` | | the status to `ready`, the first in-progress, the first validation status, when `actions` has it |
| `approve-plan` | | `plan:approve` at the head; at `ready`, the status to in-progress. Refused with no plan file, and when `actions` does not have it. A structural plan is approved on the forge |
| `return-plan` | `{body}` | the plan sent back: a comment with `plan:return` and `plan:commit` at the head. The status and the step stay. Same rules as `approve-plan`, and the comment is required |
| `ready-for-review` | | the status to in-review, when the signed check results at the head prove it (ADR 0001; `invalid` with the reason when not) |
| `review` | `{state: APPROVE, REQUEST_CHANGES or COMMENT, body}`, or a line comment `{path, line, side: old or new, body}`, or a reply `{reply_to, body}`; `commit` (the head by default; none without a branch) | a comment with `review:*` metadata, `review:pr` the PR's, which the sync mirrors |
| `resolve` | `{comment, resolved}` | `review:resolved` on a thread's first line comment |
| `security-finding` | `{severity: high, medium or low, body, path, line}`; `commit` | a finding of the security step (`security:severity`, `security:path`, `security:line`, `security:commit`). `path` and `line` are optional. Without the step in `[cycle] steps`, this and the next three are `invalid`. It is a comment when every place the board can go to is private, else an entry in this clone (`kept_here`). From another machine, this and the next three are `forbidden` |
| `settle-finding` | `{comment, state: fixed, accepted or open, body}` | what became of a finding (`security:of`, `security:state`, `security:why`). `accepted` needs a reason, is by the `security` role, and a person's as a sign-off is. So is `fixed` on one that has `still`: it confirms it |
| `security-look` | `{body}`; `commit` | the branch looked at for security problems (`security:look`), by the `security` role. `forbidden` to an agent that wrote one of its commits |
| `import-findings` | `{scan, all}`; `commit` (the one the scan names, else the head) | a scanner's results as findings: `scan` is the text of a SARIF 2.1 file, 10 MB at most, and `all` takes what the issue did not change too. Each new one is kept as `security-finding` keeps one, with `security:tool`, `security:rule` and `security:prints` (hashes that name it for the next scan; those kept in the clone are made with its own key, and are not published). A result worse than the finding it matches is a new one. One that an agent marked fixed and the scan still reports, or has as suppressed or as no problem, gets a `security:still` entry, where the finding is: its `still` says so, and a high one holds the merge until a person answers. The answer's `import` has `new`, `known`, `left_out` and `says`, the lines a person reads. `invalid`, with nothing written: a file that does not read, a commit that is not on the branch, more than 100 new findings |
| `publish-findings` | `{shown, comment}` | the findings that wait for a person, marked `security:published`; those kept in this clone are made comments with their author and date: the one `comment` names with its answers, or all. `shown` is the `publish` entry's: when the findings changed since, 409 `changed` and nothing is written. `forbidden` to an agent, from another machine, and without `X-Git-Board-Publish`, which the page's Publish button alone sends: a guard against accidents, not a proof |
| `open-pull` | `{branch}` | a pull request from one of the issue's branches on origin into its base, titled from the issue, `Refs: <number>` |
| `edit-pull` | `{number, title, body}` | one of the issue's PRs' title and description |
| `merge` | `{number, sha}` | merges it with a merge commit if its head is still `sha`. `invalid` while the security step waits for something at `sha` |
| any that writes a comment | `{agent, model}` | the agent that acts for the person: its role (`reviewer`) and its model, kept in the comment (`agent:role`, `agent:model`) and read back as `agent` in the evidence. A malformed one is `invalid`. `approve-plan` by the agent that wrote the plan, and `signoff` or `merge` by an agent for a risk class that `[cycle] agent-signoff` does not name, are `forbidden` |
| `verify` | `{output, commit}` | a run's output, at the head by default (`verify:run`) |
| `check` | `{index}` | one criterion checked (`verify:criterion`), its box ticked in the description |
| `signoff` | `{why}` | the sign-off of the validation status (`signoff:status`), then the next one or the closing status, which closes the issue. Refused (`invalid`) without a run at the head, or once merged on a base declaring checks, without their proof at the merge, unless `why` overrides |
| `send-back` | `{body}` | at Verify, the issue sent back: a comment with `verify:return` (the status it left), then the first in-progress status. By who may sign off, and the comment is required. What was checked, run and signed off before it counts no more, and the criteria checked have their boxes empty again |
| `refresh` | | nothing: the PRs asked of the forge now |
| `update-branch` | | fetches the base from origin and merges it into the issue's branch, never a rebase: in the worktree that has the branch checked out (refused when it has uncommitted changes), else in a temporary one, the branch then moved with a compare-and-swap. Then a plain push. On a conflict the merge is aborted and `invalid` names the reason, then the files one a line. Never the base branch |
| `push-branch` | | a plain push of the issue's branch to origin, never forced: a push that is not a fast-forward is `invalid` with git's reason. The cycle's `ahead` counts the commits here that origin lacks |
| `deliver-plan` | | writes `status: delivered` in the plan's front matter on the issue's own branch, as one commit here, not pushed: in the worktree that has the branch checked out (refused when the plan file has uncommitted changes), else in a temporary one. Refused once the pull request merged, or when the plan is delivered already. Loopback only, as `update-branch` |
| `rerun-check` | `{number, check}` | runs the failed check `check` of the PR again on the forge (GitHub: the failed jobs of its Actions run). The run is the forge's check URL, never the request's. A check that did not fail is `invalid`, and so is a forge that has no rerun |

A step that waits for someone else is `forbidden`, naming them; a step
the issue isn't at, or a wrong value, `invalid`; an unknown action
`not-found`. The forge's refusal (a moved head) is `invalid`, its
failure `internal`.

Not ported: v1's `suggest-risk` (an AI's class: the agents are their
own binary), the tests' run and their log (`run-tests`, signing the
results: `git board verify` and the proof commands).

**The set-up (built, `app/cyclesetup.go`)** is Settings › Cycle's button
and its signers.

| Route | Answers |
|---|---|
| `GET /api/cycle/setup` | `{base, checks, tests, proposed: {source, checks, tests, skipped: [{name, run, why}]}, signers_file, signers: [{name, type, key, namespaces, yours}], you, key_error, findings: {findings, private, asked, counts}, not_on_base}`. `findings` is the private place that this checkout's file names, and `counts` the one in use, from the base branch. `checks` and `tests` are the names the file has. `proposed` is what `lefthook.yml`, the `Makefile` or `package.json` suggest and the file lacks. `you` is this machine's key while it is no signer, `key_error` why it has none. `not_on_base` are the files of the two whose text the base does not have yet |
| `POST /api/cycle/setup` | `{checks, tests, name, no_signer}`: writes the proposed checks and suites of those names (`null`: all of them) and the key, as `name`. A name not proposed is `invalid`. With `findings`, it writes that private place alone (`""`: none), and `findings_private` |
| `POST /api/cycle/signers` | `{name, key}`: adds a public key (`""`: this machine's own) |
| `DELETE /api/cycle/signers?key=` | removes the lines of this key, in base64 |

**The keys (built, `app/signing.go`)** are Settings › Keys: who can sign a
change ([Signed changes](../spec/forge.md#signed-changes)).

| Route | Answers |
|---|---|
| `GET /api/keys` | `{base, file, required, required_here, not_on_base, base_error, keys: [{name, agent, of, type, key, fingerprint, for, before, yours, host, on_base}], name, signs, yours, key_error, silent, hosted}`. `for` is what a key signs: `changes`, `checks`, `releases`. `hosted` says that this server is not the person's computer: it signs nothing |
| `POST /api/keys` | `{name, key}`: lets a public key sign changes (`""`: this computer's own, and you) |
| `PATCH /api/keys` | `{key, until}`: the key counts until that day. `{signs}`: `all`, `decisions` or `none`. `{required}`: `[signing] required` |
| `DELETE /api/keys?key=` | removes the lines of this key, in base64 |

**A passkey.** A page that can ask its person for one sends `X-Git-Board-Passkey`,
its host name, with each write. A decision that needs one then answers `428
passkey`, with `passkey: {id, challenge, what}`, and writes nothing. The page has
the challenge signed (`navigator.credentials.get`), and sends the same request with
`X-Git-Board-Signature`: `{id, auth, client, sig}` as JSON, each but `id` in base64,
the whole in base64. When the issue moved meanwhile, or after five minutes, the
answer is `428` again.

Each write answers the keys after it, and passes the code gate. An event of a
thread has a `seal`, `{state, by, agent, why}`, in a project where somebody can
sign: `state` is `good`, `unlisted`, `bad` or `none`. The cycle's evidence has
`signed`, and `uncounted`: the decisions that do not count, and why.

Each write of the set-up answers the set-up after it, and passes the code gate: it sets a
command that a run executes, or whose results count. `no_checks` in the
cycle's read says `none` or `not-on-base` at Code and Review when the base
declares no check.

**The issue's branches (built, `app/branches.go`)**, with the cycle on or
off.

| Route | Answers |
|---|---|
| `GET /api/issues/{id}/branches` | `{next: {suggested, base, start, command}, branches: [{name, state, turn, here, pushed, ahead, behind, last_commit, pr}], note}`: the branches naming the issue, the last committed first, a branch's copies here and on origin as one. `state` is a word, `turn` whose move it is (`author`, `reviewer`, `machines`, `anyone`; left out when it is over). `pr` is the pull request, read as the cycle's read does |
| `GET /api/worktrees` | `{worktrees, programs}`: the clone's worktrees as `GET /api/home` has them, and its main checkout when an issue has its branch; and the editors and terminals of this computer. Empty for who is not at it |
| `POST /api/worktrees` | `{branch, go}`: as `POST /api/home/worktrees`, in this clone. Loopback only |
| `POST /api/worktrees/open` | `{dir, with}`: as `POST /api/home/start`. Loopback only |
| `GET /api/looks` | `{here, look, own, omarchy, file, wrong}`: the theme that this computer keeps for home and all its boards, `""` when none was chosen, and those of a file, each `{name, ground, ink, main, needs, rail}`. `file` is where the own one is; `wrong` says why one can't be read. `{here: false}` alone for who is at another computer: the choice stays in that browser |
| `PUT /api/looks` | `{look}`: `computer`, one of the six, `own` or `omarchy`. Loopback only | the same |
| `POST /api/issues/{id}/branches` | `{name}` (`""`: the suggested one): makes the branch from `next.start` and pushes it, without a checkout. `201` with the list; `note` says why it is not pushed, when it is not. A name git does not take, one that does not name the issue, or one that exists, is `invalid`. Loopback only |

**The changes (built, `app/cyclediff.go`)** are the Review's diff, read
with git on this machine: no forge, no network. Experimental as the
read.

| Route | Answers |
|---|---|
| `GET /api/issues/{id}/cycle/plan` | `{path, branch, commit, text}`: the plan's Markdown below its front matter, on the issue's branch, and the commit it was read at |
| `GET /api/tests/log/{log}` | `{text, cut}`: what a check's run printed, as its result names it (`result.log`), without its colours. The last 100,000 bytes, `cut` when some came before. 404 when another computer ran it |
| `GET /api/issues/{id}/cycle/changes` | `{branch, base_name, base, head, commit, from, to, files}`: the files the issue's branch changed since it left its base (`base` is the merge base). Each file is `{path, from, status, added, deleted, binary, generated, large, blob}`: `status` is `added`, `changed`, `deleted` or `renamed` (`from` the old path), `generated` is `linguist-generated` in `.gitattributes` at the head, `large` is more than 3,000 lines added and removed. `?commit=<sha>` gives the changes of one commit of the branch alone (`from` its parent), and a commit that is not the branch's is `invalid`. `?since=<sha>`, the commit one of the issue's reviews or security looks read, gives what came after it, without what a merge of the base brought (`not-found` when the branch was written again and the commit is gone). The ETag is `from.to`: `If-None-Match` answers 304. No branch is `not-found` |
| `GET /api/issues/{id}/cycle/changes/file?path=` | `{path, from, hunks, truncated, command}`: one file's diff, each hunk `{header, lines}`, each line `{op, old, new, text}` with `op` one of ` `, `-`, `+`. Cut after 5,000 lines of git's output: `truncated` is then true, and `command` is the `git diff` that prints it whole. `commit` as above. A path the list does not have is `not-found`: no other file is read. A binary file has no hunks |

A range's commits never change, so the server keeps both answers by
`from` and `to`: a second read starts no diff.

The release setup, the overlays' adoption, the checks' setup, the
review, the label sync
with GitHub and lint go under these same nouns when M6 builds them:
`/api/releases/setup` is `[release]` (settings), a review comment is a
comment with `meta`, a diff is the cycle's.

## Change events

`GET /api/events` is one Server-Sent Events stream. A page holds it
open, and reloads what an event names. Each event is a `data:` line of
JSON:

```
retry: 3000

data: {"kind":"issue","id":"a9f3…","version":"5c1e…","by":"k3j2h1"}

: ping
```

| `kind` | When | `id` |
|---|---|---|
| `issue` | an issue was written (a delete too: a tombstone is a version), here or by anyone else (a command, a fetch, a sync) | the issue, with its `version`; none when its ref is gone; `cursor`, the changes' after it (65) |
| `person` | a person was written | the person |
| `cycle` | what this clone keeps of an issue's security step changed (a finding, an answer, a look, a publish). Told only to the pages of this machine: no version of the issue moves | the issue |
| `config` | `.git-board.toml` changed | |
| `config-error` | `.git-board.toml` was edited by hand and does not open: the board keeps the last file that opened, and `error` says why | |
| `me` | who writes, or `board.avatars`, changed | |
| `inbox` | what you read or follow | |
| `sync` | a run started or ended; a remote moved | the run |
| `progress` | a run's step, in `step`; at most every 250 ms, its `tallies` so far | the run; `issue` when it is one issue's |
| `release` | a release job's step, its end, or a write on a record | the tag, when known |

`by` is the `X-Git-Board-Client` of the request that wrote it, when one
did. The server sees every change, whoever made it: a write through the
API is told at once, by the kernel's observer, and the server compares
the datastore's heads every second for the others, which it tells a
second later (an API write lands in the datastore just before its
observer runs: the wait lets the observer tell it, with its `by`).
`.git-board.toml` written by hand is seen the same way: the board opens
again on it, and `config` is told. If it does not open, `config-error` is told, and the board keeps the last file that opened. A write of it through the API (24,
25, 33 to 35) opens the board once and is told once, with its `by`: the
watcher knows the server's own write. A page that falls 64 events behind is dropped: its stream closes,
it reconnects (`retry`) and reloads. A comment line every 25 seconds
keeps proxies from closing the stream.

## Logs

The server writes its logs to stderr, through Go's `log/slog`: one line
an event, as text (`key=value`) or JSON.

| Flag | Variable | Default |
|---|---|---|
| `--log-level debug, info, warn, error` | `GIT_BOARD_LOG_LEVEL` | `info` |
| `--log-format text, json` | `GIT_BOARD_LOG_FORMAT` | `text` |

The flag wins over the variable.

| Level | What |
|---|---|
| `info` | the start: `version`, `board`, `datastore`, `where`, `url`; one line a request: `method`, `path`, `status`, `duration`, `bytes`, and `code` when it failed; a run's start and end |
| `warn` | a request refused by the host or origin checks (`host` or `origin`, `why`); a request slower than a second; a sync's warnings (a conflict, a forge left out, creations held), and a whole sync's step that failed; what a read leaves aside (an entity broken), as the CLI tells it |
| `error` | a request that failed on the server's side (500), with its `code` and message; a run that failed, with its `code` |
| `debug` | a request's query string, redacted; each change event sent; each port tried taken |

A request's line never holds a header, a cookie, a token or a body: the
path is logged without its query. At `debug` the query is logged, every
value whose key holds `token`, `key`, `secret`, `password`, `pass`,
`auth` or `credential` replaced by `REDACTED`. A datastore's URL is
logged without its password, and a forge's error without the
credentials of a URL.

## v1's routes, and where they went

117 routes in v1 (`internal/server/server.go`); 54 in v2: 32 built in
M5, 7 *later* and 14 with their domain in M6 (the GitHub Project's two
built), and the forge-mapping migration (54), ported for v0.12. Five
more came with the web app's settings forms (2026-11-07 and 08): the
tokens (55, 59), init (56), a git remote (57), and the Project named
(58). The board's state (60) came on 2026-11-09.

| v1 | v2 |
|---|---|
| `GET /api/events` | `GET /api/events` |
| `GET /api/repository` | `GET /api/board` |
| `GET /api/datastore` | `GET /api/datastore` |
| `PUT /api/datastore` | `PUT /api/datastore` (*later*) |
| `POST /api/datastore/test` | `PUT /api/datastore?dry_run=1` (*later*) |
| `POST /api/datastore/copy` | `POST /api/datastore/copy` |
| `GET /api/views` | `GET /api/config`: views are `[views]` keys |
| `PUT /api/views/{name}` | `PATCH /api/config` |
| `GET /api/config/fields` | `GET /api/fields` |
| `GET /api/config/labels` | `GET /api/labels` |
| `GET /api/colors` | `GET /api/fields`: each field's `colors` |
| `GET /api/issues` | `GET /api/issues`, paged; `group` dropped: a column is a list |
| `GET /api/facets` | `GET /api/labels?filter=` |
| `GET /api/issues/{id}` | `GET /api/issues/{id}` |
| `PATCH /api/issues/{id}` | `PATCH /api/issues/{id}` |
| `POST /api/issues` | `POST /api/issues` |
| `GET /api/issues/{id}/thread` | `GET /api/issues/{id}`: an issue is its thread |
| `POST /api/issues/{id}/sync` | `POST /api/sync` with `issue` (built) |
| `GET /api/issues/{id}/refs` | `GET /api/issues/{id}/cycle` (*M6*) |
| `GET /api/issues/{id}/branches` | the same (built, `app/branches.go`) |
| `POST /api/issues/{id}/branches` | the same (built) |
| `GET /api/issues/{id}/environments` | `GET /api/issues/{id}/cycle` (built) |
| `GET /api/issues/{id}/pulls` | `GET /api/issues/{id}/cycle` (built) |
| `POST /api/issues/{id}/pulls` | `POST /api/issues/{id}/cycle/open-pull` (built) |
| `POST /api/issues/{id}/pulls/{number}/merge` | `POST /api/issues/{id}/cycle/merge` (built) |
| `PATCH /api/issues/{id}/pulls/{number}` | `POST /api/issues/{id}/cycle/edit-pull` (built) |
| `GET /api/issues/{id}/cycle` | `GET /api/issues/{id}/cycle` (built) |
| `POST /api/issues/{id}/cycle/{action}` | `POST /api/issues/{id}/cycle/{action}` (built) |
| `GET /api/issues/{id}/tests` | `GET /api/issues/{id}/cycle` (*M6*) |
| `POST /api/issues/{id}/tests/run` | `POST /api/issues/{id}/tests/run` (built): `names`, and `red` to run at the commit that added the tests |
| `GET /api/issues/{id}/tests/log/{hash}` | `GET /api/tests/log/{log}` (built) |
| `GET /api/checks/setup` | `GET /api/config`: the checks are a table (*M6*) |
| `POST /api/checks/setup` | `PATCH /api/config` (*M6*) |
| `GET /api/issues/{id}/changes` | `GET /api/issues/{id}/cycle/changes` (built) |
| `GET /api/issues/{id}/changes/file` | `GET /api/issues/{id}/cycle/changes/file` (built) |
| `POST /api/issues/{id}/review` | `POST /api/issues/{id}/cycle/review` (built) |
| `POST /api/issues/{id}/review/{comment}/resolve` | `POST /api/issues/{id}/cycle/resolve` (built) |
| `GET /api/issues/{id}/agent` | dropped: agents move to their own binary (ADR 0006), which calls this API |
| `POST /api/issues/{id}/agent/{action}` | dropped: the same |
| `POST /api/issues/{id}/comments` | `POST /api/issues/{id}/comments`; its `status` is `PATCH` with `comment` |
| `PUT /api/issues/{id}/comments/{comment}` | `PATCH /api/issues/{id}/comments/{comment}` |
| `POST /api/issues/{id}/comments/{comment}/meta` | `PATCH /api/issues/{id}/comments/{comment}` with `meta` (*M6*) |
| `PUT /api/issues/{id}/title` | `PATCH /api/issues/{id}` with `title` |
| `PUT /api/issues/{id}/status` | `PATCH /api/issues/{id}` with `status` |
| `POST /api/issues/{id}/labels` | `PATCH /api/issues/{id}` with `labels` |
| `GET /api/me` | `GET /api/me` |
| `POST /api/me` | `PUT /api/me` |
| `PUT /api/me/view` | dropped: the classic and cycle pages are one in the new web app; `board.view` is the cycle's (*M6*) |
| `PUT /api/me/avatars` | `PUT /api/me` with `avatars` |
| `GET /api/inbox` | `GET /api/inbox` |
| `GET /api/work` | `GET /api/cycle` (`who`): the cycle's rows; its agents dropped, the forges' pending its Sync |
| `POST /api/inbox/seen` | `POST /api/inbox/seen` |
| `GET /api/inbox/follow/{id}` | `GET /api/issues/{id}/follow` |
| `PUT /api/inbox/follow/{id}` | `PUT /api/issues/{id}/follow` |
| `PUT /api/inbox/settings` | `PUT /api/inbox/settings` |
| `GET /api/media` | `GET /api/media` (*M6*) |
| `POST /api/markdown` | `POST /api/markdown` |
| `GET /api/uploads` | `GET /api/uploads` (*M6*) |
| `POST /api/uploads` | `POST /api/uploads` (*M6*) |
| `GET /api/insights` | `GET /api/insights` (*M6*) |
| `GET /api/report` | `GET /api/insights?sprint=` (*M6*) |
| `GET /api/sprints` | `GET /api/fields`: an iteration's `options` and `current` |
| `GET /api/settings` | `GET /api/config`, `GET /api/sync` |
| `GET /api/config` | `GET /api/config` |
| `POST /api/config/check` | `PUT /api/config?dry_run=1` |
| `GET /api/config/docs` | `GET /api/docs/configuration` (*later*) |
| `GET /api/config/model` | `GET /api/config`: `keys` |
| `GET /api/fields/usage` | `GET /api/labels`: each value's count |
| `GET /api/fields/migrate` | `POST /api/fields/{name}/migrate?dry_run=1`: the forge-mapping migration's preview |
| `POST /api/fields/migrate` | `POST /api/fields/{name}/migrate`: the forge-mapping migration (`sync --migrate`), not a renaming of values (that is `set --filter`) |
| `PUT /api/config/section/{section}` | `PATCH /api/config` |
| `PUT /api/config` | `PUT /api/config` |
| `PUT /api/bridges/{name}/sync` | `PATCH /api/forges/{name}` |
| `GET /api/credentials` | `GET /api/forges/credentials` |
| `POST /api/bridges` | `POST /api/forges` |
| `DELETE /api/bridges/{name}` | `DELETE /api/forges/{name}` |
| `GET /api/forges` | `GET /api/sync`: `forges` and `run` |
| `GET /api/forges/docs` | `GET /api/docs/forges` (*later*) |
| `POST /api/forges/sync` | `POST /api/sync` with `scope: forges` |
| `GET /api/remotes` | `GET /api/sync`: `remotes` |
| `POST /api/remotes/{name}/{action}` | `POST /api/remotes/{name}/{action}` |
| `GET /api/numbers` | `GET /api/numbers` |
| `POST /api/numbers/init` | `POST /api/numbers` with `{prefix, start}` |
| `POST /api/numbers/run` | `POST /api/numbers` with `{}` |
| `GET /api/labels` | dropped from the core: GitHub's labels against the fields is `lint`'s, a tool (*M6*); `/api/labels` now counts the board's |
| `POST /api/labels/send` | dropped: the same (*M6*, `lint --create-labels`) |
| `POST /api/labels/adopt` | dropped: the same; adopting a color is `PATCH /api/config` |
| `POST /api/labels/delete` | dropped: the same |
| `GET /api/lint` | dropped: `lint` is a tool (*M6*) |
| `GET /api/worktrees` | dropped: `wtx` moves to its own binary (ADR 0006) |
| `POST /api/worktrees/preview` | dropped: the same |
| `POST /api/worktrees/init` | dropped: the same |
| `GET /api/sync` | `GET /api/github-project`: v1's `/api/sync` was the Project's |
| `POST /api/sync/check` | `POST /api/sync` with `scope: all, dry_run` |
| `POST /api/sync/apply` | `POST /api/sync` with `scope: all`, `only` its side |
| `POST /api/sync/resolve` | `POST /api/github-project/resolve`: `keep` the same, `issue` for `number` |
| `PUT /api/github-project` | the same route, 58: `{owner, number}` |
| `DELETE /api/github-project` | `PATCH /api/config` with `null` |
| `GET /api/start-over` | dropped: nothing to read before the act |
| `POST /api/start-over` | `POST /api/remotes/{name}/start-over`, 75. Its `empty` way empties this clone's board (`git board reset --hard`) |
| `GET /api/sync/all` | `GET /api/sync` |
| `POST /api/sync/all` | `POST /api/sync` with `scope: all` |
| `GET /api/releases` | `GET /api/releases` (*M6*) |
| `GET /api/releases/draft` | `GET /api/releases/next` (*M6*): the tag `next` |
| `POST /api/releases` | `POST /api/releases` (*M6*) |
| `GET /api/releases/job` | `GET /api/releases` (the job in it) and `progress` events (*M6*) |
| `GET /api/releases/setup` | `GET /api/config`: `[release]` |
| `POST /api/releases/setup` | `PATCH /api/config` |
| `GET /api/releases/adopt` | `GET /api/releases`: the proposals in it (*M6*) |
| `POST /api/releases/adopt` | `PATCH /api/releases/{tag}` (*M6*) |
| `GET /api/releases/{tag}` | `GET /api/releases/{tag}` (*M6*) |
| `POST /api/releases/{tag}/promote` | `PATCH /api/releases/{tag}` with `state` (*M6*) |
| `PUT /api/releases/{tag}/notes` | `PATCH /api/releases/{tag}` with `notes` (*M6*) |
| `POST /api/releases/{tag}/comments` | `POST /api/releases/{tag}/comments` (*M6*) |
| `POST /api/releases/{tag}/yank` | `PATCH /api/releases/{tag}` with `state` (*M6*) |
| `POST /api/environments/{env}/deploy` | `POST /api/environments/{env}/deploy` (*M6*) |
| `POST /api/environments/{env}/rollback` | `POST /api/environments/{env}/deploy` with `reason` (*M6*) |

What the table drops, in short:

- **One route per field** (`/title`, `/status`, `/labels`): one `PATCH`.
- **A thread apart from its issue**: an issue's read is its thread.
- **Checks apart from writes** (`/config/check`, `/datastore/test`):
  `dry_run` on the write.
- **Settings forms** (`/config/section`, `/views/{name}`,
  `/github-project`, `/releases/setup`, `/checks/setup`): keys of
  `.git-board.toml`, one `PATCH`.
- **Status pages** (`/settings`, `/forges`, `/remotes`, `/sync/all`):
  one `GET /api/sync`.
- **Agents and `wtx`**: their own binary, a client of this API.
- **Start over**: route 75 takes the remote's board, gives it this
  clone's, or empties this clone's. The field migration stays the CLI's.

## Serving

`git board serve` serves the API and the web app, embedded in the
binary (ADR 0006: `web`'s build, [the web app](web.md)), until
Ctrl-C. A bare `git board` opens the board in the browser: the one
already running for this repository if there is one, else it starts one
here. It listens on `localhost`, port 8080 or the next one free on both
loopback addresses; `--addr` chooses (an address other machines reach
exposes the board and the forges' tokens to them). The running board is
found by `<git dir>/git-board/server.json` (its URL and pid), checked
against the `git_dir` its `/api/board` answers. Another user's server
answers `other-user`: it is not taken for one's own, and its file is left
alone.

The web app is `web/` ([the web app](web.md)); v1's was deleted at the
switch (M7).

## Home

`git board home <folder>` is a server of its own (`surface/http/home.go`,
[the guide](../guide/home.md)), not a board's: it has a few routes, no events
and no cache in the browser. Its page is `/home/`, as `/` may be a board's
on the same port. It listens on loopback addresses alone, and refuses a
request that a proxy forwards.

| Route | Takes | Answers |
|---|---|---|
| `GET /api/home` | `again=1`: read now, however recent the rows | `{folder, waits, news, work, repositories, organizations, on_forges, forge_lists, left, cut, reading, job, yours, anyone}`, the rows as `home ls --json`, but `waits` has the first 200 of yours and of anyone's: `yours` and `anyone` count them all. `on_forges` are rows as `news`, of the forges' own lists, each with its `url`; `forge_lists` says for each host `{host, url, read, problem, others, cut}`. `news` is all that is new; a row that also waits for you has `waits: true`, and is the `new` of its row in `waits`: show it there. A repository without a board whose issues were read on its forge has `issues: true` and counts, and `later` says what of them is not read, as in `organizations` |
| `GET /api/home/icon` | `repository`: a `path` of the list | `{icon}`: its own picture as a `data:` address, `""` for none. `about.icon` of its row says that it has one |
| `GET /api/home/programs` | | `{editors, terminals, editor, terminal, files, why}`: what home knows and finds on this computer, each `{id, name}`, and the person's. `why`: there is none, as over SSH |
| `PUT /api/home/programs` | `{editor, terminal}`: ids of the list, `""` leaves one | the same |
| `GET /api/home/folder` | `folder`: a whole path, or from `~`; without one, the page's own | `{folder, own, new, inside, others}`. `new`: it is not there, and choosing it makes it. `inside`: the repository that it is in, and `others`, up to 3 folders above that |
| `PUT /api/home/folder` | `{folder}` | the same, once the page's home is that folder's. It is kept for the commands of home too. 409 while a job runs |
| `GET /api/home/looks`, `PUT /api/home/looks` | `{look}` | as `GET /api/looks` and `PUT /api/looks` |
| `GET /api/home/settings`, `PUT /api/home/settings` | `{at_login, notifications}`: each true or false; one left out stays | `{at_login: {on, can}, notifications: {on, can}}`: whether home starts with the computer, and says what is new. `can`: it can be changed here |
| `POST /api/home/notifications` | | `{}`, once one is shown, to see whether they come |
| `GET /api/home/logins` | | `{items: [{host, kind, login, source, problem, device}]}`: who you are on each forge of the organizations and the clones, asked now, 10 seconds at most. Neither `login` nor `problem`: no login is found; `device`: it can log in in the browser. Never a token |
| `POST /api/home/logins` | `{host, kind, token}`: `kind` when the host does not say it | `{host, kind, login}`: git's credential helper has the token, for the login that the forge named. One that it refuses is 400 and not kept |
| `POST /api/home/logins/device`, `GET /api/home/logins/device` | `{host, kind}` | as `/api/forges/auth/device`, for a host |
| `POST /api/home/start` | `{repository, dir, with}`: a `path` of the list, one of its worktrees or `""`, and `editor`, `terminal`, `files` or `agent` (the tmux session in that folder) | `{}`, once the program runs. A request names a program of the list, and never a command |
| `POST /api/home/open` | `{repository, issue}`: a `path` of the list, and an issue's whole id or `""` | `{url}`: the board that runs for it, else one started here |
| `POST /api/home/read` | `{issues: [{repository, id, events}]}`: the ids of the events that the page showed, a row's `events` or the issue's own. A row of `on_forges` is given back in the same way. What came since stays new; without `events`, 400 | `{}`. Kept in the user's settings folder (`app/seen.go`), which each board's inbox reads too |
| `GET /api/home/search` | `filter` (ls's grammar, and `repo:<folder>`), `offset`, `limit` (50, at most 200) | `{issues, total, missing, no_board, left, comments}`: the last changed first; `missing` are the repositories not searched, or not all of them, each with its `reason`; `comments` counts the issues whose comments are not read yet |
| `GET /api/home/issue` | `name`: a full address, or `<path>#<number or id>` | the thread, as `show --json`, with its `repository`. `read`: it has no board, and home read the issue on its forge; `branch`: the name that a branch for it gets, by its repository's settings; `later`: its comments are not read yet. In the `html` of its texts a picture is a link, and a link is a whole address |
| `POST /api/home/organizations` | `{name, kind}`: `host/organization`, or its page's address, and `github`, `gitlab` or `forgejo` when the host's name does not say. Then `{name, go: true}`, with the `place` of the job: yes to what it said | `{}`: a job, `look`, then `add`. `go` without a look before is 400 |
| `DELETE /api/home/organizations` | `place`, `go=1`: do it | `{place, folders, kept: [{path, why}], says}`: what it deletes and what stays, or did |
| `POST /api/home/refresh` | `{place}`: an organization, `""` for all | `{}`: a job |
| `POST /api/home/stop` | | `{}`: home stops, and the boards that it opened |
| `PUT /api/home/refresh` | `{alone}` | `{}`: whether the page and the app refresh the organizations by themselves, every 15 minutes. `alone` is in the answer of `GET /api/home` too |
| `DELETE /api/home/refresh` | | `{}`: the job is stopped, or forgotten when it has ended |
| `POST /api/home/sync` | `{place}`: an organization. Then `{place, go: true}`: yes to what it said | `{}`: a job, `check`, whose end has `says` and `syncing`: `{boards, sends: [{repository, lines, details}], failed, left}`; then a job `sync`, which sends what was listed and nothing newer. `go` without a look before is 400 |
| `GET /api/home/copies` | | `{items}`: the forges where a copy can be made, and who you are there, as `GET /api/home/logins` |
| `POST /api/home/copies` | `{host, kind, repositories}`: each a `path` of the list whose code is here | `{}`: a job, `copy`: a private repository on `host` for each, in the person's account, filled at once. With `host` empty it fills the copies that they have. In `GET /api/home`, `copied` of a repository is `{copies, sent_at, problem}`, as the last sync left them |
| `POST /api/home/get` | `{address}`: a repository's in the list | `{}`: a job |
| | `{address, go}`: an organization's | without `go`: `says`, `repositories`, `size` in bytes, `unsaid`, `archived`; with it, a job that gets them all |
| `POST /api/home/clones` | `{address}`: `host/path`, a clone's address or a page's | `{}`: a job, `clone`. The person's own git clones it in `host/path` of the folder |
| `DELETE /api/home/clones` | `repository`: a `path` of the list, `go=1`: do it | `{repository, dir, blocks: [{where, why}], ignored, stays}`. With `blocks`, what is on this computer only or in use, nothing is removed, `go` or not. `ignored` are the files in no commit, which go too; `stays`: its organization lists it |
| `POST /api/home/worktrees` | `{repository, branch, go}` | `{dir, command, terminal}`: what runs, and with `go` it does. `terminal`: the repository's own tool, in the person's terminal; `dir` is empty then |
| `POST /api/home/sends` | `{repository, refs}`: each a `ref` of a look's `blocks`, a branch or a tag | `{}`, once they are on origin. Never forced. `main` marks the main branch |
| `PUT /api/home/kinds` | `{repository, kind}`: `""` for the guess | `{}`. Kept in the person's settings; `about.yours` marks it |
| `POST /api/home/forks` | `{repository, go}` | `{from, to}`: where its fork would be. With `go` a job, `fork`: the fork is made on the forge, and its code comes with the first one as the remote `upstream` |
| `GET /api/home/recipes` | `repository`, `dir`: one of its worktrees or `""` | `{recipes: [{id, what, command, in, from, does}]}`: the commands that the checkout's own files give to `start`, `stop`, `install`, `build` and `test` it. `id` changes with the command and with what a package script does |
| `POST /api/home/recipes` | `{repository, dir, id}` | the recipe, which runs in the person's terminal. A request names one of the list and never a command; one that changed since is 400 |
| `GET /api/home/tidy` | | `{worktrees: [{repository, dir, branch, ignored}]}`: those whose last commit is on origin's main branch, with nothing uncommitted and no tmux pane in them |
| `POST /api/home/tidy` | `{dirs}`: of that list | the same, of those removed. Each is looked at again first |
| `POST /api/home/code` | the secret of the server file, and no session | `{folder, code}`: a code for the address `/home/#/code=<code>`, which works once, for 2 minutes. `&to=<view>` after it names the view to open, as `issue%2F<name>` |
| `POST /api/home/enter` | `{code}` | `{key}`, and a cookie: together a session, in place of the one before |

- Every route but `enter` answers 401 `not-connected` without a session (the
  cookie, and the key in `X-Git-Board-Home`) or the server file's secret
  (`Authorization: Bearer`)
  ([ADR 0010](../adr/0010-access-and-identity.md), section 6).
  A code used twice ends the session.
- Each row of `repositories` has its `level` (`code`, `issues`, `listed`), when it
  `changed`, a clone's `origin`, and `about`: `{kind, text, languages, stack, icon}`, as `home repos
  --json`. It is read after what waits, from the names and the manifests of the
  checkout, or from what the forge says; nothing of the repository is run. The
  `kind` is a guess.
- `search` asks the boards that were read once, and counts the others in
  `left`: the page asks again until none is left.
- `GET /api/home` waits for the list of repositories alone. It answers the rows known
  so far while the rest is read: `reading` is true, and `left` counts the
  repositories in the state `reading`. Rows older than 10 seconds are read
  again.
- `open` needs the `Origin` of home's own page. A repository that is not in
  the list, or is broken, or has no folder, is `not-found`, and an issue of
  one without a board is 400. The board starts with the
  environment that home was started with, and stops when home is told to
  stop.
- The work that asks a forge is a **job**: one at a time (409 `busy`), beside
  the requests. `GET /api/home` has it as `job`: `{kind, place, running,
  doing, done, total, error, adding, says}`, until the next one or a
  `DELETE`. A `look` ends with `adding`, the counts, and `says`, the sentence
  that a person says yes to. What a forge did not answer is no error of the
  job: it is the `problem` of its row in `organizations`.
- `later` of an organization says also why a refresh stopped: home leaves half of
  a forge's limit to the person's syncs, and never waits for one.
- Home sends a forge reads alone, `GET` and git's upload-pack. These routes need the
  `Origin` of home's own page, as they use the person's login.
- A clone that lacks something its forge has, which home showed, gets it from
  home's own copy at `open`, before its board starts. No forge is asked, and
  the name in the clone's `origin` doesn't count: another repository can have
  it by now.
- A refresh takes what it fetched into a board only when the forge's list, read
  again after the fetch, still gives each repository the same name.
- A running home is found by a file in the user's cache
  (`git-board/home/servers/`), which no other user can read, checked against
  the `folder` that `code` answers.

## Library

`git board library` serves many boards (docs/spec/forge.md). Each is this whole
API under `/r/<path>/`, as `/r/lab/maps/api/issues`, for a person whom the forge
shows the project. A project that they may not see and one that does not exist
answer the same 403 `no-project`. Refused there for everyone: deployments, the
GitHub Project, the sync, the remotes, the tokens and the datastore. Its releases
are its tags and their records, to read. A person who sets no field gets 429
`too-fast` for more than 30 writes at once, or then 6 a minute (`--login` too).
These routes are of the server itself, and need the login:

| Route | Query | Answer |
|---|---|---|
| `GET /api/library` | | `{host, me, reading, looking, problem, projects, waits, news}`: `projects` are `{path, about, open, changed, late, broken}`, `waits` and `news` are `{project, id, number, title, status, what, at}`. `reading`: the forge has not said yet which projects there are; `looking`: it is asked now |
| `GET /api/library/search` | `q`, a filter | `{hits, total, missing}`: the 50 that changed last, and the projects that do not read this filter |
| `POST /api/library/look` | | `{}`: the forge is asked now for new projects, at most each 15 seconds |
| `GET /api/library/bare` | | `{projects}`: `{path, about, start}` of those without a board that the person may see; `start`: they push there |
| `POST /api/library/start` | `{project}` | `{}`: it has a board, here and at the forge. 403 for who does not push there |

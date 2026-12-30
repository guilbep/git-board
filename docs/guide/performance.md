---
type: Guide
title: Performance
description: How to measure git-board on a large board, what was measured, and how it stays fast. For developers.
tags: [performance, tests]
---

# Performance

How fast git-board answers on a board of thousands of issues, how to
measure it, and how it stays fast. The numbers below were taken on a
2-CPU Linux machine (Xeon, 2.1 GHz), on boards in git. The design's
targets are in [the design](../rewrite/design.md), section 4.

## A synthetic board

`cmd/boardgen` makes a board as git-board's commands write one
(`tools/boardgen`):

```sh
go run ./cmd/boardgen -n 5000 /tmp/board5k
go run ./cmd/boardgen -n 20000 -seed 7 /tmp/board20k
```

- A git repository at the path, with a `.git-board.toml` (the cycle on),
  `board.me`, and the board in `refs/board/`.
- 25 people (`-people`), each with a GitHub account; issues with fields,
  bodies, comments, edits and status moves, some closed. Each change is
  its own pack, as a command writes it. The same seed makes the same
  board.
- `-forge` gives it a forge, GitHub's `acme/board`, as a `[forges]`
  table: its token is looked for on each read of the board's state, as
  on a team's clone, and nothing is asked of GitHub until a sync (a forge
  found in the remotes would be resolved on GitHub, a call out). The
  timed boards of `make perf` have one.
- For a board in PostgreSQL, copy it there: set `board.datastore` and run
  `git board datastore copy` ([Where the board is kept](datastores.md)).

## Measuring

The Go benchmarks of `surface/cli` and `surface/http` run on
`$GIT_BOARD_BENCH_REPO`, a board `boardgen` made; they skip without one.
The writes add to it: run them on a copy.

```sh
export GIT_BOARD_BENCH_REPO=/tmp/board5k
go test ./surface/cli -run - -bench . -benchtime 5x
go test ./surface/http -run - -bench . -benchtime 20x
```

Add `-cpuprofile cpu.out -memprofile mem.out` and read them with `go tool
pprof -top -cum`. For the command line itself, build the binary outside
the checkout and time it in the board.

## Traces

git-board records what each request, command and sync does as
OpenTelemetry spans, and sends them to Grafana Tempo, when
`OTEL_EXPORTER_OTLP_ENDPOINT` says where (`OTEL_EXPORTER_OTLP_TRACES_ENDPOINT`,
whole, wins; `OTEL_SERVICE_NAME` names the service, `git-board` by
default). Without it nothing is recorded. The spans are the OTLP/JSON
format, sent by the `obs` package with no SDK (ADR 0006).

```sh
make obs-up        # Tempo on :4318 and :3200, Grafana on http://localhost:3001
OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318 git board serve
```

| Span | What |
|---|---|
| `GET /api/issues/{id}`… | a request, by its route; its status, its size |
| `git <command>`, `git credential fill` | a git process: the store's, the app's, the code's |
| `load` | entities read through `git cat-file`, how many |
| `view rows`, `view heads`, `view write` | the view's queries, rows read |
| `GET <host>` | a forge's request: method, path, status; its waits (rate limit, pace) as events |
| `sync run`, `sync <stage>`, `sync issues` | a sync, in the trace of the request that started it |
| `interaction <name>` | a page's act that took over 200 ms (`web/src/interaction.ts`): its requests are its children |
| `git board <command>` | a command, its spans under it |

Every reply says what it cost in a `Server-Timing` header (`app;dur`,
the git processes, loads and view calls, the trace id), so a page's
devtools show it, and a slow request's log line has its counts and trace.

The questions to ask Tempo, from a terminal or an agent:

```sh
# every request or interaction over 200 ms, the last hour
curl -sG localhost:3200/api/search --data-urlencode 'q={resource.service.name="git-board" && duration>200ms}' --data-urlencode limit=50
# one trace, every span
curl -s localhost:3200/api/traces/<trace id>
# the git processes of slow requests
curl -sG localhost:3200/api/search --data-urlencode 'q={resource.service.name="git-board" && name=~"git .*" && duration>50ms}'
```

## Tried, and left

Measured with Lighthouse's mobile run on the 5,000-issue board, each
worse, and reverted; not to try again without a new reason:

- fetching `/api/config` beside the board page's code: largest paint
  2.79 s to 3.08 s (3 runs);
- preloading the opened page's code beside the entry, three ways (3
  runs each, 2026-11-11, the board's largest paint 2.47 s without):
  - its chunks, their CSS and the chunks they share, from a generated
    `route-preload.js`: 2.68 s (they take the first paint's bandwidth);
  - its own chunk alone, from the same file: 2.70 s (the file is a
    round trip of its own, in the head);
  - its own chunk alone, inline, its hash in the CSP: 2.47 to 2.56 s,
    no gain: the entry finds the page's chunk at once, nothing waits on
    it.

## Guarded, then timed

git-board holds its speed two ways: guards that count work, in every
`go test`, and budgets that time it, nightly.

### What's guarded, in every `go test`

The complexity guards run on a board of 500 issues that
`tools/boardgen` makes in a second (the same for a seed: the packs
as commands write them, one `git fast-import`), once per package run,
copied for each test. Each read or write runs with a `store.Counts` in
its context; the git store, the kernel's view and the code's reads
(`code.Counting`) add to it, and nothing is counted without one. A guard
holds each count to a limit far below the board's size, so an N+1 or a
rebuild fails it by hundreds, and a slow runner can't fail it at all.

| Guard (`app/complexity_test.go`) | Holds |
|---|---|
| first `ls` | every entity loaded once, in a few loads and processes |
| `ls`, a field filter, `is:closed`, `assignee:@me`, free text (its index built), facets | no entity, no git object, no process; a few listings and view calls |
| first free-text `ls` | the index built in a few loads |
| `show` | its issue alone: one load, its objects |
| `comment`, `set` | one pack added, one row put, one entity (two for `set`) |
| `ls` after a pull moved one issue | that one loaded and put |
| the Work page: first, again, after a comment | every open thread in one load and a few git processes; then nothing; then that thread |

`surface/http/complexity_test.go` holds the routes the same way:
`/api/issues` (a page, all, a column), `/api/labels`, `/api/fields`,
`/api/people`, `/api/board`, `/api/inbox` read no entity and make a
few view calls each; `/api/issues/{id}` loads one; `/api/cycle` reads
its threads in one load, then nothing.

A guard that fails names the counter, the count, its limit and every
counter of the call. Raise a limit only when the call does a constant
amount more (a new listing), never by the board's size.

### What's timed, `make perf`

`make perf` makes `cmd/boardgen`'s boards of 5,000 and 20,000 issues
once for a seed in `PERF_CACHE` (`~/.cache/git-board/perf`; 20,000 take
three minutes the first time), runs the CLI's and the server's benchmarks
on a copy of each with the cycle on (`PERF_COUNT` runs, 5), and
`tools/perfcheck` compares each median with
`testdata/perf/budgets.txt`: a name (`20k/cli/Ls`), a budget, and
why. It fails when a median is over its budget by more than
`PERF_TOLERANCE` (15%), or when a budgeted benchmark didn't run, and
writes `perf-results/report.md`. It takes about seven minutes.

The report shows the mean and the standard deviation beside each median.
The verdict is the median's, because one slow run does not move it. A
standard deviation over 10% of the mean says that the measure was noisy:
run it again before you believe a failure. To compare two builds, run
them in turn on one machine, ten times each, and compare the means with
their deviations. Times measured hours apart do not compare.

| Benchmarks | |
|---|---|
| `surface/cli` | `Ls`, `LsFields`, `LsText`, `LsFirst` (no view), `LsTextFirst` (no index), `Show`, `Comment`, `Set`, `New` |
| `surface/http` | `ListOpen`, `ListColumn`, `ListAll`, `Facets`, `Thread`, `EventsFanOut` (a comment told to 50 pages), `Insights`, `WorkTeam`, `WorkTeamPage`, `WorkTeamFirst` |
| `web` (`make perf-web`) | `BoardLCP`, `BoardFCP`, `BoardTBT`, `IssueLCP`, `IssueFCP`, `IssueTBT`: Lighthouse's mobile run on the 5k board's page and an issue's, `PERF_WEB_RUNS` (3) each |

The web timings slow the CPU down to act as a low-end phone. A CI runner
is about 2.5 times slower than a laptop before any slowdown, so the same
slowdown gives a much slower phone there. `web/perf/speed.mjs` times a
fixed piece of page work first, and the slowdown is scaled by the result.
A budget then means the same phone on every machine. The measured speed is
in the report as `MachineSpeed` (88 ms on the laptop of the budgets).
The interactions run once before they are timed: a server and a browser that
just started are slower.

A write waits for the disk, and a runner's disk can be several times slower
from one night to the next. After each write the benchmark times plain `git`
writing one object and one ref. Where that took longer than it usually does
(`-git` of `tools/perfcheck`), the write's budget grows by as much, three
times at most, and the report says so. A git-board that gets slower beside a
git that does not still fails.

`PERF_CPU` sets the slowdown by hand, and `PERF_SPEED_REF=0` turns the
scaling off.

The `perf` workflow runs it nightly and on a pull request labelled
`perf`, and keeps `perf-results/` as an artifact; not on every push,
where a shared runner's noise would read as a regression. What a page
asks for, counted rather than timed, is held on every push by
`web/e2e/budget.spec.ts`: each page's API requests, none asked twice,
its files gzipped.

**A budget** moves down when the code gets faster. It moves up only with
the reason in its line (a feature that must cost more, a target found
wrong), in the commit that needs it, never to let a slower commit pass.
Where design.md's target isn't met yet (a first `ls`, a first free-text
`ls`, all 20,000 issues at once, a thread), the budget is what holds
now, and its line names the target.

### A thousand repositories

The Library over 1,000 repositories, 20 of 10,000 issues and 980 of 50
(250,000 issues, of which 94,000 wait), on 4 cores:

| | Before | After |
|---|---|---|
| Today opens | 14.6 s | 0.24 s |
| a start, until all is read | 14 s | 0.8 s |
| a search by a field | 0.4 s | 0.1 s |
| a search of a word that few have | 0.7 s | 0.1 s |
| a search of a word that most issues have | 1.3 s | 0.35 s |
| memory | 3.0 GB | 0.5 GB at the start, 0.7 GB once all boards were opened (1.2 GB for a moment while they are) |

- The page is sent the first 200 issues that wait, and the count of all.
- The very first start reads every issue: 14 to 18 s. The first one of a day, or
  of a new version, did too. It now shows what the last one saved in 0.7 s, and
  reads each repository again behind the page, for about half a minute.
- The index of the texts is made there too. A search of a word waited for it: 22 s
  the first time, 1 s after a start, and now 0.25 s.
- Each board remembers its words, so a search opens the files of the boards
  that have the word (`view/words.go`). They stay open for 30 s.
- A board that nobody reads keeps its issues, and not the rows they were made
  from (`Rest` in `view/view.go`): 170 MB of 1.3 GB. What opening them all left
  behind goes back to the computer at once.

### A board of 10,000 issues

What a person waits for, from the click to the paint, on 4 cores. The aim is
200 ms.

| | Before | After |
|---|---|---|
| Insights' numbers | 900 ms | 40 ms |
| to Work | 510 ms | 90 ms |
| from the table to the board | 224 ms | 175 ms |
| to the inbox, Releases, the settings | | 30 to 85 ms |
| open an issue, filter, rename, comment | | 25 to 75 ms |
| connections of a `git board sync` with nothing new | 7 | 1, and one beside it with the cycle on |
| `git board pull`, nothing new, with no network between | 0.67 s | 0.37 s |
| `git board import --md`, nothing changed | 17 s | 1.9 s |
| `git board export --md`, nothing changed | 2.7 s | 2.0 s |

- Insights keeps each issue's history while the issue stays, and replays it once
  for all the days, not once a day.
- An import first compares each file with what an export would write now, and
  reads only those that differ.
- Work has the questions of a step in one group, and draws 50 rows at a time.

### The first sync from a forge

What git-board itself takes, with a forge that answers at once, on 4 cores. The
forge's own answers come on top.

| Issues, with two comments each | Before | After |
|---|---|---|
| 250 | 9 s | under 1 s |
| 500 | 29 s | |
| 2,000 | | 3.7 s |
| 5,000 | | 9 s |
| 10,000 | | 13 s |
| a sync with nothing new, 5,000 issues | 1.6 s | 0.4 s |

- The records of a sync are one entity. They were written after each issue, and
  the whole entity was read again each time, so twice the issues took over three
  times as long. They are now written for many issues at once: at least 100, and
  so many that it takes a tenth of the time at most. A sync that is killed finds the issues without
  a record by their origin.
- One `git update-ref` stays open and moves the refs, from the third write of a
  process on (`store/git/refs.go`). Each write started one.
- The issues are read together on all cores, not one after the other.

### The first visit of a board on a slow phone

Measured with 10,000 issues, a 4 times slower CPU, 1.6 Mbit/s and 150 ms to the
server, in a browser that has nothing kept (medians of 3):

| | Before | After |
|---|---|---|
| first paint | 2.0 s | 1.7 s |
| the first issue can be read | 9.0 s | 2.5 s |
| an issue pressed at once is open | 9.9 s | 4.2 s |

Lighthouse did not show it: its largest paint is the page's title.

- The page keeps the whole board, a megabyte here, and showed no list before it
  was there. On a first visit it now asks for the first page of its list, then for
  the code of what a press opens, then for the board (`web/src/local/store.ts`,
  `showFirst` and `boardAfter`).
- The code of the issue panel and of the new issue dialog comes after the list
  (`web/src/late.ts`): a browser loads six files at a time, and they held up those
  that the first paint needs.

The Work page, measured the same way: all its rows (0.8 MB, 5,566 of them) were
there before one showed. It now asks for those that it shows (`first=true`), and
for the rest behind them. Its content is there after 3.0 s, not 7.4; on a second
visit after 0.8 s, not 1.3. The other pages take 1.7 to 3.1 s, then 0.5 to 1.4 s.

### The second visit of a board on a slow phone

The board is kept in the browser, so the wait was the phone's own work: 370 ms
to build 100 rows and 125 ms to measure them, with about ten on the screen. On a
phone the table draws a screen of rows now, then 40 more after each paint
(`web/src/windowrows.ts`, `useFirstRows`; a wide screen draws them all, as its
columns would be seen to move), and the kept board is read while the
settings are on their way. Medians, 10,000 issues, the phone above:

| | Before | Now |
|---|---|---|
| The first issues, second visit | 1.03 s | 0.84 s |
| The first issues, first visit | 2.49 s | 2.34 s |

Then the page's code went before `look.js` in the head (`web/vite.config.ts`,
`lookLast`). Chrome asks for nothing written after a script while it waits for
it, in a page that has its CSP in a `<meta>`: a round trip. A first visit shows
something after 1.54 s, not 1.68 s, and the issues after 2.17 s, not 2.33 s.

Tried, and left out:

- the page's code and its settings asked at once by a small script at the very
  start: 0.13 s on a first visit and nothing on a second, for a second way to
  ask everything;
- links in the page to its first page's code: nothing;
- no fonts of our own (76 KB): some 0.05 s, within the noise, as the text shows
  before they come. The page would look otherwise on each system, and the
  header's Settings no longer fits a phone.

Ctrl K's window, the shortcuts, the filter help and the roadmap come after the
first page (`web/src/late.ts`), and Vue's options code is left out: 4 KB less of
JavaScript and 2 KB of styles. It is smaller, not faster: 2.17 s and 2.18 s over
six rounds.
On a computer they come as soon as the browser has nothing else to do, not 2 seconds
later: Ctrl K pressed half a second after the page took 111 ms until one could type, and
takes 72 ms.

### The refresh of an organization

Measured with 200 repositories that have a board, and a forge that answers after
100 ms:

| | Before | After |
|---|---|---|
| nothing new | 7.0 s | 1.9 s |
| nothing new, a forge that answers at once | 2.4 s | 0.5 s |

- Each repository is first asked for the state of its board: one request, 16 at
  a time, on connections that stay open (`app/organizationrefs.go`). It was a git
  with its own connection and two requests, 8 at a time.
- When that state is in the board here already, and nothing moved here since,
  nothing more is done for it (`allTaken` in `home/refresh.go`).
- A forge or a network that this question doesn't work with is asked by git, as
  before.

### The Work page

`GET /api/cycle?who=team` took 71 s on the 20,000-issue board: each
open issue's `Show` (a listing, the counter, the sync records and the
people again for each), a `git grep` for its plan file at the base, and
a branch name the cycle never reads. Now the threads are read at once
(`issues.ThreadsOf`, one load), kept slimmed by version and by what
every thread shows (`issues.ThreadsMark`: the people, the sync records,
the counter), and each row by the viewer and the code's refs; the plan
files are one `git grep` a ref. 20,000 issues, 12,000 open:

| | Before | After |
|---|---|---|
| first request | 71 s | 2.7 s (the server reads it in the background after the index) |
| again, every row (7 MB) | 71 s | 230 ms |
| again, the first page (`limit=100`) | | 190 ms |

### A request, and a page left open

Each request asks whether the board moved: it read git's list of every ref, 2 MB
for 10,000 issues, and made its checksum, each time. Both are kept now while the
file is the same (`store/git/packed.go`, by its date, size and inode; a file of
the last 2 seconds is read each time). Medians of 7 requests on 10,000 issues:

| Request | Before | Now |
|---|---|---|
| `/api/state` | 105 ms | 6 ms |
| `/api/issues?limit=50` | 25 ms | 7 ms |
| `/api/issues/ids` | 20 ms | 7 ms |
| an issue | 15 ms | 4 ms |
| its cycle | 11 ms | 4 ms |
| `/api/inbox` | 32 ms | 15 ms |

While a page is open, the server looks for changes each second. With nothing
new that took 1.3 % of a core, and takes less than 0.1 % now. A board of the Library
lets the list go when it rests, so 1,000 repositories take the memory they took.

### The forges' records

Each thread, follow state and list read the sync entities' records
whole: ~200 ms on a board of a thousand synced issues, for every issue
opened. The server keeps them while the sync entities' heads stay
(`issues.KeptRecords`): a thread reads its issue alone. The complexity
guards' board links every issue to a forge (`boardgen` `Synced`), so a
read of the records again shows as one entity more.

A command is a new process each time, and it keeps nothing in memory.
The records are rows in the view's SQLite, by the sync heads' sum
(`kernel.Records`). `show`, `new` and `delete` read the rows of one
issue. `ls` reads every link in one query, and only when it needs the
links. Three things need them: a filter (free text, `number:`,
`follows:`), a sort by title, and a printed forge field. If only the
printed fields need the links, `ls` reads them after the sort and
`--limit`. The server reads the rows whole one time and keeps them.
The PostgreSQL view keeps no records. Its commands read the sync
entities each time.

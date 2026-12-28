---
type: Architecture Decision Record
title: "ADR 0023: The web page"
description: The page keeps the whole board and filters it itself. Requests are traced and say their cost. Each thing has one place on the page.
tags: [decision, web, performance, design]
---

# ADR 0023: The web page

Built as: [the web app](../rewrite/web.md), [the HTTP API](../rewrite/api.md),
[Performance](../guide/performance.md), [Threads and
versions](../spec/threads.md). The look and the words are in
`.claude/skills/git-board-design`.

## Why

A page that asks the server for every list is slow on thousands of issues, and
does not work without the server. Nobody can fix a slow page when nothing says
where the time goes.

## Decision

### 1. Traces, without the SDK

Requests, git processes, loads, view queries, forge requests, syncs and slow
acts on a page are OpenTelemetry spans, sent as OTLP/JSON by `obs` when
`OTEL_EXPORTER_OTLP_ENDPOINT` is set. There is no sampling and there are no
metrics. Every reply says its cost in `Server-Timing`.

### 2. Vue on plain Vite

No component framework: dialogs are the browser's own `<dialog>`. The page is
one app inside the binary.

### 3. The page keeps the board

- The server gives a snapshot with its stamp, then the changes since a cursor.
- The page answers the common filter terms from its copy
  (`web/src/local/query.ts`) and asks the server the same in the background.
  The server's answer wins, and the browser tests fail on a difference.
- Free text, `involves:`, dates, `@me` and sprints are the server's alone.
- A write shows before the answer, and goes back when the server refuses it.
- Every write names the version that it read. On a newer one, the page asks:
  reload or overwrite.
- Without the server, the page still shows the last board, to read. The page
  of a hosted board keeps nothing in the browser.

### 4. Acts are named and held

Each act of a person is in `web/e2e/interactions.ts`: whether it shows at
once, how many requests it may make, and its budget in
`testdata/perf/budgets.txt`. The aim is 100 ms when the page answers and 200
ms when it needs the server, on a slow phone.

### 5. Each thing has one place

- One home for each thing, and links to it. A page does not copy another
  page's text or button.
- A wait shows on its source: a hold in the status, a count of unsent changes
  on the forge's icon, a branch's state on its chip. There is no block that
  lists the waits.
- One value has one editor, opened from the value. No input takes the focus by
  itself.
- A branch's colour says whose move it is: red the author, yellow a reviewer,
  blue the machines, green anyone.
- Labels are picked from the project's list, never typed. Without a list there
  is nothing to pick.
- A field, and where it lives on each forge, are edited in one form and saved
  in one write.
- The page never tells a person to run a command when a button can do it. A
  disabled control says why.
- One issue has one page. The cycle is a box on it, not a second page.

### 6. An inbox, and no email

git-board sends no email. The inbox shows what happened on the issues that a
person follows, and opening an issue clears it. A person follows an issue when
they wrote it, comment, are named by a field or are mentioned. *Unfollow*
mutes the issue, but not what is addressed to the person. The rules are filter
terms too (`involves:`, `follows:@me`).

### 7. A clone shows its board

The first open of a clone with no board pulls origin's and says so. A board
with work of its own is never pulled in silence: the page fetches origin when
it opens, at most once in 5 minutes, and the header says what waits.

## What it costs

- The whole board is in the page's memory. That is fine to about 50,000
  issues.
- The common filter terms are written twice. A change in
  `domain/issues/filter.go` also changes `web/src/local/query.ts`.

## Rejected

- **Email for each event:** the forge sends it already, a local program has no
  sender, and people filter it away.
- **Pages rendered by the server, or by Node:** a second renderer, or a second
  server beside the binary.
- **A binary format for the snapshot:** the browser's JSON parser is faster
  than a decoder sent to it.
- **OpenTelemetry's SDK:** many dependencies for a small part of it.

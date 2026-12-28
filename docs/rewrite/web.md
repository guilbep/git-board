---
type: Architecture
title: The web app
description: How the web app is built - one typed client, lists that come in pages, a kept board, settings as keys of the file, and its tests.
tags: [architecture, web]
---

# The web app

`web/` is Vue on Vite, embedded in the binary. Its decisions are in [ADR
0023](../adr/0023-web-page.md), and its API in [the HTTP API](api.md). To work
on it:
[web/README.md](https://github.com/guilbep/git-board/blob/main/web/README.md).

## One client

`web/src/api` is the one typed client, a module for each part of the API. No
component calls `fetch()`.

- **One error shape.** Every refusal is `{code, message, field}`. A page tests
  the code, never the message.
- **Every write names the version that it read** (`If-Match`). A 412 `stale`
  writes nothing. The page keeps the write and asks: **Reload**, or
  **Overwrite**.
- **One stream of changes.** `GET /api/events` tells every write, the page's
  own and anyone else's. A page that falls behind connects again and reloads.
  A run's steps come as `progress` events.

## The board

- The page keeps the board that it read (`web/src/local`), and asks for the
  changes since. ADR 0023 says which filters it answers itself.
- What the server answers comes in pages of 100 (`boardlists.ts`). Grouped,
  each lane is a list of its own, 40 cards at first.
- A table of more than 300 loaded rows renders those on the screen and one
  screen around them (`windowrows.ts`).
- The filters panel counts with `GET /api/labels`, and asks only what it
  shows.

## Settings

- The page parses the file's text into the forms (`configparse.ts`).
- A form saves its section as keys of `PATCH /api/config` (`sectionpatch.ts`),
  so a key that the form does not show stays.
- The file's editor checks the TOML in the page, then asks the server for a
  dry run.
- The page never keeps a token: *Add a forge* sends it once, and the server
  gives it to git's credential helper.
- The reference beside the forms is the guide's text, built into the page:
  `docs/guide/configuration.md` and `docs/guide/forges.md`. Each `##` heading
  there is a section here, found by its first word (`web/src/api/texts.ts`).

## Tests

- `npm test` (`make web-check`): the pure modules, with Node's runner. There
  is no DOM, so a fix in CSS alone is seen by the browser tests or by eye.
- `make web-e2e`: browser tests on `git board serve`, over a git board with a
  fake GitHub and a Markdown board with a fake S3 (`web/e2e/serve.mjs`).

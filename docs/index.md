---
okf_version: "0.3"
title: git-board
description: The user guide, the reference, the data format, the architecture and the decisions of git-board.
license: MIT
---

# git-board

git-board is a board for a repository's issues: tables, a kanban, sprints,
insights and releases. The issues live in the repository, under `refs/board/`.
They travel with git like the code, and work offline. GitHub, GitLab and a
GitHub Project are mirrors, for the people who work there. The issues are
yours: independent of any forge, with every change kept, in the store that you
choose.

# Guide

* [Start](guide/start.md) - install, make a board, say who you are, write the
  first issue, open the web page
* [Every day](guide/everyday.md) - fields, statuses, filters, comments, many
  issues at once
* [Forges](guide/forges.md) - the sync with GitHub, GitLab and a GitHub
  Project, and the tokens
* [In a team](guide/team.md) - share the board, number the issues, know who is
  who
* [Signing](guide/configuration.md#signing) - prove who made a change, with a
  key or a passkey
* [Where the board is kept](guide/datastores.md) - git, PostgreSQL, Markdown
  files or the forges alone, and how to leave
* [Home](guide/home.md) - one page for all your repositories
* [Beside GitHub and GitLab](guide/compare.md) - every feature, who has it, and what works offline
* [On a domain, with Helm](guide/deploy.md) - a board behind a login, on a
  Kubernetes cluster
* [Questions](guide/questions.md) - what git-board says when something goes
  wrong

# Reference

* [Commands](guide/cli.md) - every issue command, its flags, JSON output and
  exit codes, and coming from `gh` or `glab`
* [Configuration](guide/configuration.md) - every table and key of
  `.git-board.toml`
* [The file's schema version](guide/config-schema.md) - upgrade and downgrade
  `.git-board.toml`

# Spec

The pages state the format; the code implements it. In the examples, pack
hashes and the ids made from them are made up. Times are Unix seconds. The
format is not git-bug's, on purpose: git-bug never reads `refs/board/`.

* [Where it goes: a forge in your clone](spec/forge.md) - the direction, and
  what is built
* [How the data flows](spec/data-flow.md) - the layers, and the path of a read
  and a write
* [Data model](spec/data-model.md) - entities, operations and their ids
* [Storage](spec/storage.md) - refs, commits, packs, the clock, merges, fetch
  and push
* [Other datastores and the counter](spec/datastores.md) - PostgreSQL,
  Markdown files, the project numbers
* [Queries and search](spec/queries.md) - the local index, filters, change
  events
* [Sync](spec/sync.md) - how an issue stays the same on the board and on each
  forge
* [What GitHub, GitLab and Forgejo need](spec/forges.md) - each forge's API, as the
  adapters use it
* [Where a value lives](spec/places.md) - one truth, many mirrors, and the
  test of each rule
* [Threads and versions](spec/threads.md) - steps, threads and verdicts on
  comments
* [What each surface does](spec/surfaces.md) - the web page, the command line
  and the terminal UI
* [Proof notes](spec/proof.md) - the signed result of a check

# Architecture

* [The architecture](rewrite/design.md) - the packages, the paths, the error
  classes, the speed targets
* [The HTTP API](rewrite/api.md) - every route
* [The web app](rewrite/web.md) - how the page is built
* [The golden boards](rewrite/compat.md) - what git-board must still read and
  print
* [Performance](guide/performance.md) - how to measure

# Decisions

* [The decisions](adr/index.md) - nine records: what holds today, why, and
  what was rejected
* [Related work](related-work.md) - other tools, and what git-board takes from
  each

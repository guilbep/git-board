---
type: Guide
title: Questions
description: What git-board says when something goes wrong, and what to do.
tags: [guide, help]
---

# Questions

## "choose who you write as first"

Run `git board me --new` (you, from git's `user.name` and `user.email`), or
`git board me <id>` to write as someone on the board (`git board me --ls`).
The web page asks the same in Settings › You.

## What `@me` means

The person that you write as: their login on a forge when they have an
account, else their name. On a board that never synced with a forge,
`assignee=+@me` writes `assignee:Ada Lovelace`, and `assignee:@me` finds it
before and after you have an account. `--me <login>` or `GIT_BOARD_ME` says
who you are instead.

## `set` refuses a value

The value is not in the field's options in `.git-board.toml`, and nothing was
written (exit code 2). Check the spelling, add the option in Settings ›
Fields, or pass `--force`.

## An edit was made meanwhile

Someone changed the same comment or description since you started (exit code
5). Your text is in the file that the error names. Run the command again on
the new text.

## My teammate does not see my issues

Issues go with `git board push` or `git board sync`, not with `git push`. Your
teammate then runs `git board pull`. On the web page, the header says what
waits.

## The sync wants to create many issues

Run `git board sync --check`, read what it would do, then `git board sync
--allow-create`.

## Where are the cycle, the Work page and the agents?

The cycle and its Work page are
[experimental](configuration.md#experimental-features), and off by default.
The agents are a program of their own
([Worktrees](configuration.md#worktrees)).

## A list is wrong, or slow the first time

Lists read a cache, `.git/board/v2/view.db`. git-board builds it again when it
is missing, so you can delete it.

## Another user of the computer

See [Who the board answers](cli.md#who-the-board-answers).

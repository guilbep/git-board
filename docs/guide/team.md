---
type: Guide
title: In a team
description: Share the board through git, mirror it on GitHub or GitLab, number the issues, and know who is who.
tags: [guide, team, sync]
---

# In a team

## Share the board with git

The board is in the repository, under `refs/board/`. It goes through your
remote, `origin`, with commands of its own, so a `git push` of your code does
not push issues:

```sh
git board pull            # fetch origin's board and merge it into yours
git board push            # send yours
git board fetch           # just look: what origin has that you don't
git board sync            # all of it: pull, the forges, push
```

When two people change the same issue offline, both changes stay: they merge
in the same order on every clone. Of two edits of one field, one wins on every
clone, and `git board log` shows both.

Who can push to the repository can write the board. To make each decision
provable, use [signatures](configuration.md#signing).

## Mirror it on GitHub or GitLab

A forge is a mirror for the people who work there. `git board sync` brings
their changes in and sends yours out.

- **No setting is needed** when `origin` is on GitHub or GitLab.
- **It needs your login** at the forge: `gh auth login`, git's credential
  helper, or a token ([Tokens](forges.md#tokens)).
- **It asks before it sends.** It says what goes where, and who can read it
  there. A script adds `--yes`.
- **Look first:** `git board sync --check` writes nothing. A first sync that
  would create issues on a forge waits for `git board sync --allow-create`.
- **It stays current by itself:** an open page reads the forge every 15
  minutes, and sends nothing. The Issues page says when it last did.
- **Everyone can sync.** Five people who each read the same new issue on their
  own computer have one issue. For that, all of them need a git-board after
  0.21.1: an older one can't read such an issue, and shows the others.
- **One issue at a time:** the forge icons in an issue's bar have *Send now*
  and *Refresh*.

A board can sync with GitHub and GitLab together: an issue made on one reaches
the other through the board. So a team can move from one forge to another
without a fixed day. [Forges](forges.md) has the details, a backup on a second
forge, and the first sync of a large project. A team that uses a GitHub
Project can sync its fields too ([Configuration › GitHub
Project](configuration.md#github-project)).

## Give the issues numbers

```sh
git board numbers init --prefix CO2 --start 3052   # once, for everyone
git board numbers                                  # number what origin has without one
```

Each issue then has `CO2-3075`, the same on every forge and in branches.
Settings › Numbers does the same. Choose the prefix and the start with
[Configuration › Numbers](configuration.md#numbers).

## Who is who

A sync makes a person for each forge account that it meets, and signs what it
pulls with that person. `git board me --ls` lists everyone, and `git board me
<id>` makes you write as one of them. When someone is there twice, Settings ›
People joins the two ([Configuration › People](configuration.md#people)).

## Colleagues without a clone

They work on the forge, or on [a board on a domain](deploy.md) with a login.
Or the team keeps the board in [PostgreSQL](datastores.md#postgresql).

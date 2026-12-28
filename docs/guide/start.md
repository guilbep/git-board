---
type: Guide
title: Start
description: Install git-board, make a board in your repository, say who you are, write the first issue, and open the web page.
tags: [guide, install]
---

# Start

## In short

```sh
curl -fsSL https://raw.githubusercontent.com/guilbep/git-board/main/install.sh | sh
cd your-repository
git board init             # the board's settings, from your forge's labels when it has one
git board me --new         # who you are, from git's user.name and user.email
git board new "Login fails on Safari"
git board                  # the board, in your browser
```

To see all your repositories on one page: `git board home ~/code`. To send the
issues to the others: `git board sync` ([In a team](team.md)). The rest of this
page says the same, step by step.

## Install

git-board is one binary: the command line, a terminal UI, a web server and its
web app. Installed as `git-board` on your `PATH`, git also runs it as `git
board`.

On Linux or macOS, run:

```sh
curl -fsSL https://raw.githubusercontent.com/guilbep/git-board/main/install.sh | sh
```

The script needs `curl` or `wget`, and `sha256sum` or `shasum`. It downloads
the latest release's archive for your system, checks its SHA-256 sum, and puts
`git-board` in `~/.local/bin`. If that directory is not on your `PATH`, the
script says so and gives the line to add. If the download fails or the sum is
wrong, it installs nothing. To pick the version or the directory:

```sh
curl -fsSL https://raw.githubusercontent.com/guilbep/git-board/main/install.sh | sh -s -- -v v0.14.2 -d ~/bin
```

On Windows, download the `.zip` from the [releases
page](https://github.com/guilbep/git-board/releases).

## A board in your repository

```sh
cd your-repository
git board init
```

`init` writes `.git-board.toml` at the root of the repository: the fields, a
few views, and a comment on each key. When `origin` is on GitHub or GitLab, it
starts from the forge's labels ([A new
board](configuration.md#a-new-board-its-forge-then-a-template)). Commit it.
You can also start without it: every `name:value` label is a field anyway.

A clone of a repository that has a board needs no `init`: the first `git
board` or `git board ls` pulls the board of `origin`.

## Who you are

Every change carries who made it. Say who you are once for each clone:

```sh
git board me --new             # a person named as git's user.name, user.email
git board me                   # who you write as now
git board me --ls              # everyone on the board
git board me 14c21d8d          # write as someone already there
```

The answer is kept in this clone's git config (`board.me`). After a sync with
a forge, the board has a person for your account there: write as that one.

## The first issue

```sh
git board new "Login fails on Safari" prio=p1 -b "Steps: open the login page on Safari 17."
git board new -e                          # write the title and description in your $EDITOR
git board ls                              # the open issues
git board show 624a                       # one issue: fields, description, comments
```

`new` prints the new issue's id. Any unique start of an id names the issue
(`624a`), and so does a forge's number (`"#12"`) or a project number
(`CO2-3075`).

## The web page

```sh
git board
```

This opens the board in your browser, and starts a server on port 8080 or the
next free one. Each repository gets its own. [Who it
answers](cli.md#who-the-board-answers) says who can reach it.

- **Issues**: a table, a board by any field, or a roadmap. The Filter box
  takes the words of the command line.
- **An issue** opens in a side panel: its fields, the description, the
  comments and every change, in order.
- **Insights**: flow, lead time and sprint reports.
- **Inbox**: what changed in the issues that you are in or follow.
- **Settings**: fields, labels, views, sprints, forges, where the board is
  kept, and who you are.

`git board tui` is the same board in the terminal.

The browser can install the page as an app: **Install git-board** in the
address bar of Chrome or Edge, **File › Add to Dock** in Safari on a Mac.
Without the server, the page still shows the last board that it read, from the
second time that you open it. You can read it, and not change it. A list that
only the server can answer (free text, a date) says so.

## More on the installation

From a clone:

```sh
git clone https://github.com/guilbep/git-board.git
cd git-board
make install-latest          # the latest release's binary, checksum checked (needs gh)
# or
make install                 # build it here: needs Go and Node 22.12+
git-board --version
```

### What it needs

`git` on the `PATH` is all for issues, the web page, the views, and Markdown
export and import. A sync needs a login for each forge ([Forges ›
Tokens](forges.md#tokens)). Some features need more:

| Feature | Needs |
| --- | --- |
| GitHub Projects (`git board project`) | the GitHub token with the `read:project` scope, `project` to write |
| A board kept in PostgreSQL | a PostgreSQL database, tested with 16 ([Where the board is kept](datastores.md#postgresql)) |
| Attachments in comments | an S3 bucket ([Configuration › Attachments](configuration.md#attachments)) |
| The development cycle | [Configuration › Experimental features](configuration.md#experimental-features) |
| Coding agents, each in its worktree | `git-board-agents` and [wtx](https://github.com/EPFL-ENAC/wtx) ([Configuration › Worktrees](configuration.md#worktrees)) |

### Shell completion

```sh
git-board completion zsh > "${fpath[1]}/_git-board"   # zsh
git-board completion bash > /etc/bash_completion.d/git-board
git-board completion fish > ~/.config/fish/completions/git-board.fish
```

## Next

- [Every day](everyday.md): fields, statuses, filters and comments.
- [In a team](team.md): share the board, with or without a forge.

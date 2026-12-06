# Install

git-board is one binary: the command line, a terminal UI, a web server and
its web app inside. Installed as `git-board` on your `PATH`, git also runs
it as `git board`.

## With the install script

On Linux or macOS, run:

```sh
curl -fsSL https://raw.githubusercontent.com/guilbep/git-board/main/install.sh | sh
```

The script needs `curl` or `wget`, and `sha256sum` or `shasum`. It finds
your system and your architecture. It downloads the latest release's
archive and its `checksums.txt` from GitHub. It checks the archive's
SHA-256 sum, then puts `git-board` in `~/.local/bin`. If that directory is
not on your `PATH`, the script says so and gives the line to add.

To pick the version or the directory, give options after `sh -s --`:

```sh
curl -fsSL https://raw.githubusercontent.com/guilbep/git-board/main/install.sh | sh -s -- -v v0.14.2 -d ~/bin
```

If the download fails or the sum is wrong, the script stops and installs
nothing. On Windows, download the `.zip` from the
[releases page](https://github.com/guilbep/git-board/releases).

## From a clone

```sh
git clone https://github.com/guilbep/git-board.git
cd git-board
make install-latest          # the latest release's binary, checksum checked (needs gh)
# or
make install                 # build it here: needs Go 1.26+ and Node 22.12+
git-board --version
```

`make install` builds the web app first, as its pages are embedded in the
binary. `make` alone lists every target.

## What it needs

- **git**, on the `PATH`. That's all for issues, the web UI, the views,
  the sync with GitHub and GitLab, and Markdown export and import.
- **A token** for each forge you sync with, kept by git's credential
  helper or in `GITHUB_TOKEN` / `GITLAB_TOKEN`: see
  [Working as a team › Forges](together.md#forges).

Some features need more, and only those features:

| Feature | Needs |
| --- | --- |
| GitHub Projects (`git board project`) | the GitHub forge's token with the `read:project` scope, `project` to write ([Forges › Tokens](../guide/forges.md#tokens)) |
| A board kept in PostgreSQL | a PostgreSQL database, tested with 16 ([Owning your issues](ownership.md#where-the-board-is-kept)) |
| Attachments in comments | an S3 bucket, set where the server runs ([Configuration › Attachments](../guide/configuration.md)) |
| The experimental cycle | see [Configuration › Experimental features](../guide/configuration.md#experimental-features) |
| Coding agents, each in its worktree | `git-board-agents` and [wtx](https://github.com/EPFL-ENAC/wtx): see [Configuration › Worktrees](../guide/configuration.md#worktrees) |

## The web UI as an app

The browser can install the web UI as an app, with its own window and
icon. In Chrome or Edge, use **Install git-board** in the address bar.
In Safari on a Mac, use **File › Add to Dock**.

Without the server, the page still shows the last board it read. This
works from the second time you open the page. Without the server, you
can read but not change the board. A list that only the server can
answer (free text, a date, a sort by a field) says that it needs the
server.

A phone cannot reach the server yet. The server answers on this
computer only.

## Shell completion

```sh
git-board completion zsh > "${fpath[1]}/_git-board"   # zsh
git-board completion bash > /etc/bash_completion.d/git-board
git-board completion fish > ~/.config/fish/completions/git-board.fish
```

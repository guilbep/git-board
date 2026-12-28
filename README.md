# git-board

Issues, fields, sprints and views kept in git, next to your code: a board
for a repository's issues, as a GitHub Project is, synced with GitHub and
GitLab. Your issues are yours: independent of any forge, every change kept.

**Documentation: <https://guilbep.github.io/git-board/>**. Start with
[Start](docs/guide/start.md); the same pages are in [docs/](docs/index.md).

## What it is

- **Issues in the repository.** Each issue is a log of operations under
  `refs/board/`: it travels with `git push` and `git pull`, works offline,
  and needs no server. A board can also be kept in PostgreSQL or in a
  folder of Markdown files ([Where the board is kept](docs/guide/datastores.md)).
- **Fields are labels.** A field's value is a namespaced label
  (`status:ready`, `prio:p1`, `sprint:delivery`), so it merges like any
  other operation, and every `ns:value` label is a field without
  configuring it.
- **Configuration as code.** Fields, sprints, saved views, roles, forges
  and releases are a committed `.git-board.toml`, reviewed and diffed like
  the rest of the repository ([Configuration](docs/guide/configuration.md)).
- **The forges are mirrors.** `git board sync` pulls from GitHub and
  GitLab and sends to them, found from `origin` with no configuration
  ([Forges](docs/guide/forges.md)). A GitHub Project's fields sync with the
  labels too.
- **One binary.** The command line, a terminal UI, and a local web server
  with the web app inside: tables, boards, a roadmap, the inbox, insights,
  releases and Settings.
- **One page over many repositories.** `git board home ~/git` shows what
  waits for you in all of them, as a page or as an app with an icon
  ([Home](docs/guide/home.md)).
- **On a domain.** A Helm chart puts a board behind your login
  ([On a domain, with Helm](docs/guide/deploy.md)).

A repository whose issues are still git-bug's migrates with git-board v0.11
first ([Leaving git-bug](docs/guide/forges.md#leaving-git-bug)).

## Install

On Linux or macOS, install the latest release's binary, its checksum checked:

```bash
curl -fsSL https://raw.githubusercontent.com/guilbep/git-board/main/install.sh | sh
```

It needs `git` on the `PATH`. Git then runs `git-board` as `git board`. Windows,
a build from a clone and what some features need are in
[Start](docs/guide/start.md#install).

## Quick start

```bash
cd your-repository
git board init                       # a .git-board.toml: fields, views, comments on each key
git board me --new                   # who you write as, from git's user.name and user.email
git board new "Login fails on Safari" prio=p1 -b "Steps: ..."
git board ls                         # the open issues
git board ls "assignee:@me is:open" --sort "prio asc"
git board show 624a                  # one issue: its fields, description and comments
git board set 624a status=ready assignee=+@me
git board comment 624a -b "Fixed in 4e5f6a7"
git board close 624a
git board                            # the same board in your browser
git board sync --check               # what a sync with origin and the forges would do
git board sync
```

Any unique start of an id names an issue, and so do a forge number
(`#12`) and a project number (`CO2-3075`). Every command, its flags, its
`--json` output and its exit codes, with a table for those coming from
`gh` and `glab`: [Issues from the command line](docs/guide/cli.md).

## Contributing

Setup, the layout of the module, the make targets and the conventions are
in [CONTRIBUTING.md](CONTRIBUTING.md). How it is built is in [the
architecture](docs/rewrite/design.md), and why in [the
decisions](docs/adr/index.md).

## Related work

git-board started on [git-bug](https://github.com/git-bug/git-bug), and its core
keeps git-bug's model: issues as operation logs in git refs, ordered by a Lamport
clock. [Related work](docs/related-work.md) compares git-board with it and with
other tools, and says what git-board takes from each.

## License

git-board is under the MIT License, the text in [LICENSE](LICENSE).

---
type: Specification
title: Where a value lives
description: Which side is the truth for each value, the agreement that makes a mirror safe, and the tests that prove each rule.
tags: [spec, sync]
---

# Where a value lives

The board is the one truth. Each forge and the GitHub Project is a
mirror of it: a copy of some of its values, on GitHub or GitLab. Every
write a mirror accepts ends in a recorded agreement, the value both
sides last held. This page says where each value lives, and what
happens when you switch a mirror on, off, or round. Each case names the
test that proves it. [Sync](sync.md) gives the run's rules, [Forges](forges.md)
what each forge needs, [Datastores](datastores.md) where the board is kept.

## The board and its mirrors

```
                     the board: issues, people, fields as ns:value
                     labels, in one datastore (board.datastore)
                          |
         ┌────────────────┼────────────────┐
     a GitHub forge    a GitLab forge    the GitHub Project
     its issues        its issues        its columns
```

- **The board's value is the truth.** A field's value is a label in the
  board (`status:ready`, ADR 0002). A pull writes a mirror's value into
  the board, and from then on the board holds it as its own. A mirror
  can be where a change starts; it is never the truth.
- **The board is your clone's.** Two clones meet through git (origin, a
  fetch, a push), not through a forge. Three repositories that share one
  forge have three boards; the forge is where they meet.
- **The datastores are homes, not levels.** git, PostgreSQL and Markdown
  hold the same board; a clone has one. The forge-only datastore is the
  exception: a board kept only as the forges' copy, with no store of its
  own (ADR 0002, section 4).
- **The mirrors are peers, not levels.** A forge and the Project each
  compare the board with themselves, never with each other. GitLab has
  no Project, so a field the Project holds on GitHub is a label on
  GitLab. One `git board sync` runs git pull, the forges, the Project,
  then git push.

## The three decisions

Where a value is follows from three decisions, and from nothing else.

| Decision | Where it is written | When it is not written |
|---|---|---|
| Where the board is kept | `board.datastore`, in the clone's git config (it can hold a password, so never in `.git-board.toml`) | git |
| Which forges, and which way | `[forges.<name>]` tables in `.git-board.toml`, with `way = "push"`, `"pull"` or `"both"` | the projects `origin` names, both ways |
| Where each field lives | `[forges.<name>.fields.<field>]` mappings, and `[github-project] fields` for the Project | the field type's default on that forge; for the Project, the default seven |

- **Which forges.** With no table, the forges are the projects `origin`
  names. Writing one table turns that off. A forge found this way never
  starts creating issues silently: a first sync with a forge, or 50
  creations or more, waits for consent (`--allow-create`, the Sync
  page's checkbox).
- **Which way.** `both` pulls and pushes. `pull` makes a read-only
  mirror: the run reads it, and writes nothing there. `push` makes a
  backup: the run writes to it, and pulls nothing; an edit made there is
  put back to the board's value at the next run, and counted.
- **Where a field lives.** On a forge, a field's home is its mapping's
  `to`, else its type's default: a label, the due date on GitLab, the
  assignees, none for an issue field on GitHub, the milestone. On GitHub with a
  Project, the fields `[github-project] fields` names live in the
  Project's columns, not in labels. `project configure` and the Project
  page write that list with the Project. A table without it holds the
  default seven (`status`, `prio`, `mod`, `est`, `sprint`, `moscow`,
  `milestone`), and the Project page says the file does not state them
  yet. Settings › Fields shows the resolved home of each field on each
  forge.

## The agreement, and the two conflict rules

For each field, a run compares three values: the board's, the mirror's,
and the agreement. On a forge, the agreement is a `seen` record in the
forge's sync entity ([Last seen](sync.md#last-seen)); on the Project, it
is the issue's `git-board:<owner>/<number>:<field>` metadata.

- Neither side changed: nothing moves.
- One side changed: that side's value goes to the other.
- Both changed, differently, on a **forge**: the later change wins, the
  forge's at the same second. A forge's change is already public.
- Both changed, differently, on the **Project**: the field is held on
  both sides, named on the Conflicts page, until a person keeps one side
  (`git board project resolve`, or the page's buttons). The Project
  never wins by itself.
- Labels are sets, compared label by label, so two sides that add
  different labels both keep theirs.
- An accepted write is recorded at once, so a run that stops loses
  nothing and never writes the same change twice
  ([Crash recovery](sync.md#crash-recovery)).

### The reversibility guarantees

1. **An agreement survives its mirror.** Turn a forge or the Project off,
   and its records stay. Turn it on again, and a sync moves only what
   changed since.
2. **A held label comes back.** When a field stops living in the Project,
   it flows to GitHub as a label again, and the board's own change wins
   over a stale copy.
3. **A home moves only when you ask.** Changing a field's home moves no
   value by itself. `git board sync --migrate <field>` says what it would
   set and remove, then does it.
4. **A Project conflict is never won by itself.** It waits for a person.

## Switching, case by case

| You do | What moves | What stays | Proved by |
|---|---|---|---|
| Add a GitHub Project | its fields leave GitHub's labels and live in its columns; a pull fills the board from the columns | the board's labels; GitHub's old copies, neither pulled nor removed | `TestConfigureProject`, `TestHeldLabels`, `TestSyncFirstRunImports` |
| Hold fewer fields in the Project (`fields = ["status", "prio"]`) | the others are labels on GitHub again | the Project's records of every field | `TestConfigureProject` |
| Remove the Project | its fields flow to GitHub as labels again; the board's change since wins over a stale copy | the Project's records, for when it comes back | `TestHeldAfterSeen` |
| The board and the Project change one field differently | nothing: the field is held on both sides | both values, on the Conflicts page, until you keep one | `TestSyncConflictIsHeld`, `TestResolveKeepsOneSide`, `TestProjectRun` |
| The board and a forge change one field differently | the later change; the forge's at the same second | the agreement, updated | `TestPullKeepsLocalChange` |
| Move a field's home on a forge (a label to the assignees, say) | nothing, until the migration runs; then the old labels go | the old target, read until then | `TestMigrateField` |
| Make a forge a backup (`way = "push"`) | from then on, only the board's values go there; an edit made there is put back | its records | `TestWayPushOnly`, `TestWayBackupPutBack`, `TestWayBackupNeverFeedsTheBoard` |
| Make a backup both ways again | what is edited there from then on is pulled; no issue is created twice | its records, so it is not a first sync | `TestWayBackupBecomesBoth` |
| Make a forge read-only (`way = "pull"`) | its issues are pulled; nothing is written there | its records | `TestWayPullOnly`, `TestWayRuns` |
| Keep the board in Markdown, from git | Copy, then Keep the board here: every issue, person and record, ids kept | the board in git, untouched | `TestDatastoreCopy`, `TestDatastoreChoose` |
| Keep the board in git again, from Markdown | Choosing Git in Settings › Datastore, which copies first, or `git board datastore copy --from markdown:issues --to git`, then the key is unset, and the clone reads git. Every issue, comment, person and record comes back, ids kept. Each operation keeps its author, time and order. A number handed out in the folder comes back. git keeps its commits, and what was written in the folder gets new ones. A hand edit in a file that no write has read in yet is not copied | the Markdown folder, untouched | `TestDatastoreChoose`, `TestCopyBackFromMarkdown` |

## What home writes

`git board home` shows many repositories, and is no place for a board. Its
rules are in [ADR 0026](../adr/0026-home.md).
It writes in three places on this computer, and in none on a forge.

**1. Your settings folder**, `~/.config/git-board/`, or
`$XDG_CONFIG_HOME/git-board/`. These two files are yours: nothing else has
what is in them. Only your account can read them.

| File | What it holds | If you delete it |
|---|---|---|
| `home.toml` | the organizations that you added, each with its folder and its kind of forge. No login | home forgets the organizations. Their folders stay, and count as your own clones |
| `seen.jsonl` | what you read in home | what is new of the last 14 days shows again, and what the forges' lists still have |

**2. Its cache**, `git-board/home/` in your user cache folder
(`~/.cache` on Linux, `~/Library/Caches` on macOS), for your account only.
You can delete it when no home runs.

| In the cache | What it holds | If you delete it |
|---|---|---|
| a folder for each repository, named by 64 letters and digits | what home computed of its board, the texts of its issues too. For a clone of yours in an organization, also `copy.git`, the forge's board joined with yours, and `for`, which repository on the forge the clone is of | it is read again. It goes by itself when home has not seen the repository for 30 days |
| `organizations/` | what each forge said last, and which folders home made | the next refresh asks again. **The folders that home made then count as yours:** home writes in them no more, and `home rm` leaves them |
| `lists/` | your unread notifications or to-dos of each host, for the organizations that you added | the next refresh asks again |
| `servers/` | where a running home answers, and its secret | a running home is not found: a second one starts beside it |

**3. The folders that it made**, `<folder>/<host>/<path>`, while they are all
home's. In each, home writes in the `.git` alone: its `config` with the
`origin`, the board's refs (`refs/board/` and `refs/board-remotes/origin/`), and
`board/home-settings.toml`, which is the project's `.git-board.toml`. If you
delete such a folder, the next refresh makes it again. A change of its board
that you did not send is lost with it.

In the browser, the page keeps its key and the switch of the 15 minutes.

| You do | What goes | What stays | Proved by |
|---|---|---|---|
| Look, search, read | nothing | every clone as it was | `TestReadChangesNothing`, `TestNews` |
| Refresh | in home's folders and copies: what the forge does not have any more, when all was sent | your clones; what was not sent | `TestRefresh` |
| Refresh, after a name was given to another repository | nothing | each folder has the board of its own repository; a clone that can be of either gets nothing | `TestReusedNames` |
| Get the code | home's `home-settings.toml`, as the file comes with the code | the folder with its board: it is yours from then on | `TestRefresh` |
| `home rm` an organization | its line in `home.toml`, its list, the copies beside your clones, and home's folders with nothing of yours. The host's list too, when no organization of that host is left | your clones; each folder with code, a file, a changed setting, another ref, a log, or a change that was not sent; what you have read | `TestAddOrganization`, `TestForgeLists` |

When home can't look at a folder, `home rm` keeps the organization in the
list, so that you can run it again. What home computed of your clones stays in
the cache, as they are still in the folder. A board that home opened writes as any
board does, in its repository's `.git`: that is the board, not home.

## The use cases

| You want | The config | What happens |
|---|---|---|
| 1. A backup of the issues in `github.com/org/repo` | `[forges.backup]` with `way = "push"`, or Settings › Sync's way select | the run writes there, pulls nothing, and puts back what is edited there |
| 2. Code in `org/x`, issues in `org/issue-repo` | a `[forges.issues]` table naming `org/issue-repo` | works: a table names any project |
| 3. Repositories `x`, `y`, `z` sharing one issue repository | each repository's table names `org/issue-repo` | works: each board links to the same forge issues; between two boards, the later change wins |
| 4. `x`, `y`, `z` sharing one GitHub Project | each `[github-project]` names the same Project | works per issue: each board bridges its own repository's items |
| 5. A GitHub Project into a PostgreSQL board | `board.datastore = postgres://…`, `[github-project]` set | works: the bridge does not depend on the datastore |
| 6. Code on GitHub, issues on GitLab | `origin` on GitHub, a `[forges.gl]` table naming the GitLab project | works; the table also stops `origin` being found as a forge. `way = "pull"` makes GitLab read-only |
| 7. Issues in PostgreSQL or S3, not in git | `board.datastore = postgres://…` | PostgreSQL works. S3 is **not built**: a store would implement the `Datastore` interface (heads, load, add, versions) |

## What still ties a project to GitHub

Each row names a part of the work that GitHub does for a project. It says
where git-board stands, what is missing, and where the decision is
written. The rows say what the code does on 2026-12-06.

| Part | Where git-board stands | What is missing | Written in |
|---|---|---|---|
| Issues | The board is the truth, in git, PostgreSQL or Markdown files. GitHub and GitLab are mirrors. | A forge that a team can host, such as Forgejo or Gitea (related work, action 1). | ADR 0008, this page |
| Projects | Every field is a label of the board. Views and the web board do the work of a Project. A GitHub Project is one more mirror. | A Project's item order as the rank (action 2). It waits for GB-69. | ADR 0002, GB-69 |
| Releases | The record is in git. A forge's release is a place and a mirror. `[release] deliver` puts the archives at any other place. | A package on npm, PyPI or crates.io. See the decisions below. | ADR 0024, sections 5 and 6 |
| CI/CD | git-board runs no CI. Check results can live in git as signed notes. This repository's four workflows run on GitHub Actions, the docs go to GitHub Pages, and `.github/scripts/nightly-issue.sh` opens a GitHub issue with `gh`. | A runner off GitHub for this repository. | ADR 0001, `.github/workflows/` |
| Code review, and review by a bot | The cycle's gate reads the review from the forge: `latestOpinionatedReviews` on GitHub (`forge/github/pulls.go`), the merge request and its head pipeline on GitLab (`forge/gitlab/pulls.go`). | No review lives in git. Not planned. | ADR 0001 |
| Community: pull requests, merge requests, forks | They live on the forge. git-board reads them and hosts none. | An intake for outsiders with no forge. The public form (action 6) is refused until a hosted server exists. | [Related work](../related-work.md), section 5 |
| Rights and permissions | The server answers on localhost, or on a domain behind a login. A person who can push the repository can write the board. The forge's rights apply to its copy. | Permissions in the board. Not planned: a board kept in git has none. | ADR 0010 |

Decisions of 2026-12-06 on releases:

- **git-board records a package, it does not publish one.** Publishing
  needs registry tokens on a laptop, and git-board does not compete with
  CI. The design: `cut <tag>` and the Finish button read the registry and
  write a `published` line. npm and PyPI answer a public GET with no
  token. This is not built: the first project that needs it opens an
  issue. A team that publishes from a cut today uses `[release] deliver`.
- **No build is made offline.** An offline cut keeps its tag pending,
  and the next online command pushes it, then builds. A Go archive built
  later is the same bytes. An image needs the registry to push and the
  base images to pull.

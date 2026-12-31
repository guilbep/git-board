---
type: Guide
title: Forges
description: Where issues go, the sync with GitHub, GitLab, Forgejo and a GitHub Project, the tokens, and leaving git-bug.
tags: [guide, sync, forges]
---

# Forges

## Where your issues go

Your issues travel with git, like your code. Forges and the GitHub Project are mirrors, for the people who work there. One sync moves them all, from Settings › Sync or with `git board sync`, in this order:

1. **git pull** from `origin`: the issues and people, as code goes, and the numbers origin hands out.
2. **The forges** whose sync is on, over their API: a mirror of the issues, comments, labels and assignees on GitHub, GitLab or Forgejo, with the forges of `.git-board.toml` (`[forges]`), or with none there, those its git remotes are on.
3. **The GitHub Project**, with `[github-project]`: its fields (status, priority, sprint, est. hours) as `ns:value` labels here, and back when `write = true`. Its conflicts are on the Conflicts page. Those labels stay off GitHub, the Project being their home there; GitLab, which has no Project, gets them as labels. Fields naming issues (`parent:`, `blocked-by:`) and `milestone:`, a forge's own, stay off every forge.
4. **git push** to `origin`, which numbers the issues origin now has.

A failed pull stops the steps after it. A check writes nothing, so it goes on past a failed fetch. A forge or the Project that fails is told, and the push still runs: what the forge step linked must reach origin, or another clone creates it again. A forge that can't be read is left out of the run, told, and the others go on. Without an `origin`, the git steps are skipped.

**Check** runs the same steps and writes nothing: a fetch from origin and a compare, the forges' dry run, the Project's check. **Sync** first looks at what it would write on the forges and on the Project, and [asks](#it-asks-before-it-sends). On one issue, in its panel: Send now and Refresh.

A forge doesn't replace a remote: the people who use git-board pull and push the issues with git; a forge is for the people who stay on GitHub, GitLab or Forgejo.

The model behind all of it is **one truth, many mirrors**: the board holds every field's value as a label; each forge and the GitHub Project show it as whatever they offer, per field; and every write either side accepts is recorded as the value both sides last agreed on, so switching a mirror on, off or round moves only what changed since. [The spec's Where a value lives](../spec/places.md) states it; [ADR 0008](../adr/0008-sync-and-mirrors.md) records it.

## Tokens

A forge is read and written with a token, never kept in git-board's files: `.git-board.toml` is committed, and names only the forge's posting account, `login`. The token comes from the environment when it is set for that forge's host (`GITHUB_TOKEN` for github.com, `GITHUB_ENTERPRISE_TOKEN` for the host `GITHUB_ENTERPRISE_HOST` names, `GITLAB_TOKEN` for the host `GITLAB_HOST` names, gitlab.com by default, `FORGEJO_TOKEN` for the host `FORGEJO_HOST` names), as in CI; else from git's credential helper for the host, with the login as user name (`git credential fill`). On GitHub, a third source follows: the login of the `gh` command, when it is installed (`gh auth token`). gh's login is also used when GitHub refuses the token that the helper holds, for example an old one: a working `gh auth login` is enough to sync. On github.com, **Log in with GitHub** in Settings › Sync › **Tokens** (and on the Start page) shows a code: type it on GitHub and approve, and the token GitHub gives goes to that helper. A token pasted in the same section goes to that helper (`git credential approve`), and is never shown again; the same section says, for each forge and account, whether a token is found and where, and **Check** asks each forge whose it is. On the command line, `git board forge login <forge>` stores one the same way, read at a hidden prompt or from stdin, and `git board forge status` says the same.

A good login shows nothing. When the server starts, it asks each syncing forge in the background whether it takes its token. It asks again after a login, and when you come back to the page after a minute or more. A refused token, or a missing one on a forge of `.git-board.toml`, shows one pill beside the Sync link, for example **GitHub: log in**. On github.com, a click on it starts the login in the browser. Elsewhere, it opens the Tokens section. With no network, nothing shows.

With a bad login, **Sync** and **Check** do not start. The box under them says "GitHub refused your token" or "No token for GitHub", with the login button. After the login, the run starts by itself, once. A second page, or any client of the server's API, gets the same refusal. `git board sync` runs on its own and is not held back.

When git's credential helper holds a token that GitHub refuses, and gh's login works, the Tokens row offers **Let git use gh's login**. It runs `gh auth setup-git`, which changes `~/.gitconfig` for that host: git then asks gh for the token, also after your next `gh auth login`.

- **GitHub**: a classic personal access token (github.com/settings/tokens) with the `repo` scope, or `public_repo` for a public repository.
- **GitLab**: a personal access token of the instance (`/-/user_settings/personal_access_tokens`) with the `api` scope; `read_api` is enough to only get. Reporter on the project to read, Developer to send.
- **Forgejo, or Gitea**: an access token (Settings, Applications) with `read:user`, and read and write on `repository` and `issue`; read alone is enough to only get.

Someone else with a token of their own on the forge, in their own credential helper, has their comments posted as themselves when they sync; the others' are posted by the posting account, under a line naming them.

The GitHub Project is read and written through GitHub's GraphQL API with the GitHub forge's token, found as above: it needs the `read:project` scope to read the Project, `project` to write it. The token is found in this order: the posting `login` of the first GitHub `[forges]` table; else your own account on the host, the one `forge login` stores by default; else, with no account of yours there, any token the credential helper has for the host.

### What home needs

[Home](home.md) needs no token for the clones on your disk: what waits, what is new, search and reading an issue work without one. It needs a login for the host of an organization that you add, a public one too. It finds the token as a sync does, in the order above, and only reads with it.

| Home does | GitHub | GitLab |
| --- | --- | --- |
| Lists the repositories of an organization, a group or your account | classic: `repo`; without it, only the public ones. Fine-grained: Metadata, read | `read_api` |
| Fetches the boards, and the code with "Get the code" | classic: `repo`; a public repository needs no scope. Fine-grained: Contents, read | `read_repository` |
| Reads `.git-board.toml` of a repository whose code is not here | the same | `read_api` |
| Reads your notifications or to-dos | classic only: `notifications` or `repo` | `read_api` |

On Forgejo, home needs `read:repository`, `read:issue`, `read:organization`, `read:user`, and `read:notification` for your notifications.

On GitLab, `api` is enough for all four, and so are `read_api` and `read_repository` together.

**What works with less:**

- **No token for the host:** `git board home add` stops and says how to log in. For an organization that you added before, a refresh says so, and you see what was read before.
- **A fine-grained token on GitHub** is for one owner, and gives no notifications: GitHub's documentation names classic tokens alone for these. The page says so, and the boards still come.
- **`read_api` alone on GitLab:** a private repository is in the list, but its board does not come. Its row says why.
- **`read_repository` alone on GitLab:** nothing of the group, as home can't ask who you are.

An organization on GitHub can restrict classic tokens, ask to approve fine-grained ones, or want a classic token to be authorized for its single sign-on. Repositories that your token can't see are not in the list, and home can't tell you about them.

**Not tried yet on the real forges** (2026-12-27). The lines above are from GitHub's and GitLab's documentation. Only a real forge can tell:

- if GitHub gives the notifications to the token of **Log in with GitHub** and to `gh`'s. Both have `repo`, but they are no personal token;
- if Contents, read, is enough for git's fetch with a fine-grained token;
- what GitHub answers for an organization with single sign-on when the token is not authorized;
- what your GitLab answers to a token with a smaller scope, or to a fine-grained one.

## Adding a forge

With no `[forges.<name>]` table, git-board needs none: it finds the forges in `origin`, its fetch URL and every push URL (`git@host:path.git`, `ssh://[user@]host[:port]/path`, `https://host/path`, with or without `.git`, and aliases git resolves through `insteadOf`). Each project counts once, with no login: git's credential helper picks the account. The forge `origin` fetches from has its sync on; one that only a push URL names is listed with its sync off, as a push URL is often a mirror of the code and nothing more. Switch it on in Settings › Sync, which writes the forges as tables.

Only `origin` is read: a fork's `upstream`, or a colleague's remote, isn't where your team's issues go, and every forge found is pulled from. For one more forge, give `origin` a push URL there (`git remote set-url --add --push origin git@gitlab.example.com:group/project.git`, which also pushes your code there) and switch its sync on, or write the forges as tables.

- `github.com` is GitHub, its project `owner/repo` as GitHub spells it: each run reads the repository's `full_name` once, as a URL's case is only your typing and the sync keys its links on the name (`git@github.com:epfl-enac/wiki.git` is `EPFL-ENAC/wiki`, as a table naming it). One GitHub doesn't answer for is left out of that run, with why.
- `gitlab.com`, or a host whose first label holds `gitlab`, is GitLab. The web host drops a first label `ssh`, or a first label's `-ssh`: `git@gitlab-ssh.epfl.ch:EPFL-ENAC/wiki.git` is `gitlab.epfl.ch`, project `EPFL-ENAC/wiki`. Each run reads the project's numeric id once, as its links are keyed on it; a project whose id can't be read is left out of that run, with why, and the others go on.
- `codeberg.org`, or a host whose first label holds `forgejo` or `gitea`, is Forgejo, its project `owner/repo`. A Forgejo often has another name: write its table then, with `kind = "forgejo"` and its `host`.
- Any other host is skipped, and Settings › Sync and `git board sync` say which URL.

They are named by their kind, `github`, `gitlab`, then `github-2`… when a kind repeats. One table or more turns this off, and so does `discover = false` in `[forges]`.

Settings › Sync › **+ Add a forge**, for a forge no remote names, in five steps:

1. **Forge**: GitHub, GitLab or Forgejo.
2. **Project**: its address, as in your browser (`https://github.com/owner/repo`, `https://gitlab.epfl.ch/group/project`); a short name, `gh`, `gl` or `fj` when left empty; and whether it syncs.
3. **Its way**: both ways (the default), push only (a backup), or read only — see [The way of a mirror](#the-way-of-a-mirror).
4. **Token**: one git's credential helper holds for that host already, or a new one pasted.
5. **Check**: git-board asks the forge whose token it is, the posting account, and whether it sees the project. Nothing is kept when it doesn't. A GitLab project is kept by its numeric id, which a renamed group doesn't change.

Adding writes a `[forges.<name>]` table, and syncs nothing: the first sync is yours to start, from Settings › Sync, after its check. While the forges come from the remotes, adding one writes their tables too, as a table turns the finding off; one the remotes name already is refused. The address `#/settings/sync?add=1` opens the steps.

## Forgejo and Gitea

The kind `forgejo` serves both. It was tried with a Forgejo 15 and a Gitea 28.
It syncs as GitHub does, with these differences:

- **When a text was edited** is not something that Forgejo tells. When an issue's
  description changed here and there since the last sync, Forgejo's is taken. Yours
  stays in the issue's history here.
- **Labels and assignees** are the only places for a field. There is no Project, no
  issue type and no milestone.
- **Pictures** in a private repository show only in a browser that is logged in at
  the Forgejo.
- **A failed check** is run again there, not from git-board.

## The way of a mirror

A forge's table states its `way`, the direction the sync takes with it:

- `way = "both"`, the default: the sync pulls from it, then pushes to it.
- `way = "push"`, a backup: the issues go there, and nothing comes back. An edit made on the backup never reaches the board: the next run puts the board's value back there, and says so (*put back on a backup*). A comment someone adds on the backup stays there. The backup's own row in Settings › Sync says *push only, a backup*, and a `git board forge pull` says nothing was pulled from it.
- `way = "pull"`, read-only: the sync reads its issues, and writes nothing there.

**Deleting an issue.** Delete is in the issue's menu (**More**), and `git board delete <id>` does the same. The dialog names each forge copy. The next sync closes each copy, one time, with the note "Deleted in git-board. This issue no longer syncs." It deletes nothing on the forge, so a person there can open the issue again. A forge with `way = "pull"` keeps its copy open. See [Deletions](../spec/sync.md#deletions).

Settings › Sync sets it per row; `git board forge backup <url>` writes it in one step — the easy path to a backup:

```
git board forge backup https://gitlab.example.com/team/repo
```

The command reads the kind from the host's name (a host that names gitlab is GitLab, one that names github is GitHub, one that names forgejo or gitea is Forgejo; any other needs `--kind`), asks for a token at a hidden prompt (or reads it from stdin, as `forge login` does), and writes the `[forges.backup]` table with `way = "push"`. From then on, `git board sync` and `git board forge sync` send the issues there, and pull nothing from it.

## Copies: go on when the forge is gone

A backup, above, holds the issues alone, as a forge shows them. A **copy** is another place that holds the whole project: the board with all its history, the code and the tags. It can be a repository on another forge, on your own server, or a folder on a disk.

**On another forge, in one step.** Settings › Sync, **Copies**, **Make a copy on another forge**: choose the forge, and press **Make the copy**. git-board makes a repository in your account there, with the project's name, and fills it. `git board copy add gitlab.com` does the same.

- It is private. A public project can have a public copy, when you say so.
- Its workflows are turned off: they run at origin already. Turn them on when the copy becomes the main place.
- You need a login there. The page asks for one, and links to where you make a token. On GitLab the token needs the scopes `api` and `write_repository`; on GitHub `repo` and `workflow`; on Forgejo the right to read and write repositories and the user.
- When the name is taken by a repository that holds something, nothing is made: choose another name.

**For the team.** Tick **Offer it to the team** in that dialog, or press it beside a copy. git-board opens a pull request that adds the copy to `.git-board.toml`, and your files stay as they are. Once it is merged, every sync of the team fills the copy. Give your team access to it on its forge. `git board copy share <address>` does the same.

**Anywhere else, by its address:**

```sh
git board copy add git@gitlab.com:lab-a/maps.git --team   # for everyone: written in .git-board.toml
git board copy add /Volumes/disk/maps.git                 # for this clone alone
git board sync                                            # fills them
git board copy                                            # says which are up to date
```

Make an empty repository there first. In Settings › Sync, **Copies**, open **By its address**.

**Many at once.** On home, **Copies** in the Library says how many of your repositories have one, and makes a private copy of those you tick. `git board home copy --to gitlab.com` does the same.

**Every sync** reads the copies after origin, and writes them last. A copy that does not answer is told, and holds nothing up.

**When origin does not answer,** a sync goes on through the copies: you and your team still get each other's issues, comments and approvals. The push to origin waits, and the next sync after it is back sends all of it. Nothing is doubled, as it is the same board everywhere. What waits for origin: the project's numbers for new issues, and pull requests.

**When origin is lost,** each person makes a copy the main place of their clone:

```sh
git board copy use git@gitlab.com:lab-a/maps.git
```

Origin is that address from then on. The place that was origin becomes a copy, and is filled again if it comes back. A new teammate clones the copy, and has everything. Not needed for a short outage.

**What to know:**

- **The team's copies** count once `.git-board.toml` is on the base branch, as origin has it: a branch could send your project to someone else.
- **Who can read it.** The rules of a push to origin hold for the board. The code and the tags go to a copy on a forge only when no more people can read it there than at origin. For a folder or a server of your own, nobody is asked: you named it.
- **The code** is the branches as origin has them, and the tags. A branch that is only in your clone does not go. Nothing is deleted in a copy, and nothing is overwritten: when a branch was rewritten at origin, the copy keeps the old commits, and the sync names the branch.
- **No login goes in an address.** A copy takes the login that git has.
- **Pictures and files** attached to issues are in your own storage, not in a copy.

## A forge that holds another board's issues

A new board can meet a forge where another git-board board already put its issues: a teammate's, or your own from a clone that you lost. To sync them would make each issue a second time. So the first sync stops before it writes, and says how many it found.

- **The other board still exists,** in another clone or in a [copy](#copies-go-on-when-the-forge-is-gone): take it from there first, with `git board copy add <address>` and then `git board sync`. You get the same issues, with all their history.
- **It is another board on purpose:** `git config board.apart true` in this clone, and the sync goes on. It leaves the other board's issues alone.

## Sync on or off

With sync on, the forge takes part in the sync's forge step: each forge is read first, then every change is sent to each, so an issue, comment or change made on one forge reaches the others in one run. Reviews, line comments and their replies stay in git-board: they never go to a forge.

The check runs the forge sync on a copy of the repository, and answers the forges' writes without making them: it first merges what the pull brings in, so what it counts is what the run then does. No check is needed first: a sync that sends looks, and [asks](#it-asks-before-it-sends). The Work page's Send all sends alone, after a check.

Each run, the check too, also asks each forge who can be assigned on its project, and says how many it found. The assignee boxes (every person field) then offer them, with the people git-board knows. A forge that doesn't answer is a warning: the boxes keep its last list.

Off (`sync = false`), the forge is kept but stays out of it, until you switch it on again in Settings › Sync. A forge found in the remotes always syncs, both ways: to leave one out, or to give it a way of its own, give the forges tables. Saving where a field lives on one (Settings › Fields, **Where it lives** on each field; its row in Settings › Sync says where its fields live) writes them: its table and every found forge's, as adding a forge does, since a table turns the finding off.

## Removing a forge

**Remove**, in Settings › Sync, drops the forge's table from `.git-board.toml`. The issues it brought stay, still linked to it, and so does the token in git's credential helper (`git credential reject` removes it).

## It asks before it sends

A write on a forge can email everyone who watches the project, and on a public project everyone can read it. So **Sync**, **Send now**, **Put it on the forges** and the Start page's **Run it** first look at what they would write, and nothing is written meanwhile. **Stop** ends the look. With something to send, a box says:

- where it goes, and who can read it there: the forge, the project, and *public, everyone can read it*, for example;
- how much: the issues created and changed, the comments, the releases, the values of the GitHub Project, then the git push, which carries the issues with their comments, and any change made since;
- what can't be read: nothing goes there.

**See the details** lists each write, the old value and the new one. Then:

- **Send** sends what the box shows, and nothing else. A change made since waits for the next sync, and the end of the run says so.
- **Only receive** takes the changes of the others, and sends nothing. An issue on no forge has nothing to receive.
- **Cancel** writes nothing at all.

With nothing to send, there is no box: the sync runs at once. When the box waited too long, or another tab used the same summary, Send sends nothing and the box comes back with what the sync sends now. A board kept outside plain git can't be looked at first, and the box says so. The command line [asks the same](cli.md#sync-git-the-forges-the-github-project), in the same words.

**Security findings.** On a public repository a finding stays in your clone, so a sync does not see it ([where a finding is kept](configuration.md#the-security-step)). Once a person published it, it goes, and the box says "1 security finding among them: everyone who can read it there will read what is wrong". A finding that the board has from before, and that nobody published, does not go to a forge that is not private. The sync says "2 security findings in the board wait", why, and on which issues. This holds with `--yes` too. The git push is not held: it sends them, and says "This push sends 2 security findings, and everyone can read origin."

**A text that names a private project.** A [full address](cli.md#naming-an-issue) holds a project's name, and a copied link holds the issue's title too. When a sync would take one to a forge that is not private, git-board asks the named project's forge who can read it. A public project: the text goes. A private one, or no answer: the text waits, and the box says "1 text names a private project: gitlab.epfl.ch/lab-a/secret". **Send** sends it. `--yes` alone does not: the sync sends the rest, and says which issues wait.

- It reads the issues' titles and texts, the comments, the labels and the notes of a release.
- It asks only github.com, gitlab.com and the hosts of this repository's forges. A project on another host counts as one that may be private.
- It reads an address, the link of an issue or of a pull request, a clone URL (`git@host:o/r.git`), and the short form that a forge links itself (`owner/repo#12`, `group/sub/repo!12`), also inside Markdown or behind an escape. Now and then it holds a text for nothing: say yes.
- **A short form is a project on the forge that the text goes to.** When that forge finds none, it is private to others, or no project at all (`docs/x#3`). The text waits only when the owner is one of this board's own owners or groups. When that owner is yours on another host only, git-board does not even ask, as the question would tell the name. A GitLab project that the settings name by its number has a known group once an issue here is linked to it. Else it goes: git-board can't tell you about a private project that your login can't see.
- **It does not see** a project named in words (`lab-a/secret`) or without its owner (`secret#12`), the link of a project's own page, a file or a commit (`owner/repo@abcdef1`), an address with formatting in its middle, nor letters that only look like ASCII.
- A run waits 20 seconds at most for all the forges it asks. What did not answer counts as one that may be private.
- **The git push is not held.** The board's texts go to origin whole.
- `git board release cut` publishes its notes itself, and does not ask.
- A board kept outside plain git has no list of what a sync sends, so such a text stays there: take the address out to send it.

## Why an issue is not on a forge

What came from a project that is not public does not go to one that more people can read. The issue says so: a lock beside its forges on its page names the place, and `git board show` has a line "not sent". To send it all the same, tick **Publish what came from a project that isn't public** in Settings › Sync. That holds for every issue, so read it as "everyone may see this".

## A link to an issue

In an issue, **More** has **Copy address** and **Copy as Markdown**. The Markdown link opens the issue's page on its forge, and holds the issue's id, so git-board finds the issue when the project has another name:

```
[github.com/guilbep/git-board#222 Say what a send writes](https://github.com/guilbep/git-board/issues/222#git-board-1f3c…)
```

Paste an address or a link in the command palette (`Ctrl K`), or open `#/open?name=<address>`. In a text, a click on an address opens the issue. One of another repository says "not in this repository".

## One issue

In the header of an issue, the icon of each forge opens a box. The box lists each forge the issue is on, and the changes that did not reach a forge yet. You can sync this one issue from there:

- **Send now** sends the waiting changes of this issue. When changes wait, the button shows.
- **Refresh** gets the changes that were made to this issue on the forges.
- **Put it on the forges** creates the issue on the forges that sync. When the issue is on no forge yet, the upload icon shows this button.

**Send now** and **Put it on the forges** say what they send and who can read it, and [ask first](#it-asks-before-it-sends). The run touches this issue alone, on every forge whose sync is on. Nothing of another issue moves. The guards of a whole sync apply: a login that a forge refused stops the run, a held field stays here, and nothing private goes to a public project. A forge that git-board never synced with gets no new issue without consent: a Sync in Settings › Sync asks for it. While the run goes, the button says so. When it ends, the box says what was sent or why not. The waiting changes also go out at the next Sync.

An issue is linked to a forge issue once, by the sync, and stays so: linking by hand, unlinking and taking a forge's version are out of git-board's first version.

## On the command line

A sync moves your issues to three places, and each has its own commands with git's verbs:

| Side | What it holds | Commands |
| --- | --- | --- |
| The git remote (origin) | the board itself, merged without loss | `git board fetch`, `pull`, `push` |
| The forges | a translation of it, both ways: a write there emails people | `git board forge pull`, `push`, `sync`, `status`, `login`, `backup` |
| The GitHub Project | field values, matched to labels | `git board project pull`, `push`, `sync`, `resolve`, `configure` |

Each takes `--check`, which says what it would do and writes nothing. The ones that write on a forge or on the Project say what they send and ask first; `--yes` sends without a question, which a script needs ([It asks before it sends](cli.md#sync-git-the-forges-the-github-project)). `pull` takes the other side's changes, `push` sends this clone's, `sync` does both.

`git board sync` runs the whole sync, as Settings › Sync does, each step in a line; `--check` is its dry run, which does what the sync would, `--allow-create` included, and says it as counts, and `--git` syncs with git alone: a pull, then a push. `--receive` takes the changes of the others and sends nothing. It shows what it sends on the forges and the Project, and asks; with no terminal to ask at, it refuses unless `--yes`. Creations wait for consent all the same: on a forge never synced with, or 50 or more on one in a run, none is made without `--allow-create`, and the sync says how many wait. It prints the forges found in the remotes, one line each: name, host and project, a GitLab one's with its id, and each URL they skip.

Otherwise the forges are `.git-board.toml`'s, edited in Settings or by hand:

```toml
[forges.gh]
kind = "github"
project = "owner/repo"
login = "you"
sync = true

[forges.gl]
kind = "gitlab"
host = "gitlab.epfl.ch"
project = "42400"
login = "you"
sync = true
```


## Leaving git-bug

git-board v0.12 and later don't read git-bug's data, nor migrate it. A
repository whose issues are still git-bug's (`refs/bugs`) is refused, with
a message naming the migration: migrate it with git-board v0.11 first,
its `git board switch` then `git board prune`, as [v0.11's
guide](https://github.com/guilbep/git-board/blob/v0.11.6/docs/guide/forges.md#leaving-git-bug)
says, then use v0.12 on the repository.

## Starting over

A board can start over from what the forges hold, on the git side alone: no forge and no GitHub Project is touched. Every clone needs this version of git-board or a later one first: an earlier one doesn't know the guard below.

1. `git board reset --hard` empties this clone's board: the issues, the people, the sync links, the release records, the fetched copies and `board.me`. The switch's mark and the numbers' counter stay, so no number is handed out twice.
2. `git board push --prune` makes origin's board this clone's: what origin has and this clone doesn't is deleted there. It refuses on a clone that didn't start over, and keeps a numbers' counter a teammate moved on meanwhile.
3. Every other clone stops its automated syncs, then runs `git board reset --hard origin`, which makes its board origin's.
4. `git board forge pull` refills the board from the forges: on a big project, several minutes (see [Long syncs](#long-syncs)).

Each writes what it deletes to a bundle in the git directory and names it, with the `git fetch` that brings it back.

**What a forge pull brings back.** Every issue that came from a forge, with all its comments, the comments git-board posted too. The issues that git-board itself created on a forge carry git-board's marker, which names an issue the empty board no longer has. On a board that syncs one forge, the pull takes such an issue in as new when the forge created it before the start-over. The issue keeps the forge's text as it is, with git-board's header and hidden marker, and shows the posting account as its author. With two forges, the pull leaves these issues. A sync then says how many it left: "github.com/acme/app has 3 issues that carry git-board's marker for an issue this board does not have". A forge issue created after the start-over still waits for its issue to arrive.

The first sync after a start-over reads every forge issue. A later sync reads only the forge issues changed since the sync before. So a board that synced after its start-over with a git-board older than this rule takes in only the marked issues that change later.

**The guard.** A reset writes a mark, and a fetch, a pull or a push between two boards whose marks differ refuses, and so do the check, numbering and the releases' push: merged, the old board and the new one would hold every issue twice, both linked to the same forge issue. It says which side started over and how to settle it:

- a clone that missed the start-over: "origin's board was started over on 2026-10-28 15:04: git board reset --hard origin takes it";
- the clone that started over, before its `push --prune`: "this clone's board was started over on …, origin's wasn't: git board push --prune makes origin match, git board reset --hard origin goes back to it".

A new clone, with no board yet, takes origin's mark as it pulls.

Settings › Sync, Start over, does the same from the page, with origin: "Empty this clone's board" runs `git board reset --hard`, "Give origin this board" runs `git board push --prune`, and "Take origin's board" runs `git board reset --hard origin`. Each asks first, and then names the bundle. The empty also asks you to type the word `empty`. On the command line, the resets refuse while `git board serve` runs on the repository.

## Long syncs

The first sync with a forge, or the first after starting over, reads every issue the forge holds. A thousand issues take several minutes, mostly for their comments: one request per issue that has any. The listing comes in within seconds, and the bar then has an end: "GitHub (gh) · pulling 412 of 1,034 · #412 Export CSV · about 6 min left". With 200 issues or more to read, it says the sync takes minutes. The command line says so too, and where it is every hundred issues once a way has run two seconds: a push with nothing to send walks a thousand issues in a moment, and says nothing.

You can close the page: the sync runs in git-board's server, not in the page. Open Settings › Sync again to follow it.

**When a sync is cut.** A shutdown, a crash or a stopped server breaks nothing:

- **What it pulled stays.** Each issue is written as the pull reaches it, and nothing is made twice.
- **The next sync isn't blocked.** The lock a run holds is the system's, and it goes with the process.
- **The next run goes on from where it stopped.** Its journal, in `board/sync.lock` in the git directory, lists the issues it read. The next sync, or check, skips those not updated since.
- **You're told where it stopped.** Settings › Sync says: "The last sync stopped today 14:02, at 612 of 1,034 issues from GitHub (gh)…". The command line says it as well.

**When the connection drops.** A read waits and tries again, after 1, 2, 4 seconds and so on, up to 30 seconds between tries, until the waits add up to 5 minutes: long enough for a Wi-Fi drop or a laptop asleep. (A try that hangs has a minute of its own before it counts as failed.) The progress says so: "GitHub doesn't answer: trying again in 30 s". It says a rate limit's wait the same way. A write is never tried again, as the forge may have made it: the sync stops, and the next one goes on.

## Docker's login for ghcr.io

A release that builds images pushes them with docker, and docker has its own logins. git-board checks that docker has one for each registry before it builds.

For `ghcr.io`, the page does the login: in Settings › Sync, **Log in, and log Docker in to ghcr.io** is the login with GitHub, with one more right. It asks GitHub for `write:packages`, stores the token as the other login does, and gives it to `docker login ghcr.io`. This replaces the login that docker had for `ghcr.io`.

An organization on GitHub can restrict the apps that reach its packages. If the push is still refused after the login, an owner of the organization must approve git-board's OAuth App, or you log docker in with a classic personal access token that has `write:packages`.

For another registry, such as a Harbor, git-board holds no token: log docker in to it yourself.

---
type: Guide
title: Home - all your repositories on one page
description: One page for the work that waits for you in many repositories.
tags: [guide, home]
---

# Home: all your repositories on one page

If you work in many repositories, or have agents in many, `git board home`
shows what waits for you in all of them.

```bash
git board home folder ~/git  # once: the folder that holds your repositories
git board home               # that folder and all below it
git board home ls            # the same in the terminal
```

Without a folder kept, home uses the one that it is started in. To look at another one
once, name it: `git board home ~/other`.

It opens in the browser and runs until Ctrl-C. If it already runs for that
folder, it opens that one.

Home answers only the browser or the window that it opened, the last one. For another
browser, or when the page says "Home is not open here", run the command
again. `--no-open` prints an address to open yourself. It works once, for 2
minutes.

## As an app

```bash
git board home install ~/git --at-login   # an icon, and a start with the computer
git board home app                        # the window, without the icon
git board home stop
git board home install --remove
```

`install` puts git-board among the applications of your computer, on Linux and on a
Mac. The icon opens the same page in a window of its own, with no terminal. With
`--at-login`, home also starts with the computer, without a window.

- **Notifications.** While the app runs, it tells you when an issue starts to wait for
  you, and when something is new for you, also with the window closed. It looks every 5
  minutes. `git board home --notify` does the same from a terminal, and [Settings](#settings) turns it on or off for both. On Linux it needs
  `notify-send`.
- **Click a notification** to open the issue in home. On Linux this needs a `notify-send` that
  has `--action` (0.7.9 or later), for an hour. On a Mac it needs
  [`terminal-notifier`](https://github.com/julienXX/terminal-notifier): the notifications that
  macOS gives a script can't be clicked. A notification of more than one issue opens home.
- **When it does not start** from its icon, a notification says why.
- **It asks the forges** of the organizations that you added every 15 minutes, also with the
  window closed. A box in [Settings](#settings) turns that off, or
  `git board home refresh --alone off`: one switch for the page and the app. A clone of your own shows what you pulled.
- **The window** is one of Chrome, Chromium, Edge, Brave or Vivaldi, whichever you have.
  Without them, the page opens in your browser. A board opens as a tab there.
- **To stop it**, use `git board home stop`, or "Stop home" in Ctrl K. It goes on when
  you close the window.
- **It opens the folder that you kept.** `install ~/git` keeps it. An icon made by git-board
  0.20.0 or older opens the folder of that moment: run `install` once more.
- **After a change of your PATH**, run `install` again: the icon has
  the PATH of that moment, to find git and your other tools.

It writes a few small files, in your own folders: on Linux under `~/.local/share` and
`~/.config/autostart`, on a Mac `~/Applications/git-board.app` and
`~/Library/LaunchAgents`. It copies no program, so an update of git-board is
an update of the app: the next time you open it, the old one stops and the new one starts.

### On a Mac, without Chrome (a trial)

`git-board.app` can also be a small program of its own: one window, drawn by the web engine that macOS has, with its own icon in the Dock. It shows the same page, and brings git-board with it. Each release has it as `git-board_<version>_mac.zip`: open it, and move `git-board.app` to your applications. It needs no `git board home install`.

Nobody has signed it with an Apple account yet, so macOS stops the first start. Open **System Settings › Privacy & Security**, and press **Open Anyway**. Finding a word in the page (Command F) does not work in it yet.

## The page

- **Waits for you**, then **Waits for anyone**: each issue with its address,
  its step in the development cycle and what is asked, the oldest first.
  Without the cycle: the issues assigned to you. What is new on one that
  waits for you is in its row, after the word "New". Issues of a repository
  that is archived on its forge are not here, as nothing can be done there:
  the search, the counts and "New for you" have them.
- **New for you**, between the two, is the rest of what is new: mentions, assignments, and comments and
  changes of the issues you follow, in the last 14 days. An issue on two
  boards that mirror one forge comes once.
- **At work**: each worktree, and each checkout on an issue's branch, with
  its last commit and the agent named in it. "Terminal open" says that a tmux
  pane is in that folder. It does not say that an agent works.
- **A board** that home opened has **Home** in its menu: it leads back to the page that you left.
- **Library**: each repository, by what it is and how much of it is here. The box
  at the top filters them. For one folder, write its path, as
  `gitlab.epfl.ch/lab-a/`. The address keeps the filter, so you can bookmark it.

The page reads again every 10 seconds while you look at it. "Read again"
does it now.

## Settings

**Settings**, at the foot of the menu, has all that home keeps for this computer. A choice
saves at once. `git board home settings` prints the same, each with the command that changes it.

- **This computer:** [the folder](#which-folder), the editor and the terminal that Open uses,
  the refresh of your organizations every 15 minutes, and a start with the computer
  (Linux and macOS), which needs no icon.
- **Forges:** who you are on each forge of your organizations and clones, and where
  that login comes from. **Log in** opens GitHub in your browser, or takes a token for
  another forge. The forge says whose a token is before it is kept, and git's credential
  helper keeps it, not git-board. `git board home login` is the same.
- **Notifications:** on or off, for the app and for a home in a terminal. **Show one now**
  says whether they come: if not, allow them in your computer's own settings.
- **Look:** [the theme](#the-theme).

## Which folder

To change it, use "Change the folder" in [Settings](#settings), or `git board home folder ~/git`.
Both keep it for the next time. A folder that is not there is made. Nothing is moved: your
repositories stay where they are.

Take one that holds your repositories, and not a repository itself: what you add would
go among its files. The page says so.

Any folder works. Clones kept as `~/git/<host>/<group>/<repository>` group
best on the page. Home also finds worktrees. It does not follow links, or
look inside a repository for others, or in hidden folders and
`node_modules`.

## Reviews and pull requests

A review that is asked of you, or an answer in a pull request, is on no board.
After you add an organization (below), home also reads the forge's own list for
you: your notifications on GitHub, your to-dos on GitLab. The page shows what
it has for the organizations that you added as "New for you on the forges",
each as a link. `git board home news` prints the same.

- An issue that home shows as new already comes once.
- **What you read in home stays unread on the forge.** Home marks nothing
  there, and keeps your reading on this computer.
- The list comes with each refresh, but not more often than the forge allows.
  GitHub's is asked for whole once an hour, so what you read there can stay here until then.
- Repositories that you only watch are left out. Items of other repositories
  are counted, with a link to the forge's list.
- GitHub gives this list only to a classic token, with the scope
  `notifications` or `repo`. GitLab needs `read_api` or `api`. With another
  token, the page says so, and the rest works.

## Your organizations

Home can also show repositories that you have not cloned: all those of a
GitHub organization, a GitLab group with its subgroups, or your own account.
Use **Organizations**, "Add an organization". It offers those that your code comes from.
Or:

```bash
git board home add --folder ~/git github.com/lab-a
git board home add --folder ~/git --kind gitlab git.example.org/lab-a
```

It says first what it will do, and asks: "294 repositories: 41 with a board,
12 archived. This makes 282 folders in ~/git/github.com/lab-a, without code."

- **Each folder is a normal git repository** with its `origin` and its board,
  and no code. `git board ls` works in it, offline. An archived repository gets no
  folder until you ask for its code.
- **A clone of yours stays as it is.** Home finds it by its `origin`, wherever
  it is under the folder. What is new for its board goes in home's cache, and
  the row says "2 issues have news that your clone does not have". Opening
  its board from home adds them to your clone first, also offline.
- **"Get the code"**, or `git board home get github.com/lab-a/project`, fetches
  the code in the folder. From then on the folder is yours, and home writes
  there no more.
- **"Get all the code"**, or `git board home get github.com/lab-a`, does that
  for the whole organization. It says first how many repositories that is, and
  about how much, as the forge counts it (GitLab says a size only to who can
  report there). The archived ones stay out. Stop it when you like: what came
  stays, and the next time goes on. It takes one repository at a time.
- **Refresh** brings what is new and sends nothing, or `git board home refresh`. The page does it
  every 15 minutes while you look at it, and so does the app: a box in
  [Settings](#settings) turns that off. When a forge does not answer, or asks to wait, you see what was
  read before, and why. A repository without a board is looked at once a day.
  One of these works at a time. While a long refresh runs, "Get the code" and
  "Remove" say so: wait for its end, or press Stop (Ctrl-C in a terminal). The
  next refresh goes on from there.
- **Sync all**, or `git board home sync github.com/lab-a`, syncs each board of the
  organization, as the board's own Sync does: a git pull, the forges whose sync is
  on, a git push. It first looks at all of them and writes nothing. Then it says
  how many boards there are, and which of them write on the issues of a forge,
  with who can read them there, and asks once. Only what it showed goes there:
  what you change after the look waits for the next sync. Archived repositories
  stay out. It uses your own git login, as `git push` does.
- **Remove**, or `git board home rm github.com/lab-a`, deletes the folders
  that home made. One that has anything else stays, and is named with the
  reason: code, a file, a changed setting, an issue that was not sent, a
  branch or another ref, a log of a check. When a folder can't be looked at, the
  organization stays in the list too.

Close the programs that work in a folder before you remove its organization.
Home looks at each folder, takes it aside and looks again. A file that a program
with the folder open writes after that stays, but not what it writes inside `.git` in the last moment,
a commit too. A commit that no branch or ref names is not seen either.

The login is the one that git board uses for that forge ([forges](forges.md)):
`gh auth login`, or git's credential helper. The login goes to that host alone, and is
written in no file. Home only reads on a forge.

A repository whose name can't be a safe folder is listed without one, and
the row says why. One that was renamed on its forge moves with its folder; for a
clone of yours, the row shows the `git remote set-url` to run. A folder of
home's that you delete comes back at the next refresh.

**When a name is used again on the forge**, for example `lab-a/map` is renamed and a
new `lab-a/map` is made, home keeps the two apart. After the next refresh, not
before, the row of a clone with the old name says so: run the `git remote set-url` in it before you push or pull there.
Git-board alone does not know it, and would mix the two boards. When home can't tell which
of the two a clone is of, it fetches nothing for it and says that. "Get the code"
asks the forge who has the name, and then fetches by that name: one that changes
hands between the two, in a second or so, brings the other's code.

git-board 0.19.2 and older read the board in a folder without code, but not the project's own
fields there: update it, or get the code.

### Repositories without a board

For a repository of these organizations that has no board, a refresh reads its
issues on its forge, into home's cache. Home then lists, searches and shows
them like the others, offline. Nothing is made on the forge, and no board
is started. To answer or change one, use "Open on" its forge.

- **The lists come first, then the comments:** at once those of issues that you
  opened, that are assigned to you or that name you in their text, then the rest.
  Until then a search in comments is not complete, and the end says how many
  issues that concerns.
- **Home uses half of the forge's limit at most** and leaves the rest to your syncs
  and agents. It does not wait: it says until when, and the next refresh goes
  on from there. The first reading of a large organization can take some
  refreshes.
- A repository that your login can't read says so in its row, and the others go
  on. It is asked again after a day.
- An archived repository is read once. Confidential issues and internal notes of
  GitLab are left out, and so are pull requests.
- **When someone starts a board there**, home reads that alone, at the latest a
  day later, and deletes its copy of the forge's issues.
- One that is renamed is read again. When its old name goes to another
  repository, the two are kept apart.
- An issue that is deleted on its forge stays in home, as in a sync, until you
  delete home's cache (`git-board/home` in your user cache folder).

## Search

**Issues** searches every board under the folder, the last changed issue
first. "Search its issues", beside a repository, searches that one. The address
of the page has the filter, so you can keep it.

```bash
git board home search --folder ~/git "is:open assignee:@me"
git board home search --folder ~/git "repo:lab-a export in:title,comments"
```

The words are those of [the filter of one board](configuration.md#filters), and each
board reads them with its own fields. One word is home's own:
`repo:lab-a/project` is one repository, and `repo:lab-a` all those of a
folder. The end says which repositories were not searched.

## Reading an issue

A search result, or a title in Today, opens the issue in home: its fields, its
text, what was changed and the comments, from the disk. Nothing can be changed
there: "Open on its board" does that. A picture in a text is a link, so that
reading asks no other host.

The page has the issue's worktree, with its ways to open it. When there is
none and the code is here, "New worktree for it" makes one, with a branch that
has the issue's name ([the rule](configuration.md#branches) is the repository's own).

```bash
git board home show --folder ~/git github.com/lab-a/project#12
```

An issue that is on no forge has no address: write its repository in the
folder, `#`, and its number or id, as `lab-a/notes#1f3c222`.

## What you have read

Opening an issue in home marks it as read, and so does the button at the end
of its row. What came after you opened it stays new.

```bash
git board home news --folder ~/git
git board home read --folder ~/git github.com/lab-a/project#12   # or --all
```

It is kept in `~/.config/git-board/seen.jsonl`: not in a clone, not in a
board, and not on a forge, where the issue stays unread. The inbox of each
board on this computer reads that file, and home reads each inbox, so you
read an issue once. `home show` marks nothing.

It is kept for each person: on a board, an agent that writes as its own person
(`git board me`) reads nothing for you. When one issue is on two boards, both
are read together if the login is the same: give the agent a login of its own.
When home can't tell that two events are the same, for example on two boards of
one forge, it shows both.

## Opening a board

A click on what waits, on what is at work, or on "Open its board" opens the
issue on its repository's own board. Home uses the board
that runs, or starts one. Ctrl-C stops home and the boards it started. If home
is killed (`kill -9`), they go on: stop each by its process number, which
`git board` prints in that repository.

**A board does more than home:** it may fetch from origin, and it writes in
the repository's `.git/board`. Home alone does neither.

## Open anything

`Ctrl K` (`⌘ K` on a Mac) opens one box that finds repositories, worktrees,
issues, the places of the page and what it does. The arrows choose and `Enter`
opens, a repository in your editor. `Shift Enter` shows the repository in the
Library. `/` still goes to the filter of the Library.

The Library is a list or shelves, one for each kind of repository. The buttons
"List" and "Shelves" change it, and this browser keeps the choice.

## The theme

Six themes are in [Settings](#settings), and in a board's Settings › You.
Without a choice, the page is light or dark as your computer. This computer
keeps the choice in `~/.config/git-board/home.toml`, for home and for each of
its boards. `git board home theme` does the same in a terminal.

**A theme of your own** is a file, `~/.config/git-board/theme.toml`:

```toml
name = "Night"
ground = "#1a1b26" # behind all
ink = "#c0caf5"    # the text
main = "#7aa2f7"   # buttons, and what is chosen
needs = "#ff9e64"  # what waits for you
rail = "#16161e"   # the band at the side; you can leave it out
```

The page makes the other colours of these. When a text would be hard to read on
its ground, the page makes that text lighter or darker.

**On Omarchy**, the list has the theme of your desktop. When it changes, the
page changes too, the next time that you look at it. Home reads
`~/.config/omarchy/current/theme/colors.toml` for that, and writes nothing
there.

## What home reads and writes

- It reads this computer's disk. A forge is asked only for the organizations
  that you added, and only to read. Home knows no pull request, and a row can
  be older than the forge.
- It changes no clone of yours, and runs no hook or program that one names. It
  writes in the folders that it made, while they have no code.
- The organizations that you added are in `~/.config/git-board/home.toml`,
  without a login.
- It keeps what it computed in your user cache folder (`git-board/home`),
  the texts of the issues too, for your account only. You can delete it at
  any time.
- What you have read is in your settings folder. If you delete it, the last 14
  days are new again.
- It answers this computer only. `--addr` takes a port on `localhost`, and no
  other machine's address.

## On a computer that you share

Other users of the computer can't read home, or open a board with it.

- **A board is closed to them on Linux and on a Mac.** On Windows and in WSL,
  any user of the computer can read and write a board while it runs. That
  includes the boards that home opens for you. [More on
  this](cli.md#who-the-board-answers).
- Another user can see the address that home gives to your browser, and could
  use it before you. Your page then says that the address was used already,
  and home closes to both. Run `git board home` again. In between, that user
  could read the page and open a board.

## If something is missing

| You see | What to do |
|---|---|
| "Home is not open here" | Run `git board home` again: home answers the last browser that it opened |
| "No board here yet: open it to look on origin" | `git clone` does not bring the board. Open the repository once |
| "No one is you here" | Run `git board me <id>` in that repository, or start home with `--me <login>` |
| "Can't be read", with a reason | Run `git status` in that repository |
| A PostgreSQL board is not read | Open its repository: home reads boards kept on this computer |
| "Too slow" or "too large" | Home gives a repository 30 seconds, and 256 MB for one answer of git. Open that repository alone |
| A merged branch still asks for work | The base renamed a file after the branch was squashed. Delete the branch |
| "No login for" a host | Log in as the message says, then add or refresh again |
| "Rate limit: wait until 14:32" | The forge limits your requests. Refresh after that time |
| "Not in the list of" a host "any more" | It was deleted, or your login can't read it now. What was read stays |
| A repository is not there | It must be under the folder you gave |

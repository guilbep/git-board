# Home: all your repositories on one page

If you work in many repositories, or have agents in many, `git board home`
shows what waits for you in all of them.

```bash
git board home ~/git     # the folder and all below it; default: here
git board home ls ~/git  # the same in the terminal
```

It opens in the browser and runs until Ctrl-C. If it already runs for that
folder, it opens that one.

Home answers only the browser that it opened, the last one. For another
browser, or when the page says "Home is not open here", run the command
again. `--no-open` prints an address to open yourself. It works once, for 2
minutes.

## The page

- **Waits for you**, then **Waits for anyone**: each issue with its address,
  its step in the development cycle and what is asked, the oldest first.
  Without the cycle: the issues assigned to you. What is new on one that
  waits for you is in its row, after the word "New".
- **New for you**, between the two, is the rest of what is new: mentions, assignments, and comments and
  changes of the issues you follow, in the last 14 days. An issue on two
  boards that mirror one forge comes once.
- **At work**: each worktree, and each checkout on an issue's branch, with
  its last commit and the agent named in it. "Terminal open" says that a tmux
  pane is in that folder. It does not say that an agent works.
- **Repositories**, by folder, a line each: where something waits first. Those
  with nothing open, or without a board, are behind one line. One that can't
  be read says why.

A folder is the same page with fewer rows, and has its own address:
`/home/#/gitlab.epfl.ch/lab-a`. The links above its title go back up.

The page reads again every 10 seconds while you look at it. "Read again"
does it now.

## Which folder

Any folder works. Clones kept as `~/git/<host>/<group>/<repository>` group
best on the page. Home also finds worktrees. It does not follow links, or
look inside a repository for others, or in hidden folders and
`node_modules`.

## Search

The box at the top searches every board under the folder, the last changed
issue first. On a folder's page it searches that folder.

```bash
git board home search --folder ~/git "is:open assignee:@me"
git board home search --folder ~/git "repo:lab-a export in:title,comments"
```

The words are those of [the filter of one board](configuration.md#filters), and each
board reads them with its own fields. One word is home's own:
`repo:lab-a/project` is one repository, and `repo:lab-a` all those of a
folder. The end says which repositories were not searched.

## Reading an issue

A search result, or a row of "New for you", opens the issue in home: its fields, text and comments, from the
disk. Nothing can be changed there. A picture in a text is a link, so that
reading asks no other host.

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
one forge, it shows both. The page of a folder can leave out an issue that is
also on a board of another folder: the page of all repositories has it.

## Opening a board

A click on what waits, on what is at work, or on "Open its board" opens the
issue on its repository's own board. Home uses the board
that runs, or starts one. Ctrl-C stops home and the boards it started. If home
is killed (`kill -9`), they go on: stop each by its process number, which
`git board` prints in that repository.

**A board does more than home:** it may fetch from origin, and it writes in
the repository's `.git/board`. Home alone does neither.

## What home reads and writes

- It reads this computer's disk. It fetches nothing and asks no forge, so it
  knows no pull request, and a row can be older than the forge.
- It changes no repository, and runs no hook or program that one names.
- It keeps what it computed in your user cache folder (`git-board/home`),
  the texts of the issues too, for your account only. You can delete it at
  any time.
- What you have read is in your settings folder. If you delete it, the last 14
  days are new again.
- It answers this computer only. `--addr` takes a port on `localhost`, and no
  other machine's address.

## On a computer that you share

Other users of the computer can't read home, or open a board with it.

- **A board is closed to them on Linux only.** On a Mac, on Windows and in WSL,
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
| A repository is not there | It must be under the folder you gave |

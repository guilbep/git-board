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
  Without the cycle: the issues assigned to you, and what names you.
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

## Opening an issue

A click opens the issue on its repository's own board. Home uses the board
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
- It answers this computer only. `--addr` takes a port on `localhost`, and no
  other machine's address.

## On a computer that you share

Other users of the computer can't read home, or open a board with it.

- **A board is not closed so.** Any user of the computer can read and write a
  board while it runs, as with `git board` alone. That includes the boards
  that home opens for you.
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

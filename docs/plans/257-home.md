---
issue: "#257"
status: accepted
summary: One read-only page over every repository of a folder, with what waits for a person first. It writes nothing in any repository and runs no command that a repository names.
---

# Home: one page over many repositories

## The rules
1. **Nothing changes in any repository.** Not in `.git` either.
2. **It works from the disk.** It asks no forge, remote or database.
3. **One bad repository never hides the others.** Its row says what is wrong.
4. **Nothing goes from one repository to another.** Lists are joined on the screen only.

## What is there today
- One server is one board: one open board, one git directory, one PR cache, one change watcher (`surface/http/server.go:183`, `:29`), and no route names a repository.
- `app.Work` gives "needs you" and "waits on others" (`app/cycle.go:378`). `Status` gives assigned issues and news when the cycle is off (`domain/issues/inbox.go:503`).
- **Reading a board writes today.** The view goes in `.git/board/v2` (`app/app.go:116`). A Markdown board makes its folder and two files (`store/md/md.go:69`). A forge board may run `git init` (`store/forgecopy/forgecopy.go:45`). A PostgreSQL board makes tables (`view/pg.go:76`).
- **The Work page writes too, and can run a command.** To see squashed branches it runs `git merge-tree --write-tree` (`tools/code/code.go:178`). Tried with git 2.43: this adds files in `.git/objects`, and runs a merge driver that the git config names.
- A serve also writes `server.json`, looks at the logins, and may pull a first board (`surface/http/serve.go:87`).

## Decisions

### 1. Finding the repositories
- Walk down from the folder. Stop at a repository: a `.git` folder or file, or a bare clone (`HEAD`, `objects`, `refs`). So `node_modules` and submodules inside one are never visited.
- Skip hidden folders and `node_modules`. Do not follow symbolic links, except the folder given. Stop at 8 levels or 50,000 folders, and say so.
- **One clone is one row,** by its real common git directory. Its worktrees are read from `<common>/worktrees/*`, also those outside the folder. A bare clone with worktrees uses the first one's settings.
- A folder that can't be read is a row with the reason. A repository of another user stays refused by git: we never set `safe.directory`.
- The walk is done again every 10 seconds while a page is visible, and on "Read again". A new clone then shows alone.

### 2. One home server, and boards opened for a moment
- `git board home` is its own small server. It opens a board, computes its rows, closes it, and keeps the rows only. At most 8 boards are open at once, so memory and file handles do not grow with the folder. No idle timer is needed.
- **It does not serve the boards.** Many full boards in one server needs a repository in each route, event and cache. That is #1's work. The package here, `home/` (find, open, rows), is the part #1 reuses.
- Opening an issue goes to that repository's own server (decision 7).

### 3. Reading without writing
A new `app.Options.ReadOnly`, with a folder for the caches:
- The view goes in `<user cache>/git-board/home/<hash of the git directory>/`, mode 0700. It can be deleted at any time. The folder of a repository not seen for 30 days is removed.
- The inbox and local findings are still read at their usual place, and nothing is marked as read.
- Markdown: read, nothing made. Forge: read when its copy is there. **PostgreSQL: listed, not read,** as it needs a network and writes tables. The row says so and opens the board.
- `merge-tree` writes its objects in a temporary folder (`GIT_OBJECT_DIRECTORY`; tried, it works). When the git config names a merge driver, it is not run, and the branch counts as not merged.
- Any write through such a board is an error.
- `GIT_BOARD_DATASTORE` is ignored: it would give every repository the same board.

### 4. A clone we do not trust
- A clone brings `.git-board.toml`, which can name commands. Home reads the steps only: no checks, tests, release or deploy.
- A copied folder can also bring a `.git/config`. The home process sets, for every git it starts: no hooks, no `fsmonitor`, no optional locks, no protocol (`GIT_ALLOW_PROTOCOL=none`, which also stops a partial clone from fetching).
- Titles, paths and errors are data: shown as text, control characters removed in the terminal.
- A repository gets 30 seconds. After that its row says "too slow".

### 5. The page
1. **Waits for you:** what waits for you, then what waits for anyone, oldest first. Each has its address, title, step and what is asked. With the cycle off: assigned issues and news addressed to you.
2. **At work:** each worktree, and a main checkout on an issue's branch: repository, issue, step, agent, last commit.
   - The issue comes from the branch (`work.Row.Branch`), the agent's name from the commits' `Agent:` line.
   - "Terminal open" when a tmux pane is in that folder. One `tmux list-panes -a` serves all repositories, and nothing shows without tmux. We cannot say that an agent *thinks* or is stuck, so we do not.
3. **Repositories,** by folder, with counts, or a reason: no board, not read, broken.
- A folder at any depth is the same page with fewer rows: `/home/#/gitlab.epfl.ch/lab-a`.
- **A new clone has no issues until its board is fetched,** as git does not fetch `refs/board`. Its row says "no board here yet: open it to look on origin".

### 6. Who "you" are
- Each clone's own `board.me`. When it has none, the login in `--me` or `GIT_BOARD_ME`. Without either, the page shows what waits for anyone, and says how to set it.
- Not here: another login for each forge.

### 7. Opening an issue
- When the repository's server runs (`Running`, `surface/http/serve.go:262`), the link goes to it.
- Otherwise a click starts `git board serve` there as a child, waits for its address and opens it. The child has the person's normal environment and stops with home. The page says before: "Opening a board may fetch from origin and writes in its .git/board."
- The click sends a repository of the list, never a path. The existing checks on host and origin apply (`surface/http/guard.go:69`).

### 8. Addresses before #256
Steps 1 and 2 of plan 256 come first if possible. If not, home shows a label: the issue's own forge link as `host/path#12`, else the repository's name from origin (`forge/discover.go:29`), else its folder, then `GB-12`. It is not a link format, has no copy button, and sits in one function that #256 replaces.

### 9. Privacy
- Home listens on this machine only. `--addr` takes a loopback address, others are refused. So local security findings can count, as on the Work page.
- No row says more than its own board says here. The cache keeps one folder for each repository.

### 10. Speed
Measured on 4 cores, 200 generated boards of 100 issues, one command each: **5.9 s the first time, 2.5 s after.** That was `ls`, so the steps will cost more. In one process the start of 200 programs goes away.
- The page shows the list of repositories at once, and rows as they come (`GET /api/home` says how many are left).
- Rows are kept by a mark: refs, settings, inbox, findings and worktrees. A look again reads the marks only.
- Targets: list under 0.3 s, all rows under 10 s cold, a look again under 1 s. Step 3 measures them before the page is built.

### 11. The command and the terminal
- `git board home [folder]` opens the page; the default is the current folder. Where home already runs for it, it opens that one.
- `git board home ls [folder] [--json]` prints the same three lists, from the same function. It works outside a repository. Exit 0 when a repository is broken: the row says it.
- Terminal UI: `:home ls`, as for every command.

## Steps
1. **Find.** New `home/find.go`, its row in `layers_test.go`. Tests: worktrees, bare, submodule, link loop, no permission, limits, new clone.
2. **Open without writing.** `app/app.go`, `store/{md,forgecopy}`, `tools/code/code.go`, the git environment. Tests: every file's name, size, time and content is the same before and after, for each datastore; a hook, `fsmonitor`, merge driver and `.git-board.toml` command that would leave a file leave none; a write is refused; no network call.
3. **The rows.** `home/rows.go`. Tests: cycle on and off, no `board.me`, a broken board beside good ones, no board, PostgreSQL, two repositories with the same `#12`. A benchmark with 200 repositories, its numbers in `testdata/perf/budgets.txt`.
4. **The command.** `surface/cli/home.go`, `home ls`, its golden output, tmux through a fake.
5. **The page.** `surface/http/home.go` (`GET /api/home`, `POST /api/home/open`), `web/src/pages/HomePage.vue`, one entry in `web/src/main.ts`. Tests: other hosts and origins refused, a path refused, a running board used again, children stopped; one short browser case.
6. **The docs.** `docs/guide/home.md`, `docs/rewrite/api.md`, `docs/spec/surfaces.md` (missing count stays 8), `docs/prd/home.md`.

## Risks
- **The rows can be older than the forge.** Home does not fetch, and does not know pull requests. It can say "open a pull request" when one exists. The page says "from this computer, without pull requests".
- **Another way to open a board can write again one day.** The test of step 2 compares whole folders, so it finds it.

## Questions for the owner
1. **"Waits for you" also holds what waits for anyone?** **Recommended: yes, after yours.** You work alone with agents, so most steps wait for "anyone". **Answer (2026-12-26): yes, after yours.**
2. **A click may start a repository's board?** The other way is to show a command to copy. **Recommended: start it.** Home stays read-only, and the page says what opening does. **Answer (2026-12-26): yes, one click starts it.**
3. **The cache holds issue texts, private ones too, in your user cache folder, outside the repositories. Fine?** Without it, each start reads everything again. **Recommended: yes,** for your account only. **Answer (2026-12-26): yes, for your account only.**

## Not in this plan
Cloning, fetching for all, writing from home, a login, PostgreSQL rows, pull requests, an agent's state through wtx, one server for all full boards.

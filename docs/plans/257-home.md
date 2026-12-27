---
issue: "#257"
status: accepted
summary: One page over all repositories of your folder, your GitHub organizations and your GitLab groups, with what waits for you, what is new, and one search. It works offline, and never changes a clone you made.
---

# Home: one page over many repositories

**Accepted on 2026-12-26, with the answers at the end.** Part A is the local page, and ships alone with the first six steps. Part B adds organizations, repositories without git-board, news and search.

## The rules
1. **Home never changes a clone that you made.** Not its files, and not its `.git`. It writes in three places only: its cache, its own settings, and the folders it made itself, while they have no code. A click that opens a board or gets the code is your act, and the page says before what it does.
2. **It works from the disk.** Every list, issue and search is answered without the network. Home asks a forge only about an organization that **you added**, and only to read: `GET`, GraphQL queries and `git fetch`. It never writes on a forge. In Part A it asks nobody.
3. **One bad repository never hides the others,** and one slow forge never blocks the page. The row says what is wrong.
4. **Nothing goes from one repository to another, or to another host.** Lists are joined on the screen only. A token goes to its own host.
5. **Home's cache can be deleted.** Git and the forges have it all, and the next refresh brings it back. Two small files are yours and are not cache: the organizations you added, and what you have read.

## What is there today
- One server is one board: one open board, one git directory, one PR cache, one change watcher (`surface/http/server.go:183`, `:29`), and no route names a repository.
- `app.Work` gives "needs you" and "waits on others" (`app/cycle.go:378`). `Status` gives assigned issues and news when the cycle is off (`domain/issues/inbox.go:503`).
- **Reading a board writes today.** The view goes in `.git/board/v2` (`app/app.go:116`). A Markdown board makes its folder and two files (`store/md/md.go:69`). A forge board may run `git init` (`store/forgecopy/forgecopy.go:45`). A PostgreSQL board makes tables (`view/pg.go:76`).
- **The Work page writes too, and can run a command.** To see squashed branches it runs `git merge-tree --write-tree` (`tools/code/code.go:178`). Tried with git 2.43: this adds files in `.git/objects`, and runs a merge driver that the git config names.
- A serve also writes `server.json`, looks at the logins, and may pull a first board (`surface/http/serve.go:87`).

- **For Part B, most parts exist:** `Fetch` and `Merge` of a board alone (`store/git/remote.go:40`, `:102`), a copy of a forge's issues (`store/forgecopy`, ADR 0002), a pull that never sends (`Pull`, `domain/issues/issuesync/sync.go:176`), the inbox's rules (`Rows`, `domain/issues/inbox.go:225`) and one filter language with full-text search (`domain/issues/filter.go`, `view/view.go:528`). A forge adapter knows one project only (`forge/github/github.go:119`): nothing lists an organization.

## Part A: the page over a folder

### 1. Finding the repositories
- Walk down from the folder. Stop at a repository: a `.git` folder or file, or a bare clone (`HEAD`, `objects`, `refs`). So `node_modules` and submodules inside one are never visited.
- Skip hidden folders and `node_modules`. Do not follow symbolic links, except the folder given. Stop at 8 levels or 50,000 folders, and say so.
- **One clone is one row,** by its real common git directory. Its worktrees are read from `<common>/worktrees/*`, also those outside the folder. A bare clone with worktrees uses the first one's settings.
- A folder that can't be read is a row with the reason. A repository of another user stays refused by git: we never set `safe.directory`.
- The walk is done again every 10 seconds while a page is visible, and on "Read again". A new clone then shows alone.

### 2. One home server, and boards opened for a moment
- `git board home` is its own small server. It opens a board, computes its rows, and puts it to rest: its files closed, its list of issues kept in memory (changed with the search, 2026-12-26: a search that opens 200 boards again takes 2 s). At most 8 boards are at work at once, so file handles do not grow with the folder. No idle timer is needed.
- **It does not serve the boards.** Many full boards in one server needs a repository in each route, event and cache. That is #1's work. The package here, `home/` (find, open, rows), is the part #1 reuses.
- Opening an issue goes to that repository's own server (decision 7).

### 3. Reading without writing
A new `app.Options.ReadOnly`, with a folder for the caches:
- The view goes in `<user cache>/git-board/home/<hash of the git directory>/`, mode 0700. It can be deleted at any time. The folder of a repository not seen for 30 days is removed.
- The inbox and local findings are still read at their usual place, and nothing is marked as read.
- Markdown: read, nothing made. Forge: read when its copy is there. **PostgreSQL: listed, not read,** as it needs a network and writes tables. The row says so and opens the board.
- **`merge-tree` is not used** (changed while building, 2026-12-26). With its objects in a temporary folder, git still sets the time of each object that the clone has already, a whole pack's too. So home finds with reads alone whether a branch is in the base (`tools/code/changesin.go`), and no merge driver runs. A file that the branch renamed is followed; one that the base renamed after a squash counts as not merged.
- A partial clone needs a git that can be told not to fetch what is missing (2.45, or an older one with its security updates): others write in its config. Without it the row says so.
- Any write through such a board is an error.
- `GIT_BOARD_DATASTORE` is ignored: it would give every repository the same board.

### 4. A clone we do not trust
- A clone brings `.git-board.toml`, which can name commands. Home reads the steps only: no checks, tests, release or deploy.
- A copied folder can also bring a `.git/config`. The home process sets, for every git it starts: no hooks, no `fsmonitor`, no optional locks, no protocol (`GIT_ALLOW_PROTOCOL=none`, which also stops a partial clone from fetching).
- Titles, paths and errors are data: shown as text, control characters removed in the terminal.
- A repository gets 30 seconds. After that its row says "too slow".

### 5. The page
1. **Waits for you:** what waits for you, then what waits for anyone, oldest first. Each has its address, title, step and what is asked. With the cycle off: assigned issues. News addressed to you were here too, until "New for you" came (decision 17).
2. **At work:** each worktree, and a main checkout on an issue's branch: repository, issue, step, agent, last commit.
   - The issue comes from the branch (`work.Row.Branch`), the agent's name from the commits' `Agent:` line.
   - "Terminal open" when a tmux pane is in that folder. One `tmux list-panes -a` serves all repositories, and nothing shows without tmux. We cannot say that an agent *thinks* or is stuck, so we do not.
3. **Repositories,** by folder, with counts, or a reason: no board, not read, broken.
- A folder at any depth is the same page with fewer rows: `/home/#/gitlab.epfl.ch/lab-a`.
- **A new clone has no issues until its board is fetched,** as git does not fetch `refs/board`. Its row says "no board here yet: open it to look on origin".

### 6. Who "you" are
- Each clone's own `board.me`. When it has none, the login in `--me` or `GIT_BOARD_ME`. Without either, the page shows what waits for anyone, and says how to set it.
- For an organization you added (Part B), your login on that host comes from its token (`Me`, `forge/forge.go`). In a board without `board.me`, you are the person who has that account.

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

## Part B: organizations, news and search

### 12. Adding an organization
`git board home add gitlab.epfl.ch/lab-a`, or "Add an organization" on the page. It takes a GitHub organization, a GitLab group with its subgroups, or your own account, on any GitHub or GitLab host. An unknown host needs `--kind gitlab`.
- **First it says what it will do:** "294 repositories: 41 with a board, 12 archived. This makes 282 folders in ~/git/github.com/lab-a." You confirm.
- The list comes from the forge: `GET /orgs/{org}/repos`, `GET /user/repos` or `GET /groups/:id/projects?include_subgroups=true&with_shared=false`, 100 at a time. So 294 repositories are 3 requests.
- **As built (2026-12-27):** the sentence says also how many are forks and are cloned already. Between the look and the yes nothing is written.
- The organizations are in `home.toml` in your user config folder, each with the folder it was added to: home has no single root, as it runs on any folder. It holds no token. Tokens are found as today (ADR 0010). Without one for the host, home says how to log in: `git board forge login`.
- A name from a forge becomes a path only by the rules of #256: no `..`, no empty part, no control character. Home also refuses `.git`, a leading `-`, any part that starts with a dot (`.github`: the walk of decision 1 does not look there), a link or a repository on the way, and two names that differ only by capitals. The row says why.

### 13. What is on the disk

| Repository | In the tree | Where home keeps its news |
|---|---|---|
| Not cloned, with a board | a folder made by home: a real git repository, with its `origin` and `refs/board/*`, and no code | in that folder |
| Not cloned, without a board | the same folder, with `origin` only | home's cache: a copy of the forge's issues (decision 15) |
| Your clone, anywhere under the root | your clone, untouched | home's cache: a bare copy of the board, or of the forge's issues |

A clone outside the organizations you added stays as in Part A: read from the disk, never refreshed.

- **Tried:** 294 such empty folders take 12 MB and 1 s. This project's whole board (165 refs) comes in 0.5 s and is 1.4 MB.
- **The folder is a normal repository.** `git board ls` works there, offline. "Get the code" (`git board home get <address>`) runs `git fetch` and `git switch`. A person can do the same by hand. Tried: the result is a normal clone, and its board is there already.
- **Once it has code, the folder is yours.** Home stops writing there and treats it as your clone.
- **Only an `https` origin is written.** A person who uses ssh has an `insteadOf` in their git config, which counts here too.
- Home knows its folders from its own list, in its cache, never from a mark inside them: a copied folder could bring such a mark. If the list is lost, they count as your clones, and nothing breaks.
- **Your clone and home's copy make one board.** The copy fetches from the forge and from your clone, and `Merge` joins them, as for two machines. Tried: reading a clone that way changes no file in it, and starts no hook or program that its config names. The row says "2 issues have news that your clone does not have". Opening that board brings them from home's copy first: no forge is asked, and the name in your `origin` does not count.
- **The settings of a board** are in `.git-board.toml`, which comes with the code. For a folder without code, home reads that one file from the default branch through the forge's API, and keeps it in `.git/board/home-settings.toml`. git-board reads it from there while the folder has no commit. Decision 4 applies to it.
- **A clone made by you first,** by `git clone` or an agent, is found by the address of its `origin`. No second folder is made. If another thing is at the place, home leaves it and says so.
- PostgreSQL and Markdown boards of a clone: as in decision 3. Without the code, a Markdown board can't be seen. The row then shows the forge's issues.

**When the list changes.** Home knows a repository by the forge's permanent id, not by its name.

| On the forge | Home does |
|---|---|
| New | makes its folder at the next refresh |
| Renamed or moved | moves its own folder, also when two names change places. A name that another repository takes makes no mix (2026-12-27): a folder is of the id it was made for, a clone of the id home read for it, and in doubt nothing is fetched. Your clone stays, and the row shows the `git remote set-url` line to run |
| Archived | no folder, listed as archived; "Get the code" makes the folder (its issues are read once with step 11) |
| A fork | listed as a fork. Its issues are read only if it has a board, or its issues are on |
| Deleted, or no longer readable | a forge says 404 for both, so the row says both. What was read stays, marked, until you remove it |

`home rm <organization>` deletes the copies and the folders home made. It keeps each folder with code, with another file, with a changed git setting, or with an issue not sent (`Ahead`, `store/git/remote.go`), and names them.

### 14. The refresh
`git board home refresh [address]`, or "Refresh". An open and visible page also does it every 15 minutes (question 1). No service runs when home is closed.
1. The list of repositories, one request for 100.
2. The boards: `git fetch` of `refs/board/*` for those known to have one, 8 at a time. One look at a remote took 0.37 s here, so 41 boards take about 2 s, and all 294 about 14 s. Those without a board are looked at once a day.
3. The forge's issues that changed (decision 15).

Security findings are not part of it, neither a clone's own nor those of a private place (#252).

- **One API request at a time for each host,** as GitHub asks. Several hosts go on side by side.
- (With step 11, which is the one that needs many requests; until then a refresh is one for each 100 repositories, and one for each board that changed.) **Home uses half of the hour's limit at most,** so that your syncs and agents keep the rest. It reads what is left from each answer. GitHub gives 5,000 an hour for each user. GitLab's limit is off by default on a self-hosted server, and is 7,200 an hour when an administrator turns it on.
- Today the adapters sleep until the limit ends (`forge/github/github.go:952`). Home hears that wait (`WithWaits`, `forge/wait.go`), stops this host and says: "GitHub asks to wait until 14:32. You see the state of 13:50."
- **The fetch trusts nobody.** Home runs it only in repositories it made, with an address it built from the host you named. From a forge only `https` and `ssh`, no redirect, no hook, objects checked, no prompt, 120 seconds at most. It never fetches inside your clone: a copied `.git/config` could name a program or send a login elsewhere.
- **As built:** a login goes in the environment of one git, for its host alone. After 8 failures in a row the rest waits for the next refresh. What a person wrote in a folder of home's and did not send is never deleted, also when the forge's board was started over.
- Only one refresh runs at a time. It can be stopped at any point, and the next one goes on from there.

### 15. A repository that does not use git-board
Its issues are read from the forge, into a copy in home's cache, by code that exists: `store/forgecopy` and `issuesync.Pull`. So lists, news and search work as for a board. Nothing is made on the forge, and no board is started there. `issuesync.Push` is not reachable from home.

**The list first.** One request for the whole organization says which repositories changed: `GET /orgs/{org}/issues?filter=all&state=all&since=…`, or `GET /groups/:id/issues?updated_after=…`. Only those are then read, with today's `Issues(since)`: title, text, state, labels, people.

**The comments after.** Today a pull reads the comments of each listed issue (`pullFrom`, `sync.go:697`). A new option leaves them for later, and home notes which are missing:
- at once: the issue you open, and those where you are the author, an assignee or mentioned;
- then in the background, newest first, with the requests that are left;
- GitHub gives all comments of a repository in one listing, with `since`. GitLab needs a request for each issue, and none when `user_notes_count` is 0.

Counted, not measured: 30,000 issues with 60,000 comments on GitHub are about 1,500 requests, so the first read ends in the first hour. After that a quiet refresh is about 5 requests, and an unchanged answer (304) costs none. On GitLab, 10,000 commented issues are 10,000 requests: some hours, in the background.

- **As built (2026-12-27):**
  - A repository is asked by the forge's id for it, never by its name (`GET /repositories/:id/issues`, `GET /projects/:id/issues`), and each request is a `GET`. A page starts at the time of the last change that was read, so a stop loses nothing.
  - GitHub's reference has only `/repos/{owner}/{repo}/issues`. The address by id is in its guide to pagination, in the links between pages. Where it answers 404, home reads the repository at the name, compares the id, and only then asks by the name, each time. `since` is documented as "after the given time", so a second before is asked. GitLab documents `closed_at`, `project_id`, `user_notes_count` and `web_url` in its lists.
  - Not tried on a real forge, so a wrong guess has to be harmless: an issue whose page is not of the repository asked for is an error in the row, and nothing of that page is taken. Pages in another order than asked for are read one by one to the end. An organization's list that does not say whose its issues are is not used.
  - Issues of a repository that is archived are not in "Waits for you" or "Waits for anyone". Search, `show`, the counts and the news have them.
  - The lock of the refresh is held to its end: "Get the code" and `home rm` say what they wait for and how to stop it.
  - The organization's one list says what changed. Each repository is asked itself once a day too, as that list can lack some. An account has no such list: there each repository is asked at each refresh.
  - GitHub's one list of comments has no "newest first" that can go on after a stop. So the issues that concern you are asked first, one by one, and then each repository's list from the oldest change, the repository that changed last first.
  - One refresh reads 100 pages of a repository at most, and asks 1,000 issues for their comments one by one.
  - A repository that was renamed is read again: its copy has the old addresses.
  - An issue that you open does not ask for its comments: reading is from the disk (rule 2). The page says that they are not read yet.
- Confidential issues and internal notes are left out, as in a sync today.
- **A repository with a board is read from its board only.** The forge can have newer issues that nobody has synced. The row says "GitHub has news that this board does not have", and opening the board is the place to sync.
- The first person who starts a board there changes the row at the next look. The copy is then deleted.

### 16. Reading an issue in home
Search and news need a page for an issue that has no board to open. `#/issue/<address>` and `git board home show <address>` show the title, fields, text and comments, from the disk.
- It is read-only. The buttons are "Open its board" (decision 7) and "Open on GitHub". A repository without a board has the second only.
- Pictures are links, so that reading tells no other host.
- An issue without an address is named by its repository in the tree and its number or id: `lab-a/notes#1f3c222`.
- This is also where #256 looks for an address of another repository. Its answer "elsewhere" gets one more line: `git board home show <address>`.

### 17. What is new, and addressed to you
**Home finds it itself, from the disk.** The inbox has the rules already: mentions, assignments, comments and status changes of issues you follow, in the last 14 days (`Rows`). They run on each board and each copy, so they work offline, and they are the same on GitHub, on GitLab and in a board. The page gets one more list after "Waits for you": **"New for you"**, by repository, newest first. The command is `home news`. **No issue shows in both** (2026-12-26): what is new on an issue that waits for you is in its row there, and "New for you" has the rest. The JSON has both: `news` is all, `waits: true` on those, and `new` in the row that waits.
- **Measured**, 200 boards with about 50 new issues each, 4 cores: a new process takes 3.5 s for all rows, 2.8 s without news. A running home reads the marks only: 0.03 s.
- An issue that is in two places, such as a board and its mirror, shows once. Its permanent id, or git-board's marker in the forge's text, says that it is the same.

**The forges' own lists are a second source,** for what no issue tells: a review that is asked of you, or an answer in a pull request (question 3). They are links to the forge, in their own group.

| | GitHub `GET /notifications` | GitLab `GET /todos` |
|---|---|---|
| Token | a classic token with `notifications` or `repo`. The documentation says that no other kind works | `read_api` or `api` |
| Cost | one request, nothing when unchanged, not more often than `X-Poll-Interval` | one request, 300 a minute at most |

**As built (2026-12-27).** The request has the whole account, and the page only what is in the organizations that were added; the others are a number with a link. Issues and pull requests alone; GitHub's `subscribed` (a repository only watched) is left out. The links are made from the added host and the number, so no address that a forge says is opened. GitHub is asked with `If-Modified-Since`, and whole once an hour, as its "nothing new" does not say what was read there. The list comes last in a refresh, gets 20 seconds, and fails no refresh. A mark is kept for 180 days, as a forge keeps an item longer than an inbox. Reading an issue in home reads its item too, when the item is not later than what was read.

With another token the group is missing, and the page says why. The rest works. Git-board's own login gives `repo` through an OAuth App (ADR 0010): if GitHub takes it there has to be tried.

**Marked as read** (`home read <address>` or `--all`, a click on the page, or opening the issue on the page; `home show` marks nothing, as scripts and agents use it):
- It is kept in `seen.jsonl` in your user config folder, a line for each act of reading (as built, 2026-12-26), under a lock, so that two processes lose nothing. A mark is dropped 15 days after the reading, or after the last event read when that is later: the inbox looks 14 days back, so nothing read comes back. **Not in your clone, not in the board, not on a forge** (question 2).
- **An unread event is never lost; one shown twice is better** (review, 2026-12-26). A mark has the ids of the events, as the inbox keeps them, and never a time up to which all is read: a sync can bring an older mention later. The page sends back the ids it showed, so what comes between its drawing and the click stays new. `home read <address>` marks what is there at that moment.
- A forge's copy that is built again gets new ids. So its marks also have the address, and a hash of what each event is: kind, author, time, text. An event edited since then is new again.
- On another board that mirrors the issue, only the events that the one read has too are read, by the same hash, and only when you have the same login or name there.
- A mark names who read: the person of the board, or the login on a copy. A person and an agent on one account each have their own news.
- A board's own inbox also reads this file, and home reads each clone's inbox. So an issue read in one place is read in the other, on this computer.

### 18. Search across all
One box at the top of the page, and `git board home search "<filter>"`.
- **The same language as today,** read by the same parser: `is:open assignee:@me export`, `label:bug`, `updated:>@today-7d`, `in:comments`. Home adds one word: `repo:lab-a/project`, or any folder of the tree, `repo:gitlab.epfl.ch/lab-a`. On a folder's page, the search is in that folder.
- **It asks each repository's own view and joins the answers.** No common index is made. So the fields of each board keep their meaning, one broken view hides nothing, and the cache keeps one folder for each repository.
- **Measured** with today's code, 300 boards with 30,000 issues, one process, 4 cores: **0.38 to 0.47 s** for each filter tried, with up to 28,000 answers. The full-text part alone takes 0.14 s. Building all the views took 2.6 s, and their text index 4.7 s more, so the refresh builds both before you search.
- Target: 0.5 s for that size, and answers appear as they come. Searching never asks the network.
- Newest first, 50 at a time, each with its address, title and state. The end says what is missing: "Not searched: lab-a/old (broken). The comments of 1,240 issues are not read yet."
- **Measured** as built, 200 boards with 20,000 issues, a running home, 4 cores: 0.11 to 0.21 s. A `home search` in the terminal opens every board first: 1.4 s, and 9 s the first time, which builds the text indexes (on a busy machine).
- A repository without a board has labels and no fields, so `status:ready` finds nothing there. The help says so.

### 19. Every surface

| | Page | Command (and `:` in the terminal UI) |
|---|---|---|
| Add and remove an organization | `POST`, `DELETE /api/home/organizations` | `home add`, `home rm` |
| Refresh, and stop | `POST`, `DELETE /api/home/refresh` | `home refresh` |
| Get the code | `POST /api/home/get` | `home get` |
| Read an issue | `GET /api/home/issue` | `home show` |
| News, and mark as read | `GET /api/home` (its `news`), `POST /api/home/read` | `home news`, `home read` |
| Search | `GET /api/home/search` | `home search` |

Each prints `--json`. Exit 0 when a forge does not answer and the disk does: a line on stderr says how old the answer is. A repository is always named by its address, never by a path. A folder that is called `add` is written `./add`.

## Steps
Each step is one pull request. **Steps 1 to 6 are Part A and can be released alone.** Steps 7 and 8 need no organization: they work on the clones you have.

1. **Find.** New `home/find.go`, its row in `layers_test.go`. Tests: worktrees, bare, submodule, link loop, no permission, limits, new clone.
2. **Open without writing.** `app/app.go`, `store/{md,forgecopy}`, `tools/code/code.go`, the git environment. Tests: every file's name, size, time and content is the same before and after, for each datastore; a hook, `fsmonitor`, merge driver and `.git-board.toml` command that would leave a file leave none; a write is refused; no network call.
3. **The rows.** `home/rows.go`. Tests: cycle on and off, no `board.me`, a broken board beside good ones, no board, PostgreSQL, two repositories with the same `#12`. A benchmark with 200 repositories, its numbers in `testdata/perf/budgets.txt`.
4. **The command.** `surface/cli/home.go`, `home ls`, its golden output, tmux through a fake.
5. **The page.** `surface/http/home.go` (`GET /api/home`, `POST /api/home/open`), `web/src/pages/HomePage.vue`, one entry in `web/src/main.ts`. Tests: other hosts and origins refused, a path refused, a running board used again, children stopped; one short browser case.
6. **The docs.** `docs/guide/home.md`, `docs/rewrite/api.md`, `docs/spec/surfaces.md` (missing count stays 8), `docs/prd/home.md`.
7. **Read an issue, and search.** `home/{issue,search}.go`, `surface/cli/home.go`, `surface/http/home.go`, `HomeIssue.vue`, the search box, `web/src/filterhelp.ts`. Tests: each filter word gives what `ls` gives in each repository; `repo:`; a field that two boards define differently; a broken view; no network call; an address of #256 from another repository. The budget `300r/home/Search`, 0.5 s.
8. **What is new, and read.** `home/{news,seen}.go`, `domain/issues/inbox.go`. Tests: two boards with one mirror; read here and read there; a copy built again; a clone's files unchanged; the 14 days.
9. **Add an organization, and its folders.** New `forge/{github,gitlab}/group.go`, `home/{organizations,folders}.go`, `app/app.go` (settings of a folder without code), `forge/fake`, `forge/forgetest`. Tests: 294 repositories in pages, subgroups, a host with a port, no token; each hostile name; each row of the two tables of decision 13; an existing clone; `home rm` keeps an issue that is not sent.
10. **Refresh the boards, and get the code.** `home/{refresh,copies}.go`, `store/git/remote.go` (the environment of a fetch). Tests on real repositories: a clone's files are the same before and after; clone and forge joined, both changed; a clone whose config names a hook, an `sshCommand` or a proxy starts nothing; a redirect refused, so that a login never leaves its host; cut in the middle, then again; a slow host beside a fast one.
11. **Issues from the forge.** `domain/issues/issuesync/sync.go` (comments later), `home/forgeissues.go`. Tests on the fake: **every request is a read;** list first, then comments; half the limit; 304; a limit reached is said and does not wait; a comment that comes later is not a duplicate; an organization of 294 with the number of requests held; a repository that gets a board.
12. **The forges' own lists.** `forge/{github,gitlab}/notifications.go`, `home/news.go`. Tests: a wrong token; unchanged; the poll interval kept; an issue that home already shows comes once; nothing is marked there.
13. **The docs.** `docs/guide/home.md`, `docs/guide/forges.md` (tokens), an ADR with the rules above, `docs/spec/places.md`.

Each step that adds a route or a command adds its row to `docs/spec/surfaces.md` and `docs/rewrite/api.md`: the count of missing features stays 8. Steps 7 to 12 each have one short browser case. A live try on the scratch forges of `CONTRIBUTING.md` ends steps 9 to 12. No new dependency.

## Risks
- **The rows can be older than the forge.** In Part A home does not fetch, and it does not know pull requests. It can say "open a pull request" when one exists. The page says "from this computer, without pull requests".
- **Another way to open a board can write again one day.** The test of step 2 compares whole folders, so it finds it.
- **Private texts of a whole organization on one laptop.** This is the same as cloning, with less effort. The cache is for your account only (0700), and a lost access does not delete what was read. The page says what `home rm` removes.
- **The first read of a large GitLab group takes hours.** Until then, a search in comments is not complete, and it says so.
- **A board that nobody syncs hides new forge issues.** The row says it, but "New for you" does not have them. The forges' own lists cover a part of it.
- **`GET /orgs/{org}/issues` may leave out a repository** where you are no member. If the live try shows that, home asks each repository instead: 294 requests, most of them unchanged and free.
- **An old organization can have a huge repository or a hostile one.** Time limits, checked objects and no code by default hold both.

## Questions for the owner
1. **"Waits for you" also holds what waits for anyone?** **Recommended: yes, after yours.** You work alone with agents, so most steps wait for "anyone". **Answer (2026-12-26): yes, after yours.**
2. **A click may start a repository's board?** The other way is to show a command to copy. **Recommended: start it.** Home stays read-only, and the page says what opening does. **Answer (2026-12-26): yes, one click starts it.**
3. **The cache holds issue texts, private ones too, in your user cache folder, outside the repositories. Fine?** Without it, each start reads everything again. **Recommended: yes,** for your account only. **Answer (2026-12-26): yes, for your account only.**

**For Part B:**
1. **May an open home page look for news by itself, every 15 minutes, in the organizations you added?** The inbox of one board has no timer: a person asks, by an earlier decision (`docs/prd/inbox.md`). **Recommended: yes.** News that you must ask for is not a notification. It only reads, it stops when the page is closed or hidden, and a switch turns it off. **Answer (2026-12-26): yes.**
2. **When you mark an issue as read in home, should GitHub or GitLab mark it too?** **Recommended: no, not now.** Then home writes nothing on a forge, which is a rule that is easy to trust. The cost: you may see an item twice, here and on the forge's page. **Answer (2026-12-26): no, not now.**
3. **Should "New for you" also show reviews and pull requests from the forges' own lists?** They are not issues, and home can only link to them. **Recommended: yes, in their own group.** A review that waits for you is what a person must not miss. Without it, step 12 is not needed. **Answer (2026-12-26): yes, in their own group.**

## Checked, and not checked
- **Read in the documentation:** the GitHub and GitLab addresses, parameters and limits named above, and that a 304 is free on GitHub.
- **Not found there, to try live:** that the issues of a GitLab group include those of its subgroups (else home asks each subgroup); that GitHub's notifications take the token of an OAuth App; how `gitlab.epfl.ch` sets its limits.
- **Not tried:** any request to an organization or group. This session could not reach one.

## Not in this plan
Writing or commenting from home, a login, PostgreSQL rows, the content of pull requests, webhooks, a service that runs without the page, a shared home for a lab, an agent's state through wtx, one server for all full boards. The hosted service (#1) can reuse decisions 12 to 18.

# What each surface does

The web page, the command line and the terminal UI are three ways to the
same board. A person or an agent finds the same features in each. Every
surface calls `app`, so a rule is written once ([How the data
flows](data-flow.md)).

This page lists each feature with its place on each surface. A test reads it
(`TestSurfaces`, `surface/cli/surfaces_test.go`). It fails when:

- a route of the server, or a command, is not in the tables;
- the tables name a route, a command or a key that does not exist;
- a feature has no page or no command, and the row does not say so;
- the count of missing features is not the one in the test. The count only
  goes down: a new feature comes on every surface.

**The terminal UI** runs any command on the selected issue: `:`, then the
command, with `.` for the issue (`: cycle . approve-plan`). So a feature with
a command is in the terminal UI too. The last column names the keys that are
quicker.

In a cell, **missing** is work to do. **None** is a choice, with its reason.

## Issues

| Feature | Page | Command | Terminal UI |
|---|---|---|---|
| List and filter issues | `GET /api/issues`, `GET /api/issues/batch`, `GET /api/issues/ids`, `GET /api/labels`, `GET /api/fields` | `ls`, `view`, `labels` | `f`, `s`, `c` |
| Read an issue | `GET /api/issues/{id}` | `show`, `get` | `enter` |
| The issues it names, and those that name it | `GET /api/issues/{id}/linked` | `show` | |
| Open an issue by any name, a full address too | `GET /api/issues/find` | `show` | |
| Its history | `GET /api/issues/{id}/log` | `log`, `diff` | |
| Create | `POST /api/issues` | `new` | `n` |
| Change its fields, title, text and status | `PATCH /api/issues/{id}` | `set`, `edit`, `move`, `close`, `reopen` | `e` |
| Delete | `DELETE /api/issues/{id}` | `delete` | |
| Undo the last change | `POST /api/issues/{id}/undo` | `undo` | |
| Comment, edit and delete a comment | `POST /api/issues/{id}/comments`, `PATCH /api/issues/{id}/comments/{comment}`, `DELETE /api/issues/{id}/comments/{comment}` | `comment` | `m` |
| Follow | `GET /api/issues/{id}/follow`, `PUT /api/issues/{id}/follow` | `follow`, `unfollow` | |
| Attach a file | `GET /api/uploads`, `POST /api/uploads` | missing | |
| Rename a value on every issue | `POST /api/fields/{name}/migrate` | `labels rename` | |
| What needs you, and what changed | `GET /api/inbox`, `POST /api/inbox/seen` | `status` | |
| What waits in all the repositories of a folder | `GET /api/home`, `POST /api/home/open`, `POST /api/home/code`, `POST /api/home/enter` (a server of its own) | `home`, `home ls` | |
| Find a repository by what it is, with its picture | `GET /api/home`, `GET /api/home/icon` | `home repos` | |
| Open a repository or a worktree in your editor, terminal or files, and choose them | `POST /api/home/start`, `GET /api/home/programs`, `PUT /api/home/programs` | `home open`, `home programs` | |
| What is new for you in all of them, and in the forges' own lists, and mark it as read | `GET /api/home`, `POST /api/home/read` | `home news`, `home read` | |
| Search all of them, and read an issue of one, with a board or without | `GET /api/home/search`, `GET /api/home/issue` | `home search`, `home show` | |
| Choose the folder of your repositories | `GET /api/home/folder`, `PUT /api/home/folder` | `home folder` | |
| Add an organization to a folder, and take it out | `POST /api/home/organizations`, `DELETE /api/home/organizations` | `home add`, `home rm` | |
| Fetch what is new in the organizations, with the issues of repositories without a board, and stop it | `POST /api/home/refresh`, `PUT /api/home/refresh`, `DELETE /api/home/refresh` | `home refresh` | |
| Sync all the boards of an organization, after one question | `POST /api/home/sync` | `home sync` | |
| Get the code of a repository of an organization, or of all of them | `POST /api/home/get` | `home get` | |
| Get the code of any repository | `POST /api/home/clones` | `home clone` | |
| Open home in a window of its own, and stop it | `POST /api/home/stop` | `home app`, `home stop` | |
| Put git-board among the computer's applications | none: it makes the icon that opens the page | `home install` | |
| Start home with the computer, and turn its notifications on or off | `GET /api/home/settings`, `PUT /api/home/settings`, `POST /api/home/notifications` (shows one) | `home settings`, `home install` | |
| Who you are on each forge, and a login to one | `GET /api/home/logins`, `POST /api/home/logins`, `GET /api/home/logins/device`, `POST /api/home/logins/device` | `home login` | |
| Serve the boards of organizations to people who log in at the forge | `GET /api/library` (a server of its own) | `library`, `library prepare` (sets up a Forgejo for it) | |
| Look for new projects on that server, and start a board in one without | `POST /api/library/look`, `GET /api/library/bare`, `POST /api/library/start` | none: in a clone, `push` starts a project's board | |
| Save the Forgejo of the chart in a file, and put it back | none: it reaches the cluster with your own kubectl | `library backup`, `library restore` | |
| Search the boards of that server | `GET /api/library/search` | missing: `home search` does it in your own clones | |
| Remove a clone's code, when all of it is on its origin | `DELETE /api/home/clones` | `home declone` | |
| Send the branches and tags that are only here | `POST /api/home/sends` | `home send` | |
| Say what kind a repository is | `PUT /api/home/kinds` | `home kind` | |
| Say which repositories have a copy on another forge, make them, and fill them | `GET /api/home/copies`, `POST /api/home/copies` | `home copy` | |
| Fork a repository to your own account, and get its code | `POST /api/home/forks` | `home fork` | |
| Run what a repository's files say starts, installs, builds or tests it | `GET /api/home/recipes`, `POST /api/home/recipes` | `home run` | |
| Make a worktree for a branch | `POST /api/home/worktrees` | `home worktree` | |
| Remove the worktrees that are done | `GET /api/home/tidy`, `POST /api/home/tidy` | `home tidy` | |
| Choose the theme of the pages, the own one or the desktop's too | `GET /api/home/looks`, `PUT /api/home/looks`, `GET /api/looks`, `PUT /api/looks` | `home theme` | |
| What the inbox tells, and mark one issue read | `PUT /api/inbox/settings` | missing | |
| Write the issues as files | `GET /api/export/markdown` | `export` | |
| Read issues from files | missing | `import` | |
| Insights | `GET /api/insights` | `insights` | |

## The development cycle

| Feature | Page | Command | Terminal UI |
|---|---|---|---|
| The step of an issue, and each action | `GET /api/issues/{id}/cycle`, `POST /api/issues/{id}/cycle/{action}` | `cycle` | `y` |
| Publish a security finding, kept in this clone or held back by a sync | `POST /api/issues/{id}/cycle/{action}` | `cycle` | |
| Set up the checks, and who signs | `GET /api/cycle/setup`, `POST /api/cycle/setup`, `POST /api/cycle/signers`, `DELETE /api/cycle/signers` | `cycle setup`, `cycle signers` | |
| The private place of the security findings | `GET /api/cycle/setup`, `POST /api/cycle/setup` | `config set`, `cycle setup`, `sync` | |
| Run the checks and suites | `POST /api/issues/{id}/tests/run` | `verify` | |
| Read what a check's run printed | `GET /api/tests/log/{log}` | `verify` | |
| Edit the plan before its approval | `GET /api/issues/{id}/cycle/plan`, `POST /api/issues/{id}/cycle/{action}` | `cycle` | |
| The changes of the issue's branch | `GET /api/issues/{id}/cycle/changes`, `GET /api/issues/{id}/cycle/changes/file` | none: `git diff` shows them, and `cycle` names the branch | |
| The Work page: every issue's step | `GET /api/cycle` | missing | |
| The worktrees of the clone, by issue: see, open, make | `GET /api/worktrees`, `POST /api/worktrees`, `POST /api/worktrees/open` | `home ls`, `home open`, `home worktree` | |
| The issue's branches, and the next one | `GET /api/issues/{id}/branches`, `POST /api/issues/{id}/branches` | `branch` | |

## People

| Feature | Page | Command | Terminal UI |
|---|---|---|---|
| Who you write as | `GET /api/me`, `PUT /api/me`, `GET /api/people`, `GET /api/people/all` | `me` | |
| Who can sign a change, and what this computer signs | `GET /api/keys`, `POST /api/keys`, `PATCH /api/keys`, `DELETE /api/keys` | `keys`, `keys add`, `keys remove`, `keys end`, `keys sign`, `keys require` | |
| Link a forge account, and join two persons | `POST /api/people/{id}/accounts`, `DELETE /api/people/{id}/accounts/{server}/{account}`, `POST /api/people/{id}/same` | missing | |

## Sync, forges and datastores

| Feature | Page | Command | Terminal UI |
|---|---|---|---|
| Sync | `GET /api/sync`, `POST /api/sync`, `DELETE /api/sync` | `sync`, `forge pull`, `forge push`, `forge sync` | |
| The git remote | `POST /api/remotes/{name}/{action}` | `fetch`, `pull`, `push` | |
| Read the forges by itself | `POST /api/sync/read`, `PUT /api/sync/alone` | `sync` | |
| Copies of the whole project | `GET /api/copies`, `POST /api/copies`, `DELETE /api/copies`, `POST /api/copies/use`, `GET /api/copies/choices`, `POST /api/copies/make`, `POST /api/copies/share`, `POST /api/copies/login`, `POST /api/copies/login/device` | `copy`, `copy add`, `copy fill`, `copy share`, `copy rm`, `copy use` | |
| Add a git remote | `POST /api/remotes/{name}` | none: `git remote add` does it | |
| Start over | `POST /api/remotes/{name}/start-over` | `reset` | |
| The logins | `GET /api/forges/auth`, `GET /api/forges/credentials`, `POST /api/forges/auth`, `POST /api/forges/auth/device`, `GET /api/forges/auth/device`, `POST /api/logins/check` | `forge login`, `forge status` | |
| Let gh hold the login | `POST /api/forges/{name}/use-gh` | none: `gh auth setup-git` does it | |
| Add, change and remove a forge | `POST /api/forges`, `PATCH /api/forges/{name}`, `DELETE /api/forges/{name}` | `forge backup`, `config set`, `config unset` | |
| The GitHub Project | `GET /api/github-project`, `GET /api/github-project/choices`, `PUT /api/github-project`, `POST /api/github-project/fit`, `POST /api/github-project/resolve` | `project pull`, `project push`, `project sync`, `project ls`, `project configure`, `project fit`, `project resolve` | `i`, `o` |
| Where the board is kept | `GET /api/datastore`, `PUT /api/datastore`, `POST /api/datastore/copy` | `datastore`, `datastore copy` | |
| Throw a forge-only board's copy away | missing | `datastore drop` | |

## The project

| Feature | Page | Command | Terminal UI |
|---|---|---|---|
| Start a board | `GET /api/state`, `POST /api/config/init` | `state`, `init` | |
| The project's file | `GET /api/config`, `PUT /api/config`, `PATCH /api/config` | `config`, `config get`, `config set`, `config unset`, `config list` | |
| The file's schema version | none: an old file opens, and a newer one says so | `config schema`, `config upgrade`, `config downgrade` | |
| Check the board against the file | missing | `lint` | |
| Project numbers | `GET /api/numbers`, `POST /api/numbers` | `numbers`, `numbers init` | |
| Sprints | `GET /api/config`, `PATCH /api/config` | `sprint ls`, `sprint current`, `sprint next`, `sprint previous`, `sprint new` | |
| A sprint's report | none: Insights shows it | `sprint report` | |

## Releases

| Feature | Page | Command | Terminal UI |
|---|---|---|---|
| What runs where | `GET /api/releases`, `GET /api/releases/{tag}`, `GET /api/deployments` | `release`, `release status`, `release notes` | |
| Cut, promote, yank and adopt | `POST /api/releases`, `PATCH /api/releases/{tag}`, `GET /api/releases/discover` | `release cut`, `release promote`, `release yank`, `release adopt` | |
| Edit a release's notes, and comment on it | `PATCH /api/releases/{tag}`, `POST /api/releases/{tag}/comments` | missing | |
| Deploy, and roll back | `POST /api/environments/{env}/deploy` | `deploy`, `release rollback` | |

## What only one surface needs

| Feature | Page | Command | Terminal UI |
|---|---|---|---|
| The page's own reads: the board, its changes, its pictures, a preview of Markdown | `GET /api/board`, `GET /api/snapshot`, `GET /api/changes`, `GET /api/events`, `GET /api/media`, `POST /api/markdown`, `POST /api/slow` | none: a command reads the board itself | |
| Open the page or the terminal UI | none: it is open | `serve`, `tui`, `completion` | `q` |

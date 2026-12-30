---
type: Specification
title: What GitHub, GitLab and Forgejo need
description: What the adapters of GitHub, GitLab and Forgejo read, write and work around.
tags: [spec, sync, forges]
---

# Forges

An adapter speaks to one forge's API for sync. This page says what
each needs: GitHub and GitLab as checked live for the git-bug fork that came
before the core, Forgejo as seen on a Forgejo 15 and a Gitea 28. [Sync](sync.md) gives the rules they serve, and
[Where a value lives](places.md) the model they serve it in: one truth,
many mirrors, the three decisions that place a value, and the
agreement that makes a mirror reversible.

An adapter implements the core's `forge.Forge` and passes its conformance
suite, `forge/forgetest`, over a fake forge served as that forge's
API. The adapter, not the engine, applies its listing margin, paces its
writes and retries a rate limit. It maps the forge's answers to the core's
errors: refused for good, not found, confidential, and no token.

## Accounts and tokens

Sync acts on a forge through accounts: the posting account, from
git-board's settings, and the people who have a token of their own there
(see [Posting for people without a token](sync.md#posting-for-people-without-a-token)).

- **A token** comes from an environment variable, when it is set and the
  forge's host is the one the variable is for, as in CI. Otherwise it comes
  from git's credential helper for the forge's host, with the account as
  `username`:

    ```sh
    printf 'protocol=https\nhost=gitlab.epfl.ch\nusername=guilbep\n\n' | git credential fill
    ```

    A helper with nothing for that username is asked once more without
    it, as a keychain keeps a host's token without one, unless the first
    call timed out. A person's token counts only when the forge says it
    is theirs.

- **On GitHub, the first token that GitHub accepts is used.** The
  sources are the environment variable for the host, then the helper,
  then `gh auth token --hostname <host>`. gh runs only when it is on
  `PATH`, never prompts, and is given up after 10 seconds. It runs without
  `GH_TOKEN`, `GITHUB_TOKEN`, `GH_ENTERPRISE_TOKEN` and
  `GITHUB_ENTERPRISE_TOKEN`, so it gives its stored login and not a
  token the shell exports. Its answer is kept for one minute.
    - The sources give one token, or the same token: it is used, and
      GitHub is not asked.
    - The sources give two or three tokens: git-board asks GitHub once
      per process and per token whether it refuses the token
      (`GET /user`), in the order of the sources. A 401 means refused,
      and the next token is tried. Any other answer, a network error
      included, keeps the token. The last token is used without a
      question.
    - A refused token never hides a working token, whichever source
      holds it. A login made in the page works at once, with no restart
      of the server, when the environment holds a refused token.
    - gh's token serves the account gh is logged in as. It counts for
      another account only when GitHub says it is that account's.
    - Settings › Sync › Tokens says which source gives the token, and
      says when gh's login replaces a refused helper token.
    - The question to GitHub is given up after 5 seconds.

- **The server knows which logins are bad.** `git board serve` asks
  each syncing forge once at startup, in the background, whose its
  posting token is: the same question as **Check** in Settings › Sync ›
  Tokens, given up after 10 seconds. It asks again after a login or a
  stored token, after **Check**, and when a page gets the focus back a
  minute or more after it opened (`POST /api/logins/check`, at most once
  a minute). A 401 from GitHub during use marks the token refused at
  once. A missing token counts only on a forge of `.git-board.toml`.
  A network error or another answer is unknown, and says nothing.
  `GET /api/sync` carries the bad logins as `logins`, and a change is a
  `sync` event, so a page asks nothing more.
    - The header shows one pill beside the Sync link, for example
      "GitHub: log in". On github.com, its click starts the login in the
      browser. Elsewhere, it opens Settings › Sync at the Tokens table.
    - `POST /api/sync` refuses a run with code `login` (409) when a
      forge it needs has a bad login. The Sync page holds the run back
      first, shows the same login button, and starts the run once after
      the login.
    - A Tokens row whose helper token GitHub refuses offers
      **Let git use gh's login**. Its click runs
      `gh auth setup-git --hostname <host>` on the server, with the same
      environment as `gh auth token`, for 10 seconds at most. This
      changes `~/.gitconfig`: git asks gh for the token from then on.
      The route answers on loopback only, takes nothing from the page,
      and the page sees no token.

- **The credential helper never prompts.** Each call to it, `fill` and
  `approve` alike, runs with `GIT_TERMINAL_PROMPT=0`, an empty
  `GIT_ASKPASS` and `GCM_INTERACTIVE=never` (Git Credential Manager's sign-in
  window), and is given up after 10 seconds: a helper that hangs is no
  token, and the run goes on, its lock released at its end.

- **An environment token goes to its own host only,** because the
  settings live in the committed `.git-board.toml`, and a pull request
  that edits them must not send a token elsewhere:
    - `GITHUB_TOKEN` is for `github.com` and its API, `api.github.com`.
    - `GITHUB_ENTERPRISE_TOKEN` is for the host named by
      `GITHUB_ENTERPRISE_HOST`. If that is unset, it is never used.
    - `GITLAB_TOKEN` is for the host named by `GITLAB_HOST`, which is
      `gitlab.com` when unset.
    - Any other host gets its token from git's credential helper, or on
      GitHub from gh's login.
    - `GH_TOKEN` is never read.
    - A base URL must be `https://`. `http://` is accepted only for
      `localhost`, `127.0.0.1` and `::1`; any other makes the adapter
      refuse to start.

- **The core keeps no token,** in git or anywhere else. git-board's
  Settings stores a new one with `git credential approve`.
- **git-board's own calls to a forge** (its images, who can be assigned,
  pull requests) take their token by the same rule, through each
  adapter's `Token`.

## GitHub

The adapter is `forge/github`: a project `owner/repo` on github.com
or a GitHub Enterprise host. It speaks GitHub's REST API,
`https://api.github.com` or `https://<host>/api/v3`, plus one GraphQL
query for the times REST doesn't give.

- **The token** follows [Accounts and tokens](#accounts-and-tokens):
  `GITHUB_TOKEN` or `GITHUB_ENTERPRISE_TOKEN` for their own host, else
  git's credential helper for the host, with the account's login as
  `username`, else gh's login on the host, and never from a prompt. A person's token counts only when GitHub says it is theirs:
  `/user` must give their account's numeric id.
- **A forge issue's id is GitHub's numeric `id`.** REST names an issue by
  its number, which sync gives with the id (`forge.Ref`), from the link. A
  read whose issue has another id is not found.
- **The listing** is every issue updated since the last run, oldest first,
  a hundred a page. It starts a minute early: the last run's start is the
  local clock's, and `updated_at` is GitHub's. An issue or a comment that
  two pages both list counts once. It reads the issues and their times,
  a request per hundred, and no comments: an issue with comments is
  partial, and `Complete` reads them, a request per hundred comments, when
  the pull reaches it.
- **Pull requests are never synced.** GitHub's listing of issues holds them;
  the adapter leaves them out. GitHub has no confidential issues, so reading
  a pull request alone is the core's confidential error: sync never reads
  it.
- **Status and labels come from the issue,** not from its timeline. Some
  issues GitHub closes leave no closed event in the timeline
  ([git-bug#609][609]). And a timeline read page by page can miss items
  ([git-bug#1638][1638]). The status is `state`: an issue closed as not
  planned is closed.
- **The close reason is `state_reason`.** A closed issue's `not_planned`
  or `duplicate` reads as the label `closed-as:not-planned` or
  `closed-as:duplicate`. `completed` reads as no label. A `closed-as:`
  label added on the board writes its reason. One removed writes
  `completed`. The write sends `state: "closed"` with the reason, because
  GitHub ignores a reason alone. It goes only when the issue is closed as
  the adapter last read or set it. So a refused close is not made by the
  reason write. On an open issue an added reason is refused. A removed
  `closed-as:` label also goes as a label, for an issue that carries a
  real label of that name. GitLab has no close reason: there `closed-as:`
  stays a plain label.
- **A kind can be the issue type.** This needs the field's home `issue-type`
  ([Where a field goes on a forge](../guide/configuration.md#where-a-field-goes-on-a-forge)).
  Without it the adapter reads and writes no type and asks nothing more.
  With it, an issue's `type` reads as its kind's label. A type with no
  kind here, as Task, reads as nothing. An added kind label writes
  `"type": "<name>"` in one `PATCH`, and no label. A removed one writes
  `"type": null` when the issue has that type. It also goes as a label,
  so an old real label of that name leaves at the next change of the
  kind. A swap is one write. The adapter reads the organization's types
  (`GET /orgs/{owner}/issue-types`) once per run, at the first kind it
  writes. A kind whose type the organization lacks stays a label. A
  repository of a user has no types, so there every kind stays a label.
  A token refused the list (a 403) gives one warning, and the kinds stay
  labels. A type write GitHub refuses (a 422) is refused for that label.
- **A parent and blockers can be GitHub's links.** This needs the field's
  home `sub-issues` or `dependencies`. The default home of an issue field
  is `none`. Without a written home the adapter asks nothing more. The
  app resolves a value (`#N`, a project number, an id) to the issue it
  names, and that issue's copy on the exact repository of the table
  (`Board.LinkOut`). A value with no copy there is held, so it stays in
  git-board. The board's issues are read again after the sync posts an
  issue, so a parent posted earlier in the same run is found. A number
  read from GitHub comes back as the value the child stores for that
  issue (`Board.LinkIn`), else as the issue's project number, else its
  short id, else `#N` for an issue not on the board yet. A parent added writes
  `POST /issues/{parent}/sub_issues` with the child's database id. One
  removed writes `DELETE /issues/{parent}/sub_issue`. A blocker added
  writes `POST /issues/{n}/dependencies/blocked_by` with the blocker's
  database id. One removed writes
  `DELETE /issues/{n}/dependencies/blocked_by/{id}`. Removals go first,
  so a swap of the parent is one removal and one add. No link goes as a
  label. A read takes the parent from `parent_issue_url`, with no more
  requests. It lists the blockers only when `issue_dependencies_summary`
  counts some. A parent or a blocker in another repository reads as
  nothing. A real label of the field on GitHub is not read. A link that
  GitHub refuses (a 403, a 404 or a 422) is refused for that label, and
  the sync warns for that issue. A removal GitHub does not find is already
  done.
- **When a field last changed,** for [the later change](sync.md#the-four-cases),
  comes from one GraphQL query per page of issues: the body's
  `lastEditedAt`, the last rename and the last reopening. A closed issue's
  status changed at its `closed_at`. A field GitHub shows no change of
  changed at the issue's creation. A comment's edit is its `updated_at`,
  when that is after its creation. An issue whose comments or times fail to
  load is an error, never half an issue.
- **Where GraphQL is refused** (a proxy that lets REST through alone, or a token
  that may not), the renames and the reopenings come from the issues' events. REST
  doesn't say when a text was edited, so an issue that changed since it was opened
  has its `updated_at` for the text. When both sides changed the text, GitHub's
  can then win over a later one here, which stays in the issue's history. The
  GitHub Project, the pull request of a branch and the count of a label need
  GraphQL.
- **`\r\n` is read as `\n`.** A web edit leaves `\r\n`, which would break
  the blank lines around sync's header and marker.
- **80 writes per minute and 500 per hour.** The adapter leaves at least a
  second between two writes, as GitHub asks, which keeps under 80 a minute,
  and makes at most 500 in any hour. When GitHub still turns a request away for a
  rate limit, a 403 or a 429, the adapter waits and tries again, three
  times at most. It waits for `Retry-After` when given, else until
  `x-ratelimit-reset` when none is left, else a minute: the secondary rate
  limit gives no reset time. When a limit stops a run, the next one resumes
  from there, as sync records every write as it makes it.
- **A read is tried again after a 5xx or a broken connection, a write never
  is.** GitHub may have made it (see [Echoes](sync.md#echoes)). A read waits
  1, 2, 4 seconds and so on, up to 30, until the waits add up to 5
  minutes (`forge.Backoff`): long enough for a Wi-Fi drop or a laptop
  asleep. Each try has the client's own minute before it fails, so a run
  of hung tries takes longer than the waits. Each
  wait, and each rate limit's, is told to the run (`forge.Waiting`), and the
  progress says it: "GitHub doesn't answer: trying again in 30 s".
- **Errors.** A 404, a 410 and a redirect, as for an issue moved to
  another repository, are not found. A 403 and a 422 are refused, rate
  limits aside. A token GitHub rejects, a 401, stops the run when it is
  the posting account's; a person's is no token.
- **Labels are made as needed,** in GitHub's grey, before they are added.
  One write adds the labels; each removal is a write of its own. An added
  label GitHub leaves out, as it does without push access, is refused
  alone: the other adds and the removals still go.
  Removing a label the issue no longer has is no error.
- **Assignees go as logins,** the whole set in one write. The adapter
  reads back what GitHub kept: GitHub leaves out a user without access to
  the repository.
- **Visibility** is the repository's: `internal`, on an Enterprise, when
  its `visibility` says so, else private by its `private` flag, else
  public.
- **A login can be renamed,** so people are matched by the forge's numeric
  user id, never by login.

## GitLab

`forge/gitlab` is the adapter, over GitLab's REST API v4.

- **A project** is named by its numeric id or its path, on a base URL like
  `https://gitlab.epfl.ch`. Its key is the host and the project as named:
  `gitlab.epfl.ch/42400`. A numeric id outlives a rename or a move. A path
  doesn't, and a new key is a new sync entity.
- **Tokens** follow [Accounts and tokens](#accounts-and-tokens). The
  posting account's is `GITLAB_TOKEN` for its own host, else
  the credential helper's for the host, with the posting account's login
  as `username`. Another account's comes from the credential helper only,
  and counts once GitLab's `/user` says it is theirs. A helper's token for
  someone else, or one GitLab turns away, is no token. Asking the helper
  never prompts.
- **An issue's id is GitLab's `id`, its number the `iid`.** The API reads
  an issue by its iid only, which sync gives with the id (`forge.Ref`),
  from the link. Every write reads the issue first, and one whose issue has
  another id is not found.
- **Text edits leave no event.** A title or description edited on GitLab
  shows in the issue itself, and in a system note: `changed title from …`,
  `changed the description`. Sync finds the edit by comparing it with last
  seen. For [the later change](sync.md#the-four-cases), a title or a
  description takes its time from the latest such note, and the status from
  the latest state event. A field without one takes the issue's last
  update.
- **`updated_at` moves late,** so sync lists the issues updated from 2
  minutes before the last sync. Measured on gitlab.epfl.ch: after a label
  or assignee change, `updated_at` updates about once a minute at most. It
  hadn't moved 26 s after a change, and had 71 s after. Closing an issue
  always moves it. Without the margin, an issue edited right after a sync
  could carry a time earlier than that sync, and no later sync would pick
  it up. The margin costs a handful of issues re-read per sync.
- **Listings are read page by page,** 100 at a time, oldest first, up to
  the last `X-Next-Page`. An issue or a note listed twice, as a page read
  after a change can repeat one, counts once. The listing reads the issues
  alone: each is partial, and `Complete` reads its notes and state events
  when the pull reaches it.
- **Comments are the notes people wrote.** System notes are GitLab's own,
  and give only the change times above. Internal notes are for the
  project's members, so sync never reads them.
- **Line endings.** A web edit can send `\r\n`. Texts come back with `\n`,
  so that the blank lines around a header and a marker stay what sync
  wrote.
- **The free edition has one assignee per issue.** The others stay in
  git-board, with one warning. GitLab takes assignees only as the whole set,
  `assignee_ids`. So sync reads them, writes the set only when it changes,
  and reads back what GitLab kept. GitLab records an assignment only as a
  system note, so sync reads the assignees off the issue.
- **Labels go by name,** in `add_labels` and `remove_labels`. GitLab
  splits them at commas, and its labels hold none, so a label with a comma
  is refused, alone: the others are sent. So is an added label GitLab's
  answer leaves out.
- **Base URLs compare without their trailing slash.** `https://gitlab.epfl.ch`
  and `https://gitlab.epfl.ch/` are the same server, for projects and for
  tokens.
- **Visibility** is the project's `public`, `internal` or `private`;
  another value is an error. An internal project is seen by every user of
  the instance, not by anyone (see
  [Nothing private published](sync.md#nothing-private-published)).
- **Confidential issues are skipped.** GitLab lists them to the project's
  members, flagged `confidential`, and the adapter leaves them out. Reading
  one on its own is an error (see
  [Nothing private published](sync.md#nothing-private-published)). GitLab
  takes writes to one, so each write reads its issue first: an issue that
  turned confidential gets no more.
- **Writes go 250 ms apart,** under GitLab's default limit of 300 issues
  or notes created a minute. A 429 is tried again after its `Retry-After`,
  else at the limit's `RateLimit-Reset`, three times at most. A read that
  gets a 5xx, or whose connection drops, is tried again as GitHub's is, for
  5 minutes. A write never is, as GitLab may have made it (see
  [Echoes](sync.md#echoes)). Each wait is told, as on GitHub. Once
  `RateLimit-Remaining` is 0, the next request waits for `RateLimit-Reset`.
- **Errors.** A 404, a 410 and a redirect are not found: a redirect is
  never followed, as Go would send `PRIVATE-TOKEN` along to any host. A
  400, 403, 409 or 422 is refused for good.

[609]: https://github.com/git-bug/git-bug/issues/609
[1638]: https://github.com/git-bug/git-bug/issues/1638

## Forgejo

`forge/forgejo` speaks the REST API v1, for Forgejo and for Gitea. What it works
around, each seen on 2026-12-28:

- **A comment's edit does not change its issue.** A listing by time leaves that issue
  out. So the comments are listed by time too, and their issues read.
- **No time for the text.** The timeline has a new title, a close and a reopening,
  and nothing for a new description. The adapter leaves its time out, so the sync
  takes it as changed when the issue last was (`forgetest.RunUntimed`).
- **A page is smaller than asked.** 50 is the most by default, and the owner of the
  server sets it. A list ends with `X-Total-Count`, or an empty page.
- **Labels.** A name that nobody made is left out without a word, and a second label
  of a name is made. The adapter works with ids, and looks before it makes one.
- **Assignees.** One who can't be assigned makes the whole write fail with a 500. A
  write without the right to it answers 201, and does nothing. The adapter asks who
  can be assigned first, and reads back what was kept.
- **A comment that is not there.** Its edit answers 204, with no comment.
- **Pull requests.** There is no filter by branch: the adapter reads the open ones,
  and the 200 closed ones that changed last. `mergeable` is false for conflicts, for a
  draft, and for some seconds after a push. A merge in that time answers 405, "try
  again later", and is tried again.
- **A repository with another name** answers with a redirect. It is not followed: the
  token would go along.
- **The login** is OAuth 2 with PKCE, at `/login/oauth/authorize`. It takes the scopes
  `read:user read:repository read:issue`, and a token with these can write nothing.

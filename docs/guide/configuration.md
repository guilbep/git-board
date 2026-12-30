---
type: Reference
title: Configuration
description: Every table and key of .git-board.toml, and the settings of a clone.
tags: [guide, settings]
---

# `.git-board.toml`

## Overview

The file is optional. Without it, every `ns:value` label is a field and git-board works on any git repository. The file adds what labels can't say: the order of a field's values, single or multiple values, colors, sprint dates, saved views, the GitHub Project to sync with, and where attachments go.

It lives at the root of the repository. Edit it in **Settings → Project file**: it is checked as you type and applies as soon as you save. You can also edit it by hand. The running board reads it again within a second. If the file does not open, the board keeps the last file that opened, and the web app shows the error.

A repository without one starts from the default: **Write the default file** in Settings › Fields or on the Start page (`#/start`), or `git board init` in a terminal (it never overwrites a file). The default declares a status workflow (`backlog`, `ready`, `in-progress`, `in-review`, `ready-for-validation`, `validated`), priorities `p0` to `p3`, an on-hold field beside the status (`hold:blocked`, `hold:paused`), ten kinds, GitHub's plain labels (`bug`, `feat`, … `chore`, `design`) with their descriptions, each the prefix of its branches (`bug/vm-12-login-fails`), estimates in hours, MoSCoW, sprints of 14 days, and four views (all, backlog, board, mine), each explained in a comment.

### A new board: its forge, then a template

`git board init` starts the file from a template, then, when origin is on GitHub or GitLab, from the forge itself, so the two agree on the first day (Settings › Labels shows nothing to adopt):

1. **The template.** `--template` names it: `enac` (built in: EPFL-ENAC's labels and GitHub Project, values spelled as GitHub has them, `P0`, `Must`), a file, or an `http(s)` URL. Without the flag, the global file's `template`; without that, the default above.
2. **The forge.** With the token a sync uses (`GITHUB_TOKEN` for github.com, `GITLAB_TOKEN` for `GITLAB_HOST`, else git's credential helper: [ADR 0010](../adr/0010-access-and-identity.md)), init reads origin's labels and, on GitHub, its first Project: their names, colors and descriptions, and each Project field's values in order. They win over the template, which fills only what the forge lacks. A label `<field>:<value>` (`hold:blocked`, `prio:P0`) is a value of that field, a kind's label (`bug`) colors the kind, any other is a plain label in `[labels]`. The Project goes in `[github-project]`, so its fields' labels are held there, not created; with more than one, the first, and a line saying so. GitLab has no Projects: its labels alone, and a line saying so. No token, or nothing read: the template, and a line saying what wasn't read.

The global file is `~/.config/git-board/config.toml` (`$XDG_CONFIG_HOME/git-board/config.toml` when it is set):

```toml
template = "enac"   # a built-in name, a file or a URL
```

It only starts new boards: a repository with a `.git-board.toml` never reads it.

A template names itself in a `[template]` table, which init copies:

```toml
[template]
name = "enac"
version = 1
```

`git board lint` then lists the drift (`template`): what the built-in template has that the file lacks (a field, a value) and a newer version. What the file has more, or spells or colors as its forge does, is the project's, and so are the values of a field its `[github-project]` holds. A file or URL template isn't compared.

The file's first key, `schema = 2`, is the version of its format, which
git-board upgrades and downgrades: [The file's schema version](config-schema.md).

| Table | What it sets |
| --- | --- |
| `[fields.<name>]` | a field's type, values, order, single or multiple: together, the project's ontology |
| `[fields.<name>.colors]` | the color of each value |
| `[fields.<name>.descriptions]` | what each value means, as its GitHub label says it |
| `[views.<name>]` | a saved view: layout, filter, grouping, sort |
| `[sprints]`, `[[sprints.list]]` | sprint length and dates, for `sprint:@current` |
| `[github-project]` | the GitHub Project to sync fields with |
| `[uploads]` | where attached files go |
| `[branches]` | the branch an issue suggests: its base and its name |
| `[cycle]`, `[cycle.signoffs]` | the development cycle: which statuses are which stage, where plans live, which files are tests, who holds each gate |
| `[template]` | the template the file came from, and its version, for lint's drift |
| `[repos]` | the GitHub repositories the project spans, and how the forges hold assignees |

## Fields

*These are the forms of Settings › Fields; this section is the reference.*

A field is a label namespace: `status:ready` is the value `ready` of the field `status`. Every namespace found on the issues is already a field; declare one here to give it an order, a cardinality or colors.

```toml
[fields.status]
single = true
options = ["backlog", "ready", "in-progress", "in-review", "validated"]

[fields.est]
single = true
numeric = true
options = ["0.5", "1", "2", "4", "8"]

[fields.assignee]
single = false
```

| Key | Type | Default | What it does |
| --- | --- | --- | --- |
| `options` | list of strings | none | The values, in workflow order: board columns, sort order, and the next status for `git board move <id> --next`; the last one is what `git board close` sets. A value outside the list still works; `git board lint` reports it. |
| `single` | true / false | false | One value at a time: setting a new one replaces the old. Multiple values (`false`) suit assignees or modules. |
| `numeric` | true / false | false | Sorts as numbers. A field named `est` shows its values in hours (`3h`). |
| `project` | inline table | none | The GitHub Project's option name for a value, when it isn't the value: `project = { comite = "Comité Spécialisé" }`. |
| `type` | one of the types below | guessed | What the values are; see Types. |
| `unit` | string | none (`h` for `est`) | Written after a number field's values: `unit = "pt"`. |

## Types

*These are the forms of Settings › Fields; this section is the reference.*

The fields and their types are the project's **ontology**: the kinds of things an issue can say about itself, and how they relate. An assignee is a person, a sprint is a span of dates, a parent is another issue. The type decides how a field sorts, filters, shows and is edited; its values stay labels (`due:2026-10-30`, `parent:#12`), so they travel to GitHub and GitLab like any label.

| Type | For | What it gives | Guessed from |
| --- | --- | --- | --- |
| `select` | status, priority, module | ordered values (`options`), colors, board columns | `options`; any field nothing else fits |
| `iteration` | sprint | the dates of `[[sprints.list]]`, `@current`, sorting by Dates, today's sprint tagged | the names `sprint`, `iteration` |
| `person` | assignee, reviewer | logins, `@me`, several at once | the names `assignee`, `assignees`, `reviewer`, `owner` |
| `number` | estimate, points | numeric sorting, a `unit` after the values | `numeric = true` |
| `date` | due date, deadline | a date picker, red once past, amber within a week, "3 days late" | the names `due`, `deadline`; values that are all `YYYY-MM-DD` |
| `issue` | parent, blocked-by | a link to the other issue, and on it the reverse: Sub-issues, Blocks (`git board show <id> --linked`) | the names `parent`, `blocked-by`, `blocks`, `depends-on`, `duplicate-of`; values that are all `#12` or issue ids |
| `text` | anything free | a plain text box | only when set |

In Settings › Fields the form follows the type: a select lists its values in order, a number its unit, and a date, a person, an issue or a sprint has no values of its own. Saving such a field takes its `options` out of the file, with their colors and descriptions.

Set a type when the guess is wrong, or for a field no issue uses yet:

```toml
[fields.due]
type = "date"

[fields.points]
type = "number"
unit = "pt"

[fields.parent]
type = "issue"
```

An issue field names the other issue by its forge number, `#12`, or by its id, at least its first 7 characters.

A number field named `rank` is the order you set by hand. Declare it with `type = "number"` and `single = true`, and sort a view by it (`sort = "rank"`). On that board, drag a card between two cards: it takes a rank between theirs, a label such as `rank:1536`. Each clone shows the same order. The field stays in git-board: no forge gets a `rank:` label, unless a `[forges.<name>.fields.rank]` mapping says otherwise.

On hold is a field beside the status, never a status: the default's `hold` (`blocked`, `paused`) leaves a blocked issue at its place in the workflow. An issue without one isn't missing a value.

## Colors

*These are the forms of Settings › Fields and Labels; this section is the reference.*

Every field value already has a color, picked from words in it: done, validated or closed are green; review or qa purple; validation pink; in-progress, doing or wip blue; ready or feat teal; waiting, comite or p2 amber; test, p1 or high orange; blocked, bug, fix or p0 red; backlog, todo, p3 or low grey. Other values take blue, purple, teal and pink in turn. Numbers and assignees stay plain.

Pick a color yourself for any value:

```toml
[fields.status.colors]
"in-review" = "purple"
"tests-metier" = "orange"
validated = "green"
```

The colors are grey, blue, purple, amber (or yellow), orange, green, red, teal and pink, or a hex `"#d73a4a"`, as a GitHub label has it. A hex color paints the value's dot; its text stays the page's. Another name stops the file from loading, and the editor says which line. Quote a value that has spaces or other punctuation than `-` and `_`.

A value's description is what its label says on GitHub, 100 characters at most (GitHub's limit):

```toml
[fields.kind.descriptions]
bug = "Something isn't working"
```


## Labels

*These are the forms of Settings › Labels; this section is the reference.*

`[labels]` lists the plain labels the project allows besides its fields: yes-or-no flags that can stack and that no field holds, such as `needs-design` or `regression`. A label an issue can carry only one of (a priority, a kind, a team) is a field's option instead.

```toml
[labels]
list = ["needs-design", "regression", "security"]

[labels.colors]
regression = "red"

[labels.descriptions]
needs-design = "waits for a design decision"
```

| Key | Default | What it does |
| --- | --- | --- |
| `list` | none: nothing to pick | The labels, in the order the issue's head offers them as checkboxes, never as free text. A label with a colon (`prio:p1`) is a field's value and a kind is the kind field's: both are refused. |
| `colors` | the palette, in turn | A label's color: a palette name or `#rrggbb`, as in `[fields.<name>.colors]`. |
| `descriptions` | none | A label's description on GitHub, 100 characters at most. |

With the table, `git board lint` reports an open issue's plain labels outside the list (`label-outside`); an empty list allows none. Without it, lint says nothing about labels and the issue's head has nothing to pick: a label already on an issue shows with a warning.

## Views

*These are the forms of Settings › Views; this section is the reference.*

A view is a saved page: a tab above the issues, in the file's order (git-board opens on the first), and its address can be bookmarked. Table, board or roadmap is a switch beside the tabs, on any view; `layout` is the one it opens in.

You rarely need to write one by hand. On the board, change the filter (its box, or a tick in the filters panel), the layout, the grouping or the sort, and a bar offers **Save view** (into this view, for everyone) or **Save as new view…**; **Discard** goes back to the saved one. Only the view's table changes in the file, comments included.

```toml
[views.current-sprint]
layout = "board"
filter = "sprint:@current is:open"
group = "status"

[views.backlog]
layout = "table"
filter = "is:open no:sprint"
sort = "prio asc"

[views.roadmap]
layout = "roadmap"
filter = "is:open"
group = "status"
```

| Key | Type | Default | What it does |
| --- | --- | --- | --- |
| `layout` | `"board"`, `"table"` or `"roadmap"` | `"table"` | A board has a column per value of `group`, and cards move between columns by drag and drop. A table has a row per issue. A roadmap puts each issue on a time line: a bar over its sprint's dates, a diamond on its date fields (`due`), today marked; issues with neither are listed below it, unscheduled. |
| `filter` | string | `is:open` | Which issues show; see Filters. |
| `group` | field name | none | The board's columns, or the table's sections: `status`, `sprint`, any field. |
| `sort` | `"<field> asc"` or `"<field> desc"` | none | Order within a column or section: by the field's `options` order, numerically for a numeric field, else alphabetically. |
| `columns` | list of strings | the default ones | A table's columns, in order: `id`, `title` (without a trailing `(#2518)` that is the issue's own number: `links` shows it), `is` (open or closed), any field, `links` (the issue on each forge), `other` (labels without a namespace). Without it, the table shows id, forge links, title, state, every field and other, so a new field gets its column. Set from the table's **Columns** button and Save view. |
| `lanes` | list of values | every value | A board's columns: which values of `group` it shows, in this order; `"(none)"` for the issues without one. The other issues are left out, and the board says how many. Set from the board's **Lanes** button. |
| `limits` | inline table | none | At most this many cards in a lane, work in progress: `limits = { in-progress = 5 }`. The lane shows "4 / 5", amber at the limit, red over it. |

### Boards per role

The same issues, a board for each way of working: each view keeps the
lanes its people move cards between.

```toml
[views.dev]
layout = "board"
group = "status"
lanes = ["ready", "in-progress", "in-review", "ready-for-validation"]
limits = { in-progress = 5 }

[views.pm]
layout = "board"
filter = "is:open pm:@me"
group = "status"
lanes = ["(none)", "backlog", "comite", "ready", "qa"]

[views.qa]
layout = "board"
group = "status"
lanes = ["comite", "ready", "qa", "tests-metier", "validated"]
```

On a board, Cmd- or Ctrl-click picks several cards (Shift-click a range
in a lane, or the box on a card's corner), and dragging one of them moves
them all; a lane's ⋯ menu moves every card it holds.

## Roles

*These are the forms of Settings › Roles; this section is the reference.*

A project's people by role, as the team's roles page names them: the lead developer, the project manager, the code reviewer. Every issue takes them, unless it sets its own.

```toml
[roles]
lead-dev = "bob"
pm = "claire"
reviewer = "alice"
```

A role can also be a team. Any one of its people then holds it: each can approve, review or sign off what the role does, and one of them is enough.

```toml
[teams]
maps = ["alice", "bob"]

[roles]
reviewer = "maps"
```

A team is written in the repository, so it works offline and has a history. It has logins, and never another team. An issue waits for "maps (alice, bob)", and `reviewer:@me` finds it for both. The description of an issue is not approved by its author when a team has the `spec` role. A git-board from before teams reads `maps` as a login that nobody has: it lets nobody through, and says who it waits for.

A role is a `person` field of the same name: `lead-dev:dan` on an issue overrides the project's `bob` for that issue, and removing it gives `bob` back. Filters, boards and the filters panel see the inherited value: `lead-dev:@me` finds the issues that take you as lead dev, the PM's board above (`pm:@me`) every issue while the project names them PM, and `no:lead-dev` finds none while the project names a lead dev. The side panel shows an inherited value greyed, "bob · project". `assignee` is the contributing developer, set per issue.

The inbox brings a role you hold for the project only the project's new issues and closes, not their discussions: the PM of a project isn't in every comment. A role set on the issue itself (`lead-dev:dan`) follows it like an assignee does. `involves:@me` and `follows:@me` count the issue's own roles, not the project's.

| Key | What it is |
| --- | --- |
| a role (`lead-dev`, `pm`, `reviewer`, …) | One login, or the name of one team. The role's name is a field's: lower-case letters, digits and `-`; declared in `[fields]`, it is a `person`. |
| `[teams]`, a team (`maps`, …) | The logins of its people, one or more. The name has lower-case letters, digits and `-`. When a person has the same login, the name is the team's. |

## Filters

*These are the forms of Settings › Views (the filter syntax, beside the form); this section is the reference.*

One syntax everywhere: a view's `filter`, the board's **Filter** box, ⌘K, and the command line (`git-board ls`, `git-board tui` and its `f`). Conditions combine with AND, as in GitHub's search; a leading `-` negates any of them.

| Syntax | Matches |
| --- | --- |
| `status:ready` | issues with the label `status:ready` |
| `-status:ready` | issues without it |
| `status:ready,qa` | either value, as in GitHub's search; works with `is:`, `label:` and `author:` too |
| `sprint:@current`, `@next`, `@previous` | the sprint of today, the next or the previous one, from `[[sprints.list]]` |
| `assignee:@me` | you: the person you write as (`git board me`), by their GitHub or GitLab login or by their name. Without a forge account, `assignee=+@me` writes the name (`assignee:Ada Lovelace`); a sync sends it as their login where they have an account |
| `is:open`, `is:closed` | open or closed issues |
| `title:*spec*` | a title matching the pattern, without case: `*` any text, `/` included, `?` one character, `[a-z]` and `[!a-z]` a class (a `[` that closes none is a `[`) |
| `author:guilbep`, `author:@me` | who opened the issue |
| `involves:guilbep`, `involves:@me` | issues someone is in: the author, a person field (assignee, reviewer…), a comment, an @mention |
| `follows:@me` | what your inbox follows: `involves:@me`, the issues you followed and the views you follow, without those you unfollowed |
| `label:bug` | a plain label, or a full one: `label:status:ready`; `label:bug` also finds the kind `bug` when the kinds are plain labels (see Branches) |
| `no:assignee` | no value for that field; `no:label`: no plain label (a plain kind is the kind field, not one) |
| `#2528` | the issue with that number on a forge |
| `travel`, `"car sharing"` | words in the title, the description or a comment; a number (`2528`), or the first 7 characters or more of an id, also finds that issue |
| `in:title`, `in:body`, `in:comments` | where the words are looked for: `crash in:title`; `in:title,body` either; `-in:comments` anywhere but there |
| `created:2026-10-01` | opened that day, in local time (of the machine that answers: yours on the command line) |
| `created:>2026-10-01`, `>=`, `<`, `<=` | opened after that day, from it, before it, up to its end |
| `created:2026-10-01..2026-10-31` | opened in that span, both days in; `2026-10-01..*` from that day on |
| `created:>=@today-7d` | relative to today: `@today`, then `-` or `+` a count of `d` days, `w` weeks, `m` months or `y` years |
| `created:>2026-10-01T14:30` | a time: that minute; with seconds, or a zone (`2026-10-01T14:30:00Z`), that second |
| `updated:<@today-30d`, `closed:2026-10-01..*` | the last change; the last close (an open issue has none) |
| `comments:>5` | how many comments: `5`, `>5`, `>=5`, `<5`, `<=5`, `2..5` |

Words match the start of words, without case or accents: `crash` finds
"Crashes". A date, a count or an `in:` that isn't one is an error, not
an empty list. `@today` is the day of the board you look at: with `git
board ls --at`, the day you went back to.

An empty filter is every issue, open or closed. A view without one shows the open issues (`is:open`), as `git-board ls` does without one.

On the board, the Filter box holds the view's filter until you change it; the address then keeps it (`?view=backlog&filter=…`), so a link shows the same issues. The filters panel counts each field's values against the rest of the filter, and a tick writes into the box: ready and qa ticked is `status:ready,qa`, Not set `no:status`, Not set with values the values left out (`-status:validated`). ⌘K takes the same filter on every issue, the open ones first, and its first row, **Filter the board by**, puts it into the box; `#2528` or an id opens that issue at once. Typing `status:` in either offers the field's values. On the command line, quote a filter: `git-board ls "#2528"` (the shell takes an unquoted `#` for a comment).

## Sprints

*These are the forms of Settings › Sprints; this section is the reference.*

Sprints are a field like any other (`sprint:s12`). The list gives them dates, so that `sprint:@current` finds today's sprint.

```toml
[sprints]
length_days = 14

[[sprints.list]]
slug = "s12"
title = "Sprint 12"
start = 2026-10-05

[[sprints.list]]
slug = "s13"
title = "Sprint 13"
start = 2026-10-19
```

| Key | Type | What it does |
| --- | --- | --- |
| `length_days` | number | The length of the last sprint, whose end has no next start; without it, as long as the sprint before it, else 14 days. Once the last sprint has ended, `@current` is no sprint. Also what **+ Sprint** adds to the last start. |
| `slug` | string | The label's value: `sprint:s12`. |
| `title` | string | The name shown. |
| `start` | date, `YYYY-MM-DD`, no quotes | First day. A sprint lasts until the next one starts. |

**+ Sprint** adds the next one after the last: its start plus `length_days`, its number plus one.

The `sprint` field follows these dates: in the filters (sorted by **Dates**, today's sprint tagged *current*), on a board grouped by sprint, in a table's sections and when sorting. In an issue, the sprint is picked from the list. Give `[fields.sprint]` its own `options` to choose another order.

## GitHub Project

The GitHub Project whose fields `git board project pull`, `push` and `sync` turn into labels and back, by the Project's field names: `Status` (`status:`), `Priority` (`prio:`), `Sprint` (`sprint:`, an iteration field), `Est. hours` (`est:`, a number), `MoSCoW` (`moscow:`), `Module` (`mod:`), and `Milestone` (`milestone:`, its title as a slug), which is read only: the issue's own, a deliverable, set on GitHub. An option whose name doesn't slug to the value is named in the field's `project` table, as the default file does for MoSCoW's "Won't". The whole sync, Settings › Sync and `git board sync`, runs `git board project sync` as its third step: after the forges, before the git push.

Settings › Sync sets it up: the owner of your repository on GitHub is filled in, and its open Projects are listed to press one. You can type another owner and a number, or paste the Project's address (`https://github.com/orgs/lab-a/projects/12`) as the owner. GitHub is asked whether it has that Project before anything is written. Another Project than the one written to is only read, until `write = true` is set again. `git board project configure --owner lab-a --project 12` does the same, and `git board project ls` lists them.

```toml
[github-project]
owner = "guilbep"
number = 1
write = true
```

| Key | Type | Default | What it does |
| --- | --- | --- | --- |
| `owner` | string | none | The user or organization owning the Project. |
| `number` | number | none | The Project's number, as in its address. |
| `write` | true / false | false | Lets a sync write git-board's changes to the Project. Off, the Project is only read. |
| `unmapped` | table | none | The Project's values to leave out, by field: `[github-project.unmapped]`, `category = ["SPECS"]`, `status = ["Icebox"]`. A sync skips them and warns of nothing. |

The Project's `Category` fills an issue's kind: `FEAT` is the kind `feat`, in any case. A Category that is a kind in another word is named in `[fields.kind.aliases]`, `FIX = "bug"`: with plain-label kinds, an alias folds into one of `[branches] kinds`.

```toml
[fields.kind.aliases]
FIX = "bug"
DOC = "docs"

[github-project.unmapped]
category = ["SPECS", "TEXT"]
```

`git board project fit`, and Settings › Sync after a check, propose these keys for a Project that came before the file: the options a status lacks (with their name in `project` when it doesn't slug to the value), the aliases, and a `[[sprints.list]]` entry with its start date for each iteration ([`project fit`](cli.md#project-the-github-project)).

git-board reads and writes the Project through GitHub's GraphQL API with the GitHub forge's token ([Forges › Tokens](forges.md#tokens)): it needs the `read:project` scope to read the Project, `project` to write it.

## Forges

The forge projects the issues sync with, on GitHub, GitLab or Forgejo, one table each, named as you like: Settings › Sync adds, switches and removes them. [Forges](forges.md) says how a sync goes. With no table, the forges are those `origin` is on, its fetch and push URLs, the push-only ones with their sync off ([Forges](forges.md#adding-a-forge)); one table or more, or `discover = false`, turns that off.

```toml
[forges]
publish-private = false

[forges.gh]
kind = "github"
project = "guilbep/git-board"
login = "guilbep"
sync = true

[forges.epfl]
kind = "gitlab"
host = "gitlab.epfl.ch"
project = "42400"
login = "guilbep"
sync = true

[forges.backup]
kind = "gitlab"
host = "gitlab.example.com"
project = "42"
sync = true
way = "push"
```

| Key | Type | Default | What it does |
| --- | --- | --- | --- |
| `publish-private` | true / false | false | Lets what came from a project that isn't public go to one that is. An internal project (GitLab's, or a GitHub Enterprise's) counts as public when it receives, and as not public when it sends. Settings › Sync sets it with the box “Publish what came from a project that isn't public”. |
| `discover` | true / false | true | With no `[forges.<name>]` table, finds the forges in `origin`'s URLs. A table turns it off whatever it says. |
| `kind` | `github`, `gitlab` or `forgejo` | none | The forge. `gitea` is read as `forgejo`. |
| `project` | string | none | GitHub and Forgejo: `owner/repo`. GitLab: the project's numeric id, on its page under its name, which a renamed group doesn't change. |
| `host` | string | `github.com`, `gitlab.com` | The forge's host, for GitHub Enterprise or a GitLab instance. A Forgejo has no default. |
| `login` | string | none | The posting account: who sync writes as, for the people without a token there. |
| `sync` | true / false | false | Takes part in the sync. Off, the forge is kept but left out. |
| `way` | `push`, `pull` or `both` | `both` | The mirror's direction (ADR 0008). `push`: the issues go there, and nothing is pulled from it — a backup ([The way of a mirror](forges.md#the-way-of-a-mirror)). `pull`: read-only, the sync reads its issues and writes nothing there. |

No token goes in this file, which is committed. A token comes from `GITHUB_TOKEN` (github.com only), `GITHUB_ENTERPRISE_TOKEN` (the host `GITHUB_ENTERPRISE_HOST` names), `GITLAB_TOKEN` (the host `GITLAB_HOST` names, `gitlab.com` by default) or `FORGEJO_TOKEN` (the host `FORGEJO_HOST` names), else from git's credential helper for the host and login: `git credential fill`. A helper with nothing for that login is asked once more for the host alone, as a keychain keeps a host's token without a username; a person's token counts only when the forge says it is theirs.

### Where a field goes on a forge

In the board, every field is a label. On a forge, a field goes where its mapping says, else to its type's default on that forge's kind ([ADR 0008](../adr/0008-sync-and-mirrors.md), section 5).

```toml
[forges.epfl.fields.sprint]
to = "label"
```

`to` is one of `label`, `scoped-label`, `project`, `assignees`, `milestone`, `iteration`, `weight`, `due-date`, `sub-issues`, `dependencies`, `issue-type` or `none`. A field with no mapping takes its type's default:

| Type | GitHub | GitLab |
| --- | --- | --- |
| `person`, field `assignee` | native assignees | native assignees |
| `issue` | none (git-board only) | label |
| `iteration` | label | milestone |
| `date` | label | due date |
| `text` | none (git-board only) | label |
| any other type | label | label |

On GitHub with `[github-project]`, the fields that its `fields` key names go to the Project's columns.

`issue-type` is GitHub's issue type, for one select field on each forge, as the kind. Each value goes to the type of its name with a capital (`bug` is Bug). `values` names another type:

```toml
[forges.epfl.fields.kind]
to = "issue-type"
values = { feat = "Feature" }
```

A type set on GitHub comes back as the kind. A type with no kind here is left out. A kind whose type the organization lacks stays a label. A repository of a user has no types: every kind stays a label there.

`sub-issues` and `dependencies` are GitHub's own links between two issues, each for one issue field on each forge. Settings › Fields sets them, or the file does:

```toml
[forges.epfl.fields.parent]
to = "sub-issues"     # the value is the parent: the issue is its sub-issue

[forges.epfl.fields.blocked-by]
to = "dependencies"   # each value blocks the issue
```

A value names an issue as a name does anywhere in git-board: `#12`, a project number as `GB-12`, or an id. The sync writes the link only when that issue has a copy on the same repository. Else the value stays in git-board. A link set on GitHub comes back as the value the issue stores. With no value here, it comes back as the issue's project number, else its short id. A link that GitHub refuses gives a warning for that issue.

The sync writes labels, native assignees, GitHub's issue type and the links of a written `sub-issues` or `dependencies` mapping. A label is held on a forge unless its field goes to a label, a scoped label, the issue type or a written link there: the sync never sends it, never pulls it and never removes it. A `milestone:` label is always held. The assignees go to the forge's own assignees, and the Project's fields go to its columns. A field with any other home stays in git-board alone on that forge. Settings › Fields shows where each field goes on each forge.

### Copies

```toml
[copies]
places = ["git@gitlab.com:lab-a/maps.git"]
```

Other places that hold the whole project, for everyone. They count once the file is on the base branch. For one clone alone, git's config has them: `git config --add board.copy /Volumes/disk/maps.git`, which is what `git board copy add` writes. See [Copies](forges.md#copies-go-on-when-the-forge-is-gone).

## Attachments

*These are the forms of Settings › Attachments; this section is the reference.*

Files attached to comments go to an S3 bucket that a CDN serves; the comment gets a link to them. The keys stay out of this file: set `ACCESS_KEY_ID`, `ACCESS_KEY_SECRET` and `BUCKET_NAME` where the git-board server (`git board`, `git board serve`) runs. Without them, attaching is off.

```toml
[uploads]
prefix = "git-board/app"
```

| Key | Default | What it does |
| --- | --- | --- |
| `endpoint` | `https://s3.epfl.ch` | The S3 service. The keys are the server's, so is where they go: it must be the server's `UPLOADS_ENDPOINT` (else `https://s3.epfl.ch`), or attaching is off. |
| `public_url` | `https://enacit4r-cdn.epfl.ch` | Where the bucket is served. |
| `prefix` | `git-board/<repository>` | The folder in the bucket; a `..` in it turns attaching off. |
| `region` | `us-east-1` | The S3 region. |

Files are public to anyone with the link, even for a private repository, and stay cached on the CDN for up to a year after a delete.

A file is 25 MB at most, GitHub's own limit. Its key in the bucket is `<prefix>/YYYY-MM/<random>/<name>`: the bucket is not browsable, so the random part is the only protection. The defaults are EPFL ENAC's. On another install, set `[uploads]` and the server's `UPLOADS_ENDPOINT`. `git board datastore copy` and the Markdown export do not copy the files: they stay in the bucket, linked ([ADR 0002](../adr/0002-storage.md), section 7).

## Branches

*These are the forms of Settings › Branches; this section is the reference.*

An issue's head shows one chip for each branch whose name names it, with the cycle on or off. A chip says the branch's state in a word and whose move it is: *in progress, the author's move*, *in review, a reviewer's move*, *checks run*, *ready to merge*. The branches that are merged or closed fold behind a word. A click opens where the branch stands: its commits ahead of the base and behind it, the last commit, and the pull request with its checks. *Merged* says that the pull request merged, or that the branch's changes are in the base by a squash or a rebase. *In the base* says that the branch has no commit of its own: it merged with a merge commit, or nobody worked on it yet.

**Create a branch** proposes the next name. Create makes the branch from the base, as this clone last fetched it, and pushes it to `origin`. What is checked out stays as it is. It answers on localhost only, because it runs git on this machine with your login. In a terminal, `git board branch <id> --push` does the same, and `--list` prints the branches.

When `origin` is on GitHub, each of these branches that origin has carries its **gate**: the pull request whose head it is, found on GitHub by the branch's name (never stored), its checks (the base's required ones first, from its rulesets, a required check that hasn't reported yet included), who approved and at which commit, and GitHub's review decision. **Merge into dev** is enabled when GitHub says the pull request can merge, and otherwise says what it waits for ("Frontend Tests, an approval from alice"); it merges with a merge commit, and only if the head is still the commit the page showed. **Open PR** opens one into the base, titled `CO2-3075 <title>`, its body the trailer naming what it delivers, `Refs: CO2-3075` (`Refs: #<its number>` for one of origin's GitHub issues with no project number), to which you add the criteria's letters (`Refs: CO2-3075 A,B`). Never a closing keyword: merging doesn't finish the issue. A branch only here shows the `git push -u origin <name>` to copy. The page asks GitHub again every 15 seconds while a check runs.

Open PR and Merge act on GitHub as you: with your GitHub login (your person's github.com account) and its token, `GITHUB_TOKEN` when set, else git's credential helper's for github.com and that login. Without one, the gate says `no GitHub token for <login>` and uses no one else's. It is the account sync posts your comments under, not the `gh` CLI's, which can be logged in as someone else: GitHub refuses an approval from a pull request's author, so who opens and who approves must be told apart.

With the cycle on, the **Review** record of the cycle box shows the changes of the issue's branch: the files it changed since it left its base (the merge base with the base the cycle reads), each with its lines added and removed. Click the Review cell of the step bar to read it at any step where a branch exists. Files come in three groups, as in version 1: *To review*, *Large* (more than 3,000 lines added and removed) and *Generated* (`linguist-generated` in `.gitattributes`, as on GitHub). A click on a file shows its diff beside the list, with the old and new line numbers. Opening the page asks for none of it: a click on *Show the changes* reads the list, and a click on a file reads its diff. A diff past 5,000 lines shows its first 5,000 and the `git diff` command that prints the rest. Each commit of the Code record shows its own changes the same way. git on this machine reads all of it: no pull request and no network. A line comment's `path:line` in the conversation opens that file's diff at that line. Under the diff, the review form says what an approval records: the reviewer, the line, and the commit read, as a comment with `review:*` metadata. There are no viewed marks.

```toml
[branches]
base = "dev"
name = "{kind}/{number}/{n}-{slug}"
kinds = { bug = "bug", feat = "feat", perf = "perf", chore = "chore" }
```

| Key | Default | What it does |
| --- | --- | --- |
| `base` | the remote's default branch, else `main`, `master` or `trunk` | The branch a new branch starts from (`origin/<base>`, or `<base>` without a remote), and the one "in dev" and ahead/behind compare with. |
| `name` | `"{number}/{n}-{slug}"`: each branch in the issue's folder | The branch's name. `{number}`: the issue's project number with its prefix, in lower case (`vm-62`), once the project numbers its issues (see Numbers), else its number on its first forge, else its id's first 7 characters. `{n}`: the branch's place in the issue's folder, one more than the highest among its branches and the base's last merge commits that name one: `fix/2518/1-…`, then `fix/2518/2-…`; counted, never stored. `{kind}`: its kind, through `kinds`; without one, `{kind}/` is dropped. `{slug}`: its title in lower-case words, without a leading `[BUG](Scope)` or a trailing `(#1234)`, cut at about 50 characters. A name without `{n}` (`{kind}/{number}-{slug}`, the form before folders) still links its branches. |
| `kinds` | none | The project's kinds, each to the `{kind}` of its branch: the kind itself, always (`bug = "bug"`; a branch starts with its kind's label, and `bug = "fix"` is refused with its line). `git board lint` reports a label description that names another prefix ("should prefix branch by fix/" on `bug`). They are the `kind` field (a column, a group, a filter, one per issue) in either of two forms. Without `options` in `[fields.kind]`, the default, a kind is GitHub's plain label (`bug`), shown and filtered as `kind:bug`, in `kinds` order; `[fields.kind.colors]` and `descriptions` still apply. With `options` in `[fields.kind]`, the kinds are `kind:bug` labels like any field's. `git board project pull` and `sync` fill a missing kind from the Project's Category (`FEAT` → `feat`); `git board lint` reports an issue with two kinds, a title starting with a bracket (`[BUG]`: the kind is its label, which wins when they disagree), and how many have none. |

`[BUG](Equipment) Other equipment shows the wrong example (#2518)`, labeled `bug`, gives `bug/2518/1-other-equipment-shows-the-wrong-example`, and its second branch `bug/2518/2-…`. What git doesn't take in a branch name becomes `-`. The issue's head makes the branch from its plus (*Create*: `git branch --no-track` from the base, then `git push -u origin`, the server's checkout untouched, on a server listening on localhost only), or gives the commands to run yourself.

A branch names an issue when its first number is the issue's number, with or without the project's prefix (`fix/vm-62-…`, `fix/62-…`, `2518-…`: its project number once the project numbers its issues, else a forge's), or when its first id-like word starts the issue's id (7 characters or more, `abc1234/1-…`). Only that leading part counts. A number or an id later in the name names no issue: `dc39549/1-…-issue-7226651` is the branch of `dc39549`, not of `7226651`. Local branches and the remotes' (as last fetched) are listed.

## Experimental features

*These are the toggles of Settings › Experimental; this section is the reference.*

Some features are still being built, and stay off unless the team turns them on. git-board's core, your issues kept in git and synced with whatever forge, works without them.

```toml
[experimental]
features = ["cycle"]
```

| Feature | What it turns on |
|---|---|
| `cycle` | The development cycle: the cycle on the issue page, its steps and gates, the checks and their run, the Work page, Settings › Cycle, and `git board verify`. |
| `agents`, `worktrees` | Nothing, since v0.12: they were v0.11's coding agents and Settings › Worktrees. git-board knows the names, so a file that lists them gets no warning; the agents are `git-board-agents` now, which needs no switch ([Worktrees](#worktrees)). |

The file's list is the team's. One person trying a feature alone sets it in their clone's git config, a comma list that replaces the file's list in that clone (empty turns them all off there):

```sh
git config board.experimental cycle          # this clone
git config --unset board.experimental        # back to the file's list
```

While a feature is off:

- its commands are hidden from `git board --help` and refuse with a sentence naming the switch (`git board verify` is the cycle's);
- its API routes answer 404 with `{"code": "experimental", "error": "…"}`, the error naming the switch: the cycle's, `/api/issues/{id}/cycle…` and `/api/cycle` ([the HTTP API](../rewrite/api.md#the-cycle-49-50));
- the web UI hides its pages, tabs, menu entries and controls: `GET /api/me` lists the features on as `experimental`;
- with the cycle off, a comment carries no step, and `[cycle]` is not checked: what a broken table fails is a warning in Settings › The file, not an error that stops every command. With the cycle on, it is refused as before.

A name the list doesn't know is a warning, and ignored.

## Cycle

**On or off.** The cycle is experimental: with `"cycle"` in [`[experimental] features`](#experimental-features), a board with a `[cycle]` table walks the cycle. Any of its keys, or a subtable such as `[cycle.signoffs]` alone, is enough, even an empty `[cycle]`. Turning the cycle off loses nothing: the cycle's comments, verdicts and sign-offs stay comments, and come back as the cycle's when it is on again.

With the cycle on, an issue's page shows its **step** in the development cycle ([ADR 0001](../adr/0001-proof-cycle-and-findings.md)) above the description, in one box: the project's steps, a cell each, numbered in order (by default the seven, Intent, Risk, Plan, Tests, Code, Review and Verify: `steps`, below), the current step with its gate and whose turn it is, the issue's branches, the pull request with its checks (Open, Edit, Merge, Check again), the environments, and the controls the server offers the viewer now: Accept without criteria, the description's verdict, the risk class, the status moves, Approve the plan, Mark ready for review, the review, and at Verify the criteria's checks, a pasted run and the sign-off ([the web app](../rewrite/web.md)). The step is never stored: the server computes it on every read from the status and the evidence. The status is the floor (its stage gives the first step it can be at), and the evidence moves the step within that stage, never below it. Evidence that disagrees with the status shows after the line ("plan not approved"), it never makes another step.

Each cell of the steps is a link. A click shows the record of that step below the bar, and a middle click opens it in a new tab. A step has an address, `#/issues/<id>?step=<step>`, with the step's id (`plan`, `review`, `qa`). An address with a step that the project does not have opens the current step.

- **Intent:** the criteria with their checks, and the problems in the description. **Edit the criteria** (**Write the criteria** when there are none) shows them as rows. Enter adds a row, and a pasted list becomes one row a line. **Save the criteria** writes them as `- [ ]` boxes under the criteria's heading of the description. The other text stays.
- **Risk:** the class, and who set it. At this step each class says what it skips, who approves the plan and who reviews. Pick one, then **Set the risk**.
- **Plan:** the plan's title (its first heading), its file, its branch, its status and its text (**Read the plan**). Until the plan is approved, **Edit the plan** changes its text on this computer: one commit of yours on the issue's branch, the front matter as it was. When a worktree has the branch checked out, the file changes there too. git-board refuses when that file has changes not committed yet. With `plans-in-pr`, also the pull request that holds the plan, with its number of reviews. With no plan file, the record says where a plan goes and what its front matter names.
- **Tests:** the test files, and the rule of step 4 for the kind of the issue.
- **Code:** the commits with their lines, and the checks at the head.
- **Review:** the pull request, its reviews, the open comments on lines, and the changes. A click on a line's number comments on that line. A comment shows under its line, with **Reply** and **Resolve**. git-board follows the line as the branch moves. When a commit since changed the line, the comment shows above the diff and says so. **Show** picks all the changes, those since the last review of each person or agent, or one commit. `git board cycle` prints the `git diff` for each.
- **A sign-off step:** the runs and the sign-offs.

A step not reached yet says why it is not open, and shows what exists for it. For example, the plan shows at Risk. The record of another step is read only. The current step keeps its controls. **Back to the current step** shows it again. A skipped or passed step says why, for example "Skipped: low risk" or "4 test files on the branch". A click on the note shows the step that it is about. When the description has no criteria, step 1 tells how to write them: the rows, a task list, or a list under one of the `criteria` headings. **Accept without criteria** is then a secondary button.

```toml
[fields]
risk = { options = ["low", "normal", "structural"], single = true }

[cycle]
ready = "ready"
in-progress = ["in-progress"]
in-review = ["in-review"]
validation = ["ready-for-validation", "qa", "tests-metier"]
criteria = ["Acceptance criteria", "Done when", "Expected"]
plans = "docs/src/implementation-plans"
plans-in-pr = true
risk = "pm"
plan = "lead-dev"
review = "reviewer"

[cycle.kinds]
bug = "failing-test"
feat = "per-criterion"
doc = "none"
chore = "none"

[cycle.signoffs]
ready-for-validation = "lead-dev"
qa = "pm"
tests-metier = "metier"
```

Every key has a default, so a project writes only what the guess got wrong, and Settings › Cycle says what was guessed. The stages are guessed from the status options, in their order, on the words of each name (split at `-`, `_` and spaces). The last option is the closing status. A word among `validation`, `qa`, `uat`, `acceptance`, `test`, `tests`, `metier`, `verify` or `staging` makes a validation status; `review`, `reviewing` or `pr` makes in-review; `progress`, `doing`, `wip`, `dev`, `development`, `implementing` or `coding` makes in-progress; the first with `ready`, `todo`, `planned` or `selected` is ready. Every other status is before ready. With co2-calculator's nine statuses the guess is the table above. The roles are unset by default, and a gate whose role is unset, or names nobody, is anyone's turn.

| Key | Default | What it does |
| --- | --- | --- |
| `steps` | `["intent", "risk", "plan", "tests", "code", "review", "verify"]` | The project's steps, in order: the step bar's cells and the discussion's segments. A step's id is its kind (`intent`, `risk`, `plan`, `tests`, `code`, `review`, `security`), `verify`, or a sign-off (a validation status or a `signoffs` key). The built-ins keep the cycle's order, then come the sign-offs and `verify` in any order, so a review has the PR that code opened and a sign-off the merge: `["code", "review"]` and `["intent", "risk", "code", "verify"]` read, `["review", "code"]` is refused when the file is read (`git board lint`, `serve`, the TUI, Settings' save) with the reason, as are an unknown id and one listed twice. A step left out holds nothing back: without `intent` no criteria, without `risk` no class, without `plan` no approval, without `tests` no test, as the rule `none`. Gates belong to the kind of step, so the list never changes what a step requires. An issue is at the last listed step it has reached; before the first, no cell is current. Before the first listed step, the cycle is named *Not started*. |
| `ready` | guessed | The status an issue with acceptance criteria waits at: steps 1 to 3 (intent, risk class, plan). |
| `in-progress` | guessed | Steps 4 and 5: the failing test, then the code and the PR. |
| `in-review` | guessed | Step 6: the review. |
| `validation` | guessed | Step 7, one sign-off per status, in the options' order. Signing off the last one moves the issue to the closing status and closes it. With none, Verify happens in in-review once the PR is merged, and its sign-off closes the issue. |
| `criteria` | `"Acceptance criteria"`, `"Done when"`, `"Expected"` | The headings a description's acceptance criteria are listed under, any heading level or a bold line, in any case, with or without a colon. The first one the description has counts. Step 1 edits that list a row at a time and writes it as `- [ ]` checkboxes; a list with no heading above it is flagged. |
| `plans` | `"docs/src/implementation-plans"` | Where plan files live: Markdown whose front matter's `issue:` names the issue (`2518`, `"#2518"`, `CO2-2518`, its id's first 7 characters, or its [full address](cli.md#naming-an-issue)), and whose `status:` (`accepted`, `in-progress` or `delivered`) approves the plan. |
| `plans-in-pr` | `true` | The agent started at step 3 commits its plan and opens a draft PR holding it; Review opens once that PR is marked ready. `false` keeps plans out of PRs: the plan is committed on the branch and the PR opens at step 5. |
| `test-files` | `*_test.go`, `*.test.ts`, `*.spec.ts`, `test_*.py`, `tests/**` | Which changed files are tests, by path or base name; `dir/**` is everything under `dir`. Before M4 this key was `tests`, which now names the suites (Tests and checks, below): a list there is refused. |
| `structural-files` | none | Paths that make a change structural, in the same forms as `test-files`, for example `structural-files = ["db/migrations/**", "auth/**", ".github/workflows/*"]`. When an issue's risk class is `low` or `normal` and its branches change a file that matches, the step's note says so: `declared low, but the diff touches structural files: db/migrations/0042.sql`, with the first three paths and how many more. It is a flag. It blocks no button and approves nothing. A pattern that is not a glob is refused when the file is read. Without the key, nothing changes. |
| `agent-signoff` | none | The risk classes that an agent may sign off and merge, for example `agent-signoff = ["low"]` ([Agents](#agents-in-the-cycle)). Without the key, every sign-off and every merge is a person's. |
| `security` | none | The role that looks for security problems, and accepts a finding ([Security](#the-security-step)). |
| `security-risks` | none | The risk classes that the Security step is asked for, for example `security-risks = ["normal", "structural"]`. Without the key, it is asked for every issue. An issue with no class is asked too. |
| `spec` | none | The role (`[roles]`) that gives the description's verdict: its *Approve v*N moves the status to `ready`. Unset, the author moves it, and anyone but the author may approve. |
| `risk` | none | The role (`[roles]`) that sets the risk class. |
| `plan` | none | The role that approves the plan. |
| `review` | none | The role that reviews the PR. |
| `signoffs` | none | Each validation status to the role that signs it off. With entries and no `steps`, `verify` leaves the default list and every validation status is a cell after Review, in the options' order, its role from `signoffs` when keyed and none otherwise; a key no status names comes last. Listed beside sign-offs, `verify` holds the validation statuses none of them has, so it stands where those statuses fall. A key that no validation status names counts as `verify`, and anyone can sign it off. `git board lint` and the file editor in Settings warn about such a key. The board still loads. |
| `signers` | `".allowed_signers"` | The file, at the base branch, of the SSH keys whose signed results count (Tests and checks, below). |
| `kinds` | `bug = "failing-test"`, `feat = "per-criterion"`, `doc = "none"`, `chore = "none"` | Step 4's rule by the issue's kind (the `kind:` field, or a flat label in `[branches] kinds`): a test that fails before the fix; the suites the diff touches green and each criterion naming its test; or no tests, which skips step 4. A file's entries go over the defaults. No kind, or one the table doesn't list, is `per-criterion`. A kind also takes the table form, `[cycle.kinds.bug] tests = "failing-test"`; `steps` under a kind is a later milestone's, and until then gets the warning any key git-board doesn't know gets. |

`git board lint` says how it read the file, under `read:`, a line for each of the forms above it filled in (`steps: none, so the default list: intent, risk, plan, tests, code, review, verify`, `[cycle.signoffs] qa = "pm": the sign-off step qa, at status qa, held by the role pm`), so a project can write the explicit form when it wants to.

Each step's button moves the status, through the same edit as the status field:

| Button | Who | Moves the status to |
| --- | --- | --- |
| Move to ready | the author, once the description lists a criterion | `ready` |
| Approve v*N* (the verdict bar) | the `spec` role, once the description lists a criterion; set, it replaces Move to ready | `ready` |
| Approve the plan | the `plan` role | the first `in-progress` |
| Send back with a comment | the `plan` role, beside Approve the plan | no move: the comment goes on the issue, and the Plan record shows it, with whether the branch moved since |
| Start work | the assignee, at low risk or once the plan is approved | the first `in-progress` |
| Mark ready for review | the assignee, with a test, or at once when step 4 is skipped, once every check is proven at the branch's head (Tests and checks, below) | the first `in-review` |
| Start verification | the assignee, once the PR is merged | the first `validation` |
| Sign off | the status's role | the next `validation`, then the closing status |
| Send back to in-progress | the status's role, at Verify, with a comment that says what is missing. The checks, runs and sign-offs from before count no more | the first `in-progress` |

A move of the status outside these buttons (the status control on the issue's page, a card dragged on the board, `git board set <id> status=…`) goes through the same gates. When the move goes forward over a gate that is not passed, nothing moves, and the answer gives the reason of the cycle, for example `the cycle holds the move to in-progress: the plan is not approved`. The gates are these:

- **To in-progress:** the risk class is set, and the plan is approved (or the risk is low).
- **To in-review:** the checks are proven at the head of the branch.
- **Past in-review:** the Security step, when the project has it, waits for nothing.
- **Out of a validation status:** that status is signed off. With no validation status, in-review is signed off before the closing status.

A move backward, or between two statuses of one stage, is free. Close and Reopen, and a status pulled from a GitHub Project, are not held. With the cycle off, nothing is held.

The step reads:
- **The status** (the `status` field).
- **The acceptance criteria:** the list under the first of the `criteria` headings the description has (the format is below). With none, the issue is at step 1.
- **The risk class:** the `risk` field, `low`, `normal` or `structural`. Low skips step 3.
- **The plan file**, read from the evidence branch, then the `plan/` branch, then the base.
- **The tests:** the files the evidence branch changed (`git diff base...branch`) that match `test-files`. The evidence branch is the newest branch naming the issue that isn't a `plan/` branch.
- **The structural files:** the files the issue's branches changed that match `structural-files`, for the note above.
- **The PR,** read from GitHub only when the issue is at in-review or later (or structural, for the plan branch's PR), at most every 5 minutes per branch. When GitHub can't be reached, the step still computes, with the last PR it read.
- **The kind**, for step 4's rule.
- **The comments with metadata** that the step writes. Each carries its step's id as `cycle:step` (`intent`, `review`, `qa`), never its number, as does a comment posted on a step's discussion; `1` to `7`, written before the list, read as the default list's ids (`6` is `review`). A comment without it, or with an id the list doesn't have, sits in the segment running when it was written.

The criteria in a description:
- **The heading** is one of `criteria`, as a Markdown heading of any level (`## Expected`) or a line in bold (`**Done when:**`), in any case, with or without a colon. The whole line is the name: `## Expected results` isn't `Expected`. The first one in the description counts.
- **The list** starts at the first line under it that isn't blank. Each item is a line starting with `-`, `*`, `+`, `1.` or `1)`; a checkbox (`- [ ]`, `- [x]`) is dropped from its text. Blank lines between items are fine.
- **The list ends** at its first line that is neither blank nor an item: a paragraph, or the next heading.

```markdown
### Expected

- every row of the file is imported
- [ ] an empty file says so
```

Intent warns, naming the line, where the description reads differently from how it looks. The warnings never block a step:
- a second criteria heading: it and its list are ignored;
- a line that stops the list while items follow before the next heading: those items don't count;
- a sub-item: counted as a criterion of its own;
- a criteria heading with no list right under it.

The card writes:
- **Set the risk:** a field edit.
- **Approve the plan:** a `plan:approve` comment. A structural plan is approved on its PR on GitHub instead. When the board has one person, a structural plan is approved in the panel. The comment then says that nobody else reviewed it (`plan:solo`).
- **Go on without criteria:** an `intent:criteria=none` comment, for an issue from before git-board that has none. Step 1 counts as done and Verify asks for the sign-off alone; criteria written later take over. With `[cycle] spec` set, only that role's holder presses it; without it, anyone.
- **Post the run, and tick a criterion:** `verify:run` and `verify:criterion` comments, with the commit they were made at. A criterion's `[ ]` box in the description is ticked too: a tick, not a new version. An item with no box keeps the comment alone, since adding the box would be an edit.
- **Sign off:** a `signoff:status` comment, then the next status. A sign-off needs every criterion checked and a proof, or a reason, written as `signoff:why`. After a merge on a base that declares checks, the proof is their signed results at the merged commit, and **Run the checks now** runs them there. Without declared checks, the proof is a run pasted at the branch's head.

<a id="agents-in-the-cycle"></a>**Agents.** One person often runs several agents: one writes the plan, one codes, one reviews, one tests. An action can name the agent that did it, by its role and its model. The page then says "by the reviewer agent (model), for ann". The person stays the author. git-board keeps the name in the comment that the action writes (`agent:role`, `agent:model`). An action that writes no comment, such as Set the risk or a move of the status, does not keep it.

- **The code and the plan** name their agent in the commit, with a trailer: `Agent: coder (model)`. The model is optional.
- **A review** says if it is independent: another agent, or a person, read what an agent wrote. When the commits name no agent, the page says that it cannot tell.
- **A plan** is not approved by the agent that wrote it.
- **A sign-off and a merge** are a person's, unless `agent-signoff` names the risk class.
- **From a terminal**, an agent does each action with [`git board cycle`](cli.md#cycle-an-issues-step-and-its-actions).

The name is what the agent says of itself. It is not proof, and an agent that gives no name passes for the person. A signed check result is proof (Tests and checks, below). On a forge, the comment shows under the person's name, without the agent.

<a id="the-security-step"></a>**Security.** A project can add a Security step after Review: put `"security"` after `"review"` in `steps`, or check **Add a Security step after Review** in Settings › Cycle. Without it, nothing changes.

- **It opens** when the last review approves the head of the branch.
- **A finding** has a severity (high, medium or low), a text, and a file and a line when it has one. It is open, fixed, or accepted with a reason. Anyone can add one or say that it is fixed. To accept one is for the `security` role, and for a person, as a sign-off is.
- **A look** says that someone read the branch at its head for security problems. A new commit asks for a new look. An agent does not look at code that it wrote.
- **The step waits** while a high finding is open, or while nobody looked at the head. The merge from git-board waits too, and so does a move of the status past Review. A merge made on the forge itself is not held: the step then says that the branch merged without the look.
- **Only high findings hold the merge.** A medium or a low one is shown, and stops nothing. An agent can say that a finding is fixed, with no person. To accept one needs a person, and so does a high one that [a scan still reports](#import-a-scan).

**Where a finding is kept.** When you record one, git-board asks each place that the board can go to (the git remotes and the forges) who can read it.

- **All of them say "private":** the finding is a comment of the issue. A push and a sync take it to the team.
- **Any other answer:** the finding stays in this clone, in `.git/board/security/<issue>.json`. This is the case when a place is public or internal, does not answer, has no login, is no forge, or has a port that no `[forges]` table names, and when the board has no remote at all. No push, sync, export or copy of the board takes it. The page and the command say where it is and why. A board in PostgreSQL with no forge counts as private.

An answer goes where its finding is. A look stays in the clone while the issue has a finding there. The page and the commands show both places as one list, and say "Only in this clone. Your team does not see it.", or [which private place](#a-private-place) has it.

<a id="a-private-place"></a>**A private place.** On a public project, several machines can share their findings in a place that only your team reads: a private git repository, or a PostgreSQL database. Set it in Settings, Cycle, or in the file:

```toml
[security]
findings = "https://github.com/you/findings.git"   # or postgres://db.example.org/findings
```

- **Each clone keeps its own copy** and works without the network. The place is a second copy: entries are only added to it, and none is removed.
- **It counts once it is on the base branch,** as `origin` has it. A change of this line on another branch does nothing: a branch could send your findings to someone else.
- **When they are exchanged:** at once for a new finding, an answer or an import; before `git board cycle <issue>` answers; each minute while a page is open; as the last step of `git board sync`; and before a merge or a publish.
- **When the place does not answer,** a finding stays in this clone, and the command ends with "NOT SENT". It goes the next time. **The merge waits,** as nobody knows if a high finding is open. A status still moves.
- **Only to a private place.** For a repository on GitHub, GitLab or Forgejo, git-board asks the forge before each send. "Public", "internal" and no answer send nothing. It cannot ask a database or another git server: add `findings-private = true`, which is your word that it is private. A database on another machine needs an encrypted connection (`?sslmode=verify-full` or `require` in its URL).
- **No login goes in the file.** A repository takes the login that git has. For a database, give this machine the whole URL: `git board config set board.findings "postgres://me:…@db.example.org/findings?sslmode=verify-full"`, or the variable `GIT_BOARD_FINDINGS`. With no line in the file, one of these sets the place for one machine (`board.findings-private true` is then your word).
- **Who can read the place** reads all the findings in it, and who can write to it is trusted. Several projects can share one place: each clone takes the findings of its own board only.
- **After a publish,** the text stays in the place too. When you change or remove the place, git-board does not empty the old one. To erase a text, delete it there, and in `.git/board/security/` of each clone.
- A git-board server for many people (with logins) does not use the place.

**On a cloud machine** that is deleted after its work, the place is what keeps the findings. Give the machine the right to read and write the second repository, beside the project's. Some cloud services give access to repositories that you name: add it there. Then nothing else is needed, as the project's file names the place. If the last line of a command is "NOT SENT", the finding goes away with the machine: correct the access, and run `git board cycle <issue>` again.

<a id="import-a-scan"></a>**Import a scan.** A scanner can write its results in a SARIF file. Press **Import a scan…** in the step, or run `git board cycle <issue> import-findings results.sarif`. git-board runs no scanner itself. An import does what typing each finding would do: they are kept in the same place, and none is published.

- **What comes in:** the results on lines that the issue's branch added or changed. A result about a whole file, as a lock file, comes in when the file changed. **Also take what this issue did not change**, or `--all`, takes the others. The answer counts what was left out, and says why. A file that `.gitattributes` keeps out of diffs (`-diff`, `binary`) has its changed lines too. When git can still name no line of a changed file, or the file has more than 5 MB, all its results come in.
- **How bad it is** comes from the scanner: its security score (7 and more is high, 4 and more is medium), else its level (error, warning, note). A new high finding holds the merge. A scanner that says "error" for a matter of style holds it too: scan with security rules only.
- **The same file twice** adds nothing. A result is the same as a finding when the tool, the rule and the file are the same, and the text of the line or the scanner's fingerprint too. It is known when lines above it move. When the line itself changes and is still wrong, it is a new finding, and the old one stays open. On the first line of a file, which often stands for the whole file, the message must be the same, not the line. The same problem said by two scans of one file comes in once.
- **A result that is worse** than the finding we know is a new finding, and a high one holds the merge, also when the first one was accepted. One that is less bad later changes nothing.
- **An import closes nothing.** A finding that is not in the scan stays as it is: another set of rules may have run.
- **An agent marked it fixed, and the scan still reports it:** a high finding then holds the merge until a person confirms that it is fixed, or accepts it. Another agent's word does not end it. The rule for who counts as a person is the one for accepting a finding. When a person marked it fixed, git-board only says that the scan still reports it. A scan of a commit before the fix says nothing of the fix, and the answer tells you so.
- **A result that the code tells the scanner to skip** (`nosemgrep`, `#nosec`) is left out and counted. But when an agent marked a finding fixed, and the scan has it that way, it still counts as found: a high one waits for a person, as above. The same goes for a result that the scanner now calls no problem (level `none`, kind `informational`), as a setting can do that. A check that passed (kind `pass` or `notApplicable`) does not count as found.
- **An import proves only what is in the file.** git-board does not know which rules ran, or if someone changed the file. No result is not a proof that a problem is gone.
- **To know a finding again,** git-board keeps hashes of its line. In this clone they are made with a key that stays in `.git/board/security/scan.key`, and a publish leaves them out, so nobody can guess a secret from them. Machines that share a [private place](#a-private-place) share the key there, so the same scan gives the same findings on each. After a publish, a clone without the key sees the same result as a new finding. On a private board the hashes are in the board, beside the finding. They stay there: if the repository turns public later, everyone can read them, as the finding itself.
- **An import is not a look.** The step still asks someone to look.

**To publish one,** press **Publish…** on the finding, or run `git board cycle <issue> publish-findings` in a terminal. A person reads the whole text and says yes. An agent and a script are refused. The finding, its answers and, with the last finding, the looks become comments with their author and date. The next push or sync sends them. It cannot be undone, and `git board undo` refuses it: a comment that you delete later stays in the board's history, and on the forge.

**Findings that the board has already,** from before or from an older git-board: a sync does not send them to a forge that is not private, and says that they wait. Each one says it too, on the page and in the terminal, when a sync sends to a forge. **Publish…** and `publish-findings` take these as well, and the next sync sends them. git-board does not ask the forge who reads it to show you this, so it says it on a private forge too: there the sync sends the finding, and you have nothing to do. A git push sends them, and says so.

**What this does not do:**

- The file is not encrypted. Someone who can use your account on this computer can read it, or delete it. A delete leaves no trace.
- The finding is lost with the clone. A cloud machine that goes takes its findings with it. Before you delete a clone, `git board state` and the Start page say what is only there.
- The merge waits in this clone only. A teammate does not see the finding, and their merge does not wait. A merge made on the forge's own site is not stopped, whoever makes it.
- "Private" is asked when the finding is recorded, and not later. When a repository turns public, everyone can read the findings that its board has.
- Only a sync to a forge holds back a finding that the board has already. `git board export` writes it in its files. On a board kept as Markdown files, it is in them, and a plain `git push` of the folder sends it.
- git-board reads the remotes as `git remote` lists them. One that is defined only in the old `.git/remotes` or `.git/branches` folder is not seen, and is not asked who reads it.
- What a person types elsewhere is not covered: a comment, a commit message, a pull request, the reason of a sign-off.
- An older git-board on another machine still writes findings in the board, and sends them. Update it.
- A page opened from another machine (`--addr`) is told nothing of these findings, and cannot record one. The server knows such a request by its address, or by the header that a proxy adds. A tunnel that adds no header is not seen, and its visitors can read the findings.

A project that has a status or a sign-off named `security` keeps it as a sign-off.

A criterion can name the check or the suite that proves it. Put the marker at the end of its line, for example `- [ ] The login repairs itself (proved by: e2e)`. The name is a `[cycle.checks.<name>]` or a `[cycle.tests.<name>]` table on the base. A second marker tells a person how to test the criterion: `(how: open Settings, Sync)`. The page shows the criterion without its markers.

At Verify, a criterion with `proved by` counts as checked when its check or suite has a signed result that passed. That result must be at the commit the sign-off reads. After a merge, this is the merged commit. Before a merge, it is the head of the branch. The page then lists the criterion under Proved by a test, with nothing to do. In all other cases the criterion stays with the criteria for a person to check. The page says why, for example `e2e: not run`, and offers a run of that check or suite on this machine. A name that the base does not declare is never proven. A description with no marker works as before.

A comment is the viewer's when git-board's identity wrote it, since the server writes as that identity. Anyone else's comment counts under its author's forge login. The server refuses a card action from anyone but the gate's person with `waits for the <role> role: <login>`.

### Tests and checks

The cycle runs the project's own commands, and keeps each result as proof in git: a signed line in a git note, which any clone can read and check without git-board's server or the forge (docs/adr/0001-proof-cycle-and-findings.md). Two tables, with the same keys:

- **`[cycle.tests.<suite>]`** is a test suite. Tests never gate a move. A run starts a suite only when the request names it (A run, below).
- **`[cycle.checks.<check>]`** is a fast check: lint, vet, a type-check. Mark ready for review waits until every check is proven at the branch's last commit.

```toml
[cycle]
signers = ".allowed_signers"              # the default

[cycle.tests.go]
run = ["go", "test", "./..."]
files = ["**/*.go", "go.mod", "go.sum"]   # everything it reads
tools = [["go", "version"]]

[cycle.tests.web]
run = ["npm", "test"]
dir = "web"
files = ["web/**"]

[cycle.tests.e2e]
run = ["npx", "playwright", "test"]
where = "ci"                              # the forge's: listed, never run here

[cycle.checks.vet]
run = ["go", "vet", "./..."]
files = ["**/*.go", "go.mod", "go.sum"]
env = { CGO_ENABLED = "0" }
```

| Key | Default | What it does |
| --- | --- | --- |
| `run` | required | The command, as an argv. It is never a shell line, and nothing from the page reaches it: the page only picks a suite by name. |
| `files` | the whole tree | Git glob pathspecs (`**/*.go`, `web/**`) of every file the command reads. They make the result's key, and they decide which suites the diff touches. List the lock files and generated inputs too, and the file that defines the command: the `Makefile` for `make vet`, a script for `sh check.sh`. If the list is too narrow, a change the command reads keeps an old proof. |
| `dir` | the checkout's root | Where the command runs, relative to the root. It can't contain `..`. |
| `where` | `"worktree"` | `"ci"` marks a suite that the forge's CI runs (e2e, Lighthouse, performance). It is listed but never run here, and a check with it doesn't gate. |
| `env` | none | Variables the command runs with. Names are in capitals, and they are part of the key. The only others passed through are `PATH`, `HOME`, `TMPDIR`, `GOCACHE`, `GOMODCACHE`, `GOPATH`, `GOFLAGS` and `npm_config_cache`. |
| `tools` | none | Version commands, such as `[["go", "version"]]`. They run in the checkout before the command, and the hash of their output goes into the line as `tools=`, so a reader can see two runs used the same toolchain. |

A suite's name is letters, digits, `_`, `.` and `-`. The table `[cycle.tests.<suite>]` used to be the key `tests` under `[cycle]`, the test-file patterns, which is now `test-files`. A list under `tests` is refused.

**The base branch's file rules.** A run and the gate read `.git-board.toml` and the signers file from the base branch. The base is `origin/main`, or whatever Branches works out, never the issue's branch. So a branch cannot add a command that then runs on its reviewer's machine, and it cannot add its own signer. A change to these tables counts once it is committed on the base. Settings › Advanced still shows the working tree's file.

**A run.** Two things run the checks: **Run the checks** in the cycle box on the issue's page, and `git board verify --run` in a terminal. Both run each `[cycle.checks.*]` that is not proven at the commit and has no `where = "ci"`. A check already proven there is skipped. The button shows at Code and Review, under the list of the checks at the head, when one of them is not proven. It runs at the head of the issue's branch. The command runs at the commit it names, `HEAD` by default. Each check runs like this:

1. `git worktree add --detach` checks out the commit into a temporary directory, so nothing uncommitted leaks in. The directory is removed when the check ends, also when it fails or is stopped.
2. The `tools` run, then `run` runs from `dir`, with the environment cleared, for 20 minutes at most.
3. Exit 0 is PASSED. Any other exit, or the timeout, is FAILED. A command that can't start at all, such as a missing binary, records nothing and says why: neither the agent nor a missing tool decides a verdict.

The button calls `POST /api/issues/{id}/tests/run`. The server answers `202` at once with the checks it runs and the commit, and the run goes on in the background. A body `{"names": ["go"]}` runs the named checks or `[cycle.tests.*]` suites instead, proven or not. A server runs one run at a time: a second one gets `409 busy`. After each check, and when the run ends, a `checks` live event names the issue, and the page reads the cycle again to show the new verdicts.

Under the checks, the cycle box lists each `[cycle.tests.*]` suite with its verdict and signer at the head (`ci: PASSED, signed by alice`, `e2e: not run`). Tick the checks and suites to run, and press the button: they run together, and it sends `{"names": [...]}`. With none ticked, **Run the checks** runs each check that is not proven. A `where = "ci"` suite says that it runs on the forge, and has no box.

Press a verdict to read what that run printed, from its end. The output stays on the computer that ran it: `GET /api/tests/log/{log}`, or `git board verify --log <name>` in a terminal.

**Red before green.** For a kind whose rule is `failing-test` (a bug), the box also shows the checks and suites at the commit that added the issue's first test. The test must fail there: if it passes, it does not show the bug. **Run them before the fix** runs them at that commit (`{"red": true}`). In a terminal, name the commit: `git board verify <commit> --suite unit --run`.

 While a run is busy, the buttons say so. When the run ends and its proofs did not reach origin, the box says why (`proofs not pushed: ...`).

**The line.** A result is one line, appended to a note:

```
v1 vet PASSED key=5f3a… platform=darwin/arm64 tools=sha256:9c1e… commit=4c1e2a0… at=2026-10-22T09:14:03Z dur=12s log=sha256:e3b0… sig=U1NIU0lH…
```

The note isn't attached to the commit but to a **content key**: the hash (`git hash-object`) of a text that names the check, its `run`, `dir` and `env`, and the blob of every file `files` selects at the commit. So a commit that changes nothing the check reads keeps its proof, and so does a rebase. `commit=` is there for reading only.

**Signing.** git's `user.signingkey` names the SSH key file, the same one `gpg.format = ssh` signs commits with. A `.pub` path works too: ssh-keygen then finds the private key beside it, or in ssh-agent. A public key written into the config itself (`key::ssh-ed25519 AAAA…`) works as it does for git: ssh-keygen signs with the matching private key in ssh-agent. The line is signed with `ssh-keygen -Y sign -n git-board-ci`. If `user.signingkey` is unset, Run says so before anything runs.

**The signers file.** The file is `[cycle] signers`, `.allowed_signers` by default, in OpenSSH's `allowed_signers` format, with one line per person:

```
alice namespaces="git-board-ci" ssh-ed25519 AAAAC3Nza… alice@laptop
```

`ssh-keygen -y -f ~/.ssh/id_ed25519` prints the key part. A line counts only when its signature verifies against this file, as read at the base branch. A signature made with another namespace (git's own commit signatures use `git`), a changed line, or a key the file doesn't list is dropped. Without the file nothing verifies, so nothing is proven.

**The writer.** Each clone writes to its own ref, `refs/notes/ci/<writer>`. The writer name is `git config git-board.writer`, set on the first run to `<user.name>-<host>-<4 hex>`, so two clones of one person never share a ref; worktrees of one clone share it. A write is a compare-and-swap (`git update-ref <ref> <new> <old>`, retried), because `git notes append` alone loses lines when two worktrees write at once. A reader takes the union of `refs/notes/ci/*` and, for fetched results, `refs/notes/remotes/*/ci/*`.

**The sync moves the notes.** With the cycle on, `git board sync`, `pull` and `push` move the proofs with the board. The pull step fetches every writer's ref into `refs/notes/remotes/<remote>/ci/*`. The push step pushes this clone's own `refs/notes/ci/<writer>`, through the same guards as the board's push. That push only fast-forwards. If the remote's copy has lines that this clone doesn't have, the sync tells you and goes on: git-board never forces it. With no proof on either side, the sync makes no ref and says nothing.

A reviewer without git-board fetches the notes with one refspec:

```sh
git fetch origin '+refs/notes/ci/*:refs/notes/remotes/origin/ci/*'
```

Then the reviewer verifies a line with git and `ssh-keygen` alone, as [Proof notes › A proof read by hand](../spec/proof.md#a-proof-read-by-hand) shows.

Never run `git notes prune` on these refs: no object stands behind a content key, so prune would delete every result. And don't set `notes.rewriteRef` for them: a rebase must not copy a proof onto content it didn't prove (the key already carries a proof across a rebase that leaves the files alone).

**The verdict.** For each writer, its last line that names the check and the key, and that verifies, is that writer's verdict. A check is proven when one writer's verdict is PASSED and none is FAILED, so a red run stays red until that writer runs the check green again.

**The gate.** Mark ready for review is a `POST /api/issues/{id}/cycle/ready-for-review`. It moves the status only when every `[cycle.checks.*]` that doesn't have `where = "ci"` is proven at the branch's head. Otherwise it answers `409 unproven` with the reason, which shows under the card. The reasons are:

- `vet FAILED, signed by alice on 2026-10-22 11:14:03`;
- `vet not run at 4c1e2a0`;
- `no signers file .allowed_signers on origin/main: no result can verify`.

With no checks declared, the gate is open, and so it is for an issue with no branch. Tests never gate. The gate belongs to the card: dragging the card on the board, or editing the status field, still moves the status.

**The log.** A run's output is kept in the clone that ran it, at `<git common dir>/git-board/ci/<sha256>`. The line carries its hash. No page shows it yet: read the file there.

**Writing the checks.** While a project has no check, Settings › Cycle has one button: **Set up the cycle for this project**. It reads `lefthook.yml`, else the `Makefile`, else `package.json`, and shows the checks and the test suites that it found. One Save writes them in `.git-board.toml`, and your public key in the signers file. In a terminal, `git board cycle setup` shows the same, and `--write` saves it. Then commit both files on the base: the checks and the signers count from there. You can also write the `[cycle.checks.<name>]` tables by hand.

The same page lists the signers, and adds or removes one. In a terminal: `git board cycle signers`.

**Only from this machine.** A run executes the branch's code and signs its proof with your key. So `POST /api/issues/{id}/tests/run` answers only the board's own page, on a loopback address. It answers `403` to another address, to a script, and on a server that other machines reach (`--addr`). A script runs `git board verify --run`.

**Verifying without the server.** `git board verify [commit]` applies the same gate in any clone, with no server. The commit defaults to `HEAD`. It prints each check's verdict at the commit, and exits 1 when the commit is not proven. `--run` first runs the checks not proven at the commit, as the button does, and prints a line for each on stderr. The verdict on stdout keeps its form. The base defaults as on the server: `[branches] base`, else origin's default branch, else `main`, and `origin/<name>` when that exists. `--base` names another.

```console
$ git board verify fix/2518-retry
4c1e2a0 against the checks on origin/main
  typecheck    not run
  vet          PASSED, signed by alice on 2026-10-22 11:14:03
error: not proven: typecheck not run at 4c1e2a0
```

`--suite <name>` reads the named checks or `[cycle.tests.*]` suites instead of the checks. Repeat it, or give a comma list. When each named suite is proven at the commit, the command exits 0. Otherwise it exits 1. A name that the base does not declare is a usage error, exit 2. With `--run`, it first runs each named suite that is not proven, then prints the same verdict.

```console
$ git board verify --suite ci,e2e --run
```

A run that writes a line then pushes this clone's proofs to `origin`. The button's run does it, and so does `git board verify --run`. It pushes the writer's own ref, as the push step of a sync does, without the board's guards. It never forces. If there is no `origin`, or if the push fails, the run prints one line. The verdict stays the same.

git-board's own `.git-board.toml` declares two suites, the commands of its two GitHub jobs:

```toml
[cycle.tests.ci]
run = ["make", "ci"]
files = ["**"]

[cycle.tests.e2e]
run = ["make", "web-e2e"]
files = ["**"]
```

`files = ["**"]` is every tracked file. A change to any file, a docs page too, makes the proof stale, as a run on GitHub sees it.

#### On GitHub

On a pull request, each job of `.github/workflows/ci.yml` first fetches the base branch and the proofs. Then it runs `git board verify --suite <suite> --base origin/<base>`, with the suite `ci` in the test job and `e2e` in the e2e job. The job's log shows the verdict, the signer and the date. When the suite is proven, the job ends there. When the suite is not proven, or the read fails for any reason, the job runs whole.

- A proven pull request skips the run.
- A proof made on macOS replaces the Linux run on the pull request. A failure that only Linux shows is then seen on main after the merge.
- GitHub checks out the merge of the pull request into its base. A branch behind its base has other content there, so its proof does not count. Rebase the branch on the base, run the suites, then push.
- The proofs reach GitHub with the run that made them, or with `git board push`. Push them before the pull request's jobs start.
- A push to main never reads proofs. Both jobs always run whole there.
- The rules and the signers come from the base branch, never from the pull request. That does not protect main by itself: a pull request brings its own workflow file, and that file can skip the check. The guard is who can push a branch to the repository.

### The Work page

**Work** (`/work`, first in the header) is what needs a person, computed from every open issue's step. **Mine** is the viewer's: **Needs you** lists the issues whose gate waits for the viewer, or where another person asked them something, oldest wait first, with the step, what it waits for, since when, and the action (the three risk buttons, Answer, Read the plan, Review, Sign off, or Open); **Waiting on others** lists the issues the viewer is involved in (author, or named by a field such as `pm:alice`, on the issue or inherited from `[roles]`) whose gate waits for someone else. **Team** is every open issue: anyone's gates join Needs you, and the rest join Waiting on others. An issue is in one group at most. What waits for the forges is Settings › Sync's.

A question is a comment by someone else than the viewer with `ask` metadata, or, failing that, whose text ends in a question mark; the viewer's next comment answers it. Since is the issue's last state change (a status, label, title or card comment), not a plain comment. `GET /api/cycle?who=me|team` returns the groups, paged as the lists are; it needs an identity with a login, as the Inbox does.

## Worktrees

git-board starts no coding agent and makes no worktree: v0.12 moved them
to a program of their own, `git-board-agents` (`git board-agents`, in
`contrib/board-agents` until it has its own repository; [ADR
0006](../adr/0006-one-binary-in-layers.md)). It runs
[wtx](https://github.com/EPFL-ENAC/wtx), one agent, one worktree, one
branch, one PR, and speaks to the board through git-board's command line
and HTTP API alone. Its README says how to install it, what it needs, and
its commands: `start`, `brief`, `approve`, `status`, `stop`, `done`,
`risk`.

Settings › Worktrees, the issue page's agent panel and the Work page's
Agents were v0.11's; they are not in git-board's web app.

## Numbers

A project can number its issues itself, `CO2-3075`, instead of leaning on a forge's numbers. The counter is in git, `refs/board/seq` on `origin` (never a mirror): no key here. A board kept elsewhere ([Where the board is kept](datastores.md)) keeps it there: a row in PostgreSQL, `<folder>/.board/numbers` in a Markdown folder, which numbers on the default branch alone (on another, Settings › Numbers says why numbering waits). Start it once, for everyone, from **Settings › Numbers** (`#/settings/numbers`): it suggests a prefix from the repository's name (`git-board` → `GB`, `co2-calculator` → `CO2`), takes the start (above every number an issue has on a forge, below), and names what it pushes and where before **Start numbering**. Once started, the page shows the prefix, the start, the next number and how many issues have one. It says how many have none and which numbers they take, and **Number them now** numbers them. `git board numbers --dry-run` says the same. Or from a terminal:

```bash
git board numbers init --prefix CO2 --start 3052
```

Choose the prefix once: issues carry it wherever a forge could read the number, in branches (`fix/co2-3075-…`), pull request titles, commits and messages. A bare number collides with the forge's own: GitHub links `#3075` or a branch's `3075` to its issue 3075. `start` is one more than GitHub's highest issue or pull request number (`gh api 'repos/OWNER/REPO/issues?state=all&per_page=1' -q '.[0].number'`). GitHub numbers below it stay the issues' own: `#2518` is `CO2-2518`, even for an issue imported later. Every other issue, made here or brought in from a forge, gets the next number with the next push to `origin` you ask for: **Sync** in Settings › Sync or `git board sync`, **Number them now** in Settings › Numbers, or `git board numbers`. The counter only names issues origin has, so other clones never see a number for an issue they can't get: `git board numbers` numbers what was pushed already, and a sync pushes the issues first. Until then an issue shows its short id. Nothing pushes the counter on its own: not creating an issue, not a forge sync. Pushing the counter is the lock: when two clones number at once, git refuses the second push and that clone takes the next number.

After the switch, a bare number (`3075`, `fix/3075-…`) and `CO2-3075` are the project's number; `#3075` is always a forge's. git-board always writes a project number with its prefix; `#N` is only ever a forge's. Cards, rows and the issue page show the number before the title.

## People

A sync makes a person for each forge account it meets. Someone with an
account on GitHub and one on GitLab can then be two persons on a board.
Settings › People lists everyone with their accounts, and has two buttons
for each person:

- **Add an account** takes a forge and a login. git-board asks that forge
  once who the login is, and keeps the account on the person. The forge is
  one of the board's forges, or github.com. A person with a github.com
  account shows their GitHub picture.
- **Same person as…** takes another person. Each takes the accounts of
  the other, and every list then shows the two as one, under the name you
  choose. What each wrote stays theirs. To part them, remove the shared
  accounts from one.

A GitLab account shows the picture GitLab has for it, after the next
sync: a sync asks the forge for each account of its host that has no
picture yet. Add an account with their GitLab login gets it at once. The
page loads it through git-board's server, which sends the forge's token.
A picture that does not load shows initials. `git config board.avatars none` shows initials only.

Nothing here is in `.git-board.toml`: people are kept with the board, in
`refs/board/person`.

## Signing

A signature proves who wrote a change. git-board signs what you write in it, as
git signs a commit, with the SSH key that git's `user.signingkey` names. Without
such a key nothing is signed, and nothing asks for one.

**Who can sign.** The public keys are in the signers file, `.allowed_signers`, with
the login of their person:

```text
alice namespaces="git-board-change" ssh-ed25519 AAAA…
coder@alice namespaces="git-board-change" ssh-ed25519 AAAA…
bob valid-before="20270101",namespaces="git-board-change" ssh-ed25519 AAAA…
```

Settings › Keys adds a key, ends one or removes one, and so does `git board keys`.
The file counts from the base branch: a new key is a change to the repository, and
who accepts that change says that the key is theirs. The second line is the key of
an agent of Alice. Bob left: what he signed before 2027 stays good. Without the
file, no change shows who signed it.

**What the page says.** Beside a change: "signed", "signed by the agent coder",
"signed, key not listed", or that it is not signed by its author. A decision
without a signature says "not signed". A comment without one says nothing.

**What the project asks.** Without the setting, a decision counts as before,
signed or not. Only one whose signature belongs to another change does not count.
With it, a decision counts only with a good signature of its author:

```toml
[signing]
required = true
```

A decision is an approval, a sign-off, a request for changes, the risk, and the
answer to a security finding. The issue's step then leaves out each one that has no
good signature, and says which and why. A review or an approval given on GitHub or
GitLab has none, so it does not count. A comment never needs one. A person without
a key can write, and not decide.

**What your computer signs.** Each change. `git config git-board.sign decisions`
signs only decisions, and `none` signs nothing. A security key that asks for a
touch signs only decisions, unless you write `all`. A key that does not answer
loses no text: the change is written without a signature, and Settings › Keys says
so.

**A server signs for nobody.** On a server that other computers reach, nothing is
signed with a key of the server. A person decides there with a **passkey**: the
finger, the face or the PIN of their own computer or phone. Settings › Keys makes
one, and gives a line to send to a developer, who lists it with **Add someone's
key**. From then on, each decision on the page asks for the passkey, and a comment
does not. A page needs https for that, and a passkey belongs to one web address: on
another one the person makes a new one. A person without an SSH key can use one on
their own computer too, at `http://localhost:8080`.

**An agent** gets a key of its own, in `GIT_BOARD_SIGNING_KEY`. Without it, an agent
that runs in your account signs with your key, and nobody can tell the difference.

## Release

*These are the forms of Settings › Release; this section is the reference.*

`[release]` is how the project's code reaches its environments: the ordered `environments`, the `checks` a merge must pass, what to build (`images`, `chart`) and the config repos holding each environment's overlay (`[[release.deploy]]`). Without `environments` or `binaries`, the project has no releases. See [ADR 0024](../adr/0024-releases.md).

In the web page, Settings › Release has a button, **Discover from the repository**. It fills the form from the files of the repository, and saves nothing until you save:

- an image for each `Dockerfile`, the one at the root and the one in each folder
- the chart in `helm/` or `chart/`
- `make ci` as the checks, when the Makefile has a `ci` target
- the main packages as `binaries`
- the deploy target, the registry and the environments `dev` and `prod`, when a GitHub workflow uses `EPFL-ENAC/epfl-enac-build-push-deploy-action`. The target is the folder `<org>/<repo>/overlays/{env}` of `EPFL-ENAC/enack8s-app-config`, and the registry is `ghcr.io/epfl-enac/<org>/<repo>`.
- the same from a `.gitlab-ci.yml` that includes the component `EPFL-ENAC/build-push-deploy`. The registry is the first `prefix` of its `registries`, and each `DEPLOY_ENV` that a job sets is an environment.

The page lists what it found, and what the files do not tell.

A Go program with no deploy targets lists `binaries` instead: the main packages to build per platform and publish as archives on the forge's release. Settings › Release shows them under **Binaries**, the `build` command included, and **Discover from the repository** finds the main packages.

| key | meaning |
|---|---|
| `binaries` | main packages, `["./cmd/git-board"]`. A table with binaries and no environments is enabled: every cut is a final, deployed nowhere. |
| `platforms` | `os/arch` to build for; default `linux/amd64`, `linux/arm64`, `darwin/amd64`, `darwin/arm64`, `windows/amd64`. |
| `build` | a command run with `sh -c` in a clean checkout of the tag instead of the Go builds, `"make dist"`; it leaves the archives in `dist/`. It runs with `VERSION` set to the tag and `SOURCE_DATE_EPOCH` set to the commit's date. |
| `deliver` | a command run with `sh -c` in the clean checkout of the tag, once per archive, with `FILE`, `NAME`, `TAG` and `SHA256` set. It puts the file at a place of yours and prints the file's address on its last line. Its other output shows in the cut's step. A failure fails the cut. With `[uploads]` set up, the archives also go to the bucket, at `<prefix>/releases/<tag>/<name>`, and a file already there is never replaced. The bucket's files are public to anyone who has their address, a private repository's too. |

The environments have roles, from their order. The one that **follows** the trunk takes its head (`dev` when listed, else none). The **last** takes final releases. Those **between** take candidates. One environment that is the followed one has no releases.

```toml
[release]
remote = "origin"
environments = ["dev", "stage", "prod"]
checks = "make ci"
images = [
  { name = "frontend", context = "./frontend" },
  { name = "backend", context = "./backend" },
]
chart = { path = "./helm", registry = "oci://ghcr.io/acme/app/helm" }
version_values = ["backend.env.APP_VERSION"]

[[release.deploy]]
repo = "git@github.com:acme/k8s-app-config.git"
path = "apps/app/overlays/{env}"
registry = "ghcr.io/acme/app"

[[release.deploy]]
repo = "git@github.com:acme/openshift-app-config.git"
path = "apps/app/overlays/{env}"
registry = "quay.example.org/acme"
```

| Key | Default | What it does |
| --- | --- | --- |
| `remote` | `origin` | The authority: tags and release records are pushed there, and a refused push is the lock. Other remotes are mirrors. In a fork's clone, `origin` is often the upstream, which takes no push from you: the cut's dialog checks that the remote takes a push before any tag is made, and **Discover from the repository** proposes a remote that does. |
| `environments` | none | The environments in order, each once. The last takes finals, the ones between `follow` and the last take candidates. |
| `follow` | `"dev"` when listed | The environment that follows the trunk's head. It must be one of `environments`; `follow = ""` means none does. |
| `checks` | none | The command run on a merge's exact tree before it reaches the trunk (`make ci`). |
| `images` | none | The images to build, each a `name` and a docker build `context`. |
| `chart` | none | The helm chart: its `path` and the OCI `registry` it is pushed to. |
| `version_values` | none | Dotted paths under the chart entry's `valuesInline` that get the version as a string (`backend.env.APP_VERSION`). |
| `builder` | the local buildx builder | A remote buildx builder to build on. |
| `prepare` | none | A bash command run in the clean checkout of the commit before its first image is built. It brings what the build needs and git does not hold, such as a dataset. It runs on your machine with your credentials. If it fails, the build fails. |
| `deploy` | none | One `[[release.deploy]]` per config repo: its `repo`, the overlay `path` (with `{env}`, replaced by the environment) and the `registry` of its images. |
| `argocd` | none | The address of the Argo CD server that deploys the overlays, `"https://argocd.example.org"`. git-board reads there what really runs, and writes nothing. |

A deploy edits the overlay's `kustomization.yaml` and nothing else (comments, key order and other entries stay): the `images[]` entry named `<registry>/<image>` gets `newTag` and `digest`; the `helmCharts[]` entry whose `repo` is the chart's `registry` gets `version`, and each `version_values` path under its `valuesInline` gets the version; `commonAnnotations` `git-board/commit` and `git-board/version` record what runs.

**What a release carries.** The draft of a release finds its issues in the merges since the last final release. Three things name an issue:

- the name of the merged branch, as `fix/222-…`;
- the end of the first line of a commit, or of the merge request's title: `sync: it asks (#222)`;
- a line of its own in the text of a commit or of the merge: `Refs: #222`, `Closes #222`.

`#222` is the number on the forge that the release's remote points to. The board's own number has its prefix: `GB-12`. A number anywhere else in a text is only a mention, and is not listed. A commit made on the trunk without a merge, as a squash makes, is not read: the draft says how many there are, so that you can look at them and add to the notes what they miss.

An issue with the label `breaking` makes the next version a major one, and has a line at the top of the notes. Say what people must do in a commit that names the issue, and that text goes in the line: `BREAKING CHANGE: add --yes in your scripts`. Without it, the line sends the reader to the issue.

When a commit says `BREAKING CHANGE:` and its issue does not have the label, or the merge names no issue, the draft says so. The text is in the notes, under "Breaking changes", but the version does not count it: add the label to the issue, or choose the version yourself. The text of a commit is shown as it is written: an `@name` in it calls nobody, and HTML does nothing.

An issue whose work was reverted since is not in the notes, and the draft says that it was reverted. git-board reads the line that git writes, "This reverts commit …", of the merge, or of its one commit when it brought only one. For one of several commits, only what that commit names is taken out. A revert that is reverted itself takes nothing out.

**Cut a release** on the page, and `git board release cut --dry-run` in a terminal, show the draft before anything is tagged or pushed. The draft fetches first, so tags and release records can come in. To see if the remote takes a push it does a dry run, which does not start your pre-push hook. Both say which issues are still open, as a merge can be only a part of the work, and which merges name no issue.

**Argo CD.** The overlays say what must run. With `[release] argocd` set, the Releases page also shows what Argo CD says really runs. For each overlay, it finds the application whose source is the config repository and the overlay's path. Then it shows three facts: the sync (synced or out of sync), the health, and a note if Argo CD did not see the last deploy yet. Set `ARGOCD_AUTH_TOKEN` to a read-only token in the environment where git-board runs, and `ARGOCD_SERVER` to the host of that server. git-board sends the token only when the two servers are the same, because a branch can change the address in `.git-board.toml`. Never write the token in a file of the repository. git-board sends one `GET` request to that server, over https only, and waits five seconds at most. If the server does not answer, the page says so and shows the overlays as before.

**The scan.** A build scans its image with trivy and refuses one that has a HIGH or CRITICAL finding with a fix. A cut scans each image again by digest, built or reused, and keeps the counts by severity on the record. That second scan stops nothing: a finding known since the build is recorded, and the release's page shows it as a warning. If trivy cannot read an image, the scan step says so and the record keeps the counts it had.

**Signed releases.** A cut signs each line of the record that says one artifact is at one place with its digest. It signs with git's `user.signingkey`, as a check result is signed, in the namespace `git-board-release`. The signers file of `[cycle] signers` says who signs a release. Add the namespace to the line of each person or builder who does:

```
alice namespaces="git-board-ci,git-board-release" ssh-ed25519 AAAAC3Nza… alice@laptop
```

A release's page reads the signers file at the base branch and shows one of three words for each artifact:

- Recorded: someone said so, and no signature verifies.
- Signed: a signer of the file vouches for the digest.
- Rebuilt: two signers of the file built the artifact and got the same digest.

A cut signs its tag when git's `gpg.format` is `ssh` and `user.signingkey` is set, as `git tag -s` does. A key that does not answer makes no tag, and the cut stops there: the tag is the decision to release, and a person signs it. The release's page names the tag's signer when that person's line of the signers file names the namespace `git`.

A published line never waits for a signature. If `user.signingkey` is unset, or the key does not answer, the cut writes the lines unsigned and its record step says why. To sign them later, run `git board release cut <tag>` again. To rebuild a release as a second party, run the same command in your own clone: an archive that git-board builds from `binaries` is the same bytes on each build of one commit with one Go version. A `[release] build` command makes its own archives: it runs with `SOURCE_DATE_EPOCH` set to the commit's date, and it is the same bytes twice only if the command makes it so.

## Repos

*These are the forms of Settings › Repos; this section is the reference.*

```toml
[repos]
list = ["acme/app"]
```

`list` is the GitHub repositories the project spans, the first one numbering the issues; without `[repos]`, origin's when it is on GitHub.

`git board lint --create-labels` compares the labels the file implies with each repository's, and each `[forges]` table's, and `--apply` makes the missing ones there with their colors and descriptions ([lint](cli.md#lint-drift-between-the-issues-and-the-file)). Settings › Labels doesn't compare them.

An issue's `assignee:<login>` labels are always the forge's own assignees, on every forge (GitLab's free edition takes one; the others stay in git-board).

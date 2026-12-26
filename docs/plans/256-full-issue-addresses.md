---
issue: "#256"
status: accepted
summary: Every place that takes an issue also takes its forge number and its full address, and refuses a name that can mean two issues.
---

# A full address for an issue

## The rules
1. One reader of names. The page, the commands, the terminal UI and the fields ask the same one.
2. A name never opens the wrong issue. If it can mean two, git-board names both and opens none.
3. Reading a name needs no network.
4. Every documented name works as before (`docs/guide/cli.md`, "Naming an issue").

## Decisions
### 1. What each name means
Today `Resolve` (`domain/issues/list.go:448`) takes an id's prefix, `CO2-3075` and `#2518`. A bare `222` is read as an id's prefix only: this is why `cycle 222` fails.

| Name | Means |
|---|---|
| an id's prefix with a letter, or of 7 characters and more | as today |
| `GB-121` | as today |
| `#222` | as today: the forge's number only. If no issue has it and GB-222 exists, the error says so |
| `222`, digits only, up to 6 | **new:** GB-222, or #222 on a forge. One issue: it opens. Two: refused. Never the start of an id: when no issue has the number and an id starts with it, the answer names that issue and opens none. On a board where no issue has any number, digits start an id as before |
| `github.com/guilbep/git-board#222` | **new:** that number on that project |
| `github.com/guilbep/git-board#GB-121`, or `#` and an id of 7 characters or more | **new:** for an issue that is on no forge yet |
| an issue's page on the forge, `https://…/issues/222` | **new:** the same as its address |

A refusal says: "222 can mean GB-222 (Export CSV) or #222 on github.com/guilbep/git-board (Say what a send writes). Use GB-222 or #222."

**One thing changes on purpose.** Today `222` opens an issue whose id starts with 222, without a word. On 5,000 issues, about one id does. Now it does not: "no issue has number 6781; 6781abc (Export CSV) starts with it: use that name", exit code 3. The guide asks for 7 characters or more, so nothing documented changes.

**A link that shows one issue and holds the id of another:** the id wins to read it, with a note ("the link shows github.com/guilbep/git-board#222, its id is GB-2"). A command that writes refuses it when the shown address is on a project of this repository, or is another issue here. Under a project's old name, the note is enough.

With several forges, `#222` stays refused when it is two issues, and now names both with their addresses. **Out:** merge requests and pull requests (`!12`, `/pull/12`). They are not issues, and the answer says so.

### 2. Who reads names today
- **Already on `Resolve`,** so they gain it at once: every command with `<id>`, every route with `{id}`, `:` in the terminal UI, `--duplicate-of`.
- **Has its own reader:** `named` for `parent` and `blocked-by` when a sync writes them (`app/links.go`). It moves to the shared rules, and keeps its own minimum of 4 characters for an id. An address of another repository stays a plain value there.
- **Stays apart:** `project resolve` takes a GitHub number, as its help says (`ParseIssueRef`, `app/project.go`). Branch names cannot hold an address, and `fix/222-…` keeps its meaning (`Names`, `tools/branches/branches.go`). `me` takes persons, not issues.
- **A plan's front matter** (`domain/cycle/gather.go`, `gatherCode`) looks for the project's number, and reads `"#251"` as GB-251. It also gets the issue's addresses, on each place it is on, with its number there, its project number or its id. A bare `#N` stays the issue's own number only: the forge's number would give GB-251 the plan of GB-300 when GB-251 is #300 there.

### 3. The address
`<host>/<path>#<number>`. The path has any depth, for GitLab's groups. Small and capital letters are the same in host and path. The host keeps a web port (`gitlab.lab.ch:8443`), never an ssh port.

**The projects this repository answers to** come from three places, all on the disk:
- the page address of each issue on its forges, kept in the board (`Forge.URL`, `domain/issues/issue.go:64`). A GitLab project can be known by a number in the settings, and this has its real path;
- the `[forges]` tables;
- origin's URLs, as written and as git resolves them (`insteadOf`), which `foundForges` reads already (`app/forges.go`). https, ssh, `git@host:path` and `.git` give one place (`FromRemote`, `forge/discover.go:29`). A host that is no known forge still gives a place here.

**An issue's own address** is the one the page copies:
1. its number on origin's project;
2. else its number on the first forge that is not a backup;
3. else origin's place with `#GB-121`, or with the first 7 characters of its id.

No forge and no origin: it has no address, and the page copies its id. The older forms still work when an issue gets a forge number later. **Forks:** origin can be your fork, with the issues on the original project. Rule 2 then gives the original's address. The fork's address answers too, for project numbers and ids.

### 4. A link, and its permanent id
Copy gives Markdown, or the plain address:

```
[github.com/guilbep/git-board#222 Say what a send writes](https://github.com/guilbep/git-board/issues/222#git-board-1f3c…)
```

- The whole id is after the last `#` of the URL. GitHub and GitLab ignore it, so the link opens the right page there and reads well. An issue on no forge gets the project's page instead.
- **git-board reads the id first,** then the address. So a link holds when the project is renamed or moved, or when an old name is given to another project.
- A plain address with an old name works while the board knows an issue under that name, as each link in the board keeps the name it had.
- When the id is not here but the address is, git-board opens the issue and says that the link's id is another one (the board was started over).

### 5. An issue of another repository
The reader answers "elsewhere", which is not "not found": "gitlab.epfl.ch/lab-a/project#12 is in another repository, not in this one". #257 will look for it on the computer at this one place.
- **Page:** the address stays readable, with "not in this repository" on click, and a link to the forge when the text had one. No red error.
- **Command:** the same sentence, and exit code 3, so that a script or an agent does not go on.

### 6. The page
- An address or a forge link can be pasted in the command palette. `#/open?name=<address>` opens it too, then shows the usual page `#/issues/<id>`. The usual link does not change.
- "Copy link" (`IssuePanel.vue:396`) gets "Copy address" and "Copy as Markdown" beside it. `show` prints the address, and `show --json` has it.
- In a text, an address of this repository becomes a link to the issue (`web/src/richtext.ts`, which does this for `#12`). The page asks the server on a click only, not for each address it shows.

### 7. A text that names a private project
A text written here goes to a forge as it is (`form`, `domain/issues/issuesync/sync.go`). A copied link holds a project's name and an issue's title, so a comment can tell a public forge about a private project. GitHub also leaves a note on the issue that a link names.
- When a send would take an address of **another** project to a forge that is not private, git-board asks that project's forge who can read it. Public: it goes. Private or no answer: **the text waits.** It uses the hold that security findings use.
- The summary says "1 text names a private project: gitlab.epfl.ch/lab-a/secret". A person who says yes to that summary sends it. `--yes` alone does not.
- It reads widely (`domain/issues/placesin.go`), as a miss is public and a false hold costs one yes: an address whatever surrounds it, a pasted link of an issue or a merge request, a clone URL, the short form a forge links itself (`owner/repo#12`, a project on the target's host: when that host finds none, the text waits only for an owner of this board's own, and one that is on another host only is not asked about), and all of these behind escapes. The page's links stay strict.
- **Not covered:** the git push. The board's texts go to origin whole, as today. The guide says so.

### 8. Hostile input, and speed
- An address has 500 characters at most, a number 10 digits. A host is letters, digits, dots, dashes and a port; a path has no `..`, no empty part, no control character. The page builds links with `safeHref` alone.
- A name is never given to git, a shell or a path on the disk.
- An id's prefix keeps its fast read. Digits and addresses read the list, as `#222` does today. The places are kept with the forges' records, and not computed for each issue. The budget is that of `show`: 15 ms on 5,000 issues (`testdata/perf/budgets.txt`).

## Steps
1. **Read an address.** New `domain/issues/address.go`: parse, write, compare. No git. Tests: a table of good and bad forms, and a fuzz test on its samples.
2. **One reader.** `domain/issues/{list,forges}.go`, `app/{forges,links}.go`. Tests: each row of decision 1; two forges; fork; port; `insteadOf`; old and new project names; no origin; elsewhere; each existing name.
3. **Commands and plans.** `surface/cli/show.go`, `domain/cycle/gather.go`, completion. Tests: `show`, `cycle` and `set parent=`; exit codes; a plan with `"#251"`. `show` prints one more line: `make golden`, its diff reviewed.
4. **The page.** `surface/http/issues.go`, `IssuePanel.vue`, the palette, `richtext.ts`, `MarkdownBody.vue`, the routes. Tests: `richtext.test.ts`; one short browser case: paste, copy, elsewhere. `budget.spec.ts` keeps its numbers.
5. **Private names wait.** `app/{forges,sending,sendingwords}.go`. Tests: public, private and no answer; `--yes`; a yes to the summary; one question to the forge for each project, not for each text.
6. **The docs.** `docs/guide/{cli,forges}.md`, `docs/rewrite/api.md`, `docs/spec/surfaces.md`.

## Risks
- **A short number no longer opens an issue by its id** on a board with numbers. The message gives the name to use.
- **An address follows the forge.** Two people whose origins differ, a fork and the original, can copy two addresses for an issue. Both open it.

## Questions for the owner
1. **`222` when GB-222 and the forge's #222 are two issues: refuse, or take GB-222?** #256 says both. **Recommended: refuse.** An agent on the wrong issue costs more than one more try. **Answer (2026-12-26): refuse, and name both. Digits alone are a number, never the start of an id.**
2. **A comment that names a private project, on its way to a public forge: wait for a person, or go with a warning?** **Recommended: wait,** also with `--yes`. **Answer (2026-12-26): wait for a person, also with `--yes`.**

## Not in this plan
- Finding the other repository on the computer (#257), links between repositories as fields, merge requests, settings with an address.

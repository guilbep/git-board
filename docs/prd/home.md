# Home: one view over many repositories

Status: discussed with the owner on 2026-12-25, widened on 2026-12-26 to whole
organizations, global news and search. The local page, its search
and its news are built
([its guide](../guide/home.md)). The plan for all of it is
[257-home](../plans/257-home.md).
This note keeps what was decided, what was left open on purpose, and why.

## Why

git-board shows one repository. A person with several agents works in many:
they want to see, in one place, who works on what and what waits for them.

It is for one person and their agents first, then one lab, then several labs.

## Before this: the hosted git-board

GitHub #1 (2026-10-15, closed: a PRD and a plan, no code) planned one service
for every repository of an organization, on a server, behind a login. It is the
same view from the other end:

| | Home | Hosted (#1) |
|---|---|---|
| Runs on | a person's computer | a server of the organization |
| For | one person and their agents, then a lab | the whole organization |
| Works offline | yes | no |
| Who can read | what the person can clone | a login and roles |

What both need is built once, for the home first: many repositories in one
program, each opened on demand; the issues fetched without the code; an address
that names the repository; lists over all of them. The hosted service then adds
the login, the webhooks and the deployment. It is the "several labs" step below.

## Decided

1. **Offline first.** Everything works from the disk. The network brings news,
   and is never needed to read or write.
2. **Git is the base.** Each repository keeps its own board, as today. A
   database is a faster copy that can be deleted and built again (ADR 0002).
   It comes when git alone is too slow.
3. **The folders say what there is.** The home reads one root folder:
   `~/git/<host>/<group>/<repository>`, such as
   `~/git/gitlab.epfl.ch/lab-a/project`. The host is whole, as a person can
   use gitlab.com and gitlab.epfl.ch. A clone made in a terminal shows by
   itself. A person can also add a GitHub organization or a GitLab group: its
   repositories then appear in the same tree, with their issues and without
   their code.
4. **A level is a folder.** Company, organization and lab are not three kinds
   of thing. A folder that holds folders gets the same page, at any depth.
5. **An issue has a full address:** `gitlab.epfl.ch/lab-a/project#12`. Inside
   its repository, `#12` and `GB-12` still work. A link keeps the issue's
   permanent id too, as projects are renamed and moved. Without the
   repository, the link shows its address and last known title.
6. **Settings have an address too:** `extends = "gitlab.epfl.ch/lab-a/home"`.
   The nearest value wins: repository, then lab, then git-board. git-board
   always says where a value comes from. Settings can hold commands, so a
   change of a shared one is shown to a person before a new command runs.
7. **The program stays in Go,** with its page inside. A desktop window, an icon
   and an installer (Tauri can wrap an existing program) come last.

Added on 2026-12-26, with the plan:

8. **Home reads, and never changes a clone that a person made.** It writes in its
   cache, its settings, and the folders it made itself. It asks a forge only
   about an organization the person added, and only to read.
9. **A repository without git-board is read from its forge,** into a copy on this
   computer. Nothing is written there.
10. **News and search are over everything,** from the disk, with the rules of
    the inbox and the filter language of one board.

## Left open on purpose

- **Users, roles and groups.** GitHub and GitLab decide who can read a
  repository. What a person can't fetch is not in their home. We wait for a
  real problem before we build more.
- **The home repository.** A small git repository could hold the list of
  projects, the groups, the shared settings and notes. It would set up a new
  computer. It could be personal, shared by a lab, or one inside the other.
- **Notes as Markdown.** The Open Knowledge Format, Markdown files with a small
  header, could suit plans, decisions and notes. The format is young. It does
  not suit issues: two people who edit one file offline conflict, and
  git-board's operations don't (ADR 0004).
- **Work that spans repositories.** Links between issues first. No board above
  the repositories until links are not enough.
- **Several labs.** A manager won't clone everything. A machine that keeps the
  boards up to date may be needed. It would run the same program.
  That is the hosted git-board of #1.

## What to watch

- The request limits of the forges: the list first, the details on demand.
- Private and public repositories side by side: nothing is copied from one to
  another.

## First steps

1. Full addresses for issues (GitHub #256): built.
2. `git board home ~/git`: one page over all the repositories, read-only
   (GitHub #257, steps 1 to 6): built.
3. Search and news over them, then whole organizations (#257, steps 7 to 13; 7 to 10 and 12 are built).
4. Use it for two weeks, and write down what is missing.
5. Only then, the home repository and the shared settings.

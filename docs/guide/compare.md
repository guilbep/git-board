---
type: Guide
title: git-board beside GitHub and GitLab
description: Every feature of a forge, whether git-board has it, and whether it works offline.
tags: [guide, forges, offline]
---

# git-board beside GitHub and GitLab

git-board does not replace a forge's git server, its pull requests or its CI. It
keeps the issues, the approvals, the proof of the checks and the releases in git, on
your computer, and works with the forge that you have.

**Offline** says what git-board does with no network. GitHub and GitLab need their
server for all of this. A GitLab of your own needs yours, and no internet.

- **Yes**: all of it works, and a later sync sends it.
- **Part**: the cell says what waits.
- **No**: it needs a server. **None**: git-board does not have it.

"Yes" for GitHub and GitLab says that they have it, not in which plan. Written on
2026-12-30, for the version after 0.20.0: [what 0.20.0 has](#what-0200-has).

## Issues and planning

| Feature | git-board | Offline | GitHub | GitLab |
|---|---|---|---|---|
| Issues, comments, labels, assignees | Yes, the same on both sides | Yes | Yes | Yes |
| Full history of each change, and undo | Yes | Yes | The history, no undo | The history, no undo |
| Search and filters, saved views | Yes, in all your repositories at once | Yes | Yes | Yes |
| Search in the code | None: your editor or `git grep` | None | Yes | Yes |
| Boards, tables, priorities, own fields | Yes | Yes | Projects | Yes |
| Sprints, a sprint's report | Yes | Yes | Projects | Yes |
| Sub-issues, blocks, blocked by | Yes | Yes | Yes | Yes |
| Templates for an issue | Yes, it reads both forges' files | Yes | Yes | Yes |
| Attached files | Yes, in your own storage | No | Yes | Yes |
| Notifications | On the page, on the computer, on the phone | What is known | Yes, email too | Yes, email too |
| Insights | Yes | Yes | Yes | Yes |
| Time tracking, a roadmap, a wiki, discussions | None | None | A roadmap, wiki, discussions | Time tracking, a roadmap, wiki |

## Code and review

| Feature | git-board | Offline | GitHub | GitLab |
|---|---|---|---|---|
| A git server | None. It uses your forge, or a Forgejo that its chart installs | Your clone | Yes | Yes |
| Browse files and history | None: your editor and git | None | Yes | Yes |
| Branches and worktrees for an issue | Yes | Yes | Branches | Branches |
| Pull and merge requests | Opens, edits and merges the forge's, from the issue | No | Yes | Yes |
| Read the changes of a branch | Yes | Yes | Yes | Yes |
| Comments on lines | Yes, kept with the issue | Yes | Yes | Yes |
| Approvals by role, by risk | Yes, kept in git | Yes | By person, team and file | By person, group and file |
| Rules before a merge | Yes, for a merge from git-board. It can't stop a merge made on the forge's page | The rules, not the merge | Branch protection | Protected branches |
| Criteria, a plan and its approval before the code | Yes | Yes | None | None |
| Agents that write, and rules for what they may decide | Yes, with your own agents | Your agent may need a network | Yes, their own | Yes, their own |

## Checks and CI

| Feature | git-board | Offline | GitHub | GitLab |
|---|---|---|---|---|
| Run the tests on your computer, in a clean checkout | Yes: `git board verify --run` | Yes | None of its own | None of its own |
| Signed results, that anyone can check later | Yes, in git, with an SSH key | Yes | Attestations of what CI built | Attestations of what CI built |
| A bug's test fails before the fix, passes after | Yes | Yes | None | None |
| Workflows and pipelines on a server | None. It reads the forge's results | No | Actions | CI/CD |
| Machines that run jobs | None: your computer | Yes | Theirs, or yours | Theirs, or yours |
| Jobs at fixed times, secrets for jobs | None | None | Yes | Yes |
| A store of built packages | None | None | Packages | Package registry |

## Security

| Feature | git-board | Offline | GitHub | GitLab |
|---|---|---|---|---|
| Updates of dependencies, as Dependabot | None | None | Dependabot | None of its own that is as wide. Renovate works on both |
| Alerts on dependencies with a known hole | Of an image, when a release is built. Else import a scan | With a scanner that has its data | Yes | Yes |
| Scan the code, as CodeQL | None of its own. It imports any scanner's file (SARIF), CodeQL's too | Yes, with a scanner on your computer | CodeQL | SAST |
| Look for secrets | None of its own. It imports a scanner's file | The same | Yes | Yes |
| Follow a finding to its end | Yes: open, fixed, accepted with a reason. A high one holds the merge | Yes | Yes | Yes |
| Keep findings private, and share them | In your clone, or in a private place | Yes, then sent | On the forge | On the forge |
| Signed changes to an issue | Yes, with a key or a passkey | Yes | None | None |
| A list of what is inside a build (SBOM) | None | None | Yes | Yes |

## Releases and running

| Feature | git-board | Offline | GitHub | GitLab |
|---|---|---|---|---|
| Release notes from the issues | Yes | Yes | From pull requests | From merge requests |
| Build and push images, a Helm chart, archives | Yes, from your computer | It tags, and builds when a network is back | With Actions | With CI/CD |
| Two people build the same archive, to prove it | Yes, for archives, not images | Part: a build may need a network | None of its own | None of its own |
| Deploy to an environment, roll back | Yes, through the repository that Argo CD reads | No | With Actions | With CI/CD |
| What runs where, seen on the issue | Yes | What the last fetch knew | Environments | Environments |
| An image registry, static pages | None: it pushes to yours | None | Yes | Yes |

## Around it

| Feature | git-board | Offline | GitHub | GitLab |
|---|---|---|---|---|
| Web page | Yes, on your computer or on a server | Yes | Yes | Yes |
| Command line | Yes | Yes | `gh` | `glab` |
| In the terminal, full screen | Yes | Yes | None | None |
| Phone | Pocket, a trial: issues, reviews, merges | Read and write issues. A merge needs a network | An app | The web page |
| All your repositories on one page | Yes, from several forges | Yes | Its own | Its own |
| Logins, teams and rights | The forge's, or your own login server's | Yes, on your computer | Yes | Yes |
| Leave with all your data | Yes: it is in your clone | Yes | The API | An export |
| Take in what changed on the forge, by itself | Yes, every 15 minutes while it is open. It says how old the board is | It says it. The next read brings it | Its own | Its own |
| Go on when the forge is down | Yes: issues, reviews and checks, and the team's sync goes on through a [copy](forges.md#copies-go-on-when-the-forge-is-gone). Pull requests wait | Yes | None | None |
| Move to another place with the code, the issues and their history | Yes: a copy becomes the main place | Yes, once the copy is there | An import, by part | An import, by part |

## What a forge still has to do

You need a forge, or another server, for: a place to push the code, pull requests of people outside
your team, CI for all branches, and a registry for images.

## What 0.20.0 has

Local checks and signing are in 0.20.0:

```sh
git board verify --run     # runs the checks in a clean checkout, and signs each result
git board verify           # says what is proven at this commit, and by whom
git board keys             # who can sign, and what this computer signs
```

[The development cycle](configuration.md#cycle) sets the checks. Newer than
0.20.0: copies, Pocket, a private place for security findings, what a check printed on the page, a
bug's test before the fix, and criteria and plans edited on the page.

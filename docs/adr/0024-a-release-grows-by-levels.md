# ADR 0024: A release grows by levels, and every step makes sure

- Status: proposed
- Date: 2026-12-03

## Context

v0.13.0 of git-board was made on GitHub's release page, not with
`git board release cut`. It had no archives, the release list did not
know it, and nothing said so. The next cut was going to freeze a record
of it with no files. The next sync was going to erase its text on GitHub.

The incident showed that git-board has no answer to three questions:

- What is a release that git-board did not make?
- What does a complete release contain?
- A laptop, the git-board server and CI can all react to one tag. Which
  one builds?

A survey of the 308 repositories of EPFL-ENAC on GitHub gave the facts.
102 have tags and 81 have a release page. Only 9 release pages hold
files. CI builds on a tag in 56 repositories. The newest tag is a plain
tag with no author in 84 repositories. The author of a release page is
often a person's token that a bot uses.

The vision is wider than releases. git-board keeps, in git and with no
forge, what a forge adds to git: issues, checks, releases, deployments.
Each is a fact about a commit, made by some machine, signed, and shown
everywhere. ADR 0001 does this for check results. This ADR does it for
releases.

## Decision

### 1. One tag is one release, and it has five steps

1. Tag: a person names a commit. This is the decision.
2. Build: the artifacts the project needs.
3. Deliver: each artifact goes to its places.
4. Announce: the release page says how to install it and what changed.
5. Run: an environment runs it. This step is apart, and it comes later.

A backend, a frontend and two packages built from one tag are artifacts
of one release. A push of an image and a publication of a package are
different acts, and both are step 3.

### 2. A release grows by levels

A project is at the highest level that its repository and its
configuration reach. If a release has what its project's level asks, it
is complete.

| Level | A release is | Asks for |
|---|---|---|
| 1. Named | a tag and its text | nothing more. Every repository has this level, with no `[release]` table. |
| 2. Built | level 1, and artifacts at their places | each artifact that the project declares, at each place it names |
| 3. Run | level 2, and environments | each environment says which release it runs, and the result of the deployment |

Proof is not a level. A release of any level can be recorded, signed or
rebuilt (section 6).

A release made on a forge's page is a level 1 release. In a level 1
project it is complete. In a level 2 project the list shows it with a
warning that names what is missing. git-board does not complete it in
silence.

### 3. A record is a commit and a log of what is known about it

A release record stays one for each commit. It gains two operations that
only add, at any time after `create`:

| `kind` | `data` | What it says |
|---|---|---|
| `named` | `tag`, `source`, and for a forge `forge`, `url`, `author`, `date` | how a tag on this commit came to exist |
| `published` | `type`, `name`, `version`, `digest`, `place`, `url`, `built` | that one artifact is at one place |

`source` is `cut`, `forge` or `tag`. The key is not named `origin`,
because an operation's `origin` already drives the push visibility check.
`built` is true for an artifact that git-board built from the commit.

`create` keeps `artifacts`, `chart` and `assets` for the records that
exist. The fold reads them as `published` lines.

Nothing in a record is deleted or edited after it is out. A wrong release
is yanked, and the next release fixes it.

### 4. Every step makes sure

Before a step acts, it reads the result that it must produce. If the image of
the commit is at the registry, the step records it and continues.

- A release that stopped halfway is visible: its record lacks what its
  level asks. Any machine finishes it with the same steps.
- A second run changes nothing.
- CI and git-board on the same tag do not conflict. The first builds. The
  second finds the work done and records it. If two builds give two
  digests, the record keeps both and the page says that they differ.
- `git board release cut <tag>` on a tag that exists is the same act: it
  makes sure of what is missing. It makes no tag and moves no
  environment.

git-board does not compete with CI. A laptop, the git-board server and a
CI runner are runners. git-board owns the record and the rules. Before a
local release, git-board reads the workflow files of the repository. If
one of them builds on tags, the page says so.

### 5. A forge is a place and a mirror, never the owner

- The sync adopts a release that a person made on the forge: its text,
  its author, its date and its files, each hashed once. The record says
  `source: forge`.
- The sync never erases a forge's text. If the record's notes are empty
  and the forge has text, the text comes into the record.
- A forge never edits a record after that. The record wins.
- Everything survives the forge: the list, the text, the proof and the
  files. For that reason the files of a level 2 project have at least one
  place that the forge does not own: the S3 bucket of `[uploads]`, or a
  command the team writes.

### 6. The page shows how much a release proves

| State | Meaning |
|---|---|
| Recorded | someone said so, or git-board read it from a forge |
| Signed | a known person or a known builder vouches for the digest |
| Rebuilt | a second party built the tag and got the same digest |

The tag is the decision, and a person signs it. A key that needs a touch
keeps a program from releasing alone. Each `published` line is signed by
the runner that made it, as ADR 0001 signs a check result.

### 7. The page first

"New release" in the page is one act. Each step shows its progress and
says what it does. The CLI does the same steps.

The release page is an install page. It shows:

- how to install, written by default from the artifacts. A file of the
  repository can replace that text,
- the artifacts and their places,
- what is known: the checks of the commit, the scan, the proof,
- for level 3, where it runs,
- what changed.

If the repository shows what it is, git-board knows the common types of
artifact with no configuration. A command covers every other type and
place.

## Order

Each milestone ships alone and leaves every project working.

1. Level 1 for every repository. The two operations, the source in the
   list, adoption, the sync that never erases, and the release page with
   its text. Until this lands, a cut on a board that has a foreign tag
   freezes a record without its files.
2. Level 2. What a project declares, what is missing, `cut <tag>`, the
   places for archives, and "New release" with its steps.
3. Proof. The signed tag, the signed lines, the checks and the scan on
   the page.
4. Level 3. The real state of each deployment, and the notice about a
   workflow that builds on tags.

git-board itself is the first project. It is at level 2 with archives.

## Consequences

- A git-board older than this ADR fails on an operation that it does not
  know, and then reads no release. Every clone of a board is upgraded
  before the first new operation is written there.
- A repository with no `[release]` table gains a release list.
- `docs/spec/data-model.md`, `docs/spec/sync.md`, `docs/spec/forges.md`,
  `docs/spec/flows.json` and `docs/guide/configuration.md` change with
  the code.
- The first sync of a board that has foreign releases downloads each of
  their files once.
- A record can hold text that came from a forge, and the push of release
  records is not checked for visibility.

## Not decided here

- Reading the real state of a deployment from Argo CD.
- A runner that builds what another machine cannot, such as a macOS app.
- git-board publishing npm or Python packages itself. Recording what CI
  published needs only a `published` line.
- A tag that names one component of a repository, such as
  `ccore-v0.1.0`.
- The key that signs for a CI run.

## Approaches considered

1. Levels, a log of facts, and steps that make sure (chosen).
2. Everything in `create`. `Reconcile` then reads the forge, a missing
   token blocks a deployment, and a tag with text and no files has no
   honest record. A first draft took this path, and a review against the
   code refused it.
3. One builder for each project, chosen in the configuration. It removes
   the double run, and it makes git-board and CI rivals. A release that
   CI built is then foreign.
4. A two-way sync of releases. A forge's release proves nothing about its
   files, and a continuous sync lets a forge edit a record.
5. Release files in git. A release of git-board adds about 55 MB to every
   clone, forever.

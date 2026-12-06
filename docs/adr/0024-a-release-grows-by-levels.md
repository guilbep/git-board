# ADR 0024: A release grows by levels, and every step makes sure

- Status: accepted
- Date: 2026-12-03, answers folded in 2026-12-04, proof and level 3 built 2026-12-04, accepted 2026-12-04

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
| 2. Built | level 1, and artifacts at their places | each image at each deploy registry, the chart, and archives when `[release]` lists binaries |
| 3. Run | level 2, and environments | each environment says which release it runs, and the result of the deployment |

Proof is not a level. A release of any level can be recorded, signed or
rebuilt (section 7).

Every repository shows its release list, with or without a `[release]`
table. Cutting and deploying still need the table.

A release made on a forge's page is a level 1 release. In a level 1
project it is complete. In a level 2 project the list shows it with a
warning that names what is missing, and the command that finishes it.
git-board does not complete it in silence.

### 3. A record is a commit and a log of what is known about it

A release record stays one for each commit. It gains two operations that
only add, at any time after `create`:

| `kind` | `data` | What it says |
|---|---|---|
| `named` | `tag`, `source`, and for a forge `forge`, `url`, `author`, `date` | how a tag on this commit came to exist |
| `published` | `type`, `name`, `version`, `digest`, `place`, `url`, `built` | that one artifact is at one place |

`source` is `cut`, `forge` or `tag`. The key is not named `origin`,
because an operation's `origin` already drives the push visibility check.
`author` is the forge account's login, and `date` is the forge's time in
unix seconds. `built` is true for an artifact that git-board built from
the commit.

A second `named` with the same tag and source adds nothing. A second
`published` with the same type, name, version, digest and place adds
nothing. Two digests of one artifact are two lines, and both stay.

`create` keeps `artifacts`, `chart` and `assets` for the records that
exist. The fold reads them as `published` lines, first: an image at its
registry, the chart at `chart`, an archive at `forge`, built.

A record's names still come from git, as the data model says. A `named`
line is history. If a tag is gone from git, its line stays.

Nothing in a record is deleted or edited after it is out. A wrong release
is yanked, and the next release fixes it.

### 4. An older git-board reads a newer board

A git-board skips a release operation it does not know, and never writes
one. This changes the rule "never written, never folded" for the release
kind only. It ships in its own release, before any release that writes
`named` or `published`. Every clone of a board runs that release before
the first new operation reaches the board.

### 5. Every step makes sure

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
  environment. An archive the forge's release holds already is kept
  there. The cut reads it once and records its sha256. If the cut built
  the same bytes, the line says that the cut built it.
- An archive that git-board builds holds nothing of the machine or the
  hour that built it. Two builds of one commit with one Go version are
  the same bytes. A `[release] build` command makes its own archives. It
  gets `SOURCE_DATE_EPOCH`, and the rest is the command's work.
- A whole sync never downloads a file to hash it. Only `cut <tag>` does.
- A cut records what it made sure of as `published` lines, and names its
  tag `cut`.

git-board does not compete with CI. A laptop, the git-board server and a
CI runner are runners. git-board owns the record and the rules. The
Releases page reads the CI files of the trunk. If one of them builds on
a tag, the page says so.

Packages, decided on 2026-12-06: git-board records a package on npm,
PyPI or crates.io, and does not publish one. The design is that
`cut <tag>` and the Finish button read the registry and write the
`published` line. It is not built yet. The first project that needs it
opens an issue. See
[What still ties a project to GitHub](../spec/places.md#what-still-ties-a-project-to-github).

### 6. A forge is a place and a mirror, never the owner

The sync takes in a release that a person made on a forge. The word is
"take in", because "adopt" already means marking an overlay as running a
commit.

- A pull takes in. Each release tag gets a `named` line on its commit's
  record, and the record is made when missing. The source is `cut` when
  the tag has git-board's mark, `forge` when a forge holds a release of
  it, and `tag` otherwise. A release made later on a forge adds a `forge`
  line to a plain tag's line.
- A forge's release brings its link, its account, its date, and its text
  when the record has no notes. A draft is not taken in.
- Only a whole sync takes in, after its pull, or on a board with no
  remote. The forge step alone takes nothing in. Two clones then never
  make two records of one commit before they meet.
- A clone with no `board.me` takes nothing in.
- The sync never erases a forge's text. A record with no notes leaves the
  forge's text as it is. A yank goes above that text, once.
- After a release is taken in, the record wins. A push writes the
  record's notes over an edit made on the forge. The release page says
  so where the notes are edited.
- An operation that brings a forge's text carries that forge as its
  `origin`. The push guard reads release records too, so a private
  project's text never reaches a public remote.
- The page shows both people: "made on github.com by X", and who took it
  in. The forge account is not proof. release-please often runs with a
  person's token.
- Everything survives the forge: the list, the text, the proof and the
  files. For that reason the files of a level 2 project need at least one
  place that the forge does not own: the S3 bucket of `[uploads]`, or a
  command the team writes.

### 7. The page shows how much a release proves

| State | Meaning |
|---|---|
| Recorded | someone said so, or git-board read it from a forge |
| Signed | a known person or a known builder vouches for the digest |
| Rebuilt | a second party built the tag and got the same digest |

The tag is the decision, and a person signs it. A key that needs a touch
keeps a program from releasing alone. A cut signs its tag when the clone
signs with an SSH key. A key that does not answer in 30 seconds makes no
tag.

Each `published` line is signed by the runner that made it, as ADR 0001
signs a check result:

- The key is git's `user.signingkey`. The namespace is
  `git-board-release`, not `git-board-ci`. A key signs releases only
  when its line of the signers file names that namespace. The tag's
  signer needs the namespace `git`.
- The signature covers the commit, the line's type, name, version,
  digest and place, and whether the signer built the artifact.
- A line keeps one signature for each writer. A line with no digest is
  never signed.
- A release never waits for a signature of a line. With no key, or a key
  that fails, the cut writes the line unsigned and says why. The next
  `cut <tag>` signs it.
- The page verifies against the signers file on the base branch. Two
  signers who read the same file from a forge are two signatures, and no
  rebuild. Rebuilt needs two signers who each built the artifact.
- An image line never says "built" today. An image shows Recorded or
  Signed, never Rebuilt.

### 8. The page first

"New release" in the page is one act. Each step shows its progress and
says what it does. The CLI does the same steps.

The release page is an install page. It shows:

- how to install, written by default from the artifacts. A file of the
  repository can replace that text,
- the artifacts and their places,
- what is known: the checks of the commit, the scan, the proof,
- for level 3, where it runs,
- what changed.

The checks are those of the base branch at the release's commit, read as
ADR 0001 reads them. The scan is trivy's count of findings that have a
fix, by severity. A build refuses an image with a high or critical
finding. A cut scans each image again by digest, built or reused, and
records the counts with a `scanned` operation. That second scan stops
nothing. The page shows a finding known since as a warning.

A release that lacks something has a "Finish" button. It starts the job
of `cut <tag>`.

For level 3, the overlays say what must run. With `[release] argocd`
set, git-board also reads what Argo CD says really runs. It finds the
application by its config repository and overlay path. It sends one GET
with the token of `ARGOCD_AUTH_TOKEN`, over https, and writes nothing.
It sends the token only when `ARGOCD_SERVER` names the same server,
because a branch can change the address in the file.
If the server does not answer, the page says so.

If the repository shows what it is, git-board knows the common types of
artifact with no configuration. A command covers every other type and
place.

## Order

Each milestone ships alone and leaves every project working.

0. The reader that skips an unknown release operation, alone.
1. Level 1 for every repository. The two operations, the source in the
   list, taking in, the sync that never erases, and the release page with
   its text. Until this lands, a cut on a board that has a foreign tag
   freezes a record without its files.
2. Level 2. What is missing, `cut <tag>`, the places for archives, and
   "New release" with its steps.
3. Proof. The signed tag, the signed lines, the checks and the scan on
   the page.
4. Level 3. The real state of each deployment, and the notice about a
   workflow that builds on tags.

git-board itself is the first project. It is at level 2 with archives.

Built on `feat/release-origins` by 4 Dec 2026: milestones 0, 1, 3 and
4, and all of milestone 2 but "New release" in the page as one act. The
Argo CD reader is tested against a fake server only. No real server
answered it yet.

## Consequences

- A git-board older than milestone 0 fails on an operation that it does
  not know, and then reads no release. Milestone 0 ships first for that
  reason.
- A repository with no `[release]` table gains a release list.
- The first whole sync of a board writes a `named` line for every release
  tag it has. For the EPFL-ENAC repositories, that is up to 102 boards.
- A sync lists each forge's releases once a run, on a pull and on a push.
- A team that signs releases adds `git-board-release`, and `git` for the
  tags, to the lines of its signers file. Until then every line shows
  Recorded.
- A cut runs trivy once more for each image.
- `docs/spec/data-model.md`, `docs/spec/sync.md`, `docs/prd/release.md`,
  `docs/rewrite/api.md` and `docs/spec/flows.json` change with the code.
- A record can hold text that came from a forge. Its operation carries
  that forge as its `origin`, and the push guard checks it.

## Not decided here

- More than one Argo CD server for one project.
- Whether an image line says that a cut built it, so that an image can
  show Rebuilt.
- A `make dist` of git-board that gives the same bytes twice. Its tar
  and zip keep the times and the owners of the files today.
- A runner that builds what another machine cannot, such as a macOS app.
- A tag that names one component of a repository, such as
  `ccore-v0.1.0`.
- The key that signs for a CI run.
- Whether CI runs git-board to write the record, or git-board reads what
  CI did.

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
6. No record for a plain tag. It writes less, but the list then mixes rows
   with and without a record, and a release made later on the forge has
   no line to add to. Not chosen.

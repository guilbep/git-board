---
type: Architecture Decision Record
title: "ADR 0024: Releases"
description: One tag is one release. A release is complete when it has what its project's level asks. Its record only grows, every step checks first, and the page says how much is proven.
tags: [decision, releases, deployment, signing]
---

# ADR 0024: Releases

Formats: [Data model › Releases](../spec/data-model.md#releases). Use:
[Configuration › Release](../guide/configuration.md#release).

## Why

A release made on a forge's page had no files, git-board did not know it, and
the next sync would have erased its text. A laptop, the git-board server and
CI can all react to one tag. git-board keeps in git what a forge adds to git,
and a release is a part of that.

## Decision

### 1. One tag is one release

Its steps: tag (a person's decision), build, deliver, announce, run. One
commit and one set of artifacts go through the environments. Nobody merges or
builds again for the next environment.

- The whole pipeline runs on a developer's machine. No forge CI is needed.
- `origin` is the authority: it refuses the second push of a tag. The
  authority never moves by itself.
- A deployment is a commit to an application's config repository. That
  repository is the log, and the board stores no deployment. An issue shows
  where it runs by ancestry.
- Anyone who can push may promote. The record says who did.

### 2. A release grows by levels

| Level | A release is | Asks for |
|---|---|---|
| 1. Named | a tag and its text | nothing more. Every repository has this level, without a `[release]` table |
| 2. Built | level 1, and artifacts at their places | each image at each registry, the chart, and archives when `[release]` lists binaries |
| 3. Run | level 2, and environments | each environment says which release it runs |

A release with less than its project's level asks is listed with a warning,
what is missing, and the command that finishes it. git-board does not finish
it in silence. To cut and to deploy needs the table.

### 3. A record is a commit and a log of what is known about it

- `named` says how a tag came to exist: `cut`, `forge` or `tag`. `published`
  says that one artifact is at one place. `scanned` has the counts of a scan.
  The same fact twice adds nothing. Two digests of one artifact both stay.
- A record's names come from git. A `named` line of a tag that is gone is
  history.
- Nothing in a record is edited or deleted. A wrong release is yanked, and the
  next one fixes it.

### 4. An older git-board reads a newer board

It skips a release operation that it does not know, and never writes one. This
holds for the release kind only. A git-board from before this rule fails on
such a record.

### 5. Every step makes sure

A step first reads the result that it must produce, and records it when it is
there.

- Any machine finishes a release that stopped halfway, with the same steps. A
  second run changes nothing.
- git-board and CI on one tag do not conflict: the second finds the work done.
- `git board release cut <tag>` on a tag that exists finishes what is missing.
  It makes no tag and moves no environment.
- An archive that git-board builds holds nothing of the machine or the hour. A
  `[release] build` command gets `SOURCE_DATE_EPOCH`, and the rest is its own
  work.
- A whole sync never downloads a file to hash it. Only `cut <tag>` does.
- An offline cut keeps its tag, and the next online command goes on.

git-board records a package on npm, PyPI or crates.io, and does not publish
one. That record is not built yet.

### 6. A forge is a place and a mirror, never the owner

- A whole sync takes in a release that a person made on a forge, with its
  link, account, date and text. It leaves drafts out. A clone with no
  `board.me` takes nothing in.
- The sync never erases a forge's text. After a release is taken in, the
  record wins.
- An operation with a forge's text has that forge as its origin, so a private
  project's text reaches no public remote.
- A forge's account is no proof: a bot often uses a person's token.
- The files of a level 2 project need one place that the forge does not own:
  `[uploads]`' bucket, or a command (`[release] deliver`).

### 7. The page shows how much a release proves

| State | Meaning |
|---|---|
| Recorded | someone said so, or git-board read it from a forge |
| Signed | a known person or builder vouches for the digest |
| Rebuilt | a second party built the tag and got the same digest |

- A person signs the tag. A key that does not answer in 30 seconds makes no
  tag.
- The runner signs each `published` line with git's `user.signingkey`, in the
  namespace `git-board-release`. The tag's signer needs the namespace `git`.
  The signature covers the commit, the artifact, its place, and whether the
  signer built it.
- A release never waits for a line's signature. Without a key the line is
  unsigned, and the next `cut <tag>` signs it.
- The signers file is the base branch's. Rebuilt needs two signers who each
  built the artifact. An image shows Recorded or Signed, never Rebuilt.

### 8. The release page is an install page

It says how to install, the artifacts and places, the checks of the commit,
the scan, the proof, where it runs and what changed. A build refuses an image
with a high or critical finding that has a fix. A cut scans again and records
the counts, and that scan stops nothing. **Finish** runs `cut <tag>`.

With `[release] argocd`, git-board asks Argo CD what really runs. It sends one
`GET` over https and writes nothing. It sends `ARGOCD_AUTH_TOKEN` only when
`ARGOCD_SERVER` names the same server, as a branch can change the address in
the file.

## What it costs

- The first whole sync of a board writes a `named` line for each release tag.
- A team that signs adds the two namespaces to its signers file. Until then
  each line shows Recorded.
- The checks run on the developer's machine, and a laptop can close halfway:
  the steps are made for that.

Not tested: the Argo CD reader ran against a fake server only.

## Rejected

- **Everything in the first operation of a record:** a missing token then
  blocks a deployment, and a tag without files has no honest record.
- **One builder for each project:** it makes git-board and CI rivals.
- **A two-way sync of releases:** a forge could then edit a record.
- **Release files in git:** each release adds about 55 MB to every clone, for
  ever.
- **An environment as a branch:** each promotion is then a merge, and another
  build.

## Still open

- "New release" on the page as one act, with its steps.
- More than one Argo CD server. An image that shows Rebuilt. A tag that names
  one component of a repository.
- A `make dist` that gives the same bytes twice.
- The key that signs for a CI run, and who writes the record there.

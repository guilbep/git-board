# ADR 0024: A release says where it came from, and its files live where the team says

- Status: proposed
- Date: 2026-12-03

## Context

v0.13.0 was made on GitHub's release page, not with `git board release cut`.
Four things went wrong, and none of them was said:

- The release had no archives. Only a cut runs the `[release]` build.
- The release list did not know the release. A tag without a record shows
  no author, no notes and no files, and `release notes` leaves it out.
- The next cut, promote, deploy or rollback makes its record blind.
  `Reconcile` (`tools/ship/runner.go`) records a release tag that has no
  record with its commit and its images only. A record is frozen at
  creation but for its notes, comments and yank, so nothing can add the
  archives later.
- The next pushing sync erases the text written on GitHub. The release
  mapper makes the forge's body equal to the record's notes, and the
  blind record's notes are empty.

A cut also depends on a forge more than it says. The archives of a release
are stored on the forge's release only. The record keeps each archive's
name and sha256. A board whose remote is not on GitHub or GitLab cannot
cut a release that has binaries (`tools/ship/binaries.go`).

The goals:

1. The release list shows every release and says where it came from.
2. Nothing written on a forge is lost.
3. A team can cut a release with no forge.

## Decision

### 1. A record says its origin

The `create` operation of a release gains `origin`:

| `how` | Meaning | Other keys |
|---|---|---|
| `cut` | `git board release cut` made the tag and the files | none |
| `forge` | a person made the release on a forge, and git-board adopted it | `forge` (its key), `url`, `author`, `date` |
| `tag` | a person pushed the tag, and no forge has a release of it | none |

A record made before this ADR has no `origin`. The list reads it as
today. If its tag's subject ends with ` (git-board)`, it is a `cut`. If
not, it is "before git-board". `ReleaseRow.BeforeGitBoard` stays for
those records only.

The Releases page and `git board release status` show the origin of each
release: "cut by Ada", "made on GitHub by ada, adopted", "tag pushed by
hand". A release tag that has no record yet shows as "not adopted yet",
with the reason.

### 2. Reconcile adopts a foreign release, it does not record it blind

For a release tag that has no record and is older than the grace hour,
`Reconcile` reads the forge's release of that tag first:

- The forge has a release: the record's notes are the release's body. Its
  assets are the release's files, each downloaded once and hashed. Its
  origin is `forge`.
- The forge has no release of the tag, or the board has no forge: the
  origin is `tag`.
- The forge cannot be read (no network, no token, a rate limit): no
  record is made. The tag stays "not adopted yet", the step says why, and
  the command that called `Reconcile` continues. A blind record cannot be
  repaired, so a late record is the better failure.

`forge.Release` gains `Author`, `Date`, and for each asset its address.
GitHub, GitLab, the fake and the conformance suite change with it.

Files that git-board did not build are recorded as found. The origin
`forge` is what tells a reader that git-board did not build them.

### 3. A foreign tag without files is finished by one command

`git board release cut <tag>` on a release tag that exists and has no
record finishes it: it runs the `[release]` build in a clean checkout of
the tag, publishes the files, and creates the record with them. Today
that call is refused as "tag taken".

`Reconcile` does not build. It runs inside deploy and rollback, where a
build of several minutes is a surprise. When `[release]` lists binaries
and no store has files for the tag, `Reconcile` makes no record, and the
list says that v0.13.0 is a tag pushed by hand with no files, and gives
the command to run.

### 4. The sync never erases a forge's text

When a record's notes are empty and the forge's release body is not, the
release mapper takes the body into the record (`set-notes`). It does not
edit the forge. This also repairs the records that an older `Reconcile`
made blind.

In every other case the record wins, as today. `docs/spec/sync.md` and
`releasesync.go` say "ours to the forge, never back". The new rule is
ours to the forge, with one exception: a forge's text comes back once,
into a record that has none.

### 5. The files of a release go to the stores the team names

`[release]` gains `publish`, the list of stores that receive the archives
and `checksums.txt`:

```toml
[release]
binaries = ["./cmd/git-board"]
publish = ["forge", "uploads"]
```

- `forge` is the forge's release, as today.
- `uploads` is the S3 bucket of `[uploads]`, with the same keys in the
  environment and the same endpoint rule (ADR 0002, section 7).

If the remote is on a forge, the default is `["forge"]`. If not, it is
`["uploads"]`. If no store can take the files, a cut refuses, and the
message names both stores.

A file's key in the bucket is `<prefix>/releases/<tag>/<name>`. It has no
random part: a release's files are meant to be found, and the address
must be the same on every machine. The attachment rules of `Check` (file
types, 25 MB) do not apply. `Store.Put` holds a file in memory, which is
enough for archives of tens of megabytes.

The record's `create` gains `places`: the stores that had the files at
the record's creation. The page builds the download links from them. The
sha256 in the record stays the truth: a copy from any store, or a rebuild
from the tag, is checked against it.

The files on the bucket are public to anyone who has the address, also
for a private repository. For that reason, if the remote is on a forge,
git-board never adds `uploads` silently.

## Order

1. Origin, adoption, finishing a tag and the sync guard (sections 1 to
   4). Until this lands, a cut, promote, deploy or rollback on a board
   that has a foreign tag makes a blind record.
2. The stores (section 5).

Each part is one pull request.

## Consequences

- `docs/spec/data-model.md` (Releases), `docs/spec/sync.md`,
  `docs/spec/forges.md`, `docs/spec/flows.json` and
  `docs/guide/configuration.md` change with the code.
- An older git-board reads a record with `origin` and `places` and
  ignores both keys.
- `Reconcile` now reads a forge. A board with many foreign tags downloads
  every file of each one once, to hash it.
- `make install-latest` still downloads from GitHub. It can read the
  bucket later.

## Not decided here

- Copying the files of an existing release to a new store.
- A store other than a forge and S3, such as a directory.
- Signing the archives.

## Approaches considered

1. Checksums in git, files in named stores (chosen). The record is the
   truth, and every copy can be checked against it.
2. Files in git under `refs/board`. A release of git-board adds about
   55 MB to every clone, forever.
3. Files on the forge only, plus adoption. It is the smallest change, and
   the third goal stays unmet.
4. A two-way sync of releases. A forge's release proves nothing about its
   files, so a record made from one must say so. Adoption says it once,
   at creation. A continuous sync lets a forge edit a record.

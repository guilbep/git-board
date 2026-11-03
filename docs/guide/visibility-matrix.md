# The visibility matrix

The visibility matrix ([PRD](../prd/visibility-matrix.md), issue #77) checks git-board's
privacy rules ([sync.md, "Nothing private published"](../spec/sync.md#nothing-private-published))
on every kind of project:
- GitHub private and public;
- GitLab private, internal and public.

It has 30 cells:
- each source → destination pair (25 of them, a kind with itself included, on two projects);
- each kind alone, with a git remote (5).

Each cell runs the same scenario:

1. On the source, as its users would: an issue opened, its title edited, a
   comment, closed.
2. In git-board: the same.
3. A sync with the cell's projects, then a push to a git remote.
4. Then the run checks what arrived:
   - the source's issue on the destination;
   - git-board's issue on both projects;
   - both issues in a fresh clone of the git remote, after its pull.

   It also counts what a fresh clone shows before any pull (#74).
5. When the rule keeps the source's issue from the destination, a second
   sync with `publish-private` must send it.

The expected outcomes are `Crosses` in `internal/matrix/table.go`. It is written
by hand from the spec, never computed from sync's code. Any difference is a
failure. A failing cell is an issue to open against sync, not a change to
the table.

## Running it

| What | Command |
|---|---|
| Every cell, fake forge | `scripts/visibility-matrix` (or `--fake`) |
| One cell | `scripts/visibility-matrix gh-private-to-gl-public` (or `gl-internal-alone`) |
| Every cell, real forges | `scripts/visibility-matrix --real` |
| Keep the projects and local repositories | `scripts/visibility-matrix --real --keep` |

- **The report** goes to `visibility-matrix.md`, which is ignored by git
  (`--report FILE` to change it). It has:
  - a row per cell: what arrived (all, none, or the parts that did), what
    the run said, and pass or fail;
  - the failures;
  - a checklist per cell, of what a human looks at in the page.
- **The fake mode** runs in `make ci`, as `go test ./internal/matrix/`. It
  takes about 30 seconds.
- **The real mode** creates each cell's projects, runs the scenario, and
  deletes them.
  - Its projects are named `gb-matrix-<cell>-<src|dst>-<run>`. `<run>` is
    the run's suffix, because GitLab keeps a deleted project's path for
    days.
  - It runs one cell at a time, and creates 55 projects.
  - A project it couldn't delete fails the run and is named in the log.
  - A visibility the forge refuses (an instance that forbids public
    projects) makes the cell *unavailable*, not failed.

For the first real run, use `--keep`. The log names each cell's projects
and local repositories: the board, the git remote, and the fresh clone.
Open the projects in the browser and the repositories with `git board`,
then walk through the report's checklist. The run gave the projects to
sync itself, so the board has no forge settings: what the run said is in
the report's "The run said" column. Then delete the projects:
`gh repo delete`, and GitLab's project settings.

## Accounts and tokens

The real mode runs as a dedicated bot account on each forge, never as a
person's account or on an EPFL-ENAC repository.

- **Tokens come from the environment only.** Never put them in a file in a
  repository, or in a command line.
- **Without both tokens, the run stops before it creates anything.** It
  never falls back to git's credential helper. Each project's adapter must
  post as the token's owner, or the cell stops before its first write.
- **No token is ever written** to the report or the log: any value of the
  two variables is replaced by its name.

| Variable | What |
|---|---|
| `GB_MATRIX_GITHUB_TOKEN` | required: the GitHub bot's token |
| `GB_MATRIX_GITLAB_TOKEN` | required: the GitLab token |
| `GB_MATRIX_GITHUB_OWNER` | optional: an organization to create the repositories in, instead of the bot's account |
| `GB_MATRIX_GITLAB_NAMESPACE` | optional: a group path, like `gb-matrix`, instead of the token's account |
| `GB_MATRIX_GITLAB_URL` | optional: `https://gitlab.epfl.ch` by default |

**GitHub.**
- **The account:** a machine user, like `gb-matrix-bot`, with 2FA on.
- **A classic token** (*Settings → Developer settings → Personal access
  tokens → Tokens (classic)*), scopes **`repo`** and **`delete_repo`**.
- **Or a fine-grained token**, resource owner the bot, *All repositories*,
  with:
  - *Administration: read and write* (to create and delete repositories);
  - *Issues: read and write*;
  - *Metadata: read*.

  *Only select repositories* doesn't work, because the run creates new
  ones.

**GitLab (gitlab.epfl.ch).** Either of:
- **A service account's personal access token**, scope **`api`**. The projects
  go in its namespace.
- **A group access token** on a group kept for the matrix (say `gb-matrix`):
  - role **Owner**, scope **`api`**;
  - with `GB_MATRIX_GITLAB_NAMESPACE=gb-matrix`;
  - the group itself must be **public**, since a project can't be more
    visible than its group.

  The token reaches nothing outside that group.

On GitLab, a deleted project may stay *pending deletion* for some days,
under its path; the run's suffix keeps the next run's names apart.

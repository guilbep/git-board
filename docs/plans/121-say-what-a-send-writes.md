---
issue: GB-121
status: draft
summary: Before a run writes to a forge, git-board says what it will send and asks. It then sends only what it showed.
---

# Say what a send writes, and ask

GB-121 is GitHub #222. This plan covers its first criterion only.

## The problem

- **Send now** and **Put it on the forges** write at once (`web/src/components/ForgeIcons.vue:92-98`).
- **Run it** on the start page writes at once (`web/src/pages/StartPage.vue:207-210`).
- **Sync** in Settings asks, but lists only the forges and their way. It does not say what goes out (`web/src/components/SyncSettings.vue:213-233`).
- `git board sync`, `forge push`, `forge sync`, `project push` and `project sync` write at once.
- A script that calls `POST /api/sync` writes at once (`surface/http/sync.go:263`).

## The rules

1. A run that would write first shows a summary and asks. A run with nothing to send asks nothing.
2. **A run sends only what the summary showed.** Anything newer waits, and the run says so.
3. A security finding goes to a forge that is not private only after a person says yes to it. `--yes` never covers it.
4. The rules live in `app` and the sync engine. The page, the command and the terminal UI only ask the question.

## Decisions

### 1. The summary is the dry run, with more detail

The dry run already runs the real sync on a copy of the board and answers each write without making it (`app/dry.go`, `app/forges.go:560`). We reuse it. Today it counts writes, but it does not keep the text, the old value or the comment's metadata. The engine knows all of these when it plans a write, so it gets two new hooks in `issuesync.Options`:

- `May(Write) bool`, asked in the same places as `blocked` (`plan.go:192, 339, 545, 688`, `sync.go:1207`), and in `closeDeleted`, which has no such check today. False means: not sent, not recorded as refused, still waiting.
- `Wrote(Write)`, told after each write, real or dry. The summary is built from it.

One shape for the page, the command and the terminal UI:

```
Sending { id, unknown, forges[], project, git, findings }
  forge   { name, kind, project, visibility, counts, writes[], held }
  counts  { issues_created, issues_changed, comments_posted, comments_edited,
            releases_created, releases_edited }
  write   { issue, title, what, field, old, new, comment, severity }
  project { name, edits }     git { remote, visibility, issues }
```

`writes` holds at most 200 per forge, each text cut at 240 characters. Counts are always complete. `held` is the creations that wait for `--allow-create`, as today.

**Cost.** The local part is small: on a generated board of 5,000 issues (4 cores), the copy took 0.04 s and its index about 0.4 s. The network part is the same reads as a sync: visibility, account, changed issues and releases for each forge, one read for each issue to change, and the Project. A sync after the check skips what the check found unchanged (`sync/journal.go:314`). The **first** sync with a big forge is the bad case: it reads everything twice, several minutes each time. The question then offers **Only receive** first.

**What it cannot know:**

- What the git pull is about to bring. The check fetches and compares, but does not merge (`app/origin.go:112`). Rule 2 covers this: a teammate's change that arrives with the pull waits for the next question.
- What the forge will refuse, and whether its rights have changed.
- The exact Project edits, as they depend on what the forges bring in. Rule 2 covers this too.
- Anything, on a board not kept in plain git. The dry run refuses PostgreSQL, Markdown and forge-only boards (`app/forges.go:568`). There, `unknown` says why, and the question is "git-board can't list what this sends. Send anyway?" Findings still wait, because rule 3 is in the engine. See question 4.

**Comments deleted** are not in the counts, because it never happens: a comment deleted here stays on the forge (ADR 0019, `plan.go:251`). A deleted issue is shown as "closed, with a note".

### 2. The race: send only what was shown

The server (or the command) keeps the set of writes shown. Each has a key: forge, issue, field, comment, and a hash of the board's own text. The real run passes that set as `May`. A write with another key is not sent, and the run ends with "Sent. 2 newer changes wait." The next send asks about them.

- An item pulled during the check gets a new id in the real run. Its key uses its place on the forge it came from instead.
- Releases and Project edits get the same filter (`releasesync.go:187`, `tools/ghproject/session.go:202`).
- One exception needs care. A value put back on a backup forge is only seen in the listing since the last run. If such a write waits, the run does not record itself as complete, so the next one lists it again.

Why not a fingerprint that must match, or a second dry run? Both leave a gap between the check and the write, and both ask again each time a busy team changes anything. This way has no gap, reads nothing more, and needs no expiry.

### 3. The server decides

`POST /api/sync` gets three fields: `confirm` (the id of a summary), `yes`, and `findings`.

| Request | What happens |
|---|---|
| `way: pull`, or `dry_run` | as today, no question |
| none of the new fields | the server checks. Nothing to send: it goes on at once. Something to send: the run ends in the new state `asks`, with `sending`. **Nothing is written, here or there.** |
| `confirm: <id>` | sends what that summary showed. An id the server no longer has answers 409, code `ask`: the page asks again |
| `yes: true` | sends all without a summary, as today, except findings |

So an old page or an old script that never asks sends nothing, and gets the summary. Ids are random: run ids are a counter (`sync.go:313`) that starts again with the server.

**Only receive** on a whole sync is `scope: all, way: pull`, which answers 400 today (`sync.go:275`). It takes the git pull, the forges' changes and the Project's changes, and pushes nothing. `git board sync --receive` is the same. (`--only pull-changes,pull-new` still does the git push: `app/whole.go:106`.)

### 4. The terminal

`sync`, `forge push`, `forge sync`, `project push` and `project sync` print the summary, then ask `Send? [y]es, [d]etails, [r]eceive only, [N]o`. `project push` and one-way sends have no `r`. With several paths, `sync` asks for each. `sync --git` does not ask: it writes to no forge.

`--yes` skips the check and the question, so a script runs as fast as today.

**With no terminal and no `--yes`** (cron, CI, an agent): nothing to send, it runs as today. Something to send, it prints the summary, writes nothing, and exits 2 with "`--yes` sends it", like `confirm` does today (`surface/cli/prompt.go:31`). **This is a breaking change** for a script that runs `git board sync`. The fix is one flag. In this repository nothing breaks: no workflow runs a sync, and `dogfood` only reads.

### 5. Security findings

**What counts.** A comment to post or edit whose metadata has `security:severity`, `security:of` or `security:look` (`app/cyclesecurity.go:49, 85, 102`). We read the metadata, not the text. A finding pasted into a normal comment or a description is not detected.

**Where.** Any forge that is not private: public, and also "internal", which every signed-in user can read. This is the line `Blocked` already draws (`issuesync/sync.go:466`). An unknown visibility counts as public. For a forge this hardly happens: a run already leaves out a forge whose visibility it cannot read (`sync.go:270`).

**Who is a person.**

- Terminal: stdin is a terminal, `GIT_BOARD_AGENT` is empty and `--agent` is not given (a new flag on these commands). After the normal question, a second one shows each finding and asks to type `publish`.
- Page: the dialog has its own unticked box, "Publish 2 security findings. Everyone can read them." The page then sends `findings: true` with `confirm`. The server ignores `findings` without a `confirm`, and without the page's header `X-Git-Board-Client`.

**Otherwise** all the rest is sent, the findings wait, and the run says "2 security findings wait: a person sends them with `git board sync`, or from the page." The exit code is 0, as for creations held today.

**This is a guard against accidents, not a proof.** An agent that does not name itself and has a terminal can type `publish`. One that drives a browser can tick the box. One that has the token can call GitHub itself.

### 6. The page

One dialog, `SendDialog.vue`, for the forge popover, Settings › Sync and the start page. It says where ("GitHub · guilbep/git-board · **public, everyone can read it**"), then the counts, then the findings warning. **See the details** opens the writes, old → new. Buttons: **Send**, **See the details**, **Only receive**, **Cancel**. While the server checks, the button says "Looking at what this sends…" and Stop works. In Settings it replaces "Sync now?".

### 7. The terminal UI

It has no sync key. `: sync` runs the command in the real terminal (`surface/tui/command.go:43`), so the same question appears there. `i` and `o` take the Project's changes into labels and write to no forge (`surface/cli/project.go:263, 272`). No code changes, one test.

### 8. Other paths that write to a forge

| Path | In this plan? |
|---|---|
| Project step of a sync, `project push`, `project sync` | Yes |
| Releases published by a sync | Yes |
| `git push` of the board, alone or in a sync | Findings only: see question 1 |
| Cycle: open, edit or merge a pull request, rerun a check | No: one named act that a person pressed. The text is the issue's number and title, or what they typed |
| `release cut`, promote, yank, deploy | No: each names what it does. No issue text goes out |
| `project resolve --ours` | No: one value, named by the person |
| `sync --migrate`, `POST /api/fields/{name}/migrate` | No: it has its own preview. It changes labels and assignees, not text |
| Numbers | No: they go to the git remote only |

## Steps

Each step is one commit with its tests. A Go test over half a second gets the `testing.Short()` skip.

1. **The engine can hold a write and describe it.** `domain/issues/issuesync/{sync,plan}.go`: `Write`, `May`, `Wrote`. Tests, one case for each kind of write: a held write is not sent, not refused, and goes out next time; a held put-back is listed again.
2. **The summary in `app`.** New `app/sending.go`; `app/forges.go`, `releasesync.go`, `tools/ghproject/session.go`. Tests on the fake forge: counts, old → new, visibility, releases, Project edits; the board changed after the summary sends only what was shown; an item pulled from forge A and sent to forge B keeps its key; a board outside git gives `unknown`.
3. **Findings wait in the engine.** `app/sending.go`, `app/forges.go`. From this commit no surface can send one to a forge that is not private. Tests: public, internal, private, unknown; each of the three metadata keys; an edit of a posted finding; the rest of the run still goes out.
4. **Receive only.** `app/whole.go`, `surface/http/sync.go`, `surface/cli/sync.go`. Test: no write on the fake forge, no push to origin.
5. **The commands ask.** `surface/cli/{sync,forge,project,prompt}.go`: the summary, `--yes`, `--agent`. Tests: each answer; no terminal with and without something to send; `--yes` holds findings; `GIT_BOARD_AGENT` set at a terminal cannot confirm them; `:` in `surface/tui/command_test.go`.
6. **The server and the page ask, together,** so that no commit has a page that cannot send. `surface/http/sync.go`, `web/src/api/{sync,types}.ts`, `SendDialog.vue`, `web/src/sending.ts` (the words), `ForgeIcons.vue`, `SyncSettings.vue`, `StartPage.vue`, `forgestate.ts`.
   - Go: each row of the table in decision 3, a lost id, `findings` without the header.
   - Web unit: `sending.test.ts`, `forgestate.test.ts`.
   - Browser: change `sendone.spec.ts` (its exact POST body changes), check `start`, `synccheck`, `publishprivate` and `foundforge`; new `sendask.spec.ts`: Send, details, Only receive, Cancel, the findings box, nothing to send. Under 5 s, or on the `slow` list.
   - `budget.spec.ts` keeps its numbers: opening a page asks nothing new. The click that opens the dialog gets its entry in `web/e2e/interactions.ts` and `testdata/perf/budgets.txt`.
7. **The git push stops on findings too** (only if question 1 is yes). `app/remote.go`: a check at the top of `publishGuard`, before its early exits, so that `publish-private` does not switch it off. `Push` and `push --prune` both call it. It looks for findings that the remote's copy lacks, and reads the visibility only when there are some. Tests beside `TestPushGuard`.
8. **The docs.** `docs/guide/{cli,forges}.md`, `docs/rewrite/api.md` (routes 30, 31), `docs/spec/{sync,surfaces}.md`; the breaking change in the release's notes. `TestSurfaces` stays green: no new route or command.

Then `make ci` and `make web-e2e`, once.

## Risks

- **The engine change is the delicate part.** A wrong hold could lose a change or send it twice. Step 1 lands alone, with a test for each kind of write.
- **A send takes longer:** a few seconds before the question. The first sync with a big forge takes about twice as long.
- **Scripts stop sending** until they get `--yes`. They fail with exit code 2, not in silence.
- **People may click Send without reading.** Counts come first and findings have their own box for this reason.

## Questions for the owner

1. **Should the git push of the board stop on findings too?** The last step of a sync pushes `refs/board/*` to origin, comments included. This repository is public, so anyone can fetch them, even when the forge step held the finding. **Recommended: yes** (step 7). The price: with a new finding on a public repository, an agent cannot push the board at all until a person confirms, because a push cannot leave one comment out.
2. **A script without `--yes` that has something to send: refuse, or send with a warning?** **Recommended: refuse.** Sending is what the issue wants to stop, and the fix is one flag.
3. **Does "internal" count as public for findings?** On GitLab at EPFL, that is every signed-in user. **Recommended: yes,** as git-board already does for private content.
4. **Boards kept outside plain git have no dry run. Ask without a list, or build the dry run for them first?** **Recommended: ask without a list now,** and open an issue for the rest.

## Not in this plan

- The count of changes that came in, on the forge icon.
- The badges for a forge out of reach, and for a change on both sides.
- A "Don't ask for ordinary changes" setting. It fits later: it makes the server and the command act as if `yes` was given, which never covers findings.
- Findings written in normal text.

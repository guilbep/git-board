---
issue: GB-121
status: accepted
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
3. On a repository that is not private, a security finding stays in this clone until a person publishes it. No push and no sync can take it out before that, and no push is blocked by it.
4. The rules live in `app` and the sync engine. The page, the command and the terminal UI only ask the question.

## Decisions

### 1. The summary is the dry run, with more detail

The dry run already runs the real sync on a copy of the board and answers each write without making it (`app/dry.go`, `app/forges.go:560`). We reuse it. Today it counts writes, but it does not keep the text, the old value or the comment's metadata. The engine knows all of these when it plans a write, so it gets two new hooks in `issuesync.Options`:

- `May(Write) bool`, asked in the same places as `blocked` (`plan.go:192, 339, 545, 688`, `sync.go:1207`), and in `closeDeleted`, which has no such check today. False means: not sent, not recorded as refused, still waiting.
- `Wrote(Write)`, told after each write, real or dry. The summary is built from it.

One shape for the page, the command and the terminal UI:

```
Sending { id, unknown, forges[], project, git }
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
- Anything, on a board not kept in plain git. The dry run refuses PostgreSQL, Markdown and forge-only boards (`app/forges.go:568`). There, `unknown` says why, and the question is "git-board can't list what this sends. Send anyway?" Findings still wait, because rule 3 is in the engine. See the owner's fourth answer.

**Comments deleted** are not in the counts, because it never happens: a comment deleted here stays on the forge (ADR 0019, `plan.go:251`). A deleted issue is shown as "closed, with a note".

### 2. The race: send only what was shown

The server (or the command) keeps the set of writes shown. Each has a key: forge, issue, field, comment, and a hash of the board's own text. The real run passes that set as `May`. A write with another key is not sent, and the run ends with "Sent. 2 newer changes wait." The next send asks about them.

- An item pulled during the check gets a new id in the real run. Its key uses its place on the forge it came from instead.
- Releases and Project edits get the same filter (`releasesync.go:187`, `tools/ghproject/session.go:202`).
- One exception needs care. A value put back on a backup forge is only seen in the listing since the last run. If such a write waits, the run does not record itself as complete, so the next one lists it again.

Why not a fingerprint that must match, or a second dry run? Both leave a gap between the check and the write, and both ask again each time a busy team changes anything. This way has no gap, reads nothing more, and needs no expiry.

### 3. The server decides

`POST /api/sync` gets two fields: `confirm` (the id of a summary) and `yes`.

| Request | What happens |
|---|---|
| `way: pull`, or `dry_run` | as today, no question |
| none of the new fields | the server checks. Nothing to send: it goes on at once. Something to send: the run ends in the new state `asks`, with `sending`. **Nothing is written, here or there.** |
| `confirm: <id>` | sends what that summary showed. An id the server no longer has answers 409, code `ask`: the page asks again |
| `yes: true` | sends all without a summary, as today |

So an old page or an old script that never asks sends nothing, and gets the summary. Ids are random: run ids are a counter (`sync.go:313`) that starts again with the server.

**Only receive** on a whole sync is `scope: all, way: pull`, which answers 400 today (`sync.go:275`). It takes the git pull, the forges' changes and the Project's changes, and pushes nothing. `git board sync --receive` is the same. (`--only pull-changes,pull-new` still does the git push: `app/whole.go:106`.)

### 4. The terminal

`sync`, `forge push`, `forge sync`, `project push` and `project sync` print the summary, then ask `Send? [y]es, [d]etails, [r]eceive only, [N]o`. `project push` and one-way sends have no `r`. With several paths, `sync` asks for each. `sync --git` does not ask: it writes to no forge.

`--yes` skips the check and the question, so a script runs as fast as today.

**With no terminal and no `--yes`** (cron, CI, an agent): nothing to send, it runs as today. Something to send, it prints the summary, writes nothing, and exits 2 with "`--yes` sends it", like `confirm` does today (`surface/cli/prompt.go:31`). **This is a breaking change** for a script that runs `git board sync`. The fix is one flag. In this repository nothing breaks: no workflow runs a sync, and `dogfood` only reads.

### 5. Security findings

**Today** a finding, its answers and a "looked" mark are comments of the issue (`app/cyclesecurity.go:20`). So they go wherever the board goes. From now on they are written to one of two places.

#### Where a finding is written

git-board decides when someone records a finding. It asks who can read each place the board can go to: every forge it sends to, and every git remote.

- **Every place says "private":** in the board, as today. The team sees it.
- **Anything else is "only here":** one public place among private ones, "internal", a host that is not a forge, no login, no network, or no place at all.

Only recording asks the network: all places at once, 5 seconds at most, no answer means "only here". There is no cache, so no old answer to trust. Reading a page asks nothing, so the page budgets do not change. An answer to a finding goes where its finding is.

| Board kept in | What decides |
|---|---|
| git, Markdown | the forges and the git remotes (Markdown files travel with the code) |
| PostgreSQL | the forges. The database itself counts as private |
| the forge alone | that forge |

#### The place in this clone

One file for each issue: `.git/board/security/<issue id>.json`, in the clone's shared folder (`Folder()`, `store/git/git.go:178`). Every worktree and every datastore use that same folder.

- **Why a file and not a local ref.** `git push --mirror` sends every ref, and `git clone --mirror` copies every ref; our own dry run does that (`app/dry.go:207`). No git command sends a file inside `.git`. So `push --all`, `push --mirror`, `git board push --prune`, bundles and `git gc` never touch it.
- **What still copies it:** a copy of the whole folder, a disk backup, or a shared drive. The file is not encrypted.
- **Rights:** folder 0700, files 0600: this user of the machine only.
- **Several agents at once:** a lock file in the folder; read, change, write a new file, rename it. A crash leaves the old file or the new one.
- **Content:** a list of entries `{id, author, time, body, meta}`, the same as the comment it may become. Two lists merge by `id`, so a private git repository (option C) can be a third place later.

#### What stays here

- The finding, and each answer to it (fixed, accepted, open again), with its reason.
- **A "looked" mark, while the issue has any finding only here.** Its text often describes the problem. Without such a finding, a look goes to the board as today. For others, a missing look reads "nobody looked yet", which gives nothing away.

A finding kept here cannot be edited or deleted, only answered. To correct one, answer it and add another.

#### Every way out, checked

| Way out | Result |
|---|---|
| Git push, forges, the Project, releases | Nothing: the entries are not in the board |
| History, `show`, `log`, search, inbox, `export`, Markdown files, `datastore copy`, start-over bundles | Nothing: all of them read the board. `show` adds one line: "2 security findings are only in this clone" |
| Work page, step bar, cycle notes | Shown on this machine; computed, never written |
| Pull request text | Nothing: it holds the issue's number only (`prBody`, `app/cycleact.go`) |
| Server log and traces | Must hold ids only. An error never quotes the finding |
| A server opened to others (`serve --addr`) | A request from another machine gets the cycle without these entries. Its merge is refused with "waits for the security step", no more |
| **What a person or an agent types elsewhere** | **Not covered.** A commit message, a review, a comment, or the reason of a sign-off, which goes into a comment (`signoff`, `app/cycleact.go:328`). The page and the refusal say: "This reason goes to the board. Do not describe the finding." |
| `git board cycle --json`, an agent's own transcript | Not covered: whoever runs it on this machine can read it |

#### Reading: one place to merge

`EvidenceIn` (`app/evidence.go:95`) adds the entries of this clone to a copy of the issue's events, then calls `cycle.Gather` as today. The step, the merge gate, a status moved by hand, the page and the commands all go through it, so none of them changes. Three other places need care:

- `changeRange` (`app/cyclediff.go:100`) looks for a look's commit in the events: it uses the same merged list.
- The Work page keeps its rows: the folder's stamp joins `rowKey` (`app/work.go:131`).
- `--comment` on the command line searches the comments (`wholeComments`, `surface/cli/cycleact.go:167`): it searches these entries too.

An entry gets a random id of the same form as a comment's. A comment's own id comes from what is stored, so publishing would change it. The published comment therefore carries `security:id`, and the cycle uses that as the finding's id: links and answers keep working. If the same id is in both places, the board wins.

Another command can write the file, so the server's watcher also looks at the folder's stamp each second and tells the open pages to read the cycle again.

**One visible change:** a finding that is only here shows in the Security step and in `git board cycle`, not in the issue's discussion. Mixing it into the comments would put it in reach of each reader of comments, export included.

#### Publishing

A new action of the cycle: `git board cycle GB-12 publish-findings [--comment <id>]`, and **Publish** in the Security step. It is the existing command and the existing route (`POST /api/issues/{id}/cycle/{action}`), so `TestSurfaces` stays green, and `:` gives it to the terminal UI.

- **What:** one finding with its answers, or all of the issue's. The looks go with the last one.
- **Who:** a person. In the terminal: a real terminal, no `--agent` and no `GIT_BOARD_AGENT`. It prints the full text, then asks to type `publish`. There is no `--yes`. On the page: a dialog with the full text and its own button. The server asks for the page's header and a request from this machine, and refuses a named agent.
- **If it is still open,** both say so first: "This problem is not fixed yet. Publishing tells everyone."
- **What happens:** the entries become comments of the issue, with their author and date, marked `security:published`. The board is written first and the file after, so a crash in between loses nothing. They leave with the next push or send. The send's summary shows them with a warning, and `--yes` may send them, because a person already said yes.
- **It cannot be undone, and both say so.** Deleting the comment later leaves its text in the board's history, and on the forge.

This is a guard against accidents, not a proof. An agent that hides what it is can publish, or can read the file and send it by another way.

#### Findings that are already in the board

They exist in three cases: written while the repository was private and it is public now; written before this change; or written by a teammate with an older git-board.

- **A sync does not send them to a forge that is not private,** unless they have the `security:published` mark. The run says "2 security findings in the board wait". `publish-findings` on the issue adds the mark. This is the hook of step 1 with a small rule. It holds with `--yes` too.
- **A git push warns, and is not blocked:** "This push sends 2 security findings, and everyone can read origin." If the repository turned public, the older findings in its board are public already, so blocking would protect little and stop all work. The approved step 7 is dropped.
- git-board does not move or remove them. What was pushed cannot be taken back, and the docs say so.

#### Saying where they are

- On each finding, page and terminal: "Only in this clone. Your team does not see it."
- At the merge: "Others can merge without seeing this", when a finding is only here.
- When one is recorded: "Kept only in this clone: <path>. If the clone goes, the finding goes."
- `git board state` and the page's Start: "3 security findings are only in this clone", with the issues.
- Removing a worktree is safe. Moving the clone's folder moves them. Deleting the clone loses them. Starting the board over keeps the files; one whose issue is gone is still counted.

### 6. The page

One dialog, `SendDialog.vue`, for the forge popover, Settings › Sync and the start page. It says where ("GitHub · guilbep/git-board · **public, everyone can read it**"), then the counts, then the findings warning. **See the details** opens the writes, old → new. Buttons: **Send**, **See the details**, **Only receive**, **Cancel**. While the server checks, the button says "Looking at what this sends…" and Stop works. In Settings it replaces "Sync now?".

### 7. The terminal UI

It has no sync key. `: sync` runs the command in the real terminal (`surface/tui/command.go:43`), so the same question appears there. `i` and `o` take the Project's changes into labels and write to no forge (`surface/cli/project.go:263, 272`). No code changes, one test.

### 8. Other paths that write to a forge

| Path | In this plan? |
|---|---|
| Project step of a sync, `project push`, `project sync` | Yes |
| Releases published by a sync | Yes |
| `git push` of the board, alone or in a sync | Findings only: see step 7 |
| Cycle: open, edit or merge a pull request, rerun a check | No: one named act that a person pressed. The text is the issue's number and title, or what they typed |
| `release cut`, promote, yank, deploy | No: each names what it does. No issue text goes out |
| `project resolve --ours` | No: one value, named by the person |
| `sync --migrate`, `POST /api/fields/{name}/migrate` | No: it has its own preview. It changes labels and assignees, not text |
| Numbers | No: they go to the git remote only |

## Steps

Each step is one commit with its tests. A Go test over half a second gets the `testing.Short()` skip.

1. **The engine can hold a write and describe it.** `domain/issues/issuesync/{sync,plan}.go`: `Write`, `May`, `Wrote`. Tests, one case for each kind of write: a held write is not sent, not refused, and goes out next time; a held put-back is listed again.
2. **The summary in `app`.** New `app/sending.go`; `app/forges.go`, `releasesync.go`, `tools/ghproject/session.go`. Tests on the fake forge: counts, old → new, visibility, releases, Project edits; the board changed after the summary sends only what was shown; an item pulled from forge A and sent to forge B keeps its key; a board outside git gives `unknown`.
3. **Findings stay in this clone.** See "Steps for findings" below: they come after step 6, in a second pull request.
4. **Receive only.** `app/whole.go`, `surface/http/sync.go`, `surface/cli/sync.go`. Test: no write on the fake forge, no push to origin.
5. **The commands ask.** `surface/cli/{sync,forge,project,prompt}.go`: the summary, `--yes`, `--agent`. Tests: each answer; no terminal with and without something to send; `--yes` holds findings; `GIT_BOARD_AGENT` set at a terminal cannot confirm them; `:` in `surface/tui/command_test.go`.
6. **The server and the page ask, together,** so that no commit has a page that cannot send. `surface/http/sync.go`, `web/src/api/{sync,types}.ts`, `SendDialog.vue`, `web/src/sending.ts` (the words), `ForgeIcons.vue`, `SyncSettings.vue`, `StartPage.vue`, `forgestate.ts`.
   - Go: each row of the table in decision 3, a lost id.
   - Web unit: `sending.test.ts`, `forgestate.test.ts`.
   - Browser: change `sendone.spec.ts` (its exact POST body changes), check `start`, `synccheck`, `publishprivate` and `foundforge`; new `sendask.spec.ts`: Send, details, Only receive, Cancel, the findings box, nothing to send. Under 5 s, or on the `slow` list.
   - `budget.spec.ts` keeps its numbers: opening a page asks nothing new. The click that opens the dialog gets its entry in `web/e2e/interactions.ts` and `testdata/perf/budgets.txt`.
7. **Findings already in the board.** See "Steps for findings".
8. **The docs.** `docs/guide/{cli,forges}.md`, `docs/rewrite/api.md` (routes 30, 31), `docs/spec/{sync,surfaces}.md`; the breaking change in the release's notes. `TestSurfaces` stays green: no new route or command.

Then `make ci` and `make web-e2e`, once.

### Steps for findings

- **3a. The place in this clone.** New `app/localfindings.go`: read, add, take out, lock, stamp. Tests: rights; twenty writers at once lose nothing; two worktrees see the same; a broken file is an error that names the file, never "no findings".
- **3b. Reading merges both.** `app/{evidence,cyclediff,work,cycle}.go`, `domain/cycle/{security,gather}.go`, `surface/cli/{cycleact,show}.go`, `surface/http/{events,cycle}.go`. Tests: the merge waits for a finding that is only here; the Work row changes at once; an id in both places counts once; a request from another machine sees none.
- **3c. Recording chooses the place.** `app/cyclesecurity.go`. Tests: private, public, internal, one of each, no answer, no remote; each datastore; answers follow their finding; looks. **And the leak test, which must land in this commit:** record a finding, an answer and a look that hold a unique string, then run a whole sync with `--yes` on a fake forge and a bare origin, a `git push --mirror`, an export, a datastore copy, a start-over and `git board state`. The string must be in no git object here or there, no forge write, no output, no log and no event. Then `git board cycle` must still show it.
- **3d. Publishing.** `app/{cyclesecurity,cycleact}.go`, `domain/issues/write.go` (a comment with its first author and date), `surface/cli/cycleact.go`, `surface/http/cycle.go`. Tests: author, date and id are kept; one or all; a crash between the two writes; a named agent, a pipe and a request without the header are refused; the next summary shows it.
- **3e. The page.** `SecurityStep.vue`, `CyclePanel.vue`, `IssuePanel.vue`, `web/src/api/cycletypes.ts`, the Start page. Browser: `cycle.spec.ts` (its origin cannot be read, so its finding is now only here) and one publish case; `cycle.spec.ts` is on the slow list. The publish click gets its line in `interactions.ts` and `budgets.txt`. `budget.spec.ts` keeps its numbers.
- **7. Findings already in the board.** `app/{forges,sending,sendingwords,remote}.go`: the rule on `May`, in the check and in the run, with or without a summary, counted apart from "newer changes"; the warning of a push. The push looks only at the issues it sends, and asks who can read origin only when one has such a finding. Tests: held on public and internal, sent on private, sent once marked; the push goes through and warns.
- **8. The docs** also: `docs/guide/configuration.md:682` says today that a sync takes each finding to the forge. Also `cli.md`, `docs/rewrite/api.md` (the new action, `evidence.security`), `surfaces.md`, and a short ADR for the second place.

Until 3c lands, everything is written as today, so no commit leaves a broken state.

### What the findings decision changes above

- **Decision 3:** `POST /api/sync` gets no `findings` field. `confirm` and `yes` stay as built.
- **Decision 4:** no second question, and no `--agent` flag on the sync commands. `--yes` covers all of a run.
- **Decision 6:** the send dialog has no findings box, only the warning on published ones.
- **Decision 8, the row on `git push`:** "Not asked. It warns about findings in the board."

## Risks

- **The engine change is the delicate part.** A wrong hold could lose a change or send it twice. Step 1 lands alone, with a test for each kind of write.
- **A send takes longer:** a few seconds before the question. The first sync with a big forge takes about twice as long.
- **Scripts stop sending** until they get `--yes`. They fail with exit code 2, not in silence.
- **People may click Send without reading.** Counts come first for this reason.
- **The finding lives with the clone.** An agent in a cloud session has a clone that is deleted at the end, and the finding goes with it. git-board cannot know that; it can only say it when it records one.
- **A teammate's merge does not wait for it.** Accepted by the owner. The page and the terminal say it at the merge.
- **On a public repository, a teammate's Security step still says "nobody looked"** until the findings are published, or someone looks there.
- **An older git-board on another machine** still writes findings into the board and sends them. The release's notes say to update every machine.

## The owner's answers, 2026-12-25

The owner approved the plan with these answers.

1. **A finding on a repository that is not private stays in this clone** until a person publishes it. Pushes are never blocked. (First answer: the push stops on findings. The owner then chose this instead.)
2. **A script without `--yes` that has something to send is refused.**
3. **"Internal" counts as public for findings.**
4. **Boards kept outside plain git ask without a list for now.** An issue is opened for the rest.

## Not in this plan

- The count of changes that came in, on the forge icon.
- The badges for a forge out of reach, and for a change on both sides.
- A "Don't ask for ordinary changes" setting. It fits later: it makes the server and the command act as if `yes` was given, which never covers findings.
- Findings written in normal text.
- Sharing findings through a private git repository (option C). The file's format allows it.

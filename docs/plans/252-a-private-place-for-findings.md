---
issue: "#252"
status: delivered
summary: A project can name a private place where its machines share security findings. Each clone keeps a full copy and works without it.
---

# A private place to share security findings

## The rules
1. The clone's own file stays, and every read uses it. The shared place is a second copy. Without network, everything but a merge works.
2. Entries are only added, never changed. Two copies merge by the entry's id, so none is lost and none is there twice.
3. No finding goes to a place that is not known to be private. It then stays in the clone, and git-board says why.
4. The board, its forges and its git remote never get a finding's text before a person publishes it (ADR 0001, section 12).

## Decisions
### 1. Two kinds first
**A private git repository, then PostgreSQL.** Git comes first because cloud machines often let only HTTPS out: a repository can be reached that way, a database often not. The place is a `store.Datastore` (`store/store.go`), the interface the boards use, with one new kind, `finding`. PostgreSQL and git store any kind already. An entity is one issue: its id is the issue's id, its packs hold the entries as `findingEntry` has them (`app/localfindings.go`).
- **Git:** a bare repository in `.git/board/security/place.git`, as the forge-only board has one (`store/forgecopy`). `Fetch`, `Merge` and `Push` (`store/git/remote.go`) work as they are. It is no remote of the project's own repository, so no `git push --all` or `--mirror` there can reach it, and `whyNotPrivate` does not count it.
- **PostgreSQL:** the same tables as a board. It can be a database that holds a board too.
- **Later, behind the same code:** a Markdown folder and a forge project. A shared drive needs a lock that works between machines, and a forge project sends emails.

### 2. How the clone and the place exchange
`hereFindings()` still answers a `findingStore`, so no caller changes. A new part, the exchange, does this for the board's issues:
1. read what moved in the place, and add it to the clone's file;
2. add to the place what only the clone has, then push. If another machine was faster, start again, three times at most.
A small file beside the findings notes which entries the place has. The rest is "not sent yet". If the place's address changes, the note is empty and all is sent again.

| When | Exchange |
|---|---|
| A finding, an answer, a look or an import | at once, 5 seconds at most. The clone's file is written first |
| `git board cycle <issue>`, the command | before it answers, 3 seconds at most, not twice in 30 seconds |
| The page | never on a read. The server exchanges in the background each minute while a page is open |
| A whole sync | one more step, "the private place" |
| Merge, publish | always, first |

A cloud machine that sends each entry at once loses nothing when it is deleted. If the send failed, the command says in its last line: "NOT SENT: this finding is only on this machine."

### 3. The setting
In `.git-board.toml`, with no login in it (ADR 0010):
```toml
[security]
findings = "https://github.com/guilbep/findings.git"   # or postgres://db.example.org/findings
```
- **It is read from the base branch as origin has it, not from the files checked out.** The checks' rules are read that way already (`AtBase`, ADR 0001). Otherwise a branch could change one line and send your findings to someone else's repository.
- A login comes from git's credentials for a repository. For a database it comes from `GIT_BOARD_FINDINGS`, or `board.findings` in the clone's git config: the full URL. Its host and database must be those of the file.
- With no line in the file, that variable or key alone sets the place, for one machine.
- **What a cloud machine needs:** the right to read and write the second repository. Nothing else. Some cloud services give access to named repositories only: the person adds this one there.
- An address with a password in it is refused in the shared file.

### 4. How private is checked
| Place | Check |
|---|---|
| A repository on GitHub or GitLab | The forge is asked before each send, as `boardPlace.why` does it. Only "private" passes: public, internal and no answer do not |
| A database, or a git server that is no forge | git-board can't ask. A person says so in the file: `findings-private = true`. It is on the base branch, so it was reviewed. Without it, nothing is sent |

- git-board repeats it where it matters: "You said that db.example.org is private. git-board can't check it."
- A database that is not on this machine must use an encrypted connection.
- A repository that turned public: the next send stops, and `state` and the page say so. What it held is public already.
- Who can read the place reads all the findings in it, and who can write to it is trusted. The forge or the database decides who that is. The board stays the first choice: when every place the board can go to is private, findings go to the board, as today.

### 5. The merge when the place can't be read
**The merge waits.** "The private place does not answer, so nobody knows if a high finding is open. Last read: today 14:02." A merge needs the network anyway, so this takes nothing from offline work.

**A move of the status and a sign-off go on** with what the clone has, and say when the place was last read. They are local writes, and must work on a train. A person who can't wait merges on the forge's own page, as today.

### 6. Several boards, forks and renamed projects
An issue's id is unique everywhere, so it is the key. Two boards in one place do not mix, a rename changes nothing, and a fork's clone finds the same issue. The entry also carries the board's address (#256), for a person to read only. A clone copies into its file the findings of its own board's issues only. The bare repository fetches all, as git does.

### 7. Answers from two machines
- An agent settles a finding on another machine as it does here. The rules on who may accept do not change.
- **Clocks can differ.** So each answer also names the last answer that its writer saw, and goes after it. Two answers that did not see each other: the one that says "open" wins. Findings are read before answers. Then every machine shows the same state, whatever the order in which entries came.

### 8. Setting, changing and removing the place
- **Set:** the first exchange sends what each clone has. `state` says how many went.
- **Removed or changed:** each clone keeps all it has read, so nothing has to come back. The words "Only in this clone" return. The old place is not emptied: git-board says so.
- **Nothing is deleted,** as today: a wrong finding is answered. To erase a text, a person does it in the place and in each clone. The guide says how.

### 9. Publishing
- A person publishes from any machine that has the place, as today, after an exchange. An agent can't.
- The entries become comments of the board, and leave the clone's file. **The shared copy stays:** the text is public now, and another machine needs its id. That machine drops its own copy once it has pulled the board (`dropPublished`, `app/publishfindings.go`), and does not take back an entry that the board has.
- Two people who publish the same finding: it counts once (`SamePublished`, `domain/cycle/security.go`).

### 10. What each surface says
No new command or route: the setting has `config set` and Settings, the exchange is part of `sync` and `cycle`.

| Today | With a place |
|---|---|
| "Only in this clone. Your team does not see it." | "In the private place guilbep/findings. Who can read it sees this." |
| the same, not sent yet | "Only in this clone until the private place answers." |
| `state`: "3 findings are only in this clone" | counts those not sent, and shows the place and when it was last read |

The words are in `surface/cli/cycleact.go`, `SecurityStep.vue`, `cycleact.ts`, `app/cyclesecurity.go` (`KeptHere`), `OnlyHereWords` and the Start page. `only_here` keeps its meaning in the JSON, "not in the board"; a new `shared` says that the place has it.

**An older git-board** ignores the setting, with its usual warning, and keeps findings in the same file. A newer one on that clone sends them. Entries keep today's form, so an older one reads the file.

## Steps
1. **One order for answers.** `domain/cycle/security.go`, `app/cyclesecurity.go`. Tests: each order of the same entries gives one state; clocks that differ; entries without the new key.
2. **The exchange.** New `app/sharedfindings.go` on `store.Datastore`. One set of tests for all kinds, run on the memory store, a bare git repository and PostgreSQL (`GIT_BOARD_TEST_POSTGRES`, skipped without it): two machines, both write at once, cut at each point, unreachable then back.
3. **The setting and the check.** `conf/`, `app/{config,sharedfindings}.go`. Tests: a branch that changes the line has no effect; each visibility; a password in the file; a database without the person's word.
4. **Record, read, merge, publish.** `app/{cyclesecurity,herefindings,importfindings,publishfindings,cycle,whole}.go`. Tests: the merge waits for a finding of another machine, and when the place is down; a status moves offline. **The leak test of #222 runs again with a place set:** the text is in the clone's file and in the place, and nowhere else, no error or log included.
5. **The surfaces.** `surface/cli`, `surface/http`, the page. Tests: words, `state`, the background exchange, one short browser case. `budget.spec.ts` keeps its numbers.
6. **The docs.** `docs/guide/{configuration,cli}.md`, a short guide for a cloud machine, `docs/rewrite/api.md`, an ADR. Tests with two repositories and the cut cases are slow ones (`testing.Short()`). No new dependency.

## Risks
- **A cloud machine without access to the second repository** keeps findings to itself and loses them. The last line of the command is the only guard.
- **Shared text can't be taken back** from a machine that has read it.
- **Each send asks the forge one more question,** so an agent waits a little longer.

## Questions for the owner
1. **When the private place does not answer, should the merge wait?** **Recommended: yes,** and let status moves and sign-offs go on offline, with a note. **Answer (2026-12-26): yes, the merge waits.**
2. **On a public repository, the settings file shows the name of your private place. Is that fine?** **Recommended: yes.** It shows a name, not the content, and each cloud machine then needs no setting. The other way is a variable on each machine. **Answer (2026-12-26): yes, the name may show, never a password.**

## Not in this plan
- A Markdown folder and a forge project as the place, encryption, users and roles, erasing a finding everywhere.

## Changed since this draft
The ids of imported findings are now made with a random key of each clone (`.git/board/security/scan.key`, #251), so that a secret can't be guessed from them. So two machines that import the same scan no longer agree on the id, and a shared place would hold the finding twice. The place must share that key among its machines, or match imported findings another way. Settle it in step 1.

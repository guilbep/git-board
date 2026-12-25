---
issue: "#251"
status: accepted
summary: One command, and one button, turn a scanner's SARIF file into security findings of an issue, kept where a typed finding is kept.
---

# Import security findings from a SARIF file

## The rules
1. An import does what typing each finding would do. It has the same place, the same refusals and the same privacy (ADR 0025). It never publishes.
2. All or nothing: a file that is refused writes nothing.
3. It says what it left out, and why. Nothing is dropped in silence.
4. It never closes, reopens or changes a finding that exists. It can record that a scan still reports one (decision 5).

## Decisions
### 1. The command and the page
A new action of the cycle, `import-findings` (`CycleActions`, `app/cycleact.go:30`). It uses the existing command and route, so `TestSurfaces` stays green, and `:` gives it to the terminal UI.

```
git board cycle GB-12 import-findings results.sarif
semgrep scan --sarif | git board cycle GB-12 import-findings -
```

- The file is a third argument, for this action only; `-` is stdin. `--all` also takes what the issue did not change. `--commit` says which commit was scanned. `--agent` works as for the other actions.
- **Page:** "Import a scan…" under "Add a finding" in `SecurityStep.vue`, with the same choice. The browser reads the file and sends its text in the action's JSON body. It does not use `/api/uploads`: that puts files in shared storage. No temporary file is made.
- **Limit: 10 MB,** checked while reading. The server takes 16 MB of JSON for a request (`surface/http/route.go:34`), and quotes grow when they are sent. `textFlags.read` has no limit (`surface/cli/text.go:36`), so the command does not use it here.
- A request from another machine is refused, as for a typed finding (`app/cyclesecurity.go:38`).

The answer has counts, and a list of what needs a person:

```
3 new findings (1 high, 2 medium), 4 already known, 12 left out.
  Left out: 9 on lines this issue did not change (--all takes them), 2 suppressed in the file, 1 not in this repository.
  Marked fixed, and the scan still reports it: 5d6e7f8:0 app/save.go:42
  Not in this scan, left as they are: 1 finding of Semgrep.
```

### 2. What is read from the file
SARIF 2.1.0, with `encoding/json` into small structs. All else in the file is ignored, `codeFlows` too.

| Part | Used for |
|---|---|
| `version`, `runs[]` | Must be there, and `version` must be 2.1.x |
| `tool.driver` and `tool.extensions[]`: `name`, `rules[]` | The tool's name; a rule's short description, default level and score. CodeQL can put its rules in extensions |
| `results[]`: `ruleId` or `ruleIndex` or `rule` | The rule. One that is not described is fine |
| `message`: `text`, or `id` with `arguments` | The text. `{0}` is filled; a link `[text](1)` becomes its text |
| `locations[0].physicalLocation`: `uri`, `index`, `uriBaseId`, `region` lines | The file and the line |
| `fingerprints`, `partialFingerprints` | Identity (decision 4) |
| `kind`, `level`, `suppressions`, `baselineState` | What is left out |
| `versionControlProvenance[].revisionId` | The commit scanned |

- **Tolerated,** as real tools and agents do it: a byte order mark; a score written as a number or as text; no rules at all; no `level` (the rule's, else `warning`, as the standard says); a result with no location; a line past the end of the file (the finding keeps the file, without a line).
- **Refused, with a sentence that says what to repair:** not JSON, more than one JSON value, no `runs`, another version, a used field of the wrong type. The message names the field or the position, never the content. A run with no `results`, or whose `invocations` say that it failed, gives a warning: "this scan did not finish".

### 3. Severity
The first that exists: `security-severity` of the result or its rule (7 and more is high, 4 and more is medium, less is low, as GitHub does it), then `level` (`error` high, `warning` medium, `note` low).

**A new high finding holds the merge** (`openHigh`, `domain/cycle/security.go`), as a typed one does. The answer says so.

Left out as "not a problem": `level: none`, and a `kind` of `pass`, `notApplicable` or `informational`. Left out as "suppressed": a result with a suppression that is not `rejected` or `underReview`. `baselineState: absent` is not a result of this scan.

### 4. When two results are the same finding
Same tool name, same rule, same file, **and** the same line text or the same fingerprint. In detail:
- **The text of the line,** spaces aside, read from git at the commit scanned. It holds when lines move.
- **Or a fingerprint of the file,** same name and value, of 16 characters or more with no space. A value that two results of the file share is ignored. These limits are there because fingerprints are not always real: some tools write the same placeholder everywhere, and CodeQL also writes one that is only a column number.
- Three equal lines in one file are three results. They are matched by count: three results against two known findings give one new. The tool's version is not compared. A finding with no line is compared by its message.
- **The id** of an imported finding is computed from the issue, the tool, the rule, the file, the line's text and its place in that count, in the form of a comment's id. So two agents that import the same file at once add it once (`Add` skips an id that is there, `app/localfindings.go`), and two machines will agree on it when #252 shares findings. Two tools that report the same problem give two findings, each with its tool's name. To guess that they are one could hide a problem.

### 5. Findings that exist already
| The finding is | The scan reports it | The scan does not |
|---|---|---|
| open | known, nothing changes | counted "not in this scan", stays open |
| fixed by a person | stays fixed, **listed**: "marked fixed, and the scan still reports it" | nothing |
| fixed by an agent | stays fixed, listed, and **a high one holds the merge until a person confirms** | nothing |
| accepted | known, nothing changes | nothing |

A result can be missing because another rule set ran, so a missing one is never closed. Only findings of the same tool are counted there.

**Fixed by an agent, and still reported.** The import records it: an entry about the finding, with the tool and the commit scanned, kept where the finding is kept. While the last answer is an agent's "fixed" and a scan reported the finding at or after that answer, a high finding holds the merge: "An agent marked this fixed, and Semgrep still reports it. A person confirms." A person's answer, fixed or accepted, ends it. Another "fixed" by an agent does not. The page, the command and the Work page say it with the same words. A scan of a commit older than the one the finding was fixed at proves nothing, and records nothing.

### 6. What belongs to the issue
A result belongs when its lines touch a line that the branch added or changed since it left its base: the range the page shows (`forkOf`, `app/cyclediff.go:88`), up to the commit scanned.
- One git call lists the changed lines of all files (`git diff -U0`, a new function beside `DiffStat` in `tools/code/diff.go`). The page's diff is cut at 5,000 lines (`app/cyclediff.go:30`), so it can't be used.
- **A result with no line, or on line 1, is about the whole file:** it belongs when the file changed. Tools that check dependencies often point at line 1 of a lock file.
- **The commit scanned** is `--commit`, else the file's `revisionId`, else the branch's head. A `revisionId` that is not on the branch is refused, and the message names `--commit`: lines of another commit would point at the wrong code. Changes that are not committed can shift lines; the guide says so.
- No branch yet: refused.
- A change can make an old line unsafe elsewhere. That result is left out by default, and counted. `--all` is for this.

**Paths.** A relative path is used as it is. An absolute one loses the root of any worktree of this clone (`git worktree list`). It is then only compared with the names git lists at that commit, and never opened on the disk, so `../..` leads nowhere. One that matches nothing is "not in this repository"; with `--all` it becomes a finding with no file, its name in the text. If nothing matches, the answer says so first and shows one path: a scan made in a container has other roots.

### 7. Who found it, and who looked
- **An import is not a "looked" mark.** A scanner knows its rules, and no more. The step still asks someone to look. An agent that read the results and the code adds `security-look` itself, under the rules it has today.
- **Who found it.** The entry keeps `security:tool` and `security:rule`, and the agent that ran the import as today (`named`, `app/cycleact.go`). The page and the command say "Found by Semgrep, imported by the scanner agent, for Bob". The date is the import's.

### 8. The text, and a hostile file
- The finding's text is the message, then the tool, the rule and its short description. It is cut at 4,000 characters, names at 200. Control and direction characters are taken out, as `PlainLine` does (`app/sendingwords.go:262`), and line breaks kept.
- **In the comment, that text is in a code block** with a fence longer than any in it. A comment is Markdown, so without this a file could show a remote picture, mention people, or link to issues. `FindingText` gets this form for an imported finding, and the Security step shows the text without the fence.
- The page shows it as text already, and makes no link of it. `encoding/json` limits the depth itself.
- Errors, logs, events and traces carry counts and ids, never a message, a rule or a line of the file.

### 9. Many results
**At most 100 new findings in one import.** With more, the file is refused, with the counts by rule: "240 new findings: scan with fewer rules". On a private repository each one is a comment that a sync sends, and nobody reads 240. Git and the forges are asked once for all. All go in one write: `Add` in the clone, or `AddPast` in the board (`domain/issues/write.go:183`), which skips an id that is there. `whyNotPrivate` runs once, so all go to the same place. The page shows open findings first, high ones first, and folds the settled ones. **Publish all…** works as it is, in one write. It shows all the texts, as it must.

## Steps
1. **Read a SARIF file.** New `tools/sarif/`, its row in `layers_test.go`. No git, no board. Tests: short real-shaped samples of CodeQL, Semgrep, Trivy and gosec, and one written by hand; each tolerated and refused case; a fuzz test that runs its samples only.
2. **The lines a branch changed.** `tools/code/diff.go`. Tests: added, changed, renamed, deleted, binary, a name with spaces.
3. **The import in `app`.** New `app/importfindings.go`; `app/{cycleact,cycle,publishfindings}.go`, `domain/cycle/security.go`. The new keys join those a publish compares; the fingerprints join `quietMeta`. Tests: twice gives nothing new; lines moved; equal lines; settled ones; fixed by an agent and by a person, then reported again, by a scan before and after the fix; an agent that confirms itself is refused; two imports at once; 101 results; private and not private; another machine; the fence. The leak test of #222 also gets an imported finding.
4. **The command.** `surface/cli/cycleact.go`. Tests: file, stdin, too big, `--json`, `:` in the terminal UI.
5. **The page.** `surface/http/cycle.go`, `SecurityStep.vue`, `web/src/api/cycletypes.ts`. One case in `cycle.spec.ts`, which is on the slow list; the click gets its line in `interactions.ts` and `budgets.txt`.
6. **The docs.** `docs/guide/{cli,configuration}.md` with a line for each common scanner, `docs/rewrite/api.md`, a note in ADR 0025.

The short Go tests take about 26 of their 30 seconds. Steps 1 and 2 use almost no git. Step 3 shares one repository between its cases, and the import of 100 results and the leak case are skipped by `-short`.

## Risks
- **Severity comes from the tool.** One that says `error` for style problems holds the merge. A person accepts each, or the scan is run with security rules only.
- **A line changed and still wrong gives a new finding,** and the old one stays open. Better twice than hidden.
- **Real files differ from the samples.** Before the merge, the coder runs each scanner that is easy to install once, and corrects the samples.

## The owner's answers, 2026-12-25
1. An import does not count as a look.
2. A finding that an agent marked fixed, and that a new scan still reports, holds the merge until a person confirms. When a person marked it fixed, git-board only warns.

## Not in this plan
- Running a scanner, a shared place (#252), accepting many findings at once, writing SARIF.

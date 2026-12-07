---
issue: 7226651
status: proposed
summary: git-board finds a working login by itself. A good login shows nothing, and a bad login gets a fix of one click.
---

# A working login needs no action from the user

## The problem

On 2026-12-07 the owner's sync stopped on `401 Bad credentials`. `gh issue ls` worked on the same machine. The keychain held an old token, and git-board never read the login of `gh`. The owner learned the cause only from **Check** in Settings › Sync. The message offered to turn a privacy guard off, which does not fix a login.

## The rule

git-board finds a working login by itself. A good login shows nothing. For a bad login, the fix is one click at the place where the user is.

## Steps

Each step is one or more commits on the branch of the issue. Each step names its test.

1. **The login of `gh` is a token source.** The order is `GITHUB_TOKEN`, the credential helper of git, then `gh auth token`. git-board starts `gh` with `GH_TOKEN` removed from its environment. This step is built. Test: `TestTokenFromGh`.
2. **A refused helper token does not block.** The helper and `gh` can give different tokens. In that case git-board asks GitHub once which token is refused. This step is built. Test: `TestTokenFromGh`, the case "helper refused". Left to do: lower the limit of that question from 15 seconds to 5 seconds.
3. **The message on a refused token.** It names Settings › Sync › Tokens, and it does not offer the publish box. This step is built. Test: `remote_guard_test.go`, two cases.
4. **A check at startup.** `git board serve` asks each forge once who each token belongs to. The check runs in the background and does not delay the first page. The result travels on the event stream that the page already reads. With no network, the server says nothing. Test: a Go test with a fake forge, and `budget.spec.ts` stays at its counts.
5. **One pill in the header.** A refused or missing token shows a pill beside the Sync link. A click opens the login. A good login shows no pill. Test: a Playwright spec with a server that has a refused token.
6. **The sync looks before it runs.** With a bad token, Sync and Check do not start. The box has the login button. After the login, the run starts by itself. Test: the same spec.
7. **A token that goes bad later.** A 401 from a forge marks the token as bad at once. The page looks again each time the window gets the focus, so it sees a login made in a terminal. Test: a Go test for the mark, a web unit test for the focus.
8. **Let git use the login of `gh`.** The Tokens table offers the button "Let git use gh's login" on a row whose helper token is refused. The button runs `gh auth setup-git` for the host. Its text says that the command changes `~/.gitconfig`. git-board runs the command only on that click. A copied token goes stale again at the next `gh auth login`, and this command removes the cause. Test: a Go test with a fake `gh` that records its arguments.
9. **The command help names three sources.** `surface/cli/forgeauth.go` and `surface/cli/lint.go`. Test: `make compat`.

## What the plan leaves out

- GitLab and `glab`. Issue 191c0b4c holds that work.
- A silent call to `gh auth setup-git`. git-board runs it only from the button of step 8.
- The ADR files. Issue 3bcf161e holds the rewrite.

## Risks

- The login button uses the device flow of GitHub. The build has its OAuth App id (`forge/github/device.go`), so the button works on github.com. A GitHub Enterprise host has no device flow, and its one click is "Use gh's login" or "Add a token".
- The check at startup costs one request for each account of each forge. Step 4 measures it against the page budgets.
- Step 8 changes the file `~/.gitconfig` of the user. It runs only on a click, and the button says so.

## Done

The ten acceptance criteria of the issue are ticked. The three checks of the cycle are proven at the head of the branch. `make ci` and `make web-e2e` pass once at the end.

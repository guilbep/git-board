# A forge in your clone

**Status: the direction is decided on 2026-12-28, and a part of it is built.** This
page says where git-board goes, and each part says what is there today. The
[decisions](#decisions) are at the end.

## In short

git-board is a forge that lives in your clone. The issues, the review, the
checks and the releases are in the repository, so you have them offline. GitHub,
GitLab or Forgejo stores the code and says who can read it.

There is **one program**. It runs in two places:

| | On your computer | On a server |
|---|---|---|
| For | you and your agents | the people who only open a web page |
| Started by | you | Helm |
| Who you are | your SSH key | your login at the forge |
| The code | your clones, in `~/git` | the server's own clones |
| Opens your editor, runs checks | yes | no |
| Works with no network | yes | no |

The two never speak to each other. They share through git:

```
 your computer                                          the server
 git-board  ──push, fetch──▶  the forge  ◀──fetch, push──  git-board
                              stores the code,
                              knows who can read it
```

So either one works without the other, and there is no new way to sync.

## The people

| Who | Uses | Has |
|---|---|---|
| A developer | the program on their computer | a clone, an SSH key |
| An agent | the same program, in a worktree | a key of its own |
| A project manager, a partner | a web page on the server | a login, no clone and no key |

The hosted page is for people who do not use git. They read issues, write them
and comment. In a project that asks for signatures they do not approve, until
they have [a passkey](#people-without-a-key).

## Three questions, three places

Rights are three questions. Each has one place that answers it, and no copy.

| Question | Who answers | Built |
|---|---|---|
| Who are you? | your SSH key on your computer, the forge's login on a server | yes, with GitLab and GitHub |
| What can you read and write? | the forge | yes, with GitLab and GitHub |
| What can you decide? | the repository, in `.git-board.toml` | yes |

### Who are you

**On your computer** nobody logs in. Your changes carry your name, and your
[signature](#signed-changes).

**On a server** you log in through the forge. GitLab and Forgejo can each do
that, and can ask Keycloak or another provider in their turn. So a lab keeps its
one login, and git-board never sees a password.

```
 you ──▶ the hosted page ──▶ GitLab or Forgejo ──▶ Keycloak
```

The login gives your name on the board. An account of the forge is one person of
the board, by the account that this person already has there. Nobody picks a name.
A person who is not on the board yet is added with the first thing that they write:
to look adds nobody.

This is built for GitLab, GitHub and Forgejo (`git board serve --login`,
`surface/http/login.go`, `forge/login`).

### What can you read and write

**In your own clone you can write anything.** No program can stop that, and
git-board does not pretend to. A right is checked where your change arrives: at
the forge, when you push.

**On a server** git-board asks the forge what you can see, with your own login,
and shows that and nothing else:

| At the forge you can | On the hosted page you can |
|---|---|
| not see the project | not see that it exists |
| see its issues | read the issues, write one, comment |
| see its code | also read the changes of a branch |
| push | also change fields, and move cards |

A role goes beside this. The repository can give one to a project manager who sees
no code.

The answer is kept for 5 minutes in memory and never on the disk. When the forge
does not answer, the last answer holds for 10 minutes more. Then the page closes,
and says why.

Three things follow:

- The settings of the project and of the server are changed in a clone, by nobody
  on the hosted page. A decision is made there, as today.
- A pull request is opened and merged at the forge, which says who may. The server
  does not do it: its own login can do more than the person's.
- A person who sees no code does not see it through an issue either: not the
  branches, the plan's file, the pull request, or the line that a review's comment
  is about. They read the words of the comment.
- Nothing of the board stays in the browser: neither the issues nor the page's
  copy for a time without network. On your own computer both stay.

On GitHub who sees a project sees its issues and its code. So a public project's
board is open to everyone who has an account there.

### What can you decide

A role says who approves a plan, reviews, or signs off. It is in the repository,
so it works offline and has a history. The rule comes from the main branch, never
from the branch that it judges.

A role is a login or a team. This is built
([Configuration](../guide/configuration.md)):

```toml
[teams]
maps = ["alice", "bob"]

[roles]
pm = "claire"
reviewer = "maps"     # any one of the team
```

- One person of the team is enough.
- An older git-board reads `maps` as a login that nobody has. It then waits, and
  lets nobody through.
- When a person has the login `maps`, the name is the team's, and the role is not
  theirs.
- Teams are lists in the file. They are not read from the forge or Keycloak,
  which do not answer offline. A command can fill a list from a group of the
  forge, and you see the change before you keep it.

## Signed changes

**The problem.** Results of checks and the files of a release are signed today.
Changes of an issue are not. A person who can push the board can write "approved
by Alice", or a comment in her name, and the forge does not stop them: we know of
no forge that protects `refs/board/*`.

**What is signed.** Every change, as with signed commits. A setting limits it to
decisions, for a person whose key asks for a touch each time.

A **decision** is:

- the approval of a description, of a plan, and of a review;
- a sign-off;
- a request for changes, and the end of one;
- the risk that a person sets;
- on a security finding: accepted, or confirmed as fixed.

**How.** One write is one [pack](storage.md#packs), and gets one signature, in a
field of the pack that an older git-board ignores. It is the same in git,
PostgreSQL and Markdown. `ssh-keygen -Y sign` makes it, as for
[proof notes](proof.md), in a namespace of its own. The keys are in the signers
file that checks already use, read from the main branch.

**What it covers.** The issue, all that the write says, and its place in the
order. A decision also names the exact text or commit that it is about. So a
signature can't be moved to another issue, or to a text that changed since.

**The settings.** Two questions, in two places:

| Question | Where | Values |
|---|---|---|
| What does my computer sign? | your git config, `git-board.sign` | `all` (without a setting), `decisions`, `none` |
| What does this project ask? | `.git-board.toml`, `[signing] required` | `false` (without a setting), `true` |

- Without a signing key in your git config, nothing is signed and nothing asks.
- A key that does not answer, as one that waits for a password, does not lose
  your text. The change is written without a signature, and the page says so. A
  decision in a project that asks for signatures is refused.

**What a reader does:**

| The change has | The page says | A decision counts |
|---|---|---|
| a good signature of its author | signed by Alice | when Alice has the role |
| no signature | not signed | only while the project does not ask |
| a good signature, by a key that is not listed as its author's | signed, key not listed | only while the project does not ask |
| a signature that is not one of this change | not signed by its author, and why | no |

A key that is not listed counts as no signature, and not as a bad one. Its author
could have left the signature out, so to refuse it would protect nothing, and it
would silence each person who signs before their key is listed.

- `required` is about decisions. A comment without a signature still shows, with
  its mark. Every clone has to build the same issue, so none leaves a change out.
- A signed decision is taken back only by a signed one. A plain delete does not
  hide it.
- What a sync brings from GitHub or GitLab has no signature. The page says where
  it comes from. A review given on the forge counts as the forge's word, as today,
  where the project does not ask for signatures.
- The status of an issue is not a decision. When it is past a step that has no
  valid decision, the page says so. Today it does for the risk, the plan and the
  sign-offs, that the issue's step reads. It does not for the approval of a
  description, which the step does not read.
- A person who leaves keeps their line in the signers file with an end date
  (`valid-before`). Their old decisions stay valid. A signature holds the time that
  the signer wrote, so a stolen key can sign for an earlier day: its line is
  deleted, and its decisions are given again.

### Agents

An agent has a key of its own, listed as its own line, `coder@alice`. The page
then says "signed by the agent coder of Alice", and an agent's key never counts
where a person has to decide.

This has a limit, and the page must not hide it: **an agent that runs in your
account can use your key.** A key that asks for a touch closes that. With such a
key, `decisions` asks for it only where it matters.

### People without a key

**The server signs for nobody.** It would be the simple way: "signed by the server
for Claire". But who breaks into the server could then approve all that it may
sign for. So, to be secure first, a person without a key reads, writes and
comments, and does not decide in a project that asks for signatures. In a project
that does not ask, their login is enough.

**A passkey (built).** A browser can sign with the fingerprint or the PIN of the
person's own computer or phone. The key never reaches the server. This is the way
to give a project manager a real signature, and it is part of stage 2.

It was tried on 2026-12-28, with the passkey that Chrome can simulate:

- The browser signs the same bytes as `ssh-keygen -Y sign` does. The result is an
  ordinary SSH signature, of the kind `sk-ecdsa-sha2-nistp256@openssh.com`.
- `ssh-keygen -Y verify` of OpenSSH 9.6 accepts it, with no network and with the
  signers file as it is. It refuses a changed text, and another person's name.

So a passkey is one more line in the signers file, and every clone can check it.

What is built (`app/passkey.go`, `web/src/passkey.ts`):

- **To make one,** a person presses "Make a passkey" in Settings › Keys. The page
  gives a line, that is public, and the person sends it to a developer. The
  developer lists it with "Add someone's key", as a change to the repository. The
  server is never the one who says whose a passkey is.
- **To decide,** the person does as before. The server prepares the write, writes
  nothing, and answers what is to be signed. The browser asks its person, and
  sends the request again with the signature. The server checks it, and writes
  exactly what was signed. A comment does not ask.
- **A passkey belongs to one web address.** When the server moves, each person makes
  a new one. What the old one signed stays good.

What is open: a real phone, a real Mac and Windows, and the `ssh-keygen` that a Mac
has. And a limit: the person sees the decision on a page that the server gives. Who
controls the server can show one thing and have another one signed.

## The hosted Library

**Built** (`hosted/`, `surface/http/library.go`, `web/src/hosted/`): `git board
library` serves the boards of organizations, or GitLab groups, to many people.
The chart does it with `library.organizations`.

- **Its projects.** The server asks the forge every 10 minutes which repositories
  the organizations have, and clones those that have a board. A project that is
  archived or gone is not shown any more; its clone stays on the disk.
- **Who sees what.** One login at the forge is for all. The server asks what each
  person may do in each project, with that person's own login, and holds the
  answer for 5 minutes. A project that a person may not see and one that does not
  exist give the same answer.
- **The page in front** has the boards that a person may see, what waits for them,
  what is new for them, and a search in all of these. Each board is at
  `/r/<its path>/`. When asked, it shows the projects without a board too. Who pushes
  to one can start its board: that person is the first thing on it.
- **Who only writes texts has a pace.** In a public project that is everyone with an
  account at the forge: 30 writes at once, then 6 a minute. With `--members-only` they
  read, and write nothing.
- **To and from the forge.** What a person writes is pushed after 2 seconds. What is
  new comes within a minute in a project that someone looked at in the last
  15 minutes, and within 10 minutes in the others. A new repository with a board shows within a minute while
  someone looks at the page, and else within 10. A project whose changes did not
  get there says so, and the server tries again each minute.
- **Settings stay inside their project.** The server's login is for all projects, so
  a board there asks one forge only: its own project's. What `[forges]` says of
  another one is ignored. A symbolic link in a repository is not followed.
- **What it does not do.** It opens no program, runs no check, cuts no release and
  merges nothing. Its releases are the tags and their records, to read: what the settings
  name, a registry or a repository of overlays, is not asked. It does not show
  deployments, or the sync. Security
  findings that are kept in a clone are not shown.
- The server writes with its own account. Each change names the person who made it.

**Not built:** a webhook, so that what is new comes at once. The theme by login: it
stays in the browser. The server moves the issues that are in git. It does not
copy them to the issues of GitLab or GitHub, or back: that sync runs in a clone.

**Measured** on 2026-12-28 with 60 boards of 200 issues, on 4 processors: 9 seconds
from nothing to all boards, 0.15 seconds for the page in front, and 550 MB of memory
for the server and its git processes. **Not tried:** a real GitLab or GitHub, and a
real cluster.

## When things go wrong

| What happens | What you see |
|---|---|
| No network on your computer | Nothing changes. What you did is sent later |
| The server is down | Developers go on. People without a clone wait |
| The forge is down | Developers go on. The hosted page closes after some minutes, as nobody can say who may read it |
| Two people change two fields | Both stay |
| Two people change the same field, or the text | One order for all clones. The other change stays in the history |
| One approves, one asks for changes, at the same time | Both stay. The request for changes holds until it is taken back |
| A person leaves | The forge closes the login. The signers file gets an end date |
| The server's disk is lost | It clones again. What it had not sent is lost: some seconds of writing |

## Forgejo

**We deploy a git server, and never write one.** Forgejo is an option of the
chart, for labs that share no forge. It is off by default: a lab with GitLab or
GitHub keeps it.

- Forgejo stores the code, the accounts and the rights. Its own issues are off,
  so an issue has one place. There, a person who sees no code sees no issues either.
- git-board sets it up by itself, at each start: it makes the organizations, and an
  account of its own in a team of each. That account is no administrator. Its token is
  new each time, and in memory alone.
- The third connector, beside GitHub and GitLab, is **built** (`forge/forgejo`). It
  serves Gitea too. It was tried on 2026-12-28 with a real Forgejo 15 and a real
  Gitea 28: the issues, comments, labels, assignees, pull requests, releases, the
  login, and a push of `refs/board/*`. A sync and the hosted Library were tried with
  the Forgejo.
- Pull requests and the merge stay Forgejo's, as they are GitHub's and GitLab's
  today.

## The desktop app

The same program and the same page, in a window. It adds an icon, notifications,
and a start with the computer. It has no feature that the browser page lacks.

**Built** (`git board home install`, `home/desktop.go`), for Linux and macOS. The window is
one of a browser that is there already, opened without its bars. So there is no
second program to build for each system, to sign and to update. The price: without
Chrome, Edge or another of their family, the page is a tab. Tried on Linux, with a real
window on a virtual screen. Not yet tried on a Mac.

## Pocket, on a phone

**A trial** ([the guide](../guide/pocket.md)). A page of files alone, on GitHub Pages:
the issues of all your organisations on GitHub and GitLab, kept on the phone, to read and
write with no network. It speaks to their issues with your token. It has no clone and no server,
and does not know git-board's own records: approvals, the cycle, findings. A clone's
sync carries what it wrote to the board, as it does for anyone who writes on the forge.

It is a second program that writes issues, so it must earn its place: it stays if it
replaces GitHub's own app for the person who tries it.

## What we do not build

- a git server
- accounts and passwords
- a second list of who can read what
- a feature that only the desktop app has
- a replacement for the forge's CI
- a way for two git-boards to speak without git

A proposal that needs one of these needs a change of this page first.

## The stages

Each one is useful alone. We can stop after any of them.

**Stage 1. You and your agents.** Built. It needs use on real computers, and
fixes.

**Stage 2. Your lab,** with the forge that it has.

1. Teams: a role can be several people. **Built.**
2. Signed changes, and a key for each agent. **Built** (`domain/sign`,
   `app/signing.go`, Settings › Keys, `git board keys`).
3. Passkeys: a person without an SSH key signs in the browser. **Built.**
4. The login at the forge gives the name, and the rights. **Built** for GitLab and
   GitHub.
5. The hosted Library. **Built.**

*Done when:*

- [x] A role that names a team takes the decision of any one of its people.
- [x] With `required = true`, an approval that another person wrote in Alice's name
  does not count, and the page says why.
- [x] Without a key, nobody is asked for one, and all works as today.
- [x] An older git-board reads a board with signatures, and shows the same issues.
- [x] An agent's decision never passes for its person's when it uses its own key.
- [x] A person without a clone logs in, sees the projects that the forge lets
  them see and no other, and writes an issue and a comment.
- [x] That person approves with a passkey, a clone checks the signature offline, and
  the server never had the key.
- [x] A person whom the forge removes sees nothing some minutes later.
- [ ] A developer with no network does all that they do today.

**Stage 3. Several labs.**

1. The Forgejo connector. **Built.**
2. Forgejo as an option of the chart. **Built** (`forgejo.enabled`,
   `helm/templates/forgejo.yaml`, `git board library prepare`).
3. The desktop app. **Built.**

*Done when:*

- [x] One Helm install gives a login, a repository and its board to two labs that
  share no forge. Tried on 2026-12-28 on a small cluster (k3s), with a real Forgejo
  and a real browser.
- [ ] The same clone moves from GitLab to Forgejo with its issues, and loses
  none. Tried with a plain git server in the place of GitLab.

## To test before we rely on it

- **Passkeys on real devices.** The trial used a simulated one. A passkey also
  belongs to one web address: when the server moves, people make a new one.
- **The time of a signature.** Measured on 2026-12-28, on Linux with a key in a
  file: a comment takes about 8 ms more, and `git board show` 6 ms more, with a
  signature or without. A sync signs nothing. A key in an agent, on a Mac or on a
  security key was not measured.
- **The login at a real forge.** Tried with a real Forgejo and a real Gitea, by a
  program that acts as a browser. Not yet tried with a real GitLab, a real GitHub, or Keycloak behind them.
- **The people who can see issues and no code.** [GitLab's Guest
  role](https://docs.gitlab.com/user/permissions) is that, in a private project.
  GitHub has no such role. A team on Forgejo can have it, where the Forgejo's own issues are on. That was not
  tried.
- **Many boards in one server.** Measured with 60. Some hundreds were not tried.

## Decisions

Taken on 2026-12-28.

| | Question | Decided |
|---|---|---|
| 1 | Where does a person log in? | At the forge, with Keycloak or another behind it. Else we need our own list of rights |
| 2 | Where are teams written? | In the repository |
| 3 | What is signed? | Every change, like signed commits. A setting limits it to decisions |
| 4 | Must a project use signatures? | No. It asks for them with one line |
| 5 | Does the server sign for people without a key? | No. Secure first. They sign with a passkey |
| 6 | Can a person who sees no code read the board? | Yes, the issues without the changes |
| 7 | Which git server does the chart offer? | Forgejo, at stage 3. A non-profit runs it. The connector should serve Gitea too |

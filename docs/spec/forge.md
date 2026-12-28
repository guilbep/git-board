# A forge in your clone

**Status: proposed on 2026-12-28.** This page says where git-board goes. Each
part says what is built today. The rest is a proposal. Nothing here is decided until the
[questions](#questions-to-decide) at the end have an answer.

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

The hosted page is for people who do not use git. They read issues, write them,
comment, and give the approvals that their role has.

## Three questions, three places

Rights are three questions. Each has one place that answers it, and no copy.

| Question | Who answers | Built |
|---|---|---|
| Who are you? | your SSH key on your computer, the forge's login on a server | in part |
| What can you read and write? | the forge | on your computer, yes |
| What can you decide? | the repository, in `.git-board.toml` | for one person a role |

### Who are you

**On your computer** nobody logs in. Your changes carry your name, and your
decisions carry your [signature](#signed-decisions).

**On a server** you log in through the forge. GitLab and Forgejo can each do
that, and can ask Keycloak or another provider in their turn. So a lab keeps its
one login, and git-board never sees a password.

```
 you ──▶ the hosted page ──▶ GitLab or Forgejo ──▶ Keycloak
```

The login gives your name on the board. Today a person who logs in picks a name
among the board's people, and could pick another's. That stops: an account of the
forge is one person of the board, by the account that this person already has
there.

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

A role goes beside this: a project manager who sees no code still signs off, when
the repository gives them that role.

The answer is kept for some minutes in memory and never on the disk. When the
forge still does not answer after that, the page closes, and says why.

### What can you decide

A role says who approves a plan, reviews, or signs off. It is in the repository,
so it works offline and has a history. The rule comes from the main branch, never
from the branch that it judges.

Today a role is one login. It becomes a login or a team:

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
- A team with the name of a person is refused when the file is saved.
- Teams are lists in the file. They are not read from the forge or Keycloak,
  which do not answer offline. A command can fill a list from a group of the
  forge, and you see the change before you keep it.

## Signed decisions

**The problem.** Results of checks and the files of a release are signed today.
Approvals are not. A person who can push the board can write "approved by
Alice", and the forge does not stop them: no forge protects `refs/board/*`.

**What is signed.** Decisions, and not every comment:

- the approval of a description, of a plan, and of a review;
- a sign-off;
- a request for changes, and the end of one;
- the risk that a person sets;
- on a security finding: accepted, or confirmed as fixed.

**What the signature covers.** The issue, the decision, the exact text or commit
that it is about, the role, the person and the time. So a signature can't be moved
to another issue, or to a text that changed since.

**How.** With `ssh-keygen -Y sign`, as [proof notes](proof.md) do, in a namespace
of its own. The signature is in the operation, as a field that an older git-board
ignores. It is the same in git, PostgreSQL and Markdown. The keys are in the
signers file that checks already use, read from the main branch.

**What a reader does:**

| The decision has | The page says | It counts |
|---|---|---|
| a good signature of a person who has the role | signed by Alice | yes |
| no signature | not signed | until the project asks for signatures |
| a bad signature, or a key that is not listed | not valid, and why | no |

- A project asks with `signed = true` in `[cycle]`. Without it, nothing changes
  for one person who works alone.
- A signed decision is taken back only by a signed one. A plain delete does not
  hide it.
- The status of an issue is not a decision. When it is past a step that has no
  valid decision, the page says so.
- A person who leaves keeps their line in the signers file with an end date
  (`valid-before`). Their old decisions stay valid.

### Agents

An agent has a key of its own, listed as its own line, `coder@alice`. The page
then says "signed by the agent coder of Alice", and an agent's key never counts
where a person has to decide.

This has a limit, and the page must not hide it: **an agent that runs in your
account can use your key.** A key that asks for a touch, on a security key or in
a password manager, closes that. git-board recommends one, and does not ask for
it.

### People without a key

The server has a key, and signs for them: "signed by board.example.com for
Claire". The project says for which roles it accepts this:

```toml
[cycle]
signed = true
server-signs = ["pm"]   # the server can sign for these roles, and no other
```

So a server that is broken into can write a project manager's decision, and not a
reviewer's.

## The hosted Library

**Built today:** the chart serves the board of one repository. The Library, with
all repositories, works for one person on their own computer.

**To build:** the Library on a server, for many people.

- The chart names the organizations. The server makes its own clones of them, and
  shows each person those that they can see.
- One program serves all of them.
- What a person writes is sent to the forge within seconds. What is new comes
  within a minute, or at once with a webhook.
- "Waits for you", what you have read, and your theme are yours, by your login.
- It never opens a program, runs a check, or cuts a release. Those stay on a
  person's computer. Security findings that are kept in a clone are not shown.
- The server writes with its own account. Each change names the person who made
  it.

## When things go wrong

| What happens | What you see |
|---|---|
| No network on your computer | Nothing changes. What you did is sent later |
| The server is down | Developers go on. People without a clone wait |
| The forge is down | Developers go on. The hosted page closes after some minutes, as nobody can say who may read it |
| Two people change two fields | Both stay |
| Two people change the same field, or the text | One order for all clones. The other change stays in the history |
| One approves, one asks for changes, at the same time | Both stay. Proposed: the request for changes holds until it is taken back |
| A person leaves | The forge closes the login. The signers file gets an end date |
| The server's disk is lost | It clones again. What it had not sent is lost: some seconds of writing |

## Forgejo

**We deploy a git server, and never write one.** Forgejo is an option of the
chart, for labs that share no forge. It is off by default: a lab with GitLab or
GitHub keeps it.

- Forgejo stores the code, the accounts and the rights. Its own issues are off,
  so an issue has one place.
- git-board gets a third connector, beside GitHub and GitLab. Gitea has almost
  the same API, so the same one should serve it. That is to be tested.
- Pull requests and the merge stay Forgejo's, as they are GitHub's and GitLab's
  today.

## The desktop app

The same program and the same page, in a window. It adds an icon, notifications,
and a start with the computer. It has no feature that the browser page lacks.
Nothing waits for it, so it comes last.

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

1. Teams: a role can be several people.
2. Signed decisions, and a key for each agent.
3. The login at the forge gives the name, and the rights.
4. The hosted Library.

*Done when:*

- [ ] A role that names a team takes the decision of any one of its people.
- [ ] With `signed = true`, an approval that another person wrote in Alice's name
  does not count, and the page says why.
- [ ] An agent's decision never passes for its person's when it uses its own key.
- [ ] A person without a clone logs in, sees the projects that the forge lets
  them see and no other, and signs off an issue.
- [ ] A person whom the forge removes sees nothing some minutes later.
- [ ] A developer with no network does all that they do today.

**Stage 3. Several labs.**

1. The Forgejo connector.
2. Forgejo as an option of the chart.
3. The desktop app.

*Done when:*

- [ ] One Helm install gives a login, a repository and its board to two labs that
  share no forge.
- [ ] The same clone moves from GitLab to Forgejo with its issues, and loses
  none.

## To test before we rely on it

- **The board on Forgejo.** It should take a push of `refs/board/*`, as any git
  server does. Not tested.
- **What a login token can do.** The [documents of
  Forgejo](https://forgejo.org/docs/latest/user/authentication/oauth2-provider/)
  say that such a token can do all that the person can. The server would
  then hold strong tokens: they stay in memory, and git-board only reads with them.
- **The people who can see issues and no code.** [GitLab's Guest
  role](https://docs.gitlab.com/user/permissions) is that. How Forgejo and GitHub
  say it is to be looked up.
- **Many boards in one server.** Its memory and its speed with some hundreds of
  repositories are not measured.

## Questions to decide

| | Question | Proposed |
|---|---|---|
| 1 | Does a person log in at the forge, or at Keycloak directly? | At the forge, with Keycloak behind it. Else we need our own list of rights |
| 2 | Are teams written in the repository, or read from the forge? | In the repository |
| 3 | Do we sign decisions, or every change? | Decisions. Every change would ask for a key at each comment |
| 4 | Must a project use signatures? | No. It asks for them with one line |
| 5 | Can the server sign for people without a key? | Yes, for the roles that the project names |
| 6 | Can a person who sees no code read the board? | Yes, the issues without the changes |
| 7 | Forgejo or Gitea? | Forgejo, as a non-profit runs it. The connector should serve both |

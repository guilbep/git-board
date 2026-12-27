# ADR 0026: Home reads many repositories, and changes none of yours

- Status: accepted
- Date: 2026-12-27
- Plan: [257-home](../plans/257-home.md). Guide: [Home](../guide/home.md),
  [the tokens it needs](../guide/forges.md#what-home-needs). Where it
  writes: [Where a value lives](../spec/places.md#what-home-writes).

## Context

`git board home` shows what waits in all the repositories of a folder. The
folder can hold hundreds of clones. Some come from other people, some have
work that is nowhere else, and some are being used by an agent at that
moment. A page that opens by itself, again and again, must be safe on all of
them.

Home can also show a whole organization. For that it asks a forge with the
person's login, and makes folders with names that other people chose.

## Decision

### 1. Home never changes a clone that a person made, unless they ask it for that one

It changes no file of the clone, and nothing in its `.git`. It runs no hook
and no program that the clone's config names. Home closes this for its whole
process before it reads the first clone (`app.SealGit`).

- What is new on the forge for the board of a clone goes into a copy in home's
  cache. The row says that the clone does not have it.
- Opening a board and "Get the code" are acts of the person. They run with
  the person's own environment. The page says before what opening does.

A person can open a checkout from home with a program of their own: an editor,
a terminal, a file manager. Home starts only programs that it has in a list
(`home/programs.go`), on a checkout that it found. A page names one, and never
sends a command. What the program does then is the person's.

The person can also ask home to change what code is here: get a repository,
make a worktree, remove a worktree or a clone's code. Each is one act on one
thing that they named, and the page says before what it does.

- Home removes a clone only when all of it is somewhere else too. It asks origin
  for its refs, now, and fetches the commits that it lacks to compare, without
  moving a ref. A commit, a tag, a stash, a file that is not committed, a change
  of the board that was not sent, a worktree or an open board stops it. So does
  an origin that does not answer. There is no way to say "remove it anyway".
- The files that git ignores are in no commit. The page lists them before.
- The folder is renamed first and looked at again under that name. What came
  since the first look brings it back.
- A worktree is removed with git's own command, never with `--force`. Its branch
  stays.
- A repository's own tool, such as wtx, runs in the person's terminal, with its
  command shown before.

The commands that start, install, build and test a repository come from its own
files. Home shows each one, and runs it in the person's terminal when they press
it. A request names a command by an id made of its text, so one that changed
since the person read it does not run.

### 2. It works from the disk, and asks a forge only to read, but for a fork

Every list, issue and search comes from the disk. A forge is asked only for
the organizations that the person added, with a refresh, and to add one or get
code.

- Home sends `GET` requests, and git's fetch. It writes one thing on a forge: a
  fork, in the person's own account, when they ask for that one. The page says
  before where it goes, and that it writes there.
- What is read in home stays unread on the forge.
- The page refreshes every 15 minutes while it is seen. A switch turns that
  off. Nothing runs after home stops.

### 3. A login goes to its own host

The login is found as in
[ADR 0010](0010-tokens-from-env-or-git-credential-helper.md), section 1. Home
gives it to git in the environment of that one process: not in an argument, an
address or a file. No redirect is followed, and no address that a forge
answers is opened: home makes each address from the host that the person
named.

### 4. Home writes in a folder only while it is all home's

Home makes a folder for a repository that is not cloned: a real git repository
with its `origin`, and no code. It knows its folders from its own list, not
from a mark inside them.

- **What home does not know is the person's.** Code, a file, a changed
  setting, a ref that is not the board's: with one of these, home writes there
  no more.
- **What was not sent is kept.** A folder whose board has a change to send still
  gets what is new, and loses nothing.
- **`home rm` says first what it deletes and what stays.** It looks at a folder,
  takes it aside, and looks again. It names each folder that stays.
- **A name from a forge is a path only when it is safe.** Else the repository is
  listed without a folder, with the reason.

### 5. A repository is its id on the forge, not its name

A name can be given to another repository. A folder belongs to the id that it
was made for, and a clone to the id that home read for it before. When home is
not sure, it fetches nothing and says so.

### 6. One bad repository or forge hides nothing

A repository that can't be read is a row with the reason. A forge that does
not answer leaves what was read before, with its age. A list that comes in part
is not used, so no repository disappears because of it.

### 7. Unread is never lost

A read mark names the events that were shown, not a time. When home is not sure
that something was read, it shows it again. One exception: an item of a forge's
own list on an issue that you read, dated less than a minute after the last
event that was shown, counts as read.

## Consequences

Good:

- A person can run home over a folder with unsaved work.
- Home works without a network, and without a login for what is cloned.
- The cache can be deleted. Git and the forges have what it held.

Bad:

- A row can be older than the forge. The page gives the time of the last
  refresh.
- An item that was read on the forge can still show in home, and one that was
  read in home stays unread on the forge.
- The texts of an organization's issues are on the computer, private ones
  too, for the person's account alone. A lost access deletes nothing that was
  read.
- A clone with a name that was used again on the forge may need a `git remote
  set-url` by hand.

What stays open:

- A program that has a folder of home's open can write in its `.git` in the
  moment before `home rm` deletes it. That is lost.
- A commit that no ref names is not seen by `home rm`.
- A board that home opens has no login, as
  [ADR 0010](0010-tokens-from-env-or-git-credential-helper.md), section 2 says.

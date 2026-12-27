---
issue: "#257"
status: accepted
summary: On Linux and macOS, a board on localhost answers only the user who started it, and root. The server asks the system who made each connection, so there is no code, cookie or session.
---

# A board answers only the person who started it

`git board home` answers its own person only, by a code, a cookie and a key. A
board answers every user of the computer. This plan closes the board too, in
another way.

## The choice

**The server asks the system which user made a connection.** Linux lists each
connection of the computer with its user in `/proc/net/tcp`. The board answers
its own user and root, and refuses the others with a 403.

A door like home's would cost much more. A board is used by many programs and
tabs, and the event stream and the pictures can't send a key in a header.

| Caller | With a door like home's | With the user check |
|---|---|---|
| The page, in any number of tabs and browsers | one browser only | works |
| A bookmark, or a link to an issue | signed out in a new browser | works |
| `git board`, `git board show`, `reset`, and home opening a board | must read a secret | works |
| An older git-board that looks for the board that runs | starts a second one | works |
| `contrib/board-agents`, and scripts of the same user | a release of their own | works |
| A proxy that runs as another user | refused | refused: `--any-user` |

## The design

- **On localhost, on at once.** A person alone on a computer sees no change.
- **`--addr` beyond this computer is not checked,** for its own users either. The
  warning at the start says so. A sign-in for several people is another project.
- **`git board serve --any-user` turns it off.** It is a flag only: a
  repository's file must not be able to open your board.
- **The rule is strict.** The connection must be live and of a socket that a
  program still holds: Linux lists one that its program closed as root's. So a
  program that closes its side before it reads the answer is refused, the user's
  own too. No browser does that, nor curl.
- **It is asked once for a connection,** with its first request, and holds for all
  that follow on it, the event stream too. The user is the one who opened the
  connection, whoever holds it later.
- **If the system can't tell,** the board starts as today and warns once. The
  server tries the check on a connection of its own first. After that, a
  connection that it can't find is refused.
- **On a Mac** the same question goes to the kernel's table of connections,
  `net.inet.tcp.pcblist_n`, which `netstat` reads without rights. Apple's sources
  give its layout, and promise nothing: with another length than theirs the
  answer is "can't tell". A Mac lists the user of a closed connection, or none,
  and says 0 where it knows no user: such a row is no answer. **It waits for its
  proof** on a real Mac, by the job `own-user`.
- **On Windows** it is as today, and the guide says so.
- **A clone that two users share:** each gets a board of their own. The second
  leaves `server.json` to the first, or can't write it, and says that the next
  `git board` starts another. `git board reset` still sees the first.

## Cases

| Case | What happens |
|---|---|
| An IPv4 connection of an IPv6 socket | found: it is in the other list |
| `ssh -L`, or a proxy of the same user | works. Who reaches it counts as that user |
| Root in a container, or a user namespace | its own user and its root get in. Users it has no number for are refused |
| A container where this user itself has no number | can't tell itself from the others: as today, with the warning |
| `/proc` mounted with `hidepid` | works. Without `/proc/net`: as today, with the warning |
| WSL | as today, with the warning. Depending on its network mode, Windows' programs are not in the list, and the person's own browser is one |
| Started with `sudo` | answers root alone, and says so. A board of root runs commands as root, so it must not take another user's word |

## What another user can still do

- Read the repository's files, if its folder is open to them. The board is in
  `.git`.
- Take the board's port while it is stopped, and show a page of their own there.
- Go through a program that you run and that they reach.
- Be root, or use the same account as you.

## Steps, one pull request each

1. The dev server's address counts only in development.
2. **The user check on Linux and macOS,** this one.
3. Home uses the check where the system has it, and drops its code, cookie and
   key there. It comes after a release with step 2 was used for some weeks.

## Tests

- Rows as Linux writes them: own, another, closed, half closed, not there, IPv6,
  and IPv4 of an IPv6 socket.
- A server with a replaced answer: a refusal on the page, the API, the events and
  the uploads, and one question for a connection.
- macOS's table: no length in it is trusted. A made-up table proves nothing
  more, so what a Mac answers is tested on a Mac only.
- A real server and the system's own answer, as this user, as root and as
  `nobody`: `.github/scripts/own-user.sh`, run by the job `own-user` on Linux and
  on macOS 15 and 26, when the code that asks changes. It is the only proof for
  the Mac.

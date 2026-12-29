---
type: Guide
title: Pocket
description: The issues of all your organisations, on GitHub and GitLab, on your phone, offline too.
tags: [guide, phone, offline]
---

# Pocket: your issues on a phone

**This is a trial.** Pocket is a page for a phone. It keeps the issues of your
organisations on GitHub and GitLab there, and you read and write them with no network.

Open <https://git-board.billowing-mouse-bd4f.workers.dev/>. The same page is at
<https://guilbep.github.io/git-board/app/>, without the login: there you paste a token.

## Start

1. Press **Make a token on GitHub**. Choose the organisation as the owner, the
   repositories, and **Issues, read and write**. For pull requests, add **Pull requests,
   read and write**, **Actions, read** and **Commit statuses, read**.
2. Paste the token in Pocket. It reads your open issues.
3. On an iPhone, press Share in Safari, then **Add to Home Screen**. Open it from
   there: that one has its own storage, so paste the token there, not in Safari.

A token like this is for one owner. For another organisation, make another token
and add it in Settings. An organisation can ask to approve such tokens first.

**For GitLab**, choose gitlab.epfl.ch or gitlab.com before you press **Make a token**. The
token needs the scope `api`. GitLab has no scope for issues alone, so this token can
change your code too: give it a near end date. It is for all your projects there. When
one of the forges does not answer, the others go on.

At gitlab.com you need no token: choose it and press **Log in at gitlab.com**. The login
renews itself. It allows the whole `api` too, so it can change your code. **Remove all
from this phone** ends it. gitlab.epfl.ch lets only its administrators register such a
page, so it needs a token for now.

## What it does

- **For you**: the open issues that are assigned to you, or that you opened, of
  every repository.
- **Pull requests**: the checks, the changes and the reviews, offline too. You approve,
  or ask for changes, when there is a network: a review is sent at once or not at all,
  and never for commits that you did not see. GitHub does not let you review a pull
  request that you opened.
- **Search** in all the issues on the phone.
- **Add** an issue or a comment, close an issue, open it again.
- **Change** a title, the labels and who does it. It sends what you changed alone, so
  what another person changed meanwhile stays. When the title is no longer the one
  you saw, Pocket shows theirs and asks.
- **Offline**: all of this works. What you write is kept on the phone and shows
  as **not sent**. It goes to GitHub once there is a network and the page is open.
- **Nothing twice**: when an answer is lost on the way, Pocket looks on GitHub for
  what you wrote before it sends it again.
- **Save a copy** writes what is not sent into a file.

If your board syncs with GitHub, the next `git board sync` brings it to the board.

## What it does not do yet

- show the cycle's steps, or sign its decisions. An approval of a pull request on
  GitHub does count in the cycle, where `main` asks for reviews and the project does
  not ask for signatures
- merge a pull request, or comment on one of its lines
- change the text of an issue or of a comment
- notifications
- Forgejo, or another GitLab: the page's rules name the hosts it may speak to
- ask for changes on a merge request of GitLab. A free GitLab keeps one assignee alone:
  the one you add last
- issues that were closed before the phone first read the repository

An issue that was moved or deleted on GitHub stays on the phone until you remove
all in Settings.

## Your token and your issues

- **They stay in your browser.** The page speaks to GitHub, gitlab.epfl.ch and gitlab.com only, and its
  security rules let it speak to nothing else.
- **On GitHub Pages, the address is shared.** Every page of `guilbep.github.io` can read what
  another one keeps in your browser. So give the token no more than the above,
  and a date when it ends. It never needs to write your code.
- **A phone can clear it.** iOS may delete what a page keeps. What is on GitHub is
  read again. What is not sent would be lost, so send it soon.

## Build it

`make docs pocket` writes it into `site/app/`. Each merge into `main` publishes it
with this site. The version is at the end of Settings. An open page shows a new version at
its next opening.

It runs on Cloudflare Workers too, and that build alone has the logins (`POCKET_LOGIN`):
a forge sends a person back only to the addresses registered there. The path is `/web`, the build command
`npm run pocket-cloudflare`, and the deploy command `npx wrangler deploy` reads
`web/wrangler.jsonc`. The project's name there and on Cloudflare must be the same.

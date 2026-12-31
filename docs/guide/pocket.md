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

1. Press **Log in at GitHub**, and allow it.
2. Press **Choose repositories**. GitHub asks for one account or organisation at a time:
   press it again in Settings for the next one. Pocket shows them all together. The
   owner of an organisation may have to accept it first.
3. On an iPhone, press Share in Safari, then **Add to Home Screen**. Open it from
   there: that one has its own storage, so log in there, not in Safari.

The login may read and write issues and pull requests, and read their checks. To merge a
pull request, it may write your code too. It renews itself; after 6 months without use, you log in again.

**For gitlab.com**, choose it and press **Log in at gitlab.com**. GitLab has no right for
issues alone, so this login allows its whole `api`: it can change your code too.

**With a token instead.** For a GitLab of your own, choose **Another GitLab**, write its
address, and paste a token with the scope `api`: give it a near end date. For GitHub, make a
fine-grained token with **Issues, read and write**, and for pull requests **Pull requests,
read and write**, **Actions, read** and **Commit statuses, read**. To release, **Actions, read and write**. To merge, it needs
**Contents, read and write** too, and can then change your code. A token like this is for
one owner: add another one for the next organisation.

You can have several logins, and log out of each in Settings. When one of the forges
does not answer, the others go on.

## What it does

At the bottom are three pages and a **+** for a new issue. **Now** says how much waits for
you.

- **Now**: what waits for you, by what there is to do. **Read**: your review is asked.
  **Merge**: your pull request is ready, or its checks failed. **Answer**: the last word in
  your issue is another person's. **Do**: it is assigned to you. Below, **Under way**: yours,
  and nothing waits for you. **New for you** is what changed there since you last looked, such as
  an issue that someone closed: a dot marks it, and the check marks all as read.
- **Filter**: a repository, labels and people, each with how many are left. The same filter
  holds on Now, the board and Search, until you take it off or close Pocket. **Keep on Now**
  puts it beside the pinned repositories, one press away. **By repository** shows Now one
  repository after the other.
- **Pin** a repository, in Search or on its page: it then stands at the top of Now, one press
  away, with how much waits for you there.
- **Icons**: a repository shows its own picture, with what it is for as a badge: a map, a web
  app, data and so on, as in `git board home`. Pocket guesses that from the topics, the name
  and the language. The picture is its favicon or logo, and needs the right to read the code.
- **Release** from a repository's page, where it has the workflow `.github/workflows/release.yml` on GitHub, which a
  person starts with a `version`. Pocket shows what came in since the last release and how the checks stand; choose
  the version, and slide. The workflow does the rest, and Pocket shows how far it is. It needs a network, and the
  right **Actions, read and write**. It releases the commit that you saw: where the branch moved, it asks you to look again.
- **Tick a box** in the text of an issue or a pull request: press it, or its words. Pocket reads the
  text again before it writes, and changes that box alone. If the line is gone meanwhile, it writes nothing and says so.
- **Swipe** a row to the left for **Later**: it comes back tomorrow at eight, or when something
  changes in it. Press **Another day** for tonight, Monday or in a month. This is kept on this
  phone alone. Swipe to the right for what the row says.
  **Hold** a row, or press its dots, for all one can do with it. **Select** there takes several
  rows: put them off, give them a label or close them, with one **Undo** for all.
- **Pull down** at the top of Now or of the board, or press the cloud, to read again. The ring
  shows how far the reading is, and ends with a check. Pocket reads by itself, too, when you
  open it. Reading again is cheap: where nothing changed, Pocket asks the same question as
  before, and GitHub does not count that one.
- **The icon** on the home screen says how much waits. An iPhone shows that once you allow
  notifications.
- **Undo** shows for some seconds after each of these. Nothing is sent before it is gone.
- **An issue** reads as a conversation. At the bottom you answer: write `@` and a letter or
  two to mention someone, or press a ready answer. The people of the conversation come
  first, then those of the repository.
- **A pull request**: its checks, its changes and its reviews, offline too. **Read** goes from
  file to file; press a line to write a note on it. **Approve** fills as you see the files.
  A review is sent at once or not at all, and never for commits that you did not see: when
  new ones come while you read, the page says so and shows them when you press. GitHub does
  not let you review a pull request that you opened.
- **Merge**: slide it to the end. Pressed, it asks first, and says how the checks and the
  reviews stand; it asks too when a check failed, when someone asked for changes, or when it
  has newer commits than you read. It merges the commit that you see, at once or not at
  all, your own and your agents' pull requests too. Where the branch has rules, such as a
  review or a check, it waits for them, for an administrator too. A pull request that
  changes a workflow of GitHub's Actions is merged on GitHub.
- **Repair**: when the checks of your pull request fail, it writes a comment to your agent,
  `@claude` unless you name another one in Settings. It works where an agent answers that
  name.
- **Board**: To do, Doing, Review, Done. A swipe moves an issue to the next step or the one
  before. The steps are the board's `status:` labels, so the next `git board sync` brings
  them to it. Done closes the issue. Pull requests are at Review, and move by their merge.
  A repository's page leads to its own board. Where no issue has a step yet, press **Start** on
  the first one.
- **Search** in all the issues on the phone, and in the repositories: by name, description,
  language or topic. When nothing fits, what you wrote becomes a new issue. With nothing
  written, it lists every repository, by owner or by kind.
- **Hide** a repository on its page: Pocket no longer reads it, and it shows nowhere but at the
  end of Search, where you bring it back. A notification of it still comes.
- **Faces**: people on GitHub show their picture, kept on the phone once seen. A GitLab shows
  its pictures to its own pages alone, so there you see a letter.
- **On a tablet** the list stays beside the issue.
- **Theme**, in Settings: the six of git-board, or as the phone.
- **Change** a title, the labels and who does it: press Labels or People. It sends what you
  changed alone, so what another person changed meanwhile stays. When the title is no
  longer the one you saw, Pocket shows theirs and asks.
- **Offline**: all of this works. What you write is kept on the phone and shows
  as **not sent**. It goes to GitHub once there is a network and the page is open.
- **Nothing twice**: when an answer is lost on the way, Pocket looks on GitHub for
  what you wrote before it sends it again.
- **Save a copy** writes what is not sent into a file.
- **Notifications**, for a login at GitHub: someone asks for your review, gives you an
  issue or a pull request, mentions you, comments on what is yours, approves it or asks
  for changes, or the checks of your pull request fail. Turn them on in Settings. On an
  iPhone they work from the home screen alone. What you do yourself, your agents with
  your account included, tells you nothing; failed checks do.

If your board syncs with GitHub, the next `git board sync` brings it to the board.

## What it does not do yet

- sign the decisions of the cycle. An approval of a pull request on
  GitHub does count in the cycle, where `main` asks for reviews and the project does
  not ask for signatures
- show the notes that others wrote on lines, merge once the checks pass, or use a merge
  queue. On GitLab, your own notes on lines go as one comment
- change the words of an issue or of a comment, or tick a box in a comment
- notifications of GitLab
- notifications for a team that is asked for a review: only for you by name
- Forgejo, or a GitLab that is not at the top of its address, such as `example.org/gitlab`
- ask for changes on a merge request of GitLab. A free GitLab keeps one assignee alone:
  the one you add last
- issues that were closed before the phone first read the repository

An issue that was moved or deleted on GitHub stays on the phone until you remove
all in Settings.

## The notifications' server

GitHub sends what happens in the chosen repositories to `/hook/github`, signed. The
server says it to the phones of the persons it is for, and only for a repository that
GitHub said they may read. It keeps, for each person: the GitHub name and number, the
numbers of those repositories, and the phones' addresses at Apple, Google or Mozilla. It
keeps no login and no issue. The message is sealed: only the phone can read it. A phone
that did not open Pocket for 30 days is forgotten.

To set it up, make a long random text, and give it to both sides:

1. On Cloudflare, as the secret `GITHUB_HOOK_SECRET`.
2. In the GitHub App: **Webhook, Active**, the URL `<Pocket's address>/hook/github`, that
   secret, and under **Permissions & events** these events: Check suite, Issue comment,
   Issues, Pull request, Pull request review.

## Your token and your issues

- **They stay in your browser.** The page speaks to GitHub, gitlab.com, the GitLabs
  you added and its own address only, and its security rules let it speak to nothing else. GitHub's
  login passes through the page's own small server, which does not keep it. What it does
  keep for the notifications is above.
- **On GitHub Pages, the address is shared.** Every page of `guilbep.github.io` can read what
  another one keeps in your browser. So give a token there a date when it ends,
  and not the right to write your code: merge from the first address.
- **A phone can clear it.** iOS may delete what a page keeps. What is on GitHub is
  read again. What is not sent would be lost, so send it soon.

## Build it

`make docs pocket` writes it into `site/app/`. Each merge into `main` publishes it
with this site. The version is at the end of Settings. An open page shows a new version at
its next opening.

It runs on Cloudflare Workers too, and that build alone has the logins (`POCKET_LOGIN`):
a forge sends a person back only to the addresses registered there. GitHub's login needs
its application's secret: a small server, `web/src/pocket/server`, passes the login on
and keeps nothing of it. The secret is in Cloudflare's settings alone, as `GITHUB_SECRET`. The path is `/web`, the build command
`npm run pocket-cloudflare`, and the deploy command `npx wrangler deploy` reads
`web/wrangler.jsonc`. The project's name there and on Cloudflare must be the same.

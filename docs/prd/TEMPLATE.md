# The PRD's title: what changes, in a few words

PRD, YYYY-MM-DD, issue GB-N. Say where it comes from: a discussion, a
review or a bug. Mark each decision the user took with **(user)**. Mark
each decision this document takes with **(call)**. A call is open to
change.

Copy this file to `docs/prd/<name>.md`, then fill in each section. If a
section has nothing to say, delete it. Keep Prior art.

## Why

The problem, as a user meets it. Say what fails today and for whom. If
you reproduced it, give the steps and what you saw.

## Decisions

| Question | Decision |
|---|---|
| A question this PRD settles | The answer, with **(user)** or **(call)** |

## Acceptance

1. A step a person or a test does, and what they see.
2. One line for each result that proves the work is done.

## Milestones

- **M1:** the first part that lands alone, and its tests.
- **M2:** the next part.

## Out of scope

What this PRD does not do, and where it goes instead.

## Left to the builder

The small choices that the builder takes, and the questions that do not
block the work.

## Prior art

Other tools and texts that solved this problem or a part of it. For each
one, give its name, a link, and what this PRD takes from it or leaves.
Read `docs/related-work.md` first. If you found nothing, say where you
looked.

- **The idea, in a few words**: the tool or the text (its address). What
  git-board takes from it.
- **Not it**: a tool that looks close but is not, and why.

## Constraints

The rules the work keeps: no new dependency, the speed budgets in
`docs/guide/performance.md`, a test before each fix, and the like.

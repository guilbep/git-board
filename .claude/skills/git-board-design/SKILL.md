---
name: git-board-design
description: The look and the words of git-board's new page. Read it before you add or change anything a person sees in web/, such as a page, a component, a colour, an icon or a text, and when you review such a change.
---

# git-board design

The Library (`web/src/library`) is built with this design, on a page of its own,
`web/library.html`. The board's pages (`web/src/pages`, `web/src/components`)
have it too, another way: they keep their own markup and the class names from
before, and `web/src/css/new.css` gives those the tokens and the shapes of this
design, under `<html data-design="new">`. The design from before is still there,
with `data-design="before"`: a person picks it in Settings, You.

- In the Library use the classes of `components.css`.
- On a board's page use the parts that are there (`epfl-btn`, `gb-tab`, `gb-tag`)
  and put what only the new design has in `new.css`. Never import
  `components.css` there: the two share names.

Files here:

- [themes.css](../../../web/src/design/themes.css): every colour, in six themes.
- [own.ts](../../../web/src/design/own.ts): the same colours, made of five, for a person's own
  theme and Omarchy's. A new colour token goes in both files.
- [tokens.css](../../../web/src/design/tokens.css): those, and space, radius, shadow, fonts.
- [new.css](../../../web/src/css/new.css): this design on the board's pages.
- [components.css](../../../web/src/design/components.css): the classes, all named `gb-`.
- [components.md](components.md): for each component, when to use it, its rules and its HTML.

Work in this order: find the component in `components.md`; take its HTML and
class names; use a token for every colour, space and radius; then check the page
in `lake`, `embers` and `chalk`, at 1440 and 390 pixels wide, and with the
keyboard only.

Before you say it is done, look for these:

- something warm where no person has to act;
- a colour written as a number in a component;
- a state shown by colour alone;
- a button that can lose work;
- a word that is not in the list below.

git-board starts from all your repositories, not from one board. For each repository a person chooses how much of it is on this computer: **Listed**, **Issues** or **Code**. They work with several agents, in worktrees, often offline. The design has one job: show at a glance what waits for a person, and let everything else be calm.

## Three rules

1. **Cool is at rest, warm needs you.** `warm`, `on-warm` and `warm-bg` appear only where a person must act: review, answer, accept, repair, or confirm that something is removed. An agent at work, a chosen filter, a link and the main action are `cool`. If nothing waits, a page has no warm at all. This holds in every theme.
2. **Work is never lost by a click.** What removes something checks first, names what is not sent, and leads there. There is no “do it anyway”.
3. **Say it, then colour it.** Each state has a word. Colour and icon come on top.

## Words

- Short, plain words, in sentence case. “Get code”, “Keep it”, “Nothing waits for you.”
- A button says what happens. A title says what the page is, or the question itself.
- Speak to the person as “you”. An agent is “the agent on 31-legend”, never “I”.
- Say what stays before what goes: “Its issues stay on this computer.”
- Errors say what to do next: “Write the command to run, such as make vet.”
- The same word everywhere: Listed, Issues, Code; Open, Get code, Remove the code; not sent. Do not write “unpushed”, “clone” or “sync” on a button.
- No emoji, no exclamation marks, no arrows as text.

## Colour

- Set `data-theme` on the root: `lake` (default), `lake-night`, `brick`, `embers`, `fir`, `chalk`. Without a choice, follow the computer: `lake` or `lake-night`.
- Text is `ink` on `bg`, `panel`, `cool-bg` and `warm-bg`; second text is `dim`, on `bg` and `panel` only.
- One deep surface, `rail`: the navigation, and the question of an agent. Nowhere else.
- `line` only divides. Where the border is what shows a control, use `edge`.
- The colours of a kind (`kind-map-bg`, `kind-map-ink` and so on) belong to KindTile alone. They never mean a state.
- Focus is a solid 2px ring in `ink`, 2px away; on `rail` in `rail-ink`. It is never warm.
- Charts: one series in `cool`, what it is compared with in `edge`. Every value is also there as text.
- No red against green anywhere, the diff included.

A theme is one small file. A person can copy one and change it. The page then checks that `ink`, `dim`, `cool` and `warm` keep 4.5 to 1 on their grounds, and says which one does not.

## Type

- `Hanken Grotesk` for all words, `JetBrains Mono` only for what a machine reads: branches, paths, commands, issue numbers.
- One `title` on a page. Then `section`, `name`, `body`. Nothing under 13px.
- Both fonts are served by the app itself, as the page must work offline. Never load them from a font service.

## Space and shape

- Use the steps `space-1` to `space-6`. Rows are close to each other (2px) and separated by a ground on hover, not by boxes.
- Boxes only for what one can pick up or decide on: a card, a dialog, a note. Never a box in a box in a box.
- Everything one can press is at least 44px high; a chip is 36px with 8px around it.
- Only a menu and a dialog have a shadow.
- Nothing moves by itself. A change may fade in 120ms, and not at all with reduced motion.

## The page

- Wide: `rail` at the left (216 to 236px), the list in the middle, the chosen thing in a side panel at the right. Inside a repository: its name and the open buttons, then Tabs, then the content over the full width.
- Under 700px it is one column: the rail on top, a row without its LevelBar, the side panel as its own page.
- A page works with 10 repositories and with 300.
- Everything on the page is also a command. A page never explains a command it could run.

## Icons

Line icons on a 24 by 24 grid, drawn as one path, in the colour of the text: see Icon for each path. A repository shows its own favicon when it has one, with its kind as a badge. The mark of git-board is `web/public/git-board.svg` in its repository; do not redraw it.

## Building with it

The app is Vue. The components here are plain HTML with classes from `components.css`, so a Vue component gives the same markup and the same class names. Read the rules of a component before you use it, and take a new one only when none fits.

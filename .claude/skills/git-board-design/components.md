# Components

Each one has its rules, then its HTML. In the HTML, `ICON` stands for an inline
`svg` with the class `gb-i`, with a path from the table under Icon.

## Act

### Button

Starts one action. The words are the action itself: “Get code”, not “OK”.
- `data-tone="main"`: the one usual action of a view. At most one in each region.
- `data-tone="needs"`: the action that ends a wait: Review, Answer, Accept, Remove. Only where a person is really waited for.
- No tone: everything else.
- You provide the text and, if it helps, one icon before it. An icon alone needs an `aria-label`.

```html
<div style="display:flex;flex-wrap:wrap;gap:12px;align-items:center"><button class="gb-btn" data-tone="main">ICONOpen in the editor</button>
<button class="gb-btn" data-tone="needs">Review</button>
<button class="gb-btn">Get code</button>
<button class="gb-btn" data-size="small">Read again</button>
<button class="gb-btn" disabled>Sending</button></div>
```

### OpenButton

Opens a repository or a worktree in a program on this computer. The large part opens the person's usual choice; the arrow shows the others.
- It opens the worktree used last. Name it in the button when it is not the main one.
- Keep the order and the keys: Editor E, Terminal T, Files F, Board B, Agent A, forge G. They are the same everywhere, also in the launcher.
- Without code here, show “Get code” in its place.

```html
<div style="width:300px;display:grid;gap:6px"><div class="gb-split"><button class="gb-btn" data-tone="main">ICONOpen in the editor</button>
<button class="gb-btn" aria-label="Other ways to open" aria-expanded="true">ICON</button></div>
<div class="gb-menu"><button>ICON<span>Editor</span>
<kbd class="gb-mono gb-dim">E</kbd></button>
<button>ICON<span>Terminal</span>
<kbd class="gb-mono gb-dim">T</kbd></button>
<button>ICON<span>Files</span>
<kbd class="gb-mono gb-dim">F</kbd></button>
<button>ICON<span>Board</span>
<kbd class="gb-mono gb-dim">B</kbd></button>
<button>ICON<span>Agent</span>
<kbd class="gb-mono gb-dim">A</kbd></button>
<button>ICON<span>On GitHub</span>
<kbd class="gb-mono gb-dim">G</kbd></button></div></div>
```

### FilterChip

Turns one filter on or off. The number is what is left if you press it, with the other filters counted in.
- Use `aria-pressed`. Pressed is cool: a filter is a choice, it does not wait for anyone.
- Hide a chip that would leave nothing, unless it is pressed.

```html
<div style="display:flex;flex-wrap:wrap;gap:12px;align-items:center"><button class="gb-chip" aria-pressed="true">Docker Compose <small>3</small></button>
<button class="gb-chip" aria-pressed="false">PostgreSQL <small>2</small></button>
<button class="gb-chip" aria-pressed="false">Python <small>3</small></button></div>
```

### SearchField

One box to find things. It matches the name, the organization, the kind, the language and the stack, word by word.
- The placeholder shows a real example with two words.
- In the library it filters while you type. On Ctrl K the same box is the launcher, and it also finds worktrees and actions.

```html
<label class="gb-search">ICON<input type="search" aria-label="Filter the library" placeholder="Name, language, tool: try python compose"></label>
```

## Marks

### KindTile

The face of a repository. Use its own favicon when it has one, with the kind as a small badge; else the glyph of its kind.
- Set `data-kind` on the tile: map, form, web, database, data, cli, library, infra or docs. It sets both colours.
- With a favicon: an `img` with empty `alt` in the tile, and `<span class="gb-badge" data-kind="map">` with the glyph.
- 44px in rows, 60px (`data-size="lg"`) at the top of a page.
- The colour of a kind means only the kind. Never use it for a state.

```html
<div style="display:flex;flex-wrap:wrap;gap:12px;align-items:center"><span class="gb-tile" data-kind="map">ICON</span>
<span class="gb-tile" data-kind="form">ICON</span>
<span class="gb-tile" data-kind="web">ICON</span>
<span class="gb-tile" data-kind="database">ICON</span>
<span class="gb-tile" data-kind="data">ICON</span>
<span class="gb-tile" data-kind="cli">ICON</span>
<span class="gb-tile" data-kind="library">ICON</span>
<span class="gb-tile" data-kind="infra">ICON</span>
<span class="gb-tile" data-kind="docs">ICON</span>
<span class="gb-tile" data-kind="map" data-size="lg">ICON</span></div>
```

### NeedPill

Says that a person is waited for, and how much. The only pill there is.
- Put it right after the name. Show nothing at zero.
- Never use it for news, a status or “new”.

```html
<div style="display:flex;flex-wrap:wrap;gap:12px;align-items:center"><span class="gb-pill">2 wait</span>
<span class="gb-pill">Your review</span></div>
```

### Tag

A fact about a repository or an issue: its stack, a label. It is quiet and not a button; to filter, use FilterChip.
- Six at most, then “and 4 more”.

```html
<div style="display:flex;flex-wrap:wrap;gap:12px;align-items:center"><span class="gb-tag">Vue</span>
<span class="gb-tag">MapLibre</span>
<span class="gb-tag">Docker Compose</span></div>
```

### LevelBar

Shows in a row how much of a repository is on this computer: Listed, Issues or Code.
- Always with its word: the bars alone are not enough.
- Set `data-level`. It is hidden under 700px, where the button (“Open” or “Get code”) already says it.

```html
<div style="display:flex;flex-wrap:wrap;gap:12px;align-items:center"><span class="gb-level" data-level="listed"><i></i><i></i><i></i><span>Listed</span></span>
<span class="gb-level" data-level="issues"><i></i><i></i><i></i><span>Issues</span></span>
<span class="gb-level" data-level="code"><i></i><i></i><i></i><span>Code</span></span></div>
```

### AgentLine

Says what an agent does now, in a few words. Cool, because an agent at work is not a reason to act.
- When it stops and asks, it is no longer this: use QuestionBand on a page, or `data-needs` on the card.

```html
<div style="display:flex;flex-wrap:wrap;gap:12px;align-items:center"><span class="gb-agent">ICONThe plan is being written</span>
<span class="gb-agent">ICONStep 5 of 7</span></div>
```

### Icon

Line icons on a 24 by 24 grid, 1.8 thick, with round ends, in the colour of the text.
- Class `gb-i` on an inline `svg` with `aria-hidden="true"`. 18px beside text, 22px in a tile.
- An icon goes with a word. Alone only for: close, more ways to open.
- Need a new one? Draw it in the same way: one path, no fill, few points.

Each path, to copy:

| Name | Path |
|---|---|
| map | `M9 4 3 6v14l6-2 6 2 6-2V4l-6 2-6-2zM9 4v14M15 6v14` |
| form | `M5 3h14v18H5zM9 8h6M9 12h6M9 16h3` |
| database | `M4 6c0-1.7 3.6-3 8-3s8 1.3 8 3-3.6 3-8 3-8-1.3-8-3zM4 6v12c0 1.7 3.6 3 8 3s8-1.3 8-3V6M4 12c0 1.7 3.6 3 8 3s8-1.3 8-3` |
| cli | `M4 5h16v14H4zM7 9l3 3-3 3M12 15h5` |
| web | `M3 5h18v14H3zM3 9h18M6 7h.01` |
| library | `M12 3l8 4.5v9L12 21l-8-4.5v-9zM4 7.5l8 4.5 8-4.5M12 12v9` |
| docs | `M4 5c3-1 6-1 8 1 2-2 5-2 8-1v14c-3-1-6-1-8 1-2-2-5-2-8-1zM12 6v14` |
| infra | `M4 4h16v6H4zM4 14h16v6H4zM7 7h.01M7 17h.01` |
| data | `M5 20V11M11 20V4M17 20v-6M21 20H2` |
| editor | `M8 6l-5 6 5 6M16 6l5 6-5 6` |
| terminal | `M4 5h16v14H4zM7 9l3 3-3 3M12 15h5` |
| files | `M3 6h6l2 2h10v11H3z` |
| board | `M4 4h4v16H4zM10 4h4v10h-4zM16 4h4v13h-4z` |
| agent | `M12 3v3M6 8h12v10H6zM9 12h.01M15 12h.01M9 21h6` |
| forge | `M10 5H5v14h14v-5M14 4h6v6M20 4l-9 9` |
| down | `M6 9l6 6 6-6` |
| plus | `M12 5v14M5 12h14` |
| search | `M11 4a7 7 0 1 0 0 14 7 7 0 0 0 0-14zM16 16l5 5` |
| x | `M6 6l12 12M18 6L6 18` |
| branch | `M7 4v16M7 14c7 0 10-2 10-8M17 6a2 2 0 1 0 0-4 2 2 0 0 0 0 4z` |
| check | `M5 12l5 5 9-10` |
| inbox | `M4 13l3-8h10l3 8v6H4zM4 13h5l1 3h4l1-3h5` |
| release | `M12 3l4 5v7H8V8zM8 12l-3 4v3l4-2M16 12l3 4v3l-4-2` |
| chart | `M4 20V4M4 20h16M8 16l4-5 3 2 5-7` |
| settings | `M4 7h10M18 7h2M4 17h2M10 17h10M16 5v4M8 15v4` |
| warn | `M12 4l9 16H3zM12 10v4M12 17h.01` |
| fork | `M7 8a2 2 0 1 0 0-4 2 2 0 0 0 0 4zM17 8a2 2 0 1 0 0-4 2 2 0 0 0 0 4zM12 20a2 2 0 1 0 0-4 2 2 0 0 0 0 4zM7 8c0 4 5 3 5 8M17 8c0 4-5 3-5 8` |
| play | `M7 5l11 7-11 7z` |
| clock | `M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM12 7v5l3 2` |

## Repository

### RepoRow

One repository in the library: its tile, name, who it belongs to, its stack, how much is here, and one action.
- The whole row selects it and fills the side panel; the button acts at once. The name is the real `button`.
- The action follows the level: “Open” with code, else “Get code”.
- `aria-current="true"` on the selected one.
- The last changed first. No dates in the row.

```html
<div style="display:grid;grid-template-columns:minmax(0,1fr);gap:2px"><div class="gb-row" aria-current="true"><span class="gb-tile" data-kind="map">ICON</span>
<div><button class="gb-name">building-heat-map</button>
<span class="gb-pill">2 wait</span>
<span class="gb-sub gb-dim">EPFL-ENAC · Vue, MapLibre, FastAPI · 3 worktrees</span></div>
<span class="gb-level" data-level="code"><i></i><i></i><i></i><span>Code</span></span>
<button class="gb-btn">Open</button></div>
<div class="gb-row"><span class="gb-tile" data-kind="cli">ICON</span>
<div><button class="gb-name">wtx</button>
<span class="gb-sub gb-dim">EPFL-ENAC · Go</span></div>
<span class="gb-level" data-level="code"><i></i><i></i><i></i><span>Code</span></span>
<button class="gb-btn">Open</button></div>
<div class="gb-row"><span class="gb-tile" data-kind="database">ICON</span>
<div><button class="gb-name">people-db</button>
<span class="gb-sub gb-dim">enac-it · PostgreSQL, Alembic, Python</span></div>
<span class="gb-level" data-level="issues"><i></i><i></i><i></i><span>Issues</span></span>
<button class="gb-btn">Get code</button></div></div>
```

### LevelPicker

Moves a repository between Listed, Issues and Code. This is how one clones and declones.
- Show the space each level takes.
- To the right starts at once and shows its progress. To the left from Code opens the Dialog that checks what is not sent.
- For a whole organization, the same picker sets all of its repositories; say the total size first.

```html
<div style="max-width:340px"><div class="gb-levels" role="group" aria-label="On this computer"><button aria-pressed="false"><b>Listed</b>no space</button>
<button aria-pressed="false"><b>Issues</b>about 1 MB</button>
<button aria-pressed="true"><b>Code</b>212 MB</button></div></div>
```

### WorktreeRow

One worktree: its branch, what happens there, and Open. A worktree is what people open, so it is never hidden behind its repository.
- The branch in `gb-mono`. Under it one state in words, the most urgent: asks you, your review, at work, not sent, merged, clean.

```html
<div style="max-width:380px"><div class="gb-line"><div><strong class="gb-mono">31-legend</strong><span class="gb-dim">An agent asks you a question</span></div>
<button class="gb-btn">Open</button></div>
<div class="gb-line"><div><strong class="gb-mono">28-read-files</strong><span class="gb-dim">Your review</span></div>
<button class="gb-btn">Open</button></div></div>
```

### CommandRow

A command the repository offers, such as start, build or install.
- Always show the exact command under its name, before anyone runs it.
- It runs in the person's own terminal. The first time in a repository, and when the command changed, ask first and name the file it comes from.

```html
<div style="max-width:380px"><div class="gb-line"><div>Start it<span class="gb-dim"><span class="gb-mono">docker compose up</span></span></div>
<button class="gb-btn">Run</button></div>
<div class="gb-line"><div>Install what it needs<span class="gb-dim"><span class="gb-mono">make install</span></span></div>
<button class="gb-btn">Run</button></div></div>
```

## Issue

### IssueCard

One issue on a board, in a lane (`gb-lane`). Title first, then its number, its worktree and who acts.
- `data-needs` when it waits for the person who looks. Then it may have one button that ends the wait.
- Three facts at most. The rest is on the issue's page.

```html
<div style="display:grid;grid-template-columns:repeat(auto-fit,minmax(210px,1fr));gap:14px;align-items:start"><section class="gb-lane"><h3>In work <small>2</small></h3>
<article class="gb-card"><h4>Search by address</h4>
<span class="gb-mono gb-dim">#34</span>
<span class="gb-agent">ICONThe plan is being written</span></article>
<article class="gb-card" data-needs><h4>A legend that people understand</h4>
<span class="gb-mono gb-dim">#31</span>
<span class="gb-mono gb-wt">ICON31-legend</span>
<span class="gb-agent">ICONAsks you a question</span></article></section>
<section class="gb-lane"><h3>Your review <small>1</small></h3>
<article class="gb-card" data-needs><h4>Read the temperature files in one go</h4>
<span class="gb-mono gb-dim">#28</span>
<span class="gb-mono gb-wt">ICON28-read-files</span>
<span>6 files changed, all checks pass</span>
<button class="gb-btn" data-tone="needs">Review</button></article></section></div>
```

### Prose

A text that a person wrote: a description, a comment. The server makes its HTML clean; nothing else goes in it.
- One line above says who and when. No box around it.

```html
<div class="gb-prose"><p>The file is read for <strong>each</strong> building.</p><pre><code>make data</code></pre></div>
```

### StepBar

The seven steps of an issue: Intent, Risk, Plan, Tests, Code, Review, Verify. It says where the issue is and who must act.
- `data-step`: `done`, `now` (an agent or someone else acts) or `needs` (the person who looks must act).
- A project can leave out steps or add Security after Review. Show the project's own.
- Every step has a word under it, so colour is never the only sign.

```html
<ol class="gb-steps" aria-label="The steps"><li data-step="done"><b>Intent</b>Done</li>
<li data-step="done"><b>Risk</b>Done</li>
<li data-step="done"><b>Plan</b>Done</li>
<li data-step="done"><b>Tests</b>Done</li>
<li data-step="done"><b>Code</b>Done</li>
<li data-step="needs" aria-current="step"><b>Review</b>Waits for you</li>
<li><b>Verify</b>Not yet</li></ol>
```

### QuestionBand

An agent has stopped and asks. The strongest thing on a page: the deep band, at the top, one at a time.
- The question is the title. Under it: who asks, since when.
- Offer its answers as buttons, the likely one with `data-tone="needs"`, and always “Answer in words”.
- Several questions: show the oldest and “2 more”.

```html
<section class="gb-ask"><div><h2>Which colours for the legend?</h2>
<p>The agent on 31-legend stopped 4 minutes ago and asks you.</p></div>
<button class="gb-btn" data-tone="needs">Blue to red</button>
<button class="gb-btn">One colour, light to dark</button>
<button class="gb-btn">Answer in words</button></section>
```

### Result

The result of a check or a test suite, with who signed it.
- `data-result`: `passed`, `failed` or `waiting`. Each has its own icon and its own words.
- A failed one says how much failed and leads to it.
- A result of an older commit is `waiting`, never `passed`.

```html
<div class="gb-result" data-result="passed">ICON<div><strong>vet</strong> <span class="gb-dim">Signed by you, 4 minutes ago</span></div></div>
<div class="gb-result" data-result="failed">ICON<div><strong>web</strong> <span class="gb-dim">2 of 214 tests fail</span></div>
<button class="gb-btn">See them</button></div>
<div class="gb-result" data-result="waiting">ICON<div><strong>ci</strong> <span class="gb-dim">Not run at this commit</span></div>
<button class="gb-btn">Run</button></div>
```

### Diff

The changes of one file, with comments between the lines.
- Added lines are on `cool-bg` with a plus. Removed lines are struck through with a minus. No red and green.
- An open comment is warm: it waits for an answer. An answered one is on `panel`.
- The line numbers and signs are text beside the code, so a copy of the code should leave them out.

```html
<section class="gb-diff"><header><span class="gb-mono">data/read.py</span>
<span class="gb-dim">3 lines added, 1 removed</span></header>
<pre tabindex="0" aria-label="Changes in data/read.py"><code data-n="41">  def read(path):</code><code data-n="42" data-line="cut">-     rows = [r for r in open(path)]</code><code data-n="42" data-line="add">+     with open(path, encoding="utf-8") as f:</code><code data-n="43" data-line="add">+         rows = list(csv.reader(f))</code><aside><strong>You, on line 43</strong><br>Also close the file if a row is broken.</aside><code data-n="44">      return clean(rows)</code></pre></section>
```

## Frame

### Rail

The deep band at the left with the places of the app: Today, Library, Worktrees, then the kinds as filters.
- `aria-current="page"` on the place where you are.
- A count is plain; only Today has the warm pill.
- Under 700px it goes on top and the kinds move into the search.

```html
<div style="width:236px"><nav class="gb-rail" aria-label="Main"><div class="gb-mark">ICONgit-board</div>
<a href="#">ICON<span>Today</span>
<b class="gb-pill">5</b></a>
<a href="#" aria-current="page">ICON<span>Library</span>13</a>
<a href="#">ICON<span>Worktrees</span>9</a>
<h2>Kind</h2>
<a href="#">ICON<span>Maps</span>2</a>
<a href="#">ICON<span>Forms</span>2</a>
<a href="#">ICON<span>Databases</span>1</a></nav></div>
```

### Tabs

The parts of one repository: Board, Worktrees, Releases, Insights, Settings.
- They are links, each with its own address.
- No other row of tabs inside them.

```html
<nav class="gb-tabs" aria-label="Repository"><a href="#" aria-current="page">Board</a>
<a href="#">Worktrees 3</a>
<a href="#">Releases</a>
<a href="#">Insights</a>
<a href="#">Settings</a></nav>
```

### Field

A question with its answer: a label, a control, and one line of help.
- The label is above. The help says what happens, not what the label already says.
- `data-wrong` for a mistake: the help line then says how to fix it.
- A checkbox (`gb-check`) saves at once. Text saves with the button of its section.

```html
<div style="display:grid;grid-template-columns:minmax(0,1fr);gap:14px"><div class="gb-field"><label for="f1">Where clones go</label>
<input id="f1" value="~/git" aria-describedby="f1-h"><small id="f1-h">Each repository goes into host/organization/repository under it.</small></div>
<div class="gb-field" data-wrong><label for="f2">Command of the check</label>
<input id="f2" value="" aria-describedby="f2-h" aria-invalid="true"><small id="f2-h">Write the command to run, such as make vet.</small></div>
<label class="gb-check" for="f3"><input type="checkbox" id="f3" checked><span>Follow the light and dark of the computer<small>Off: the theme you chose stays.</small></span></label></div>
```

### Dialog

Asks before something that is hard to take back, or takes a short answer.
- The title is the question. Say first what stays.
- Show the checks as notes (`gb-note`), the one that blocks first, with `data-needs`.
- When work would be lost, there is no button to do it anyway: the main button leads to what is not sent.
- The way out is first and says what it does: “Keep it”, not “Cancel”, when something would be removed.

```html
<section class="gb-dialog" role="dialog" aria-labelledby="dt"><h2 id="dt">Remove the code of building-heat-map?</h2>
<p>Its issues stay on this computer. You can get the code back at any time.</p>
<div class="gb-note" data-needs><strong>28-read-files has 1 commit that is not sent</strong>Send it first, or it is lost.</div>
<div class="gb-note"><strong>main is clean</strong>All of it is on GitHub.</div>
<footer><button class="gb-btn">Keep it</button>
<button class="gb-btn" data-tone="main">Show what is not sent</button></footer></section>
```

### Toast

Says that something has started or is done, in one line at the bottom. It goes away by itself.
- Never for a mistake or for something to decide: those stay on the page.

```html
<div class="gb-toast" role="status">Getting the code of wtx</div>
```

### Empty

What a list says when it has nothing: why, and the one thing to do.
- Good news is short: “Nothing waits for you.”

```html
<div class="gb-empty"><strong>Nothing here has all of that.</strong><span class="gb-dim">Take one word or one button away.</span>
<br><button class="gb-btn">Clear the filter</button></div>
```

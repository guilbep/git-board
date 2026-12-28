# git-board's web UI

The web app `git board` serves (ADR 0006), over its HTTP API
([docs/rewrite/api.md](../docs/rewrite/api.md)): the board page
(the saved views as tabs, a filter, group and sort bar, each view in its
`layout`: `table`, `board`, `roadmap`), the issue panel, the inbox and
Settings. What changed from v1's web app, and why:
[docs/rewrite/web.md](../docs/rewrite/web.md).

`src/api` is the one typed client: a module per part of api.md, every
write from the version read (`If-Match`), one error shape. No component
calls `fetch()`.

## The look

`src/css/app.css` is all of it: the themes' colours (`src/design/themes.css`),
the fonts, which git-board has with it (`src/design/fonts.css`), what an element
looks like by itself and the shared parts (`base.css`), then the board's own
(`gitboard.css`, `head.css`). A style that one component has is in that component.
The rules, the words and how to check a page are in the
[git-board-design skill](../.claude/skills/git-board-design/SKILL.md).

## Development

```bash
npm install
npm run dev       # Vite's dev server, http://localhost:9000
```

The dev server needs `git board serve` running separately on `:8080`
(`GIT_BOARD_DEV=1 go run ./cmd/git-board serve` from the repo root, on a
throwaway board): `src/api/http.ts` points there when `import.meta.env.DEV`
is true. The server takes the dev server's origin with `GIT_BOARD_DEV=1` only
(ADR 0010): without it, any program on port 9000 could write the board.
For home, run `GIT_BOARD_DEV=1 git-board home --no-open --addr localhost:8080 <folder>`, and
open the address it prints with `:9000` in place of `:8080`.

## Production build

```bash
npm run build      # writes web/dist/spa
```

Then `go build ./cmd/git-board` embeds `web/dist`
(`embed.go`) and serves `dist/spa` from it.

## Type-check and test

```bash
npm run typecheck   # vue-tsc --noEmit
npm test            # node --test 'src/**/*.test.ts'
npm run e2e         # Playwright, e2e/: make web-e2e from the root
```

The pure modules (no `@/` imports) are tested with Node's own runner, which
strips the types. The browser tests (`e2e/`) run on `git board serve`
over throwaway boards that `e2e/serve.mjs` makes: a git board with a GitHub
origin and a fake GitHub, and a Markdown board.

// What the e2e tests share: the e2e board's file, as serve.mjs wrote it
// and the saves changed it; the page's uncaught errors; an identity and
// issues made through the API.
import { expect, type APIRequestContext, type Page } from '@playwright/test';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

// markdownBoard is serve.mjs's Markdown board, on E2E_PORT + 5: the port
// playwright.config.ts serves on, one default for every spec
export const markdownBoard = `http://127.0.0.1:${Number(process.env.E2E_PORT ?? '18421') + 5}`;

// longBoard is serve.mjs's boardgen board (3,000 issues), on E2E_PORT + 7
export const longBoard = `http://127.0.0.1:${Number(process.env.E2E_PORT ?? '18421') + 7}`;

// setPrivate makes this set's repositories on the fake GitHub private, or
// public again, as GitHub's own route does
export async function setPrivate(on: boolean) {
  const at = `http://127.0.0.1:${Number(process.env.E2E_BASE_PORT) + 1}/repos/o/r`;
  const r = await fetch(at, { method: 'PATCH', headers: { Authorization: `Bearer e2e-token-${process.env.E2E_PORT}` }, body: JSON.stringify({ private: on }) });
  expect(((await r.json()) as { private: boolean }).private).toBe(on);
}

export const boardFile = (): string => readFileSync(join(process.env.E2E_DIR ?? '', 'repo', '.git-board.toml'), 'utf8');

// errors collects the page's uncaught errors: a page that throws is broken
// even when it shows something
export function errors(page: Page): Error[] {
  const out: Error[] = [];
  page.on('pageerror', (e) => out.push(e));
  // a filter the page answered itself that the server answers otherwise
  // (local/query.ts) is a bug too, though the page then shows the server's
  page.on('console', (m) => m.text().includes("differs from the server's") && out.push(new Error(m.text())));
  return out;
}

// identity: someone to write as, made once (a second PUT of the same
// person is refused: they are on the board already)
export async function identity(request: APIRequestContext) {
  if (((await (await request.get('/api/me')).json()) as { me: unknown }).me) return;
  const r = await request.put('/api/me', { data: { name: 'E2E', email: 'e2e@example.com' } });
  expect(r.ok(), await r.text()).toBeTruthy();
}

// issue makes one, answering its id and version
export async function issue(request: APIRequestContext, title: string, set: string[] = [], labels: string[] = []): Promise<{ id: string; version: string }> {
  const r = await request.post('/api/issues', { data: { title, body: '', labels, set } });
  expect(r.ok(), await r.text()).toBeTruthy();
  return (await r.json()) as { id: string; version: string };
}

// showAll opens every group of the Work page that shows five rows. A
// click removes its button, so the first one left is clicked each time:
// a list taken once named a second button that was the first by then.
export async function showAll(page: Page) {
  const more = page.getByRole('button', { name: /^Show \d+ more$/ });
  while (await more.count()) await more.first().click();
}

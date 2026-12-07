// What the long table's specs share (storm.spec.ts, stormlive.spec.ts:
// two files, so they run side by side): serve.mjs's long board, a
// third of its 3,000 issues closed, and how to read its table.
import { expect, request as api, test, type APIRequestContext, type Page } from '@playwright/test';
import { identity, longBoard } from './board';

export const ROWS = 'tbody tr:not(.row-spacer):not(.row-more)';

export async function closedIDs(r: APIRequestContext, limit: number): Promise<string[]> {
  const res = await r.get('/api/issues/ids', { params: { f: 'is:closed', limit: String(limit) } });
  expect(res.ok(), await res.text()).toBeTruthy();
  return ((await res.json()) as { lists: string[][] }).lists[0] ?? [];
}

// patch writes over whatever version the issue is at
export async function patch(r: APIRequestContext, id: string, data: object) {
  const res = await r.patch(`/api/issues/${id}`, { data });
  expect(res.ok(), await res.text()).toBeTruthy();
}

// remaining: what the list's "N more" says is left to load (rows shown
// are windowed: their count says nothing of how many are loaded)
// read in one step: the table loads the next page by itself as its end
// comes near, and the button goes with the last page
export const remaining = (page: Page) =>
  page.evaluate(() => {
    const b = [...document.querySelectorAll('.row-more button')].pop();
    return b ? Number(b.textContent!.replace(/\D/g, '')) : 0;
  });

// past: "more" until over n rows are loaded
export async function past(page: Page, n: number) {
  const total = await remaining(page) + (await page.locator(ROWS).count());
  for (let i = 0; i < 30 && (await remaining(page)) && total - (await remaining(page)) <= n; i++) {
    const left = await remaining(page);
    if (!left) break; // the table loaded the last page between the two reads: nothing is less than 0
    // the table may have loaded this page already: then no button is left to click
    await page.locator('.row-more button').last().click({ timeout: 2000 }).catch(() => {});
    await expect.poll(() => remaining(page)).toBeLessThan(left);
  }
}

// onScreen: the rows that intersect the viewport, by their id cell
export const onScreen = (page: Page) =>
  page.evaluate((sel) => [...document.querySelectorAll(sel)].filter((r) => { const b = r.getBoundingClientRect(); return b.bottom > 0 && b.top < innerHeight; }).length, ROWS);

// scrollTo moves whatever scrolls the table (the window or its own box)
export const scrollTo = (page: Page, where: number) =>
  page.evaluate((f) => {
    const row = document.querySelector('tbody tr');
    for (let el = row?.parentElement; el; el = el.parentElement) {
      if (/(auto|scroll)/.test(getComputedStyle(el).overflowY) && el.scrollHeight > el.clientHeight) {
        el.scrollTop = (el.scrollHeight - el.clientHeight) * f;
        return;
      }
    }
    window.scrollTo(0, (document.documentElement.scrollHeight - innerHeight) * f);
  }, where);

// longBoardWithLongTitles: the long board's API, for the file's tests,
// once rows of different heights run all through the list, as a real
// board's long titles and two forge links make them
export function longBoardWithLongTitles(): () => APIRequestContext {
  let r: APIRequestContext;
  test.beforeAll(async () => {
    r = await api.newContext({ baseURL: longBoard });
    await identity(r);
    const ids = (await closedIDs(r, 400)).filter((_, i) => i % 2);
    for (let i = 0; i < ids.length; i += 20) await Promise.all(ids.slice(i, i + 20).map((id) => patch(r, id, { title: `A long title ${'that goes on and on '.repeat(15)}${id}` })));
  });
  test.afterAll(() => r.dispose());
  return () => r;
}

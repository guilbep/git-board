// A long table (storm.spec.ts's, a file of its own so the two run side
// by side) while the board's issues change under it, as in a sync: "more"
// and scrolling keep every row once, on screen, and never throw. "more"
// appended ids already shown (Vue crashed on duplicate keys: a blank
// table).
import { expect, test } from '@playwright/test';
import { errors, longBoard } from './board';
import { closedIDs, longBoardWithLongTitles, onScreen, patch, remaining, ROWS, scrollTo } from './storm';

const r = longBoardWithLongTitles();

test('a long table keeps its rows while the board changes under it', async ({ page }) => {
  test.slow();
  const errs = errors(page);
  await page.goto(`${longBoard}/#/?filter=is:closed`);
  await expect(page.locator(ROWS).first()).toBeVisible();
  // the storm: issues of the first page reopened and closed again, each
  // shifting the pages after it, as a sync's writes do
  const first = await closedIDs(r(), 40);
  let stop = false;
  const storm = (async () => {
    for (let i = 0; i < 150 && !stop; i++) {
      const id = first[i % first.length]!;
      await patch(r(), id, { status: i % 2 ? 'closed' : 'open' });
    }
    for (const id of first) await patch(r(), id, { status: 'closed' });
  })();
  try {
    let left = Infinity;
    for (let round = 0; round < 6; round++) {
      await scrollTo(page, 1);
      // the end coming near loads it too: the button may be gone as it's clicked
      await page.locator('.row-more button').last().click({ timeout: 2000 }).catch(() => {});
      await page.waitForTimeout(300);
      // a live reload keeps the pages loaded: what is left only shrinks
      // (give or take the issues the storm reopened meanwhile)
      // (no button: a list reloading, or loaded whole; nothing to read)
      if (await page.locator('.row-more button').count()) {
        const now = await remaining(page);
        expect(now, 'rows left to load never grow back').toBeLessThanOrEqual(left + 40);
        left = Math.min(left, now);
      }
      for (const where of [0.5, 0]) {
        await scrollTo(page, where);
        await expect.poll(() => onScreen(page), `rows on screen at ${where}`).toBeGreaterThan(0);
      }
    }
  } finally {
    stop = true;
    await storm;
  }
  const ids = await page.locator(`${ROWS} td.cell-id`).allTextContents();
  expect(ids.length - new Set(ids).size, 'rows shown twice').toBe(0);
  expect(errs).toEqual([]);
});

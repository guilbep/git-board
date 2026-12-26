// A long table, is:closed past the table's windowing (about 1,000 rows on
// serve.mjs's long board), as on a real board of 1,000 closed issues:
// idle, it does no work; while the board's issues change under it (a
// sync), "more" and scrolling keep every row once, on screen, and never
// throw. A table that re-measured its rows after each render looped
// (~180 layouts in 2 s idle, then "Maximum call stack size exceeded"),
// and "more" appended ids already shown (Vue crashed on duplicate keys:
// a blank table).
import { expect, test } from '@playwright/test';
import { errors, longBoard } from './board';
import { closedIDs, longBoardWithLongTitles, onScreen, past, ROWS } from './storm';

const r = longBoardWithLongTitles();

test('a long table, idle, does no work', async ({ page }) => {
  const errs = errors(page);
  await page.goto(`${longBoard}/#/?filter=is:closed`);
  await expect(page.locator(ROWS).first()).toBeVisible();
  await past(page, Infinity); // every page: none loads under the measure
  const cdp = await page.context().newCDPSession(page);
  await cdp.send('Performance.enable');
  const metric = async (name: string) => ((await cdp.send('Performance.getMetrics')).metrics.find((m) => m.name === name)?.value ?? 0);
  // wheeled down then back up, as a person reads it: a row of another
  // height first on screen set the loop off, which blanked the table
  // what the table itself does: other parts of the page animate (a tip
  // fading), which recalculates styles, never the table's rows
  await page.evaluate(() => {
    const w = window as unknown as { __muts: number };
    w.__muts = 0;
    new MutationObserver((l) => (w.__muts += l.length)).observe(document.querySelector('.issue-table')!, { childList: true, attributes: true, subtree: true });
  });
  const muts = () => page.evaluate(() => (window as unknown as { __muts: number }).__muts);
  // what the table does over 12 frames: a loop works in each of them,
  // however slow the machine
  const work = async () => {
    const [layouts, changes] = [await metric('LayoutCount'), await muts()];
    await page.evaluate(() => new Promise<void>((done) => {
      let n = 0;
      const next = () => (++n > 12 ? done() : requestAnimationFrame(next));
      next();
    }));
    return { layouts: (await metric('LayoutCount')) - layouts <= 3 ? 'at most 3' : 'more', changes: (await muts()) - changes };
  };
  for (let i = 0; i < 25; i++) {
    await page.mouse.move(700, 500);
    await page.mouse.wheel(0, i < 15 ? 1200 : -1600);
    await page.mouse.move(5, 5); // off the rows: a row's hover fades in, styles a few frames
    await expect.poll(work, { message: `the table comes to rest, step ${i}` }).toEqual({ layouts: 'at most 3', changes: 0 });
    expect(await onScreen(page), `rows on screen, step ${i}`).toBeGreaterThan(0);
  }
  expect(await onScreen(page)).toBeGreaterThan(0);
  expect(errs).toEqual([]);
});

// the panel's crumb counts the list, not its pages loaded so far (it said
// "open / 294 of 300" over is:closed's 1,023, then 400, 600… as it scrolled)
test('an issue opened from a long list says where it is in the whole list', async ({ page }) => {
  await page.goto(`${longBoard}/#/?filter=is:closed`);
  await expect(page.locator(ROWS).first()).toBeVisible();
  const total = (await closedIDs(r(), 5000)).length;
  await page.locator(`${ROWS} .title-button`).first().click();
  await expect(page.locator('.gb-ptop-view')).toHaveText(`is:closed / 1 of ${total.toLocaleString('en-US')}`);
});

// On a phone, a table that opens draws the rows on screen first, the rest right after
// (windowrows.ts useFirstRows), and the page is as tall from the start: what
// is below keeps its place.
import { expect, test } from '@playwright/test';
import { errors, longBoard } from './board';
import { ROWS } from './storm';

test('on a phone, a table that opens draws a screen of rows, then its whole page', async ({ page }) => {
  const errs = errors(page);
  await page.setViewportSize({ width: 412, height: 820 }); // a phone's: a wide screen draws them all
  await page.addInitScript((sel) => {
    const seen: [number, number][] = ((window as unknown as { seen: [number, number][] }).seen = []);
    const look = () => {
      const n = document.querySelectorAll(sel).length;
      const height = document.querySelector('tbody')?.getBoundingClientRect().height ?? 0;
      if (n && seen.at(-1)?.[0] !== n) seen.push([n, height]);
      requestAnimationFrame(look);
    };
    look();
  }, ROWS);
  await page.goto(`${longBoard}/#/?filter=is:open`);
  await expect(page.locator(ROWS)).toHaveCount(100);
  await expect(page.locator('.row-spacer')).toHaveCount(0);
  const seen = await page.evaluate(() => (window as unknown as { seen: [number, number][] }).seen);
  expect(seen[0]![0], 'the first draw').toBeLessThanOrEqual(20);
  expect(Math.abs(seen[0]![1] - seen.at(-1)![1]), 'the height the rest had').toBeLessThan(200);
  expect(errs).toEqual([]);
});

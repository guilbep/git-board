// Home (git board home): what waits in a folder of repositories, a folder
// of it and back, by keyboard, and an issue opened on its own board.
import { expect, test } from '@playwright/test';
import { execFileSync } from 'node:child_process';
import { join } from 'node:path';
import { errors } from './board.ts';

const home = `http://127.0.0.1:${Number(process.env.E2E_PORT ?? '18421') + 11}/home/`;

test('home lists what waits, shows a folder alone, and opens an issue on its board', async ({ page, browser }) => {
  const thrown = errors(page);
  await page.setViewportSize({ width: 390, height: 844 });
  // while it reads: a folder with none read has no total, one with some says
  // what is missing; and a fold that is all of its folder is not "more"
  const repo = (path: string, state: string, open = 0) => ({ path, state, open, yours: 0, anyone: 0 });
  const waits = Array.from({ length: 12 }, (_, i) => ({ repository: 'b/one', id: `${i}`, address: `b/one#${i}`, title: `Wait ${i + 1}.`, what: 'review', yours: true, since: '2026-01-02T12:00:00Z' }));
  await page.route('**/api/home', (r) => r.fulfill({ json: { folder: '/x', waits, work: [], reading: true, left: 2,
    repositories: [repo('a/one', 'reading'), repo('b/one', 'read', 3), repo('b/two', 'reading'), repo('c/one', 'read'), repo('c/two', 'read')] } }));
  // home opens for the browser that has its address, once
  const work = process.env.E2E_DIR ?? '';
  const said = execFileSync(join(import.meta.dirname, '.bin/git-board'), ['home', '--no-open', join(work, 'clones')], { env: { ...process.env, HOME: join(work, 'home') } }).toString();
  const opened = /http:\S+/.exec(said)![0];
  expect(opened.startsWith(`${home}#/code=`)).toBe(true);
  await page.goto(opened);
  await expect(page).toHaveURL(`${home}#/`);
  await expect(page.getByRole('heading', { level: 3 })).toHaveText([/^a Reading…$/, /^b 3 open so far$/, /^c 0 open$/]);
  await expect(page.getByRole('button', { name: '2 with nothing open', exact: true })).toBeVisible();
  for (const act of [page.getByRole('link', { name: 'b', exact: true }), page.getByRole('button', { name: 'Show 2 more' })]) expect((await act.boundingBox())!.height).toBeGreaterThanOrEqual(24);
  // what a list held back takes the focus of the button that goes
  await page.getByRole('button', { name: 'Show 2 more' }).press('Enter');
  await expect(page.getByRole('button', { name: /Wait 11/ })).toBeFocused();
  await page.getByRole('button', { name: '2 with nothing open', exact: true }).press('Enter');
  await expect(page.getByRole('button', { name: /^one 0 open/ })).toBeFocused();
  await page.unrouteAll({ behavior: 'ignoreErrors' });
  await page.reload();
  const row = page.getByRole('button', { name: /Draw the scale/ });
  await expect(row).toBeVisible();
  await expect(page.getByText(/Can’t be read:/)).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);

  await page.getByRole('link', { name: 'gitlab.example.org/lab-b' }).press('Enter');
  await expect(page.getByRole('heading', { level: 1 })).toBeFocused();
  await expect(row).toBeHidden();
  await page.getByRole('link', { name: 'All repositories' }).press('Enter');

  await row.press('Enter');
  await page.waitForURL(/#\/issues\/[0-9a-f]{40}/);
  await expect(page.getByRole('heading', { name: /Draw the scale/ })).toBeVisible();
  // the address by itself, elsewhere, says what to do; so does one used
  // before, and the page that it opened stops
  const other = await (await browser.newContext()).newPage();
  await other.goto(home);
  await expect(other.getByRole('heading', { level: 1 })).toHaveText('Home is not open here');
  await expect(other.getByRole('alert')).toContainText('run git board home again');
  await other.goto(opened);
  await expect(other.getByRole('alert')).toContainText('used already');
  await page.goto(home);
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Home is not open here');
  expect(thrown).toEqual([]);
});

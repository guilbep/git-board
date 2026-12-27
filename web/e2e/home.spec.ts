// Home (git board home): what waits in a folder of repositories, a folder
// of it and back, by keyboard, and an issue opened on its own board.
import { expect, test } from '@playwright/test';
import { execFileSync } from 'node:child_process';
import { join } from 'node:path';
import { errors } from './board.ts';

const home = `http://127.0.0.1:${Number(process.env.E2E_PORT ?? '18421') + 11}/home/`;

test('home lists what waits, shows a folder alone, searches, and opens an issue on its board', async ({ page, browser }) => {
  const thrown = errors(page);
  await page.setViewportSize({ width: 390, height: 844 });
  // an issue's own address, opened first, in a browser that home does not
  // know: the page says so. Home's policies: no other site is asked for a
  // picture, and none shows home in a frame
  const first = await page.goto(`${home}#/issue/none`);
  await expect(page.getByRole('heading', { level: 1, name: 'Home is not open here' })).toBeVisible();
  for (const policy of ["img-src 'self' data:", "frame-ancestors 'none'"]) expect(first?.headers()['content-security-policy']).toContain(policy);
  // while it reads: a folder with none read has no total, one with some says
  // what is missing; and a fold that is all of its folder is not "more"
  const repo = (path: string, state: string, open = 0) => ({ path, state, open, yours: 0, anyone: 0 });
  const waits = Array.from({ length: 12 }, (_, i) => ({ repository: 'b/one', id: `${i}`, address: `b/one#${i}`, title: `Wait ${i + 1}.`, what: 'review', yours: true, since: '2026-01-02T12:00:00Z' }));
  await page.route('**/api/home', (r) => r.fulfill({ json: { folder: '/x', waits, news: [], work: [], reading: true, left: 2,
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
  const row = page.getByRole('button', { name: /^Draw the scale/ });
  await expect(row).toBeVisible();
  const news = page.getByRole('heading', { name: /New for you 1/ });
  await expect(news).toBeVisible();
  // what waits for you says there what is new, and is not in the other list
  const fresh = page.getByRole('button', { name: /^Draw the scale.*New 1 comment, by Sam/ });
  await expect(fresh).toBeVisible();
  await expect(page.getByRole('link', { name: /Draw the scale/ })).toHaveCount(0);
  await expect(page.getByRole('link', { name: /Print the legend/ })).toHaveCount(1);
  await expect(page.getByText(/Can’t be read:/)).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);

  await page.getByRole('link', { name: 'gitlab.example.org/lab-b' }).press('Enter');
  await expect(page.getByRole('heading', { level: 1 })).toBeFocused();
  await expect(row).toBeHidden();
  await page.getByRole('link', { name: 'All repositories' }).press('Enter');
  await expect(row).toBeVisible();

  // a search, and an issue read here: its text is data
  await page.getByRole('searchbox').fill('is:open scale');
  await page.getByRole('searchbox').press('Enter');
  await expect(page.getByText('Not searched')).toBeVisible();
  await page.getByRole('link', { name: /Draw the scale/ }).press('Enter');
  await expect(page.getByRole('heading', { level: 1, name: 'Draw the scale' })).toBeFocused();
  await expect(page.getByText('In metres.')).toBeVisible();
  await expect(page.locator('.gb-md img')).toHaveCount(0);
  await page.reload();
  await expect(page.getByText('In metres.')).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);

  // it is read now: nothing new on it
  await page.getByRole('link', { name: 'All repositories' }).press('Enter');
  await expect(row).toBeVisible();
  await expect(fresh).toHaveCount(0);
  await page.getByRole('button', { name: 'Mark all as read' }).press('Enter');
  await expect(news).toBeHidden();
  await page.goBack();
  await page.getByRole('button', { name: 'Open its board' }).press('Enter');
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

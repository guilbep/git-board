// Home (git board home): what waits in a folder of repositories, a folder
// of it and back, by keyboard, and an issue opened on its own board.
import { expect, test } from '@playwright/test';
import { errors } from './board.ts';

const home = `http://127.0.0.1:${Number(process.env.E2E_PORT ?? '18421') + 11}/home/`;

test('home lists what waits, shows a folder alone, searches, and opens an issue on its board', async ({ page }) => {
  const thrown = errors(page);
  await page.setViewportSize({ width: 390, height: 844 });
  // an issue's own address, opened first: the page is there, and home's
  // policy lets no other site be asked for a picture
  const first = await page.goto(`${home}#/issue/none`);
  await expect(page.getByRole('heading', { level: 1, name: 'No such issue here' })).toBeVisible();
  expect(first?.headers()['content-security-policy']).toContain("img-src 'self' data:");
  // while it reads: a folder with none read has no total, one with some says
  // what is missing; and a fold that is all of its folder is not "more"
  const repo = (path: string, state: string, open = 0) => ({ path, state, open, yours: 0, anyone: 0 });
  await page.route('**/api/home', (r) => r.fulfill({ json: { folder: '/x', waits: [], news: [], work: [], reading: true, left: 2,
    repositories: [repo('a/one', 'reading'), repo('b/one', 'read', 3), repo('b/two', 'reading'), repo('c/one', 'read'), repo('c/two', 'read')] } }));
  await page.goto(home);
  await expect(page.getByRole('heading', { level: 3 })).toHaveText([/^a Reading…$/, /^b 3 open so far$/, /^c 0 open$/]);
  await expect(page.getByRole('button', { name: '2 with nothing open', exact: true })).toBeVisible();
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
  expect(thrown).toEqual([]);
});

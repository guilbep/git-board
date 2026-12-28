// A board's lanes are lists of their own, paged (boardlists.ts): each
// counts every issue it holds, shows its first page of cards, and the
// next as its end comes near.
import { expect, test } from '@playwright/test';
import { errors, identity, issue } from './board';

// fresh: a label of this run's own, for its issues alone: the board is the
// whole run's, and --repeat-each or a retry would count the last run's too
const fresh = (base: string): string => `${base}${Date.now().toString(36)}`;

test('a lane counts its issues, shows 40 cards, and the rest on demand', async ({ page, request }) => {
  const errs = errors(page);
  await identity(request);
  const label = fresh('e2elane');
  for (let i = 0; i < 45; i++) await issue(request, `E2E lane ${i}`, ['status=ready'], [label]);
  await issue(request, 'E2E lane backlog', ['status=backlog'], [label]);
  // the switch to a board groups it by status, also when it is clicked
  // before the page has its fields and its issues
  let clicked = () => {};
  const click = new Promise<void>((done) => (clicked = done));
  await page.route('**/api/**', async (r) => {
    await click;
    await r.fallback();
  });
  await page.goto(`/#/?filter=${encodeURIComponent(`label:${label}`)}`);
  await page.getByRole('group', { name: 'Layout' }).getByRole('button', { name: 'Board' }).click();
  clicked();
  // a lane by its name: the cards go by id, so which 40 come first, and
  // whether "E2E lane 0" is among them, changes from run to run
  const ready = page.getByRole('region', { name: /^ready, / });
  await expect(ready.locator('.column-count')).toHaveText('45');
  await expect(page.getByRole('region', { name: /^backlog, / }).locator('.column-count')).toHaveText('1');
  // the first page, then the rest as the lane's end comes near
  await expect(ready.locator('.issue-card')).toHaveCount(40);
  await expect(ready.locator('.cards-more')).toHaveText('5 more');
  await ready.locator('.cards-more').scrollIntoViewIfNeeded();
  await expect(ready.locator('.issue-card')).toHaveCount(45);
  await expect(ready.locator('.cards-more')).toHaveCount(0);
  await expect(page.locator('.status')).toContainText('46');
  expect(errs).toEqual([]);
});

test('a table shows its first 100 rows, and the next page as its end comes near', async ({ page, request }) => {
  const errs = errors(page);
  await identity(request);
  const label = fresh('e2etable');
  for (let i = 0; i < 105; i++) await issue(request, `E2E row ${i}`, [], [label]);
  await page.goto(`/#/?filter=${encodeURIComponent(`label:${label}`)}`);
  const rows = page.locator('table.issue-table tbody tr:not(.row-spacer):not(.row-more)');
  await expect(page.locator('.group-count, .status').first()).toContainText('105');
  await expect(rows).toHaveCount(100);
  await expect(page.locator('.row-more')).toContainText('5 more');
  await page.locator('.row-more').scrollIntoViewIfNeeded();
  await expect(rows).toHaveCount(105);
  await expect(page.locator('.row-more')).toHaveCount(0);
  expect(errs).toEqual([]);
});

test('a first visit shows its list before the whole board is here, and a change made then stays', async ({ page, request }) => {
  const errs = errors(page);
  await identity(request);
  const label = fresh('e2efirst');
  const made = [];
  for (let i = 0; i < 105; i++) made.push(await issue(request, `E2E first ${i}`, [], [label]));
  // the board as it is now comes late, after a newer one
  let release = () => {};
  const held = new Promise<void>((r) => (release = r));
  let boards = 0;
  await page.route('**/api/snapshot', async (r) => {
    const now = await r.fetch();
    if (++boards === 1) await held;
    await r.fulfill({ response: now });
  });
  await page.goto(`/#/?filter=${encodeURIComponent(`is:open label:${label}`)}`);
  const rows = page.locator('table.issue-table tbody tr:not(.row-spacer):not(.row-more)');
  await expect(rows).toHaveCount(100);
  await expect(page.locator('.group-count, .status').first()).toContainText('105');
  expect(boards).toBeLessThanOrEqual(1);
  // the rest waits for the board, and leaves no gap
  await page.locator('.row-more').scrollIntoViewIfNeeded();
  await expect(rows).toHaveCount(100);
  await page.locator('.title-button').first().click();
  const panel = page.locator('.gb-panel');
  await panel.getByRole('button', { name: 'More' }).click();
  await page.getByRole('menuitem', { name: 'Edit the title' }).click();
  await page.locator('.gb-rename input').fill('E2E renamed early');
  await panel.getByRole('button', { name: 'Save', exact: true }).click();
  const renamed = page.locator('.title-button', { hasText: 'E2E renamed early' });
  await expect(renamed).toHaveCount(1);
  await expect.poll(() => boards).toBeGreaterThan(1); // the change asks for the board again
  const heard = page.waitForResponse((r) => /\/api\/(changes|snapshot)$/.test(new URL(r.url()).pathname));
  expect((await request.patch(`/api/issues/${made[104]!.id}`, { data: { status: 'closed' } })).ok()).toBeTruthy(); // elsewhere
  await heard;
  const old = page.waitForResponse('**/api/snapshot');
  release();
  await old;
  await page.keyboard.press('Escape');
  await expect(rows).toHaveCount(104);
  await expect(page.getByText('E2E first 104', { exact: true })).toHaveCount(0);
  await expect(renamed).toHaveCount(1);
  expect(errs).toEqual([]);
});

test('a board that changes while the page checks its answer is no error', async ({ page, request }) => {
  const errs = errors(page);
  await identity(request);
  const label = fresh('e2emoves');
  const made: { id: string }[] = [];
  for (let i = 0; i < 4; i++) made.push(await issue(request, `E2E moves ${i}`, [], [label]));
  const take = (i: number) => request.patch(`/api/issues/${made[i]!.id}`, { data: { labels: { remove: [label] } } });
  // no live event: the page hears of the changes when it catches up
  await page.route('**/api/events', (r) => r.abort());
  // one change before the server's answer, and one before the page has it
  let moved = false;
  // the first list is the server's own: a later one is checked
  await page.goto(`/#/?filter=${encodeURIComponent(`is:open label:${label}`)}`);
  await expect(page.getByText('E2E moves 3', { exact: true }).first()).toBeVisible();
  await expect(page.locator('main [aria-busy="false"]').first()).toBeVisible();
  await page.route('**/api/issues/ids*', async (r) => {
    if (moved || !r.request().url().includes(label)) return r.fallback();
    moved = true;
    await take(0);
    const answer = await r.fetch();
    await take(1);
    await r.fulfill({ response: answer });
  });
  await page.goto(`/#/?filter=${encodeURIComponent(`label:${label}`)}`);
  await expect.poll(() => moved).toBe(true);
  await expect(page.locator('tbody tr, .issue-card').filter({ hasText: /E2E moves/ })).toHaveCount(2);
  expect(errs).toEqual([]);
});

// A board sorted by rank (GB-69): a card dropped between two cards takes a
// rank between theirs, and the order holds after a reload. The rank field
// is this spec's own: set through the API, the file put back after.
import { expect, test } from '@playwright/test';
import { errors, identity, issue } from './board';

test('a card dragged above the first stays there after a reload', async ({ page, request }) => {
  const errs = errors(page);
  await identity(request);
  const before = (await (await request.get('/api/config')).json()) as { text: string; version: string };
  const on = await request.patch('/api/config', { data: { set: { 'fields.rank': { type: 'number', single: true } } }, headers: { 'If-Match': `"${before.version}"` } });
  expect(on.ok(), await on.text()).toBeTruthy();
  try {
    // a label of this run's own: the board is the whole run's
    const label = `e2erank${Date.now().toString(36)}`;
    for (const [t, r] of [['A', 1024], ['B', 2048], ['C', 3072]] as const) await issue(request, `E2E rank ${t}`, ['status=ready'], [label, `rank:${r}`]);
    // tall enough for the three cards: a drag that scrolls the lane lands on the wrong card
    await page.setViewportSize({ width: 1280, height: 1400 });
    await page.goto(`/#/?filter=${encodeURIComponent(`label:${label}`)}&sort=rank`);
    await page.getByRole('group', { name: 'Layout' }).getByRole('button', { name: 'Board' }).click();
    const lane = page.getByRole('region', { name: /^ready, / });
    const titles = lane.locator('.card-title');
    await expect(titles).toHaveText(['E2E rank A', 'E2E rank B', 'E2E rank C']);

    // the third card onto the first one's top half: before it
    const cards = lane.locator('.issue-card');
    await cards.nth(2).dragTo(cards.nth(0), { targetPosition: { x: 20, y: 4 } });
    await expect(titles).toHaveText(['E2E rank C', 'E2E rank A', 'E2E rank B']);

    // the order is the server's: a reload shows it again
    await page.reload();
    await expect(page.locator('.card-title')).toHaveText(['E2E rank C', 'E2E rank A', 'E2E rank B']);
  } finally {
    const now = (await (await request.get('/api/config')).json()) as { version: string };
    const back = await request.put('/api/config', { data: { text: before.text }, headers: { 'If-Match': `"${now.version}"` } });
    expect(back.ok(), await back.text()).toBeTruthy();
  }
  expect(errs).toEqual([]);
});

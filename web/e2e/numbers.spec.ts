// Settings › Numbers once the numbers are on: where they stand, which numbers
// come next, and no form to start them again. The server's answers are the
// test's: starting a counter pushes to origin (app/origin_test.go does it).
import { expect, test } from '@playwright/test';
import { errors } from './board';

test('the numbers say where they stand, and which the next issues take', async ({ page }) => {
  const errs = errors(page);
  const now = { on: true, prefix: 'GB', start: 10, next: 14, numbered: 12, waiting: 3, unpushed: 1, ahead: false };
  await page.route('**/api/numbers', async (r) => {
    if (r.request().method() === 'GET') return r.fulfill({ json: now });
    now.numbered += now.waiting;
    now.next += now.waiting;
    const numbered = now.waiting;
    now.waiting = 0;
    return r.fulfill({ json: { numbered } });
  });
  await page.goto('/#/settings/numbers');
  const panel = page.locator('.nb');
  await expect(panel.locator('dd')).toHaveText(['GB', '10', 'GB-14', '12 issues']);
  await expect(panel).toContainText('3 issues without a number. They take GB-14 to GB-16.');
  await expect(panel).toContainText('1 issue not on origin yet.');
  await expect(panel.getByLabel('Prefix')).toHaveCount(0);
  await panel.getByRole('button', { name: 'Number them now' }).click();
  await expect(panel.getByRole('status')).toHaveText('3 issues numbered.');
  await expect(panel.locator('dd')).toHaveText(['GB', '10', 'GB-17', '15 issues']);
  await expect(panel.getByRole('button', { name: 'Number them now' })).toHaveCount(0);

  now.ahead = true;
  await page.reload();
  await expect(panel.getByRole('alert')).toContainText('This clone has numbers that origin hasn’t');
  expect(errs).toEqual([]);
});

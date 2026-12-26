// Every settings tab opens without a page error: the page keeps them all
// mounted, so one tab's throw breaks the others (the model's null forges
// broke Fields). An experimental feature's tab opens while the board has it
// on (GET /api/board), and is the Sync while it is off (settingstabs.ts).
// E2E_TOML=<a board's file> runs it on that board.
import { expect, test } from '@playwright/test';
import { featureOn, type Feature } from '../src/experimental';
import { settingsTabs } from '../src/settingstabs';

test('every settings tab opens, one after the other', async ({ page, request }) => {
  const errs: Error[] = [];
  page.on('pageerror', (e) => errs.push(e));
  const board = (await (await request.get('/api/board')).json()) as { experimental?: string[] };
  for (const t of settingsTabs) {
    const on = !('feature' in t) || featureOn(board.experimental, t.feature as Feature);
    await page.goto(`/#/settings/${t.id}`);
    await expect.soft(page.locator('.set-tab[aria-current="page"]'), t.id).toContainText(on ? t.label : 'Sync');
    expect.soft(errs, `errors once ${t.id} is open`).toEqual([]);
  }
  await page.waitForLoadState('networkidle');
  expect(errs).toEqual([]);
});

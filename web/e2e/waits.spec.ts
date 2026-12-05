// What waits shows when the page opens (GB-42): the header fetches origin
// once, in the background (POST /api/remotes/origin/fetch?quiet=1), and
// says what waits to be received and sent, release records too. The e2e
// board's origin can't be read: each test answers the fetch itself. The
// fetch's counts are surface/http's TestQuietFetch.
import { expect, test, type Page, type Route } from '@playwright/test';
import { errors, identity, issue } from './board';

const fetchURL = /\/api\/remotes\/origin\/fetch\?quiet=1$/;
const sync = (page: Page) => page.getByRole('banner').getByRole('link', { name: /^Sync:/ });

test('the header says what waits on origin, and the Sync page too, from one fetch', async ({ page }) => {
  const errs = errors(page);
  let asked = 0;
  await page.route(fetchURL, (r) => {
    asked++;
    return r.fulfill({ json: { remote: 'origin', action: 'fetch', issues: { receive: 2, send: 0 }, people: { receive: 0, send: 0 }, releases: { receive: 1, send: 1 } } });
  });
  await page.goto('/#/');
  await expect(sync(page)).toHaveAttribute('aria-label', /3 to receive · 1 to send/);
  // the pills give way to the badge of a sync that failed, which an earlier
  // spec's sync can leave on this board: the label says the counts either way
  if ((await sync(page).locator('.gb-fbadge').count()) === 0) {
    await expect(page.getByTestId('sync-receive')).toHaveText('3');
    await expect(page.getByTestId('sync-send')).toHaveText('1');
  }
  await sync(page).click();
  const row = page.getByRole('row').filter({ hasText: 'release record' });
  await expect(row).toContainText('origin');
  await expect(row).toContainText('2 to receive');
  await expect(row).toContainText('1 release record to send · 1 to receive');
  await page.goto('/#/inbox');
  await page.waitForLoadState('networkidle');
  expect(asked).toBe(1); // once a page load, whatever the pages opened after
  expect(errs).toEqual([]);
});

test('an origin that can’t be read says nothing on open', async ({ page }) => {
  const errs = errors(page);
  let asked = 0;
  await page.route(fetchURL, (r) => {
    asked++;
    return r.fulfill({ status: 500, json: { code: 'internal', message: "git ls-remote: origin can't be read" } });
  });
  await page.goto('/#/');
  await expect.poll(() => asked).toBe(1);
  await page.waitForLoadState('networkidle');
  await expect(page.getByRole('alert').filter({ hasText: /origin|ls-remote/ })).toHaveCount(0);
  await expect(sync(page)).not.toHaveAttribute('aria-label', /to receive|to send/);
  await expect(page.getByTestId('sync-receive')).toHaveCount(0);
  expect(errs).toEqual([]);
});

test('the board shows before origin answers', async ({ page, request }) => {
  await identity(request);
  await issue(request, 'Shown before the fetch', [], ['e2ewaits']);
  let held: Route | undefined;
  await page.route(fetchURL, (r) => void (held = r));
  // by its label: the board of a whole run holds more issues than a page shows
  await page.goto('/#/?filter=' + encodeURIComponent('label:e2ewaits'));
  await expect(page.getByText('Shown before the fetch').filter({ visible: true }).first()).toBeVisible();
  await expect.poll(() => !!held).toBe(true);
  await expect(sync(page)).not.toHaveAttribute('aria-label', /to receive/); // still waiting on origin
  await held!.fulfill({ json: { remote: 'origin', action: 'fetch', issues: { receive: 4, send: 0 }, people: { receive: 0, send: 0 }, releases: { receive: 0, send: 0 } } });
  await expect(sync(page)).toHaveAttribute('aria-label', /4 to receive/);
});

// The page without a server (GB-66): once a page opened under the
// service worker (public/sw.js), a reload with no network shows the last
// board, read only. A list the page can't answer itself says it needs the
// server.
import { expect, test } from '@playwright/test';
import { errors, identity, issue } from './board';

test('offline, a reload shows the last board, and a list only the server answers says so', async ({ page, context, request }) => {
  const errs = errors(page);
  await identity(request);
  const label = `e2eoffline${Date.now().toString(36)}`;
  await issue(request, 'E2E offline card', [], [label]);
  await page.goto(`/#/?filter=${encodeURIComponent(`label:${label}`)}`);
  await expect(page.getByText('E2E offline card')).toBeVisible();
  // the worker runs after the first open. The second open is under it,
  // and keeps what it asks.
  await page.evaluate(() => navigator.serviceWorker.ready.then(() => undefined));
  await page.reload();
  await expect(page.getByText('E2E offline card')).toBeVisible();
  await expect.poll(() => page.evaluate(() => !!navigator.serviceWorker.controller)).toBe(true);
  await page.waitForLoadState('networkidle');
  await context.setOffline(true);
  try {
    await page.reload();
    await expect(page.getByText('E2E offline card')).toBeVisible();
    // free text: the server's alone (local/query.ts)
    await page.goto(`/#/?filter=${encodeURIComponent('offline card')}`);
    await expect(page.getByRole('alert').filter({ hasText: 'This list needs the server' })).toBeVisible();
  } finally {
    await context.setOffline(false);
  }
  expect(errs).toEqual([]);
});

// A tab keeps its page code over an upgrade (1001601's sign-off fix "did
// not work" in a tab loaded before it). After the live stream reconnects,
// the page reads its HTML again and offers Reload when the entry script
// is another one.
import { expect, test } from '@playwright/test';

test('a server back on another build offers Reload', async ({ page }) => {
  // the first stream ends at once, as on a server's restart: the browser reconnects
  let streams = 0;
  await page.route('**/api/events*', (r) => (streams++ === 0 ? r.fulfill({ status: 200, contentType: 'text/event-stream', body: 'retry: 200\n\n' }) : r.continue()));
  // the page's own HTML, asked again by fetch: another entry script
  await page.route('**/*', (r) => {
    const q = r.request();
    if (q.resourceType() !== 'fetch' || new URL(q.url()).pathname !== '/') return r.fallback();
    return r.fulfill({ contentType: 'text/html', body: '<!doctype html><script type="module" crossorigin src="/assets/index-another.js"></script>' });
  });
  await page.goto('/#/');
  await expect(page.getByTestId('new-build')).toContainText('A new version of git-board is installed', { timeout: 15000 });
  await expect(page.getByTestId('new-build').getByRole('button', { name: 'Reload' })).toBeVisible();
});

test('the same build after a reconnection shows nothing', async ({ page }) => {
  let streams = 0;
  await page.route('**/api/events*', (r) => (streams++ === 0 ? r.fulfill({ status: 200, contentType: 'text/event-stream', body: 'retry: 200\n\n' }) : r.continue()));
  const asked = page.waitForRequest((q) => q.resourceType() === 'fetch' && new URL(q.url()).pathname === '/');
  await page.goto('/#/');
  await asked;
  await expect(page.getByRole('link', { name: /^Sync/ })).toBeVisible();
  await expect(page.getByTestId('new-build')).toHaveCount(0);
});

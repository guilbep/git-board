// How old the board is, on the Issues page: said, read again by a press, and
// read by itself when it is due. The server's part is app/forgeread_test.go.
import { expect, test, type Page } from '@playwright/test';
import { errors } from './board';

const hours = (n: number) => new Date(Date.now() - n * 3_600_000).toISOString();

async function aged(page: Page, readAt: string | undefined, alone = true) {
  const seen = { due: 0, posts: [] as unknown[], readAt };
  await page.route('**/api/sync', async (r) => {
    if (r.request().method() === 'POST') {
      seen.posts.push(r.request().postDataJSON());
      seen.readAt = new Date().toISOString();
      return r.fulfill({ status: 202, json: { id: '1', state: 'done', scope: 'all', way: 'pull', steps: [] } });
    }
    const forges = [
      { name: 'gh', kind: 'github', project: 'o/app', host: 'github.com', sync: true, way: 'both', read_at: seen.readAt },
      { name: 'copy', kind: 'gitlab', project: 'g/app', host: 'gitlab.com', sync: true, way: 'push' },
    ];
    return r.fulfill({ json: { forges, remotes: [], run: null, alone } });
  });
  await page.route('**/api/sync/read', (r) => {
    seen.due++;
    return r.fulfill({ status: 202, json: { reading: true } });
  });
  return seen;
}

for (const width of [1440, 390]) {
  test(`the board says its age, and a press reads the forge: ${width}`, async ({ page }) => {
    const errs = errors(page);
    await page.setViewportSize({ width, height: 844 });
    const seen = await aged(page, hours(50));
    await page.goto('/');
    const age = page.getByRole('button', { name: 'GitHub read 2 d ago. Read it now, send nothing' });
    await expect(age).toBeVisible();
    await expect.poll(() => seen.due).toBe(1); // due: read by itself
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    await page.screenshot({ path: test.info().outputPath(`age-${width}.png`) });
    await age.click();
    await expect(page.getByRole('button', { name: /^GitHub read just now/ })).toBeVisible();
    expect(seen.posts).toEqual([{ scope: 'all', way: 'pull' }]);
    expect(errs).toEqual([]);
  });
}

test('it reads nothing by itself before it is due, when it was never read, or when that is off', async ({ page }) => {
  for (const [at, alone, says] of [[hours(0.1), true, /read 6 min ago/], [undefined, true, /never read here/], [hours(50), false, /read 2 d ago/]] as const) {
    const seen = await aged(page, at, alone);
    const waits = page.waitForResponse('**/api/sync');
    await page.goto('about:blank');
    await page.goto('/');
    await waits;
    await expect(page.getByRole('button', { name: says })).toBeVisible();
    await page.waitForTimeout(1500); // longer than the header waits before it looks
    expect(seen.due).toBe(0);
    await page.unrouteAll();
  }
});

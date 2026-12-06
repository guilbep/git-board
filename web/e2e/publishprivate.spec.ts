// Settings › Sync's box for [forges] publish-private: off by default, a
// tick writes the key (PATCH /api/config), and a note that names the key
// names the box instead (forPage, web/src/api/error.ts). The board is
// shared by the whole run: the file is put back as it was.
import { expect, test } from '@playwright/test';
import { boardFile, errors } from './board';

const label = "Publish what came from a project that isn't public";

test('the publish-private box writes the key', async ({ page, request }) => {
  const errs = errors(page);
  const before = (await (await request.get('/api/config')).json()) as { text: string; version: string };
  try {
    await page.goto('/#/settings/sync');
    const box = page.getByRole('checkbox', { name: label });
    await expect(box).not.toBeChecked();
    await box.check();
    await expect.poll(() => boardFile()).toMatch(/publish-private = true/);
    await page.reload();
    await expect(page.getByRole('checkbox', { name: label })).toBeChecked();
    await page.getByRole('checkbox', { name: label }).uncheck();
    await expect.poll(() => boardFile()).toMatch(/publish-private = false/);
  } finally {
    const now = (await (await request.get('/api/config')).json()) as { version: string };
    const back = await request.put('/api/config', { data: { text: before.text }, headers: { 'If-Match': `"${now.version}"` } });
    expect(back.ok(), await back.text()).toBeTruthy();
  }
  expect(errs).toEqual([]);
});

// a run's kept note, as the server words it: the page names the box
test('the kept note names the box, not the key', async ({ page }) => {
  const errs = errors(page);
  await page.route('**/api/sync', async (route) => {
    if (route.request().method() !== 'GET') return route.continue();
    const res = await route.fetch();
    const st = await res.json();
    const at = new Date().toISOString();
    st.run = {
      id: '9', scope: 'forges', way: 'sync', dry_run: true, started_at: at, ended_at: at, state: 'done', tallies: [],
      steps: [{ forge: 'gitlab', way: 'push', what: 'kept', line: "1 issue keeps something off this project: it came from a project that isn't public. publish-private under [forges] in the configuration sends it" }],
    };
    await route.fulfill({ response: res, json: st });
  });
  await page.goto('/#/settings/sync');
  await page.getByText(/^Notes \(1\)$/).click();
  await expect(page.getByText(`Tick “${label}”, in Settings › Sync, to send it`)).toBeVisible();
  await expect(page.getByText('publish-private under [forges]')).toHaveCount(0);
  expect(errs).toEqual([]);
});

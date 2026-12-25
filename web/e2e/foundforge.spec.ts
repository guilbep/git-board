// A forge found in the remotes, on a board with no [forges] (0bf510fe):
// with a token GitHub takes, Settings › Sync lists it and the header has
// no pill; with a token GitHub refuses, it is still listed, the header
// shows the red pill and a sync is held back on the login. No route is
// answered here: serve.mjs's found boards (E2E_PORT + 4 and + 8) and the
// fake GitHub answer, so the server's own look is what the page shows.
import { expect, test, type Page } from '@playwright/test';
import { errors } from './board';

const at = (n: number) => `http://127.0.0.1:${Number(process.env.E2E_PORT ?? '18421') + n}`;
const found = at(4); // the fake GitHub takes its token
const refused = at(8); // the fake GitHub answers 401 to its token

async function forgeRow(page: Page, board: string) {
  await page.goto(`${board}/#/settings/sync`);
  const row = page.locator('tr', { hasText: 'found in the remotes' });
  await expect(row).toHaveCount(1);
  await expect(row).toContainText('o/r');
}

test('a found forge whose token GitHub takes: listed, no pill', async ({ page }) => {
  const errs = errors(page);
  await forgeRow(page, found);
  await expect(page.locator('a.gb-sync')).toBeVisible();
  await expect(page.getByTestId('login-pill')).toHaveCount(0);
  expect(errs).toEqual([]);
});

test('a found forge whose token GitHub refuses: still listed, the pill, no sync', async ({ page, request }) => {
  const errs = errors(page);
  await forgeRow(page, refused);
  const pill = page.getByTestId('login-pill');
  await expect(pill).toHaveText('GitHub: log in');
  await expect(pill).toHaveCSS('font-weight', '700');
  await page.locator('.sy-run').getByRole('button', { name: 'Sync', exact: true }).click();
  await expect(page.getByRole('dialog', { name: 'Send these changes?' })).toHaveCount(0); // it stops before any look
  await expect(page.getByTestId('login-block')).toContainText('GitHub refused your token');
  // the server's side: no run, the login refused, the forge the remote's
  const st = await (await request.get(`${refused}/api/sync`)).json();
  expect(st.run).toBeNull();
  expect(st.logins).toEqual([expect.objectContaining({ kind: 'github', state: 'refused' })]);
  expect(st.forges).toEqual([expect.objectContaining({ project: 'o/r', discovered: true, sync: true })]);
  // and a run asked of the server is refused with the login error
  const r = await request.post(`${refused}/api/sync`, { data: { scope: 'all' } });
  expect(r.status()).toBe(409);
  expect(await r.json()).toMatchObject({ code: 'login' });
  expect(errs).toEqual([]);
});

// A bad login (7226651): GET /api/sync's logins show one pill beside
// Sync, and the Sync page holds a run back with the login button; after
// the login, the run starts by itself, once. The test answers the
// routes (the server's own state is proved in surface/http TestLogins),
// so no other spec sees a bad login.
import { expect, test, type Page } from '@playwright/test';
import { errors } from './board';

const refused = { forge: 'github', kind: 'github', host: 'github.com', state: 'refused', device: true };

async function fake(page: Page) {
  const s = { bad: true, runs: [] as unknown[], asked: false };
  await page.route('**/api/sync', async (r) => {
    if (r.request().method() === 'POST') {
      s.runs.push(r.request().postDataJSON());
      return r.fulfill({ status: 409, json: { code: 'busy', message: 'the test starts no run' } });
    }
    const res = await r.fetch();
    const json = await res.json();
    return r.fulfill({ response: res, json: s.bad ? { ...json, logins: [refused] } : json });
  });
  const flow = { forge: 'github', state: 'waiting', user_code: 'WXYZ-0001', verification_uri: 'https://github.com/login/device' };
  await page.route('**/api/forges/auth/device', (r) => {
    if (r.request().method() === 'POST') {
      s.asked = true;
      return r.fulfill({ status: 202, json: flow });
    }
    if (!s.asked) return r.fulfill({ json: { state: 'none' } });
    s.bad = false; // the server looked again: the login is good
    return r.fulfill({ json: { ...flow, state: 'done', login: 'ada' } });
  });
  await page.addInitScript(() => (window.open = () => null));
  return s;
}

test('a refused token shows one pill, and its click logs in', async ({ page }) => {
  const errs = errors(page);
  const s = await fake(page);
  await page.goto('/#/');
  const pill = page.getByTestId('login-pill');
  await expect(pill).toHaveText('GitHub: log in');
  await expect(pill).toHaveCSS('font-weight', '700'); // the red pill's style reaches the button (ea8f70e)
  await pill.click();
  await expect(page.getByTestId('device').last()).toContainText('WXYZ-0001');
  await expect(pill).toHaveCount(0, { timeout: 15000 }); // done: the server's good login takes the pill, and its dialog, away
  expect(s.runs).toEqual([]);
  expect(errs).toEqual([]);
});

test('a good login shows no pill', async ({ page }) => {
  const errs = errors(page);
  await page.goto('/#/');
  await expect(page.getByRole('link', { name: /^Sync/ })).toBeVisible();
  await expect(page.getByTestId('login-pill')).toHaveCount(0);
  expect(errs).toEqual([]);
});

test('the sync holds back on a refused token, and starts once after the login', async ({ page }) => {
  const errs = errors(page);
  const s = await fake(page);
  await page.goto('/#/settings/sync');
  await page.locator('.sy-run').getByRole('button', { name: 'Check', exact: true }).click();
  const box = page.getByTestId('login-block');
  await expect(box).toContainText('GitHub refused your token');
  expect(s.runs).toEqual([]);
  await box.getByRole('button', { name: 'Log in with GitHub' }).click();
  await expect.poll(() => s.runs.length, { timeout: 15000 }).toBe(1);
  await expect(box).toHaveCount(0);
  expect(errs).toEqual([]);
});

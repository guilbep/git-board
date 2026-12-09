// Settings › Sync: "Log in, and log Docker in to ghcr.io" is the login in
// the browser, asked with packages; done, the page says docker is logged
// in. The test answers the routes: the flow itself is proved in app
// (TestDeviceLogin) with a fake GitHub and a fake docker.
import { expect, test } from '@playwright/test';

test('the packages login asks for packages and says docker is logged in', async ({ page }) => {
  const errs: Error[] = [];
  page.on('pageerror', (e) => errs.push(e));
  let asked: unknown;
  const flow = { forge: 'github', state: 'waiting', user_code: 'ABCD-1234', verification_uri: 'https://github.com/login/device' };
  await page.route('**/api/forges/auth', (r) =>
    r.fulfill({ json: { items: [{ name: 'github', kind: 'github', host: 'github.com', project: 'acme/app', sync: true, way: 'both', device: true, tokens: [{ login: '', role: 'you', found: false }] }] } }),
  );
  await page.route('**/api/forges/auth/device', (r) => {
    if (r.request().method() === 'POST') {
      asked = r.request().postDataJSON();
      return r.fulfill({ status: 202, json: flow });
    }
    return r.fulfill({ json: asked ? { ...flow, state: 'done', login: 'ada', docker: 'ghcr.io' } : { state: 'none' } });
  });
  await page.addInitScript(() => (window.open = () => null));
  await page.goto('/#/settings/sync');
  await page.getByRole('button', { name: 'Log in, and log Docker in to ghcr.io' }).click();
  await expect(page.getByTestId('device')).toContainText('Docker is logged in to ghcr.io as ada', { timeout: 15000 });
  expect(asked).toEqual({ forge: 'github', packages: true });
  expect(errs).toEqual([]);
});

// A good login shows nothing loud (ea8f70e): on a row whose token the
// forge took, the two logins are quiet links, no red button.
test('a row whose token works has no login button, only quiet links', async ({ page }) => {
  await page.route('**/api/forges/auth', (r) =>
    r.fulfill({ json: { items: [{ name: 'github', kind: 'github', host: 'github.com', project: 'acme/app', sync: true, way: 'both', device: true, tokens: [{ login: 'ada', role: 'you', found: true, source: "gh's login", owner: 'ada' }] }] } }),
  );
  await page.goto('/#/settings/sync');
  await expect(page.getByText("found (gh's login), it is ada's")).toBeVisible();
  await expect(page.getByRole('button', { name: 'Log in with GitHub' })).toHaveCount(0);
  await expect(page.getByRole('button', { name: 'Log in again' })).toHaveClass(/gb-linkbtn/);
  await expect(page.getByRole('button', { name: 'Log Docker in to ghcr.io', exact: true })).toHaveClass(/gb-linkbtn/);
});

// A board on a server where people log in at the forge: each is who the forge
// says, and sees and does here what they may there.
import { expect, test, type Page } from '@playwright/test';
import { errors } from './board';

test.use({ actionTimeout: 5000 });
const board = `http://127.0.0.1:${Number(process.env.E2E_PORT ?? '18421') + 13}`;

async function login(page: Page, who: string, path = '') {
  await page.goto(`${board}/${path}`);
  await expect(page.getByRole('heading', { name: 'Log in to see this board' })).toBeVisible();
  await page.getByRole('link', { name: 'Log in' }).click();
  await page.getByRole('link', { name: who, exact: true }).click();
}

test('one who sees only the issues writes one and a comment, and sets no field', async ({ page }) => {
  const errs = errors(page);
  await login(page, 'guest', '#/?filter=is:open');
  await expect(page).toHaveURL(/filter=is:open/); // where they were going
  await expect(page.getByText('Fold the map')).toBeVisible();
  await expect(page.getByRole('link', { name: 'Releases' })).toHaveCount(0);

  // the cycle shows, with no button, to one who has written nothing yet
  await page.getByText('Fold the map').first().click();
  await expect(page.getByRole('region', { name: 'The cycle' })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Accept without criteria' })).toHaveCount(0);
  await page.keyboard.press('Escape');

  const title = `Unfold it ${Date.now()}`;
  await page.getByRole('button', { name: /New issue/ }).first().click();
  const dialog = page.getByRole('dialog', { name: /New issue/ });
  await expect(dialog).toContainText('Created as Gus Guest');
  await expect(dialog.getByRole('heading', { name: 'Fields' })).toHaveCount(0);
  await dialog.getByLabel('Title (required)').fill(title);
  await dialog.getByRole('button', { name: 'Create', exact: true }).click();
  const panel = page.locator('.gb-panel');
  await expect(panel.getByRole('group', { name: 'Fields' }).getByRole('button').first()).toBeDisabled();
  await panel.getByRole('textbox', { name: 'Comment' }).fill('Is it wet?');
  await panel.getByRole('button', { name: 'Comment', exact: true }).click();
  await expect(panel.getByText('Is it wet?')).toBeVisible();
  await expect(panel.getByRole('button', { name: 'Close issue' })).toHaveCount(0);

  await page.goto(`${board}/#/settings/you`);
  await expect(page.getByText('logged in as guest')).toBeVisible();
  await page.getByRole('button', { name: 'Log out' }).first().click();
  await expect(page.getByRole('heading', { name: 'You are logged out' })).toBeVisible();
  // nothing of the board stays in the browser for the next person
  await page.goto(`${board}/`);
  await expect(page.getByRole('heading', { name: 'Log in to see this board' })).toBeVisible();
  expect(await page.evaluate(() => document.body.innerText)).not.toContain('Fold the map');
  // the browser logs each refused request itself; the page must not
  expect(errs.filter((e) => !/Failed to load resource/.test(e.message))).toEqual([]);
});

test('one who pushes sets the fields, and a role does it without the code', async ({ page }) => {
  await login(page, 'dev');
  await expect(page.getByRole('link', { name: 'Releases' })).toBeVisible();
  await page.context().clearCookies();
  await login(page, 'lead');
  await page.getByText('Fold the map').first().click();
  const fields = page.locator('.gb-panel').getByRole('group', { name: 'Fields' });
  await expect(fields.getByRole('button').first()).toBeEnabled();
  await expect(page.getByRole('link', { name: 'Releases' })).toHaveCount(0);
});

test('one to whom the forge does not show the project sees nothing of it', async ({ page }) => {
  await login(page, 'stranger');
  await expect(page.getByRole('heading', { name: 'There is no project here for you' })).toBeVisible();
  await page.goto(`${board}/`);
  await expect(page.getByRole('heading', { name: 'Log in to see this board' })).toBeVisible();
});

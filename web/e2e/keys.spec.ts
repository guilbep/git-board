// Settings › Keys: someone's key is added, ends and goes, in the signers file
// of the repository, and the page says that it does not count yet.
import { expect, test } from '@playwright/test';
import { existsSync, readFileSync, rmSync } from 'node:fs';
import { join } from 'node:path';

const key = 'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIHpy8X1LYBF/GdU1ZUy9NB02fucGqaqUKMsRcjlwhaca';
const signers = () => join(process.env.E2E_DIR ?? '', 'repo', '.allowed_signers');

test.afterEach(() => rmSync(signers(), { force: true }));

test('A key is added, ends, and goes', async ({ page }) => {
  expect(existsSync(signers())).toBe(false);
  await page.goto('/#/settings/keys');
  await expect(page.getByRole('heading', { name: 'Keys' })).toBeVisible();
  await expect(page.getByText('Nobody yet')).toBeVisible();
  await page.getByRole('button', { name: 'Add someone’s key' }).click();
  await page.getByLabel('Login').fill('coder@alice');
  await page.getByLabel('Public key').fill(key);
  await page.getByRole('button', { name: 'Add the key' }).click();
  await expect(page.getByText('The agent coder of alice')).toBeVisible();
  await expect(page.getByTestId('keys-not-on-base')).toBeVisible();
  expect(readFileSync(signers(), 'utf8')).toContain(`coder@alice namespaces="git-board-change" ${key}`);

  // nothing goes with one click
  const mine = page.locator('[data-key="coder@alice"]');
  await mine.getByRole('button', { name: /^End or remove/ }).click();
  await mine.getByRole('button', { name: 'End it after today' }).click();
  await expect(mine.getByText(/until 2\d{3}-/)).toBeVisible();
  await mine.getByRole('button', { name: /^End or remove/ }).click();
  await mine.getByRole('button', { name: 'Remove it' }).click();
  await expect(page.getByText('Nobody yet')).toBeVisible();
  expect(readFileSync(signers(), 'utf8')).not.toContain('ssh-');
});

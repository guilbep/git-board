// A Library: the boards of a group on a server, where people log in at the
// forge and see the projects that it shows them, and no other.
import { execFileSync } from 'node:child_process';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { expect, test, type Page } from '@playwright/test';
import { errors } from './board';

test.use({ actionTimeout: 5000 });
const port = Number(process.env.E2E_PORT ?? '18421');
const bin = join(import.meta.dirname, '.bin/git-board');
const at = `http://127.0.0.1:${port + 15}`;

async function login(page: Page, who: string, path = '/') {
  await page.goto(at + path);
  await page.getByRole('link', { name: 'Log in' }).click();
  await page.getByRole('link', { name: who, exact: true }).click();
}

const boards = (page: Page) => page.locator('section').filter({ has: page.getByRole('heading', { name: 'Boards' }) }).getByRole('article');

test('one without a clone writes an issue and a comment, that reach the forge', async ({ page }) => {
  const errs = errors(page);
  await login(page, 'guest');
  await expect(page.getByRole('heading', { name: 'Nothing waits for you' })).toBeVisible();
  await expect(boards(page)).toHaveCount(1);
  await expect(boards(page)).toContainText('Maps of the lake');
  await page.getByRole('link', { name: 'lab/maps' }).click();
  await expect(page).toHaveURL(`${at}/r/lab/maps/#/`);
  await expect(page.getByText('Fold the map')).toBeVisible();
  await expect(page.getByRole('link', { name: 'Releases' })).toHaveCount(0);

  const title = `From a guest ${Date.now()}`;
  await page.getByRole('button', { name: /New issue/ }).first().click();
  const dialog = page.getByRole('dialog', { name: /New issue/ });
  await expect(dialog).toContainText('Created as Gus Guest');
  await dialog.getByLabel('Title (required)').fill(title);
  await dialog.getByRole('button', { name: 'Create', exact: true }).click();
  const panel = page.locator('.gb-panel');
  await panel.getByRole('textbox', { name: 'Comment' }).fill('Is it wet?');
  await panel.getByRole('button', { name: 'Comment', exact: true }).click();
  await expect(panel.getByText('Is it wet?')).toBeVisible();

  // at the forge within seconds: the clone of a developer takes it there
  const work = join(tmpdir(), `git-board-e2e-${port}`);
  const clone = { cwd: join(work, 'group-1'), env: { ...process.env, HOME: join(work, 'home'), GIT_CONFIG_NOSYSTEM: '1' } };
  const pulled = () => {
    execFileSync(bin, ['pull'], clone);
    return execFileSync(bin, ['ls', '--json'], clone).toString();
  };
  await expect.poll(pulled, { timeout: 15_000 }).toContain(title);

  await page.keyboard.press('Escape'); // the issue's panel
  await page.getByRole('link', { name: 'All boards' }).click();
  await page.getByRole('searchbox').fill('From a guest');
  await expect(page.getByRole('region', { name: 'Found' }).getByRole('link', { name: title })).toBeVisible();
  await page.getByRole('button', { name: 'Log out' }).click();
  await expect(page.getByRole('heading', { name: 'You are logged out' })).toBeVisible();
  await page.goto(`${at}/r/lab/maps/`);
  await expect(page.getByRole('heading', { name: 'Log in to see this board' })).toBeVisible();
  expect(errs.filter((e) => !/Failed to load resource/.test(e.message))).toEqual([]);
});

test('each sees what the forge shows them, and what waits for them', async ({ page }) => {
  await login(page, 'dev', '/r/lab/maps/#/insights');
  await expect(page).toHaveURL(`${at}/r/lab/maps/#/insights`); // where they were going
  await page.goto(`${at}/`);
  await expect(page.getByRole('heading', { name: '2 issues wait for you' })).toBeVisible();
  await expect(boards(page)).toHaveCount(2);
  await expect(page.getByText('exam')).toHaveCount(0);
  await page.getByRole('link', { name: 'Open Dry the samples' }).click();
  await expect(page.getByRole('heading', { name: 'Dry the samples' }).first()).toBeVisible();

  // its releases are to read
  await page.goto(`${at}/r/lab/maps/#/releases`);
  await page.getByRole('link', { name: 'v1.0.0' }).click();
  await expect(page.getByRole('heading', { name: 'v1.0.0' })).toBeVisible();
  await expect(page.getByRole('button', { name: /Mark as bad|Edit notes|Comment/ })).toHaveCount(0);

  // a project without a board gets one from who pushes there
  await page.goto(`${at}/`);
  await page.getByRole('button', { name: 'Show them' }).click();
  await expect(page.getByText('lab/exam')).toHaveCount(0);
  await page.getByRole('button', { name: 'Start a board for lab/paper' }).click();
  await expect(page).toHaveURL(`${at}/r/lab/paper/#/`);
  await expect(page.getByRole('button', { name: /New issue/ }).first()).toBeVisible();
  await page.goto(`${at}/`);
  await expect(boards(page)).toHaveCount(3);

  // one that is not theirs, and one that is not there, say the same
  const said: string[] = [];
  for (const path of ['lab/exam', 'lab/none']) {
    await page.goto(`${at}/r/${path}/`);
    await expect(page.getByRole('heading', { name: 'This project is not shown to you' })).toBeVisible();
    said.push(await page.locator('main').innerText());
  }
  expect(said[0]).toBe(said[1]);
});

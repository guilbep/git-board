// Settings › Sync › Start over (route 75): take origin's board, give
// origin this one, or empty this clone's (a typed word first), each
// confirmed first, then the report: the refs, the
// bundle, the person to choose again. A refusal of the reset guard points
// to the section. Each test answers the routes itself and never lets one
// through: the e2e board's origin can't be read, and a start-over through
// to the server would replace the e2e board. The routes themselves are
// surface/http's TestStartOver.
import { expect, test, type Page } from '@playwright/test';
import { errors } from './board';

const startURL = /\/api\/remotes\/origin\/start-over$/;

// the sync as these tests need it, whatever earlier specs left: an origin
// remote, no run going
async function syncWithOrigin(page: Page) {
  await page.route('**/api/sync', async (route) => {
    if (route.request().method() !== 'GET') return route.fulfill({ status: 409, json: { code: 'busy', message: 'not in this spec' } });
    const res = await route.fetch();
    const st = await res.json();
    await route.fulfill({ response: res, json: { ...st, remotes: ['origin'], run: null } });
  });
  await page.route(/\/api\/remotes\/origin\/fetch\?quiet=1$/, (r) =>
    r.fulfill({ json: { remote: 'origin', action: 'fetch', issues: { receive: 0, send: 0 }, people: { receive: 0, send: 0 }, releases: { receive: 0, send: 0 } } }));
}

test('take origin’s board: confirmed first, then the report with its bundle', async ({ page }) => {
  const errs = errors(page);
  await syncWithOrigin(page);
  const asked: unknown[] = [];
  await page.route(startURL, (r) => {
    asked.push(r.request().postDataJSON());
    return r.fulfill({ json: { remote: 'origin', way: 'take', deleted: 12, backup: '/repo/.git/board-backup-20261205-150405.000.bundle', me: true } });
  });
  await page.goto('/#/settings/sync');
  const section = page.locator('#start-over');
  await section.getByText('Start over', { exact: true }).click();
  await section.getByRole('button', { name: "Take origin's board" }).click();
  const dialog = page.getByRole('dialog', { name: /Take origin's board\?/ });
  await expect(dialog).toContainText("This clone's board is replaced by origin's");
  await expect(dialog).toContainText('A bundle in the git directory keeps the old board first');
  expect(asked).toEqual([]); // nothing before the confirmation
  await dialog.getByRole('button', { name: "Take origin's board" }).click();
  const report = section.getByRole('status');
  await expect(report).toContainText("Took origin's board: 12 refs changed here.");
  await expect(report).toContainText('board-backup-20261205-150405.000.bundle');
  await expect(report.getByRole('link', { name: 'Settings › You' })).toHaveAttribute('href', /#\/settings\/you$/);
  expect(asked).toEqual([{ way: 'take' }]);
  expect(errs).toEqual([]);
});

test('give origin this board, refused: the server’s reason, no command', async ({ page }) => {
  const errs = errors(page);
  await syncWithOrigin(page);
  let asked = 0;
  await page.route(startURL, (r) => {
    asked++;
    return r.fulfill({ status: 500, json: { code: 'internal', message: "no start-over here to push: this clone's board didn't start over; git board reset --hard first" } });
  });
  await page.goto('/#/settings/sync');
  const section = page.locator('#start-over');
  await section.getByText('Start over', { exact: true }).click();
  await section.getByRole('button', { name: 'Give origin this board' }).click();
  const dialog = page.getByRole('dialog', { name: /Give origin this board\?/ });
  await expect(dialog).toContainText("origin's board is replaced by this clone's, for every clone");
  await dialog.getByRole('button', { name: 'Give origin this board' }).click();
  const alert = section.getByRole('alert');
  await expect(alert).toContainText("this clone's board didn't start over");
  await expect(alert).toContainText("Empty this clone's board, in Settings › Sync › Start over, first");
  await expect(alert).not.toContainText('git board');
  expect(asked).toBe(1);
  expect(errs).toEqual([]);
});

test('empty this clone’s board: the word typed first, then the report and what comes next', async ({ page }) => {
  const errs = errors(page);
  await syncWithOrigin(page);
  const asked: unknown[] = [];
  await page.route(startURL, (r) => {
    asked.push(r.request().postDataJSON());
    return r.fulfill({ json: { remote: 'origin', way: 'empty', deleted: 9, backup: '/repo/.git/board-backup-20261205-160000.000.bundle', me: false } });
  });
  await page.goto('/#/settings/sync');
  const section = page.locator('#start-over');
  await section.getByText('Start over', { exact: true }).click();
  await section.getByRole('button', { name: "Empty this clone's board" }).click();
  const dialog = page.getByRole('dialog', { name: /Empty this clone's board\?/ });
  await expect(dialog).toContainText("Every issue, person, sync link and release record of this clone's board goes. A bundle keeps them. Nothing on origin changes.");
  await expect(dialog).toContainText("give origin this board to start over for every clone, or take origin's board to undo");
  const go = dialog.getByRole('button', { name: "Empty this clone's board" });
  await expect(go).toBeDisabled();
  const word = dialog.getByRole('textbox', { name: /Type empty to confirm/ });
  await word.fill('empt');
  await expect(go).toBeDisabled();
  await word.fill('empty');
  await expect(go).toBeEnabled();
  expect(asked).toEqual([]); // nothing before the confirmation
  await go.click();
  const report = section.getByRole('status');
  await expect(report).toContainText("Emptied this clone's board: 9 refs deleted here. Give origin this board next, or take origin's board to undo.");
  await expect(report).toContainText('board-backup-20261205-160000.000.bundle');
  expect(asked).toEqual([{ way: 'empty' }]);
  // opened again, the word is asked again
  await section.getByRole('button', { name: "Empty this clone's board" }).click();
  await expect(dialog.getByRole('button', { name: "Empty this clone's board" })).toBeDisabled();
  expect(errs).toEqual([]);
});

test('a pull refused by the reset guard points to Start over, open', async ({ page }) => {
  const errs = errors(page);
  await syncWithOrigin(page);
  await page.route(/\/api\/remotes\/origin\/pull$/, (r) =>
    r.fulfill({ status: 500, json: { code: 'internal', message: "origin's board was started over on 2026-12-05 15:04: git board reset --hard origin takes it" } }));
  await page.route(startURL, (r) => r.fulfill({ status: 500, json: { code: 'internal', message: 'not in this test' } }));
  await page.goto('/#/settings/sync');
  await page.getByRole('row').filter({ has: page.getByRole('button', { name: 'Pull' }) }).getByRole('button', { name: 'Pull' }).click();
  const row = page.getByRole('row').filter({ hasText: 'pull failed' });
  await expect(row).toContainText("Take origin's board, in Settings › Sync › Start over, takes it");
  await expect(row).not.toContainText('git board');
  await expect(page.locator('#start-over')).toHaveAttribute('open', '');
  await expect(page.locator('#start-over').getByRole('button', { name: "Take origin's board" })).toBeVisible();
  expect(errs).toEqual([]);
});

// A board kept elsewhere than git (serve.mjs's Markdown board,
// board.datastore = markdown:issues): Settings › Sync offers none of what
// the server refuses with 409 missing, each saying why (issue #82, ADR
// 0002, 3). On a git board, the same controls work as before. (Start over
// is the CLI's in v2: git board reset.)
import { expect, test } from '@playwright/test';
import { markdownBoard } from './board';

const md = markdownBoard;
const why = (what: string) => `${what} needs a board kept in git; this board is kept in Markdown files`;

test('a Markdown board: pull, push, fetch and ahead/behind are disabled, each saying why', async ({ page, request }) => {
  const errs: Error[] = [];
  page.on('pageerror', (e) => errs.push(e));
  await expect.poll(() => request.get(`${md}/api/board`).then((r) => r.ok(), () => false), { timeout: 30_000 }).toBe(true);
  expect((await (await request.get(`${md}/api/datastore`)).json()).replica).toBe(false);
  await page.goto(`${md}/#/settings/sync`);
  const origin = page.getByRole('row').filter({ has: page.getByText('origin', { exact: true }) });
  for (const [label, what] of [['Fetch', 'fetching the board from a remote'], ['Pull', 'pulling the board from a remote'], ['Push', 'pushing the board to a remote']] as const) {
    const b = origin.getByRole('button', { name: label, exact: true });
    await expect(b).toBeDisabled();
    await expect(b).toHaveAttribute('title', why(what));
  }
  const line = origin.getByText('Not compared: the board is kept in Markdown files');
  await expect(line).toHaveAttribute('aria-disabled', 'true');
  await expect(line).toHaveAttribute('title', why('comparing the board with a remote'));
  expect(errs).toEqual([]);
});

test('a git board: the same controls are enabled', async ({ page }) => {
  await page.goto('/#/settings/sync');
  const origin = page.getByRole('row').filter({ has: page.getByText('origin', { exact: true }) });
  // each says what it does, never a command (the web app names no terminal)
  for (const [label, title] of [
    ['Fetch', 'Compare the board with this remote: nothing changes here'],
    ['Pull', 'Take this remote’s changes into the board'],
    ['Push', 'Send the board’s changes to this remote'],
  ] as const) {
    const b = origin.getByRole('button', { name: label, exact: true });
    await expect(b).toBeEnabled();
    await expect(b).toHaveAttribute('title', title);
  }
});

// Settings › Datastore copies a board back: kept in Markdown, Git chosen,
// the copy goes from the Markdown folder into git, then git is kept. The
// e2e board stays on git: GET /api/datastore says Markdown, and the copy
// and the choice are answered here, so no spec after this one sees a
// change.
test('a board kept in Markdown copies back into git before it keeps git, saying what stays behind', async ({ page }) => {
  const errs: Error[] = [];
  page.on('pageerror', (e) => errs.push(e));
  const kept = { name: 'Markdown files', where: '/repo/issues', replica: false, counter: true };
  await page.route('**/api/datastore', (r) =>
    r.request().method() === 'GET'
      ? r.fulfill({ json: kept })
      : r.fulfill({ json: { name: 'git', where: 'git', replica: true, counter: true } }),
  );
  const calls: { method: string; body: unknown }[] = [];
  await page.route('**/api/datastore/copy', (r) => {
    calls.push({ method: 'POST', body: r.request().postDataJSON() });
    return r.fulfill({ json: { to: 'git', entities: 3, counter: false } });
  });
  page.on('request', (r) => r.url().endsWith('/api/datastore') && r.method() === 'PUT' && calls.push({ method: 'PUT', body: r.postDataJSON() }));
  await page.goto('/#/settings/datastore');
  await expect(page.getByRole('status').filter({ hasText: /^Kept in/ })).toContainText('Markdown files');
  await page.getByRole('radio', { name: /^Git/ }).check();
  const notes = page.getByTestId('ds-copy-notes');
  await expect(notes).toContainText('from the Markdown folder into git, with the same ids');
  await expect(notes).toContainText('The Markdown folder is left as it is.');
  await expect(notes).toContainText('A hand edit in a .md file that no write has read in yet stays behind.');
  await expect(notes).toContainText('Change any issue on the board first');
  await expect(page.getByRole('button', { name: 'Copy the board from the Markdown folder' })).toBeVisible();
  await page.getByRole('button', { name: 'Keep the board here' }).click();
  await expect(page.getByText('The board is kept in git from now on.')).toBeVisible();
  await expect(page.getByRole('status').filter({ hasText: /^Kept in/ })).toContainText('git');
  expect(calls).toEqual([
    { method: 'POST', body: { from: 'kept', to: 'git' } },
    { method: 'PUT', body: { value: 'git' } },
  ]);
  expect(errs).toEqual([]);
});

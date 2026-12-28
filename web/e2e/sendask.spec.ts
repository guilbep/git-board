// What a sync sends, asked before it sends (ADR 0008, section 8): one dialog for
// the forge popover, Settings › Sync and the Start page. Most tests answer
// the server's side themselves (fakesync.ts); the last two go through the
// real one, to a fake GitHub.
import { expect, test, type Page } from '@playwright/test';
import { errors, identity, issue, markdownBoard } from './board';
import { fakeSync, summary } from './fakesync';

const dialog = (page: Page) => page.getByRole('dialog', { name: 'Send these changes?' });
const sync = (page: Page) => page.locator('.sy-run').getByRole('button', { name: 'Sync', exact: true });

// a read still in flight ends before the test does: cut by its end, its
// route.fetch would fail the test
test.afterEach(({ page }) => page.unrouteAll({ behavior: 'wait' }));

test('it says where, who can read it and how much; the details; Cancel and Esc send nothing', async ({ page }) => {
  const errs = errors(page);
  const s = await fakeSync(page, { sending: summary() });
  await page.goto('/#/settings/sync');
  await sync(page).click();
  const d = dialog(page);
  await expect(d).toContainText('gh · GitHub · guilbep/git-board · public, everyone can read it');
  await expect(d).toContainText('1 issue created, 1 issue changed, 1 comment posted');
  await expect(d).toContainText('"old" can\'t be read, so nothing goes there (github: 404 Not Found)');
  await expect(d).toContainText('Then git push to origin · public, everyone can read it');
  await expect(d.getByText('"open" → "closed"')).toHaveCount(0);
  const details = d.getByRole('button', { name: 'See the details' });
  await details.click();
  await expect(d.getByText('"Login fails after a restart": status "open" → "closed"').first()).toBeVisible();
  await expect(d).not.toContainText('git board '); // no command on a page
  await expect(d.getByRole('button', { name: 'Hide the details' })).toHaveAttribute('aria-expanded', 'true');

  // the focus is in the dialog, and goes back to Sync
  expect(await page.evaluate(() => !!document.activeElement?.closest('dialog'))).toBe(true);
  await page.keyboard.press('Escape');
  await expect(d).toHaveCount(0);
  await expect(sync(page)).toBeFocused();
  await expect(page.getByRole('heading', { name: 'The sync waits for a yes' })).toBeVisible();
  await sync(page).click();
  await expect(d.getByRole('button', { name: 'See the details' })).toBeVisible(); // closed again
  await d.getByRole('button', { name: 'Cancel' }).click();
  await expect(d).toHaveCount(0);
  expect(s.posts).toHaveLength(2); // two looks, no answer
  expect(errs).toEqual([]);
});

test('Send confirms the summary, Only receive pulls, and nothing to send asks nothing', async ({ page }) => {
  const errs = errors(page);
  const s = await fakeSync(page, { sending: summary() });
  await page.goto('/#/settings/sync');
  await sync(page).click();
  await dialog(page).getByRole('button', { name: 'Send', exact: true }).click();
  await expect(dialog(page)).toHaveCount(0);
  await expect(page.getByRole('heading', { name: /The sync finished/ })).toBeVisible();
  const look = { scope: 'all', remote: 'origin', allow_create: false };
  expect(s.posts).toEqual([look, { confirm: 'SUMMARY1' }]);

  await sync(page).click();
  await dialog(page).getByRole('button', { name: 'Only receive' }).click();
  await expect(page.getByRole('heading', { name: /The sync finished/ })).toBeVisible();
  expect(s.posts.slice(2)).toEqual([look, { scope: 'all', remote: 'origin', way: 'pull' }]);

  s.sending = null;
  s.unsent = ['1 newer change waits: the next sync asks about it'];
  await sync(page).click();
  await expect(page.getByTestId('unsent')).toHaveText('1 newer change waits: the next sync asks about it.');
  await expect(dialog(page)).toHaveCount(0);
  expect(s.posts).toHaveLength(5);
  expect(errs).toEqual([]);
});

test('a summary that no longer holds asks again; another run keeps the question open', async ({ page }) => {
  const errs = errors(page);
  const s = await fakeSync(page, { sending: summary() });
  await page.goto('/#/settings/sync');
  await sync(page).click();
  const d = dialog(page);
  const send = d.getByRole('button', { name: 'Send', exact: true });
  s.refuse = { code: 'busy', message: 'a sync runs: try again once it ends' };
  await send.click();
  await expect(d.getByRole('alert')).toContainText('a sync runs: try again once it ends');
  s.refuse = { code: 'ask', message: 'this summary no longer holds' };
  s.sending = summary('SUMMARY2');
  await send.click();
  await expect(d).toContainText('nothing was sent. This is what the sync sends now.');
  await send.click();
  await expect(d).toHaveCount(0);
  expect(s.posts.filter((p) => p.confirm)).toEqual([{ confirm: 'SUMMARY1' }, { confirm: 'SUMMARY1' }, { confirm: 'SUMMARY2' }]);
  expect(errs).toEqual([]);
});

test("a look can be stopped, and another tab's question is not this one's", async ({ page }) => {
  const errs = errors(page);
  const s = await fakeSync(page, { hold: true, sending: summary() });
  await page.goto('/#/settings/sync');
  await sync(page).click();
  await expect(page.getByRole('button', { name: 'Looking at what this sends…' })).toBeDisabled();
  await page.locator('.sy-run').getByRole('button', { name: 'Stop' }).click();
  await expect.poll(() => s.stops).toBe(1);
  await page.reload(); // the end comes as an event from a real server: here, read again
  await expect(page.getByText('Stopped. Nothing was written.')).toBeVisible();

  s.run = { ...s.run, id: '77', state: 'asks', checking: true, sending: summary() };
  await page.reload();
  await expect(page.getByRole('heading', { name: 'The sync waits for a yes' })).toBeVisible();
  await expect(dialog(page)).toHaveCount(0);
  expect(errs).toEqual([]);
});

test('the forge popover asks too, and stays open under the dialog', async ({ page, request }) => {
  const errs = errors(page);
  await identity(request);
  const made = await issue(request, 'Asked first');
  await page.route(new RegExp(`/api/issues/${made.id}(\\?.*)?$`), async (r) => {
    if (r.request().method() !== 'GET') return r.continue();
    const res = await r.fetch({ headers: { ...r.request().headers(), 'if-none-match': '' } });
    const th = await res.json();
    th.forges = [{ name: 'GitHub', url: 'https://github.com/o/r/issues/5', number: '5' }];
    th.events = th.events.map((e: { kind: string }) => (e.kind === 'created' ? { ...e, pending: ['GitHub'] } : e));
    return r.fulfill({ response: res, json: th });
  });
  const s = await fakeSync(page, { sending: summary() });
  await page.goto(`/#/issues/${made.id}`);
  await page.getByRole('button', { name: 'GitHub #5: 1 change waits to be sent' }).click();
  const pop = page.getByRole('dialog', { name: 'On the forges' });
  await pop.getByRole('button', { name: 'Send now' }).click();
  await dialog(page).getByRole('button', { name: 'See the details' }).click(); // a click in it closes no popover
  await dialog(page).getByRole('button', { name: 'Cancel' }).click();
  await expect(pop.getByRole('status')).toHaveText('Nothing was sent.');
  await expect(pop.getByRole('button', { name: 'Send now' })).toBeFocused();
  await pop.getByRole('button', { name: 'Send now' }).click();
  await dialog(page).getByRole('button', { name: 'Only receive' }).click();
  await expect(pop.getByRole('status')).toHaveText('Refreshed: nothing new on the forges.');
  const look = { scope: 'forges', way: 'push', issue: made.id };
  expect(s.posts).toEqual([look, look, { ...look, way: 'pull' }]);
  expect(errs).toEqual([]);
});

// in the issue's panel, itself a dialog: Esc closes the question alone. An
// issue on no forge has nothing to receive
test('Put it on the forges asks, over the panel', async ({ page, request }) => {
  const errs = errors(page);
  await identity(request);
  const made = await issue(request, 'On no forge');
  const s = await fakeSync(page, { sending: summary() });
  await page.goto(`/#/?filter=&issue=${made.id}`);
  const panel = page.locator('.gb-panel');
  await panel.getByRole('button', { name: 'Not on the forges yet' }).click();
  await panel.getByRole('button', { name: 'Put it on the forges' }).click();
  await expect(dialog(page).getByRole('button', { name: 'Send', exact: true })).toBeVisible();
  await expect(dialog(page).getByRole('button', { name: 'Only receive' })).toHaveCount(0);
  await page.keyboard.press('Escape');
  await expect(dialog(page)).toHaveCount(0);
  await expect(panel.getByRole('status')).toHaveText('Nothing was sent.');
  expect(s.posts).toEqual([{ scope: 'forges', way: 'push', issue: made.id }]);
  expect(errs).toEqual([]);
});

// the real server: a board kept as Markdown files can't be looked at
test('a board git-board can not list says so', async ({ page, request }) => {
  const errs = errors(page);
  await page.goto(`${markdownBoard}/#/settings/sync`);
  await sync(page).click();
  await expect(dialog(page)).toContainText("git-board can't list what this sends: this board is kept in Markdown files");
  await expect(dialog(page)).toContainText('Send anyway?');
  await dialog(page).getByRole('button', { name: 'Cancel' }).click();
  const st = await (await request.get(`${markdownBoard}/api/sync`)).json();
  expect(st.run).toMatchObject({ state: 'asks', checking: true, tallies: [] });
  expect(st.run.report).toBeUndefined();
  expect(errs).toEqual([]);
});

// the real server, from the Start page to a fake GitHub (serve.mjs): the
// issue reaches it after the yes, and not before
test('the Start page asks, then the issue is on GitHub', async ({ page, request }) => {
  const errs = errors(page);
  const board = `http://127.0.0.1:${Number(process.env.E2E_PORT ?? '18421') + 4}`;
  const onGitHub = async () => (await (await request.get(`http://127.0.0.1:${Number(process.env.E2E_BASE_PORT) + 1}/repos/o/r/issues`, { headers: { authorization: `Bearer e2e-token-${Number(process.env.E2E_PORT) + 4}` } })).json()) as { title: string }[];
  const put = await request.put(`${board}/api/me`, { data: { name: 'E2E', email: 'e2e@example.com' } });
  expect(put.ok(), await put.text()).toBeTruthy();
  const made = await request.post(`${board}/api/issues`, { data: { title: 'To GitHub', body: 'The text.' } });
  expect(made.ok(), await made.text()).toBeTruthy();
  await page.goto(`${board}/#/start`);
  await page.getByTestId('run').click(); // the box not ticked: it says why nothing went
  await expect(page.getByText('needs consent. Tick the box above, then run it again.')).toBeVisible();
  expect(await onGitHub()).toEqual([]);
  await page.getByLabel("Create the board's issues on the forges").check();
  await page.getByTestId('run').click();
  const d = dialog(page);
  await expect(d).toContainText('GitHub · o/r · public, everyone can read it');
  await expect(d).toContainText('1 issue created');
  await d.getByRole('button', { name: 'See the details' }).click();
  await expect(d).toContainText('"To GitHub": create it, with the text "The text."');
  await d.getByRole('button', { name: 'Cancel' }).click();
  await expect(page.getByText('Nothing was sent.')).toBeVisible();
  expect(await onGitHub()).toEqual([]);
  await page.getByTestId('run').click();
  await d.getByRole('button', { name: 'Send', exact: true }).click();
  await expect(page.getByText('Done: 1 posted.')).toBeVisible();
  expect((await onGitHub()).map((i) => i.title)).toEqual(['To GitHub']);
  expect(errs).toEqual([]);
});

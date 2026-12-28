// The project file's forms keep what they don't show: a save writes its
// section's keys, and a key the form left out of its body used to go
// (serve.mjs's file holds one of each). Each test edits one thing, saves,
// and reads the file back.
import { expect, test, type Page } from '@playwright/test';
import { execFileSync } from 'node:child_process';
import { readFileSync, rmSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { boardFile, identity } from './board';

function errors(page: Page): Error[] {
  const out: Error[] = [];
  page.on('pageerror', (e) => out.push(e));
  return out;
}

async function save(page: Page) {
  await page.getByRole('button', { name: /^Save/ }).click();
  await expect(page.getByRole('button', { name: 'Discard changes' })).toHaveCount(0);
}

test('Repos keeps assignees', async ({ page }) => {
  const errs = errors(page);
  await page.goto('/#/settings/repos');
  await page.getByRole('button', { name: /Add a repository/ }).click();
  await page.getByRole('textbox', { name: 'A GitHub repository' }).last().fill('o/s');
  await save(page);
  expect(boardFile()).toContain('list = ["o/r", "o/s"]');
  expect(boardFile()).toContain('assignees = "labels"');
  expect(errs).toEqual([]);
});

test('Cycle keeps test-files, criteria and plans-in-pr', async ({ page }) => {
  const errs = errors(page);
  await page.goto('/#/settings/cycle');
  await page.getByRole('textbox', { name: 'Where the plans live' }).fill('docs/plans');
  await save(page);
  const file = boardFile();
  expect(file).toContain('plans = "docs/plans"');
  expect(file).toMatch(/test-files = \["\*_test\.go"\]/);
  expect(file).toContain('criteria = ["it works"]');
  expect(file).toContain('plans-in-pr = false');
  expect(errs).toEqual([]);
});

test('a Settings tab nobody touched follows a change made elsewhere, and lets the page go', async ({ page, request }) => {
  await page.goto('/#/settings/fields');
  await expect(page.getByRole('heading', { name: 'Fields', exact: true })).toBeVisible();
  const before = (await (await request.get('/api/config')).json()) as { text: string; version: string };
  const on = await request.patch('/api/config', { data: { set: { 'fields.status.options': ['todo', 'elsewhere', 'done'] } }, headers: { 'If-Match': `"${before.version}"` } });
  expect(on.ok(), await on.text()).toBeTruthy();
  try {
    const nav = page.getByRole('navigation', { name: 'Settings' });
    // a save of another tab reads the file as it is now
    await nav.getByRole('link', { name: /^Cycle/ }).click();
    await page.getByRole('textbox', { name: 'Where the plans live' }).fill('docs/elsewhere');
    await page.getByRole('button', { name: 'Save', exact: true }).click();
    await expect.poll(boardFile).toContain('plans = "docs/elsewhere"');
    await expect(page.locator('option', { hasText: 'unsaved changes' })).toHaveCount(0);
    await page.goto('/#/work');
    await expect(page.getByRole('heading', { name: 'What needs a person' })).toBeVisible();
  } finally {
    const now = (await (await request.get('/api/config')).json()) as { version: string };
    await request.put('/api/config', { data: { text: before.text }, headers: { 'If-Match': `"${now.version}"` } });
  }
});

// the change is heard while the page still reads the file as it was
test('a change made while Settings reads the file is not missed', async ({ page, request }) => {
  const before = (await (await request.get('/api/config')).json()) as { text: string; version: string };
  let go = () => {};
  const held = new Promise<void>((r) => (go = r));
  let reads = 0;
  await page.route('**/api/config', async (route) => {
    if (route.request().method() !== 'GET' || reads++) return route.continue();
    const old = await route.fetch();
    await held;
    await route.fulfill({ response: old });
  });
  const heard = page.waitForResponse((r) => r.url().endsWith('/api/config') && r.request().method() === 'GET' && reads > 1, { timeout: 5000 }).catch(() => null);
  const stream = page.waitForResponse(/\/api\/events/); // the page hears the changes from here on
  await page.goto('/#/settings/cycle');
  await expect.poll(() => reads).toBe(1);
  await stream;
  const on = await request.patch('/api/config', { data: { set: { 'cycle.plans': 'docs/meanwhile' } }, headers: { 'If-Match': `"${before.version}"` } });
  expect(on.ok(), await on.text()).toBeTruthy();
  try {
    await heard;
    go();
    await expect(page.getByRole('textbox', { name: 'Where the plans live' })).toHaveValue('docs/meanwhile');
  } finally {
    const now = (await (await request.get('/api/config')).json()) as { version: string };
    await request.put('/api/config', { data: { text: before.text }, headers: { 'If-Match': `"${now.version}"` } });
  }
});

test('Cycle is set up in one click: the preview, one Save, the signers', async ({ page, request }) => {
  const errs = errors(page);
  await identity(request);
  const dir = join(process.env.E2E_DIR ?? '', 'repo');
  const git = (...args: string[]) => execFileSync('git', args, { cwd: dir });
  const before = boardFile();
  writeFileSync(join(dir, 'Makefile'), 'vet:\n\ttrue\nlint:\n\ttrue\ntest:\n\ttrue\n');
  git('config', 'user.signingkey', join(process.env.E2E_DIR ?? '', 'verify-key'));
  try {
    await page.goto('/#/settings/cycle');
    const setup = page.getByRole('region', { name: 'Set up the cycle' });
    await setup.getByRole('button', { name: 'Set up the cycle for this project' }).click();
    await expect(setup).toContainText('Found in Makefile');
    await setup.getByRole('checkbox', { name: /^lint/ }).uncheck();
    await setup.getByLabel('The name your key signs as').fill('ann');
    if (process.env.SHOT) await page.screenshot({ path: process.env.SHOT });
    await setup.getByRole('button', { name: 'Save the set-up' }).click();
    await expect(setup.getByRole('status')).toHaveText('The cycle is set up. 1 check, 1 test suite.');
    expect(boardFile()).toMatch(/\[cycle\.checks\.vet\]\nrun = \["make", "vet"\]/);
    expect(boardFile()).not.toContain('"lint"');
    await expect(page.getByLabel("The check's name")).toHaveValue('vet');
    await expect(page.getByTestId('not-on-base')).toContainText('commit and push');
    const signers = page.getByRole('region', { name: 'The signers' });
    await expect(signers.getByRole('listitem')).toContainText('ann (your key)');
    expect(readFileSync(join(dir, '.allowed_signers'), 'utf8')).toMatch(/^ann namespaces="git-board-ci" ssh-ed25519 /);
    await signers.getByRole('button', { name: 'Remove ann' }).click();
    await expect(signers).toContainText('Nobody yet');
    await signers.getByRole('button', { name: 'Add a signer' }).click();
    await signers.getByLabel("The signer's name").fill('two words');
    await signers.getByRole('button', { name: 'Add', exact: true }).click();
    await expect(page.getByRole('alert')).toContainText('one word');
    await signers.getByLabel("The signer's name").fill('bob');
    await signers.getByRole('button', { name: 'Add', exact: true }).click();
    await expect(signers.getByRole('listitem')).toContainText('bob (your key)');
    // the guide is a link, not on the page
    await expect(page.getByRole('link', { name: 'Read the guide' })).toBeVisible();
    await expect(page.getByRole('heading', { name: 'Reference' })).toBeHidden();
  } finally {
    git('config', '--unset', 'user.signingkey');
    rmSync(join(dir, 'Makefile'), { force: true });
    rmSync(join(dir, '.allowed_signers'), { force: true });
    writeFileSync(join(dir, '.git-board.toml'), before);
  }
  expect(errs).toEqual([]);
});

test('a role half typed stays when the file changes elsewhere, its roles too', async ({ page, request }) => {
  await page.goto('/#/settings/roles');
  await page.getByRole('button', { name: 'Add a role' }).click();
  await page.getByLabel('Role', { exact: true }).last().fill('tester');
  await page.getByRole('heading', { name: 'Roles', exact: true }).click(); // out of the field
  const before = (await (await request.get('/api/config')).json()) as { text: string; version: string };
  const read = page.waitForResponse((r) => r.url().endsWith('/api/config') && r.request().method() === 'GET'); // what the live event asks
  const on = await request.patch('/api/config', { data: { set: { 'roles.elsewhere': 'ann', 'repos.assignees': 'native' } }, headers: { 'If-Match': `"${before.version}"` } });
  expect(on.ok(), await on.text()).toBeTruthy();
  try {
    await (await read).finished();
    await expect(page.getByLabel('Role', { exact: true }).last()).toHaveValue('tester');
    await page.getByLabel('Who holds the role').last().fill('bob');
    await page.getByRole('button', { name: 'Save', exact: true }).click();
    await expect(page.getByRole('alert').filter({ hasText: /changed/ }).first()).toBeVisible();
    expect(boardFile()).toContain('elsewhere = "ann"');
  } finally {
    const now = (await (await request.get('/api/config')).json()) as { version: string };
    await request.put('/api/config', { data: { text: before.text }, headers: { 'If-Match': `"${now.version}"` } });
  }
});

test('a team is written with its people, and a role can name it', async ({ page, request }) => {
  const before = (await (await request.get('/api/config')).json()) as { text: string };
  try {
    await page.goto('/#/settings/roles');
    await page.getByRole('button', { name: 'Add a team' }).click();
    await page.getByLabel('Team', { exact: true }).last().fill('maps');
    await page.getByLabel('Who is in the team').last().fill('@alice, bob alice');
    await page.getByRole('button', { name: 'Add a role' }).click();
    await page.getByLabel('Role', { exact: true }).last().fill('tester');
    await page.getByLabel('Who holds the role').last().fill('maps');
    await page.getByRole('button', { name: 'Save', exact: true }).click();
    await expect.poll(boardFile).toContain('maps = ["alice", "bob"]');
    expect(boardFile()).toContain('tester = "maps"');
    await expect(page.getByLabel('Who is in the team').last()).toHaveValue('alice, bob');
    // the file is written before the server reads it again
    await expect.poll(async () => ((await (await request.get('/api/fields')).json()) as Record<string, object>).tester).toMatchObject({ inherits: 'maps', team: ['alice', 'bob'] });
  } finally {
    const now = (await (await request.get('/api/config')).json()) as { version: string };
    await request.put('/api/config', { data: { text: before.text }, headers: { 'If-Match': `"${now.version}"` } });
  }
});

test('Cycle turned off can be saved', async ({ page }) => {
  await page.goto('/#/settings/cycle');
  await page.getByRole('checkbox').first().uncheck();
  await save(page);
  expect(boardFile()).not.toContain('[cycle]');
});

test('Release keeps platforms, build and an explicit follow = ""', async ({ page }) => {
  const errs = errors(page);
  await page.goto('/#/settings/release');
  await expect(page.getByRole('textbox', { name: 'The build command' })).toHaveValue('make dist'); // shown, what runs after the tag
  await page.getByRole('textbox', { name: 'The checks command' }).fill('make ci');
  await save(page);
  const file = boardFile();
  expect(file).toContain('checks = "make ci"');
  expect(file).toContain('platforms = ["linux/amd64"]');
  expect(file).toContain('build = "make dist"');
  expect(file).toContain('follow = ""');
  expect(errs).toEqual([]);
});

test('Sprints shows a sprint’s first day and saves', async ({ page }) => {
  const errs = errors(page);
  await page.goto('/#/settings/sprints');
  await expect(page.getByRole('textbox', { name: 'First day' }).or(page.getByLabel('First day')).first()).toHaveValue('2026-10-05');
  await page.getByLabel('Title').first().fill('Sprint one');
  await save(page);
  expect(boardFile()).toContain('title = "Sprint one"');
  expect(boardFile()).toMatch(/start = 2026-10-05/);
  expect(errs).toEqual([]);
});

test('Fields leaves the flat kinds flat, and is clean once saved', async ({ page }) => {
  const errs = errors(page);
  await page.goto('/#/settings/fields/prio');
  await expect(page.getByRole('button', { name: 'Discard changes' })).toHaveCount(0); // nothing edited yet
  await page.getByRole('textbox', { name: 'Add a value to prio' }).fill('p4');
  await page.keyboard.press('Enter');
  await save(page);
  const file = boardFile();
  expect(file).toContain('options = ["p0", "p1", "p2", "p3", "p4"]');
  expect(file).not.toMatch(/^\[fields\.kind\]/m);
  expect(errs).toEqual([]);
});

test('Fields reorders beside the flat kinds', async ({ page }) => {
  const errs = errors(page);
  await page.goto('/#/settings/fields/prio');
  await page.getByRole('link', { name: /^prio / }).focus();
  await page.keyboard.press('Alt+ArrowUp');
  await save(page);
  const file = boardFile();
  // the file had status, prio, est: only prio moved, the kinds don't sort it
  const at = (n: string) => file.indexOf(`[fields.${n}]`);
  expect(at('prio')).toBeLessThan(at('status'));
  expect(at('status')).toBeLessThan(at('est'));
  expect(file).not.toMatch(/^\[fields\.kind\]/m);
  expect(errs).toEqual([]);
});

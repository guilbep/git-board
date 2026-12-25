// The Review's diff (e3e5a5a): the files the issue's branch changed,
// with their counts, a file's diff on a click, a commit's own changes,
// no changes and no diff asked for before a click, and no sideways scroll at 360 px.
import { expect, test, type Page } from '@playwright/test';
import { execFileSync } from 'node:child_process';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { errors, identity, issue } from './board';

const repo = () => join(process.env.E2E_DIR ?? '', 'repo');
const git = (env: NodeJS.ProcessEnv, ...args: string[]) =>
  execFileSync('git', args, { cwd: repo(), env: { ...process.env, GIT_AUTHOR_NAME: 'E2E', GIT_AUTHOR_EMAIL: 'e2e@example.com', GIT_COMMITTER_NAME: 'E2E', GIT_COMMITTER_EMAIL: 'e2e@example.com', ...env } })
    .toString()
    .trim();

// a commit on parent with these files, made with plumbing alone: the
// working tree and the board's file there stay as they are
function commitFiles(name: string, parent: string, files: Record<string, string>, subject: string): string {
  const env = { GIT_INDEX_FILE: join(tmpdir(), `e2e-index-${name.replace(/\W/g, '-')}`) };
  git(env, 'read-tree', parent);
  for (const [path, text] of Object.entries(files)) {
    const blob = execFileSync('git', ['hash-object', '-w', '--stdin'], { cwd: repo(), input: text }).toString().trim();
    git(env, 'update-index', '--add', '--cacheinfo', `100644,${blob},${path}`);
  }
  return git({}, 'commit-tree', git(env, 'write-tree'), '-p', parent, '-m', subject);
}

// a branch of two commits: a test and a file, then one more line in it
function branch(name: string): { first: string; second: string } {
  const first = commitFiles(name, git({}, 'rev-parse', 'HEAD'), { 'diffcase_test.go': 'package x\n', 'diffcase.go': 'package x\n\nconst A = 1\n' }, 'a test and a file');
  const second = commitFiles(name, first, { 'diffcase.go': 'package x\n\nconst A = 1\n\nconst B = "a line long enough to scroll inside its box and never widen the page at three hundred and sixty pixels"\n' }, 'one more line');
  git({}, 'update-ref', `refs/heads/${name}`, second);
  git({}, 'update-ref', `refs/remotes/origin/${name}`, second);
  return { first, second };
}

// the requests for a file's diff, counted from now
function diffAsks(page: Page): string[] {
  const asked: string[] = [];
  page.on('request', (r) => r.url().includes('/cycle/changes/file') && asked.push(r.url()));
  return asked;
}

test('at Review, the page asks for no changes on open, then the list on a click, then one diff per file', async ({ page, request }) => {
  const errs = errors(page);
  await identity(request);
  const before = (await (await request.get('/api/config')).json()) as { text: string; version: string };
  const statuses = ['backlog', 'ready', 'in-progress', 'in-review', 'qa', 'done'];
  const on = await request.patch('/api/config', { data: { set: { 'fields.status.options': statuses } }, headers: { 'If-Match': `"${before.version}"` } });
  expect(on.ok(), await on.text()).toBeTruthy();
  try {
    const made = await issue(request, 'E2E diff files', ['status=in-review']);
    branch(`feat/${made.id.slice(0, 7)}-diff`);
    const lists: string[] = [];
    page.on('request', (r) => r.url().includes('/cycle/changes') && !r.url().includes('/file') && lists.push(r.url()));
    const files = diffAsks(page);
    await page.goto(`/#/issues/${made.id}`);
    const panel = page.getByRole('region', { name: 'The cycle' });
    await expect(panel.getByText(/Step 6 · Review/)).toBeVisible();
    const show = panel.getByRole('button', { name: 'Show the changes' });
    await expect(show).toBeVisible();
    // the page asks for no changes and no diff on open, at Review too
    expect(lists).toEqual([]);
    await show.click();
    const nav = panel.getByRole('navigation', { name: 'The files' });
    await expect(nav.getByRole('button', { name: /diffcase\.go\s*\+5\s*−0/ })).toBeVisible();
    await expect(nav.getByRole('button', { name: /diffcase_test\.go\s*\+1\s*−0/ })).toBeVisible();
    await expect(panel.getByTestId('changes-bar')).toContainText('2 files, +6 −0');
    expect(lists).toHaveLength(1);
    expect(files).toEqual([]); // no diff before a click
    await nav.getByRole('button', { name: /^diffcase\.go/ }).click();
    await expect(nav.getByRole('button', { name: /^diffcase\.go/ })).toHaveAttribute('aria-current', 'true');
    const diff = panel.getByRole('region', { name: 'The diff of diffcase.go' });
    await expect(diff.locator('[data-line="new:3"]')).toContainText('const A = 1');
    await expect(diff.locator('[data-line="new:3"]')).toHaveClass(/gb-df-radd/);
    expect(files).toHaveLength(1);
    await nav.getByRole('button', { name: /^diffcase_test\.go/ }).click();
    await expect(panel.getByRole('region', { name: 'The diff of diffcase_test.go' })).toBeVisible();
    expect(files).toHaveLength(2);
    expect(lists).toHaveLength(1);
  } finally {
    const now = (await (await request.get('/api/config')).json()) as { version: string };
    const back = await request.put('/api/config', { data: { text: before.text }, headers: { 'If-Match': `"${now.version}"` } });
    expect(back.ok(), await back.text()).toBeTruthy();
  }
  expect(errs).toEqual([]);
});

test('a commit of the Code record shows its own changes', async ({ page, request }) => {
  const errs = errors(page);
  await identity(request);
  const made = await issue(request, 'E2E diff commit', ['status=in-progress']);
  const { second } = branch(`feat/${made.id.slice(0, 7)}-commit`);
  await page.goto(`/#/issues/${made.id}`);
  const panel = page.getByRole('region', { name: 'The cycle' });
  await panel.getByRole('button', { name: new RegExp(`^The changes of ${second.slice(0, 7)}`) }).click();
  const one = panel.getByRole('group', { name: `The changes of ${second.slice(0, 7)}` });
  await expect(one.getByTestId('changes-bar')).toContainText('1 file, +2 −0');
  await one.getByRole('button', { name: /diffcase\.go/ }).click();
  // the second commit's lines alone: the first's are context
  await expect(one.locator('[data-line="new:5"]')).toHaveClass(/gb-df-radd/);
  await expect(one.locator('[data-line="new:3"]')).not.toHaveClass(/gb-df-radd/);
  expect(errs).toEqual([]);
});

test('at 360 px wide, an open diff scrolls inside its box and the page does not scroll sideways', async ({ page, request }) => {
  const errs = errors(page);
  await identity(request);
  const made = await issue(request, 'E2E diff narrow', ['status=in-progress']);
  branch(`feat/${made.id.slice(0, 7)}-narrow`);
  await page.setViewportSize({ width: 360, height: 800 });
  await page.goto(`/#/issues/${made.id}`);
  const panel = page.getByRole('region', { name: 'The cycle' });
  await panel.getByRole('link', { name: /^6 Review$/ }).click();
  await panel.getByRole('button', { name: 'Show the changes' }).click();
  await panel.getByRole('navigation', { name: 'The files' }).getByRole('button', { name: /^diffcase\.go/ }).click();
  await expect(panel.locator('[data-line="new:5"]')).toBeVisible();
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow).toBeLessThanOrEqual(0);
  expect(errs).toEqual([]);
});

test('a comment on a line: written on its number, answered, followed as the branch moves, resolved', async ({ page, request }) => {
  const errs = errors(page);
  await identity(request);
  const made = await issue(request, 'E2E line comment', ['status=in-progress']);
  const name = `feat/${made.id.slice(0, 7)}-line`;
  const { second } = branch(name);
  await page.goto(`/#/issues/${made.id}?step=review`);
  const panel = page.getByRole('region', { name: 'The cycle' });
  await panel.getByRole('button', { name: 'Show the changes' }).click();
  const file = panel.getByRole('navigation', { name: 'The files' }).getByRole('button', { name: /^diffcase\.go/ });
  await file.click();
  const diff = panel.getByRole('region', { name: 'The diff of diffcase.go' });
  await diff.getByRole('button', { name: 'Comment on line 3' }).click();
  await expect(diff.getByLabel('Your comment on diffcase.go:3')).toBeFocused();
  await diff.getByLabel('Your comment on diffcase.go:3').fill('Why one?');
  await diff.getByRole('button', { name: 'Comment', exact: true }).click();
  const thread = diff.locator('[data-line="new:3"] + tr').locator('.gb-lt');
  await expect(thread).toContainText('Why one?');
  await expect(file).toContainText('1 open');
  await expect(panel.getByTestId('cycle-threads')).toHaveText('1 open comment on lines: diffcase.go:3.');
  await thread.getByLabel('Your reply').fill('It is the first.');
  await thread.getByRole('button', { name: 'Reply' }).click();
  await expect(thread).toContainText('It is the first.');

  // two lines come above it: the thread goes with its line
  const moved = commitFiles(name, second, { 'diffcase.go': 'package x\n\n// A is\n// one\nconst A = 1\n\nconst B = 2\n' }, 'a comment above');
  git({}, 'update-ref', `refs/heads/${name}`, moved);
  git({}, 'update-ref', `refs/remotes/origin/${name}`, moved);
  await page.reload();
  await expect(panel.getByTestId('cycle-threads')).toHaveText('1 open comment on lines: diffcase.go:5.');
  await panel.getByTestId('cycle-threads').getByRole('button').click();
  const at5 = diff.locator('[data-line="new:5"] + tr').locator('.gb-lt');
  await expect(at5).toContainText('now line 5');
  await at5.getByRole('button', { name: 'Resolve', exact: true }).click();
  await expect(at5).toHaveJSProperty('open', false);
  await expect(panel.getByTestId('cycle-threads')).toHaveCount(0);

  // its line changes: above the diff, open again
  const gone = commitFiles(name, moved, { 'diffcase.go': 'package x\n\nconst A = 2\n' }, 'two');
  git({}, 'update-ref', `refs/heads/${name}`, gone);
  git({}, 'update-ref', `refs/remotes/origin/${name}`, gone);
  await page.reload();
  await panel.getByRole('button', { name: 'Show the changes' }).click();
  await file.click();
  const above = diff.getByRole('group', { name: 'Comments on lines not in this diff' });
  await expect(above).toContainText('the line changed since');
  await above.locator('summary').click();
  await above.getByRole('button', { name: 'Unresolve' }).click();
  await expect(panel.getByTestId('cycle-threads')).toContainText('(the line changed since)');
  // on a phone the box keeps to the screen
  await page.setViewportSize({ width: 360, height: 800 });
  await diff.getByRole('button', { name: 'Comment on line 1' }).click();
  expect((await diff.getByLabel('Your comment on diffcase.go:1').boundingBox())!.width).toBeLessThan(360);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true);
  await page.setViewportSize({ width: 1280, height: 900 });
  if (process.env.SHOT) await panel.screenshot({ path: process.env.SHOT });
  expect(errs).toEqual([]);
});

test('what changed since the last review of the same agent, and one commit, from the picker', async ({ page, request }) => {
  const errs = errors(page);
  await identity(request);
  const made = await issue(request, 'E2E since review', ['status=in-progress']);
  const name = `feat/${made.id.slice(0, 7)}-since`;
  const { second } = branch(name);
  const at = await request.get(`/api/issues/${made.id}/cycle`);
  const said = await request.post(`/api/issues/${made.id}/cycle/review`, { data: { state: 'COMMENT', body: 'First look.', agent: 'reviewer' }, headers: { 'If-Match': at.headers()['etag'] ?? '' } });
  expect(said.ok(), await said.text()).toBeTruthy();
  const third = commitFiles(name, second, { 'later.go': 'package x\n' }, 'a later file');
  git({}, 'update-ref', `refs/heads/${name}`, third);
  git({}, 'update-ref', `refs/remotes/origin/${name}`, third);
  await page.goto(`/#/issues/${made.id}?step=review`);
  const panel = page.getByRole('region', { name: 'The cycle' });
  await panel.getByRole('button', { name: 'Show the changes' }).click();
  const files = panel.getByRole('navigation', { name: 'The files' });
  await expect(files.getByRole('button')).toHaveCount(3);
  const pick = panel.getByLabel('Which changes');
  await pick.selectOption({ value: `since:${second}` });
  await expect(pick.locator('option:checked')).toContainText('the reviewer agent');
  await expect(pick.locator('option:checked')).toContainText('1 commit');
  await expect(files.getByRole('button')).toHaveCount(1);
  await files.getByRole('button', { name: /later\.go/ }).click();
  await expect(panel.getByRole('region', { name: 'The diff of later.go' })).toContainText('package x');
  await pick.selectOption({ value: `commit:${second}` });
  await expect(panel.getByTestId('changes-bar')).toContainText('alone');
  await expect(panel.getByRole('button', { name: /^diffcase\.go/ })).toBeVisible();
  await pick.selectOption('');
  await expect(files.getByRole('button')).toHaveCount(3);
  await page.setViewportSize({ width: 360, height: 800 });
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true);
  expect(errs).toEqual([]);
});

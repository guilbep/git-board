// Pocket (docs/guide/pocket.md), as GitHub Pages serves it: files alone, under
// a path. GitHub is a pretend one, in the browser's place.
import { expect, test, type BrowserContext, type Page } from '@playwright/test';
import { execFileSync } from 'node:child_process';
import { mkdtempSync, readFileSync, rmSync } from 'node:fs';
import { createServer, type Server } from 'node:http';
import type { AddressInfo } from 'node:net';
import { tmpdir } from 'node:os';
import { extname, join, normalize } from 'node:path';
import { errors } from './board';

let dir = '';
let server: Server;
let app = '';
test.beforeAll(async () => {
  dir = mkdtempSync(join(tmpdir(), 'pocket-'));
  execFileSync('npx', ['vite', 'build', '-c', 'vite.pocket.config.ts', '--bypass-lock'], { // into a folder of its own
    env: { ...process.env, POCKET_OUT: dir }, stdio: 'pipe' });
  const types: Record<string, string> = { '.html': 'text/html', '.js': 'text/javascript', '.css': 'text/css', '.svg': 'image/svg+xml', '.png': 'image/png', '.webmanifest': 'application/manifest+json' };
  server = createServer((q, s) => {
    const p = normalize(new URL(q.url!, 'http://x').pathname).replace(/^\/git-board\/app\//, '') || 'index.html';
    try {
      const body = readFileSync(join(dir, p));
      s.writeHead(200, { 'Content-Type': types[extname(p)] ?? 'application/octet-stream' }).end(body);
    } catch {
      s.writeHead(404).end();
    }
  });
  await new Promise<void>((r) => server.listen(0, '127.0.0.1', r));
  app = `http://127.0.0.1:${(server.address() as AddressInfo).port}/git-board/app/`;
});
test.afterAll(() => {
  server.close();
  rmSync(dir, { recursive: true });
});

interface Fake { issues: Record<string, unknown>[]; comments: Record<number, Record<string, unknown>[]>; posts: string[]; off: boolean; lose: boolean; refuse: string; asked: string[]; tokens: string[]; sha: string; reviews: Record<string, unknown>[]; noChecks: boolean }

// github answers for api.github.com: two organisations, the issues of one
async function github(ctx: BrowserContext): Promise<Fake> {
  const at = (h: number) => new Date(Date.now() - h * 3_600_000).toISOString();
  const make = (number: number, title: string, more = {}) => ({ number, title, body: '', body_html: `<p>${title}, its text</p>`, state: 'open', user: { login: 'ada' }, assignees: [], labels: [], comments: 0, created_at: at(50), updated_at: at(number), ...more });
  const f: Fake = {
    issues: [
      make(1, 'The legend overlaps the map', { assignees: [{ login: 'me' }], comments: 1, labels: [{ name: 'prio:p1', color: 'ff0000' }] }),
      make(2, 'An unkind text', { body_html: '<p onclick="window.bad=1">hello <img src="x" onerror="window.bad=1"><script>window.bad=1</script><a href="javascript:window.bad=1">link</a><form action="https://evil.example"><input name="token"></form></p>' }),
      make(3, 'A pull request', { pull_request: {} }),
    ],
    comments: { 1: [{ id: 1, user: { login: 'ada' }, body: 'On small screens', body_html: '<p>On small screens</p>', created_at: at(2) }] },
    posts: [], off: false, lose: false, refuse: '', asked: [], tokens: [], sha: 'a'.repeat(40), reviews: [], noChecks: false,
  };
  const repo = (full: string) => ({ full_name: full, name: full.split('/')[1], owner: { login: full.split('/')[0] }, private: true, has_issues: true, archived: false, open_issues_count: 1 });
  await ctx.route('https://api.github.com/**', async (r) => {
    const q = r.request();
    if (f.off) return r.abort(); // a route answers where the browser itself is offline
    const u = new URL(q.url());
    const cors = { 'Access-Control-Allow-Origin': '*', 'Access-Control-Allow-Headers': '*', 'Access-Control-Allow-Methods': '*', 'Access-Control-Expose-Headers': '*, Link' };
    if (q.method() === 'OPTIONS') return r.fulfill({ status: 204, headers: cors });
    const json = (v: unknown, status = 200) => r.fulfill({ status, json: v, headers: cors });
    f.asked.push(`${q.method()} ${u.pathname}${u.search}`);
    f.tokens.push(q.headers()['authorization'] ?? '');
    if (q.headers()['authorization'] !== 'Bearer good') return json({ message: 'Bad credentials' }, 401);
    if (u.pathname === '/user') return json({ login: 'me' });
    if (u.pathname === '/user/repos') return json([repo('lab/maps'), repo('lab/empty'), repo('me/notes')]);
    const since = u.searchParams.get('since') ?? '';
    const c = /^\/repos\/lab\/maps\/issues\/(\d+)\/comments$/.exec(u.pathname);
    const one = /^\/repos\/lab\/maps\/issues\/(\d+)$/.exec(u.pathname);
    const part = /^\/repos\/lab\/maps\/issues\/(\d+)\/(labels|assignees)(?:\/(.+))?$/.exec(u.pathname);
    const issue = f.issues.find((i) => i.number === Number((c ?? one ?? part)?.[1]));
    const now = new Date().toISOString();
    if (q.method() !== 'GET') {
      if (f.refuse) return json({ message: f.refuse }, 422);
      const b = q.postDataJSON() as { title?: string; body?: string; state?: string };
      f.posts.push(`${q.method()} ${u.pathname} ${JSON.stringify(b)}`);
      let made: Record<string, unknown>;
      if (u.pathname === '/repos/lab/maps/pulls/3/reviews') {
        const w = b as { event: string; commit_id: string; body?: string };
        f.reviews.push((made = { user: { login: 'me' }, state: w.event === 'APPROVE' ? 'APPROVED' : 'CHANGES_REQUESTED', commit_id: w.commit_id, body_html: w.body ?? '', submitted_at: now }));
      } else if (part) {
        const people = part[2] === 'assignees';
        const names = people ? (b as { assignees: string[] }).assignees : part[3] ? [decodeURIComponent(part[3])] : (b as { labels: string[] }).labels;
        const id = people ? 'login' : 'name';
        const had = issue![part[2]!] as Record<string, string>[];
        if (q.method() === 'DELETE' && !people && !had.some((x) => x.name === names[0])) return json({ message: 'Label does not exist' }, 404);
        const rest = had.filter((x) => !names.includes(x[id]!));
        made = Object.assign(issue!, { [part[2]!]: q.method() === 'DELETE' ? rest : [...rest, ...names.map((x) => ({ [id]: x, color: '' }))], updated_at: now });
      } else if (c) {
        (f.comments[Number(c[1])] ??= []).push((made = { id: Math.random(), user: { login: 'me' }, body: b.body, body_html: `<p>${b.body}</p>`, created_at: now }));
        Object.assign(issue!, { comments: (issue!.comments as number) + 1, updated_at: now });
      } else if (one) made = Object.assign(issue!, b, { updated_at: now });
      else f.issues.push((made = make(f.issues.length + 1, b.title!, { body: b.body, body_html: `<p>${b.body}</p>`, user: { login: 'me' }, created_at: now, updated_at: now })));
      if (f.lose) return r.abort(); // done, and its answer lost
      return json(made, 201);
    }
    if (c) return json((f.comments[Number(c[1])] ?? []).filter((x) => (x.created_at as string) >= since));
    if (one) return json(issue);
    if (u.pathname === '/search/issues') return json({ items: f.reviews.length ? [] : [{ number: 3, repository_url: 'https://api.github.com/repos/lab/maps' }] });
    if (u.pathname === '/repos/lab/maps/pulls/3') return json({ state: 'open', merged: false, mergeable_state: 'clean', user: { login: 'ada' }, additions: 2, deletions: 1, changed_files: 2, head: { sha: f.sha, ref: '31-legend' }, base: { ref: 'main' } });
    if (u.pathname === '/repos/lab/maps/pulls/3/files') return json([{ filename: 'src/legend.ts', status: 'modified', additions: 2, deletions: 1, patch: '@@ -1,2 +1,3 @@\n const a = 1;\n-const b = 2;\n+const b = "<img src=x onerror=window.bad=1>";\n+const c = 3;' }, { filename: 'map.png', status: 'added', additions: 0, deletions: 0 }]);
    if (u.pathname === '/repos/lab/maps/pulls/3/reviews') return json(f.reviews);
    if (u.pathname.endsWith('/check-runs')) return f.noChecks ? json({ message: 'Resource not accessible' }, 403) : json({ check_runs: [{ name: 'build', status: 'completed', conclusion: 'success', html_url: 'https://github.com/x' }, { name: 'test', status: 'completed', conclusion: 'failure', html_url: 'https://github.com/x' }] });
    if (u.pathname === '/repos/lab/maps/actions/runs') return json({ workflow_runs: [{ name: 'ci', status: 'in_progress', conclusion: null, html_url: 'https://github.com/x' }] });
    if (u.pathname.endsWith('/status')) return json({ statuses: [] });
    if (u.pathname === '/repos/lab/maps/labels') return json(['prio:p0', 'prio:p1', 'kind:bug', 'help wanted'].map((name) => ({ name, color: '' })));
    if (u.pathname === '/repos/lab/maps/assignees') return json([{ login: 'me' }, { login: 'ada' }]);
    if (u.pathname === '/repos/lab/maps/issues') return json(f.issues.filter((i) => (i.updated_at as string) >= since && (u.searchParams.get('state') === 'all' || i.state === 'open')));
    if (/^\/repos\/[^/]+\/[^/]+\/issues$/.test(u.pathname)) return json([]);
    return json({ message: 'Not Found' }, 404);
  });
  return f;
}

async function login(page: Page) {
  await page.goto(app);
  await page.getByLabel('Your GitHub token').fill('good');
  await page.getByRole('button', { name: 'Start' }).click();
  await expect(page.getByRole('heading', { name: 'For you 2' })).toBeVisible();
  await expect(page.getByText(/^Read today/)).toBeVisible();
}

test.use({ viewport: { width: 390, height: 844 } });

test('every organisation on one page, and a text that anyone wrote runs nothing', async ({ page, context }) => {
  const errs = errors(page);
  const f = await github(context);
  await page.goto(app);
  await page.getByLabel('Your GitHub token').fill('wrong');
  await page.getByRole('button', { name: 'Start' }).click();
  await expect(page.getByRole('alert')).toContainText('does not accept this token');
  await login(page);
  await expect(page.getByRole('heading', { name: 'lab 2 open' })).toBeVisible();
  await expect(page.getByRole('heading', { name: 'me 0 open' })).toBeVisible();
  await page.getByLabel('Search every issue here').fill('unkind lab/maps');
  await page.getByText('An unkind text').click();
  await expect(page.locator('.pk-text')).toContainText('hello link');
  await page.waitForTimeout(200);
  expect(await page.evaluate(() => (window as unknown as { bad?: number }).bad)).toBeUndefined();
  expect(await page.locator('.pk-text').innerHTML()).not.toMatch(/onclick|onerror|script|form|input|name=/);
  // the next reading asks for what changed alone
  f.asked.length = 0;
  await page.getByRole('button', { name: 'Read again' }).click();
  await expect.poll(() => f.asked.some((a) => a.startsWith('GET /repos/lab/maps/issues?state=all&since='))).toBe(true);
  expect(errs).toEqual([]);
});

test('offline: it opens, reads and writes, and sends once there is a network', async ({ page, context }) => {
  const f = await github(context);
  await login(page);
  await page.evaluate(() => navigator.serviceWorker.ready);
  await expect.poll(() => page.evaluate(async () => (await (await caches.open((await caches.keys())[0]!)).keys()).length)).toBeGreaterThan(5);
  await context.setOffline((f.off = true));
  await page.goto('about:blank');
  await page.goto(app); // no network at all
  await expect(page.getByText(/^Offline\. Your issues as of/)).toBeVisible();
  await page.getByText('The legend overlaps the map').click();
  await expect(page.getByText('On small screens')).toBeVisible(); // never opened: read ahead
  await page.getByLabel('Add a comment').fill('Half');
  await page.reload(); // iOS closed the page: the text is still there
  await expect(page.getByLabel('Add a comment')).toHaveValue('Half');
  await page.getByLabel('Add a comment').fill('Move it down');
  await page.getByRole('button', { name: 'Comment', exact: true }).click();
  await page.getByRole('button', { name: 'Close the issue' }).click();
  await expect(page.getByText('Closed (not sent)')).toBeVisible();
  await page.getByRole('link', { name: 'New issue' }).click();
  await page.getByLabel('Title').fill('An idea on the train');
  await page.getByLabel('Repository').selectOption('lab/maps');
  await page.getByRole('button', { name: 'Keep it, and send it once online' }).click();
  await expect(page.getByRole('link', { name: '3 not sent' })).toBeVisible();
  await page.reload();
  await expect(page.getByRole('link', { name: '3 not sent' })).toBeVisible();
  expect(f.posts).toEqual([]);
  await context.setOffline((f.off = false));
  await expect(page.getByText('All you wrote is on GitHub.')).toBeVisible();
  expect(f.posts).toEqual([
    'POST /repos/lab/maps/issues/1/comments {"body":"Move it down"}',
    'PATCH /repos/lab/maps/issues/1 {"state":"closed"}',
    'POST /repos/lab/maps/issues {"title":"An idea on the train","body":""}',
  ]);
});

test('an answer lost on the way sends nothing twice', async ({ page, context }) => {
  const f = await github(context);
  await login(page);
  f.lose = true;
  await page.getByText('The legend overlaps the map').click();
  await page.getByLabel('Add a comment').fill('Once');
  await page.getByRole('button', { name: 'Comment', exact: true }).click();
  await expect(page.getByText('GitHub does not answer.')).toBeVisible();
  await expect(page.getByRole('link', { name: '1 not sent' })).toBeVisible();
  f.lose = false;
  await page.getByRole('button', { name: 'Read again' }).click();
  await expect(page.getByRole('link', { name: /not sent/ })).toHaveCount(0);
  f.lose = true;
  await page.getByRole('link', { name: 'New issue' }).click();
  await page.getByLabel('Title').fill('Once too');
  await page.getByLabel('Repository').selectOption('lab/maps');
  await page.getByRole('button', { name: 'Add it' }).click();
  await expect(page.getByText('GitHub does not answer.')).toBeVisible();
  f.lose = false;
  await page.getByRole('button', { name: 'Read again' }).click();
  await expect(page.getByRole('link', { name: /not sent/ })).toHaveCount(0);
  await expect(page.getByText('Once too')).toBeVisible();
  expect(f.posts).toHaveLength(2);
});

test('what GitHub refuses stays, says why, and is not removed by one press', async ({ page, context }) => {
  const f = await github(context);
  await login(page);
  f.refuse = 'This conversation is locked.';
  await page.getByText('The legend overlaps the map').click();
  await page.getByLabel('Add a comment').fill('Hello');
  await page.getByRole('button', { name: 'Comment', exact: true }).click();
  await page.getByRole('link', { name: '1 not sent' }).click();
  await expect(page.getByText('This conversation is locked.')).toBeVisible();
  const file = page.waitForEvent('download');
  await page.getByRole('button', { name: 'Save a copy' }).click();
  expect(readFileSync(await (await file).path(), 'utf8')).toContain('# Comment on lab/maps#1\n\nHello');
  await page.getByRole('button', { name: 'Remove' }).click();
  await page.getByRole('button', { name: 'Keep it' }).click();
  f.refuse = '';
  await page.getByRole('button', { name: 'Send now' }).click();
  await expect(page.getByText('All you wrote is on GitHub.')).toBeVisible();
  expect(f.posts).toHaveLength(1);
});

test('a change made offline keeps what another person changed meanwhile', async ({ page, context }) => {
  const errs = errors(page);
  const f = await github(context);
  await login(page);
  await expect.poll(() => f.asked.some((a) => a.includes('/assignees?'))).toBe(true); // read ahead
  await expect(page.getByText(/^Read today/)).toBeVisible();
  await context.setOffline((f.off = true));
  await page.getByText('The legend overlaps the map').click();
  await page.getByRole('button', { name: 'Change it' }).click();
  await page.getByLabel('Title').fill('The legend hides the map');
  const prio = page.getByRole('group', { name: 'prio' });
  await prio.getByRole('button', { name: 'p1' }).click();
  await prio.getByRole('button', { name: 'p0' }).click();
  await page.getByRole('group', { name: 'For' }).getByRole('button', { name: 'ada' }).click();
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByRole('heading', { name: 'The legend hides the map' })).toBeVisible();
  await expect(page.getByText('Your changes are not sent')).toBeVisible();
  await expect(page.locator('.pk-labels').first()).toHaveText('prio:p0');
  await page.reload();
  await expect(page.getByRole('heading', { name: 'The legend hides the map' })).toBeVisible();
  // another person: a label more, the old one gone already
  f.issues[0]!.labels = [{ name: 'kind:bug', color: '' }];
  await context.setOffline((f.off = false));
  await expect(page.getByRole('link', { name: /not sent/ })).toHaveCount(0);
  expect(f.issues[0]).toMatchObject({ title: 'The legend hides the map', labels: [{ name: 'kind:bug' }, { name: 'prio:p0' }], assignees: [{ login: 'me' }, { login: 'ada' }] });
  expect(errs).toEqual([]);
});

test('a title that another person changed is shown before it is replaced', async ({ page, context }) => {
  const f = await github(context);
  await login(page);
  await page.getByText('The legend overlaps the map').click();
  await page.getByRole('button', { name: 'Change it' }).click();
  await page.getByLabel('Title').fill('Mine');
  f.issues[0]!.title = 'Theirs';
  await page.getByRole('button', { name: 'Save' }).click();
  await page.getByRole('link', { name: '1 not sent' }).click();
  await expect(page.getByText('The title changed on GitHub meanwhile: “Theirs”.')).toBeVisible();
  expect(f.issues[0]!.title).toBe('Theirs');
  await page.getByRole('button', { name: 'Use my title' }).click();
  await expect(page.getByText('All you wrote is on GitHub.')).toBeVisible();
  expect(f.issues[0]!.title).toBe('Mine');
});

test('a pull request: its checks and changes, offline too, and a review of what was read', async ({ page, context }) => {
  const errs = errors(page);
  const f = await github(context);
  await login(page);
  await expect(page.locator('.pk-issue').first()).toContainText('Your review is asked');
  await context.setOffline((f.off = true));
  await page.getByText('A pull request', { exact: true }).click();
  await expect(page.getByText('1 failed, 1 passed')).toBeVisible(); // read ahead
  await page.locator('summary', { hasText: 'src/legend.ts' }).click();
  await expect(page.locator('code[data-line=add]').first()).toContainText('<img src=x');
  await expect(page.locator('code[data-line=cut]')).toHaveAttribute('data-n', '2');
  await expect(page.getByRole('button', { name: 'Approve' })).toBeDisabled();
  await expect(page.getByText('It needs a network')).toBeVisible();
  f.noChecks = true; // a token that may not read GitHub's checks: its Actions stand in
  await context.setOffline((f.off = false));
  await expect(page.getByText('1 running')).toBeVisible();
  // new commits between the reading and the yes
  f.sha = 'b'.repeat(40);
  await page.getByRole('button', { name: 'Approve' }).click();
  await expect(page.getByRole('alert')).toContainText('The changes moved since you read them');
  expect(f.reviews).toEqual([]);
  await expect(page.getByText('It is about the commit bbbbbbb')).toBeVisible();
  await page.getByLabel('Your review').fill('Good, thank you');
  await page.getByRole('button', { name: 'Approve' }).click();
  await expect(page.getByText('me approved')).toBeVisible();
  expect(f.reviews).toMatchObject([{ state: 'APPROVED', commit_id: 'b'.repeat(40), body_html: 'Good, thank you' }]);
  await expect(page.getByLabel('Your review')).toHaveValue('');
  expect(await page.evaluate(() => (window as unknown as { bad?: number }).bad)).toBeUndefined();
  expect(errs).toEqual([]);
});

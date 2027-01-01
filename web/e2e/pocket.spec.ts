// Pocket (docs/guide/pocket.md), as GitHub Pages serves it: files alone, under
// a path. GitHub is a pretend one, in the browser's place.
import { expect, test, type BrowserContext, type Locator, type Page } from '@playwright/test';
import { createHash, createHmac } from 'node:crypto';
import { execFileSync } from 'node:child_process';
import { mkdtempSync, readFileSync, rmSync } from 'node:fs';
import { createServer, type Server } from 'node:http';
import type { AddressInfo } from 'node:net';
import { tmpdir } from 'node:os';
import { extname, join, normalize } from 'node:path';
import { text as body } from 'node:stream/consumers';
import type { Env } from '../src/pocket/server/env.ts';
import { Person, serve } from '../src/pocket/server/worker.ts';
import { errors } from './board';

let dir = '';
let server: Server;
let app = '';
let asGitHub: (url: string, init: RequestInit) => Promise<Response>; // GitHub, for the worker
test.beforeAll(async () => {
  dir = mkdtempSync(join(tmpdir(), 'pocket-'));
  execFileSync('npx', ['vite', 'build', '-c', 'vite.pocket.config.ts', '--bypass-lock'], { // into a folder of its own
    env: { ...process.env, POCKET_OUT: dir, POCKET_LOGIN: '1' }, stdio: 'pipe' });
  const types: Record<string, string> = { '.html': 'text/html', '.js': 'text/javascript', '.css': 'text/css', '.svg': 'image/svg+xml', '.png': 'image/png', '.webmanifest': 'application/manifest+json' };
  const people = new Map<string, Person>(); // Cloudflare's objects, in memory
  const env: Env = { GITHUB_SECRET: 'hush', GITHUB_HOOK_SECRET: 'sign', PEOPLE: {
    idFromName: (n) => n,
    get: (n) => {
      const kept = new Map<string, unknown>();
      if (!people.has(n as string)) people.set(n as string, new Person({ storage: { get: async <T>(k: string) => kept.get(k) as T | undefined, put: async (k, v) => void kept.set(k, v), deleteAll: async () => kept.clear() } }, env, (u, i) => asGitHub(u, i)));
      return { fetch: (u, i) => people.get(n as string)!.fetch(new Request(u, i)) };
    },
  } };
  server = createServer(async (q, s) => {
    const p = normalize(new URL(q.url!, 'http://x').pathname).replace(/^\/git-board\/app\//, '') || 'index.html';
    if (/^(login|notify|hook)\//.test(p)) { // what Cloudflare gives to the worker
      const r = await serve(new Request(`http://${q.headers.host}/${p}`, { method: q.method!, headers: { Origin: q.headers.origin ?? '', 'X-GitHub-Event': String(q.headers['x-github-event']), 'X-Hub-Signature-256': String(q.headers['x-hub-signature-256']) }, body: await body(q) }), env, (u, i) => asGitHub(u, i));
      return void s.writeHead(r.status, { 'Content-Type': 'application/json' }).end(await r.text());
    }
    try {
      const file = readFileSync(join(dir, p));
      s.writeHead(200, { 'Content-Type': types[extname(p)] ?? 'application/octet-stream' }).end(file);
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

interface Fake { issues: Record<string, unknown>[]; comments: Record<number, Record<string, unknown>[]>; posts: string[]; off: boolean; lose: boolean; refuse: string; asked: string[]; tokens: string[]; sha: string; reviews: Record<string, unknown>[]; noChecks: boolean; good: string[]; chosen: boolean; stands: string[]; merged: boolean; may: boolean; fine: boolean; faces: string[] }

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
    posts: [], off: false, lose: false, refuse: '', asked: [], tokens: [], sha: 'a'.repeat(40), reviews: [], noChecks: false, good: ['good'], chosen: false, stands: ['clean'], merged: false, may: true, fine: false, faces: [],
  };
  await ctx.route('https://avatars.githubusercontent.com/**', async (r) => {
    if (f.off) return r.abort();
    f.faces.push(new URL(r.request().url()).pathname);
    return r.fulfill({ contentType: 'image/svg+xml', headers: { 'Access-Control-Allow-Origin': '*' }, body: '<svg xmlns="http://www.w3.org/2000/svg" width="8" height="8"><rect width="8" height="8" fill="teal"/></svg>' });
  });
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
    if (!f.good.includes(q.headers()['authorization']?.replace('Bearer ', '') ?? '')) return json({ message: 'Bad credentials' }, 401);
    if (u.pathname === '/user') return json({ login: 'me' });
    if (u.pathname === '/user/installations') return json({ installations: f.chosen ? [{ id: 8 }, { id: 9, suspended_at: at(1) }, { id: 10 }] : [] });
    if (u.pathname === '/user/installations/8/repositories') return json({ repositories: [repo('lab/maps')] });
    if (u.pathname === '/user/installations/10/repositories') return json({ repositories: [repo('me/notes')] });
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
      if (u.pathname === '/repos/lab/maps/pulls/3/merge') {
        if (!f.may) return json({ message: 'Resource not accessible by integration' }, 403);
        if ((b as { sha?: string }).sha !== f.sha) return json({ message: 'Head branch was modified. Review and try the merge again.' }, 409);
        f.merged = true;
        made = Object.assign(f.issues[2]!, { state: 'closed', updated_at: now });
      } else if (u.pathname === '/repos/lab/maps/pulls/3/reviews') {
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
    if (u.pathname === '/repos/lab/maps/pulls/3') return json({ state: f.merged ? 'closed' : 'open', merged: f.merged, mergeable_state: f.stands.length > 1 ? f.stands.shift() : f.stands[0], user: { login: 'ada' }, additions: 2, deletions: 1, changed_files: 2, head: { sha: f.sha, ref: '31-legend' }, base: { ref: 'main' } });
    if (u.pathname === '/repos/lab/maps') return json({ ...repo('lab/maps'), default_branch: 'main', permissions: { push: true }, allow_merge_commit: true, allow_squash_merge: true, allow_rebase_merge: false });
    if (u.pathname === '/repos/lab/maps/pulls/3/files') return json([{ filename: 'src/legend.ts', status: 'modified', additions: 2, deletions: 1, patch: '@@ -1,2 +1,3 @@\n const a = 1;\n-const b = 2;\n+const b = "<img src=x onerror=window.bad=1>";\n+const c = 3;' }, { filename: 'map.png', status: 'added', additions: 0, deletions: 0 }]);
    if (u.pathname === '/repos/lab/maps/pulls/3/reviews') return json(f.reviews);
    if (u.pathname.endsWith('/check-runs')) return f.noChecks ? json({ message: 'Resource not accessible' }, 403) : json({ check_runs: [{ name: 'build', status: 'completed', conclusion: 'success', html_url: 'https://github.com/x' }, { name: 'test', status: 'completed', conclusion: f.fine ? 'success' : 'failure', html_url: 'https://github.com/x' }] });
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
  await page.getByRole('button', { name: 'Use a token instead' }).click();
  await page.getByLabel('Your GitHub token').fill('good');
  await page.getByRole('button', { name: 'Start' }).click();
  await expect(page.getByRole('link', { name: 'Now, 2 wait' })).toBeVisible();
  await expect(page.getByText(/^Read today/)).toBeVisible();
}
const home = (page: Page) => page.goto(`${app}#/`);
// what a thumb does: from one point to another
async function swipe(page: Page, on: Locator, by: number) {
  const b = (await on.boundingBox())!;
  const x = by > 0 ? b.x + 90 : b.x + b.width - 90;
  await page.mouse.move(x, b.y + b.height / 2);
  await page.mouse.down();
  await page.mouse.move(x + by, b.y + b.height / 2, { steps: 8 });
  await page.mouse.up();
}
const row = (page: Page, title: string) => page.locator('.pk-item', { hasText: title });

test.use({ viewport: { width: 390, height: 844 } });

test('every organisation on one page, and a text that anyone wrote runs nothing', async ({ page, context }) => {
  const errs = errors(page);
  const f = await github(context);
  await page.goto(app);
  await page.getByRole('button', { name: 'Use a token instead' }).click();
  await page.getByLabel('Your GitHub token').fill('wrong');
  await page.getByRole('button', { name: 'Start' }).click();
  await expect(page.getByRole('alert')).toContainText('does not accept this token');
  await login(page);
  await page.goto(`${app}#/nowhere`); // an old address: the first page, not an empty one
  await expect(page.getByRole('heading', { name: 'Now' })).toBeVisible();
  await page.getByRole('link', { name: 'Search' }).click();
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
  await page.getByRole('link', { name: 'Back' }).click();
  await page.getByRole('link', { name: 'New issue' }).click();
  await page.getByLabel('Title').fill('An idea on the train');
  await page.getByLabel('Repository').selectOption('lab/maps');
  await page.getByRole('button', { name: 'Keep it, and send it once online' }).click();
  await expect(page.getByRole('link', { name: '3 not sent' })).toBeVisible();
  await page.reload();
  await expect(page.getByRole('link', { name: '3 not sent' })).toBeVisible();
  expect(f.posts).toEqual([]);
  await context.setOffline((f.off = false));
  await expect(page.getByRole('link', { name: /not sent/ })).toHaveCount(0);
  expect(f.posts).toEqual([
    'POST /repos/lab/maps/issues/1/comments {"body":"Move it down"}',
    'PATCH /repos/lab/maps/issues/1 {"state":"closed"}',
    'POST /repos/lab/maps/issues {"title":"An idea on the train","body":""}',
  ]);
});

test('the network comes back during a try that had none: what waits is sent', async ({ page, context }) => {
  const f = await github(context);
  await login(page);
  await page.getByText('The legend overlaps the map').click();
  await expect(page.getByText(/^Read today/)).toBeVisible();
  await expect(page.getByRole('button', { name: 'Read again' })).toBeVisible();
  let free = () => {};
  let held = false;
  const wait = new Promise<void>((r) => (free = r));
  await context.route('https://api.github.com/**', async (r) => ((held = true), await wait, r.abort()), { times: 1 });
  await page.getByLabel('Add a comment').fill('In the tunnel');
  await page.getByRole('button', { name: 'Comment', exact: true }).click();
  await expect.poll(() => held).toBe(true);
  await page.evaluate(() => dispatchEvent(new Event('online')));
  free();
  await expect.poll(() => f.posts).toEqual(['POST /repos/lab/maps/issues/1/comments {"body":"In the tunnel"}']);
});

test('online, but nothing answers yet: it tries again by itself', async ({ page, context }) => {
  await page.clock.install();
  const f = await github(context);
  await login(page);
  await page.getByText('The legend overlaps the map').click();
  await expect(page.getByRole('button', { name: 'Read again' })).toBeVisible();
  f.off = true;
  await page.getByLabel('Add a comment').fill('Too early');
  await page.getByRole('button', { name: 'Comment', exact: true }).click();
  await expect(page.getByText('GitHub does not answer.').first()).toBeVisible();
  f.off = false;
  await page.clock.runFor(11_000);
  await expect.poll(() => f.posts).toHaveLength(1);
  await expect(page.getByRole('link', { name: /not sent/ })).toHaveCount(0);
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
  await home(page);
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
  await expect(page.getByText('All you wrote is sent.')).toBeVisible();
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
  await page.getByRole('button', { name: /^Labels/ }).click();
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
  await page.getByRole('button', { name: /^Labels/ }).click();
  await page.getByLabel('Title').fill('Mine');
  f.issues[0]!.title = 'Theirs';
  await page.getByRole('button', { name: 'Save' }).click();
  await page.getByRole('link', { name: '1 not sent' }).click();
  await expect(page.getByText('The title changed meanwhile: “Theirs”.')).toBeVisible();
  expect(f.issues[0]!.title).toBe('Theirs');
  await page.getByRole('button', { name: 'Use my title' }).click();
  await expect(page.getByText('All you wrote is sent.')).toBeVisible();
  expect(f.issues[0]!.title).toBe('Mine');
});

test('a pull request: its checks and changes, offline too, and a review of what was read', async ({ page, context }) => {
  const errs = errors(page);
  const f = await github(context);
  await login(page);
  await expect(row(page, 'A pull request')).toContainText('Read');
  await context.setOffline((f.off = true));
  await page.getByText('A pull request', { exact: true }).click();
  await expect(page.getByRole('region', { name: 'src/legend.ts' })).toBeVisible(); // read ahead
  await expect(page.locator('[data-line=add] code').first()).toContainText('<img src=x');
  await expect(page.locator('[data-line=cut] button')).toHaveAttribute('data-n', '2');
  const yes = page.getByRole('button', { name: 'Approve', exact: true });
  await expect(page.getByRole('button', { name: 'Approve, once you saw all 2 files' })).toBeDisabled();
  await page.getByRole('button', { name: 'The next file' }).click();
  await expect(page.getByText('No text to show')).toBeVisible();
  await expect(yes).toBeDisabled(); // no network
  f.noChecks = true; // a token that may not read GitHub's checks: its Actions stand in
  await context.setOffline((f.off = false));
  await expect(yes).toBeEnabled();
  await page.getByRole('link', { name: 'The pull request' }).click();
  await page.getByRole('button', { name: 'Checks: 1 running' }).click();
  await expect(page.locator('.pk-checks')).toContainText('ci');
  await page.goBack();
  await page.getByRole('button', { name: 'The next file' }).click();
  await expect(yes).toBeEnabled();
  // new commits come with a reading in the background: the page keeps what is
  // read, and takes no yes until the new ones were shown
  const a = f.sha;
  f.sha = 'c'.repeat(40);
  await page.waitForTimeout(2000); // past the moment in which an old copy is replaced
  await page.getByRole('button', { name: 'Read again' }).click();
  await expect(page.getByText('New commits came while you read.')).toBeVisible();
  await expect(yes).toBeDisabled();
  await page.getByRole('button', { name: 'Your review' }).click();
  await expect(page.getByText(`It is about the commit ${a.slice(0, 7)}`)).toBeVisible();
  await page.keyboard.press('Escape');
  await page.getByRole('button', { name: 'Show the new changes' }).click();
  await expect(page.getByRole('button', { name: 'Approve, once you saw all 2 files' })).toBeDisabled(); // nothing of them was seen
  await page.getByRole('button', { name: 'The next file' }).click();
  // new commits between the reading and the yes: what was noted on a line is kept
  await page.getByRole('button', { name: 'The file before' }).click();
  await page.getByRole('button', { name: 'const c = 3;' }).click();
  await page.getByLabel('Note on line 3').fill('Too many?');
  f.sha = 'b'.repeat(40);
  await yes.click();
  await expect(page.getByRole('alert')).toContainText('The changes moved since you read them');
  expect(f.reviews).toEqual([]);
  await expect(page.getByRole('button', { name: 'Approve, once you saw all 2 files' })).toBeDisabled(); // the new ones are here
  await page.getByRole('button', { name: 'Your review' }).click();
  await expect(page.getByLabel('Your review').getByRole('textbox')).toHaveValue('`src/legend.ts:3` Too many?');
  await page.keyboard.press('Escape');
  // a note on a line, and the yes
  await page.getByRole('button', { name: 'const c = 3;' }).click();
  await page.getByLabel('Note on line 3').fill('Why three?');
  await page.getByRole('button', { name: 'The next file' }).click();
  await page.getByRole('button', { name: 'Your review, 1 note' }).click();
  await expect(page.getByText('It is about the commit bbbbbbb, with 1 note on its lines')).toBeVisible();
  await page.getByLabel('Your review').getByRole('textbox').fill('Good, thank you');
  await page.getByLabel('Your review').getByRole('button', { name: 'Approve' }).click();
  await expect(page.getByText('Approved', { exact: true })).toBeVisible();
  expect(f.reviews).toMatchObject([{ state: 'APPROVED', commit_id: 'b'.repeat(40), body_html: 'Good, thank you' }]);
  expect(f.posts.at(-1)).toContain('"comments":[{"path":"src/legend.ts","line":3,"side":"RIGHT","body":"Why three?"}]');
  // the next that waits: the one with a comment to answer
  await page.getByRole('button', { name: 'The next that waits' }).click();
  await expect(page.getByRole('heading', { name: 'The legend overlaps the map' })).toBeVisible();
  expect(await page.evaluate(() => (window as unknown as { bad?: number }).bad)).toBeUndefined();
  expect(errs).toEqual([]);
});

test('merge: what was read alone, once more asked, and never past the rules of the branch', async ({ page, context }) => {
  const errs = errors(page);
  const f = await github(context);
  const merges = () => f.posts.filter((p) => p.includes('/merge '));
  f.issues[2]!.user = { login: 'me' }; // your own, or your agent's with your account
  f.reviews.push({ user: { login: 'ada' }, state: 'APPROVED', commit_id: f.sha, body_html: '', submitted_at: new Date().toISOString() });
  await login(page);
  // a check failed: a swipe asks the agent to repair it, and it can be taken back
  await expect(row(page, 'A pull request')).toContainText('Repair');
  await swipe(page, row(page, 'A pull request'), 150);
  await expect(page.getByText('Asked @claude')).toBeVisible();
  await expect(page.getByRole('link', { name: 'Now, 1 wait' })).toBeVisible(); // not twice
  await page.getByRole('button', { name: 'Undo' }).click();
  await expect(page.getByRole('link', { name: /not sent/ })).toHaveCount(0);
  await expect(row(page, 'A pull request')).toContainText('Repair');

  await page.getByText('A pull request', { exact: true }).click();
  const sure = page.getByRole('button', { name: 'Merge into main' });
  const first = page.getByRole('button', { name: 'Merge', exact: true });
  const alert = page.getByRole('alert');
  await first.click();
  await expect(page.getByText('Merge aaaaaaa into main?')).toBeVisible();
  await expect(page.getByText('Checks: 1 failed, 1 passed. Approved by ada.')).toBeVisible();
  await expect(sure).toBeFocused();
  await expect(page.getByRole('button', { name: 'Rebase' })).toHaveCount(0); // the repository does not allow it
  await page.getByRole('button', { name: 'Cancel' }).click();
  await expect(sure).toHaveCount(0);

  // commits that came between the question and the yes
  await first.click();
  await page.getByRole('button', { name: 'One commit' }).click(); // kept for the next times
  f.sha = 'b'.repeat(40);
  await sure.click();
  await expect(alert).toContainText('The changes moved since you read them');
  // rules that are not met: GitHub would let an administrator past them
  await first.click();
  await expect(page.getByText('Merge bbbbbbb into main?')).toBeVisible();
  f.stands = ['blocked'];
  await sure.click();
  await expect(alert).toContainText('The rules of main are not met yet');
  await expect(first).toHaveCount(0);
  expect(merges()).toEqual([]);

  // all is well: it slides. No network, then a login that may not write code
  f.stands = ['clean'];
  f.fine = true;
  await page.getByRole('button', { name: 'Read again' }).click();
  await expect(sure).toBeEnabled();
  await context.setOffline((f.off = true));
  await expect(page.getByText('Merge needs a network')).toBeVisible();
  await context.setOffline((f.off = false));
  await expect(sure).toBeEnabled();
  await swipe(page, sure, 90); // not to the end: nothing
  await expect(page.getByRole('dialog')).toHaveCount(0);
  const slide = async () => {
    const b = (await sure.boundingBox())!;
    await page.mouse.move(b.x + 30, b.y + 30);
    await page.mouse.down();
    await page.mouse.move(b.x + b.width, b.y + 30, { steps: 10 });
    await page.mouse.up();
  };
  f.may = false;
  await slide();
  await expect(alert).toContainText('It needs “Contents: read and write”');
  f.may = true;
  f.posts.length = 0;

  // GitHub works it out for a moment; the answer is lost, and it was merged
  f.stands = ['unknown', 'clean'];
  f.lose = true;
  await expect(sure).toBeEnabled();
  await slide();
  await expect(page.getByText('Merged into main')).toBeVisible();
  f.lose = false;
  expect(merges()).toEqual([`PUT /repos/lab/maps/pulls/3/merge {"sha":"${'b'.repeat(40)}","merge_method":"squash"}`]);
  await expect(sure).toHaveCount(0);

  // and one with an answer; then the next that waits
  f.merged = false;
  f.issues[2]!.state = 'open';
  await page.reload();
  await expect(sure).toBeEnabled();
  await slide();
  await expect(page.getByText('Merged', { exact: true })).toBeVisible();
  expect(merges()).toHaveLength(2);
  await page.getByRole('button', { name: 'The next that waits' }).click();
  await expect(page.getByRole('heading', { name: 'The legend overlaps the map' })).toBeVisible();
  expect(errs).toEqual([]);
});

test('a swipe puts off and brings back, a held row shows all, a quick answer can be undone', async ({ page, context }) => {
  await page.clock.install();
  const f = await github(context);
  await login(page);
  const legend = row(page, 'The legend overlaps the map');
  const hint = page.getByText('Swipe a row, or hold it');
  await expect(hint).toBeVisible();
  await swipe(page, legend, -40); // a little: nothing
  await expect(legend).toBeVisible();
  await swipe(page, legend, -150);
  await expect(hint).toHaveCount(0); // done once: known
  await expect(page.getByRole('link', { name: 'Now, 1 wait' })).toBeVisible();
  await page.getByRole('button', { name: 'Undo' }).click();
  await expect(page.getByRole('link', { name: 'Now, 2 wait' })).toBeVisible();
  await swipe(page, legend, -150);
  await expect(page.getByText('Tomorrow')).toBeVisible(); // said once it is on the disk
  await page.getByRole('button', { name: 'Another day' }).click();
  await page.getByRole('group', { name: 'Later' }).getByRole('button', { name: 'In a month' }).click();
  await expect(page.getByRole('status').filter({ hasText: 'In a month' })).toBeVisible();
  await page.getByRole('button', { name: 'Another day' }).click();
  await page.getByRole('group', { name: 'Later' }).getByRole('button', { name: 'Tomorrow' }).click();
  await expect(page.getByText('Tomorrow')).toBeVisible();
  await page.reload();
  await expect(page.getByRole('link', { name: 'Now, 1 wait' })).toBeVisible();
  await page.getByRole('button', { name: '1 later' }).click();
  await expect(legend).toBeVisible();
  await page.clock.fastForward(26 * 3_600_000); // the next day
  await expect(page.getByRole('link', { name: 'Now, 2 wait' })).toBeVisible();

  // a thumb that stays
  const b = (await legend.boundingBox())!;
  const cdp = await context.newCDPSession(page);
  const touch = (type: 'touchStart' | 'touchEnd') => cdp.send('Input.dispatchTouchEvent', { type, touchPoints: type === 'touchEnd' ? [] : [{ x: b.x + 150, y: b.y + 20 }] });
  await touch('touchStart');
  await page.clock.runFor(500);
  const sheet = page.getByRole('dialog', { name: 'The legend overlaps the map' });
  await expect(sheet).toBeVisible();
  await touch('touchEnd'); // it lifts over the sheet: no press on it
  await page.clock.runFor(100);
  await expect(sheet).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(sheet).toHaveCount(0);
  // the same by its dots, for a keyboard and a screen reader
  await legend.getByRole('button', { name: 'More for The legend overlaps the map' }).click();
  await sheet.getByRole('button', { name: 'Answer' }).click();
  await expect(page.getByLabel('Add a comment')).toBeFocused();
  await page.getByRole('button', { name: 'Why?' }).click();
  await expect(page.locator('.pk-comment', { hasText: 'Why?' })).toContainText('not sent');
  await page.getByRole('button', { name: 'Undo' }).click();
  await expect(page.locator('.pk-comment', { hasText: 'Why?' })).toHaveCount(0);
  await page.getByLabel('Add a comment').click();
  await page.getByRole('button', { name: 'Good' }).click();
  await expect(page.getByRole('button', { name: 'Undo' })).toBeVisible();
  expect(f.posts).toEqual([]); // it can still be undone
  await page.clock.runFor(7000);
  await expect.poll(() => f.posts).toEqual(['POST /repos/lab/maps/issues/1/comments {"body":"Good"}']);
  await expect(page.getByRole('button', { name: 'Undo' })).toHaveCount(0);
  // answered: it waits for you no more as an answer, but it is yours to do
  await page.getByRole('link', { name: 'Back' }).click();
  await expect(legend).toContainText('Do');
});

test('back to the same place, pulled down it reads again, and the icon says how much waits', async ({ page, context }) => {
  const errs = errors(page);
  const f = await github(context);
  const like = f.issues[0]!;
  for (let n = 10; n < 60; n++) f.issues.push({ ...like, number: n, title: `Station ${n}`, comments: 0, body_html: '' });
  await context.addInitScript(() => {
    navigator.setAppBadge = async (n) => void ((window as unknown as { badge?: number | undefined }).badge = n);
  });
  await page.goto(app);
  await page.getByRole('button', { name: 'Use a token instead' }).click();
  await page.getByLabel('Your GitHub token').fill('good');
  await page.getByRole('button', { name: 'Start' }).click();
  await expect(page.getByRole('link', { name: 'Now, 52 wait' })).toBeVisible();
  await expect.poll(() => page.evaluate(() => (window as unknown as { badge?: number }).badge)).toBe(52);
  await expect(page.getByText(/^Read today/)).toBeVisible();
  // more rows come by themselves, and back is where the thumb was
  await expect(page.locator('.pk-item')).toHaveCount(20);
  await page.evaluate(() => scrollTo(0, 1200));
  const at = row(page, 'Station 25');
  await at.scrollIntoViewIfNeeded();
  const was = await page.evaluate(() => scrollY);
  expect(was).toBeGreaterThan(300);
  await at.getByRole('link').click();
  await expect(page.getByRole('heading', { name: 'Station 25' })).toBeVisible();
  expect(await page.evaluate(() => scrollY)).toBe(0);
  await page.getByRole('link', { name: 'Back' }).click();
  await expect.poll(() => page.evaluate(() => scrollY)).toBe(was);

  await page.evaluate(() => scrollTo(0, 0));
  f.asked.length = 0;
  const pull = (by: number) => page.evaluate((y) => {
    const send = (type: string, x: number, at: number) => {
      const t = new Touch({ identifier: 1, target: document.body, clientX: x, clientY: at });
      dispatchEvent(new TouchEvent(type, { touches: type === 'touchend' ? [] : [t], changedTouches: [t], cancelable: true }));
    };
    send('touchstart', 200, 100);
    send('touchmove', 196, 101); // a thumb begins a little to the side
    for (let d = 10; d <= y; d += 10) send('touchmove', 196 - d / 10, 100 + d);
    send('touchend', 196 - y / 10, 100 + y);
  }, by);
  await pull(60); // not far enough
  await page.waitForTimeout(200);
  expect(f.asked).toEqual([]);
  // nothing new: asked again to the letter, which GitHub does not count
  const said = () => f.asked.filter((a) => a.startsWith('GET /repos/lab/maps/issues?'));
  const ring = page.locator('.pk-pull');
  // its steps are written down as they come: the last one is short
  await page.evaluate(() => {
    const steps: string[] = ((window as unknown as { steps: string[] }).steps = []);
    new MutationObserver(() => {
      const now = document.querySelector<HTMLElement>('.pk-pull')?.dataset.step ?? '';
      if (now !== steps.at(-1)) steps.push(now);
    }).observe(document.body, { subtree: true, childList: true, attributes: true, attributeFilter: ['data-step'] });
  });
  await pull(200);
  await expect.poll(() => page.evaluate(() => (window as unknown as { steps: string[] }).steps.slice(-3))).toEqual(['read', 'done', '']); // it stays while it reads
  await expect(ring).toHaveCount(0);
  expect(said().length).toBe(1);
  await expect(page.getByText(/^Read today/)).toBeVisible();
  await pull(200);
  await expect.poll(() => said().length).toBe(2);
  expect(said()[1]).toBe(said()[0]);
  expect(errs).toEqual([]);
});

test('the board: a swipe moves an issue to the next step, search finds or makes one', async ({ page, context }) => {
  await page.clock.install();
  const errs = errors(page);
  const f = await github(context);
  await login(page);
  await page.getByRole('link', { name: 'Board' }).click();
  await expect(page.getByText('What do you do first?')).toBeVisible();
  f.issues[0]!.labels = [{ name: 'status:ready', color: '' }, { name: 'prio:p1', color: '' }];
  f.issues[0]!.updated_at = new Date().toISOString();
  await page.getByRole('button', { name: 'Read again' }).click();
  const lane = (n: string) => page.getByRole('button', { name: n }).filter({ has: page.locator('span') });
  await expect(lane('To do')).toHaveText('2To do'); // the one with a step, and the other issue there
  await lane('To do').click();
  await swipe(page, row(page, 'The legend overlaps the map'), 150);
  await expect(lane('Doing')).toHaveText('1Doing');
  await page.clock.runFor(7000);
  await expect.poll(() => (f.issues[0]!.labels as { name: string }[]).map((l) => l.name)).toEqual(['prio:p1', 'status:in-progress']);
  // to the last one: closed, and undone in time
  await expect(page.getByRole('link', { name: /not sent/ })).toHaveCount(0);
  await lane('Doing').click();
  await row(page, 'The legend overlaps the map').getByRole('button', { name: /^More/ }).click();
  await page.getByRole('group', { name: 'Step', exact: true }).getByRole('button', { name: 'Done' }).click();
  await expect(lane('Done')).toHaveText('1Done');
  await page.getByRole('button', { name: 'Undo' }).click();
  await expect(lane('Done')).toHaveText('0Done');
  expect(f.issues[0]!.state).toBe('open');

  await page.getByRole('link', { name: 'Search' }).click();
  const field = page.getByLabel('Search every issue here');
  await field.fill('legend');
  await expect(page.locator('.pk-item')).toHaveCount(1);
  await page.getByRole('button', { name: 'Pull requests' }).click();
  await expect(page.getByText('Not on this phone')).toBeVisible();
  await page.getByRole('button', { name: 'Pull requests' }).click();
  await page.getByText('The legend overlaps the map').click();
  await page.getByRole('link', { name: 'Back' }).click();
  await expect(field).toHaveValue('legend'); // the same search
  await field.fill('Print it in A3');
  await page.getByRole('button', { name: 'New issue: “Print it in A3”' }).click();
  await expect(page.getByLabel('Title')).toHaveValue('Print it in A3');
  expect(errs).toEqual([]);
});

test('repositories: found by a word, pinned, with their own picture, or hidden', async ({ page, context }) => {
  const errs = errors(page);
  const f = await github(context);
  const looked: string[] = [];
  await context.route('https://api.github.com/repos/lab/maps/contents/**', async (r) => {
    if (f.off) return r.abort();
    const p = new URL(r.request().url()).pathname.replace('/repos/lab/maps/contents/', '');
    const h = { 'Access-Control-Allow-Origin': '*', 'Access-Control-Allow-Headers': '*' };
    if (r.request().method() === 'OPTIONS') return r.fulfill({ status: 204, headers: h });
    looked.push(p);
    const svg = Buffer.from('<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 8 8"><circle cx="4" cy="4" r="4" fill="teal"/></svg>').toString('base64');
    return r.fulfill({ headers: h, json: p === '' ? [{ name: 'README.md' }, { name: 'public' }] : p === 'public' ? [{ name: 'favicon.svg' }] : { content: svg } });
  });
  await login(page);
  await page.getByRole('link', { name: 'Search' }).click();
  await page.getByLabel('Search every issue here').fill('map');
  const found = page.getByRole('region', { name: 'Repositories' });
  await expect(found.getByRole('link')).toHaveCount(1);
  await expect(found.getByRole('link')).toContainText('2 wait');
  await expect(found.locator('img')).toHaveAttribute('src', /^data:image\/svg/);
  await page.getByRole('button', { name: 'Pin maps' }).click();
  await expect(page.getByRole('button', { name: 'Pin maps' })).toHaveAttribute('aria-pressed', 'true');
  await page.getByLabel('Search every issue here').fill('');
  await context.setOffline((f.off = true));
  await home(page);
  await page.reload();
  const pins = page.getByRole('navigation', { name: 'Pinned' });
  await expect(pins.getByRole('link', { name: 'maps, 2 wait' })).toBeVisible();
  await expect(pins.locator('img')).toHaveAttribute('src', /^data:image\/svg/); // kept, with no network
  expect(looked).toEqual(['', 'public', 'public/favicon.svg']); // looked for once
  await pins.getByRole('link').click();
  await expect(page.getByRole('heading', { name: 'maps' })).toBeVisible();
  await page.getByRole('button', { name: 'Hide' }).click();
  await home(page);
  await expect(page.getByRole('link', { name: 'Now, 0 wait' })).toBeVisible();
  await expect(pins).toHaveCount(0);
  await context.setOffline((f.off = false));
  f.asked.length = 0;
  await page.getByRole('button', { name: 'Read again' }).click();
  await expect.poll(() => f.asked.some((q) => q.startsWith('GET /repos/me/notes/issues'))).toBe(true);
  expect(f.asked.filter((q) => q.startsWith('GET /repos/lab/maps/issues?'))).toEqual([]); // not read
  await page.getByRole('link', { name: 'Search' }).click();
  await page.getByRole('button', { name: '1 hidden' }).click();
  await page.getByRole('button', { name: 'Show maps' }).click();
  await expect(page.getByRole('link', { name: 'Now, 2 wait' })).toBeVisible();
  // the theme stays
  await page.getByRole('link', { name: 'Settings' }).click();
  await page.getByRole('button', { name: 'Embers' }).click();
  await page.reload();
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'embers');
  expect(errs).toEqual([]);
});

test('one filter for Now, the board and Search, kept on Now, and what is new', async ({ page, context }) => {
  const errs = errors(page);
  const f = await github(context);
  f.issues.push({ ...f.issues[0]!, number: 4, title: 'Print the map', assignees: [{ login: 'me' }], labels: [{ name: 'print', color: '0000ff' }], comments: 0, user: { login: 'me' } });
  await page.goto(app);
  await page.getByRole('button', { name: 'Use a token instead' }).click();
  await page.getByLabel('Your GitHub token').fill('good');
  await page.getByRole('button', { name: 'Start' }).click();
  await expect(page.getByRole('link', { name: 'Now, 3 wait' })).toBeVisible();
  await expect(page.getByText(/^Read today/)).toBeVisible();
  const print = row(page, 'Print the map');
  const legend = row(page, 'The legend overlaps the map');
  await page.getByRole('button', { name: 'Filter', exact: true }).click();
  const sheet = page.getByRole('dialog', { name: 'Filter' });
  await sheet.getByLabel('Find a label, a person or a repository').fill('pri');
  await sheet.getByRole('button', { name: 'print 1' }).click();
  await expect(sheet.getByRole('status')).toHaveText('1 issue');
  await sheet.getByRole('button', { name: 'Keep on Now' }).click();
  await page.keyboard.press('Escape');
  await expect(print).toBeVisible();
  await expect(legend).toHaveCount(0);
  await page.getByRole('link', { name: 'Search' }).click();
  await expect(print).toBeVisible();
  await expect(legend).toHaveCount(0); // the same filter
  await page.getByRole('button', { name: 'Take print off the filter' }).click();
  await page.getByRole('button', { name: 'By kind' }).click();
  await expect(page.getByRole('heading', { name: 'Maps 3 open' })).toBeVisible();
  // a board with no step begins with one press
  await page.getByRole('link', { name: 'Board' }).click();
  await page.getByRole('button', { name: 'Start Print the map' }).click();
  await expect(page.getByRole('button', { name: '1 Doing' })).toHaveAttribute('aria-pressed', 'true');
  await expect(print).toBeVisible();
  await page.getByRole('button', { name: 'Undo' }).click();
  // the board of one repository
  await page.goto(`${app}#/r/me%2Fnotes`);
  await page.getByRole('main').getByRole('link', { name: 'Board' }).click();
  await expect(page.getByText('Nothing is open here')).toBeVisible();
  await page.getByRole('button', { name: 'Take notes off the filter' }).click();

  // kept: one press
  await home(page);
  await page.reload();
  await expect(legend).toBeVisible();
  await page.getByRole('button', { name: 'Filter: print' }).click();
  await expect(legend).toHaveCount(0);
  await page.getByRole('button', { name: 'Filter: print' }).click();
  await page.getByRole('button', { name: 'Filter', exact: true }).click();
  await sheet.getByRole('button', { name: 'By repository' }).click();
  await page.keyboard.press('Escape');
  await expect(page.getByRole('region', { name: 'maps' }).locator('.pk-item')).toHaveCount(3);

  // another person closes it: no longer to do, but new
  Object.assign(f.issues[3]!, { state: 'closed', updated_at: new Date().toISOString() });
  await page.getByRole('button', { name: 'Read again' }).click();
  const news = page.getByRole('region', { name: /^New for you/ });
  await expect(news.getByText('Print the map')).toBeVisible();
  await page.getByRole('button', { name: 'Mark all as read' }).click();
  await expect(news).toHaveCount(0);
  await page.reload();
  await expect(legend).toBeVisible();
  await expect(news).toHaveCount(0);
  expect(errs).toEqual([]);
});

test('a box of the text is ticked with one press, and what another person wrote meanwhile stays', async ({ page, context }) => {
  const errs = errors(page);
  const f = await github(context);
  const text = 'To do\n\n- [ ] Print **two** maps\n  - [x] Ask ada\n- [ ] Call\n- [ ] Call\n';
  const list = { ...f.issues[0]!, number: 4, title: 'The fair', assignees: [], body: text, comments: 0, get body_html(): string {
    return (this as { body: string }).body.replace('To do\n\n', '<p>To do</p><ul>\n').replace(/^(?: *)- \[(.)\] (.*)\n/gm, (_, x: string, t: string) => `<li><input type="checkbox" disabled${x === 'x' ? ' checked' : ''}> ${t.replace(/\*\*(.+?)\*\*/, '<strong>$1</strong>')}</li>`);
  } };
  f.issues.push(list as never);
  await login(page);
  await page.goto(`${app}#/i/lab%2Fmaps/4`);
  const box = (name: string) => page.getByRole('checkbox', { name });
  await page.getByText('Print two maps').click(); // on its words, too
  await expect(box('Print two maps')).toBeChecked();
  await box('Call').last().press('Space');
  await expect(box('Call').last()).toBeFocused();
  await box('Ask ada').click();
  await box('Ask ada').click(); // taken back before it was sent
  await expect(box('Ask ada')).toBeChecked();
  (list as { body: string }).body = text.replace('- [ ] Print', '- [ ] New line\n- [ ] Print'); // ada, meanwhile
  await expect.poll(() => f.posts.length, { timeout: 15_000 }).toBe(2);
  expect((list as { body: string }).body).toBe('To do\n\n- [ ] New line\n- [x] Print **two** maps\n  - [x] Ask ada\n- [ ] Call\n- [x] Call\n');
  await expect(box('New line')).not.toBeChecked();
  await expect(box('Print two maps')).toBeChecked();

  // offline, and its line is gone: nothing is written, and it says so
  await context.setOffline((f.off = true));
  await box('Ask ada').click();
  await expect(page.getByText('Your changes are not sent')).toBeVisible();
  (list as { body: string }).body = text.replace('Ask ada', 'Ask ben');
  await context.setOffline((f.off = false));
  await page.goto(`${app}#/waiting`);
  await expect(page.getByText('This box is no longer in the text: “Ask ada”.')).toBeVisible({ timeout: 15_000 });
  expect(f.posts).toHaveLength(2);
  expect(errs).toEqual([]);
});

test('a release: what is in it, one slide, and how far it is; never of a commit that was not shown', async ({ page, context }) => {
  const errs = errors(page);
  const f = await github(context);
  f.fine = true;
  const g = { sha: 'c'.repeat(40), runs: [] as { id: number; status: string; conclusion: string | null; html_url: string }[], posts: [] as unknown[], lose: false, may: true };
  await context.route(/api\.github\.com\/repos\/lab\/maps\/(contents|actions|releases|commits\/main$|compare)/, async (r) => {
    const h = { 'Access-Control-Allow-Origin': '*', 'Access-Control-Allow-Headers': '*', 'Access-Control-Allow-Methods': '*' };
    const q = r.request();
    const p = new URL(q.url()).pathname.replace('/repos/lab/maps/', '');
    const json = (v: unknown, status = 200) => r.fulfill({ status, headers: h, json: v });
    if (q.method() === 'OPTIONS') return r.fulfill({ status: 204, headers: h });
    if (p === 'contents/.github/workflows/release.yml') return json({ content: btoa('on:\n  workflow_dispatch:\n    inputs:\n      version:\n        required: true\n') });
    if (p === 'releases/latest') return json({ tag_name: 'v1.4.2' });
    if (p === 'commits/main') return json({ sha: g.sha });
    if (p.startsWith('compare/v1.4.2...')) return json({ ahead_by: 3, commits: ['wip', 'Merge pull request #7 from ada/x\n\nA legend for all', 'Print the map (#9)'].map((message) => ({ commit: { message } })) });
    if (p === 'actions/workflows/release.yml/runs') return json({ workflow_runs: g.runs });
    if (p === 'actions/workflows/release.yml/dispatches') {
      if (!g.may) return json({ message: 'Resource not accessible by integration' }, 403);
      g.posts.push(q.postDataJSON());
      g.runs.unshift({ id: g.posts.length + 10, status: 'in_progress', conclusion: null, html_url: 'https://github.com/lab/maps/actions/runs/11' });
      return g.lose ? r.abort() : r.fulfill({ status: 204, headers: h });
    }
    const run = g.runs.find((x) => p.startsWith(`actions/runs/${x.id}`));
    if (run && p.endsWith('/jobs')) return json({ jobs: [{ steps: [{ name: 'Set up', status: 'completed', conclusion: 'success' }, { name: 'Build the programs', status: run.status, conclusion: run.conclusion }] }] });
    return run ? json(run) : json({ message: 'Not Found' }, 404);
  });
  await login(page);
  await page.goto(`${app}#/r/lab%2Fmaps`);
  await page.getByRole('button', { name: 'Release' }).click();
  const sheet = page.getByRole('dialog', { name: 'Release maps' });
  await expect(sheet.getByRole('listitem')).toHaveText(['Print the map #9', 'A legend for all #7']);
  await expect(sheet.getByText('All checks of main passed.')).toBeVisible();
  await expect(sheet.getByRole('button', { name: /^1\.4\.3/ })).toHaveAttribute('aria-pressed', 'true');
  await sheet.getByRole('button', { name: /^1\.5\.0/ }).click();
  // main moves while one looks: nothing is released
  g.sha = 'd'.repeat(40);
  await sheet.getByRole('button', { name: 'Release 1.5.0' }).press('Enter');
  expect(g.posts).toEqual([]); // one press asks
  await sheet.getByRole('button', { name: 'Release 1.5.0' }).click();
  await expect(sheet.getByRole('alert')).toContainText('main moved');
  // a login without the right says which one it lacks
  g.may = false;
  await sheet.getByRole('button', { name: 'Look again' }).click();
  await sheet.getByRole('button', { name: 'Release 1.4.3' }).press('Enter');
  await sheet.getByRole('button', { name: 'Release 1.4.3' }).click();
  await expect(sheet.getByRole('alert')).toContainText('Actions: read and write');
  // pressed once, also when the answer is lost
  Object.assign(g, { may: true, lose: true });
  await sheet.getByRole('button', { name: 'Look again' }).click();
  await sheet.getByRole('button', { name: 'Release 1.4.3' }).press('Enter');
  await sheet.getByRole('button', { name: 'Release 1.4.3' }).click();
  await expect(sheet.getByRole('status')).toHaveText('Releasing 1.4.3');
  await expect(sheet).toContainText('Build the programs');
  expect(g.posts).toEqual([{ ref: 'main', inputs: { version: '1.4.3' } }]);
  // closed and opened again, it is still followed
  await page.keyboard.press('Escape');
  await page.getByRole('button', { name: 'Release' }).click();
  await expect(sheet.getByRole('status')).toHaveText('Releasing 1.4.3');
  Object.assign(g.runs[0]!, { status: 'completed', conclusion: 'success' });
  await expect(sheet.getByRole('status')).toHaveText('1.4.3 is released', { timeout: 8000 });
  await expect(sheet.getByRole('link', { name: 'See it' })).toHaveAttribute('href', 'https://github.com/lab/maps/releases/tag/v1.4.3');
  expect(errs).toEqual([]);
});

test('several at once: put off, labelled or closed, and taken back at once', async ({ page, context }) => {
  const errs = errors(page);
  const f = await github(context);
  await login(page);
  await page.goto(`${app}#/r/lab%2Fmaps`);
  const legend = row(page, 'The legend overlaps the map');
  await legend.getByRole('button', { name: 'More for The legend overlaps the map' }).click();
  await page.getByRole('dialog').getByRole('button', { name: 'Select' }).click();
  await page.getByRole('checkbox', { name: /An unkind text/ }).click();
  const bar = page.getByRole('toolbar', { name: 'The chosen issues' });
  await expect(bar.getByRole('status')).toHaveText('2');
  await bar.getByRole('button', { name: 'Label' }).click();
  await page.getByRole('dialog', { name: 'Label' }).getByRole('button', { name: 'kind:bug' }).click();
  await expect(bar).toHaveCount(0);
  await expect(legend).toContainText('kind:bug');
  await expect(row(page, 'An unkind text')).toContainText('kind:bug');
  await page.getByRole('button', { name: 'Undo' }).click();
  await expect(page.getByText('kind:bug')).toHaveCount(0);
  await legend.getByRole('button', { name: 'More for The legend overlaps the map' }).click();
  await page.getByRole('dialog').getByRole('button', { name: 'Select' }).click();
  await page.getByRole('checkbox', { name: /An unkind text/ }).press('Space');
  await bar.getByRole('button', { name: 'Close' }).click();
  await expect(page.locator('.pk-item')).toHaveCount(0);
  await expect.poll(() => f.posts.filter((p) => p.includes('closed')).length, { timeout: 12_000 }).toBe(2);
  expect(f.posts.length).toBe(2); // what was taken back never went
  expect(errs).toEqual([]);
});

test('faces, kept offline, and on a tablet the list beside the issue', async ({ page, context }) => {
  const errs = errors(page);
  const f = await github(context);
  await login(page);
  const face = row(page, 'The legend overlaps the map').locator('.pk-face img');
  await expect.poll(() => face.evaluate((i: HTMLImageElement) => i.naturalWidth)).toBe(8);
  await page.evaluate(() => navigator.serviceWorker.ready.then(() => undefined));
  await page.reload(); // now by the worker
  await expect.poll(() => page.evaluate(async () => (await (await caches.open('pocket-faces')).keys()).length)).toBe(1);
  await context.setOffline((f.off = true));
  await page.reload();
  await expect.poll(() => face.evaluate((i: HTMLImageElement) => i.naturalWidth)).toBe(8);
  await context.setOffline((f.off = false));
  expect(new Set(f.faces)).toEqual(new Set(['/ada']));

  await page.setViewportSize({ width: 1180, height: 820 });
  await page.getByRole('link', { name: /^The legend overlaps the map/ }).click();
  const list = page.getByRole('complementary', { name: 'The list' });
  await expect(list.locator('[aria-current]')).toContainText('The legend overlaps the map');
  await expect(page.getByRole('heading', { name: 'The legend overlaps the map' })).toBeVisible();
  await page.waitForTimeout(300);
  await list.getByRole('link', { name: /^A pull request/ }).click();
  await page.getByRole('link', { name: 'Back' }).click(); // from its changes
  await expect(list).toHaveCount(0);
  await page.getByRole('link', { name: 'Settings' }).click();
  await page.setViewportSize({ width: 390, height: 844 });
  await page.waitForTimeout(300);
  expect(errs).toEqual([]);
});

test('@ shows the people, by thumb and by keyboard, offline too', async ({ page, context }) => {
  const errs = errors(page);
  const f = await github(context);
  f.comments[1]!.push({ id: 2, user: { login: 'zoe' }, body: 'Me too', body_html: '<p>Me too</p>', created_at: new Date().toISOString() });
  await login(page);
  await page.getByText('The legend overlaps the map').click();
  await expect(page.getByText('Me too')).toBeVisible();
  const field = page.getByLabel('Add a comment');
  const people = page.getByRole('listbox', { name: 'People' }).getByRole('option');
  await field.pressSequentially('Hello @');
  await expect(people).toHaveText(['@zoe in this conversation', '@ada in this conversation']); // you are not in it
  expect((await people.first().boundingBox())!.height).toBeGreaterThanOrEqual(44);
  await context.setOffline((f.off = true));
  await field.pressSequentially('d'); // in the name, not at its start
  await expect(people).toHaveText(['@ada in this conversation']);
  await people.first().click();
  await expect(field).toHaveValue('Hello @ada ');
  await expect(field).toBeFocused();
  await expect(people).toHaveCount(0);

  await field.pressSequentially('and @');
  await field.press('ArrowDown');
  await expect(people.nth(1)).toHaveAttribute('aria-selected', 'true');
  await field.press('ArrowUp');
  await field.press('Enter');
  await expect(field).toHaveValue('Hello @ada and @zoe ');
  // not in an address; Escape puts it away; a whole name leaves Enter alone
  await field.pressSequentially('me@');
  await expect(people).toHaveCount(0);
  await field.pressSequentially(' @a');
  await expect(people).toHaveCount(1);
  await field.press('Escape');
  await expect(people).toHaveCount(0);
  await field.pressSequentially('da');
  await field.press('Enter');
  await expect(field).toHaveValue('Hello @ada and @zoe me@ @ada\n');
  await page.getByRole('link', { name: 'Back' }).click();
  await page.getByRole('link', { name: 'New issue' }).click();
  await page.getByLabel('Repository').selectOption('lab/maps');
  await page.getByLabel('Text').pressSequentially('@a');
  await expect(people).toHaveText(['@ada']);
  expect(errs).toEqual([]);
});

// gitlab answers for gitlab.lab.ch: one project in a group of a group
async function gitlab(ctx: BrowserContext) {
  const at = new Date(Date.now() - 3_600_000).toISOString().replace('Z', '+00:00');
  const f = { off: false, rules: true, merged: false, asked: [] as string[], posts: [] as string[], sha: 'c'.repeat(40), approved: [] as string[], notes: [{ id: 9, body: 'see `a.go`', author: { id: 2, username: 'ada' }, system: false, created_at: at }, { id: 10, body: 'changed the milestone', author: { id: 2, username: 'ada' }, system: true, created_at: at }] as Record<string, unknown>[],
    issue: { iid: 5, title: 'A station is silent', description: 'Since **Monday**\n\n- [ ] Call Arolla\n\n<img src=x onerror="window.bad=1">', state: 'opened', author: { id: 2, username: 'ada' }, assignees: [{ id: 1, username: 'pierre' }], labels: [{ name: 'prio::high', color: '#ff0000' }], user_notes_count: 1, created_at: at, updated_at: at } as Record<string, unknown> };
  const mr = () => ({ ...f.issue, title: 'Read the station again', iid: 5, state: f.merged ? 'merged' : 'opened', author: { id: 1, username: 'pierre' }, sha: f.sha, draft: false, source_branch: '5-station', target_branch: 'main', has_conflicts: false, head_pipeline: { id: 7, project_id: 3 }, references: { full: 'alp/data/stations!5' } });
  await ctx.route('https://gitlab.lab.ch/**', async (r) => {
    const q = r.request();
    if (f.off) return r.abort();
    const h = { 'Access-Control-Allow-Origin': '*', 'Access-Control-Allow-Headers': '*', 'Access-Control-Allow-Methods': '*', 'Access-Control-Expose-Headers': 'Link' };
    if (q.method() === 'OPTIONS') return r.fulfill({ status: 204, headers: h });
    const json = (v: unknown, status = 200, more = {}) => r.fulfill({ status, json: v, headers: { ...h, ...more } });
    const u = new URL(q.url());
    f.asked.push(u.pathname + u.search);
    if (q.headers()['authorization'] !== 'Bearer lab') return json({ message: '401 Unauthorized' }, 401);
    const p = u.pathname.replace('/api/v4', '').replace('/projects/alp%2Fdata%2Fstations', 'P');
    const b = (q.method() === 'GET' ? {} : q.postDataJSON()) as Record<string, string>;
    if (q.method() !== 'GET') f.posts.push(`${q.method()} ${p} ${JSON.stringify(b)}`);
    const now = new Date().toISOString();
    if (p === '/user') return json({ id: 1, username: 'pierre' });
    if (p === '/users') return json([{ id: 2, username: 'ada' }]);
    if (p === '/projects') return u.searchParams.get('page') ? json([{ path_with_namespace: 'alp/data/stations', name: 'stations' }]) : json([], 200, { Link: '<https://gitlab.lab.ch/api/v4/projects?page=2>; rel="next"' });
    if (p === '/merge_requests') return json([mr()]);
    if (p === 'P/issues' && q.method() === 'POST') return json({ ...f.issue, iid: 6, title: b.title, description: b.description, author: { id: 1, username: 'pierre' }, labels: [], assignees: [], user_notes_count: 0, updated_at: now }, 201);
    if (p === 'P/issues') return json([f.issue]);
    if (p === 'P/merge_requests') return json([mr()]);
    if (p === 'P/issues/5' && q.method() === 'PUT') return json(Object.assign(f.issue, b.title ? { title: b.title } : {}, b.description ? { description: b.description } : {}, b.state_event ? { state: 'closed' } : {}));
    if (p === 'P/issues/5') return json(f.issue);
    if (p === 'P/merge_requests/5') return json(mr());
    if (/^P\/(issues|merge_requests)\/5\/notes$/.test(p)) {
      if (q.method() === 'GET') return json(f.notes);
      f.notes.push({ id: f.notes.length + 20, body: b.body, author: { id: 1, username: 'pierre' }, system: false, created_at: now });
      return json({}, 201);
    }
    if (p === 'P/merge_requests/5/diffs') return json([{ old_path: 'a.go', new_path: 'a.go', diff: '@@ -1 +1 @@\n-old\n+new\n' }]);
    if (p === 'P/merge_requests/5/approvals') return json({ approved_by: f.approved.map((username) => ({ user: { id: 1, username } })) });
    if (p === 'P/merge_requests/5/approve') return b.sha === f.sha ? (f.approved.push('pierre'), json({}, 201)) : json({ message: 'SHA does not match HEAD of source branch' }, 409);
    if (p === '/projects/3/pipelines/7/jobs') return json([{ name: 'lint', status: 'success', web_url: 'https://gitlab.lab.ch/j', allow_failure: false }]);
    if (p === 'P/merge_requests/5/merge') return f.rules ? json({ message: '405 Method Not Allowed' }, 405) : b.sha === f.sha ? ((f.merged = true), json(mr())) : json({ message: 'SHA does not match HEAD of source branch' }, 409);
    if (p === 'P/labels') return json([{ name: 'prio::high', color: '#ff0000' }, { name: 'prio::low', color: '#ff0000' }]);
    if (p === 'P/members/all') return json([{ id: 1, username: 'pierre' }, { id: 2, username: 'ada' }]);
    return json({ message: '404 Not found' }, 404);
  });
  return f;
}

test('GitLab beside GitHub: its issues and merge requests, offline too', async ({ page, context }) => {
  const errs = errors(page);
  const hub = await github(context);
  const f = await gitlab(context);
  await login(page);
  await page.getByRole('link', { name: 'Settings' }).click();
  await page.getByRole('button', { name: 'Add a login' }).click();
  const speaks = () => page.evaluate(() => fetch('https://gitlab.lab.ch/api/v4/user').then(() => true, () => false)).catch(() => false); // it may load again meanwhile
  expect(await speaks()).toBe(false); // the page's rules: no address that nobody added
  await page.getByLabel('Where your issues are').selectOption('Another GitLab');
  await page.getByLabel('Its address').fill('gitlab');
  await page.getByRole('button', { name: 'Add it' }).click();
  await expect(page.getByRole('alert')).toContainText('gitlab.example.org');
  await page.getByLabel('Its address').fill('https://gitlab.lab.ch/alp/data');
  await page.getByRole('button', { name: 'Add it' }).click();
  await expect(page.getByLabel('Where your issues are')).toHaveValue('gitlab.lab.ch'); // loaded again, with it
  await expect(page.getByRole('button', { name: 'Remove this address' })).toBeVisible();
  expect(await speaks()).toBe(true);
  expect(await page.evaluate(() => fetch('https://elsewhere.lab.ch/').then(() => true, () => false))).toBe(false);
  await expect(page.getByText('It needs the scope “api”')).toBeVisible();
  await page.getByLabel('Add a token').fill('lab');
  await page.getByRole('button', { name: 'Add it' }).click();
  await expect(page.getByText('pierre (gitlab.lab.ch)')).toBeVisible();
  // a phone from before the list: the login brings its address back
  await expect(page.getByText(/^Read today/).or(page.getByText(/issues of 2 repositories/)).first()).toBeVisible();
  await page.evaluate(() => localStorage.removeItem('git-board-pocket-hosts'));
  await page.reload();
  await expect.poll(speaks).toBe(true);
  await expect(page.getByText('pierre (gitlab.lab.ch)')).toBeVisible();
  await page.getByRole('link', { name: 'Search' }).click();
  await expect(page.getByRole('heading', { name: 'gitlab.lab.ch/alp/data 1 open' })).toBeVisible();
  await page.getByRole('link', { name: /^Now/ }).click();
  await expect(page.getByText('data/stations!5')).toBeVisible();
  await expect(page.getByText('The legend overlaps the map')).toBeVisible(); // GitHub's are there still
  await expect.poll(() => f.asked.some((a) => a.includes('/diffs?'))).toBe(true);
  await expect(page.getByText(/^Read today/)).toBeVisible();

  await context.setOffline((f.off = true));
  await page.getByText('A station is silent').click();
  await expect(page.locator('.pk-text strong')).toHaveText('Monday');
  await expect(page.locator('.pk-comment')).toHaveCount(2); // its text and a note, none of GitLab's own
  await expect(page.locator('.pk-comment code')).toHaveText('a.go');
  expect(await page.evaluate(() => (window as unknown as { bad?: number }).bad)).toBeUndefined();
  await page.getByLabel('Add a comment').fill('I look on Friday');
  await page.getByRole('button', { name: 'Comment', exact: true }).click();
  await page.getByRole('button', { name: /^Labels/ }).click();
  await page.getByLabel('Title').fill('The station of Arolla is silent');
  await page.getByRole('group', { name: 'For' }).getByRole('button', { name: 'ada' }).click();
  await page.getByRole('button', { name: 'Save' }).click();
  await context.setOffline((f.off = false));
  await expect(page.getByRole('link', { name: /not sent/ })).toHaveCount(0);
  expect(f.posts).toEqual(['POST P/issues/5/notes {"body":"I look on Friday"}', 'PUT P/issues/5 {"title":"The station of Arolla is silent","assignee_ids":[2,1]}']);
  await page.getByRole('checkbox', { name: 'Call Arolla' }).click();
  await expect.poll(() => f.posts.length, { timeout: 12_000 }).toBe(3);
  expect(f.posts.pop()).toContain('- [x] Call Arolla');

  // GitLab does not answer: GitHub goes on without it
  f.off = true;
  await page.getByRole('button', { name: 'Read again' }).click();
  await expect(page.getByText('gitlab.lab.ch does not answer.')).toBeVisible();
  await page.getByLabel('Add a comment').fill('Later');
  await page.getByRole('button', { name: 'Comment', exact: true }).click();
  await page.getByRole('link', { name: 'Back' }).click();
  await page.getByRole('link', { name: 'New issue' }).click();
  await page.getByLabel('Title').fill('For GitHub');
  await page.getByLabel('Repository').selectOption('lab/maps');
  await page.getByRole('button', { name: 'Add it' }).click();
  await expect(page.getByText('For GitHub')).toBeVisible();
  await expect.poll(() => hub.posts).toHaveLength(1);
  await expect(page.getByRole('link', { name: '1 not sent' })).toBeVisible();
  f.off = false;
  await page.getByRole('button', { name: 'Read again' }).click();
  await expect(page.getByRole('link', { name: /not sent/ })).toHaveCount(0);

  // the merge request with the same number, and a yes to what was read alone
  await home(page);
  await page.getByText('Read the station again').click();
  const yes = page.getByRole('button', { name: 'Approve', exact: true });
  await expect(yes).toBeEnabled();
  const old = f.sha;
  f.sha = 'd'.repeat(40);
  await yes.click();
  await expect(page.getByRole('alert')).toContainText('The changes moved');
  expect(f.approved).toEqual([]);
  await page.getByRole('button', { name: 'new' }).click();
  await page.getByLabel('Note on line 1').fill('Newer');
  await page.getByRole('button', { name: 'Your review, 1 note' }).click();
  await expect(page.getByRole('button', { name: 'Ask for changes' })).toHaveCount(0);
  await page.getByLabel('Your review').getByRole('button', { name: 'Approve' }).click();
  await expect(page.getByText('Approved', { exact: true })).toBeVisible();
  expect(f.posts.filter((p) => /approve|merge_requests.5.notes/.test(p))).toEqual([`POST P/merge_requests/5/approve {"sha":"${old}"}`, `POST P/merge_requests/5/approve {"sha":"${f.sha}"}`, 'POST P/merge_requests/5/notes {"body":"`a.go:1`: Newer"}']);

  await page.getByRole('link', { name: 'Open it' }).click();
  await expect(page.getByText('pierre approved')).toBeVisible();
  await expect(page.getByRole('button', { name: 'Checks: 1 passed' })).toBeVisible();
  const merge = page.getByRole('button', { name: 'Merge into main' });
  await merge.click(); // pressed, not slid: it asks
  await page.getByRole('dialog').getByRole('button', { name: 'Merge into main' }).click();
  await expect(page.getByRole('alert')).toContainText('GitLab can’t merge it yet');
  f.rules = false;
  await merge.click();
  await page.getByRole('dialog').getByRole('button', { name: 'Merge into main' }).click();
  await expect(page.getByText('Merged', { exact: true })).toBeVisible();
  expect(f.posts.at(-1)).toBe(`PUT P/merge_requests/5/merge {"sha":"${f.sha}"}`);
  expect(errs).toEqual([]);
});

// gitlabCom answers for gitlab.com as an OAuth server: a code and a renewal
// work once, and a code only with the verifier of its challenge
async function gitlabCom(ctx: BrowserContext) {
  const f = { off: false, no: false, state: '', n: 0, good: '', renew: '', challenge: '', short: false, asked: [] as string[], revoked: [] as string[], renewals: 0 };
  await ctx.route('https://gitlab.com/**', async (r) => {
    const q = r.request();
    const u = new URL(q.url());
    if (f.off) return r.abort();
    const h = { 'Access-Control-Allow-Origin': '*', 'Access-Control-Allow-Headers': '*', 'Access-Control-Allow-Methods': '*' };
    if (q.method() === 'OPTIONS') return r.fulfill({ status: 204, headers: h });
    const json = (v: unknown, status = 200) => r.fulfill({ status, json: v, headers: h });
    if (u.pathname === '/oauth/authorize') {
      const p = u.searchParams;
      expect([p.get('scope'), p.get('response_type'), p.get('code_challenge_method'), p.get('redirect_uri')]).toEqual(['api', 'code', 'S256', app]);
      f.challenge = p.get('code_challenge')!;
      const back = f.no ? { error: 'access_denied', state: p.get('state')! } : { code: 'once', state: f.state || p.get('state')! };
      return r.fulfill({ status: 302, headers: { Location: `${app}?${new URLSearchParams(back)}` } });
    }
    const b = new URLSearchParams(q.postData() ?? '');
    if (u.pathname === '/oauth/revoke') return f.revoked.push(b.get('token')!), json({});
    if (u.pathname === '/oauth/token') {
      const code = b.get('grant_type') === 'authorization_code';
      const right = code ? b.get('code') === 'once' && createHash('sha256').update(b.get('code_verifier')!).digest('base64url') === f.challenge : b.get('refresh_token') === f.renew;
      if (!right) return json({ error: 'invalid_grant' }, 400);
      if (code) f.challenge = '';
      else f.renewals++;
      f.n++;
      return json({ access_token: (f.good = `access${f.n}`), refresh_token: (f.renew = `renew${f.n}`), expires_in: f.short ? 1 : 7200 });
    }
    if (q.headers()['authorization'] !== `Bearer ${f.good}`) return json({ message: '401 Unauthorized' }, 401);
    const p = u.pathname.replace('/api/v4', '');
    f.asked.push(p);
    if (p === '/user') return json({ id: 1, username: 'pierre' });
    if (p === '/projects') return json([{ path_with_namespace: 'alp/maps', name: 'maps' }]);
    return json([]);
  });
  return f;
}
const atGitLab = async (page: Page) => {
  await page.getByLabel('Where your issues are').selectOption('gitlab.com');
  await page.getByRole('button', { name: 'Log in at gitlab.com' }).click();
};

test('a login at gitlab.com: no token to paste, renewed once by two pages, ended by the way out', async ({ page, context }) => {
  const errs = errors(page);
  const f = await gitlabCom(context);
  f.short = true; // ends at once: every reading renews it
  await page.goto(app);
  await atGitLab(page);
  await expect(page.getByText(/^Read today/)).toBeVisible();
  expect(page.url()).toBe(`${app}#/`); // the code is out of the address
  expect(f.renewals).toBeGreaterThan(0);

  // two pages of one phone: the second takes what the first renewed
  f.short = false;
  const two = await context.newPage();
  await Promise.all([two.goto(app), page.getByRole('button', { name: 'Read again' }).click()]);
  await expect(two.getByText(/^Read today/)).toBeVisible();
  const n = f.renewals;
  await page.getByRole('button', { name: 'Read again' }).click();
  await two.reload();
  await expect(two.getByText(/^Read today/)).toBeVisible();
  await expect(page.getByText(/^Read today/)).toBeVisible();
  expect(f.renewals).toBe(n);
  await two.close();

  await page.getByRole('link', { name: 'Settings' }).click();
  await expect(page.getByText('pierre (gitlab.com)')).toHaveCount(1);
  await page.getByRole('button', { name: 'Remove all from this phone' }).click();
  await page.getByRole('button', { name: 'Remove all', exact: true }).click();
  await expect(page.getByRole('heading', { name: 'All your issues, offline too' })).toBeVisible();
  expect(f.revoked).toEqual([f.good]);
  expect(errs).toEqual([]);
});

test('a login that ended is done again in its place, and one that this page did not begin is refused', async ({ page, context }) => {
  const f = await gitlabCom(context);
  await page.goto(`${app}?code=once&state=theirs`);
  await expect(page.getByRole('alert')).toContainText('did not begin on this page');
  expect(new URL(page.url()).search).toBe('');
  f.state = 'theirs';
  await atGitLab(page);
  await expect(page.getByRole('alert')).toContainText('did not begin on this page');
  f.state = '';
  f.no = true;
  await atGitLab(page);
  await expect(page.getByRole('alert')).toContainText('gitlab.com did not log you in');
  expect(f.n).toBe(0);
  f.no = false;
  f.short = true;
  await atGitLab(page);
  await expect(page.getByText(/^Read today/)).toBeVisible();

  f.off = true; // no answer to a renewal ends nothing
  await page.getByRole('button', { name: 'Read again' }).click();
  await expect(page.getByText('gitlab.com does not answer.')).toBeVisible();
  f.off = false;
  await page.getByRole('button', { name: 'Read again' }).click();
  await expect(page.getByText(/^Read today/)).toBeVisible();
  f.renew = 'taken back';
  await page.getByRole('button', { name: 'Read again' }).click();
  await expect(page.getByText('Your login at gitlab.com has ended')).toBeVisible();
  await page.getByRole('link', { name: 'Settings' }).click();
  // a phone that is slow to begin: who went on meanwhile stays there
  await page.addInitScript(() => {
    navigator.storage.persisted = () => new Promise((r) => setTimeout(() => r(false), 1500));
  });
  await atGitLab(page);
  await expect(page.getByText(/^Read today/)).toBeVisible();
  await page.getByRole('link', { name: 'Settings' }).click();
  await expect(page).not.toHaveURL(/code=/, { timeout: 8000 }); // the login is taken in
  await expect(page.getByText('Your login at gitlab.com has ended')).toHaveCount(0);
  await expect(page.locator('.gb-line', { hasText: 'gitlab.com' })).toHaveCount(1);
  expect(new URL(page.url()).hash).toBe('#/settings');
});

test('a login at GitHub: the repositories are chosen there, the secret stays on the server', async ({ page, context }) => {
  const errs = errors(page);
  const f = await github(context);
  let challenge = '';
  let n = 0;
  const calls: string[] = [];
  asGitHub = async (url, init) => {
    calls.push(`${init.method} ${url}`);
    if (init.method === 'DELETE') return new Response(null, { status: 204 });
    const b = new URLSearchParams(String(init.body));
    expect(b.get('client_secret')).toBe('hush');
    if (b.get('grant_type') === 'authorization_code' && createHash('sha256').update(b.get('code_verifier')!).digest('base64url') !== challenge) return Response.json({ error: 'bad_verification_code' });
    f.good = [`ghu_${++n}`];
    return Response.json({ access_token: `ghu_${n}`, refresh_token: `ghr_${n}`, expires_in: n === 1 ? 1 : 28800 });
  };
  await context.route('https://github.com/**', (r) => {
    const u = new URL(r.request().url());
    if (u.pathname === '/login/oauth/authorize') {
      challenge = u.searchParams.get('code_challenge')!;
      expect(u.searchParams.get('scope')).toBeNull();
      return r.fulfill({ status: 302, headers: { Location: `${app}?code=c&state=${u.searchParams.get('state')}` } });
    }
    expect(u.pathname).toBe('/apps/git-board-pocket/installations/select_target');
    f.chosen = true;
    return r.fulfill({ status: 302, headers: { Location: `${app}?code=other&installation_id=8&setup_action=install` } });
  });
  await page.goto(app);
  await page.getByRole('button', { name: 'Log in at GitHub' }).click();
  await page.getByRole('link', { name: 'Choose repositories' }).click();
  await expect(page.getByText('The legend overlaps the map')).toBeVisible();
  await expect(page.getByText(/^Read today/)).toBeVisible();
  expect(page.url()).not.toContain('code=');
  await expect(page.getByRole('link', { name: 'Choose repositories' })).toHaveCount(0);
  expect(n).toBe(2); // the first one ended at once
  expect(await page.evaluate(() => document.documentElement.innerHTML)).not.toContain('hush');

  // two logins: one goes, and not while something waits for it
  await page.getByRole('link', { name: 'Settings' }).click();
  await expect(page.getByText('2 repositories of lab, me')).toBeVisible(); // both accounts, together
  f.good.push('good');
  await page.getByRole('button', { name: 'Add a login' }).click();
  await page.getByRole('button', { name: 'Use a token instead' }).click();
  await page.getByLabel('Add a token').fill('good');
  await page.getByRole('button', { name: 'Add it' }).click();
  await expect(page.getByText('me (2)')).toBeVisible();
  await expect(page.getByRole('button', { name: 'Read again' })).toBeVisible();
  await page.getByRole('button', { name: 'Log out me', exact: true }).click();
  await page.getByRole('button', { name: 'Log out', exact: true }).click();
  await expect(page.getByText('me (2)')).toBeVisible();
  await expect(page.locator('.gb-line')).toHaveCount(1);
  await expect(page.locator('.gb-line')).toContainText('3 repositories');
  expect(calls.filter((c) => c.startsWith('DELETE'))).toHaveLength(1);
  expect(errs).toEqual([]);
});

test('notifications: on with one press, a review that is asked reaches the phone, and a press opens it', async ({ page, context }) => {
  const f = await github(context);
  f.chosen = true;
  // no push service here, and CI's headless browser refuses notifications: the
  // page gets an address, and what is sent to it is looked at
  await context.addInitScript(() => {
    let may: NotificationPermission = 'default';
    Object.defineProperty(Notification, 'permission', { get: () => may });
    Notification.requestPermission = async () => (may = sessionStorage.may = 'granted');
    if (sessionStorage.may) may = 'granted';
    const p256dh = 'BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4';
    let there = false;
    const sub = { endpoint: 'https://web.push.apple.com/phone', toJSON: () => ({ endpoint: 'https://web.push.apple.com/phone', keys: { p256dh, auth: 'BTBZMqHH6r4Tts7J_aSIgg' } }), unsubscribe: async () => !(there = false) };
    PushManager.prototype.subscribe = async () => ((there = true), sub as unknown as PushSubscription);
    PushManager.prototype.getSubscription = async () => (there ? (sub as unknown as PushSubscription) : null);
  });
  let sent = 0;
  asGitHub = async (url, init) => {
    const u = new URL(url);
    if (u.hostname === 'web.push.apple.com') return sent++, new Response(null, { status: 201 });
    if (u.pathname === '/login/oauth/access_token') return Response.json({ access_token: (f.good = ['ghu_1'])[0], refresh_token: 'ghr_1', expires_in: 28800 });
    if (init.method === 'DELETE') return new Response(null, { status: 204 });
    if (u.pathname.startsWith('/applications/')) return Response.json({ user: { id: 4, login: 'me' } });
    if (u.pathname === '/user/installations') return Response.json({ installations: [{ id: 8 }] });
    return Response.json({ repositories: [{ id: 70 }] });
  };
  await context.route('https://github.com/login/oauth/authorize*', (r) => r.fulfill({ status: 302, headers: { Location: `${app}?code=c&state=${new URL(r.request().url()).searchParams.get('state')}` } }));
  await page.goto(app);
  await page.getByRole('button', { name: 'Log in at GitHub' }).click();
  await expect(page.getByText(/^Read today/)).toBeVisible();
  await page.getByRole('link', { name: 'Settings' }).click();
  await page.getByRole('button', { name: 'Turn them on' }).click();
  await expect(page.getByText('They are on for GitHub.')).toBeVisible();
  expect(sent).toBe(1); // it says that they are on

  const news = JSON.stringify({ action: 'review_requested', sender: { login: 'ada', id: 1 }, repository: { id: 70, full_name: 'lab/maps' }, pull_request: { number: 3, title: 'A pull request', user: { login: 'ada', id: 1 } }, requested_reviewer: { login: 'me', id: 4 } });
  const hook = async () => ((await (await fetch(`${app}hook/github`, { method: 'POST', body: news, headers: { 'X-GitHub-Event': 'pull_request', 'X-Hub-Signature-256': `sha256=${createHmac('sha256', 'sign').update(news).digest('hex')}` } })).json()) as { told: number }).told;
  expect(await hook()).toBe(1);
  expect(sent).toBe(2);

  // the phone's half: the message shows, and pressed it leads to its issue
  const shown = await context.serviceWorkers()[0]!.evaluate(async () => {
    const w = self as unknown as { registration: ServiceWorkerRegistration; dispatchEvent(e: Event): void };
    const said: [string, NotificationOptions][] = [];
    w.registration.showNotification = async (title, o) => void said.push([title, o!]);
    const happen = (what: string, more: object) => w.dispatchEvent(Object.assign(new Event(what), { waitUntil: () => {}, ...more }));
    happen('push', { data: { json: () => ({ title: 'ada asks for your review', body: 'lab/maps#3', tag: 'lab/maps#3', url: '#/i/lab%2Fmaps/3' }) } });
    happen('push', { data: null }); // nothing to read: something shows all the same
    happen('notificationclick', { notification: { data: said[0]![1].data, close: () => {} } });
    return said.map(([title, o]) => [title, o.data as string]);
  });
  expect(shown).toEqual([['ada asks for your review', '#/i/lab%2Fmaps/3'], ['Something waits for you', '#/']]);
  await expect(page.getByRole('heading', { name: 'A pull request' })).toBeVisible();

  await home(page);
  await page.getByRole('link', { name: 'Settings' }).click();
  await page.getByRole('button', { name: 'Turn them off' }).click();
  await expect(page.getByRole('button', { name: 'Turn them on' })).toBeVisible();
  expect(await hook()).toBe(0);
});

test('a link that is cut shows the first page, code scrolls in its box, and a limit never hides a check', async ({ page, context }) => {
  const errs = errors(page);
  const f = await github(context);
  await login(page);
  await page.setViewportSize({ width: 390, height: 844 });
  const line = 'const a = 1; '.repeat(40);
  const times = `<table><tr>${['Build', 'Config and listing', 'Compare with the last build', 'Pages', 'Rest', 'Total'].map((h) => `<th>${h}</th>`).join('')}</tr><tr><td>Nothing changed</td>${'<td>13.5</td>'.repeat(5)}</tr></table>`;
  Object.assign(f.issues[0]!, { body_html: `<p>x</p><pre>${line}</pre>${times}<table><tr>${`<td>${'word'.repeat(9)}</td>`.repeat(9)}</tr></table>`, updated_at: new Date().toISOString() });
  for (const cut of ['i/lab%2', 'i/lab%2Fmaps/', 'r/']) {
    await page.goto('about:blank');
    await page.goto(`${app}#/${cut}`);
    await expect(page.getByRole('link', { name: 'Now, 2 wait' })).toBeVisible();
  }
  await page.goto(`${app}#/i/lab%2Fmaps/1`);
  await expect(page.locator('pre')).toBeVisible();
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0); // once it moved in
  // a word or a number is never cut in letters: the table slides in its box
  const cells = page.locator('table').first().locator('tr').last().locator('td');
  const lines = await cells.evaluateAll((all) => all.map((c) => { const r = document.createRange(); r.selectNodeContents(c); return new Set([...r.getClientRects()].map((x) => x.top)).size; }));
  expect(lines).toEqual([2, 1, 1, 1, 1, 1]);
  // GitHub's second limit is a 403 with words alone: not a token without the right
  await context.route('https://api.github.com/**/status?*', (r) => r.fulfill({ status: 403, headers: { 'Access-Control-Allow-Origin': '*' }, json: { message: 'You have exceeded a secondary rate limit.' } }));
  await page.goto(`${app}#/i/lab%2Fmaps/3`);
  await expect(page.getByText('GitHub asks to wait: too many requests.')).toBeVisible();
  expect(errs).toEqual([]);
});

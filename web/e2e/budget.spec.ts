// What each page asks for when it opens, held to a budget: how many API
// requests, none asked twice, and the web app's files gzipped. Their size
// is held loosely (MAX_KB): the lazy chunks a page prefetches once idle
// vary from run to run (77 to 206 KB on the board). Counted, not timed, so it holds on any machine (the timings are
// the nightly's: make perf-web, testdata/perf/budgets.txt). A budget
// moves down when a page asks for less; up only with a reason written
// here, never to let a page through that asks for more.
import { expect, test, type Browser } from '@playwright/test';
import { identity, issue } from './board';

type Opened = { api: string[]; assets: number; plain: string[] };

// open loads url in a fresh browser (nothing cached) and tells what it asked
async function open(browser: Browser, baseURL: string, url: string): Promise<Opened> {
  const ctx = await browser.newContext({ baseURL });
  const page = await ctx.newPage();
  const out: Opened = { api: [], assets: 0, plain: [] };
  const sizes: Promise<void>[] = [];
  page.on('requestfinished', (r) => {
    const u = new URL(r.url());
    if (u.origin !== baseURL) return;
    // /api/slow is the report of a slow act: a slow machine sends it, the page doesn't ask it
    if (u.pathname.startsWith('/api/') && u.pathname !== '/api/slow') out.api.push(`${r.method()} ${u.pathname}${u.search}`);
    else if (/\.(js|css)$/.test(u.pathname))
      sizes.push(
        (async () => {
          const res = await r.response();
          const size = (await r.sizes()).responseBodySize;
          out.assets += size;
          if (size > 1024 && !['br', 'gzip'].includes(res?.headers()['content-encoding'] ?? '')) out.plain.push(u.pathname);
        })(),
      );
  });
  await page.goto(url);
  await page.waitForLoadState('networkidle');
  await page.waitForTimeout(800); // the header's inbox count comes after the page (AppHeader)
  await Promise.all(sizes);
  await ctx.close();
  return out;
}

// a page's JS and CSS at most, KB as sent: a library imported whole shows.
// 300 with Quasar's CSS (281 KB raw); without it (ADR 0023) the entry is
// 185 KB raw, under 60 sent
const MAX_KB = 200;

// page, its API requests at most. Each row is one more since GB-42: the
// header's fetch of origin on open (POST /api/remotes/origin/fetch?quiet=1),
// once a page load, after the page painted. The e2e board's origin can't
// be read, so it fails at once, and still counts
const budgets: [string, number][] = [
  ['/#/', 14], // 9 every page asks (board, config, fields, me, people, state, sync, inbox, origin's fetch), the board kept (the snapshot: a 304 once kept, ADR 0023), the list's first page (the board kept answers the same, so its ids are not asked again), the filters' 2 label counts, the closed count
  ['/#/issues/{id}', 15], // the issue, its cycle, follow, the uploads' settings; and one more since the issue shows its worktrees and who works in them (GET /api/worktrees, after the page painted)
  ['/#/inbox', 9],
  ['/#/work?who=team', 10],
  ['/#/settings', 16], // its sections' sources: datastore, forges, project, the guide (one Markdown), 2 dry runs of the file
  ['/#/releases', 10], // local first, then fetched: 2
];

// the set of boards that no other spec writes to (playwright.config.ts)
test.use({ baseURL: `http://127.0.0.1:${process.env.E2E_CLEAN_PORT}` });

test('each page asks for no more than its budget, nothing twice, its files compressed', async ({ browser, request, baseURL }) => {
  await identity(request);
  const made = await issue(request, 'Budget issue');
  for (const [path, maxAPI] of budgets) {
    const got = await open(browser, baseURL!, path.replace('{id}', made.id));
    const gets = got.api.filter((a) => a.startsWith('GET '));
    const twice = gets.filter((a, i) => gets.indexOf(a) !== i);
    expect.soft(twice, `${path}: asked twice`).toEqual([]);
    expect.soft(got.api.length, `${path}: API requests\n  ${got.api.sort().join('\n  ')}`).toBeLessThanOrEqual(maxAPI);
    expect.soft(got.plain, `${path}: files sent uncompressed`).toEqual([]);
    expect.soft(Math.round(got.assets / 1024), `${path}: JS and CSS, KB`).toBeLessThanOrEqual(MAX_KB);
  }
});

// The app's code is named before look.js (vite.config.ts, lookLast): after it,
// it waited a round trip for it. Still in the head: nothing shows before it ran.
test('the page asks for its code and its look at once', async ({ request }) => {
  const head = (await (await request.get('/')).text()).split('</head>')[0]!;
  expect(head).toContain('<script src="look.js"></script>');
  expect(head.indexOf('type="module"')).toBeGreaterThan(0);
  expect(head.indexOf('look.js')).toBeGreaterThan(head.lastIndexOf('/assets/'));
});

// Settings asks once whichever answer comes last: a part that waits for
// one (the Cycle tab for the board, the forges' names for the sync) asks
// nothing again of what the page has read. A slow machine did it one time
// in ten; here the answer is held back, so it is every time.
// Each answer has a browser of its own, all at once: what is counted is
// what one page asks.
test('Settings asks nothing twice, whichever answer comes late', async ({ browser, baseURL }) => {
  await Promise.all(['board', 'me', 'people', 'sync', 'markdown'].map(async (late) => {
    const ctx = await browser.newContext({ baseURL: baseURL! });
    const page = await ctx.newPage();
    const asked: string[] = [];
    page.on('request', (r) => {
      const u = new URL(r.url());
      if (u.pathname.startsWith('/api/') && (r.method() === 'GET' || u.pathname === '/api/markdown')) asked.push(u.pathname + u.search);
    });
    await page.route(`**/api/${late}`, async (route) => {
      await new Promise((done) => setTimeout(done, 700)); // past the header's own second look, 600 ms after it shows
      await route.continue();
    });
    await page.goto('/#/settings');
    await page.waitForLoadState('networkidle');
    await page.waitForTimeout(800);
    await ctx.close();
    expect.soft(asked, `${late} late`).toContain(`/api/${late}`);
    expect.soft(asked.filter((a, i) => asked.indexOf(a) !== i), `${late} late: asked twice`).toEqual([]);
  }));
});

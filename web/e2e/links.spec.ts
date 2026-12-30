// Every page of each app, by its links: none leads nowhere, no page is
// blank, and from the first page one gets to each and back. A page is a kind
// of address (#/issues/<any>); what no link names is listed in byAddress.
import { execFileSync } from 'node:child_process';
import { join } from 'node:path';
import { expect, test, type BrowserContext } from '@playwright/test';
import { identity, issue } from './board';
import { settingsTabs } from '../src/settingstabs.ts';

const port = Number(process.env.E2E_PORT ?? '18421');
const at = (n: number) => `http://127.0.0.1:${port + n}`;
const kindOf = (url: string) => {
  const u = new URL(url);
  const hash = decodeURIComponent(u.hash).split(/[?]|(?<=.)#/)[0] || '#/';
  return u.pathname + hash.replace(/^#\/(issues?|releases|settings\/fields)\/.+/, '#/$1/…').replace(/^#\/issues\/$/, '#/issues');
};

// walk opens the first page, then one of each kind that a link names, in
// four tabs; more are pages that must be reached, or are in byAddress
async function walk(context: BrowserContext, root: string, more: string[] = [], byAddress: string[] = []) {
  const links = new Map<string, Set<string>>();
  const bad: string[] = [];
  const asked = new Set<string>();
  const queue: { url: string; by: string }[] = [];
  const ask = (url: string, by: string) => {
    if (asked.has(kindOf(url))) return;
    asked.add(kindOf(url));
    queue.push({ url, by });
  };
  ask(root, 'the first page');
  let busy = 0;
  const visit = async () => {
    const page = await context.newPage();
    let threw = '';
    page.on('pageerror', (e) => (threw += e.message));
    page.on('console', (m) => m.type() === 'error' && /TypeError/.test(m.text()) && (threw += m.text()));
    while (queue.length || busy) {
      const next = queue.shift();
      if (!next) {
        await new Promise((r) => setTimeout(r, 50));
        continue;
      }
      busy++;
      threw = '';
      await page.goto('about:blank');
      const res = await page.goto(next.url);
      await page.waitForLoadState('networkidle');
      const said = (await page.locator('body').innerText()).trim();
      if (!res?.ok() || !said || threw || /Page not found/.test(said)) bad.push(`${next.url}, linked from ${next.by}: ${res?.status()} ${threw || said.slice(0, 60) || 'blank'}`);
      const from = kindOf(next.url);
      const found = await page.locator('a[href]').evaluateAll((as) => as.map((a) => (a as HTMLAnchorElement).href));
      const mine = found.filter((u) => u.startsWith(new URL(root).origin) && !/^\/(api|login)\//.test(new URL(u).pathname));
      links.set(from, new Set(mine.map(kindOf)));
      for (const u of mine) ask(u, from);
      busy--;
    }
    await page.close();
  };
  await Promise.all([visit(), visit(), visit(), visit()]);
  const reached = new Set(asked);
  for (const url of [...more, ...byAddress]) ask(url, 'its address');
  await Promise.all([visit(), visit(), visit(), visit()]);
  expect(bad).toEqual([]);
  expect(more.map(kindOf).filter((k) => !reached.has(k)), 'pages that no link leads to').toEqual([]);
  // back to the first page, by links alone
  const back = new Set([kindOf(root)]);
  for (let n = 0; n < back.size; ) {
    n = back.size;
    for (const [from, to] of links) if ([...to].some((k) => back.has(k))) back.add(from);
  }
  expect([...links.keys()].filter((k) => !back.has(k)), 'pages with no way back').toEqual([]);
}
const pages = (base: string, names: string[]) => names.map((n) => `${base}#/${n}`);

test('the board: every page is reached by a link, and has a way back', async ({ context, request }) => {
  test.setTimeout(90_000);
  await identity(request);
  const { id } = await issue(request, 'A page of its own');
  await walk(context, `${at(0)}/#/`,
    pages(`${at(0)}/`, ['inbox', 'work', 'insights', 'releases', 'settings', ...settingsTabs.map((t) => `settings/${t.id}`)]),
    pages(`${at(0)}/`, ['start', 'open', 'sync', `issues/${id}`])); // start: Ctrl K, once the board is set up; an issue opens from its row
});

test('home: every page is reached by a link, and has a way back', async ({ context, page }) => {
  const home = join(process.env.E2E_DIR ?? '', 'home');
  const said = execFileSync(join(import.meta.dirname, '.bin/git-board'), ['home', '--no-open', join(home, '../clones')], { env: { ...process.env, HOME: home, XDG_CONFIG_HOME: join(home, '.config'), XDG_CACHE_HOME: join(home, '.cache') } }).toString();
  await page.goto(/http:\S+/.exec(said)![0]);
  await expect(page.getByRole('button', { name: 'maps', exact: true })).toBeVisible();
  await walk(context, `${at(11)}/home/#/`, pages(`${at(11)}/home/`, ['today', 'issues', 'worktrees', 'organizations', 'settings', 'issue/any']));
});

test('a Library: every page is reached by a link, and has a way back', async ({ context, page }) => {
  await page.goto(at(15));
  await page.getByRole('link', { name: 'Log in' }).click();
  await page.getByRole('link', { name: 'dev', exact: true }).click();
  await expect(page.getByRole('link', { name: 'lab/maps' }).first()).toBeVisible();
  await walk(context, `${at(15)}/`, pages(`${at(15)}/r/lab/maps/`, ['', 'inbox', 'insights', 'releases', 'settings', 'settings/keys', 'settings/you']));
});

test('Insights says that there is nothing yet, on a board with no issue', async ({ page }) => {
  await page.goto(`${at(6)}/#/insights`);
  await expect(page.getByText('Open today')).toBeVisible();
});

test('Ctrl K leads to the set-up of a board too', async ({ page }) => {
  await page.goto(`${at(6)}/#/inbox`);
  await expect(page.getByRole('link', { name: 'Inbox' })).toBeVisible();
  await page.keyboard.press('Control+k');
  await page.getByRole('dialog').getByRole('combobox').fill('set up');
  await page.getByRole('option', { name: 'Set up this board' }).click();
  await expect(page).toHaveURL(`${at(6)}/#/start`);
});

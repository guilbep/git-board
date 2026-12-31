// Home (git board home): what waits in a folder of repositories, a folder
// of it and back, by keyboard, and an issue opened on its own board.
import { expect, test } from '@playwright/test';
import { execFileSync } from 'node:child_process';
import { mkdirSync, rmSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { errors } from './board.ts';

// where home opens for one browser, once
function open(): string {
  const work = process.env.E2E_DIR ?? '';
  const said = execFileSync(join(import.meta.dirname, '.bin/git-board'), ['home', '--no-open', join(work, 'clones')], { env: { ...process.env, HOME: join(work, 'home'), XDG_CONFIG_HOME: join(work, 'home', '.config'), XDG_CACHE_HOME: join(work, 'home', '.cache') } }).toString();
  return /http:\S+/.exec(said)![0];
}
const library = `http://127.0.0.1:${Number(process.env.E2E_PORT ?? '18421') + 11}/home/`;

test('the library finds a repository by what it is, in an address, by keyboard, and opens its board', async ({ page }) => {
  const thrown = errors(page);
  await page.goto(library);
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Home is not open here');
  await expect(page.getByRole('alert')).toContainText('run git board home again');
  const opened = open();
  expect(opened.startsWith(`${library}#/code=`)).toBe(true);
  await page.goto(opened);
  await expect(page).toHaveURL(`${library}#/`);
  const maps = page.getByRole('button', { name: 'maps', exact: true });
  await expect(maps).toBeVisible();
  // what is made up: a map with its own picture, and a list too long to show whole
  const picture = 'data:image/svg+xml;base64,' + Buffer.from('<svg xmlns="http://www.w3.org/2000/svg"/>').toString('base64');
  await page.route('**/api/home/icon?*', (r) => r.fulfill({ json: { icon: picture } }));
  await page.route(/\/api\/home(\?again=true)?$/, async (r) => {
    const json = await (await r.fetch()).json();
    const repo = (path: string, about: object) => ({ path, state: 'no-board', open: 0, yours: 0, anyone: 0, level: 'code', about: { languages: [], stack: [], ...about } });
    json.repositories.push(repo('a/heat', { kind: 'map', languages: ['Python'], stack: ['MapLibre', 'Docker Compose'], text: 'Heat on a map.', icon: true }), repo('a/book', { kind: 'form', languages: ['Python'], stack: ['Docker Compose'] }),
      ...Array.from({ length: 120 }, (_, i) => repo(`b/r${i}`, {})));
    await r.fulfill({ json });
  });
  await page.reload();
  await expect(maps).toBeVisible();
  await expect(page.locator('.gb-row')).toHaveCount(100);
  await page.keyboard.press('/');
  await expect(page.getByRole('searchbox')).toBeFocused();
  await page.keyboard.type('python COMPOSE');
  await expect(page.getByText(/^2 of 1\d\d repositories/)).toBeVisible();
  await page.getByRole('button', { name: 'Maps 1' }).press('Enter');
  await expect(page).toHaveURL(`${library}#/?q=python+COMPOSE&kind=map`);
  await expect(page.locator('.gb-row')).toHaveCount(1);
  await expect(page.locator('.gb-row img')).toHaveAttribute('src', picture);
  await expect(page.getByRole('complementary')).toContainText('Heat on a map.');
  await page.reload(); // the address has the filter
  await expect(page.locator('.gb-row')).toHaveCount(1);
  await page.getByRole('button', { name: 'Clear the filter' }).press('Enter');
  // Open is the person's editor, by a press or a key, and says so; a page
  // names a program, and never a command
  const programs = { editors: [{ id: 'code', name: 'VS Code' }, { id: 'zed', name: 'Zed' }], terminals: [{ id: 'kitty', name: 'kitty' }], editor: 'code', terminal: 'kitty', files: true };
  await page.route('**/api/home/programs', (r) => {
    if (r.request().method() === 'PUT') programs.editor = r.request().postDataJSON().editor;
    return r.fulfill({ json: programs });
  });
  const started: object[] = [];
  await page.route('**/api/home/start', (r) => (started.push(r.request().postDataJSON()), r.fulfill({ json: {} })));
  await page.reload();
  await page.getByRole('button', { name: 'Open a/heat' }).press('Enter');
  await expect(page.getByText('heat opens in VS Code')).toBeVisible();
  await page.getByRole('button', { name: 'heat', exact: true }).press('Enter');
  await page.getByRole('button', { name: 'Other ways: Open heat' }).press('Enter');
  await expect(page.getByRole('button', { name: 'VS Code E' })).toBeFocused();
  await page.getByRole('button', { name: 'Choose the programs' }).press('Enter');
  await expect(page.getByRole('heading', { level: 1, name: 'Settings' })).toBeFocused();
  await page.getByRole('combobox', { name: 'Editor' }).selectOption('Zed');
  await expect(page.getByRole('status').filter({ hasText: 'Saved' })).toBeVisible();
  await page.getByRole('link', { name: /^Library/ }).press('Enter');
  await page.getByRole('button', { name: 'heat', exact: true }).press('Enter');
  await expect(page.getByRole('complementary').getByRole('button', { name: 'Open heat', exact: true })).toHaveText('Open in Zed');
  await page.keyboard.press('t');
  await expect(page.getByText('heat opens in kitty')).toBeVisible();
  expect(started).toEqual([{ repository: 'a/heat', dir: '', with: 'editor' }, { repository: 'a/heat', dir: '', with: 'terminal' }]);
  // code goes only when all of it is somewhere else: what is not is named,
  // and there is no button to remove it anyway
  const look = { repository: 'a/heat', dir: '/x/a/heat', blocks: [{ where: 'main', why: '2 commits are not on origin', ref: 'refs/heads/main', main: true }, { where: '28-read', why: '1 commit is not on origin', ref: 'refs/heads/28-read', main: false }], ignored: ['.env'], stays: false };
  const removed: string[] = [];
  await page.route('**/api/home/clones?*', (r) => (removed.push(new URL(r.request().url()).search), r.fulfill({ json: look })));
  await page.getByRole('button', { name: 'Remove the code' }).press('Enter');
  const dialog = page.getByRole('dialog');
  await expect(dialog.getByRole('listitem')).toHaveText(['main 2 commits are not on origin', '28-read 1 commit is not on origin']);
  await expect(dialog.getByRole('button')).toHaveText(['Close', 'Look again', 'Send 1']);
  await expect(dialog.getByRole('checkbox', { name: 'Send main' })).not.toBeChecked(); // others get it at once
  const sent: object[] = [];
  await page.route('**/api/home/sends', (r) => (sent.push(r.request().postDataJSON()), (look.blocks = []), r.fulfill({ json: {} })));
  await dialog.getByRole('button', { name: 'Send 1' }).press('Enter');
  await expect(dialog.getByRole('listitem')).toHaveText(['.env']);
  await dialog.getByRole('button', { name: 'Remove the code' }).press('Enter');
  await expect(page.getByText('The code of heat is removed')).toBeVisible();
  expect(removed).toEqual(['?repository=a%2Fheat', '?repository=a%2Fheat', '?repository=a%2Fheat&go=true']);
  expect(sent).toEqual([{ repository: 'a/heat', refs: ['refs/heads/28-read'] }]);
  // the kind is a guess that a person corrects
  const kinds: object[] = [];
  await page.route('**/api/home/kinds', (r) => (kinds.push(r.request().postDataJSON()), r.fulfill({ json: {} })));
  await page.getByRole('combobox', { name: 'Kind' }).selectOption('Databases');
  await expect.poll(() => kinds).toEqual([{ repository: 'a/heat', kind: 'database' }]);
  // a worktree's command is read before it runs
  const made: object[] = [];
  await page.route('**/api/home/worktrees', (r) => (made.push(r.request().postDataJSON()), r.fulfill({ json: { command: ['wtx', 'go', '28-read'], terminal: true } })));
  await page.getByRole('button', { name: 'New worktree' }).press('Enter');
  await dialog.getByRole('textbox', { name: 'Branch' }).fill('28-read');
  await page.keyboard.press('Enter');
  await expect(dialog).toContainText('wtx go 28-read');
  await dialog.getByRole('button', { name: 'Make it' }).press('Enter');
  await expect(page.getByText('wtx runs in your terminal')).toBeVisible();
  expect(made).toEqual([false, true].map((go) => ({ repository: 'a/heat', branch: '28-read', go })));
  // a command of the repository's own files, read before; a page names it
  const recipe = { id: 'ab12', what: 'start', command: ['npm', 'run', 'dev'], in: 'web', from: 'package.json', does: 'vite' };
  const ran: object[] = [];
  await page.route(/\/api\/home\/recipes/, (r) => {
    const runs = r.request().method() === 'POST';
    if (runs) ran.push(r.request().postDataJSON());
    return r.fulfill({ json: runs ? recipe : { recipes: [recipe] } });
  });
  await page.getByRole('button', { name: 'Run', exact: true }).press('Enter');
  await expect(dialog.getByRole('listitem')).toContainText('npm run dev');
  await dialog.getByRole('button', { name: 'Run npm run dev in web' }).press('Enter');
  await expect(page.getByText('npm run dev runs in your terminal')).toBeVisible();
  expect(ran).toEqual([{ repository: 'a/heat', dir: '', id: 'ab12' }]);
  // a fork says first that it writes on the forge
  await maps.press('Enter');
  const forked: object[] = [];
  await page.route('**/api/home/forks', (r) => (forked.push(r.request().postDataJSON()), r.fulfill({ json: { from: 'github.com/lab-a/maps', to: 'github.com/ana/maps' } })));
  await page.getByRole('button', { name: 'Fork to your account' }).press('Enter');
  await expect(dialog).toContainText('This writes on github.com');
  await dialog.getByRole('button', { name: 'Fork it' }).press('Enter');
  await expect(dialog).toHaveCount(0);
  expect(forked).toEqual([false, true].map((go) => ({ repository: 'github.com/lab-a/maps', go })));
  // a theme lasts
  await page.getByRole('link', { name: 'Settings' }).press('Enter');
  await page.getByRole('radio', { name: 'Embers' }).check();
  await page.reload();
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'embers');
  await page.getByRole('link', { name: /^Library/ }).press('Enter');
  // on a phone the chosen one takes the list's place, and gives it back
  await page.setViewportSize({ width: 390, height: 844 });
  await maps.press('Enter');
  await expect(page.getByRole('heading', { level: 2, name: 'maps' })).toBeFocused();
  await expect(page.getByRole('searchbox')).toBeHidden();
  await page.getByRole('button', { name: 'Back to the list' }).press('Enter');
  await expect(maps).toBeFocused();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.unrouteAll({ behavior: 'ignoreErrors' });
  await page.getByRole('link', { name: /^Today/ }).press('Enter');
  await expect(page.getByRole('heading', { level: 1 })).toBeFocused();
  await page.getByRole('button', { name: /^Open Draw the scale/ }).press('Enter');
  await page.waitForURL(/#\/issues\/[0-9a-f]{40}/);
  expect(thrown).toEqual([]);
});

test('home lists what waits, searches, and opens an issue on its board', async ({ page, browser }) => {
  const thrown = errors(page);
  await page.setViewportSize({ width: 390, height: 844 });
  // an issue's own address, opened first, in a browser that home does not
  // know: the page says so. Home's policies: no other site is asked for a
  // picture, and none shows home in a frame
  const first = await page.goto(`${library}#/issue/none`);
  await expect(page.getByRole('heading', { level: 1, name: 'Home is not open here' })).toBeVisible();
  for (const policy of ["img-src 'self' data:", "frame-ancestors 'none'"]) expect(first?.headers()['content-security-policy']).toContain(policy);
  // home opens for the browser that has its address, once
  const opened = open();
  await page.goto(opened);
  await expect(page).toHaveURL(`${library}#/`);
  await page.goto(`${library}#/today`);
  // what waits for you says there what is new, and is not in the other list
  const fresh = page.locator('article').filter({ hasText: 'Draw the scale' });
  await expect(fresh).toContainText('New: 1 comment, by Sam');
  const legend = page.getByRole('link', { name: 'Print the legend' });
  const news = page.getByRole('button', { name: 'Mark all as read' });
  await expect(news).toBeVisible();
  await expect(legend.first()).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);

  // a search in the Library, and an issue read there: its text is data
  await page.getByRole('link', { name: 'Issues', exact: true }).press('Enter');
  await expect(page.getByRole('heading', { level: 1, name: 'Issues' })).toBeFocused();
  await expect(page.getByText('What you can write')).toBeVisible();
  await page.keyboard.press('/');
  await page.keyboard.type('scale');
  await page.getByRole('button', { name: 'Open', exact: true }).press('Enter'); // the word typed counts, searched or not
  await expect(page).toHaveURL(`${library}#/issues/is%3Aopen%20scale`);
  await expect(page.getByRole('searchbox')).toHaveValue('is:open scale');
  await expect(page.getByRole('heading', { level: 2, name: 'Not searched' })).toBeVisible();
  await page.getByRole('link', { name: /Draw the scale/ }).press('Enter');
  await expect(page.getByRole('heading', { level: 1, name: 'Draw the scale' })).toBeFocused();
  await expect(page.getByText('In metres.')).toBeVisible();
  await expect(page.locator('.gb-prose img')).toHaveCount(0);
  await page.reload();
  await expect(page.getByText('In metres.')).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);

  // work on it starts with a branch that has its name
  await page.getByRole('button', { name: 'New worktree for it' }).press('Enter');
  await expect(page.getByRole('dialog').getByRole('textbox', { name: 'Branch' })).toHaveValue(/draw-the-scale$/);
  await page.getByRole('dialog').getByRole('button', { name: 'Cancel' }).press('Enter');
  const issue = page.url();

  // it is read now: nothing new on it
  await page.goto(`${library}#/today`);
  await expect(fresh).toBeVisible();
  await expect(fresh).not.toContainText('New:');
  await news.press('Enter');
  await expect(news).toBeHidden();
  await page.goto(issue);
  await page.getByRole('button', { name: 'Open on its board' }).press('Enter');
  await page.waitForURL(/#\/issues\/[0-9a-f]{40}/);
  await expect(page.getByRole('heading', { name: /Draw the scale/ })).toBeVisible();
  // the board leads back to where home was, after a reload too
  expect(page.url()).not.toContain('home=');
  await page.reload();
  await page.getByRole('navigation', { name: 'Main' }).getByRole('link', { name: 'Home' }).press('Enter');
  await expect(page).toHaveURL(issue);
  await expect(page.getByRole('heading', { level: 1, name: 'Draw the scale' })).toBeVisible();
  // the address by itself, elsewhere, says what to do; so does one used
  // before, and the page that it opened stops
  const other = await (await browser.newContext()).newPage();
  await other.goto(library);
  await expect(other.getByRole('heading', { level: 1 })).toHaveText('Home is not open here');
  await expect(other.getByRole('alert')).toContainText('run git board home again');
  await other.goto(opened);
  await expect(other.getByRole('alert')).toContainText('used already');
  await page.goto(library);
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Home is not open here');
  expect(thrown).toEqual([]);
});

test('the library adds an organization after a yes, gets the code of one and of all, and takes it out', async ({ page }) => {
  const thrown = errors(page);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(open());
  await page.getByRole('link', { name: /^Organizations/ }).press('Enter');
  await expect(page.getByText('No organization yet.')).toBeVisible();
  await page.getByRole('button', { name: 'Add an organization' }).press('Enter');
  const dialog = page.getByRole('dialog');
  await expect(dialog.getByRole('textbox')).toBeFocused();
  // no higher than what is in it: Safari gave the rows all the window
  expect((await dialog.boundingBox())!.height).toBeLessThan(520);
  // where it goes, and another folder looked at: nothing changes, and it comes back here
  await dialog.getByRole('button', { name: 'Change the folder' }).press('Enter');
  await dialog.getByRole('textbox', { name: 'Folder' }).fill('/no/such/folder');
  await expect(dialog.getByRole('alert')).toContainText('/no/such is not there');
  await expect(dialog.getByRole('button', { name: 'Use this folder' })).toBeDisabled();
  await dialog.getByRole('button', { name: 'Cancel' }).press('Enter');
  await expect(dialog.getByRole('textbox')).toBeFocused();
  const place = `127.0.0.1:${Number(process.env.E2E_PORT ?? '18421') + 12}/lab`;
  await page.keyboard.type(place);
  await dialog.getByRole('combobox').selectOption('GitHub');
  await dialog.getByRole('button', { name: 'Look at it' }).press('Enter');
  const question = dialog.getByRole('group', { name: `Add ${place}?` });
  await expect(question).toBeFocused();
  await expect(question).toContainText('3 repositories: 1 with a board, 1 archived. This makes 2 folders in ');
  await question.getByRole('button', { name: 'Add it' }).press('Enter');
  await expect(page.getByText('3 repositories, 1 with a board, 1 archived')).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  // the forge's own list: a review, as a link there; read here once
  await page.getByRole('link', { name: /^Today/ }).press('Enter');
  const review = page.getByRole('link', { name: 'Fold it twice' });
  await expect(review).toHaveAttribute('href', `http://${place}/atlas/pull/7`);
  await expect(page.getByRole('link', { name: /^1 more on/ })).toHaveCount(1);
  await page.getByRole('button', { name: 'Mark as read: Fold it twice' }).press('Enter');
  await expect(review).toHaveCount(0);
  // the code of one, then of all: what that is, first
  await page.getByRole('link', { name: /^Organizations/ }).press('Enter');
  await page.getByRole('button', { name: 'See its repositories' }).press('Enter');
  await expect(page.getByText(/^3 of \d+ repositories/)).toBeVisible();
  const code = page.getByRole('button', { name: `Get the code of ${place}/atlas` });
  await code.press('Enter');
  await expect(code).toHaveCount(0);
  const asked: object[] = [];
  await page.route('**/api/home/get', (r) => {
    const body = r.request().postDataJSON();
    asked.push(body);
    return r.fulfill({ json: body.go ? {} : { place, repositories: 1, size: 3 << 20, unsaid: 0, archived: 1, says: 'This gets the code of 1 repository. That is about 3 MB to fetch.' } });
  });
  await page.getByRole('link', { name: /^Organizations/ }).press('Enter');
  await page.getByRole('button', { name: `Get all the code of ${place}` }).press('Enter');
  await expect(dialog).toContainText('about 3 MB');
  await dialog.getByRole('button', { name: 'Get all the code' }).press('Enter');
  await expect(dialog).toHaveCount(0);
  expect(asked).toEqual([false, true].map((go) => ({ address: place, go })));
  // all its boards at once: what that sends, a yes, and then git board sync in each
  await page.getByRole('button', { name: `Sync all the boards of ${place}` }).press('Enter');
  const sends = page.getByRole('group', { name: `Sync ${place}?` });
  await expect(sends).toBeFocused();
  await expect(sends).toContainText('This syncs 1 board of ');
  await expect(sends).toContainText('None of them writes on the issues of its forge.');
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await sends.getByRole('button', { name: 'Sync 1 board' }).press('Enter');
  await expect(sends).toHaveCount(0);
  await expect(page.getByRole('button', { name: `Sync all the boards of ${place}` })).toBeEnabled();
  await expect(page.getByText(`${place}: `)).toHaveCount(0); // nothing went wrong
  // one without a board has its forge's issues, read here
  await page.goto(`${library}#/issues/${encodeURIComponent('friday in:comments')}`);
  await page.getByRole('link', { name: /Order the paper/ }).press('Enter');
  await expect(page.getByRole('heading', { level: 1, name: 'Order the paper' })).toBeFocused();
  await expect(page.getByText('By Friday.')).toBeVisible();
  await expect(page.getByRole('main').getByRole('link', { name: /^On / })).toHaveAttribute('href', `http://${place}/paper/issues/1`);
  await expect(page.getByRole('button', { name: 'Open on its board' })).toHaveCount(0);
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.getByRole('link', { name: /^Organizations/ }).press('Enter');
  await page.getByRole('button', { name: `Remove ${place}` }).press('Enter');
  await expect(dialog).toContainText('This deletes 1 folder without code');
  await dialog.getByRole('button', { name: 'Remove it' }).press('Enter');
  await expect(page.getByText('No organization yet.')).toBeVisible();
  expect(thrown).toEqual([]);
});

test('Ctrl K opens anything, the library has shelves, and a theme of one’s own is this computer’s', async ({ page }) => {
  const thrown = errors(page);
  await page.goto(open());
  await expect(page.locator('.gb-row').first()).toBeVisible();
  await page.keyboard.press('Control+k');
  const box = page.getByRole('combobox', { name: 'Open anything' });
  await expect(box).toBeFocused();
  await page.keyboard.type('MAPS');
  await expect(page.getByRole('listbox', { name: 'Found' }).getByRole('option').first()).toContainText('maps');
  await page.keyboard.press('Shift+Enter');
  await expect(page.getByRole('dialog')).toHaveCount(0);
  await expect(page.getByRole('complementary').getByRole('heading', { name: 'maps' })).toBeVisible();
  // asked for again in the moment that it closes: it opens
  await page.keyboard.press('Control+k');
  await expect(box).toBeFocused();
  await page.evaluate(async () => {
    const press = (at: EventTarget, init: KeyboardEventInit) => at.dispatchEvent(new KeyboardEvent('keydown', { bubbles: true, cancelable: true, ...init }));
    press(document.activeElement!, { key: 'Enter', shiftKey: true });
    await Promise.resolve();
    press(document.body, { key: 'k', ctrlKey: true });
  });
  await expect(box).toBeFocused();
  await page.keyboard.type('scale');
  await page.getByRole('option', { name: /Search the issues for/ }).click();
  await expect(page).toHaveURL(`${library}#/issues/scale`);
  await page.goto(`${library}#/`);
  await page.getByRole('button', { name: 'Shelves' }).press('Enter');
  await expect(page.locator('.lib-shelf').getByRole('button', { name: 'maps', exact: true })).toBeVisible();

  const root = page.locator('html');
  const file = join(process.env.E2E_DIR ?? '', 'home', '.config', 'git-board', 'theme.toml');
  mkdirSync(dirname(file), { recursive: true });
  writeFileSync(file, 'name = "Rose"\nground = "#fff7f5"\nink = "#3b1f2b"\nmain = "#a3265e"\nneeds = "#c2410c"\n');
  try {
    await page.reload(); // the shelves are kept
    await expect(page.locator('.lib-shelf').first()).toBeVisible();
    const kept = page.waitForResponse((r) => r.url().endsWith('/api/home/looks') && r.request().method() === 'PUT');
    await page.getByRole('link', { name: 'Settings' }).click();
    await page.getByRole('radio', { name: 'Rose' }).check();
    expect(await (await kept).json()).toMatchObject({ here: true, look: 'own' });
    await expect(root).toHaveCSS('--bg', '#fff7f5');
    await page.evaluate(() => ['gb-look', 'gb-look-made'].forEach((k) => localStorage.removeItem(k))); // it is not the browser's
    await page.reload();
    await expect(root).toHaveCSS('--bg', '#fff7f5');
    // a file that is wrong says so, and the page has its own colours
    writeFileSync(file, 'ground = "url(x)"\n');
    await page.reload();
    await expect(page.getByRole('alert')).toContainText('ground');
    await expect(root).not.toHaveCSS('--bg', '#fff7f5');
  } finally {
    rmSync(file);
    const back = page.waitForResponse((r) => r.url().endsWith('/api/home/looks') && r.request().method() === 'PUT');
    await page.getByRole('radio', { name: 'As the computer' }).check();
    await back;
  }
  expect(thrown).toEqual([]);
});

test('a notification opens its issue', async ({ page }) => {
  const thrown = errors(page);
  await page.goto(`${open()}&to=today`);
  await expect(page).toHaveURL(`${library}#/today`);
  const name = await page.evaluate(async () => {
    let n;
    while (!n) { // home still reads its repositories
      const rows = await (await fetch('/api/home', { headers: { 'X-Git-Board-Home': localStorage.getItem('gb.home.key') ?? '' } })).json();
      n = [...rows.news, ...rows.waits].find((x: { title: string }) => x.title);
    }
    return { at: encodeURIComponent(`${n.repository}#${n.id}`), title: n.title as string };
  });
  await page.goto(`${open()}&to=${encodeURIComponent(`issue/${name.at}`)}`);
  await expect(page.getByRole('heading', { name: name.title })).toBeVisible(); // it is in: a reload before that loses the code
  await page.reload(); // the address has no code any more, and still the issue
  await expect(page).toHaveURL(`${library}#/issue/${name.at}`);
  await expect(page.getByRole('heading', { name: name.title })).toBeVisible();
  expect(thrown).toEqual([]);
});

test('Settings has what home keeps: the logins, a start with the computer, the notifications', async ({ page }) => {
  const thrown = errors(page);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(open());
  // no login and no desktop of this computer is asked
  const kept = { at_login: { on: false, can: true }, notifications: { on: false, can: true } };
  const set: object[] = [];
  await page.route('**/api/home/settings', (r) => {
    if (r.request().method() === 'PUT') {
      const to = r.request().postDataJSON();
      set.push(to);
      if ('at_login' in to) return r.fulfill({ status: 500, json: { error: { code: 'internal', message: 'the file is another program’s' } } });
      kept.notifications.on = to.notifications;
    }
    return r.fulfill({ json: kept });
  });
  await page.route('**/api/home/notifications', (r) => r.fulfill({ json: {} }));
  const given: object[] = [];
  await page.route('**/api/home/logins', (r) => {
    if (r.request().method() === 'GET') return r.fulfill({ json: { items: [{ host: 'github.com', kind: 'github', login: 'ana', source: 'gh', device: true }, { host: 'gitlab.example.org', kind: 'gitlab' }] } });
    given.push(r.request().postDataJSON());
    return r.fulfill({ json: { host: 'gitlab.example.org', kind: 'gitlab', login: 'ana.b' } });
  });
  await page.getByRole('link', { name: 'Settings' }).press('Enter');
  await expect(page.getByRole('heading', { level: 2 })).toHaveText(['This computer', 'Forges', 'Notifications', 'Look']);
  await expect(page.getByRole('main')).toContainText('No login on this computer');
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.getByRole('checkbox', { name: /^Tell me what is new/ }).press('Space');
  await page.getByRole('button', { name: 'Show one now' }).press('Enter');
  await expect(page.getByText('It was sent.')).toBeVisible();
  // one that fails says why, and goes back
  await page.getByRole('checkbox', { name: /^Start with the computer/ }).press('Space');
  await expect(page.getByRole('alert')).toContainText('another program');
  await expect(page.getByRole('checkbox', { name: /^Start with the computer/ })).not.toBeChecked();
  await expect(page.getByRole('checkbox', { name: /^Tell me what is new/ })).toBeChecked();
  expect(set).toEqual([{ notifications: true }, { at_login: true }]);
  // a token is given once, and the page says whose it is
  await page.getByRole('button', { name: 'Log in: gitlab.example.org' }).press('Enter');
  const dialog = page.getByRole('dialog');
  await dialog.getByLabel('Token').fill('t0ken');
  await dialog.getByRole('button', { name: 'Log in' }).press('Enter');
  await expect(page.getByText('You are ana.b on gitlab.example.org')).toBeVisible();
  await expect(dialog).toHaveCount(0);
  expect(given).toEqual([{ host: 'gitlab.example.org', kind: 'gitlab', token: 't0ken' }]);
  // GitHub logs in in the browser: the code, then its answer
  await page.context().route('https://github.example/**', (r) => r.fulfill({ body: 'GitHub' }));
  let state = 'waiting';
  await page.route('**/api/home/logins/device', (r) => r.fulfill({ json: { state, user_code: 'AB12-CD34', verification_uri: 'https://github.example/login', login: 'ana2' } }));
  // pressed right as another dialog closes: that one's end does not end this one
  await page.getByRole('button', { name: /gitlab\.example\.org$/ }).press('Enter');
  await expect(dialog).toBeVisible();
  await page.evaluate(() => {
    for (const host of ['gitlab.example.org', 'github.com']) {
      document.querySelector('dialog')!.close();
      document.querySelector<HTMLElement>(`button[aria-label$=": ${host}"]`)!.click();
    }
  });
  await dialog.getByRole('button', { name: 'Log in on GitHub' }).press('Enter');
  await expect(dialog).toContainText('AB12-CD34');
  state = 'done';
  await expect(page.getByText('You are ana2 on github.com')).toBeVisible();
  expect(thrown).toEqual([]);
});

test('Copies: how many have one, a private copy of those ticked on the forge you choose, and a login there first', async ({ page }) => {
  const thrown = errors(page);
  await page.setViewportSize({ width: 390, height: 844 });
  const asked: object[] = [];
  let job: object | undefined;
  await page.route(/\/api\/home(\?again=true)?$/, async (r) => {
    const json = await (await r.fetch()).json();
    const repo = (path: string, more: object = {}) => ({ path, state: 'read', open: 0, yours: 0, anyone: 0, level: 'code', origin: `github.com/${path}`, ...more });
    json.repositories = [repo('lab/maps', { copied: { copies: 1, sent_at: new Date(Date.now() - 7_200_000).toISOString() } }), repo('lab/scans'), repo('lab/book'), repo('lab/fork', { fork: true })];
    json.job = job;
    await r.fulfill({ json });
  });
  let login = '';
  await page.route('**/api/home/copies', (r) => {
    if (r.request().method() === 'GET') return r.fulfill({ json: { items: [{ host: 'github.com', kind: 'github', login: 'ana' }, { host: 'gitlab.com', kind: 'gitlab', login }] } });
    asked.push(r.request().postDataJSON());
    job = { kind: 'copy', place: 'gitlab.com', running: true, doing: 'repositories copied', done: 1, total: 2 };
    return r.fulfill({ json: {} });
  });
  await page.route('**/api/home/logins', (r) => {
    login = 'ana.b';
    return r.fulfill({ json: { host: 'gitlab.com', kind: 'gitlab', login } });
  });
  await page.goto(open());
  await page.getByRole('button', { name: 'Copies 1 of 4' }).press('Enter');
  const dialog = page.getByRole('dialog', { name: 'Copies on another forge' });
  await expect(dialog).toContainText('1 of 4 repositories has a copy.');
  await expect(dialog).toContainText('Every repository that can have a copy on github.com has one.');
  await dialog.getByRole('button', { name: 'gitlab.com log in' }).press('Enter');
  await dialog.getByRole('button', { name: 'Log in to gitlab.com' }).press('Enter');
  const asks = page.getByRole('dialog', { name: 'Log in to gitlab.com' });
  await asks.getByLabel('Token').fill('t0ken');
  await asks.getByRole('button', { name: 'Log in' }).press('Enter');
  // a fork is there to tick, and is not by itself
  await expect(dialog.getByRole('checkbox', { checked: true })).toHaveCount(2);
  await expect(dialog).toContainText('Each is private, in the account ana.b');
  await dialog.getByRole('checkbox', { name: 'lab/book' }).press('Space');
  await dialog.getByRole('checkbox', { name: 'lab/fork' }).press('Space');
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await dialog.getByRole('button', { name: 'Make 2 copies' }).press('Enter');
  await expect(dialog).toHaveCount(0);
  await expect(page.getByText('Making the copies on gitlab.com, 1 of 2')).toBeVisible();
  expect(asked).toEqual([{ repositories: ['lab/scans', 'lab/fork'], host: 'gitlab.com', kind: 'gitlab' }]);
  expect(thrown.map(String)).toEqual([]);
});

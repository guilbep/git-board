// Settings › People (docs/spec/data-model.md, One human): everyone with
// their accounts; an account added by its login; two persons said to be
// the same. The e2e board has no identity and no second person: the test
// answers the people routes itself, and checks what the page asks and
// shows. The routes themselves are proved in surface/http (TestPeopleAccounts).
import { expect, test, type Page } from '@playwright/test';

const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII=', 'base64');
const pierre = { id: 'p1', name: 'Pierre', login: 'guilbep', accounts: [{ server: 'gitlab.epfl.ch', id: '1', login: 'guilbep' }], you: true };
const ben = { id: 'b1', name: 'benjamin.botros', login: 'benjamin.botros', accounts: [{ server: 'gitlab.epfl.ch', id: '7', login: 'benjamin.botros' }] };
const servers = ['gitlab.epfl.ch', 'github.com'];

async function board(page: Page, asked: { url: string; body: unknown }[]) {
  await page.route('**/api/me', (r) => (r.request().method() === 'GET' ? r.fulfill({ json: { me: pierre, avatars: 'forge' } }) : r.fallback()));
  await page.route('https://avatars.githubusercontent.com/**', (r) => r.fulfill({ body: png, contentType: 'image/png' }));
  await page.route('**/api/people/all', (r) => r.fulfill({ json: { items: [ben, pierre], servers } }));
  await page.route('**/api/people/b1/accounts', (r) => {
    asked.push({ url: r.request().url(), body: r.request().postDataJSON() });
    const gh = { server: 'github.com', id: '77', login: 'BenBotros' };
    return r.fulfill({ json: { items: [{ ...ben, accounts: [gh, ...ben.accounts], avatar_url: 'https://avatars.githubusercontent.com/u/77?s=88' }, pierre], servers } });
  });
  await page.route('**/api/people/b1/same', (r) => {
    asked.push({ url: r.request().url(), body: r.request().postDataJSON() });
    return r.fulfill({ json: { items: [{ ...ben, shown_as: 'a0' }, { id: 'a0', name: 'Benjamin', accounts: ben.accounts }, pierre], servers } });
  });
}

test('People: an account added by its login gives the person their picture', async ({ page }) => {
  const errs: Error[] = [];
  page.on('pageerror', (e) => errs.push(e));
  const asked: { url: string; body: unknown }[] = [];
  await board(page, asked);
  await page.goto('/#/settings/people');
  const row = page.locator('tr[data-person="benjamin.botros"]');
  await expect(row).toContainText('gitlab.epfl.ch');
  await expect(row.locator('img')).toHaveCount(0); // initials: no picture yet

  await row.getByRole('button', { name: 'Add an account' }).click();
  const dialog = page.locator('.pp-dialog');
  // the forge they aren't on yet is the one offered
  await expect(dialog.getByLabel('The forge')).toHaveValue('github.com');
  await dialog.getByLabel('Their login there').fill('BenBotros');
  await dialog.getByRole('button', { name: 'Add the account' }).click();

  await expect(dialog).toBeHidden();
  expect(asked).toHaveLength(1);
  expect(asked[0]?.body).toEqual({ server: 'github.com', login: 'BenBotros' });
  await expect(row).toContainText('BenBotros');
  await expect(row.locator('img')).toHaveAttribute('src', 'https://avatars.githubusercontent.com/u/77?s=88');
  expect(errs).toEqual([]);
});

test('People: two persons said to be the same show as one', async ({ page }) => {
  const errs: Error[] = [];
  page.on('pageerror', (e) => errs.push(e));
  const asked: { url: string; body: unknown }[] = [];
  await board(page, asked);
  await page.goto('/#/settings/people');
  await page.locator('tr[data-person="benjamin.botros"]').getByRole('button', { name: 'Same person as…' }).click();
  const dialog = page.locator('.pp-dialog');
  await dialog.getByLabel('The other person').selectOption('p1');
  await dialog.getByLabel('The name they show under').selectOption('Pierre');
  await dialog.getByRole('button', { name: 'They are the same person' }).click();

  await expect(dialog).toBeHidden();
  expect(asked[0]?.body).toEqual({ other: 'p1', name: 'Pierre' });
  await expect(page.locator('tr[data-person="benjamin.botros"]')).toContainText('shown as Benjamin');
  await expect(page.locator('tr[data-person="Benjamin"]')).toContainText('2 persons, one human');
  expect(errs).toEqual([]);
});

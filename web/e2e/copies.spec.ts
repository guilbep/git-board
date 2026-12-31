// The copies of the whole project (Settings › Sync, Copies): one is added and
// taken away, a wrong address is refused, and one becomes the main place
// after a question. What a sync does with them is in app/copies_test.go.
import { mkdtempSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { expect, test } from '@playwright/test';
import { errors } from './board';

test('a copy is added, told, and taken away', async ({ page }) => {
  const errs = errors(page);
  const place = join(mkdtempSync(join(tmpdir(), 'gb-copy-')), 'maps.git');
  // the list comes late: after what the person did first
  let answer = () => {};
  const late = new Promise<void>((done) => (answer = done));
  await page.route('**/api/copies', async (r) => {
    if (r.request().method() === 'GET') await late;
    await r.continue();
  });
  await page.goto('/#/settings/sync');
  const panel = page.getByRole('region', { name: 'Copies' });
  const asked = page.waitForRequest((r) => r.url().endsWith('/api/copies') && r.method() === 'GET');
  await panel.scrollIntoViewIfNeeded();
  await asked;
  await panel.getByText('By its address').click();
  const address = panel.getByLabel('Address of an empty repository');
  await address.fill('https://me:secret@example.org/x.git');
  await panel.getByRole('button', { name: 'Add a copy' }).click();
  await expect(panel.getByRole('alert')).toContainText('no address of a git repository');
  await expect(panel.getByRole('alert')).not.toContainText('secret');
  const read = page.waitForResponse((r) => r.url().endsWith('/api/copies') && r.request().method() === 'GET');
  answer();
  await (await read).finished();
  await page.evaluate(() => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done))));
  await expect(panel.getByRole('alert')).toBeVisible(); // the reason stays
  await address.fill(place);
  await panel.getByRole('button', { name: 'Add a copy' }).click();
  const row = panel.getByRole('listitem').filter({ hasText: place });
  await expect(row).toContainText('For this clone · the next sync fills it');
  await expect(row.getByRole('button', { name: 'Make it the main place' })).toHaveCount(0); // nothing is there yet
  await row.getByRole('button', { name: 'Stop using it' }).click();
  await expect(panel.getByRole('listitem')).toHaveCount(0);
  expect(errs).toEqual([]);
});

test('a copy becomes the main place after a question', async ({ page }) => {
  const c = { address: 'git@gitlab.com:lab-a/maps.git', team: true, sent_at: '2026-12-01T10:00:00Z', problem: 'no answer within 10s' };
  let used = '';
  await page.route('**/api/copies', (r) => r.fulfill({ json: { copies: [c] } }));
  await page.route('**/api/copies/use', (r) => {
    used = (r.request().postDataJSON() as { address: string }).address;
    return r.fulfill({ json: { copies: [], note: `origin is ${c.address}` } });
  });
  await page.goto('/#/settings/sync');
  const panel = page.getByRole('region', { name: 'Copies' });
  await panel.scrollIntoViewIfNeeded();
  await expect(panel.getByRole('listitem')).toContainText('Behind: no answer within 10s');
  await panel.getByRole('button', { name: 'Make it the main place' }).click();
  const ask = page.getByRole('dialog', { name: 'Make this copy the main place?' });
  await expect(ask).toContainText('Nothing is deleted');
  expect(used).toBe('');
  await ask.getByRole('button', { name: 'Make it the main place' }).click();
  await expect(panel.getByRole('status')).toContainText(`origin is ${c.address}`);
  expect(used).toBe(c.address);
});

// The forge's answers are made up here: app/makecopy_test.go makes and fills
// a real one, over HTTP, for each kind of forge.
test('a copy on another forge: log in, one press, and it is filled', async ({ page }) => {
  const errs = errors(page);
  const address = 'https://gitlab.com/ana/maps.git';
  const asked: unknown[] = [];
  let copies: unknown[] = [];
  await page.route('**/api/copies', (r) => r.fulfill({ json: { copies } }));
  await page.route('**/api/copies/choices', (r) =>
    r.fulfill({ json: { name: 'maps', open: true, hosts: [{ host: 'gitlab.com', kind: 'gitlab' }, { host: 'codeberg.org', kind: 'forgejo', problem: 'codeberg.org did not answer' }] } }),
  );
  await page.route('**/api/copies/login', (r) => {
    const b = r.request().postDataJSON() as { host: string; kind: string; token: string };
    if (b.token !== 'good') return r.fulfill({ status: 400, json: { error: { code: 'invalid', message: 'gitlab.com refuses this token' } } });
    return r.fulfill({ json: { host: b.host, kind: b.kind, login: 'ana' } });
  });
  await page.route('**/api/copies/make', (r) => {
    asked.push(r.request().postDataJSON());
    copies = [{ address, team: false }];
    return r.fulfill({ json: { copies } });
  });
  await page.route('**/api/sync', async (r) => {
    if (r.request().method() !== 'POST') return r.fallback();
    asked.push(r.request().postDataJSON());
    copies = [{ address, team: false, sent_at: '2026-12-01T10:00:00Z' }];
    return r.fulfill({ status: 202, json: {} });
  });
  await page.goto('/#/settings/sync');
  const panel = page.getByRole('region', { name: 'Copies' });
  await panel.scrollIntoViewIfNeeded();
  await panel.getByRole('button', { name: 'Make a copy on another forge' }).click();
  const box = page.getByRole('dialog', { name: 'Where do you want a copy?' });
  await expect(box.getByRole('radio', { name: 'gitlab.com' })).toBeChecked();
  const make = box.getByRole('button', { name: 'Make the copy' });
  await expect(make).toBeDisabled(); // not logged in
  await expect(box.getByRole('link', { name: 'Make a token on gitlab.com' })).toHaveAttribute('href', /scopes=api,write_repository$/);
  await box.getByLabel('Token').fill('bad');
  await box.getByRole('button', { name: 'Log in' }).click();
  await expect(box.getByRole('alert')).toContainText('refuses this token');
  await box.getByLabel('Token').fill('good');
  await box.getByRole('button', { name: 'Log in' }).click();
  await expect(box.getByText('as ana')).toBeVisible();
  await expect(box.getByLabel('Token')).toHaveCount(0);
  await expect(box.getByText('It is private.')).toBeVisible(); // until the person says otherwise
  await expect(box.getByLabel('Name there')).toHaveValue('maps');
  await make.click();
  await expect(box).toHaveCount(0);
  await expect(panel.getByRole('listitem')).toContainText(address);
  expect(asked).toEqual([{ host: 'gitlab.com', kind: 'gitlab', name: 'maps', public: false, team: false }, { scope: 'copies' }]);
  expect(errs.filter((e) => !String(e).includes('400'))).toEqual([]);
});

test('a copy is offered to the team by a pull request', async ({ page }) => {
  const errs = errors(page);
  await page.setViewportSize({ width: 390, height: 844 });
  const mine: { address: string; team: boolean; sent_at: string; pull?: string } = { address: 'https://gitlab.com/ana/maps.git', team: false, sent_at: '2026-12-01T10:00:00Z' };
  const pull = 'https://github.com/lab-a/maps/pull/7';
  await page.route('**/api/copies', (r) => r.fulfill({ json: { copies: [mine, { address: '/mnt/maps.git', team: false }] } }));
  await page.route('**/api/copies/share', (r) => {
    expect(r.request().postDataJSON()).toEqual({ address: mine.address });
    mine.pull = pull;
    return r.fulfill({ json: { copies: [mine], note: `For the team once this pull request is merged: ${pull}` } });
  });
  await page.goto('/#/settings/sync');
  const panel = page.getByRole('region', { name: 'Copies' });
  await panel.scrollIntoViewIfNeeded();
  const offer = panel.getByRole('button', { name: 'Offer it to the team' });
  await expect(offer).toHaveCount(1); // a folder on this computer is nobody else's
  await offer.press('Enter');
  await expect(panel.getByRole('status')).toContainText(pull);
  await expect(panel.getByRole('link', { name: 'For the team once this pull request is merged' })).toHaveAttribute('href', pull);
  await expect(offer).toHaveCount(0);
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  expect(errs.map(String)).toEqual([]);
});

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
  await page.goto('/#/settings/sync');
  const panel = page.getByRole('region', { name: 'Copies' });
  await panel.scrollIntoViewIfNeeded();
  const address = panel.getByLabel('Address of an empty repository');
  await address.fill('https://me:secret@example.org/x.git');
  await panel.getByRole('button', { name: 'Add a copy' }).click();
  await expect(panel.getByRole('alert')).toContainText('no address of a git repository');
  await expect(panel.getByRole('alert')).not.toContainText('secret');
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

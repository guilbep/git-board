// The issues that name this one in a field show on it, and open from it.
import { expect, test } from '@playwright/test';
import { errors, identity, issue } from './board';

test('an issue shows its sub-issues and what it blocks, as they come and close', async ({ page, request }) => {
  const errs = errors(page);
  await identity(request);
  const parent = await issue(request, 'The atlas');
  await issue(request, 'Its legend', [`parent=${parent.id.slice(0, 9)}`]);
  await page.goto(`/#/issues/${parent.id}`);
  const subs = page.getByRole('list', { name: 'Sub-issues' });
  await expect(subs.getByRole('button')).toHaveText(['Open: Its legend']);

  // another comes while the page is open
  const waits = await issue(request, 'The print', [`blocked-by=${parent.id}`]);
  const blocks = page.getByRole('list', { name: 'Blocks', exact: true });
  await expect(blocks.getByRole('button', { name: 'Open: The print' })).toBeVisible();
  const r = await request.patch(`/api/issues/${waits.id}`, { data: { status: 'closed' } });
  expect(r.ok(), await r.text()).toBeTruthy();
  await expect(blocks.getByRole('button', { name: 'Closed: The print' })).toBeVisible();

  // from the other side: the parent's title in the field's editor, to open
  await subs.getByRole('button').click();
  await expect(page.getByRole('heading', { name: 'Its legend' })).toBeVisible();
  await expect(subs).toHaveCount(0);
  await page.getByRole('button', { name: /Every field/ }).click();
  await page.getByRole('button', { name: /^Parent/ }).click();
  await page.getByRole('button', { name: 'The atlas' }).click();
  await expect(page.getByRole('heading', { name: 'The atlas' })).toBeVisible();
  expect(errs).toEqual([]);
});

// An issue's full address (docs/plans/256-full-issue-addresses.md): copied
// from the issue, a link in a text, pasted in the palette, and one of
// another repository, which is no error.
import { expect, test } from '@playwright/test';
import { errors, identity, issue } from './board';

test('an address: copied, clicked, pasted, and elsewhere', async ({ page, request, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']);
  const errs = errors(page);
  await identity(request);
  const to = await issue(request, 'E2E the one named');
  const from = await issue(request, 'E2E names it');
  const other = 'gitlab.epfl.ch/lab-a/secret#12';
  const copied = () => page.evaluate(() => navigator.clipboard.readText());

  await page.goto(`/#/issues/${to.id}`);
  await page.getByRole('button', { name: 'More', exact: true }).click();
  await page.getByRole('menuitem', { name: 'Copy address' }).click();
  await expect.poll(copied).toMatch(/^github\.com\/o\/r#\S+$/);
  const address = await copied();
  await page.getByRole('menuitem', { name: 'Copy as Markdown' }).click();
  await expect.poll(copied).toContain(`[${address} E2E the one named](https://github.com/o/r`);
  const link = /\((.*)\)$/.exec(await copied())![1]!;
  expect(link).toContain(`#git-board-${to.id}`);

  // in a text: the page asks which issue it is on a click only
  const body = `See ${address} and ${other}.`;
  expect((await request.patch(`/api/issues/${from.id}`, { data: { body } })).ok()).toBeTruthy();
  let asked = 0;
  page.on('request', (r) => r.url().includes('/api/issues/find') && asked++);
  await page.goto(`/#/issues/${from.id}`);
  await page.getByRole('link', { name: other }).click();
  await expect(page.getByText('(not in this repository)')).toBeVisible();
  expect(asked).toBe(1);
  await page.getByRole('link', { name: address }).click();
  await expect(page).toHaveURL(new RegExp(`#/issues/${to.id}$`));

  // pasted in the palette, and as an address of the page
  await page.goto('/#/');
  await expect(page.getByRole('combobox', { name: 'Filter' })).toBeVisible();
  await page.keyboard.press('ControlOrMeta+k');
  await page.getByRole('dialog').getByRole('combobox').fill(link);
  await expect(page.getByRole('option', { name: /E2E the one named/ })).toBeVisible();
  await page.keyboard.press('Enter');
  await expect(page.locator('.gb-panel .gb-head-title')).toHaveText('E2E the one named');
  await page.goto(`/#/open?name=${encodeURIComponent(other)}`);
  await expect(page.getByText(`${other} is in another repository, not in this one`)).toBeVisible();
  expect(errs).toEqual([]);
});

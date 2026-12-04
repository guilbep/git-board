// The table shows people as pictures (or initials), not as text: the
// author's cell, and a person field's cell. The name is the cell's title.
// The e2e board's people have no picture: the test names the author in
// the list's answers and answers the people.
import { expect, test } from '@playwright/test';
import { identity, issue } from './board';

const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII=', 'base64');

test('the table shows the author and the assignee as pictures, the name as the title', async ({ page, request }) => {
  const errs: Error[] = [];
  page.on('pageerror', (e) => errs.push(e));
  await identity(request);
  await issue(request, 'E2E table people', [], ['e2epeople', 'assignee:ada']);
  await page.route('https://avatars.githubusercontent.com/**', (r) => r.fulfill({ body: png, contentType: 'image/png' }));
  await page.route('**/api/people', (r) => r.fulfill({ json: { items: [{ id: 'a1', name: 'Ada Byron', login: 'ada', avatar_url: 'https://avatars.githubusercontent.com/u/42?s=88' }] } }));
  const named = async (r: import('@playwright/test').Route) => {
    const res = await r.fetch();
    if (res.status() !== 200) return r.fulfill({ response: res });
    const body = await res.json();
    for (const i of body.items ?? body.issues ?? []) i.opened_by = 'Ada Byron';
    return r.fulfill({ response: res, json: body });
  };
  await page.route(/\/api\/issues\?/, named);
  await page.route(/\/api\/snapshot/, named);
  await page.goto('/#/?layout=table&filter=' + encodeURIComponent('label:e2epeople'));
  const author = page.locator('td.cell-author').first();
  await expect(author.locator('img.gb-avatar')).toBeVisible();
  await expect(author).toHaveAttribute('title', 'Ada Byron');
  await expect(author).not.toContainText('Ada');
  const assignee = page.locator('.cell-person').first();
  await expect(assignee).toHaveAttribute('title', 'Ada Byron');
  await expect(assignee.locator('img.gb-avatar')).toBeVisible();
  expect(errs).toEqual([]);
});

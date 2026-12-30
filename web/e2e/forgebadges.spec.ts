// The badges of a forge's icon on an issue: one that the last sync could
// not reach, one where a value changed on both sides, and
// the count of changes that came in. The server's own part
// is app/outofreach_test.go; here its answer is given.
import { expect, test } from '@playwright/test';
import { errors, identity, issue } from './board';

test('a forge out of reach and a change on both sides: a badge each, and a count for what came in, said in words; nothing more is asked', async ({ page, request }) => {
  const errs = errors(page);
  await identity(request);
  const made = await issue(request, 'Two forges');
  let reads = 0;
  await page.route(`**/api/issues/${made.id}`, async (route) => {
    reads++;
    const res = await route.fetch();
    const forges = [
      { name: 'GitHub', url: 'https://github.com/o/r/issues/12', number: '12', left: 'visibility: timeout', conflict: true },
      { name: 'GitLab', url: 'https://gitlab.example.org/o/r/-/issues/3', number: '3', conflict: true },
      { name: 'git.example.org', url: 'https://git.example.org/o/r/issues/4', number: '4' },
      { name: 'both.example.org', url: 'https://both.example.org/o/r/issues/5', number: '5', came_in: 3 },
    ];
    await route.fulfill({ response: res, json: { ...((await res.json()) as object), forges } });
  });
  await page.goto(`/#/issues/${made.id}`);
  const left = page.getByRole('button', { name: 'GitHub #12: out of reach (visibility: timeout)' });
  const both = page.getByRole('button', { name: 'GitLab #3: changed here and there since the last sync' });
  await expect(left.getByTestId('forge-left')).toBeVisible();
  await expect(left.getByTestId('forge-conflict')).toHaveCount(0); // out of reach comes first
  await expect(both.getByTestId('forge-conflict')).toBeVisible();
  await expect(page.getByRole('button', { name: 'git.example.org #4: in sync' }).locator('.gb-fbadge')).toHaveCount(0);
  const came = page.getByRole('button', { name: 'both.example.org #5: 3 changes came in with the last sync' });
  await expect(came.getByTestId('forge-came-in')).toHaveText('3');
  // a badge does not hide the number beside it
  const box = async (l: typeof left) => (await l.boundingBox())!;
  for (const [button, id] of [[left, 'forge-left'], [came, 'forge-came-in']] as const) {
    const [number, badge] = [await box(button.locator('.gb-fnum')), await box(button.getByTestId(id))];
    expect(badge.x).toBeGreaterThanOrEqual(number.x + number.width);
  }
  await expect(both.getByTestId('forge-came-in')).toHaveCount(0);
  await both.click();
  await expect(page.getByRole('dialog', { name: 'On the forges' })).toContainText(/out of reach \(visibility: timeout\)[\s\S]*changed here and there since the last sync/);
  expect(reads).toBe(1);
  expect(errs).toEqual([]);
});

test('an issue kept off a public forge says so, and why', async ({ page, request }) => {
  const errs = errors(page);
  await identity(request);
  const made = await issue(request, 'From a private place');
  await page.route(`**/api/issues/${made.id}`, async (route) => {
    const res = await route.fetch();
    await route.fulfill({ response: res, json: { ...((await res.json()) as object), kept_off: ['github.com/o/r'] } });
  });
  await page.goto(`/#/issues/${made.id}`);
  await page.getByRole('button', { name: 'Kept off github.com/o/r' }).click();
  await expect(page.getByRole('dialog', { name: 'Kept off' })).toContainText('came from a project that is not public');
  await expect(page.getByRole('button', { name: 'Not on the forges yet' })).toHaveCount(0); // which says that the next sync puts it there
  expect(errs).toEqual([]);
});

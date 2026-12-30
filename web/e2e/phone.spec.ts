// No page is wider than a phone's screen, with a title that is one long word,
// and what can't be read says why.
import { expect, test } from '@playwright/test';
import { identity, issue } from './board';
import { settingsTabs } from '../src/settingstabs.ts';

test('no page of a board is wider than a phone', async ({ context, request }) => {
  test.setTimeout(60_000);
  await identity(request);
  const word = 'averylongwordwithoutaspace'.repeat(6);
  const { id } = await issue(request, `A path ${word}`, ['status=ready']);
  const body = `${word}\n\n| a | b |\n|---|---|\n| ${word} | ${word} |\n\n\`\`\`\n${word}${word}\n\`\`\``;
  expect((await request.patch(`/api/issues/${id}`, { data: { body } })).ok()).toBe(true);
  const pages = ['', 'inbox', 'start', 'work', 'work?who=team', 'insights', 'releases', `issues/${id}`, ...settingsTabs.map((t) => `settings/${t.id}`)];
  const wide: string[] = [];
  await Promise.all([1, 2, 3].map(async () => {
    const page = await context.newPage();
    for (let at = pages.shift(); at !== undefined; at = pages.shift()) {
      await page.setViewportSize({ width: 390, height: 844 });
      await page.goto('about:blank');
      await page.goto(`/#/${at}`);
      await page.waitForLoadState('networkidle');
      await page.addStyleTag({ content: '.gb-table-wrap > table { min-width: 60rem }' }); // however wide, it scrolls in its box
      for (const width of [390, 320]) {
        await page.setViewportSize({ width, height: 844 });
        const over = await page.evaluate(() => {
          const d = document.documentElement;
          const past = [...document.querySelectorAll('main *')].filter((x) => x.getBoundingClientRect().right > d.clientWidth + 1 && !x.closest('.gb-table-wrap, pre, [class*=wrap]'));
          return d.scrollWidth > d.clientWidth + 1 ? `${d.scrollWidth - d.clientWidth}px ${past.slice(0, 2).map((x) => x.className || x.tagName).join(' > ')}` : '';
        });
        if (over) wide.push(`#/${at.replace(id, ':id')} at ${width}: ${over}`);
      }
    }
  }));
  expect(wide).toEqual([]);
});

test('what can not be read says why', async ({ page, request }) => {
  await identity(request);
  const { id } = await issue(request, 'E2E steps unread');
  const fails = (path: string) => page.route((u) => u.pathname === path, (r) => r.fulfill({ status: 500, json: { code: 'internal', message: 'the disk is gone' } }));
  await fails(`/api/issues/${id}/cycle`);
  await fails('/api/datastore');
  await page.goto(`/#/issues/${id}`);
  await expect(page.getByRole('heading', { level: 1, name: 'E2E steps unread' })).toBeVisible();
  await expect(page.getByRole('alert')).toContainText('Its steps can’t be shown. the disk is gone');
  await page.goto('/#/settings/datastore');
  await expect(page.getByRole('main').getByRole('alert')).toContainText('the disk is gone');
});

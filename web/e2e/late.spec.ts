// What the first page does not show comes after it (late.ts): asked for
// before it is here, it opens as it comes, and nothing typed is lost.
import { expect, test, type Page } from '@playwright/test';
import { errors, identity, issue } from './board';

// hold keeps a part's code back until let go
async function hold(page: Page, name: string): Promise<() => void> {
  let go = () => {};
  const gone = new Promise<void>((r) => (go = r));
  await page.route(`**/assets/${name}-*.js`, async (r) => {
    await gone;
    await r.continue();
  });
  return go;
}

test('Ctrl K before its window is here: what is typed waits for it', async ({ page }) => {
  const errs = errors(page);
  const go = await hold(page, 'CommandPalette');
  await page.goto('/#/');
  await expect(page.getByRole('heading', { name: 'Issues', level: 1 })).toBeVisible();
  await page.keyboard.press('ControlOrMeta+k');
  await page.keyboard.type('crab'); // c alone opens New issue
  await expect(page.locator('dialog[open]')).toHaveCount(0);
  go();
  await expect(page.locator('.cp-input')).toHaveValue('crab');
  await page.keyboard.type('s');
  await expect(page.locator('.cp-input')).toHaveValue('crabs');
  await page.keyboard.press('Escape');
  await expect(page.locator('dialog[open]')).toHaveCount(0);
  // closed and opened again, it is empty, on the next page too
  await page.goto('/#/inbox');
  await page.keyboard.press('ControlOrMeta+k');
  await expect(page.locator('.cp-input')).toHaveValue('');
  expect(errs).toEqual([]);
});

test('Ctrl K then Esc before its window is here: nothing opens', async ({ page }) => {
  const go = await hold(page, 'CommandPalette');
  await page.goto('/#/');
  await expect(page.getByRole('heading', { name: 'Issues', level: 1 })).toBeVisible();
  await page.keyboard.press('ControlOrMeta+k');
  await page.keyboard.type('x');
  await page.keyboard.press('Escape');
  const came = page.waitForResponse(/CommandPalette-.*\.js/);
  go();
  await came;
  await page.waitForTimeout(300);
  await expect(page.locator('dialog[open]')).toHaveCount(0);
  await page.keyboard.press('ControlOrMeta+k');
  await expect(page.locator('.cp-input')).toHaveValue('');
});

test('the shortcuts, the filter help and the roadmap open before their code is here', async ({ page, request }) => {
  await identity(request);
  await issue(request, 'E2E a roadmap that comes late');
  const errs = errors(page);
  const lets = await Promise.all(['KeyboardHelp', 'FilterHelpText', 'RoadmapView'].map((n) => hold(page, n)));
  await page.goto('/#/?layout=roadmap');
  await expect(page.getByRole('heading', { name: 'Issues', level: 1 })).toBeVisible();
  await page.keyboard.press('?');
  lets[0]!();
  await expect(page.getByRole('heading', { name: 'Keyboard shortcuts' })).toBeVisible();
  await page.keyboard.press('Escape');
  lets[2]!();
  await expect(page.locator('.rm').first()).toBeVisible();
  await page.getByRole('button', { name: 'How filtering works' }).and(page.locator(':visible')).first().click();
  lets[1]!();
  await expect(page.getByRole('tab', { name: 'Words' }).and(page.locator(':visible'))).toBeFocused();
  expect(errs).toEqual([]);
});

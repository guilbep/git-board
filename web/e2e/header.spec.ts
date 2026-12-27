// The header and the keys (docs/prd/header-help.md, docs/prd/avatars.md):
// Settings as a cog, the account card, pictures, the search's two keys,
// the key line, the tips. The e2e board has no identity: the tests that
// need one answer /api/me themselves.
import { expect, test, type Page } from '@playwright/test';

const PIC = 'https://avatars.githubusercontent.com/u/1?s=88';
async function asPierre(page: Page, avatar = PIC) {
  const pierre = { id: 'p1', name: 'Pierre Guilbert', login: 'guilbep', avatar_url: avatar };
  await page.route('**/api/me', (r) =>
    r.request().method() === 'GET'
      ? r.fulfill({ json: { me: pierre, avatars: 'forge' } })
      : r.fallback(),
  );
}
// a 1×1 PNG, for a picture that loads
const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII=', 'base64');

// the theme is kept at the server's computer, for every page: a test that
// changes it keeps it in its own browser, as another computer's page does
const ownLook = (page: Page) => page.route('**/api/looks', (r) => r.fulfill({ json: { here: false, look: '', file: '' } }));

test('Settings is the nav’s cog, current on every Settings page', async ({ page }) => {
  await page.goto('/#/settings/labels');
  const cog = page.getByRole('navigation', { name: 'Main' }).getByRole('link', { name: 'Settings' });
  await expect(cog).toHaveAttribute('aria-current', 'page');
  await page.goto('/#/');
  await expect(cog).not.toHaveAttribute('aria-current', 'page');
});

test('the avatar opens your account card: who, profile, identity, appearance', async ({ page }) => {
  await ownLook(page);
  await asPierre(page);
  await page.route('https://avatars.githubusercontent.com/**', (r) => r.fulfill({ body: png, contentType: 'image/png' }));
  await page.goto('/#/');
  const button = page.getByLabel('Pierre Guilbert: your account');
  await expect(button.locator('img')).toBeVisible();
  await button.click();
  const card = page.locator('.ac');
  await expect(card.getByText('Pierre Guilbert')).toBeVisible();
  await expect(card.getByText('guilbep')).toBeVisible();
  await expect(card.getByRole('link', { name: 'Your profile' })).toHaveAttribute('href', '#/settings/you');
  await expect(card.getByRole('link', { name: 'Switch identity' })).toBeVisible();
  await expect(card.getByText(/Keyboard shortcuts|checked|Not checked/)).toHaveCount(0);
  await card.getByRole('button', { name: 'Embers' }).click();
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'embers');
  await card.getByRole('button', { name: 'Chalk' }).click();
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'chalk');
  await page.keyboard.press('Escape');
  await expect(card).toBeHidden();
  await expect(button).toBeFocused();
});

test('avatar falls back to initials when the picture can’t load', async ({ page }) => {
  await asPierre(page);
  await page.route('https://avatars.githubusercontent.com/**', (r) => r.abort());
  await page.goto('/#/');
  const button = page.getByLabel('Pierre Guilbert: your account');
  await expect(button.getByText('PG')).toBeVisible();
  await expect(button.locator('img')).toHaveCount(0);
});

test('the key line: the board’s keys, ? last; none on a phone', async ({ page }) => {
  await page.goto('/#/');
  const line = page.getByLabel('Keys here');
  await expect(line).toContainText('new issue');
  await expect(line).toContainText('search');
  await expect(line.locator('.gb-keyline-k').last()).toContainText('every shortcut');
  await page.setViewportSize({ width: 375, height: 700 });
  await expect(line).toBeHidden();
});

test('a tip: a strip over the page, none on a phone; × retires it', async ({ page }) => {
  await page.setViewportSize({ width: 1600, height: 900 });
  await page.goto('/#/');
  const strip = page.locator('.app-tipstrip [role=note]');
  await expect(strip).toBeVisible();
  await expect(strip).not.toHaveAttribute('aria-live', /.+/);
  await page.setViewportSize({ width: 375, height: 700 });
  await expect(page.locator('[role=note].gb-tip')).toHaveCount(0);

  await page.setViewportSize({ width: 1100, height: 800 });
  const tip = page.locator('.gb-tip');
  const first = await tip.locator('.gb-tip-text').textContent();
  await tip.getByRole('button', { name: /Hide this tip/ }).click();
  await page.reload();
  await expect(page.locator('.gb-tip-text')).not.toHaveText(first ?? '');
});

test('with reduced motion, the tip doesn’t change', async ({ browser }) => {
  const ctx = await browser.newContext({ reducedMotion: 'reduce', viewport: { width: 1100, height: 800 } });
  const page = await ctx.newPage();
  await page.clock.install();
  await page.goto('/#/');
  const text = page.locator('.gb-tip-text');
  const first = await text.textContent();
  await page.clock.runFor(30_000);
  await expect(text).toHaveText(first ?? '');
  await ctx.close();
});

test('the tips turn off from the list, and back on from Settings', async ({ page }) => {
  await page.setViewportSize({ width: 1100, height: 800 });
  await page.goto('/#/');
  await page.getByRole('button', { name: 'Keyboard shortcuts' }).click();
  await page.getByRole('button', { name: 'Hide tips' }).click();
  await page.keyboard.press('Escape');
  await expect(page.locator('.gb-tip')).toHaveCount(0);
  await page.goto('/#/settings/you');
  await page.getByRole('button', { name: 'Show every tip again' }).click();
  await expect(page.locator('.gb-tip')).toBeVisible();
});

// (the header's ? opens the same list: interactions.ts, OpenShortcuts)
test('the palette shows each command’s key; ? on an empty box and the footer’s ? open every shortcut', async ({ page }) => {
  await page.goto('/#/');
  const group = page.getByRole('group', { name: 'Search and shortcuts' });
  await expect(group.getByRole('button', { name: 'Keyboard shortcuts' })).toBeVisible();
  const open = () => group.getByRole('button', { name: 'Search: filter or jump to' }).click();
  const list = page.getByRole('heading', { name: 'Keyboard shortcuts' });
  await open();
  await expect(page.getByRole('dialog', { name: 'Filter the issues, jump to one, or run a command' }).getByRole('option', { name: /New issue/ }).locator('kbd')).toHaveText('c');
  await expect(page.locator('.cp-input')).toBeFocused();
  await page.keyboard.press('?');
  await expect(list).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(list).toBeHidden();
  await expect(page.getByRole('dialog', { name: 'Filter the issues, jump to one, or run a command' })).toBeHidden();
  await open();
  await page.getByRole('button', { name: /every shortcut/ }).click();
  await expect(list).toBeVisible();
  await page.keyboard.press('Escape');
  // after a word, ? is part of the search
  await open();
  await expect(page.locator('.cp-input')).toBeFocused();
  await page.keyboard.type('why?');
  await expect(page.locator('.cp-input')).toHaveValue('why?');
  await expect(list).toBeHidden();
});

test('in the palette, Tab completes, and is offered only when it can', async ({ page }) => {
  await page.goto('/#/');
  await page.getByRole('button', { name: 'Search: filter or jump to' }).click();
  const input = page.locator('.cp-input');
  const foot = page.locator('.cp-foot');
  await input.pressSequentially('2');
  await expect(foot).not.toContainText('complete');
  // nothing to complete: Tab stays in the box, never off to the address bar
  await input.press('Tab');
  await expect(input).toBeFocused();
  await input.press('Shift+Tab');
  await expect(input).toBeFocused();
  await input.fill('');
  await input.pressSequentially('is:c');
  await expect(foot).toContainText('complete');
  await input.press('Tab');
  await expect(input).toHaveValue('is:closed');
  await expect(input).toBeFocused();
});

test('the design from before is one click away, and back', async ({ page }) => {
  await ownLook(page);
  await page.goto('/#/settings/you');
  const root = page.locator('html');
  await expect(root).toHaveAttribute('data-design', 'new');
  await page.getByRole('button', { name: 'Use the design before' }).click();
  await expect(root).toHaveAttribute('data-design', 'before');
  await page.getByRole('radio', { name: 'Dark' }).check();
  await expect(root).toHaveAttribute('data-theme', 'dark');
  await page.reload();
  await expect(root).toHaveAttribute('data-theme', 'dark');
  await page.getByRole('button', { name: 'Use the new design' }).click();
  await expect(root).toHaveAttribute('data-theme', 'lake');
});

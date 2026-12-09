// The settings pages' layout at the widths people use: nothing cut, nothing
// over its neighbour. Each test measures the page, as a screenshot would
// show it.
import { expect, test, type Page } from '@playwright/test';
import { identity, issue } from './board';

test.use({ viewport: { width: 1440, height: 900 } });

// right edge of a box
// (every settings tab stays mounted: the visible one's)
const right = (page: Page, sel: string) => page.locator(`${sel}:visible`).first().evaluate((e) => e.getBoundingClientRect().right);

test('the Fields list shows each name whole', async ({ page }) => {
  await page.goto('/#/settings/fields/due');
  await expect(page.locator('.fl-nm').first()).toBeVisible();
  const cut = await page.locator('.fl-nm').evaluateAll((els) => els.filter((e) => e.scrollWidth > e.clientWidth).map((e) => e.textContent));
  expect(cut).toEqual([]);
});

for (const name of ['due', 'prio']) test(`the Fields editor of ${name} stays in its column, Remove inside its card`, async ({ page }) => {
  await page.goto(`/#/settings/fields/${name}`);
  // a select's per-value table used to push the card under the reference
  expect(await right(page, '.fl-ed .cc')).toBeLessThanOrEqual(await page.locator('.crp:visible').evaluate((e) => e.getBoundingClientRect().left));
  const card = await right(page, '.fl-ed .cc');
  expect(await right(page, '.fl-ed .cc-remove')).toBeLessThanOrEqual(card);
  // the summary is one line
  const h = await page.locator('.fs-sum').evaluate((e) => e.getBoundingClientRect().height);
  expect(h).toBeLessThan(24);
});

test('a role row stays in its column', async ({ page }) => {
  await page.goto('/#/settings/roles');
  await page.getByRole('button', { name: 'Add a role' }).click();
  await page.locator('.rs-input:visible').first().fill('lead-dev');
  await page.locator('.rs-input:visible').nth(1).fill('guilbep');
  const forms = await right(page, '.set-forms');
  const del = await page.locator('.set-forms:visible .cr-del').last().evaluate((e) => e.getBoundingClientRect().right);
  expect(del).toBeLessThanOrEqual(forms);
});

test('a hint reads as a sentence: a code chip shares the line of the text after it', async ({ page }) => {
  await page.goto('/#/settings/roles');
  const same = await page.locator('.set-forms .gb-hint', { hasText: 'digits and' }).evaluate((p) => {
    const code = [...p.querySelectorAll('code')].find((c) => c.textContent === '-')!;
    const next = code.nextSibling!; // ". One login each; …"
    const r = document.createRange();
    r.setStart(next, 0);
    r.setEnd(next, 1);
    return Math.abs(r.getBoundingClientRect().top - code.getBoundingClientRect().top) < 8;
  });
  expect(same).toBe(true);
});

test('Fields: Where it lives fits its card, and the places’ TOML waits for an override', async ({ page }) => {
  await page.goto('/#/settings/fields/due');
  const block = page.locator('.fp');
  await expect(block).toBeVisible();
  expect(await block.evaluate((e) => e.scrollWidth <= e.clientWidth)).toBe(true);
  await page.getByRole('button', { name: 'TOML', exact: true }).click();
  await expect(page.locator('.fs-places-toml')).toHaveCount(0);
});

test.describe('on a phone', () => {
  test.use({ viewport: { width: 390, height: 844 } });
  test('the Sync table scrolls sideways instead of breaking words', async ({ page }) => {
    await page.goto('/#/settings/sync');
    const cell = page.locator('.gb-table td.sy-wrap').first();
    await expect(cell).toContainText('GitHub · o/r');
    // the remote's forge on one line, not one syllable a line
    const lines = await cell.evaluate((e) => {
      const r = document.createRange();
      r.selectNodeContents(e.firstElementChild ?? e);
      return new Set([...r.getClientRects()].map((x) => Math.round(x.top))).size;
    });
    expect(lines).toBeLessThanOrEqual(2);
  });
});

// the side panel takes the width it's dragged to (a 560px cap meant for
// small dialogs clipped it), and a double click puts the default back
test('the issue side panel resizes by its edge', async ({ page, request }) => {
  await identity(request);
  const { id } = await issue(request, 'Resize me');
  // one page, the mode set before its scripts run: a hash change while the
  // first page's route still loads its chunk is dropped by the router
  await page.addInitScript(() => localStorage.setItem('gb-panel-mode', 'side'));
  await page.goto(`/#/?issue=${id}`);
  const panel = page.locator('.gb-panel');
  const edge = page.locator('.gb-resize');
  await expect(edge).toBeVisible();
  const box = (await edge.boundingBox())!;
  await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
  await page.mouse.down();
  await page.mouse.move(400, box.y + box.height / 2, { steps: 8 });
  await page.mouse.up();
  await expect.poll(async () => Math.round((await panel.boundingBox())!.width)).toBeGreaterThan(1000);
  await edge.dblclick();
  await expect.poll(async () => Math.round((await panel.boundingBox())!.width)).toBeLessThan(1040);
});

// expanded, the panel covers the board less 2.5rem around it: the 560px
// cap of small dialogs squeezed it, and its crumb to nothing ("› #2619")
test('the expanded issue panel takes the window, its crumb shown', async ({ page, request }) => {
  await identity(request);
  const { id } = await issue(request, 'Expand me');
  // the stored mode is read at boot: set before the page's scripts run.
  // Set after a first page, then a hash change and a reload, the first
  // page's late route change could drop ?issue= on a slow machine
  await page.addInitScript(() => localStorage.setItem('gb-panel-mode', 'wide'));
  await page.goto(`/#/?issue=${id}`);
  const panel = page.locator('.gb-panel');
  await expect(panel).toBeVisible();
  const vw = page.viewportSize()!.width;
  await expect.poll(async () => Math.round((await panel.boundingBox())!.width)).toBeGreaterThan(vw - 100);
  expect((await page.locator('.gb-ptop-view').boundingBox())!.width).toBeGreaterThan(40);
  await page.evaluate(() => localStorage.setItem('gb-panel-mode', 'side'));
});

// Settings › Appearance sizes the issue panel: S at the side, or expanded
test('the issue panel takes the size chosen in Settings', async ({ page, request }) => {
  await identity(request);
  const { id } = await issue(request, 'Size me');
  await page.goto('/#/settings/you');
  await page.getByRole('radiogroup', { name: 'The issue panel' }).getByText('S', { exact: true }).click();
  await page.goto(`/#/?issue=${id}`);
  const panel = page.locator('.gb-panel');
  await expect.poll(async () => Math.round((await panel.boundingBox())!.width)).toBe(576);
  await page.goto('/#/settings/you');
  await page.getByRole('radiogroup', { name: 'The issue panel' }).getByText('Expanded', { exact: true }).click();
  await page.goto(`/#/?issue=${id}`);
  await expect.poll(async () => Math.round((await panel.boundingBox())!.width)).toBeGreaterThan(page.viewportSize()!.width - 100);
  await page.goto('/#/settings/you');
  await page.getByRole('radiogroup', { name: 'The issue panel' }).getByText('L', { exact: true }).click();
});

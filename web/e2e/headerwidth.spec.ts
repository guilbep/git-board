// The header at the widths where its layout changes (AppHeader.vue's
// media queries; GB-37): its links and controls do not overlap, and it
// does not scroll sideways. Each layout is tightest at its least width, so
// the widths are those, the last pixel of the layout below, and two
// between. One page, resized, with a new board's chip: the most it holds.
import { expect, test } from '@playwright/test';

test('the header, layout by layout: nothing overlaps, nothing overflows', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 800 });
  // whatever the specs before did to the board: its set-up is not done
  await page.route('**/api/state*', async (r) => {
    const res = await r.fetch();
    await r.fulfill({ response: res, json: { ...(await res.json()), phase: 'new', next: [{ say: 'Log in' }, { say: 'Sync' }] } });
  });
  await page.goto('/#/');
  const banner = page.getByRole('banner');
  await expect(banner).toBeVisible();
  await expect(page.getByTestId('setup-chip')).toBeVisible();
  await page.waitForLoadState('networkidle');
  // a wide font that is the default on many Linux desktops, so that the
  // answer does not depend on the machine's own
  await page.addStyleTag({ content: `:root { --font-sans: 'DejaVu Sans', system-ui }` });
  for (const width of [1440, 1280, 1279, 1152, 1151, 1024, 1023, 960, 959, 900, 864, 863, 780, 768]) {
    await page.setViewportSize({ width, height: 800 });
    // what the page moves by itself on a resize (the tip) is in place in a moment
    await expect
      .poll(() => banner.evaluate((el) => {
        const items = [...el.querySelectorAll('a, button, input')].filter((x) => (x as HTMLElement).offsetParent !== null && !x.closest('[hidden]'));
        // an item inside another (a button in a link's box) is not an overlap
        const boxes = items.filter((x) => !items.some((y) => y !== x && y.contains(x))).map((x) => ({ name: (x.getAttribute('aria-label') || x.textContent || x.tagName).trim().slice(0, 30), r: x.getBoundingClientRect() }));
        const bad: string[] = [];
        for (let i = 0; i < boxes.length; i++)
          for (let j = i + 1; j < boxes.length; j++) {
            const a = boxes[i]!.r, b = boxes[j]!.r;
            const w = Math.min(a.right, b.right) - Math.max(a.left, b.left);
            const h = Math.min(a.bottom, b.bottom) - Math.max(a.top, b.top);
            if (w > 1 && h > 1) bad.push(`${boxes[i]!.name} overlaps ${boxes[j]!.name}`);
          }
        if (el.scrollWidth - el.clientWidth > 1) bad.push('the header scrolls sideways');
        const doc = document.documentElement;
        if (doc.scrollWidth - doc.clientWidth > 1) bad.push('the page scrolls sideways');
        return items.length ? bad : ['no item'];
      }), { message: `at ${width} px` })
      .toEqual([]);
  }
});

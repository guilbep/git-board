// The header between 800 and 1000 px (GB-37): its links and controls do
// not overlap, and it does not scroll sideways.
import { expect, test } from '@playwright/test';

for (const width of [780, 800, 860, 900, 960, 1000, 1100, 1279, 1280, 1440]) {
  test(`the header at ${width} px: nothing overlaps, nothing overflows`, async ({ page }) => {
    await page.setViewportSize({ width, height: 800 });
    await page.goto('/#/');
    const banner = page.getByRole('banner');
    await expect(banner).toBeVisible();
    await page.waitForLoadState('networkidle');
    const got = await banner.evaluate((el) => {
      const items = [...el.querySelectorAll('a, button, input')].filter((x) => (x as HTMLElement).offsetParent !== null && !x.closest('[hidden]'));
      // an item inside another (a button in a link's box) is not an overlap
      const boxes = items.filter((x) => !items.some((y) => y !== x && y.contains(x))).map((x) => ({ name: (x.getAttribute('aria-label') || x.textContent || x.tagName).trim().slice(0, 30), r: x.getBoundingClientRect() }));
      const hits: string[] = [];
      for (let i = 0; i < boxes.length; i++)
        for (let j = i + 1; j < boxes.length; j++) {
          const a = boxes[i]!.r, b = boxes[j]!.r;
          const w = Math.min(a.right, b.right) - Math.max(a.left, b.left);
          const h = Math.min(a.bottom, b.bottom) - Math.max(a.top, b.top);
          if (w > 1 && h > 1) hits.push(`${boxes[i]!.name} / ${boxes[j]!.name}`);
        }
      return { hits, overflow: el.scrollWidth - el.clientWidth, page: document.documentElement.scrollWidth - document.documentElement.clientWidth };
    });
    expect(got.hits, 'items that overlap').toEqual([]);
    expect(got.overflow, 'the header scrolls sideways').toBeLessThanOrEqual(1);
    expect(got.page, 'the page scrolls sideways').toBeLessThanOrEqual(1);
  });
}

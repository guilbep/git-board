// How fast this machine's browser is (GB-64): the time of a fixed piece of
// a page's work (elements made, text set, laid out, and a loop), the least
// of several passes, in the Chromium the timings use. The slowdowns are
// scaled by it (rate), so "a 6x slower CPU" is the same phone on a laptop
// and on a CI runner, which is 2 to 3 times slower before any slowdown.
import { chromium } from '@playwright/test';

// The laptop the budgets were set on (testdata/perf/budgets.txt), on power.
export const REFERENCE_MS = Number(process.env.PERF_SPEED_REF ?? '0');

export async function speedMs() {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage();
    return await page.evaluate(() => {
      const pass = () => {
        const t = performance.now();
        const host = document.createElement('div');
        document.body.append(host);
        for (let i = 0; i < 3000; i++) {
          const d = document.createElement('div');
          d.textContent = `issue ${i}: a title of some words`;
          d.style.padding = '2px';
          host.append(d);
        }
        void host.offsetHeight;
        let s = 0;
        for (let i = 0; i < 2e6; i++) s += Math.sqrt(i) % 7;
        host.remove();
        return performance.now() - t + (s < 0 ? 1 : 0);
      };
      let least = Infinity;
      for (let k = 0; k < 15; k++) least = Math.min(least, pass());
      return least;
    });
  } finally {
    await browser.close();
  }
}

// rate is the slowdown to ask for, so that this machine slowed by it is the
// reference slowed by wanted; never under 1 (a machine cannot be sped up).
// $PERF_CPU sets it by hand.
export function rate(wanted, ms) {
  if (process.env.PERF_CPU) return Number(process.env.PERF_CPU);
  if (!REFERENCE_MS) return wanted;
  return Math.max(1, Math.round(((wanted * REFERENCE_MS) / ms) * 10) / 10);
}

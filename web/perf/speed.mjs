// How fast this machine's browser is (GB-64): the time of a fixed piece of
// a page's work (2,000 styled rows made from HTML, laid out, restyled four
// times), in a new page each time so nothing is warm, the median of seven,
// in the Chromium the timings use. The slowdowns are scaled by it (rate),
// so "a 6x slower CPU" is the same phone on a laptop and on a CI runner.
//
// Chosen by its ratio between a GitHub runner and the laptop (2026-12-05):
// 2.45, as the acts themselves at equal slowdowns (2.0 to 2.7). A warm
// loop's least time gave 1.7 and Lighthouse's benchmarkIndex 2.1: both
// leave the runner too slow.
import { chromium } from '@playwright/test';

// The laptop the budgets were set on (testdata/perf/budgets.txt): 86 to 88
// ms there. $PERF_SPEED_REF=0 turns the scaling off.
export const REFERENCE_MS = Number(process.env.PERF_SPEED_REF ?? '88');

const work = () => {
  const t = performance.now();
  const st = document.createElement('style');
  st.textContent =
    '.r{display:flex;gap:4px;padding:2px;font:14px system-ui}.r b{font-weight:700}.r .t{flex:1;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.on .t{color:red;font-size:15px}';
  document.head.append(st);
  const host = document.createElement('div');
  document.body.append(host);
  for (let i = 0; i < 2000; i++) {
    const r = document.createElement('div');
    r.className = 'r';
    r.innerHTML = `<b>GB-${i}</b><span class="t">issue ${i}: a title of some words that is long</span><kbd>p${i % 4}</kbd>`;
    host.append(r);
  }
  void host.offsetHeight;
  for (let k = 0; k < 4; k++) {
    host.classList.toggle('on');
    void host.offsetHeight;
  }
  return performance.now() - t;
};

export async function speedMs() {
  const browser = await chromium.launch();
  try {
    const all = [];
    for (let i = 0; i < 7; i++) {
      const page = await browser.newPage();
      all.push(await page.evaluate(work));
      await page.close();
    }
    return all.sort((a, b) => a - b)[3] ?? 0;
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
  return Math.max(1, Math.round(((wanted * REFERENCE_MS) / ms) * 100) / 100);
}

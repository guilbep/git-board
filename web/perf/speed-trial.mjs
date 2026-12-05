// TRIAL (removed before the merge): candidate speed measures, to pick the one whose
// runner-to-laptop ratio matches the acts' (about 2.4)
import { chromium } from '@playwright/test';
const hot = () => {
  const pass = () => { const t = performance.now(); const host = document.createElement('div'); document.body.append(host);
    for (let i = 0; i < 3000; i++) { const d = document.createElement('div'); d.textContent = `issue ${i}: a title of some words`; d.style.padding = '2px'; host.append(d); }
    void host.offsetHeight; let s = 0; for (let i = 0; i < 2e6; i++) s += Math.sqrt(i) % 7; host.remove(); return performance.now() - t + (s < 0 ? 1 : 0); };
  const all = []; for (let k = 0; k < 15; k++) all.push(pass()); return all; };
const dom = () => {
  const t = performance.now();
  const st = document.createElement('style'); st.textContent = '.r{display:flex;gap:4px;padding:2px;font:14px system-ui}.r b{font-weight:700}.r .t{flex:1;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.on .t{color:red;font-size:15px}'; document.head.append(st);
  const host = document.createElement('div'); document.body.append(host);
  for (let i = 0; i < 2000; i++) { const r = document.createElement('div'); r.className = 'r'; r.innerHTML = `<b>GB-${i}</b><span class="t">issue ${i}: a title of some words that is long</span><kbd>p${i % 4}</kbd>`; host.append(r); }
  void host.offsetHeight;
  for (let k = 0; k < 4; k++) { host.classList.toggle('on'); void host.offsetHeight; }
  return performance.now() - t; };
const med = (a) => [...a].sort((x, y) => x - y)[Math.floor(a.length / 2)];
const b = await chromium.launch();
const p = await b.newPage(); const h = await p.evaluate(hot); await p.close();
const cold = [], colddom = [], thr = [];
for (let i = 0; i < 7; i++) { const q = await b.newPage(); cold.push((await q.evaluate(hot))[0]); await q.close(); }
for (let i = 0; i < 7; i++) { const q = await b.newPage(); colddom.push(await q.evaluate(dom)); await q.close(); }
for (let i = 0; i < 5; i++) { const ctx = await b.newContext(); const q = await ctx.newPage(); const c = await ctx.newCDPSession(q); await c.send('Emulation.setCPUThrottlingRate', { rate: 4 }); thr.push(await q.evaluate(dom)); await ctx.close(); }
console.log(JSON.stringify({ hotMin: Math.min(...h), hotMedian: med(h), coldFirst: med(cold), coldDom: med(colddom), coldDomMin: Math.min(...colddom), domThrottled4: med(thr) }));
await b.close();

// The boxes of an issue's text, on the page and in the text behind it.
import { Refused } from './asking.ts';
import { clean } from './clean.ts';
import { mark, marksIn } from './marks.ts';
import type { Tick } from './types.ts';

const parse = (html: string) => new DOMParser().parseFromString(html, 'text/html');
function read(doc: Document): { el: HTMLInputElement; box: Tick }[] {
  const before = new Map<string, number>();
  return [...doc.querySelectorAll<HTMLInputElement>('input')].map((el) => {
    const li = (el.closest('li') ?? el.parentElement!).cloneNode(true) as Element;
    li.querySelectorAll('ul,ol').forEach((x) => x.remove()); // what is under it is not its own words
    const say = li.textContent!.replace(/\s+/g, ' ').trim();
    const n = before.get(say) ?? 0;
    before.set(say, n + 1);
    return { el, box: { say, n, on: el.hasAttribute('checked') } };
  });
}
const is = (a: Tick, b: Tick) => a.say === b.say && a.n === b.n;

// show is the text with its boxes free to press, and what waits to be sent
export function show(html: string, waits: Tick[]): { html: string; boxes: Tick[] } {
  if (!html.includes('<input')) return { html, boxes: [] };
  const doc = parse(html);
  const all = read(doc);
  for (const { el, box } of all) {
    box.on = waits.findLast((t) => is(t, box))?.on ?? box.on;
    el.toggleAttribute('checked', box.on);
    el.removeAttribute('disabled');
    el.setAttribute('aria-label', box.say);
  }
  return { html: doc.body.innerHTML, boxes: all.map((x) => x.box) };
}

// ticked is the text as it is now on the forge, with these boxes alone changed.
// The page says which box of the text it is: where the two do not agree to the
// last box, nothing is written
export function ticked(body: string, html: string, repo: string, ticks: Tick[]): string {
  const shown = read(parse(clean(html, repo))).map((x) => x.box);
  const marks = marksIn(body);
  if (marks.length !== shown.length || marks.some((m, i) => m.on !== shown[i]!.on)) throw new Refused(409, 'Pocket can’t tell which box of the text this is. Tick it on the issue’s own page.');
  for (const t of ticks) {
    const i = shown.findIndex((b) => is(b, t));
    if (i < 0) throw new Refused(409, `This box is no longer in the text: “${t.say}”.`);
    body = mark(body, marks[i]!.at, t.on);
  }
  return body;
}

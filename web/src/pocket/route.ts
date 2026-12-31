// The address says the page: #/, #/r/<repository>, #/i/<repository>/12,
// #/i/<repository>/12/read, #/board, #/search, #/new/<repository>, #/waiting,
// #/settings. The repository is one part, its slashes written %2F: GitLab's
// have any number of them.
import { computed, nextTick, ref } from 'vue';
import type { Issue } from './types.ts';

// a page that is not there is the first one
const parse = (hash = location.hash) => {
  let at: string[];
  try {
    at = hash.replace(/^#\/?/, '').split('/').map(decodeURIComponent);
  } catch {
    return ['']; // a link cut in the middle of a %2F
  }
  if ((at[0] === 'i' && !/^-?\d+$/.test(at[2] ?? '')) || (at[0] === 'r' && !at[1])) return [''];
  return ['board', 'search', 'new', 'waiting', 'settings', 'r', 'i'].includes(at[0]!) ? at : [''];
};
export const route = ref(parse());
// the list that an issue was opened from: back leads there
export const from = ref('#/');
export const beside = computed(() => parse(from.value)); // that list, for a wide page
const isList = (r: string[]) => ['', 'board', 'search', 'r'].includes(r[0] ?? '');
addEventListener('hashchange', () => {
  const left = isList(route.value);
  if (left) from.value = was;
  places.set(was, scrollY);
  was = location.hash || '#/';
  const next = parse();
  // back to the list an issue was opened from: where the thumb had left it
  const top = !left && was === from.value ? (places.get(was) ?? 0) : 0;
  // the new page moves in by its style alone: the browser's own view
  // transition takes no touch while it runs, and a quick thumb lost a press
  document.documentElement.dataset.way = isList(next) ? (left ? 'side' : 'back') : 'on';
  route.value = next;
  void nextTick(() => scrollTo(0, top));
});
const places = new Map<string, number>();
history.scrollRestoration = 'manual';
let was = location.hash || '#/';
export const go = (to: string) => void (location.hash = to);
export const hrefOf = (i: Pick<Issue, 'repo' | 'number'>) => `#/i/${encodeURIComponent(i.repo)}/${i.number}`;
export const hrefTo = (page: 'r' | 'new', repo: string) => `#/${page}/${encodeURIComponent(repo)}`;

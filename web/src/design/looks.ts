// The look of the page: six themes, one from a file (the person's own, or
// Omarchy's), or the computer's light and dark.
// public/look.js and theme.js set it before the first paint; this keeps it
// after. The board's pages can also have the design from before.
import { computed, ref, watch } from 'vue';
import { made, type Five, type Made } from './own.ts';

export interface Look {
  id: string;
  name: string;
  dark?: boolean;
  ground: string;
  deep: string;
  warm: string;
}
export const looks: Look[] = [
  { id: 'lake', name: 'Lake', ground: '#ffffff', deep: '#0f3d47', warm: '#b83c0a' },
  { id: 'lake-night', name: 'Lake at night', dark: true, ground: '#0f1b21', deep: '#0a1317', warm: '#ff9a62' },
  { id: 'brick', name: 'Brick', ground: '#fffaf7', deep: '#74291a', warm: '#b5370f' },
  { id: 'embers', name: 'Embers', dark: true, ground: '#1e1412', deep: '#150d0b', warm: '#ff8f61' },
  { id: 'fir', name: 'Fir', dark: true, ground: '#101a15', deep: '#0a120e', warm: '#f5b550' },
  { id: 'chalk', name: 'Chalk', ground: '#ffffff', deep: '#141414', warm: '#b3261e' },
];

// the design of the board's pages: a page of the Library has the new one alone
export type Design = 'new' | 'before';
const WHICH = 'gb-design';
export const design = ref<Design>(document.documentElement.dataset.design === 'before' ? 'before' : 'new');
export function setDesign(d: Design) {
  try {
    localStorage.setItem(WHICH, d);
  } catch {
    // a private window: there is the new one alone
  }
  location.reload();
}

const KEY = 'gb-look'; // no entry: as the computer
const MADE = 'gb-look-made'; // the colours of a theme from a file, for look.js and theme.js
const kept = (key: string) => {
  try {
    return localStorage.getItem(key) ?? '';
  } catch {
    return '';
  }
};
const keep = (key: string, v: string) => {
  try {
    if (v) localStorage.setItem(key, v);
    else localStorage.removeItem(key);
  } catch {
    // a private window: it lasts until the next load
  }
};

// what the server has (home/looks.go): the choice, for home and all boards
// of this computer, and the themes that come from a file
export interface Looks {
  here: boolean; // false for who is at another computer: the choice stays in the browser
  look: string; // '' when none was chosen
  own?: Five;
  omarchy?: Five;
  file: string;
  wrong?: string;
}
export const theirs = ref<Looks | null>(null);
const files = ['own', 'omarchy'] as const;
const fileOf = (id: string) => files.find((f) => f === id);

// the themes to choose from
export const all = computed<Look[]>(() => [
  ...looks,
  ...files.flatMap((id) => {
    const five = theirs.value?.[id];
    if (!five) return [];
    const { dark, vars } = made(five);
    return [{ id, name: five.name, ...(dark && { dark }), ground: vars['--bg']!, deep: vars['--rail']!, warm: vars['--warm']! }];
  }),
]);

const has = (id: string) => (looks.some((l) => l.id === id) || fileOf(id) ? id : '');
export const look = ref(has(kept(KEY)));
const night = window.matchMedia('(prefers-color-scheme: dark)');
export const shown = ref('');

function madeOf(id: 'own' | 'omarchy'): Made | null {
  const five = theirs.value?.[id];
  if (theirs.value) return five ? made(five) : null; // its file is gone
  try {
    return JSON.parse(kept(MADE)) as Made | null; // until the server answers
  } catch {
    return null;
  }
}

let set: string[] = [];
function apply() {
  if (design.value === 'before') return void (shown.value = look.value); // src/theme.ts sets that one's
  const file = fileOf(look.value);
  const m = file ? madeOf(file) : null;
  shown.value = (!file || m ? look.value : '') || (night.matches ? 'lake-night' : 'lake');
  const { dataset, style } = document.documentElement;
  for (const v of set.length ? set : Array.from(style)) if (v.startsWith('--')) style.removeProperty(v);
  set = Object.keys(m?.vars ?? {});
  for (const [k, v] of Object.entries(m?.vars ?? {})) style.setProperty(k, v);
  keep(MADE, m ? JSON.stringify(m) : '');
  const dark = m ? m.dark : !!looks.find((l) => l.id === shown.value)?.dark;
  dataset.theme = m ? (dark ? 'lake-night' : 'lake') : shown.value; // the colours of the kinds are its
  dataset.design = 'new';
  if (dark) dataset.dark = '';
  else delete dataset.dark;
}
watch([look, theirs], () => {
  keep(KEY, look.value);
  apply();
});
night.addEventListener('change', apply);
apply();

// tell takes what the server has
export function tell(l: Looks) {
  if (!l.here) return;
  theirs.value = l;
  if (l.look) look.value = has(l.look === 'computer' ? '' : l.look);
}

// share keeps the look with the server, and follows it: a change in another
// page, in the file or of the desktop shows when this page is looked at. now: ask at once, for a page that is not told.
export function share(get: () => Promise<Looks>, put: (look: string) => Promise<Looks>, now = true) {
  let turn = 0;
  const take = async (what: () => Promise<Looks>) => {
    const mine = ++turn;
    try {
      const l = await what();
      if (mine === turn) tell(l);
    } catch {
      // the look of this browser stays
    }
  };
  watch(look, (v) => {
    const was = theirs.value;
    if (was && (was.look === 'computer' ? '' : was.look) !== v) void take(() => put(v || 'computer'));
  });
  const again = () => !document.hidden && void take(get);
  window.addEventListener('focus', again);
  document.addEventListener('visibilitychange', again);
  if (now) void take(get);
}

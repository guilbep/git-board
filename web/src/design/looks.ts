// The look of the page: six themes, or the computer's light and dark.
// public/look.js and theme.js set it before the first paint; this keeps it
// after. The board's pages can also have the design from before.
import { ref, watch } from 'vue';

export const looks = [
  { id: 'lake', name: 'Lake', ground: '#ffffff', deep: '#0f3d47', warm: '#b83c0a' },
  { id: 'lake-night', name: 'Lake at night', dark: true, ground: '#0f1b21', deep: '#0a1317', warm: '#ff9a62' },
  { id: 'brick', name: 'Brick', ground: '#fffaf7', deep: '#74291a', warm: '#b5370f' },
  { id: 'embers', name: 'Embers', dark: true, ground: '#1e1412', deep: '#150d0b', warm: '#ff8f61' },
  { id: 'fir', name: 'Fir', dark: true, ground: '#101a15', deep: '#0a120e', warm: '#f5b550' },
  { id: 'chalk', name: 'Chalk', ground: '#ffffff', deep: '#141414', warm: '#b3261e' },
] satisfies { id: string; name: string; dark?: true; ground: string; deep: string; warm: string }[] as { id: string; name: string; dark?: true; ground: string; deep: string; warm: string }[];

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
const read = () => {
  try {
    return localStorage.getItem(KEY) ?? '';
  } catch {
    return '';
  }
};

export const look = ref(looks.some((l) => l.id === read()) ? read() : '');
const night = window.matchMedia('(prefers-color-scheme: dark)');
export const shown = ref('');

function apply() {
  shown.value = look.value || (night.matches ? 'lake-night' : 'lake');
  if (design.value === 'before') return; // src/theme.ts sets that one's
  const { dataset } = document.documentElement;
  dataset.theme = shown.value;
  dataset.design = 'new';
  if (looks.find((l) => l.id === shown.value)?.dark) dataset.dark = '';
  else delete dataset.dark;
}
watch(look, (v) => {
  try {
    if (v) localStorage.setItem(KEY, v);
    else localStorage.removeItem(KEY);
  } catch {
    // a private window: it lasts until the next load
  }
  apply();
});
night.addEventListener('change', apply);
apply();

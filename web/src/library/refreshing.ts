import { ref, watch } from 'vue';
import { refreshHome, type HomeRows } from '@/api/home';

// The organizations are refreshed by themselves: only for a page that is
// seen, and never over a question that waits.
const EACH = 15 * 60_000;
const AUTO = 'gb.home.auto';

export function useRefreshing(rows: () => HomeRows | null, began: () => void) {
  const auto = ref(localStorage.getItem(AUTO) !== 'off');
  watch(auto, (on) => (on ? localStorage.removeItem(AUTO) : localStorage.setItem(AUTO, 'off')));
  let last = 0;
  watch(rows, (now) => {
    const of = now?.organizations.filter((o) => o.repositories) ?? [];
    if (!auto.value || document.hidden || !of.length || now?.job?.running || now?.job?.adding || Date.now() - Math.max(last, ...of.map((o) => Date.parse(o.tried))) < EACH) return;
    last = Date.now();
    refreshHome().then(began, () => {}); // one that is refused is tried the next time
  });
  return auto;
}

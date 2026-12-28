import { computed, watch } from 'vue';
import { refreshAlone, refreshHome, type HomeRows } from '@/api/home';

// The organizations are refreshed by themselves: only for a page that is
// seen, and never over a question that waits. The switch is the computer's, as
// the app does it too (surface/http/homeapp.go).
const EACH = 15 * 60_000;
const BEFORE = 'gb.home.auto'; // it was this browser's

export function useRefreshing(rows: () => HomeRows | null, began: () => void, failed: (e: unknown) => void) {
  const set = (on: boolean) => refreshAlone(on).then(began, failed);
  const auto = computed({ get: () => rows()?.alone ?? true, set: (on) => void set(on) });
  let last = 0;
  watch(rows, (now) => {
    if (!now) return;
    if (localStorage.getItem(BEFORE) === 'off') {
      localStorage.removeItem(BEFORE);
      if (now.alone) return void set(false);
    }
    const of = now.organizations.filter((o) => o.repositories);
    if (!now.alone || document.hidden || !of.length || now.job?.running || now.job?.adding || Date.now() - Math.max(last, ...of.map((o) => Date.parse(o.tried))) < EACH) return;
    last = Date.now();
    refreshHome().then(began, () => {}); // one that is refused is tried the next time
  });
  return auto;
}

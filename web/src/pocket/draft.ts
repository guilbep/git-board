// A text being written, kept while it is: iOS closes a page left for another app.
import { ref, watch, type Ref } from 'vue';

export function draft(name: string): Ref<string> {
  const key = `pocket-draft ${name}`;
  let was = '';
  try {
    was = localStorage.getItem(key) ?? '';
  } catch {
    // kept while the page is open
  }
  const text = ref(was);
  watch(text, (t) => {
    try {
      if (t) localStorage.setItem(key, t);
      else localStorage.removeItem(key);
    } catch {
      // the same
    }
  }, { flush: 'sync' });
  return text;
}

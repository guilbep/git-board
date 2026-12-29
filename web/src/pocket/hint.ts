// Rows can be swiped and held, which nothing on them shows. Now says so until
// a person has done it once.
import { ref } from 'vue';

const KEY = 'pocket-tried';
const kept = () => {
  try {
    return !!localStorage.getItem(KEY);
  } catch {
    return true; // nowhere to keep it: do not say it for ever
  }
};
export const tried = ref(kept());
export function didTry(): void {
  if (tried.value) return;
  tried.value = true;
  try {
    localStorage.setItem(KEY, '1');
  } catch {}
}

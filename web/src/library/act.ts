import { ref } from 'vue';

// useAct runs one act of a dialog at a time, and keeps why it failed.
export function useAct() {
  const busy = ref(false);
  const error = ref('');
  async function act(run: () => Promise<void>) {
    if (busy.value) return;
    busy.value = true;
    error.value = '';
    try {
      await run();
    } catch (e) {
      error.value = e instanceof Error ? e.message : String(e);
    }
    busy.value = false;
  }
  return { busy, error, act };
}

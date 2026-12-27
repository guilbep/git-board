// Who works on which issue: the clone's worktrees, read again when the page
// is seen and every half minute while it is. A server that cannot say has
// none.
import { computed, onBeforeUnmount, onMounted, ref } from 'vue';
import { getWorktrees, type Worktrees } from '@/api/worktrees';
import type { HomeCheckout } from '@/api/home';

const EACH = 30_000;
export const worktrees = ref<Worktrees>({ worktrees: [] });
export const treesByIssue = computed(() => {
  const by = new Map<string, HomeCheckout[]>();
  for (const t of worktrees.value.worktrees) if (t.id) by.set(t.id, [...(by.get(t.id) ?? []), t]);
  return by;
});

let read = 0;
export async function loadWorktrees() {
  read = Date.now();
  worktrees.value = await getWorktrees().catch(() => worktrees.value);
}

export function useWorktrees() {
  let timer = 0;
  const look = () => {
    clearTimeout(timer);
    if (document.hidden) return;
    if (Date.now() - read >= EACH) void loadWorktrees();
    timer = window.setTimeout(look, EACH);
  };
  onMounted(() => {
    // after what the page shows first
    timer = window.setTimeout(look, 300);
    document.addEventListener('visibilitychange', look);
  });
  onBeforeUnmount(() => {
    clearTimeout(timer);
    document.removeEventListener('visibilitychange', look);
  });
}

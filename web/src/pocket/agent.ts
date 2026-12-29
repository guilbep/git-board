// The name that wakes your agent in a comment: Repair writes to it (acts.ts).
import { computed } from 'vue';
import { draft } from './draft.ts';

export const named = draft('agent');
export const agent = computed(() => named.value.trim().replace(/^@/, '') || 'claude');

<!-- One worktree: its branch, the state of its work, and Open. -->
<template>
  <div class="gb-line">
    <div>
      <strong class="gb-mono">{{ tree.branch || 'no branch' }}</strong>
      <span class="gb-dim">{{ [repo, stateOf(tree)].filter(Boolean).join(', ') }}</span>
      <span v-if="tree.agent || tree.terminal" class="gb-agent"><LineIcon :name="tree.agent ? 'agent' : 'terminal'" :size="17" />{{ [tree.agent && `By ${tree.agent}`, tree.terminal && 'a terminal is open'].filter(Boolean).join(', ') }}</span>
    </div>
    <button type="button" class="gb-btn" :aria-label="`Open the board of ${tree.branch || tree.dir}`" :aria-busy="opening" @click="$emit('open')">{{ opening ? 'Opening' : 'Open' }}</button>
  </div>
</template>

<script setup lang="ts">
import type { HomeCheckout } from '@/api/home';
import LineIcon from '@/design/LineIcon.vue';
import { stateOf } from './words';

defineProps<{ tree: HomeCheckout; repo?: string; opening: boolean }>();
defineEmits<{ open: [] }>();
</script>

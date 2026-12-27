<!-- One worktree: its branch, the state of its work, and Open. -->
<template>
  <div class="gb-line">
    <div>
      <strong class="gb-mono">{{ tree.branch || 'no branch' }}</strong>
      <span class="gb-dim">{{ [repo, stateOf(tree)].filter(Boolean).join(', ') }}</span>
      <span v-if="tree.agent || tree.terminal" class="gb-agent"><LineIcon :name="tree.agent ? 'agent' : 'terminal'" :size="17" />{{ [tree.agent && `By ${tree.agent}`, tree.terminal && 'a terminal is open'].filter(Boolean).join(', ') }}</span>
    </div>
    <OpenButton :ways="waysOf({ code: true, board: true, agent: tree.terminal, forge: '' }, programs)" :label="`Open ${tree.branch || tree.dir}`" :busy="opening" @open="$emit('open', $event)" />
  </div>
</template>

<script setup lang="ts">
import type { HomeCheckout, HomePrograms } from '@/api/home';
import LineIcon from '@/design/LineIcon.vue';
import OpenButton from './OpenButton.vue';
import { waysOf, type Way } from './opening';
import { stateOf } from './words';

defineProps<{ tree: HomeCheckout; repo?: string; opening: boolean; programs: HomePrograms | null }>();
defineEmits<{ open: [way: Way] }>();
</script>

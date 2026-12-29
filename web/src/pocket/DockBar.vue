<!-- The bar at the thumb. The ring fills as today's list empties. -->
<template>
  <nav class="pk-dock" aria-label="Pocket">
    <div>
      <a href="#/" :aria-current="page === '' ? 'page' : undefined" :aria-label="`Now, ${waits.length} wait`"><span class="pk-left"><RingPart :part="most ? 1 - waits.length / most : 1" :size="36" /><b>{{ waits.length }}</b></span><span v-if="page === ''">Now</span></a>
      <a href="#/board" :aria-current="page === 'board' ? 'page' : undefined" aria-label="Board"><PkIcon name="board" :size="24" /><span v-if="page === 'board'">Board</span></a>
      <a href="#/search" :aria-current="page === 'search' ? 'page' : undefined" aria-label="Search"><PkIcon name="search" :size="24" /><span v-if="page === 'search'">Search</span></a>
    </div>
    <a :href="page === 'r' ? hrefTo('new', to) : '#/new'" class="pk-plus" aria-label="New issue"><PkIcon name="plus" :size="30" /></a>
  </nav>
</template>

<script setup lang="ts">
import { computed, watch } from 'vue';
import { draft } from './draft.ts';
import PkIcon from './PkIcon.vue';
import RingPart from './RingPart.vue';
import { hrefTo } from './route.ts';
import { waits } from './state.ts';

defineProps<{ page: string; to: string }>();
// the most that waited today
const kept = draft('most');
const today = new Date().toDateString();
const most = computed(() => (kept.value.startsWith(`${today} `) ? Number(kept.value.slice(today.length)) : 0));
watch(() => waits.value.length, (n) => n > most.value && (kept.value = `${today} ${n}`), { immediate: true });
</script>

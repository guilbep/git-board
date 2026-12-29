<!-- Your organisations: one chosen narrows the page, on Now and on the board. -->
<template>
  <div v-if="owners.length > 1" class="pk-owners" role="group" aria-label="Organisation">
    <button v-for="o in owners" :key="o.name" type="button" :aria-pressed="owner === o.name" :aria-label="o.waits ? `${o.say}, ${o.waits} wait` : o.say" @click="owner = o.name">{{ o.say }}<i v-if="o.waits && o.name" /></button>
  </div>
  <img v-else class="pk-mark" :src="'./git-board.svg'" alt="Pocket" width="30" height="30" />
</template>

<script lang="ts">
import { ref } from 'vue';

export const owner = ref(''); // '': all of them
</script>

<script setup lang="ts">
import { computed } from 'vue';
import { repos, waits } from './state.ts';

const owners = computed(() => {
  const n = new Map<string, number>();
  for (const { i } of waits.value) n.set(repos.value.get(i.repo)?.owner ?? '', (n.get(repos.value.get(i.repo)?.owner ?? '') ?? 0) + 1);
  const all = [...new Set([...repos.value.values()].map((r) => r.owner))].sort((a, b) => (n.get(b) ?? 0) - (n.get(a) ?? 0) || a.localeCompare(b));
  if (owner.value && !all.includes(owner.value)) owner.value = '';
  return [{ name: '', say: 'All', waits: waits.value.length }, ...all.map((name) => ({ name, say: name.split('/').at(-1)!, waits: n.get(name) ?? 0 }))];
});
</script>

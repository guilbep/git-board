<!-- The board: one step at a time, and a swipe moves an issue to the next. -->
<template>
  <TopBar><OwnerChips /></TopBar>
  <main class="pk-main">
    <h1 class="pk-sr">Board</h1>
    <template v-if="stepped.size">
      <div class="pk-tiles" role="group" aria-label="Steps">
        <button v-for="(l, n) in lanes" :key="n" type="button" :aria-pressed="tab === n" @click="tab = n"><span><PkIcon :name="LANE_ICONS[n]!" />{{ l.length }}</span>{{ LANES[n] }}</button>
      </div>
      <IssueRows v-if="lanes[tab]!.length" :key="`${tab} ${owner}`" :name="`board ${tab}`" :list="lanes[tab]!" board />
      <p v-else class="pk-none">Nothing here</p>
      <p v-if="tab === 3" class="gb-dim">What was closed in the last two weeks.</p>
    </template>
    <div v-else-if="whole" class="gb-empty"><strong>No steps yet</strong><p class="gb-dim">A step is a label, such as status:in-progress. git-board writes them for you. Or give an issue its first step here: hold it, and choose.</p></div>
  </main>
</template>

<script lang="ts">
import { ref } from 'vue';

const tab = ref(1); // kept while an issue is open
</script>

<script setup lang="ts">
import { computed } from 'vue';
import { LANE_ICONS } from './acts.ts';
import IssueRows from './IssueRows.vue';
import { LANES, isStep, laneOf } from './now.ts';
import OwnerChips, { owner } from './OwnerChips.vue';
import PkIcon from './PkIcon.vue';
import { here, latest, repos, whole } from './state.ts';
import TopBar from './TopBar.vue';
import type { Issue } from './types.ts';

// the repositories that use steps: in another one, every open issue would be to do
const stepped = computed(() => new Set(here.value.filter((i) => i.labels.some(isStep)).map((i) => i.repo)));
const lanes = computed(() => {
  const by: Issue[][] = [[], [], [], []];
  const since = new Date(Date.now() - 14 * 86_400_000).toISOString();
  for (const i of here.value) {
    if (!stepped.value.has(i.repo) || (owner.value && repos.value.get(i.repo)?.owner !== owner.value) || (!i.open && i.updated < since)) continue;
    by[laneOf(i)]!.push(i);
  }
  return by.map((l) => l.sort(latest));
});
</script>

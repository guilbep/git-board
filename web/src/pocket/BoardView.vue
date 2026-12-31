<!-- The board: one step at a time, and a swipe moves an issue to the next. -->
<template>
  <TopBar><FilterButton /><OwnerChips /></TopBar>
  <main class="pk-main">
    <h1 class="pk-sr">Board</h1>
    <FilterChips />
    <template v-if="stepped.size">
      <div class="pk-tiles" role="group" aria-label="Steps">
        <button v-for="(l, n) in lanes" :key="n" type="button" :aria-pressed="tab === n" @click="tab = n"><span><PkIcon :name="LANE_ICONS[n]!" />{{ l.length }}</span>{{ LANES[n] }}</button>
      </div>
      <IssueRows v-if="lanes[tab]!.length" :key="`${tab} ${JSON.stringify(filter)}`" :name="`board ${tab}`" :list="lanes[tab]!" board />
      <p v-else class="pk-none">Nothing here</p>
      <p v-if="tab === 3" class="gb-dim">What was closed in the last two weeks.</p>
    </template>
    <section v-else-if="whole" aria-labelledby="pk-pick">
      <h2 id="pk-pick" class="pk-h">{{ pick.length ? 'What do you do first?' : 'Nothing is open here' }}</h2>
      <ul class="pk-repos"><li v-for="i in pick" :key="i.key" class="pk-repo"><a :href="hrefOf(i)"><RepoIcon :repo="repos.get(i.repo)!" /><span><b>{{ i.title }}</b><small>{{ i.repo.split('/').at(-1) }}{{ sayNumber(i.number) }}</small></span></a><button type="button" class="gb-btn" :aria-label="`Start ${i.title}`" @click="toStep(i, 1)"><PkIcon name="play" :size="18" />Start</button></li></ul>
      <p v-if="pick.length" class="gb-dim">It goes to Doing, with the label status:in-progress.</p>
    </section>
  </main>
</template>

<script lang="ts">
import { ref } from 'vue';

const tab = ref(1); // kept while an issue is open
</script>

<script setup lang="ts">
import { computed } from 'vue';
import { LANE_ICONS, toStep } from './acts.ts';
import FilterButton from './FilterButton.vue';
import FilterChips from './FilterChips.vue';
import { filter, fits, ownerOf } from './filtering.ts';
import IssueRows from './IssueRows.vue';
import { LANES, isStep, laneOf } from './now.ts';
import OwnerChips from './OwnerChips.vue';
import PkIcon from './PkIcon.vue';
import RepoIcon from './RepoIcon.vue';
import { hrefOf } from './route.ts';
import { here, latest, repos, whole, yours } from './state.ts';
import TopBar from './TopBar.vue';
import { sayNumber, type Issue } from './types.ts';

// the repositories that use steps: in another one, every open issue would be to do
const inPlace = (i: Issue) => (filter.repo ? i.repo === filter.repo : !filter.owner || ownerOf(i.repo) === filter.owner);
const stepped = computed(() => new Set(here.value.filter((i) => i.labels.some(isStep) && inPlace(i)).map((i) => i.repo)));
// a board with no step yet: yours, then the latest
const pick = computed(() => [...new Map([...yours.value, ...here.value.filter((i) => i.open).sort(latest)].filter((i) => !i.pull && fits(i)).map((i) => [i.key, i])).values()].slice(0, 8));
const lanes = computed(() => {
  const by: Issue[][] = [[], [], [], []];
  const since = new Date(Date.now() - 14 * 86_400_000).toISOString();
  for (const i of here.value) {
    if (!stepped.value.has(i.repo) || !fits(i) || (!i.open && i.updated < since)) continue;
    by[laneOf(i)]!.push(i);
  }
  return by.map((l) => l.sort(latest));
});
</script>

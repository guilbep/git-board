<!-- What waits for you, by what there is to do. Then what is yours and waits
     for nobody. -->
<template>
  <TopBar><OwnerChips /></TopBar>
  <main class="pk-main">
    <h1 class="pk-sr">Now</h1>
    <div class="pk-tiles" role="group" aria-label="What to do">
      <button v-for="t in tiles" :key="t.word" type="button" :aria-pressed="only === t.word" @click="only = only === t.word ? '' : t.word"><span><PkIcon :name="t.icon" />{{ t.n }}</span>{{ t.word }}</button>
    </div>
    <p v-if="empty" class="gb-note" data-needs><strong>GitHub shows no repository yet.</strong> Choose which ones this page may see, for one account or organisation at a time. <span class="pk-acts"><a class="gb-btn" data-tone="needs" :href="CHOOSE">Choose repositories</a></span></p>
    <p v-if="todo.length && !tried" class="pk-hint"><span aria-hidden="true"><PkIcon name="back" :size="18" /><PkIcon name="next" :size="18" /></span>Swipe a row, or hold it</p>
    <IssueRows v-if="todo.length" :key="only" :name="`now ${only}`" :list="todo" />
    <div v-else-if="updated && whole && !empty" class="pk-clear" role="status"><span><PkIcon name="check" :size="52" /></span><b>{{ only ? `Nothing to ${only.toLowerCase()}` : 'All clear' }}</b></div>
    <div v-if="!updated && logins.length" class="pk-first">
      <p role="status"><RingPart :part="read" :size="28" />{{ busy || 'Your issues are on their way' }}</p>
      <i v-for="n in todo.length ? 0 : 5" :key="n" aria-hidden="true"></i>
    </div>
    <template v-if="!only">
      <section v-if="going.length" aria-labelledby="pk-going"><h2 id="pk-going" class="pk-h">Under way</h2><IssueRows :list="going" :first="10" /></section>
      <section v-if="put.length" aria-label="Later"><button type="button" class="pk-h pk-fold" :aria-expanded="unfolded" @click="unfolded = !unfolded"><PkIcon name="clock" :size="18" />{{ put.length }} later</button><IssueRows v-if="unfolded" :list="put" /></section>
    </template>
  </main>
</template>

<script lang="ts">
import { ref } from 'vue';

// kept while an issue is open
const only = ref('');
const unfolded = ref(false);
</script>

<script setup lang="ts">
import { computed } from 'vue';
import IssueRows from './IssueRows.vue';
import type { Kind } from './now.ts';
import { CHOOSE, chooses } from './oauth.ts';
import OwnerChips, { owner } from './OwnerChips.vue';
import PkIcon, { type PkIconName } from './PkIcon.vue';
import RingPart from './RingPart.vue';
import { tried } from './hint.ts';
import { busy, logins, repos, updated, whole, yourList } from './state.ts';
import TopBar from './TopBar.vue';

// the first reading, as far as it is: “Reading 3 of 42”
const read = computed(() => {
  const [n, of] = busy.value.match(/\d+/g) ?? [];
  return of ? Number(n) / Number(of) : 0;
});
const empty = computed(() => updated.value && logins.value.some((l) => chooses(l) && ![...repos.value.values()].some((r) => r.login === l.login)));
const here = computed(() => yourList.value.filter(({ i }) => !owner.value || repos.value.get(i.repo)?.owner === owner.value));
const VERBS: { word: string; icon: PkIconName; kinds: (Kind | 'later')[] }[] = [
  { word: 'Read', icon: 'eye', kinds: ['read'] }, { word: 'Merge', icon: 'branch', kinds: ['merge', 'repair'] },
  { word: 'Answer', icon: 'chat', kinds: ['answer'] }, { word: 'Do', icon: 'play', kinds: ['do'] },
];
const of = (kinds: (Kind | 'later')[]) => here.value.filter((x) => kinds.includes(x.kind)).map((x) => x.i);
const tiles = computed(() => VERBS.map((v) => ({ ...v, n: of(v.kinds).length })));
const todo = computed(() => of(only.value ? VERBS.find((v) => v.word === only.value)!.kinds : VERBS.flatMap((v) => v.kinds)));
const going = computed(() => of(['going']));
const put = computed(() => of(['later']));
</script>

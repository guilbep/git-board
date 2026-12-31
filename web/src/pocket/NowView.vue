<!-- What waits for you, by what there is to do. Then what is yours and waits
     for nobody. -->
<template>
  <TopBar><FilterButton /><OwnerChips /></TopBar>
  <main class="pk-main">
    <h1 class="pk-sr">Now</h1>
    <PinStrip />
    <FilterChips />
    <div class="pk-tiles" role="group" aria-label="What to do">
      <button v-for="t in tiles" :key="t.word" type="button" :aria-pressed="only === t.word" @click="only = only === t.word ? '' : t.word"><span><PkIcon :name="t.icon" />{{ t.n }}</span>{{ t.word }}</button>
    </div>
    <p v-if="empty" class="gb-note" data-needs><strong>GitHub shows no repository yet.</strong> Choose which ones this page may see, for one account or organisation at a time. <span class="pk-acts"><a class="gb-btn" data-tone="needs" :href="CHOOSE">Choose repositories</a></span></p>
    <p v-if="todo.length && !tried" class="pk-hint"><span aria-hidden="true"><PkIcon name="back" :size="18" /><PkIcon name="next" :size="18" /></span>Swipe a row, or hold it</p>
    <template v-if="group && todo.length"><section v-for="g in grouped" :key="g.repo" :aria-label="g.name"><h2 class="pk-h pk-of"><a :href="hrefTo('r', g.repo)"><RepoIcon v-if="repos.get(g.repo)" :repo="repos.get(g.repo)!" />{{ g.name }}</a> <span>{{ g.list.length }}</span></h2><IssueRows :name="`now ${only} ${g.repo}`" :list="g.list" /></section></template>
    <IssueRows v-else-if="todo.length" :key="only" :name="`now ${only}`" :list="todo" />
    <div v-else-if="updated && whole && !empty" class="pk-clear" role="status"><span><PkIcon name="check" :size="52" /></span><b>{{ only ? `Nothing to ${only.toLowerCase()}` : 'All clear' }}</b></div>
    <div v-if="!updated && logins.length" class="pk-first">
      <p role="status"><RingPart :part="readPart" :size="28" />{{ busy || 'Your issues are on their way' }}</p>
      <i v-for="n in todo.length ? 0 : 5" :key="n" aria-hidden="true"></i>
    </div>
    <template v-if="!only">
      <section v-if="fresh.length" aria-labelledby="pk-news"><h2 id="pk-news" class="pk-h">New for you <span>{{ fresh.length }}</span><button type="button" class="pk-round" aria-label="Mark all as read" @click="lookAll"><PkIcon name="check" /></button></h2><IssueRows :list="fresh" :first="10" /></section>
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
import FilterButton from './FilterButton.vue';
import FilterChips from './FilterChips.vue';
import { fits, group } from './filtering.ts';
import IssueRows from './IssueRows.vue';
import type { Kind } from './now.ts';
import { CHOOSE, chooses } from './oauth.ts';
import OwnerChips from './OwnerChips.vue';
import PinStrip from './PinStrip.vue';
import PkIcon, { type PkIconName } from './PkIcon.vue';
import RepoIcon from './RepoIcon.vue';
import RingPart from './RingPart.vue';
import { hrefTo } from './route.ts';
import { tried } from './hint.ts';
import { busy, logins, lookAll, news, readPart, repos, updated, whole, yourList } from './state.ts';
import TopBar from './TopBar.vue';
import { by } from './words.ts';

const empty = computed(() => updated.value && logins.value.some((l) => chooses(l) && ![...repos.value.values()].some((r) => r.login === l.login)));
const here = computed(() => yourList.value.filter(({ i }) => fits(i)));
const VERBS: { word: string; icon: PkIconName; kinds: (Kind | 'later')[] }[] = [
  { word: 'Read', icon: 'eye', kinds: ['read'] }, { word: 'Merge', icon: 'branch', kinds: ['merge', 'repair'] },
  { word: 'Answer', icon: 'chat', kinds: ['answer'] }, { word: 'Do', icon: 'play', kinds: ['do'] },
];
const of = (kinds: (Kind | 'later')[]) => here.value.filter((x) => kinds.includes(x.kind)).map((x) => x.i);
const tiles = computed(() => VERBS.map((v) => ({ ...v, n: of(v.kinds).length })));
const todo = computed(() => of(only.value ? VERBS.find((v) => v.word === only.value)!.kinds : VERBS.flatMap((v) => v.kinds)));
const fresh = computed(() => news.value.filter(fits));
const going = computed(() => of(['going']).filter((i) => !fresh.value.includes(i)));
const grouped = computed(() => [...by(todo.value, (i) => i.repo)].map(([repo, list]) => ({ repo, name: repo.split('/').at(-1)!, list })));
const put = computed(() => of(['later']));
</script>

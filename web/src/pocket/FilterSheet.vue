<!-- The filter: a repository, labels, people, each with how many are left. -->
<template>
  <SheetBox say="Filter" @close="sheetOpen = false">
    <div class="pk-sheet-top"><b class="pk-sheet-title" role="status">{{ all.left }} {{ all.left === 1 ? 'issue' : 'issues' }}</b><button v-if="isOn" type="button" class="gb-btn" @click="clear">Clear</button></div>
    <label class="pk-field"><PkIcon name="search" /><input v-model="typed" type="search" placeholder="Label, person, repository" aria-label="Find a label, a person or a repository" autocomplete="off" autocapitalize="off" /></label>
    <section v-for="g in groups" :key="g.say" :aria-label="g.say">
      <h2 class="pk-h"><PkIcon :name="g.icon" :size="18" />{{ g.say }}</h2>
      <div class="pk-owners pk-wrap"><button v-for="c in g.list" :key="c.name" type="button" :aria-pressed="g.on(c.name)" @click="g.turn(c.name)"><i v-if="c.color" class="pk-dot" :style="{ background: `#${c.color}` }" />{{ g.say === 'Repository' ? c.name.split('/').at(-1) : c.name }} <small>{{ c.left }}</small></button></div>
    </section>
    <p v-if="!groups.length" class="gb-dim">Nothing has that name here.</p>
    <div class="pk-two">
      <button v-if="page === ''" type="button" class="gb-btn pk-big" :aria-pressed="!!group" @click="group = group ? '' : 'yes'"><PkIcon :name="group ? 'check' : 'files'" />By repository</button>
      <button v-if="isOn" type="button" class="gb-btn pk-big" @click="keep"><PkIcon name="pin" />{{ isSaved ? 'Take off Now' : 'Keep on Now' }}</button>
    </div>
  </SheetBox>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue';
import { choices, type Choice } from './filter.ts';
import { clear, filter, group, isOn, isSaved, keep, ownerOf, sheetOpen, turn } from './filtering.ts';
import PkIcon, { type PkIconName } from './PkIcon.vue';
import SheetBox from './SheetBox.vue';
import { here, yourList } from './state.ts';

const props = defineProps<{ page: string; repo: string }>(); // repo: the page of one
const typed = ref('');
const list = computed(() => (props.page === '' ? yourList.value.map((x) => x.i) : here.value.filter((i) => i.open && (!props.repo || i.repo === props.repo))));
const all = computed(() => choices(list.value, props.repo ? { ...filter, repo: props.repo } : filter, ownerOf));
const found = (l: Choice[]) => l.filter((c) => c.name.toLowerCase().includes(typed.value.trim().toLowerCase())).slice(0, 12);
const groups = computed(() => ([
  { say: 'Repository', icon: 'files', list: props.repo ? [] : found(all.value.repos), on: (n: string) => filter.repo === n, turn: (n: string) => void (filter.repo = filter.repo === n ? '' : n) },
  { say: 'Label', icon: 'tag', list: found(all.value.labels), on: (n: string) => filter.labels.includes(n), turn: (n: string) => turn('labels', n) },
  { say: 'Person', icon: 'person', list: found(all.value.people), on: (n: string) => filter.people.includes(n), turn: (n: string) => turn('people', n) },
] satisfies { say: string; icon: PkIconName; list: Choice[]; on: (n: string) => boolean; turn: (n: string) => void }[]).filter((g) => g.list.length));
</script>

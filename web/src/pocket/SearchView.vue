<!-- Search, at the thumb. With nothing written, every repository. -->
<template>
  <TopBar><b class="pk-here">Search</b></TopBar>
  <main class="pk-main pk-search">
    <h1 class="pk-sr">Search</h1>
    <section v-if="typed.trim() || on.size" aria-label="Found">
      <p class="pk-sr" role="status">{{ found.length }} {{ found.length === 1 ? 'issue' : 'issues' }} on this phone</p>
      <IssueRows v-if="found.length" name="search" :list="found" />
      <p v-else-if="whole" class="pk-none">Not on this phone</p>
      <button v-if="typed.trim() && found.length < 4" type="button" class="gb-btn pk-big" data-tone="main" @click="make"><PkIcon name="plus" />New issue: “{{ typed.trim() }}”</button>
    </section>
    <section v-for="o in owners" v-else :key="o.name">
      <h2 class="pk-h">{{ o.name }} <span>{{ o.open }} open</span></h2>
      <ul class="pk-repos">
        <li v-for="r in unfolded.has(o.name) ? o.repos : o.repos.slice(0, 5)" :key="r.full"><a :href="hrefTo('r', r.full)"><b>{{ r.name }}</b><span v-if="r.error">{{ r.error }}</span><i v-else>{{ r.open || '' }}</i></a></li>
      </ul>
      <button v-if="o.repos.length > 5 && !unfolded.has(o.name)" type="button" class="gb-btn pk-more" @click="unfolded.add(o.name)">Show all {{ o.repos.length }}</button>
    </section>
  </main>
  <div class="pk-find">
    <div class="pk-owners" role="group" aria-label="Narrow it"><button v-for="w in WORDS" :key="w.say" type="button" :aria-pressed="on.has(w.say)" @click="on.delete(w.say) || on.add(w.say)"><PkIcon :name="w.icon" :size="18" />{{ w.say }}</button></div>
    <label class="pk-field"><PkIcon name="search" /><input v-model="typed" type="search" placeholder="Search" aria-label="Search every issue here" autocomplete="off" enterkeyhint="search" /></label>
  </div>
</template>

<script lang="ts">
import { reactive, ref } from 'vue';

// kept while an issue is open: back shows the same search
const typed = ref('');
const on = reactive(new Set<string>());
</script>

<script setup lang="ts">
import { computed, onUnmounted, watch } from 'vue';
import { draft } from './draft.ts';
import IssueRows from './IssueRows.vue';
import PkIcon, { type PkIconName } from './PkIcon.vue';
import { go, hrefTo } from './route.ts';
import { here, issues, latest, repos, waits, whole } from './state.ts';
import TopBar from './TopBar.vue';
import type { Issue } from './types.ts';

const unfolded = reactive(new Set<string>());
const waiting = computed(() => new Set(waits.value.map((x) => x.i.key)));
const WORDS: { say: string; icon: PkIconName; is: (i: Issue) => boolean }[] = [
  { say: 'Waits', icon: 'inbox', is: (i) => waiting.value.has(i.key) },
  { say: 'Open', icon: 'list', is: (i) => i.open },
  { say: 'Pull requests', icon: 'branch', is: (i) => i.pull },
  { say: 'Agents', icon: 'agent', is: (i) => i.author.endsWith('[bot]') },
];
// each word is somewhere in it: its title, its place, its labels, its people,
// its text. Made once for each issue, ahead of the first letter
const texts = new WeakMap<Issue, string>();
function textOf(i: Issue): string {
  let t = texts.get(i);
  if (t === undefined) texts.set(i, (t = `${i.title} ${i.key} ${i.author} ${i.assignees.join(' ')} ${i.labels.map((l) => l.name).join(' ')} ${i.html.replace(/<[^>]*>/g, ' ')}`.toLowerCase()));
  return t;
}
let ahead = 0;
function prepare(from: number): void {
  const until = performance.now() + 8;
  while (from < here.value.length && performance.now() < until) textOf(here.value[from++]!);
  if (from < here.value.length) ahead = window.setTimeout(() => prepare(from), 8);
}
watch(whole, (yes) => yes && prepare(0), { immediate: true });
onUnmounted(() => clearTimeout(ahead));
const found = computed(() => {
  const words = typed.value.toLowerCase().split(/\s+/).filter(Boolean);
  const wants = WORDS.filter((w) => on.has(w.say));
  return here.value.filter((i) => {
    if (!wants.every((w) => w.is(i))) return false;
    if (!words.length) return true;
    const text = textOf(i);
    return words.every((w) => text.includes(w));
  }).sort((a, b) => Number(b.open) - Number(a.open) || latest(a, b));
});
const title = draft('title');
function make() {
  title.value = typed.value.trim();
  go('#/new');
}
const owners = computed(() => {
  const open = new Map<string, number>();
  for (const i of issues.value.values()) if (i.open && !i.pull) open.set(i.repo, (open.get(i.repo) ?? 0) + 1);
  const by = new Map<string, { name: string; full: string; error?: string | undefined; open: number }[]>();
  for (const r of repos.value.values()) by.set(r.owner, [...(by.get(r.owner) ?? []), { name: r.name, full: r.full, error: r.error, open: open.get(r.full) ?? 0 }]);
  return [...by].map(([name, rs]) => ({ name, repos: rs.sort((a, b) => b.open - a.open || a.name.localeCompare(b.name)), open: rs.reduce((n, r) => n + r.open, 0) })).sort((a, b) => b.open - a.open || a.name.localeCompare(b.name));
});
</script>

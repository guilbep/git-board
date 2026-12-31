<!-- Search, at the thumb. With nothing written, every repository. -->
<template>
  <TopBar><b v-if="looking" class="pk-here">Search</b><div v-else class="pk-owners" role="group" aria-label="Show the repositories"><button type="button" :aria-pressed="!shelves" @click="shelves = ''">By owner</button><button type="button" :aria-pressed="!!shelves" @click="shelves = 'yes'">By kind</button></div></TopBar>
  <main class="pk-main pk-search">
    <h1 class="pk-sr">Search</h1>
    <section v-if="places.length" aria-label="Repositories"><ul class="pk-repos"><RepoRow v-for="r in places" :key="r.full" :repo="r" owner /></ul></section>
    <section v-if="looking" aria-label="Found">
      <p class="pk-sr" role="status">{{ found.length }} {{ found.length === 1 ? 'issue' : 'issues' }} on this phone</p>
      <IssueRows v-if="found.length" name="search" :list="found" />
      <p v-else-if="whole" class="pk-none">Not on this phone</p>
      <button v-if="typed.trim() && found.length < 4" type="button" class="gb-btn pk-big" data-tone="main" @click="make"><PkIcon name="plus" />New issue: “{{ typed.trim() }}”</button>
    </section>
    <section v-for="o in owners" v-else :key="o.name">
      <h2 class="pk-h">{{ o.name }} <span>{{ o.open }} open</span></h2>
      <ul class="pk-repos">
        <RepoRow v-for="r in unfolded.has(o.name) ? o.repos : o.repos.slice(0, 5)" :key="r.full" :repo="r" :owner="!!shelves" />
      </ul>
      <button v-if="o.repos.length > 5 && !unfolded.has(o.name)" type="button" class="gb-btn pk-more" @click="unfolded.add(o.name)">Show all {{ o.repos.length }}</button>
    </section>
    <section v-if="!looking && hid.length" aria-label="Hidden"><button type="button" class="pk-h pk-fold" :aria-expanded="unfolded.has('')" @click="unfolded.delete('') || unfolded.add('')"><PkIcon name="cut-eye" :size="18" />{{ hid.length }} hidden</button>
      <ul v-if="unfolded.has('')" class="pk-repos"><li v-for="r in hid" :key="r.full" class="pk-repo"><a :href="hrefTo('r', r.full)"><RepoIcon :repo="r" /><span><b>{{ r.name }}</b><small>{{ r.owner }}</small></span></a><button type="button" class="gb-btn" :aria-label="`Show ${r.name}`" @click="hide(r.full)">Show it</button></li></ul></section>
  </main>
  <div class="pk-find">
    <FilterChips />
    <div class="pk-owners" role="group" aria-label="Narrow it"><FilterButton /><button v-for="w in WORDS" :key="w.say" type="button" :aria-pressed="on.has(w.say)" @click="on.delete(w.say) || on.add(w.say)"><PkIcon :name="w.icon" :size="18" />{{ w.say }}</button></div>
    <label class="pk-field"><PkIcon name="search" /><input v-model="typed" type="search" placeholder="Issue or repository" aria-label="Search every issue here" autocomplete="off" enterkeyhint="search" /></label>
  </div>
</template>

<script lang="ts">
import { reactive, ref } from 'vue';
import { draft } from './draft.ts';

// kept while an issue is open: back shows the same search
const typed = ref('');
const on = reactive(new Set<string>());
const shelves = draft('shelves'); // the repositories by kind, as home has them
</script>

<script setup lang="ts">
import { computed, onUnmounted, watch } from 'vue';
import FilterButton from './FilterButton.vue';
import FilterChips from './FilterChips.vue';
import { fits, isOn } from './filtering.ts';
import IssueRows from './IssueRows.vue';
import { kindOf, kinds } from './kind.ts';
import PkIcon, { type PkIconName } from './PkIcon.vue';
import RepoIcon from './RepoIcon.vue';
import RepoRow from './RepoRow.vue';
import { go, hrefTo } from './route.ts';
import { counts, here, hidden, hide, latest, repos, waits, whole } from './state.ts';
import TopBar from './TopBar.vue';
import type { Issue, Repo } from './types.ts';
import { by } from './words.ts';

const looking = computed(() => !!typed.value.trim() || on.size > 0 || isOn.value);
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
    if ((isOn.value && !fits(i)) || !wants.every((w) => w.is(i))) return false;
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
const visible = computed(() => [...repos.value.values()].filter((r) => !hidden.value.includes(r.full)));
const hid = computed(() => hidden.value.flatMap((h) => repos.value.get(h) ?? []));
const openIn = (r: Repo) => counts.value.get(r.full)?.open ?? 0;
const most = (a: Repo, b: Repo) => openIn(b) - openIn(a) || a.name.localeCompare(b.name);
// the repositories that have every word, those that begin with it first
const places = computed(() => {
  const words = typed.value.toLowerCase().split(/\s+/).filter(Boolean);
  if (!words.length || on.size || isOn.value) return [];
  const first = (r: Repo) => Number(r.name.toLowerCase().startsWith(words[0]!));
  return visible.value.filter((r) => {
    const kind = kindOf(r.name, r.about);
    const text = `${r.full} ${r.about?.text} ${r.about?.language} ${r.about?.topics?.join(' ')} ${kind && kinds[kind]}`.toLowerCase();
    return words.every((w) => text.includes(w));
  }).sort((a, b) => first(b) - first(a) || most(a, b)).slice(0, 5);
});
const owners = computed(() => {
  const groups = by(visible.value, (r) => {
    const kind = kindOf(r.name, r.about);
    return !shelves.value ? r.owner : kind ? kinds[kind] : 'Others';
  });
  return [...groups].map(([name, rs]) => ({ name, repos: rs.sort(most), open: rs.reduce((n, r) => n + openIn(r), 0) })).sort((a, b) => b.open - a.open || a.name.localeCompare(b.name));
});
</script>

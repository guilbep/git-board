<!-- What is yours, then every organisation with its repositories. -->
<template>
  <h1 class="gb-h1">Your issues</h1>
  <label class="gb-search"><LineIcon name="search" /><input v-model="typed" type="search" placeholder="Search every issue here" aria-label="Search every issue here" autocomplete="off" /></label>

  <section v-if="typed.trim()" aria-label="Found">
    <p class="gb-dim" role="status">{{ found.length }} {{ found.length === 1 ? 'issue' : 'issues' }} on this phone</p>
    <IssueRows :list="found" place />
  </section>
  <template v-else>
    <p v-if="empty" class="gb-note" data-needs><strong>GitHub shows no repository yet.</strong> Choose which ones this page may see, for one account or organisation at a time. <span class="pk-acts"><a class="gb-btn" data-tone="needs" :href="CHOOSE">Choose repositories</a></span></p>
    <section>
      <h2 class="gb-h2">For you <span class="gb-dim pk-count">{{ yours.length }}</span></h2>
      <IssueRows v-if="yours.length" :list="yours.slice(0, all ? undefined : 5)" place />
      <p v-else class="gb-dim">{{ updated ? 'Nothing open is assigned to you or opened by you.' : 'Your issues are on their way.' }}</p>
      <button v-if="yours.length > 5 && !all" type="button" class="gb-btn pk-more" @click="all = true">Show all {{ yours.length }}</button>
    </section>
    <section v-for="o in owners" :key="o.name">
      <h2 class="gb-h2">{{ o.name }} <span class="gb-dim pk-count">{{ o.open }} open</span></h2>
      <ul class="pk-rows">
        <li v-for="r in unfolded.has(o.name) ? o.repos : o.repos.slice(0, 5)" :key="r.full">
          <a class="gb-row pk-repo" :href="hrefTo('r', r.full)"><div><b>{{ r.name }}</b><span v-if="r.error" class="gb-dim">{{ r.error }}</span></div><span class="gb-dim">{{ r.open ? `${r.open} open` : 'none open' }}</span></a>
        </li>
      </ul>
      <button v-if="o.repos.length > 5 && !unfolded.has(o.name)" type="button" class="gb-btn pk-more" @click="unfolded.add(o.name)">Show all {{ o.repos.length }}</button>
    </section>
  </template>
</template>

<script setup lang="ts">
import { computed, reactive, ref } from 'vue';
import LineIcon from '@/design/LineIcon.vue';
import IssueRows from './IssueRows.vue';
import { CHOOSE, chooses } from './oauth.ts';
import { hrefTo } from './route.ts';
import { issues, latest, logins, repos, updated, yours } from './state.ts';

const typed = ref('');
const all = ref(false);
const empty = computed(() => updated.value && logins.value.some((l) => chooses(l) && ![...repos.value.values()].some((r) => r.login === l.login)));
const unfolded = reactive(new Set<string>());
// each word is somewhere in it: its title, its place, its labels, its people, its text
const found = computed(() => {
  const words = typed.value.toLowerCase().split(/\s+/).filter(Boolean);
  return [...issues.value.values()].filter((i) => {
    const text = `${i.title} ${i.key} ${i.author} ${i.assignees.join(' ')} ${i.labels.map((l) => l.name).join(' ')} ${i.html.replace(/<[^>]*>/g, ' ')}`.toLowerCase();
    return words.every((w) => text.includes(w));
  }).sort((a, b) => Number(b.open) - Number(a.open) || latest(a, b));
});
const owners = computed(() => {
  const open = new Map<string, number>();
  for (const i of issues.value.values()) if (i.open && !i.pull) open.set(i.repo, (open.get(i.repo) ?? 0) + 1);
  const by = new Map<string, { name: string; full: string; error?: string | undefined; open: number }[]>();
  for (const r of repos.value.values()) by.set(r.owner, [...(by.get(r.owner) ?? []), { name: r.name, full: r.full, error: r.error, open: open.get(r.full) ?? 0 }]);
  return [...by].map(([name, rs]) => ({ name, repos: rs.sort((a, b) => b.open - a.open || a.name.localeCompare(b.name)), open: rs.reduce((n, r) => n + r.open, 0) })).sort((a, b) => b.open - a.open || a.name.localeCompare(b.name));
});
</script>

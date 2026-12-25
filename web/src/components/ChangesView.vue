<!-- The Review's changes (version 1's CycleReview): the files
     the issue's branch changed since it left its base, or one commit's,
     grouped To review, Large and Generated, beside the diff of the file
     picked. The list is read on a click on Show the changes (or at once
     for a commit or a line comment, which are clicks already); a file's
     diff only on its click. -->
<template>
  <div class="gb-ch" role="group" :aria-label="commit ? `The changes of ${short(commit)}` : 'The changes'">
    <p v-if="!asked" class="gb-hint">The files the branch changed, and their diffs. <button type="button" class="epfl-btn epfl-btn-secondary epfl-btn-sm" @click="asked = true">Show the changes</button></p>
    <label v-if="asked && picks" class="gb-ch-pick">Show
      <select v-model="range" class="epfl-input" aria-label="Which changes">
        <option value="">All the changes</option>
        <optgroup v-if="picks.since.length" label="Since a review">
          <option v-for="r in picks.since" :key="r.key" :value="r.key" :disabled="r.none">{{ r.label }}</option>
        </optgroup>
        <optgroup v-if="picks.commits.length" label="One commit">
          <option v-for="r in picks.commits" :key="r.key" :value="r.key">{{ r.label }}</option>
        </optgroup>
      </select>
    </label>
    <p v-if="asked && error" class="gb-hint" role="alert"><b>The changes did not load.</b> {{ error }}</p>
    <p v-else-if="asked && !changes" class="gb-hint" role="status">Reading the changes…</p>
    <template v-else-if="changes">
      <p class="gb-ch-bar" data-testid="changes-bar">
        <template v-if="changes.since">Since <code>{{ short(changes.since) }}</code>, which the review read</template>
        <template v-else-if="changes.commit"><code>{{ short(changes.commit) }}</code> alone</template>
        <template v-else><code>{{ changes.branch }}</code> since it left {{ changes.base_name }} at <code>{{ short(changes.base) }}</code></template>:
        {{ changes.files.length }} file{{ changes.files.length === 1 ? '' : 's' }},
        <span class="gb-df-add">+{{ sum[0] }}</span> <span class="gb-df-del">−{{ sum[1] }}</span>
      </p>
      <!-- the comments on files these changes do not touch any more -->
      <LineThread v-for="t in elsewhere" :key="t.thread.root.id" :thread="t.thread" :where="t.where" :say="say" />
      <p v-if="!changes.files.length" class="gb-hint">No changes.</p>
      <div v-else class="gb-ch-grid">
        <nav class="gb-ch-files" :aria-label="one ? `The files of ${short(one)}` : 'The files'">
          <template v-for="g in grouped" :key="g.key">
            <p class="gb-ch-group">{{ g.title }} <span class="gb-hint">{{ g.files.length }}</span></p>
            <button
              v-for="f in g.files"
              :key="f.path"
              type="button"
              class="gb-ch-file"
              :aria-current="open === f.path ? 'true' : undefined"
              @click="open = open === f.path ? '' : f.path"
            >
              <span class="gb-mono gb-ch-path">{{ f.path }}</span>
              <span class="gb-ch-stat"><span v-if="openIn(f.path)" class="gb-tag">{{ openIn(f.path) }} open</span> <span class="gb-df-add">+{{ f.added }}</span> <span class="gb-df-del">−{{ f.deleted }}</span></span>
            </button>
          </template>
        </nav>
        <DiffFile v-if="shown" :id="id" :file="shown" :commit="one" :since="since" :line="shown.path === focus?.path ? focus.line : undefined" :at="one ?? changes.head" :threads="all.filter((t) => t.path === shown!.path)" :say="say" />
        <p v-else class="gb-hint gb-ch-pick">Pick a file to read its diff.</p>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { getBranchChanges, message } from '@/api';
import { groups, total, type Changes } from '@/diff';
import { short } from '@/cycleact';
import { placed, threadsOf, type Say, type ranges } from '@/review';
import type { IssueEvent } from '@/api/types';
import type { CycleThread } from '@/api/cycletypes';
import DiffFile from '@/components/DiffFile.vue';
import LineThread from '@/components/LineThread.vue';

const props = defineProps<{
  id: string;
  commit?: string | undefined; // one commit of the branch, none for the whole branch
  focus?: { path: string; line: string } | null | undefined; // a line comment's file and line, opened at once
  events?: IssueEvent[] | undefined; // the issue's: its line comments
  threads?: CycleThread[] | undefined; // where each line is now
  picks?: ReturnType<typeof ranges> | undefined; // the ranges to choose from
  say?: Say | undefined; // writes a comment: none, and the changes are read only
}>();

const range = ref('');
const one = computed(() => props.commit ?? (range.value.startsWith('commit:') ? range.value.slice(7) : undefined));
const since = computed(() => (range.value.startsWith('since:') ? range.value.slice(6) : undefined));
const changes = ref<Changes | null>(null);
const error = ref('');
const open = ref(''); // the file shown: none until a click
// no request before a click: a commit and a line comment come from one
const asked = ref(!!props.commit || !!props.focus);
async function load() {
  if (!asked.value) return;
  const [id, commit, from] = [props.id, one.value, since.value];
  changes.value = null;
  error.value = '';
  try {
    const c = await getBranchChanges(id, commit, from);
    if (id === props.id && commit === one.value && from === since.value) changes.value = c;
  } catch (e) {
    if (commit === one.value && from === since.value) error.value = message(e);
  }
}
watch([() => props.id, one, since, asked], load, { immediate: true });
watch(
  () => props.focus,
  (f) => {
    if (!f) return;
    range.value = ''; // the line is in the whole branch, not always in a part
    open.value = f.path;
    asked.value = true;
  },
  { immediate: true },
);

const grouped = computed(() => groups(changes.value?.files ?? []));
const sum = computed(() => total(changes.value?.files ?? []));
// the review's threads, each where this view has its line
const all = computed(() => placed(threadsOf(props.events ?? []), props.threads ?? [], one.value));
const elsewhere = computed(() => all.value.filter((t) => !changes.value?.files.some((f) => f.path === t.path)));
const openIn = (path: string) => all.value.filter((t) => t.path === path && !t.thread.resolved).length;
const shown = computed(() => changes.value?.files.find((f) => f.path === open.value) ?? null);
</script>

<style scoped>
.gb-ch-pick { display: flex; align-items: center; gap: var(--space-2); min-width: 0; }
.gb-ch-pick select { flex: 0 1 auto; min-width: 0; max-width: 100%; }
.gb-ch { display: grid; gap: var(--space-2); min-width: 0; }
.gb-ch-bar { margin: 0; overflow-wrap: anywhere; }
.gb-ch-grid { display: grid; grid-template-columns: minmax(10rem, 16rem) minmax(0, 1fr); gap: var(--space-2); align-items: start; }
.gb-ch-files { display: grid; gap: 1px; min-width: 0; }
.gb-ch-group { margin: var(--space-1) 0 0; color: var(--fg-muted); font-size: .75rem; font-weight: var(--w-bold); text-transform: uppercase; }
.gb-ch-file { display: flex; justify-content: space-between; gap: var(--space-1); padding: 2px var(--space-1); border: 0; border-radius: var(--radius); background: none; color: var(--fg); font: inherit; text-align: left; cursor: pointer; }
.gb-ch-file:hover { background: var(--bg-subtle); }
.gb-ch-file[aria-current='true'] { background: var(--bg-subtle); box-shadow: inset 2px 0 0 var(--fg); }
.gb-ch-path { min-width: 0; overflow-wrap: anywhere; }
.gb-ch-stat { white-space: nowrap; font-size: .75rem; }
.gb-ch-pick { margin: 0; }
.gb-df-add { color: var(--gb-green-fg); }
.gb-df-del { color: var(--gb-red-fg); }
@media (max-width: 48rem) {
  .gb-ch-grid { grid-template-columns: minmax(0, 1fr); }
}
</style>

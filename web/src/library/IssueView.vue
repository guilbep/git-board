<!-- One issue, read from this computer: its fields, its worktree, and what
     was said. It is changed on its board, one button away. -->
<template>
  <p v-if="error" class="gb-note" data-needs role="alert">{{ error }}</p>
  <template v-if="issue">
    <p class="gb-dim">
      <strong>{{ issue.status === 'open' ? 'Open' : 'Closed' }}</strong>, <span class="gb-mono">{{ issue.address || issue.number || issue.id.slice(0, 7) }}</span>, by {{ issue.author.name }} {{ on(issue.created_at) }}
    </p>
    <ul v-if="issue.labels.length" class="lib-tags lib-fields" aria-label="Fields and labels"><li v-for="l in issue.labels" :key="l" class="gb-tag">{{ l }}</li></ul>
    <div class="lib-adds">
      <button v-if="!issue.read" type="button" class="gb-btn" data-tone="main" :aria-busy="opening === issue.repository + issue.id" @click="$emit('board', issue.repository, issue.id)"><LineIcon name="board" />{{ opening === issue.repository + issue.id ? 'Opening' : 'Open on its board' }}</button>
      <button v-if="makes" type="button" class="gb-btn" @click="$emit('branch', issue.branch ?? '')"><LineIcon name="branch" />New worktree for it</button>
      <template v-for="f in issue.forges" :key="f.url"><a v-if="safeHref(f.url)" class="gb-btn" :href="safeHref(f.url)" target="_blank" rel="noopener noreferrer"><LineIcon name="forge" />On {{ f.name }}</a></template>
      <button v-if="repo" type="button" class="gb-btn" @click="$emit('repo', repo)">See its repository</button>
    </div>
    <p v-if="issue.read" class="gb-dim">Its repository has no board: git-board read the issue on its forge.{{ issue.later ? ` ${sentence(issue.later)}.` : '' }}</p>
    <section v-if="trees.length" class="lib-part">
      <h2 class="gb-h2">{{ trees.length === 1 ? 'Its worktree' : 'Its worktrees' }}</h2>
      <TreeLine v-for="t in trees" :key="t.dir" :tree="t" :opening="opening === t.dir" :programs="programs" @open="$emit('tree', t, $event)" />
    </section>
    <template v-for="p in parts" :key="p.key">
      <article v-if="'text' in p" class="lib-text">
        <header><strong>{{ p.text.author.name }}</strong> <span class="gb-dim">{{ p.text.kind === 'created' ? 'opened it' : 'said' }} {{ on(p.text.at) }}{{ p.text.edited ? ', edited' : '' }}</span></header>
        <!-- the server's clean HTML (surface/http/markdown.go) -->
        <div v-if="p.text.html" class="gb-prose" v-html="p.text.html" />
        <p v-else class="gb-dim">No text.</p>
      </article>
      <ul v-else class="lib-changes gb-dim"><li v-for="c in p.changes" :key="c.id">{{ c.who }} {{ c.says }}, {{ when(c.at) }}</li></ul>
    </template>
  </template>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { getHomeIssue, type HomeCheckout, type HomeIssue, type HomePrograms, type HomeRepository, type HomeRows } from '@/api/home';
import LineIcon from '@/design/LineIcon.vue';
import { safeHref } from '@/links';
import { on, when } from '@/when';
import TreeLine from './TreeLine.vue';
import { partsOf } from './events';
import type { Way } from './opening';
import { sentence } from './words';

const props = defineProps<{ name: string; data: HomeRows; at: Map<string, HomeRepository>; opening: string; programs: HomePrograms | null }>();
const emit = defineEmits<{ loaded: [issue: HomeIssue | null]; board: [repository: string, id: string]; branch: [name: string]; repo: [repo: HomeRepository]; tree: [tree: HomeCheckout, way: Way] }>();
const issue = ref<HomeIssue | null>(null);
const error = ref('');
const repo = computed(() => (issue.value ? props.at.get(issue.value.repository) : undefined));
const trees = computed(() => props.data.work.filter((t) => t.id === issue.value?.id && t.repository === issue.value?.repository));
const makes = computed(() => issue.value?.status === 'open' && !trees.value.length && repo.value?.level === 'code' && repo.value.state !== 'broken');
const parts = computed(() => partsOf(issue.value?.events ?? []));

watch(() => props.name, async (name) => {
  issue.value = null;
  error.value = '';
  let got: HomeIssue | null = null;
  try {
    got = await getHomeIssue(name);
  } catch (e) {
    if (name === props.name) error.value = e instanceof Error ? e.message : String(e);
  }
  if (name !== props.name) return;
  issue.value = got;
  emit('loaded', got);
}, { immediate: true });
</script>

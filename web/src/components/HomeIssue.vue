<!-- An issue read in home (docs/guide/home.md): its fields, text and
     comments, from the disk. Read only: its board is one button away. -->
<template>
  <p v-if="error" class="gb-error" role="alert">{{ error }}</p>
  <template v-if="issue">
    <p class="home-meta hi-head">
      <span class="hi-state"><GbIcon :name="issue.status === 'open' ? 'open' : 'closed'" small /> {{ issue.status === 'open' ? 'Open' : 'Closed' }}</span>
      <span class="home-mono">{{ issue.address || issue.number || issue.id.slice(0, 7) }}</span>
      <span>opened by {{ issue.author.name }} {{ on(issue.created_at) }}</span>
    </p>
    <ul v-if="issue.labels.length" class="hi-labels" aria-label="Fields and labels">
      <li v-for="l in issue.labels" :key="l" class="home-chip">{{ l }}</li>
    </ul>
    <div class="hi-acts">
      <button v-if="!issue.read" type="button" class="epfl-btn epfl-btn-primary epfl-btn-sm" aria-describedby="hi-opening" :aria-busy="opening" @click="emit('open', issue.repository, issue.id)">{{ opening ? 'Opening…' : 'Open its board' }}</button>
      <template v-for="f in issue.forges" :key="f.url">
        <a v-if="safeHref(f.url)" class="epfl-btn epfl-btn-secondary epfl-btn-sm" :href="safeHref(f.url)" target="_blank" rel="noopener noreferrer">Open on {{ f.name }}</a>
      </template>
    </div>
    <p v-if="issue.read" class="gb-hint">Its repository has no board: home read the issue on its forge. {{ issue.later ? sentence(issue.later) + '.' : '' }}</p>
    <p v-else id="hi-opening" class="gb-hint">You read it here from this computer. Its board may fetch from origin, and writes in the repository’s .git/board.</p>

    <article v-for="e in texts" :key="e.id" class="gb-comment hi-text">
      <header class="gb-comment-head"><b>{{ e.author.name }}</b><span class="gb-time">{{ e.kind === 'created' ? 'opened it' : 'commented' }} {{ on(e.at) }}{{ e.edited ? ', edited' : '' }}</span></header>
      <div v-if="e.html" class="gb-comment-body gb-md" v-html="e.html" />
      <p v-else class="gb-comment-body gb-hint">No text.</p>
    </article>
  </template>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import GbIcon from '@/components/GbIcon.vue';
import { getHomeIssue, type HomeIssue } from '@/api/home';
import { safeHref } from '@/links';
import { on } from '@/when';

const props = defineProps<{ name: string; opening: boolean }>();
const emit = defineEmits<{ open: [repository: string, id: string]; loaded: [issue: HomeIssue | null] }>();
const issue = ref<HomeIssue | null>(null);
const error = ref('');
const sentence = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);
const texts = computed(() => (issue.value?.events ?? []).filter((e) => e.kind === 'created' || e.kind === 'comment'));

watch(() => props.name, async (name) => {
  issue.value = null;
  error.value = '';
  try {
    const got = await getHomeIssue(name);
    if (name !== props.name) return;
    issue.value = got;
  } catch (e) {
    if (name !== props.name) return;
    error.value = e instanceof Error ? e.message : String(e);
  }
  emit('loaded', issue.value);
}, { immediate: true });
</script>

<style scoped>
.hi-head { margin: 0 0 var(--space-3); font-size: .875rem; }
.hi-state { display: inline-flex; align-items: center; gap: var(--space-1); color: var(--fg); }
.hi-labels { display: flex; flex-wrap: wrap; gap: var(--space-2); margin: 0 0 var(--space-4); padding: 0; list-style: none; }
.hi-labels .home-chip { overflow-wrap: anywhere; }
.hi-acts { display: flex; flex-wrap: wrap; gap: var(--space-2); margin-bottom: var(--space-2); }
.hi-text { margin-top: var(--space-4); }
.hi-text .gb-comment-head { padding-right: .75rem; }
.hi-text p.gb-comment-body { margin: 0; }
</style>

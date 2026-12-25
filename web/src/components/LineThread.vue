<!-- A line comment of the review and its answers: under its line in the
     diff, or above it when the line is not in the view. Reply, Resolve
     and Unresolve; a resolved thread is folded. -->
<template>
  <details class="gb-lt" :open="!thread.resolved" :data-thread="thread.root.id">
    <summary>
      <span class="gb-mono">{{ thread.root.review?.path }}:{{ thread.root.review?.line }}</span>
      <span v-if="thread.resolved" class="gb-tag">resolved</span>
      <span v-if="where" class="gb-hint">{{ where }}</span>
    </summary>
    <article v-for="e in [thread.root, ...thread.replies]" :key="e.id" class="gb-lt-say">
      <p class="gb-hint"><b>{{ e.author.name }}</b><template v-if="agentOf(e.meta)"> by the {{ agentName(agentOf(e.meta)!) }}</template>, {{ when(e.at) }}</p>
      <MarkdownBody v-if="e.html" :html="e.html" />
      <p v-else class="gb-lt-text">{{ e.body }}</p>
    </article>
    <form v-if="say" class="gb-lt-form" @submit.prevent="reply">
      <textarea v-model="text" class="epfl-input" rows="1" aria-label="Your reply" placeholder="Reply" :disabled="busy" />
      <button type="submit" class="epfl-btn epfl-btn-secondary epfl-btn-sm" :disabled="busy || !text.trim()">Reply</button>
      <button type="button" class="epfl-btn epfl-btn-secondary epfl-btn-sm" :disabled="busy" @click="resolve">{{ thread.resolved ? 'Unresolve' : 'Resolve' }}</button>
    </form>
  </details>
</template>

<script setup lang="ts">
import { ref } from 'vue';
import { agentName, agentOf } from '@/cycleact';
import { when } from '@/me';
import type { ReviewThread, Say } from '@/review';
import MarkdownBody from '@/components/MarkdownBody.vue';

const props = defineProps<{ thread: ReviewThread; where?: string | undefined; say?: Say | undefined }>();
const text = ref('');
const busy = ref(false);
async function send(...a: Parameters<Say>): Promise<boolean> {
  busy.value = true;
  try {
    return (await props.say?.(...a)) ?? false;
  } finally {
    busy.value = false;
  }
}
async function reply() {
  if (await send('review', { reply_to: props.thread.root.id, body: text.value.trim() })) text.value = '';
}
const resolve = () => send('resolve', { comment: props.thread.root.id, resolved: !props.thread.resolved });
</script>

<style scoped>
.gb-lt { min-width: 0; padding: var(--space-1) var(--space-2); border: var(--border-w) solid var(--border-strong); border-radius: var(--radius); background: var(--bg); font-family: var(--font-sans, inherit); font-size: var(--fs-sm); white-space: normal; }
.gb-lt summary { display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--space-2); cursor: pointer; overflow-wrap: anywhere; }
.gb-lt-say { margin-top: var(--space-1); overflow-wrap: anywhere; }
.gb-lt-say p { margin: 0; }
.gb-lt-text { white-space: pre-wrap; }
.gb-lt-form { display: flex; flex-wrap: wrap; gap: var(--space-1); margin-top: var(--space-1); }
.gb-lt-form textarea { flex: 1 1 12rem; }
</style>

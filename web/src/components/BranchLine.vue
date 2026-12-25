<!-- The issue's branches in its head (docs/design/issue-head, Branches),
     with the cycle on or off: a chip each, its state in a word and whose
     move it is; a click opens where it stands. Then the next branch, made
     from the page. -->
<template>
  <div v-if="list" class="gb-bl" role="group" aria-label="The issue's branches">
    <GbPopover v-for="b in shown" :key="b.name" :label="chipSays(b)" :title="b.name" :button-class="`gb-bl-chip is-${colorOf(b)}`">
      <template #button><b>{{ b.state }}</b><span v-if="b.turn">{{ turnWords(b.turn) }}</span><code v-if="list.branches.length > 1">{{ tail(b.name) }}</code></template>
      <div class="gb-bl-pop">
        <p>{{ aheadWords(b, list.next.base) }}<template v-if="!b.pushed"> Only in this clone.</template><template v-else-if="!b.here"> Only on origin.</template></p>
        <p>Last commit: <code>{{ short(b.last_commit.sha) }}</code> {{ b.last_commit.subject }}<span class="gb-hint">, {{ b.last_commit.author }}, {{ when(b.last_commit.date) }}</span></p>
        <template v-if="b.pr">
          <p><a :href="safeHref(b.pr.url)" target="_blank" rel="noopener noreferrer">{{ prLine(b.pr) }}</a> {{ b.pr.title }}</p>
          <ul v-if="b.pr.checks?.length" class="gb-bl-checks" aria-label="Its checks">
            <li v-for="k in b.pr.checks" :key="k.name"><a v-if="k.url" :href="safeHref(k.url)" target="_blank" rel="noopener noreferrer">{{ k.name }}</a><template v-else>{{ k.name }}</template>: {{ k.state }}</li>
          </ul>
          <p v-if="b.pr.waits?.length && b.turn">Waits for {{ b.pr.waits.join(', ') }}.</p>
        </template>
        <p v-else class="gb-hint">No pull request.</p>
      </div>
    </GbPopover>
    <button v-if="over.length && shown.length < list.branches.length" type="button" class="gb-linkbtn" @click="all = true">{{ over.length }} more, merged or closed</button>
    <GbPopover label="Create a branch" title="The next branch of this issue" button-class="gb-linkbtn" @open="opened">
      <template #button>Create a branch</template>
      <template #default="{ close }">
        <form class="gb-bl-pop" @submit.prevent="create(close)">
          <input v-model="name" class="epfl-input gb-mono" aria-label="The branch's name" spellcheck="false" autocomplete="off" />
          <p class="gb-hint">From {{ list.next.start }}, pushed to origin. What is checked out here stays as it is.</p>
          <p v-if="error" class="gb-save-error" role="alert">{{ error }}</p>
          <button type="submit" class="epfl-btn epfl-btn-primary epfl-btn-sm" :disabled="busy || !name.trim()">{{ busy ? 'Creating…' : 'Create' }}</button>
        </form>
      </template>
    </GbPopover>
    <p v-if="note" class="gb-note" role="status">{{ note }}</p>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import { createIssueBranch, getIssueBranches, message, type IssueBranches } from '@/api';
import { aheadWords, chipSays, colorOf, tail, turnWords } from '@/branchline';
import { prLine, short } from '@/cycleact';
import { safeHref } from '@/links';
import { onLive } from '@/live';
import { when } from '@/me';
import GbPopover from '@/components/GbPopover.vue';

// version: the issue's, read again when it moves; given: what the cycle's
// read holds of them, when the cycle is on (cycle: it is), so the page
// asks once; made: a branch was, and the cycle reads its evidence again
const props = defineProps<{ id: string; version?: string | undefined; cycle: boolean; given?: IssueBranches | undefined }>();
const emit = defineEmits<{ made: [] }>();

const list = ref<IssueBranches | null>(null); // none while it is read, or when it can't be
const all = ref(false);
const note = ref(''); // the last create's: a later read of the list has none
const over = computed(() => (list.value?.branches ?? []).filter((b) => !b.turn));
// those with a move left; the ones over behind a word, unless they are all
const shown = computed(() => (all.value || over.value.length === list.value?.branches.length ? (list.value?.branches ?? []) : (list.value?.branches ?? []).filter((b) => b.turn)));

async function load() {
  const id = props.id;
  const l = await getIssueBranches(id).catch(() => null);
  if (id === props.id) list.value = l;
}
watch(
  () => [props.id, props.version, props.cycle] as const,
  ([id, , cycle], was) => {
    if (id !== was?.[0]) {
      list.value = null;
      note.value = '';
      all.value = false;
    }
    if (!cycle) void load();
  },
  { immediate: true },
);
watch(
  () => props.given,
  (l) => l && (list.value = l),
  { immediate: true },
);
// a sync moved the branches
onBeforeUnmount(onLive((e) => void (e.kind === 'sync' && load())));

const name = ref('');
const busy = ref(false);
const error = ref('');
function opened() {
  name.value = list.value?.next.suggested ?? '';
  error.value = '';
}
async function create(close: () => void) {
  busy.value = true;
  error.value = '';
  try {
    list.value = await createIssueBranch(props.id, name.value.trim());
    note.value = list.value.note ?? '';
    close();
    emit('made');
  } catch (e) {
    error.value = message(e);
  } finally {
    busy.value = false;
  }
}
</script>

<style scoped>
.gb-bl { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); margin-top: var(--space-2); font-size: var(--fs-sm); }
.gb-bl :deep(.gb-bl-chip) { display: inline-flex; flex-wrap: wrap; align-items: baseline; gap: .375rem; padding: .125rem .5rem; border: var(--border-w) solid var(--border-strong); border-radius: var(--radius); background: var(--bg); color: var(--fg); font: inherit; text-align: left; overflow-wrap: anywhere; cursor: pointer; }
.gb-bl :deep(.is-red) { background: var(--danger-bg); border-color: var(--danger-border); color: var(--danger-fg); }
.gb-bl :deep(.is-yellow) { background: var(--warning-bg); border-color: var(--warning-border); color: var(--warning-fg); }
.gb-bl :deep(.is-blue) { background: var(--info-bg); border-color: var(--info-border); color: var(--info-fg); }
.gb-bl :deep(.is-green) { background: var(--success-bg); border-color: var(--success-border); color: var(--success-fg); }
.gb-bl-pop { display: grid; gap: var(--space-2); justify-items: start; overflow-wrap: anywhere; }
.gb-bl-pop p { margin: 0; }
.gb-bl-pop input { width: 100%; }
.gb-bl-checks { margin: 0; padding-left: 1.25rem; }
.gb-bl > p { flex-basis: 100%; margin: 0; }
</style>

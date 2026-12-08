<!-- One file of the Review's changes (version 1's DiffFile, read only):
     its diff, loaded when it is shown, old and new line numbers, the
     added and removed lines in the diff colors of the page (WaitingChanges).
     Each line has its address (data-line, "new:12"): what a line comment
     points at. Long lines scroll inside the box, never the page. -->
<template>
  <section class="gb-df" :data-file="file.path" :aria-label="`The diff of ${file.path}`">
    <header class="gb-df-head">
      <span class="gb-mono gb-df-path">{{ file.from ? `${file.from} → ` : '' }}{{ file.path }}</span>
      <span class="gb-df-stat"><span class="gb-df-add">+{{ file.added }}</span> <span class="gb-df-del">−{{ file.deleted }}</span></span>
      <span class="gb-hint">{{ statusWord(file) }}</span>
    </header>
    <p v-if="file.binary" class="gb-hint gb-df-note">A binary file: no lines to show.</p>
    <p v-else-if="error" class="gb-hint gb-df-note" role="alert"><b>The diff did not load.</b> {{ error }}</p>
    <p v-else-if="!diff" class="gb-hint gb-df-note" role="status">Loading the diff…</p>
    <template v-else>
      <div class="gb-df-body">
        <table class="gb-df-rows">
          <tbody v-for="(h, i) in diff.hunks" :key="i">
            <tr class="gb-df-hunk"><td colspan="3">{{ h.header }}</td></tr>
            <tr
              v-for="l in h.lines"
              :key="lineKey(l)"
              :data-line="lineKey(l)"
              :class="[l.op === '+' ? 'gb-df-radd' : l.op === '-' ? 'gb-df-rdel' : '', { 'is-focus': lineKey(l) === line }]"
            >
              <td class="gb-df-num">{{ l.old }}</td>
              <td class="gb-df-num">{{ l.new }}</td>
              <td class="gb-df-text"><span class="gb-df-op" aria-hidden="true">{{ l.op }}</span><span v-if="l.op !== ' '" class="visually-hidden">{{ l.op === '+' ? 'added: ' : 'removed: ' }}</span>{{ l.text }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <div v-if="diff.truncated" class="gb-df-note" data-testid="diff-truncated">
        <span class="gb-hint">The first {{ LIMIT.toLocaleString('en') }} lines of the diff. This command prints the whole diff:</span>
        <pre class="gb-df-cmd"><code>{{ diff.command }}</code></pre>
      </div>
    </template>
  </section>
</template>

<script setup lang="ts">
import { nextTick, ref, watch } from 'vue';
import { getFileDiff, message } from '@/api';
import { lineKey, statusWord, type ChangedFile, type FileDiff } from '@/diff';

const props = defineProps<{
  id: string;
  file: ChangedFile;
  commit?: string | undefined; // one commit's changes, none for the branch's
  line?: string | undefined; // a line to show: "new:12", "old:7"
}>();

// the server's cut (app.DiffLimit)
const LIMIT = 5000;
const diff = ref<FileDiff | null>(null);
const error = ref('');
async function load() {
  diff.value = null;
  error.value = '';
  if (props.file.binary) return;
  const [id, path, commit] = [props.id, props.file.path, props.commit];
  try {
    const d = await getFileDiff(id, path, commit);
    if (id !== props.id || path !== props.file.path || commit !== props.commit) return;
    diff.value = d;
    await nextTick();
    if (props.line) document.querySelector(`[data-file="${CSS.escape(path)}"] [data-line="${props.line}"]`)?.scrollIntoView({ block: 'center' });
  } catch (e) {
    error.value = message(e);
  }
}
watch([() => props.id, () => props.file.path, () => props.commit], load, { immediate: true });
</script>

<style scoped>
.gb-df { min-width: 0; border: var(--border-w) solid var(--border-subtle); border-radius: var(--radius); }
.gb-df-head { display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--space-2); padding: var(--space-1) var(--space-2); background: var(--bg-subtle); }
.gb-df-path { overflow-wrap: anywhere; font-weight: var(--w-bold); }
.gb-df-stat { white-space: nowrap; }
.gb-df-add { color: var(--gb-green-fg); }
.gb-df-del { color: var(--gb-red-fg); }
.gb-df-body { max-width: 100%; max-height: 40rem; overflow: auto; }
.gb-df-note { display: grid; gap: var(--space-1); margin: 0; padding: var(--space-2); }
.gb-df-cmd { margin: 0; padding: var(--space-1) var(--space-2); overflow-x: auto; background: var(--bg-subtle); font-family: var(--font-mono); font-size: .75rem; }
.gb-df-rows { min-width: 100%; border-collapse: collapse; font-family: var(--font-mono); font-size: .75rem; line-height: 1.25rem; }
.gb-df-rows td { padding: 0; border: 0; vertical-align: top; }
.gb-df-num { width: 1%; padding: 0 var(--space-1) !important; color: var(--fg-muted); text-align: right; white-space: nowrap; user-select: none; }
.gb-df-text { padding-right: var(--space-2) !important; white-space: pre; }
.gb-df-op { display: inline-block; width: 1.25rem; padding-left: .25rem; color: var(--fg-muted); user-select: none; }
.gb-df-radd { background: var(--gb-green-bg); color: var(--gb-green-fg); }
.gb-df-rdel { background: var(--gb-red-bg); color: var(--gb-red-fg); }
.gb-df-rows .is-focus { outline: 2px solid var(--fg); outline-offset: -2px; }
.gb-df-hunk td { padding: 0 var(--space-2) !important; background: var(--bg-subtle); color: var(--fg-muted); white-space: pre; }
.visually-hidden { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }
</style>

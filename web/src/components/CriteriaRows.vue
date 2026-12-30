<!-- The acceptance criteria as rows, one input each: add, remove, or paste a
     list, a row a line. Save writes them as "- [ ]" boxes into the
     description (domain/cycle, SetCriteria), whose other text stays. -->
<template>
  <button v-if="!editing" type="button" class="gb-btn gb-btn-sm" @click="edit">{{ items.length ? 'Edit the criteria' : 'Write the criteria' }}</button>
  <form v-else class="gb-crit" aria-label="The acceptance criteria, one a row" @submit.prevent="emit('save', filled)">
    <ol ref="list">
      <li v-for="(row, i) in rows" :key="row.id">
        <input v-model="row.text" class="gb-input" :aria-label="`Criterion ${i + 1}`" placeholder="What must be true when it is done" :disabled="busy" autocomplete="off" data-1p-ignore data-lpignore="true" data-form-type="other" @keydown.enter="(e) => next(e, i)" @paste="(e) => paste(e, i)" />
        <button type="button" class="gb-icon-btn" :aria-label="`Remove criterion ${i + 1}`" title="Remove" :disabled="busy" @click="remove(i)"><GbIcon name="close" small /></button>
      </li>
    </ol>
    <div class="gb-cyc-actions">
      <button type="button" class="gb-btn gb-btn-sm" :disabled="busy" @click="add(rows.length)">Add a row</button>
      <button type="submit" class="gb-btn gb-btn-primary gb-btn-sm" :disabled="busy || !filled.length || filled.join('\n') === items.join('\n')">{{ busy ? 'Saving…' : 'Save the criteria' }}</button>
      <button v-if="items.length" type="button" class="gb-btn gb-btn-sm" :disabled="busy" @click="editing = false">Cancel</button>
      <span class="gb-hint">Paste a list: each line is a row.</span>
    </div>
  </form>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue';
import GbIcon from '@/components/GbIcon.vue';

const props = defineProps<{ items: string[]; busy: boolean; open: boolean }>();
const emit = defineEmits<{ save: [lines: string[]]; editing: [on: boolean] }>();

let ids = 0;
const row = (text = '') => ({ id: ids++, text });
const start = () => (props.items.length ? props.items : ['']).map(row);
const rows = ref(start());
const editing = ref(props.open);
watch(editing, (on) => emit('editing', on), { immediate: true });
onBeforeUnmount(() => emit('editing', false));
const list = ref<HTMLOListElement | null>(null);
const filled = computed(() => rows.value.map((r) => r.text.trim()).filter(Boolean));

const focus = (i: number) => void nextTick(() => list.value?.querySelectorAll('input')[i]?.focus());
function edit() {
  rows.value = start();
  editing.value = true;
  focus(0);
}
function add(i: number) {
  rows.value.splice(i, 0, row());
  focus(i);
}
function remove(i: number) {
  rows.value.splice(i, 1);
  if (!rows.value.length) rows.value.push(row());
  focus(Math.min(i, rows.value.length - 1));
}
// Enter goes to the next row, a new one after the last; Ctrl+Enter saves
function next(e: KeyboardEvent, i: number) {
  if (e.ctrlKey || e.metaKey || e.isComposing) return;
  e.preventDefault();
  if (i + 1 < rows.value.length) focus(i + 1);
  else if (rows.value[i]!.text.trim()) add(i + 1);
}
function paste(e: ClipboardEvent, i: number) {
  const lines = (e.clipboardData?.getData('text/plain') ?? '').split(/\r?\n/).map((l) => l.replace(/^\s*(?:[-*+]|\d+[.)])\s+(?:\[[ xX]\]\s*)?/, '').trim()).filter(Boolean);
  if (lines.length < 2) return; // as in any input
  e.preventDefault();
  rows.value.splice(i, rows.value[i]!.text.trim() ? 0 : 1, ...lines.map(row));
  focus(i + lines.length - 1);
}
</script>

<style scoped>
.gb-cyc-actions { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); }
.gb-crit ol { display: grid; gap: var(--space-2); margin: 0 0 var(--space-3); padding: 0; list-style: none; }
.gb-crit li { display: flex; align-items: center; gap: var(--space-2); }
.gb-crit .gb-input { flex: 1; min-width: 0; }
</style>

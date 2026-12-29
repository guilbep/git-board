<!-- A text field that knows the people: @ and a letter, and they show above it,
     where the phone's keyboard does not cover them. -->
<template>
  <div class="pk-write">
    <ul v-if="hits.length" :id="`${id}-people`" class="pk-people" role="listbox" aria-label="People">
      <!-- a press must not take the focus: the keyboard would close -->
      <li v-for="(p, n) in hits" :id="`${id}-${n}`" :key="p" role="option" :aria-selected="n === at" @pointerdown.prevent @mousedown.prevent @click="take(p)"><b>@{{ p }}</b> <span v-if="here?.includes(p)" class="gb-dim">in this conversation</span></li>
    </ul>
    <textarea :id="id" ref="field" v-model="text" :rows="rows" :placeholder="hint" aria-autocomplete="list" :aria-controls="hits.length ? `${id}-people` : undefined" :aria-activedescendant="hits.length ? `${id}-${at}` : undefined" @focus="know" @input="look" @click="look" @keyup.left="look" @keyup.right="look" @blur="word = undefined" @keydown="key" />
    <span class="pk-sr" role="status">{{ hits.length ? `${hits.length} ${hits.length === 1 ? 'person' : 'people'}` : '' }}</span>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, ref, shallowRef, watch } from 'vue';
import { choicesOf, isMe } from './state.ts';

// here are the people of this conversation: they come first
const props = defineProps<{ id: string; repo: string; rows: number; here?: string[]; hint?: string }>();
const text = defineModel<string>({ required: true });
const field = ref<HTMLTextAreaElement | null>(null);
const all = shallowRef<{ repo: string; people: string[] }>();
const word = ref<string>(); // what is written after the @, once there is one before the cursor
const at = ref(0);

// as high as its text
const grow = () => {
  const f = field.value;
  if (!f) return;
  f.style.height = '';
  if (f.scrollHeight > f.clientHeight) f.style.height = `${f.scrollHeight + 2}px`;
};
watch(text, grow, { flush: 'post' });
onMounted(grow);
defineExpose({ focus: () => field.value?.focus() });

async function know() {
  const repo = props.repo;
  if (all.value?.repo === repo) return;
  const c = await choicesOf(repo);
  if (c && repo === props.repo) all.value = { repo, people: c.people };
}
const hits = computed(() => {
  const w = word.value?.toLowerCase();
  if (w === undefined) return [];
  const known = [...new Set([...(props.here ?? []), ...(all.value?.repo === props.repo ? all.value.people : [])])].filter((p) => /^[\w.-]+$/.test(p) && p !== 'ghost' && !isMe(props.repo, p));
  const good = known.filter((p) => p.toLowerCase().includes(w)).sort((a, b) => Number(b.toLowerCase().startsWith(w)) - Number(a.toLowerCase().startsWith(w)));
  // written in full: Enter is a new line again
  return good[0]?.toLowerCase() === w ? [] : good.slice(0, 4);
});
function look() {
  const f = field.value!;
  void know();
  // not in a mail address, nor in the middle of a word
  word.value = f.selectionStart === f.selectionEnd ? /(?:^|[\s(])@([\w.-]{0,40})$/.exec(f.value.slice(0, f.selectionStart))?.[1] : undefined;
  at.value = 0;
}
async function take(p: string) {
  const f = field.value!;
  const end = f.selectionStart;
  const from = end - word.value!.length;
  word.value = undefined;
  text.value = `${f.value.slice(0, from)}${p} ${f.value.slice(end).replace(/^ /, '')}`;
  await nextTick();
  f.focus();
  f.setSelectionRange(from + p.length + 1, from + p.length + 1);
}
function key(e: KeyboardEvent) {
  const n = hits.value.length;
  if (!n || e.isComposing) return;
  if (e.key === 'ArrowDown') at.value = (at.value + 1) % n;
  else if (e.key === 'ArrowUp') at.value = (at.value + n - 1) % n;
  else if ((e.key === 'Enter' || e.key === 'Tab') && !e.shiftKey && !e.ctrlKey && !e.metaKey) void take(hits.value[at.value]!);
  else if (e.key === 'Escape') word.value = undefined;
  else return;
  e.preventDefault();
}
</script>

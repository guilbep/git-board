<!-- Open: a press does the first way, and the arrow has the others. -->
<template>
  <div ref="root" class="lib-open" @keydown.esc.stop="close(true)" @focusout="left">
    <div class="gb-split">
      <button type="button" class="gb-btn" :data-tone="main ? 'main' : undefined" :aria-label="label" :aria-busy="busy" @click="pick(ways[0]!)"><LineIcon v-if="main" :name="ways[0]!.icon" />{{ busy ? 'Opening' : main ? `Open in ${ways[0]!.name}`.replace('in Board', 'the board').replace('in On ', 'on ') : 'Open' }}</button>
      <button v-if="ways.length > 1 || settings" ref="arrow" type="button" class="gb-btn lib-arrow" :aria-label="`Other ways: ${label}`" :aria-expanded="shown" @click="toggle"><LineIcon name="down" /></button>
    </div>
    <div v-if="shown" ref="menu" class="gb-menu">
      <button v-for="w in ways" :key="w.way" type="button" @click="pick(w)"><LineIcon :name="w.icon" /><span>{{ w.name }}</span><kbd v-if="main" class="gb-mono gb-dim">{{ w.key.toUpperCase() }}</kbd></button>
      <button v-if="settings" type="button" @click="(close(true), $emit('settings'))"><LineIcon name="settings" /><span>Choose the programs</span></button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { nextTick, ref } from 'vue';
import LineIcon from '@/design/LineIcon.vue';
import type { Choice, Way } from './opening';

defineProps<{ ways: Choice[]; label: string; main?: boolean; busy: boolean; settings?: boolean }>();
const emit = defineEmits<{ open: [way: Way]; settings: [] }>();
const root = ref<HTMLElement | null>(null);
const menu = ref<HTMLElement | null>(null);
const arrow = ref<HTMLButtonElement | null>(null);
const shown = ref(false);

async function toggle() {
  shown.value = !shown.value;
  await nextTick();
  if (shown.value) menu.value?.querySelector('button')?.focus();
}
function close(back = false) {
  if (!shown.value) return;
  shown.value = false;
  if (back) arrow.value?.focus();
}
function left(e: FocusEvent) {
  // Safari gives a button pressed no focus: the press itself closes then
  if (e.relatedTarget && !root.value?.contains(e.relatedTarget as Node)) close();
}
function pick(w: Choice) {
  close(true);
  emit('open', w.way);
}
</script>

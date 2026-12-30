<!-- Pulled down at the top, a list is read again: it follows the thumb, a ring
     fills in the gap, and stays there as long as the reading takes. The cloud
     at the top does the same, by one press. -->
<template>
  <div v-if="y" class="pk-pull" aria-hidden="true" :data-step="step" :style="{ height: `${y}px` }">
    <span :style="{ transform: `scale(${Math.min(1, y / FAR)})` }">
      <PkIcon v-if="step === 'done'" name="check" :size="26" />
      <template v-else><RingPart :part="step === 'read' ? Math.max(0.12, readPart) : y / FAR" :size="44" /><PkIcon name="cloud" :size="20" /></template>
    </span>
  </div>
</template>

<script setup lang="ts">
import { onMounted, onUnmounted, ref, watch } from 'vue';
import PkIcon from './PkIcon.vue';
import RingPart from './RingPart.vue';
import { online, problem, readPart, refresh } from './state.ts';

const FAR = 68;
const y = ref(0); // how far the list is down
const step = ref<'pull' | 'far' | 'read' | 'done'>('pull');
const root = document.documentElement;
watch(y, (n) => (n ? root.style.setProperty('--pk-pull', `${n}px`) : root.style.removeProperty('--pk-pull')));
watch(step, (s) => {
  root.dataset.pull = s;
  if (s === 'far') navigator.vibrate?.(8);
});

let from: { x: number; y: number } | undefined;
const start = (e: TouchEvent) => {
  const t = e.touches[0]!;
  const free = step.value === 'pull' && online.value && !document.querySelector('dialog[open]');
  from = free && e.touches.length === 1 && scrollY <= 0 ? { x: t.clientX, y: t.clientY } : undefined;
};
const move = (e: TouchEvent) => {
  if (!from) return;
  const t = e.touches[0]!;
  const by = t.clientY - from.y;
  const side = Math.abs(t.clientX - from.x);
  // up it scrolls, to the side it is a swipe on a row. A thumb never goes
  // quite straight: the first few pixels decide nothing
  if (y.value === 0 && (by < 0 || (side > 10 && side > by))) return void (from = undefined);
  if (e.cancelable) e.preventDefault(); // an iPhone would move the page by itself too
  if (y.value === 0 && by < 10) return;
  // it gives less the further it goes
  y.value = Math.max(1, Math.min(120, by < 160 ? (by - 9) * 0.55 : 83 + (by - 160) * 0.2));
  step.value = y.value >= FAR ? 'far' : 'pull';
};
const wait = (ms: number) => new Promise((r) => setTimeout(r, ms));
const end = async () => {
  if (!from) return;
  from = undefined;
  if (step.value !== 'far') return void (y.value = 0);
  step.value = 'read';
  y.value = FAR;
  await Promise.all([refresh(), wait(500)]); // long enough to be seen
  if (!problem.value) {
    step.value = 'done';
    await wait(450);
  }
  y.value = 0;
  step.value = 'pull';
};
const stop = () => {
  if (!from) return;
  from = undefined;
  y.value = 0;
  step.value = 'pull';
};
const on = [['touchstart', start], ['touchmove', move], ['touchend', end], ['touchcancel', stop]] as [string, EventListener][];
onMounted(() => {
  root.dataset.pull = step.value;
  on.forEach(([n, f]) => addEventListener(n, f, { passive: n !== 'touchmove' }));
});
onUnmounted(() => {
  on.forEach(([n, f]) => removeEventListener(n, f));
  root.style.removeProperty('--pk-pull');
  delete root.dataset.pull;
});
</script>

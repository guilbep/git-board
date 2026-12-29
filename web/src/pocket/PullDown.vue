<!-- Pulled down at the top, a list is read again. The cloud at the top does the
     same, by one press. -->
<template>
  <div v-if="y > 8" class="pk-pull" aria-hidden="true" :data-far="far ? '' : undefined" :style="{ transform: `translateY(${Math.min(y, 90)}px)` }"><RingPart v-if="!far" :part="y / FAR" :size="26" /><PkIcon v-else name="cloud" :size="26" /></div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue';
import PkIcon from './PkIcon.vue';
import RingPart from './RingPart.vue';
import { online, refresh } from './state.ts';

const FAR = 76;
const y = ref(0);
const far = computed(() => y.value >= FAR);
let from: { x: number; y: number } | undefined;
const start = (e: TouchEvent) => {
  const t = e.touches[0]!;
  from = e.touches.length === 1 && scrollY <= 0 && online.value && !document.querySelector('dialog[open]') ? { x: t.clientX, y: t.clientY } : undefined;
};
const move = (e: TouchEvent) => {
  if (!from) return;
  const t = e.touches[0]!;
  const by = t.clientY - from.y;
  // to the side it is a swipe on a row
  if (y.value === 0 && Math.abs(t.clientX - from.x) > by) return void (by !== 0 && (from = undefined));
  y.value = scrollY <= 0 ? Math.max(0, by * 0.5) : 0;
};
const end = () => {
  if (far.value) {
    navigator.vibrate?.(8);
    void refresh();
  }
  from = undefined;
  y.value = 0;
};
const on = [['touchstart', start], ['touchmove', move], ['touchend', end], ['touchcancel', end]] as [string, EventListener][];
onMounted(() => on.forEach(([n, f]) => addEventListener(n, f, { passive: true })));
onUnmounted(() => on.forEach(([n, f]) => removeEventListener(n, f)));
</script>

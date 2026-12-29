<!-- Slide it to the end, and it is done. Pressed, by a thumb, a keyboard or a
     screen reader, it asks instead: nothing here happens by one press. -->
<template>
  <button ref="track" type="button" class="pk-slide" :disabled="disabled" @pointerdown="down" @pointermove="move" @pointerup="up" @pointercancel="x = 0; from = undefined" @click="press">
    <span class="pk-fill" :data-held="held ? '' : undefined" :style="{ width: `${x ? x + 62 : 0}px` }" />
    <span class="pk-say" :style="{ opacity: 1 - x / 110 }"><slot /><PkIcon name="next" :size="18" /></span>
    <span class="pk-knob" :data-held="held ? '' : undefined" :style="{ transform: `translateX(${x}px)` }"><PkIcon :name="icon" :size="27" /></span>
  </button>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue';
import PkIcon, { type PkIconName } from './PkIcon.vue';

defineProps<{ icon: PkIconName; disabled?: boolean }>();
const emit = defineEmits<{ done: []; ask: [] }>();
const track = ref<HTMLButtonElement | null>(null);
const x = ref(0);
const from = ref<number>();
const held = computed(() => from.value !== undefined && x.value > 0);
let slid = false;
const room = () => track.value!.clientWidth - 66;
function down(e: PointerEvent) {
  if (e.button) return;
  slid = false;
  from.value = e.clientX;
}
function move(e: PointerEvent) {
  if (from.value === undefined) return;
  const by = e.clientX - from.value;
  if (!slid && by > 6) {
    slid = true;
    track.value!.setPointerCapture(e.pointerId);
  }
  if (slid) x.value = Math.max(0, Math.min(room(), by));
}
function up() {
  const all = slid && x.value >= room() * 0.92;
  from.value = undefined;
  x.value = 0;
  if (all) emit('done');
}
function press() {
  if (!slid) emit('ask');
  slid = false;
}
</script>

<!-- A sheet from the bottom, over the page. The browser's own dialog: Escape
     closes it, and the keyboard stays in it. -->
<template>
  <dialog ref="box" class="pk-sheet" :aria-label="say" @close="emit('close')" @pointerdown.capture="began = true" @click.capture="press"><div><slot /></div></dialog>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue';

defineProps<{ say: string }>();
const emit = defineEmits<{ close: [] }>();
const box = ref<HTMLDialogElement | null>(null);
// the thumb that held a row lifts over the sheet that this opened: that is no
// press on it. A keyboard's press has no detail
const began = ref(false);
function press(e: MouseEvent) {
  if (e.detail && !began.value) {
    e.stopPropagation();
    e.preventDefault();
  } else if (e.target === box.value) box.value!.close();
}
onMounted(() => box.value!.showModal());
</script>

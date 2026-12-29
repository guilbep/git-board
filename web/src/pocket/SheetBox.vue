<!-- A sheet from the bottom, over the page. The browser's own dialog: Escape
     closes it, and the keyboard stays in it. -->
<template>
  <dialog ref="box" class="pk-sheet" :aria-label="say" @close="emit('close')" @click="(e) => e.target === box && box!.close()"><div><slot /></div></dialog>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue';

defineProps<{ say: string }>();
const emit = defineEmits<{ close: [] }>();
const box = ref<HTMLDialogElement | null>(null);
onMounted(() => box.value!.showModal());
</script>

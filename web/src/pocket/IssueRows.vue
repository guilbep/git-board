<!-- A list of issues, some at a time. -->
<template>
  <ul class="pk-list"><IssueRow v-for="i in list.slice(0, n)" :key="i.key" :issue="i" :board="board" /></ul>
  <button v-if="list.length > n" ref="more" type="button" class="gb-btn pk-more" @click="n += 50">Show {{ Math.min(50, list.length - n) }} more of {{ list.length - n }}</button>
</template>

<script lang="ts">
const shown = new Map<string, number>(); // how many showed, for the way back to the same place
</script>

<script setup lang="ts">
import { onUnmounted, ref, watch } from 'vue';
import IssueRow from './IssueRow.vue';
import type { Issue } from './types.ts';

const props = defineProps<{ list: Issue[]; board?: boolean; first?: number; name?: string }>();
const n = ref(props.first ?? shown.get(props.name ?? '') ?? 20);
onUnmounted(() => props.name && shown.set(props.name, Math.min(n.value, 170)));
// more of them come by themselves as the end comes near
const more = ref<HTMLElement | null>(null);
const near = new IntersectionObserver((e) => e.at(-1)!.isIntersecting && props.first === undefined && (n.value += 50), { rootMargin: '600px' });
watch(more, (b, was) => {
  if (was) near.unobserve(was);
  if (b) near.observe(b);
}, { flush: 'post' });
onUnmounted(() => near.disconnect());
</script>

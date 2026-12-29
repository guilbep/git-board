<!-- A list of issues, some at a time. -->
<template>
  <ul class="pk-list"><IssueRow v-for="i in list.slice(0, n)" :key="i.key" :issue="i" :board="board" /></ul>
  <button v-if="list.length > n" type="button" class="gb-btn pk-more" @click="n += 50">Show {{ Math.min(50, list.length - n) }} more of {{ list.length - n }}</button>
</template>

<script setup lang="ts">
import { ref } from 'vue';
import IssueRow from './IssueRow.vue';
import type { Issue } from './types.ts';

const props = defineProps<{ list: Issue[]; board?: boolean; first?: number }>();
const n = ref(props.first ?? 50);
</script>

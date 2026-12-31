<!-- The pinned repositories, as on a phone's own first page: one press. -->
<template>
  <nav v-if="list.length" class="pk-pins" aria-label="Pinned">
    <a v-for="r in list" :key="r.full" :href="hrefTo('r', r.full)" :aria-label="waits(r) ? `${r.name}, ${waits(r)} wait` : r.name"><span><RepoIcon :repo="r" large /><b v-if="waits(r)">{{ waits(r) }}</b></span>{{ r.name }}</a>
  </nav>
</template>

<script setup lang="ts">
import { computed } from 'vue';
import RepoIcon from './RepoIcon.vue';
import { hrefTo } from './route.ts';
import { counts, pins, repos } from './state.ts';
import type { Repo } from './types.ts';

const list = computed(() => pins.value.flatMap((p) => repos.value.get(p) ?? []));
const waits = (r: Repo) => counts.value.get(r.full)?.waits ?? 0;
</script>

<!-- A person: their picture on GitHub, else their letter. An agent has its
     icon. The pictures are kept by the worker (pocket/sw.js). -->
<template>
  <PkIcon v-if="name.endsWith('[bot]')" name="agent" :size="Math.round(size * 0.57)" />
  <img v-else-if="src !== bad" :src="src" alt="" :width="size" :height="size" crossorigin="anonymous" loading="lazy" @error="bad = src" />
  <template v-else>{{ name[0]?.toUpperCase() }}</template>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue';
import { GITHUB, hostOf } from './hosts.ts';
import PkIcon from './PkIcon.vue';

const props = defineProps<{ name: string; repo: string; size: number }>();
const bad = ref('');
// asked for once a month. A GitLab shows its pictures to its own pages alone
const month = new Date().toISOString().slice(0, 7);
const src = computed(() => (hostOf(props.repo) === GITHUB && /^[\w-]+$/.test(props.name) ? `https://avatars.githubusercontent.com/${props.name}?s=96&month=${month}` : ''));
</script>

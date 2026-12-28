<template>
  <main v-if="closed" class="gb-page door">
    <h1 class="h3">{{ closed.code === 'login' ? 'Log in to see this board' : closed.code === 'no-project' ? 'This project is not shown to you' : 'This page is closed for now' }}</h1>
    <p role="status">{{ said }}</p>
    <button v-if="closed.code === 'forge-silent'" type="button" class="epfl-btn epfl-btn-primary" @click="again">Try again</button>
    <a v-else class="epfl-btn epfl-btn-primary" :href="`/login?to=${encodeURIComponent(here)}`">{{ closed.code === 'login' ? 'Log in' : 'Log in as someone else' }}</a>
  </main>
  <router-view v-else />
</template>

<script setup lang="ts">
import { computed } from 'vue';
import { closed } from '@/api';

// the server's words, as a sentence
const said = computed(() => {
  const m = closed.value?.message ?? '';
  return m.charAt(0).toUpperCase() + m.slice(1) + (m.endsWith('.') ? '' : '.');
});
const here = location.pathname + location.hash;
const again = () => location.reload();
</script>

<style scoped>
.door { display: flex; flex-direction: column; align-items: flex-start; gap: 1rem; max-width: 32rem; margin: 20vh auto 0; }
.door > * { margin: 0; }
</style>

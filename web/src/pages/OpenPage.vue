<!-- #/open?name=<any name of an issue>: a full address, a page's link on its
     forge. It gives way to the issue's usual page; else it says why not. -->
<template>
  <AppHeader :views="[]" />
  <main class="gb-open">
    <template v-if="said">
      <h1 class="h3">{{ elsewhere ? 'In another repository' : 'No issue opened' }}</h1>
      <p role="status">{{ said }}</p>
      <p v-if="elsewhere && forge"><a :href="forge" target="_blank" rel="noopener noreferrer">Open it on its forge</a></p>
      <router-link to="/" class="epfl-btn epfl-btn-primary">Back to the board</router-link>
    </template>
    <p v-else role="status">Looking for the issue…</p>
  </main>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { findIssue, message } from '@/api';
import { safeHref } from '@/links';
import AppHeader from '@/components/AppHeader.vue';

const route = useRoute();
const router = useRouter();
const said = ref('');
const elsewhere = ref(false);
const name = computed(() => (typeof route.query.name === 'string' ? route.query.name : ''));
const forge = computed(() => safeHref(name.value)); // the name was a link

watch(
  name,
  async (n) => {
    if (route.path !== '/open') return; // gone to the issue
    said.value = '';
    elsewhere.value = false;
    try {
      const f = await findIssue(n);
      if (n !== name.value || route.path !== '/open') return; // another one since, or the reader left
      if (f.id) return void router.replace({ path: `/issues/${f.id}`, ...(f.note ? { state: { note: f.note } } : {}) });
      elsewhere.value = !!f.elsewhere;
      said.value = f.note ?? '';
    } catch (e) {
      said.value = message(e);
    }
  },
  { immediate: true },
);
</script>

<style scoped>
.gb-open { padding: var(--space-5) var(--gutter); overflow-wrap: anywhere; }
</style>

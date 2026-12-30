<!-- How old the board is: when this clone last read the forges, and a press
     reads them now. It sends nothing (docs/spec/sync.md, Read by itself). -->
<template>
  <button v-if="age" type="button" class="age" :disabled="reading" :title="age.each" @click="readNow">
    <GbIcon name="sync" small />
    <span aria-hidden="true">{{ reading ? 'Reading…' : age.words }}</span>
    <span class="gb-sr">{{ reading ? 'Reading…' : `${age.words}. Read it now, send nothing` }}</span>
  </button>
  <span v-if="age && failed" class="age-failed" role="alert">{{ failed }}</span>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue';
import { message, startSync } from '@/api';
import { ofLibrary, pushes } from '@/me';
import { ageOf, loadSync, syncStatus } from '@/sync';
import GbIcon from '@/components/GbIcon.vue';

const asked = ref(false);
const failed = ref('');
const reading = computed(() => asked.value || syncStatus.value?.run?.state === 'running');
const now = ref(new Date());
const age = computed(() => (pushes.value && !ofLibrary.value ? ageOf(syncStatus.value?.forges ?? [], now.value) : null));

let clock = 0;
onMounted(() => (clock = window.setInterval(() => (now.value = new Date()), 30_000)));
onBeforeUnmount(() => clearInterval(clock));

async function readNow() {
  asked.value = true;
  failed.value = '';
  try {
    await startSync({ scope: 'all', way: 'pull' });
    await loadSync();
  } catch (e) {
    failed.value = message(e);
  } finally {
    asked.value = false;
    now.value = new Date();
  }
}
</script>

<style scoped>
.age { display: inline-flex; align-items: center; gap: .375rem; min-height: 2.75rem; margin: -.375rem 0; padding: 0 .5rem; border: 0; border-radius: var(--radius); background: none; color: var(--dim); font: inherit; font-size: var(--fs-sm); cursor: pointer; }
.age:hover:not(:disabled) { color: var(--ink); background: var(--cool-bg); }
.age:disabled { cursor: default; }
.age-failed { color: var(--ink); font-size: var(--fs-sm); }
</style>

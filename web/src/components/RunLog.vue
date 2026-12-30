<!-- What a check's run printed, as its result names it: at its end first, as
     a failure is there. It is on the computer that ran it. -->
<template>
  <div v-if="name" class="gb-cyc-log">
    <p v-if="log?.cut" class="gb-hint">Its last part:</p>
    <pre v-if="log" ref="box" tabindex="0" aria-label="What the run printed">{{ log.text || 'It printed nothing.' }}</pre>
    <p v-else class="gb-note" :role="why ? 'alert' : undefined">{{ why || 'Reading…' }}</p>
  </div>
</template>

<script setup lang="ts">
import { nextTick, ref, watch } from 'vue';
import { getCheckLog, message, type CheckLog } from '@/api';

const props = defineProps<{ name: string }>();
const log = ref<CheckLog | null>(null);
const why = ref('');
const box = ref<HTMLElement | null>(null);
watch(
  () => props.name,
  async (name) => {
    log.value = null;
    why.value = '';
    if (!name) return;
    try {
      const got = await getCheckLog(name);
      if (props.name !== name) return;
      log.value = got;
      await nextTick();
      if (box.value) box.value.scrollTop = box.value.scrollHeight;
    } catch (e) {
      if (props.name === name) why.value = message(e);
    }
  },
  { immediate: true },
);
</script>

<style scoped>
.gb-cyc-log pre { max-height: 24rem; margin: 0; padding: var(--space-3); overflow: auto; border-radius: .5rem; background: var(--panel); font-family: var(--mono, 'JetBrains Mono', monospace); font-size: .8125rem; line-height: 1.5; white-space: pre-wrap; overflow-wrap: anywhere; }
</style>

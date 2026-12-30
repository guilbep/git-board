<!-- The checks and suites at the branch's head (ADR 0001): tick those to run,
     and run them together. A verdict opens what its run printed. For a bug,
     the same at the commit that added the test: red before green. -->
<template>
  <div class="gb-cyc-proof" role="group" aria-label="Checks at the head">
    <ul v-if="proof.length" class="gb-cyc-checks" aria-label="The checks">
      <li v-for="k in proof" :key="k.name" :class="k.verdict === 'FAILED' ? 'is-failure' : ''">
        <input v-if="acting" v-model="ticked" type="checkbox" :value="k.name" :aria-label="`Run ${k.name}`" :disabled="running" />
        <RunVerdict :check="k" :open="shown === k.result?.log" @toggle="show" />
      </li>
    </ul>
    <!-- the suites ([cycle.tests.*]): they never gate -->
    <ul v-if="suites.length" class="gb-cyc-checks" aria-label="Suites at the head">
      <li v-for="k in suites" :key="k.name" :class="k.verdict === 'FAILED' ? 'is-failure' : ''">
        <input v-if="acting && !k.ci" v-model="ticked" type="checkbox" :value="k.name" :aria-label="`Run ${k.name}`" :disabled="running" />
        <RunVerdict :check="k" :open="shown === k.result?.log" @toggle="show" /><template v-if="k.ci">, run on the forge</template>
      </li>
    </ul>
    <div v-if="acting && (ticked.length || unproven.length || running)" class="gb-cyc-actions">
      <button type="button" class="gb-btn gb-btn-sm" :disabled="running" data-testid="run-checks" @click="emit('run', [...ticked], false)">{{ running ? 'Running…' : ticked.length ? `Run ${ticked.length === 1 ? ticked[0] : `the ${ticked.length} ticked`}` : 'Run the checks' }}</button>
      <span v-if="!running" class="gb-hint">{{ (ticked.length ? ticked : unproven).join(', ') }} at {{ short(head) }}, on this machine</span>
    </div>

    <template v-if="red">
      <p class="gb-cyc-red"><b>Before the fix</b>, at {{ short(red.commit) }}, where the test was added. {{ redSays }}</p>
      <ul class="gb-cyc-checks" aria-label="Before the fix">
        <li v-for="k in red.checks" :key="k.name"><RunVerdict :check="k" :open="shown === k.result?.log" @toggle="show" /></li>
      </ul>
      <div v-if="acting" class="gb-cyc-actions">
        <button type="button" class="gb-btn gb-btn-sm" :disabled="running" @click="emit('run', ticked.length ? [...ticked] : red.checks.map((k) => k.name), true)">{{ running ? 'Running…' : `Run ${ticked.length ? 'the ticked' : 'them'} before the fix` }}</button>
      </div>
    </template>

    <RunLog :name="shown" />
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue';
import type { ProofCheck, RedRun } from '@/checksrun';
import { short } from '@/cycleact';
import RunLog from '@/components/RunLog.vue';
import RunVerdict from '@/components/RunVerdict.vue';

const props = defineProps<{ proof: ProofCheck[]; suites: (ProofCheck & { ci?: boolean })[]; red: RedRun | null; head: string; acting: boolean; running: boolean }>();
const emit = defineEmits<{ run: [names: string[], red: boolean] }>();

const ticked = ref<string[]>([]);
const unproven = computed(() => props.proof.filter((k) => !k.proven).map((k) => k.name));
const redSays = computed(() => {
  const ran = props.red?.checks.filter((k) => k.verdict) ?? [];
  if (!ran.length) return 'Run it there: it must fail, or it does not show the bug.';
  return ran.some((k) => k.verdict === 'FAILED') ? 'It failed there, as it must.' : 'It passed there: it does not show the bug.';
});

// what a run printed, one at a time
const shown = ref('');
const show = (log: string) => (shown.value = shown.value === log ? '' : log);
</script>

<style scoped>
.gb-cyc-proof { display: grid; gap: var(--space-2); }
.gb-cyc-actions { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); }
.gb-cyc-checks { margin: 0; padding: 0; list-style: none; }
.gb-cyc-checks .is-failure { color: var(--warm); }
.gb-cyc-checks li { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-1) var(--space-2); min-height: 2.75rem; }
.gb-cyc-red { margin: var(--space-2) 0 0; }
</style>

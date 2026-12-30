<!-- A check's name and verdict: pressed, it opens what its run printed. -->
<template>
  <span>{{ check.name }}: <button v-if="check.verdict && check.result?.log" type="button" class="gb-linkbtn" :aria-expanded="open" :title="`What ${check.name} printed`" @click="emit('toggle', check.result.log)">{{ check.verdict }}</button><template v-else>{{ check.verdict ?? 'not run' }}</template><template v-if="check.signer">, signed by {{ check.signer }}</template></span>
</template>

<script setup lang="ts">
import type { ProofCheck } from '@/checksrun';

defineProps<{ check: ProofCheck; open: boolean }>();
const emit = defineEmits<{ toggle: [log: string] }>();
</script>

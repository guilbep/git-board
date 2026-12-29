<!-- A ring that is full at one. The number beside it says the same. -->
<template>
  <svg class="pk-ring" :width="size" :height="size" viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="9.500" pathLength="100" /><circle cx="12" cy="12" r="9.500" pathLength="100" :stroke-dasharray="`${part * 100} 100`" /></svg>
</template>

<script setup lang="ts">
defineProps<{ part: number; size: number }>();
</script>

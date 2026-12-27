<template>
  <span class="gb-level" :data-level="level"><i /><i /><i /><span>{{ levels[level] }}</span></span>
</template>

<script setup lang="ts">
import { levels } from './find';

defineProps<{ level: keyof typeof levels }>();
</script>

<template>
  <svg class="gb-i" :width="size ?? 18" :height="size ?? 18" viewBox="0 0 24 24" aria-hidden="true"><path :d="icons[name]" /></svg>
</template>

<script setup lang="ts">
import { icons, type IconName } from './icons.ts';

defineProps<{ name: IconName; size?: number }>();
</script>

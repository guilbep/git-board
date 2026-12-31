<!-- Pocket's icons: the ones of git-board, and those a phone needs. -->
<template>
  <svg class="gb-i" :width="size ?? 22" :height="size ?? 22" viewBox="0 0 24 24" aria-hidden="true"><path :d="paths[name]" /></svg>
</template>

<script lang="ts">
import { icons } from '@/design/icons.ts';

const paths = {
  ...icons,
  back: 'M15 5l-7 7 7 7',
  next: 'M9 5l7 7-7 7',
  more: 'M6 12h.01M12 12h.01M18 12h.01',
  eye: 'M2.5 12S6 5.500 12 5.500 21.500 12 21.500 12 18 18.500 12 18.500 2.500 12 2.500 12zM12 9.500a2.500 2.500 0 1 0 0 5 2.500 2.500 0 0 0 0-5z',
  chat: 'M4 5h16v11H10l-4 4v-4H4z',
  person: 'M12 4a4 4 0 1 0 0 8 4 4 0 0 0 0-8zM5 20c.6-4 3.300-6 7-6s6.400 2 7 6',
  tag: 'M4 4h8l8 8-8 8-8-8zM8.500 8.500h.01',
  doc: 'M6 3h8l4 4v14H6zM14 3v4h4',
  send: 'M4 12l16-7-6 15-3-6z',
  undo: 'M9 6L4 11l5 5M4 11h9a6 6 0 0 1 6 6',
  at: 'M12 8.500a3.500 3.500 0 1 0 0 7 3.500 3.500 0 0 0 0-7zM15.500 8.500V13c0 3 4.500 2.500 4.500-1a8 8 0 1 0-3.500 6.600',
  cloud: 'M7 18.500a4.500 4.500 0 0 1-.5-9A6 6 0 0 1 18 10.500a4 4 0 0 1-.5 8z',
  cut: 'M7 18.500a4.500 4.500 0 0 1-.5-9A6 6 0 0 1 18 10.500a4 4 0 0 1-.5 8zM4 3l16 18',
  thumb: 'M7 11l4-7a2 2 0 0 1 2.500 2.500L13 10h5.500a1.800 1.800 0 0 1 1.800 2.200l-1.300 6A2 2 0 0 1 17 20H7zM4 11h3v9H4z',
  ask: 'M9 9a3 3 0 1 1 4.500 2.600c-1 .6-1.500 1.200-1.500 2.400M12 17.500h.01',
  flask: 'M9 3h6M10 3v6l-5 9.500A1.700 1.700 0 0 0 6.500 21h11a1.700 1.700 0 0 0 1.500-2.500L14 9V3M7.500 15h9',
  filter: 'M4 6h16M7 12h10M10 18h4',
  bell: 'M6 17V11a6 6 0 0 1 12 0v6l1.500 1.500h-15zM10 21h4',
  key: 'M8 11a4 4 0 1 0 0 8 4 4 0 0 0 0-8zM11 12l9-9M16 7l3 3',
  select: 'M4 6l2 2 3-4M4 16l2 2 3-4M13 7h7M13 17h7',
  phone: 'M7 3h10v18H7zM11 18h2',
  'cut-eye': 'M2.5 12S6 5.500 12 5.500 21.500 12 21.500 12 18 18.500 12 18.500 2.500 12 2.500 12zM4 3l16 18',
  pin: 'M9 4h6l-.8 6 3.300 3.500H6.500L9.800 10zM12 13.500V20',
  list: 'M5 7h14M5 12h14M5 17h9',
  copy: 'M9 9h11v11H9zM5 15H4V4h11v1',
} as const;
export type PkIconName = keyof typeof paths;
</script>

<script setup lang="ts">
defineProps<{ name: PkIconName; size?: number }>();
</script>

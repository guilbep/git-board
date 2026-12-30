<!-- The deep band: the places of the Library, and the kinds as filters. -->
<template>
  <nav class="gb-rail lib-rail" aria-label="Main">
    <div class="gb-mark"><span class="lib-mark" aria-hidden="true" />git-board</div>
    <button type="button" class="lib-find" @click="$emit('find')"><LineIcon name="search" /><span>Open anything</span><kbd>{{ mac ? '⌘' : 'Ctrl' }} K</kbd></button>
    <a v-for="p in places" :key="p.href" :href="p.href" :aria-current="p.now ? 'page' : undefined">
      <LineIcon :name="p.icon" /><span>{{ p.name }}</span>
      <b v-if="p.needs" class="gb-pill">{{ p.n }}</b><template v-else>{{ p.n }}</template>
    </a>
    <div v-if="kindRows.length" class="lib-kinds" role="group" aria-label="Kind">
      <h2>Kind</h2>
      <button v-for="k in kindRows" :key="k.kind" type="button" :aria-pressed="k.on" @click="$emit('kind', k.kind)"><LineIcon :name="k.kind" /><span>{{ kinds[k.kind] }}</span>{{ k.n }}</button>
    </div>
    <div class="lib-foot">
      <a href="#/settings" :aria-current="settings ? 'page' : undefined"><LineIcon name="settings" /><span>Settings</span></a>
    </div>
  </nav>
</template>

<script setup lang="ts">
import type { IconName } from '@/design/icons';
import LineIcon from '@/design/LineIcon.vue';
import { kinds, type Kind } from './find';

defineProps<{
  places: { href: string; name: string; icon: IconName; n: number | string; needs?: boolean; now: boolean }[];
  settings: boolean; // it is the page now
  kindRows: { kind: Kind; n: number; on: boolean }[];
}>();
defineEmits<{ kind: [kind: Kind]; find: [] }>();
const mac = /Mac|iPhone|iPad/.test(navigator.platform);
</script>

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
      <a href="/home/old/"><LineIcon name="inbox" /><span>The page before</span></a>
      <fieldset class="lib-looks">
        <legend>Theme: {{ look ? name : `as the computer, ${name}` }}</legend>
        <label v-for="l in all" :key="l.id" :title="l.name">
          <input type="radio" name="look" :value="l.id" :checked="look === l.id" @change="look = l.id" />
          <svg width="28" height="28" viewBox="0 0 28 28" aria-hidden="true"><circle cx="14" cy="14" r="13" :fill="l.ground" stroke="currentColor" stroke-opacity=".5" /><path d="M14 1a13 13 0 0 1 0 26z" :fill="l.deep" /><circle cx="14" cy="14" r="5" :fill="l.warm" /></svg>
          <span class="lib-hidden">{{ l.name }}</span>
        </label>
        <button v-if="look" type="button" class="lib-auto" @click="look = ''">As the computer</button>
        <p v-if="theirs?.wrong" role="alert">{{ theirs.wrong }}</p>
      </fieldset>
    </div>
  </nav>
</template>

<script setup lang="ts">
import { computed } from 'vue';
import type { IconName } from '@/design/icons';
import LineIcon from '@/design/LineIcon.vue';
import { kinds, type Kind } from './find';
import { all, look, shown, theirs } from '@/design/looks';

defineProps<{
  places: { href: string; name: string; icon: IconName; n: number | string; needs?: boolean; now: boolean }[];
  kindRows: { kind: Kind; n: number; on: boolean }[];
}>();
defineEmits<{ kind: [kind: Kind]; find: [] }>();
const mac = /Mac|iPhone|iPad/.test(navigator.platform);
const name = computed(() => all.value.find((l) => l.id === shown.value)?.name ?? '');
</script>

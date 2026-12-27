<!-- The Library as shelves: one for each kind, the last changed first. -->
<template>
  <div class="lib-shelves">
  <section v-for="s in shelves" :key="s.kind" class="lib-shelf" :style="{ '--n': s.shown.length }" :aria-labelledby="`lib-s-${s.kind}`">
    <header>
      <h2 :id="`lib-s-${s.kind}`" class="gb-h2">{{ s.name }}</h2>
      <button v-if="s.rows.length > s.shown.length" type="button" class="gb-btn" data-size="small" :aria-label="`Show all ${s.rows.length}: ${s.name}`" @click="$emit('more', s.kind)">Show all {{ s.rows.length }}</button>
    </header>
    <ul>
      <li v-for="r in s.shown" :key="r.path" class="gb-row" :aria-current="chosen === r.path || undefined">
        <RepoTile :repo="r" large />
        <div>
          <button type="button" class="gb-name" @click="$emit('choose', r)">{{ nameOf(r) }}</button>
          <span class="gb-sub gb-dim">{{ r.level === 'code' ? tagsOf(r).slice(0, 2).join(', ') || 'Code here' : levels[r.level] }}</span>
          <span v-if="r.yours" class="gb-pill">{{ r.yours === 1 ? '1 waits' : `${r.yours} wait` }}</span>
        </div>
      </li>
    </ul>
  </section>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue';
import type { HomeRepository } from '@/api/home';
import RepoTile from './RepoTile.vue';
import { levels, shelvesOf, tagsOf } from './find';

const props = defineProps<{ rows: HomeRepository[]; most: number; chosen: string; nameOf: (r: HomeRepository) => string }>();
defineEmits<{ choose: [r: HomeRepository]; more: [kind: string] }>();
const shelves = computed(() => {
  const all = shelvesOf(props.rows);
  // one alone is all of them; among others it has its first ones
  return all.map((s) => ({ ...s, shown: s.rows.slice(0, all.length === 1 ? props.most : 6) }));
});
</script>

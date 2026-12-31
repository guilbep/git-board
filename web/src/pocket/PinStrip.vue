<!-- The pinned repositories, then the filters that were kept, as on a phone's own first page: one press. -->
<template>
  <nav v-if="list.length || saved.length" class="pk-pins" aria-label="Pinned">
    <a v-for="r in list" :key="r.full" :href="hrefTo('r', r.full)" :aria-label="waits(r) ? `${r.name}, ${waits(r)} wait` : r.name"><span><RepoIcon :repo="r" large /><b v-if="waits(r)">{{ waits(r) }}</b></span>{{ r.name }}</a>
    <button v-for="f in saved" :key="JSON.stringify(f)" type="button" :aria-pressed="same(f, filter)" :aria-label="`Filter: ${nameOf(f)}`" @click="set(same(f, filter) ? none() : f)"><span class="gb-tile" data-kind="none" data-size="lg"><PkIcon name="filter" :size="30" /></span>{{ nameOf(f) }}</button>
  </nav>
</template>

<script setup lang="ts">
import { computed } from 'vue';
import { nameOf, none, same } from './filter.ts';
import { filter, saved, set } from './filtering.ts';
import PkIcon from './PkIcon.vue';
import RepoIcon from './RepoIcon.vue';
import { hrefTo } from './route.ts';
import { counts, pins, repos } from './state.ts';
import type { Repo } from './types.ts';

const list = computed(() => pins.value.flatMap((p) => repos.value.get(p) ?? []));
const waits = (r: Repo) => counts.value.get(r.full)?.waits ?? 0;
</script>

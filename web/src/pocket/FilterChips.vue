<!-- What the filter keeps, each with its way out. -->
<template>
  <div v-if="isOn" class="pk-owners pk-on" role="group" aria-label="The filter">
    <button v-if="filter.repo && !here" type="button" :aria-label="`Take ${last(filter.repo)} off the filter`" @click="filter.repo = ''">{{ last(filter.repo) }}<PkIcon name="x" :size="16" /></button>
    <button v-for="l in filter.labels" :key="l" type="button" :aria-label="`Take ${l} off the filter`" @click="turn('labels', l)">{{ l }}<PkIcon name="x" :size="16" /></button>
    <button v-for="p in filter.people" :key="p" type="button" :aria-label="`Take ${p} off the filter`" @click="turn('people', p)">{{ p }}<PkIcon name="x" :size="16" /></button>
  </div>
</template>

<script setup lang="ts">
import { filter, isOn, turn } from './filtering.ts';
import PkIcon from './PkIcon.vue';

defineProps<{ here?: boolean }>(); // on a repository's own page
const last = (repo: string) => repo.split('/').at(-1);
</script>

<!-- The themes of the new design, those from a file too, or the computer's light and dark. -->
<template>
  <div class="lk" role="group" :aria-labelledby="by">
    <button type="button" :aria-pressed="!look" @click="look = ''"><svg viewBox="0 0 28 28" aria-hidden="true"><circle cx="14" cy="14" r="13" fill="#fff" stroke="currentColor" stroke-opacity=".4" /><path d="M14 1a13 13 0 0 1 0 26z" fill="#0a1317" /></svg>As the computer</button>
    <button v-for="l in all" :key="l.id" type="button" :aria-pressed="look === l.id" @click="look = l.id"><svg viewBox="0 0 28 28" aria-hidden="true"><circle cx="14" cy="14" r="13" :fill="l.ground" stroke="currentColor" stroke-opacity=".4" /><path d="M14 1a13 13 0 0 1 0 26z" :fill="l.deep" /><circle cx="14" cy="14" r="5" :fill="l.warm" /></svg>{{ l.name }}</button>
  </div>
  <p v-if="theirs?.wrong" class="lk-says" role="alert">{{ theirs.wrong }}</p>
  <p v-if="theirs && !theirs.own" class="lk-says">For a theme of your own, write its colours in <code>{{ theirs.file }}</code>.</p>
</template>

<script setup lang="ts">
import { all, look, theirs } from '@/design/looks';

defineProps<{ by: string }>();
</script>

<style scoped>
.lk { display: grid; grid-template-columns: repeat(auto-fill, minmax(8.5rem, 1fr)); gap: .375rem; }
.lk button { display: flex; align-items: center; gap: .5rem; min-height: 2.75rem; padding: 0 .625rem; border: 1px solid var(--border); border-radius: var(--radius); background: var(--bg); color: var(--fg); font: inherit; font-size: .875rem; text-align: left; cursor: pointer; }
.lk button:hover { border-color: var(--primary); }
.lk button[aria-pressed='true'] { border-color: var(--primary); box-shadow: inset 0 0 0 1px var(--primary); font-weight: 700; }
.lk svg { flex: none; width: 1.5rem; height: 1.5rem; }
.lk-says { margin: .5rem 0 0; color: var(--fg-muted); font-size: .8125rem; overflow-wrap: anywhere; }
</style>

<!-- The theme: the six of git-board, or as the phone. -->
<template>
  <div class="pk-looks" role="group" aria-label="Theme">
    <button v-for="l in all" :key="l.id" type="button" :aria-pressed="look === l.id" @click="look = l.id">
      <svg width="40" height="40" viewBox="0 0 28 28" aria-hidden="true"><circle cx="14" cy="14" r="13" :fill="l.ground" stroke="currentColor" stroke-opacity=".5" /><path d="M14 1a13 13 0 0 1 0 26z" :fill="l.deep" /><circle cx="14" cy="14" r="5" :fill="l.warm" /></svg>{{ l.name }}
    </button>
  </div>
</template>

<script setup lang="ts">
import { look, looks } from '@/design/looks';

const all = [{ id: '', name: 'As the phone', ground: looks[0]!.ground, deep: looks[1]!.ground, warm: looks[0]!.warm }, ...looks];
</script>

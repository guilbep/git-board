<!-- The themes: in the deep band, or with their names on a page. -->
<template>
  <fieldset class="lib-looks" :data-named="named || undefined">
    <legend :class="{ 'lib-hidden': named }">Theme: {{ look ? name : `as the computer, ${name}` }}</legend>
    <label v-if="named">
      <input type="radio" name="look" value="" :checked="!look" @change="look = ''" />
      <LineIcon name="look" :size="28" /><span>As the computer</span>
    </label>
    <label v-for="l in all" :key="l.id" :title="l.name">
      <input type="radio" name="look" :value="l.id" :checked="look === l.id" @change="look = l.id" />
      <svg width="28" height="28" viewBox="0 0 28 28" aria-hidden="true"><circle cx="14" cy="14" r="13" :fill="l.ground" stroke="currentColor" stroke-opacity=".5" /><path d="M14 1a13 13 0 0 1 0 26z" :fill="l.deep" /><circle cx="14" cy="14" r="5" :fill="l.warm" /></svg>
      <span :class="{ 'lib-hidden': !named }">{{ l.name }}</span>
    </label>
    <button v-if="look && !named" type="button" class="lib-auto" @click="look = ''">As the computer</button>
    <p v-if="theirs?.wrong" role="alert">{{ theirs.wrong }}</p>
  </fieldset>
</template>

<script setup lang="ts">
import { computed } from 'vue';
import LineIcon from '@/design/LineIcon.vue';
import { all, look, shown, theirs } from '@/design/looks';

defineProps<{ named?: boolean }>();

const name = computed(() => all.value.find((l) => l.id === shown.value)?.name ?? '');
</script>

<!-- Opens the filter, and says how much of it is on. -->
<template>
  <button type="button" class="pk-round pk-filter" :data-on="isOn ? '' : undefined" :aria-label="isOn ? `Filter, ${count(filter)} on` : 'Filter'" aria-haspopup="dialog" @click="sheetOpen = true"><PkIcon name="filter" :size="24" /><b v-if="isOn">{{ count(filter) }}</b></button>
</template>

<script setup lang="ts">
import { count } from './filter.ts';
import { filter, isOn, sheetOpen } from './filtering.ts';
import PkIcon from './PkIcon.vue';
</script>

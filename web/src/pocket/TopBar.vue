<!-- The top of each page: what the page puts at the left, then how it stands
     with the network. -->
<template>
  <header class="pk-top">
    <div class="pk-lead"><slot /></div>
    <a v-if="waiting.length" href="#/waiting" class="pk-unsent" :data-needs="waiting.some((w) => w.error) ? '' : undefined" :aria-label="`${waiting.length} not sent`"><PkIcon name="cut" />{{ waiting.length }}</a>
    <button v-if="online" type="button" class="pk-round" aria-label="Read again" :aria-disabled="!!busy" :data-busy="busy ? '' : undefined" @click="busy || refresh()"><PkIcon name="cloud" :size="24" /></button>
    <span v-else class="pk-round" aria-hidden="true"><PkIcon name="cut" :size="24" /></span>
    <slot name="end"><a href="#/settings" class="pk-round" aria-label="Settings"><PkIcon name="settings" :size="24" /></a></slot>
  </header>
  <p v-if="!online || problem" class="pk-state" role="status">{{ !online ? `Offline. ${updated ? `Your issues as of ${when(updated, true)}.` : ''}` : problem }}</p>
  <span v-else class="pk-sr" role="status">{{ busy ? `${busy}.` : updated ? `Read ${when(updated, true)}` : '' }}</span>
</template>

<script setup lang="ts">
import { when } from '@/when';
import PkIcon from './PkIcon.vue';
import { busy, online, problem, refresh, updated, waiting } from './state.ts';
</script>

<!-- Pocket: your issues of every organisation, on a phone, offline too
     (docs/guide/pocket.md). -->
<template>
  <div class="gb pk" :data-page="page || 'now'" :data-wide="wide && page === 'i' && route[3] !== 'read' ? '' : undefined">
    <main v-if="broken" class="pk-main"><h1 class="gb-h1">Nothing can be kept here</h1><p class="gb-note" data-needs>{{ broken }}</p></main>
    <template v-else-if="ready">
      <main v-if="!logins.length" class="pk-main"><SettingsView /></main>
      <ListPane v-else-if="['', 'board', 'search', 'r'].includes(page)" :at="route" />
      <main v-else-if="page === 'i' && !whole && !issues.has(keyOf(route[1] ?? '', Number(route[2])))" class="pk-main" />
      <ReadView v-else-if="page === 'i' && route[3] === 'read'" :key="`read ${issueKey}`" :repo="route[1] ?? ''" :number="Number(route[2])" />
      <template v-else-if="page === 'i'"><aside v-if="wide" class="pk-side" aria-label="The list"><ListPane :at="beside" /></aside><IssueView :key="issueKey" :repo="route[1] ?? ''" :number="Number(route[2])" :first="route[3] ?? ''" /></template>
      <template v-else>
        <TopBar><a class="pk-round" :href="from" aria-label="Back"><PkIcon name="back" :size="24" /></a></TopBar>
        <main class="pk-main">
          <SettingsView v-if="page === 'settings'" />
          <WaitingView v-else-if="page === 'waiting'" />
          <NewView v-else :key="route.join('/')" :to="route[1] ?? ''" />
        </main>
      </template>
      <PickBar v-if="picked" />
      <DockBar v-else-if="logins.length && page !== 'i' && page !== 'new'" :page="page" :to="route[1] ?? ''" />
      <PullDown v-if="logins.length && (page === '' || page === 'board')" />
      <FilterSheet v-if="sheetOpen" :page="page" :repo="page === 'r' ? (route[1] ?? '') : ''" />
      <ToastBar />
      <MoreSheet v-if="chosen" :key="chosen.key" :issue="chosen" />
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue';
import { picked, sheet } from './acts.ts';
import DockBar from './DockBar.vue';
import FilterSheet from './FilterSheet.vue';
import { sheetOpen } from './filtering.ts';
import IssueView from './IssueView.vue';
import ListPane from './ListPane.vue';
import MoreSheet from './MoreSheet.vue';
import NewView from './NewView.vue';
import PickBar from './PickBar.vue';
import PkIcon from './PkIcon.vue';
import PullDown from './PullDown.vue';
import ReadView from './ReadView.vue';
import SettingsView from './SettingsView.vue';
import ToastBar from './ToastBar.vue';
import TopBar from './TopBar.vue';
import WaitingView from './WaitingView.vue';
import { beside, from, route } from './route.ts';
import { asHere, broken, issues, logins, ready, whole } from './state.ts';
import { keyOf } from './types.ts';

// a tablet: the list stays beside the issue
const room = matchMedia('(min-width: 960px)');
const wide = ref(room.matches);
room.addEventListener('change', () => (wide.value = room.matches));
const page = computed(() => route.value[0] ?? '');
const issueKey = computed(() => `${route.value[1]} ${route.value[2]}`);
const chosen = computed(() => {
  const i = sheet.value === undefined ? undefined : issues.value.get(sheet.value);
  return i && asHere(i);
});
</script>

<!-- Pocket: your issues of every organisation, on a phone, offline too
     (docs/guide/pocket.md). -->
<template>
  <div class="gb pk" :data-page="page || 'now'">
    <main v-if="broken" class="pk-main"><h1 class="gb-h1">Nothing can be kept here</h1><p class="gb-note" data-needs>{{ broken }}</p></main>
    <template v-else-if="ready">
      <main v-if="!logins.length" class="pk-main"><SettingsView /></main>
      <NowView v-else-if="page === ''" />
      <BoardView v-else-if="page === 'board'" />
      <SearchView v-else-if="page === 'search'" />
      <main v-else-if="page === 'i' && !whole && !issues.has(keyOf(route[1] ?? '', Number(route[2])))" class="pk-main" />
      <ReadView v-else-if="page === 'i' && route[3] === 'read'" :key="`read ${issueKey}`" :repo="route[1] ?? ''" :number="Number(route[2])" />
      <IssueView v-else-if="page === 'i'" :key="issueKey" :repo="route[1] ?? ''" :number="Number(route[2])" :first="route[3] ?? ''" />
      <template v-else>
        <TopBar><a class="pk-round" :href="page === 'r' ? '#/search' : from" aria-label="Back"><PkIcon name="back" :size="24" /></a></TopBar>
        <main class="pk-main">
          <SettingsView v-if="page === 'settings'" />
          <WaitingView v-else-if="page === 'waiting'" />
          <NewView v-else-if="page === 'new'" :key="route.join('/')" :to="route[1] ?? ''" />
          <RepoView v-else :key="route.join('/')" :full="route[1] ?? ''" />
        </main>
      </template>
      <DockBar v-if="logins.length && page !== 'i' && page !== 'new'" :page="page" :to="route[1] ?? ''" />
      <PullDown v-if="logins.length && (page === '' || page === 'board')" />
      <FilterSheet v-if="sheetOpen" :page="page" :repo="page === 'r' ? (route[1] ?? '') : ''" />
      <ToastBar />
      <MoreSheet v-if="chosen" :key="chosen.key" :issue="chosen" />
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue';
import { sheet } from './acts.ts';
import BoardView from './BoardView.vue';
import DockBar from './DockBar.vue';
import FilterSheet from './FilterSheet.vue';
import { sheetOpen } from './filtering.ts';
import IssueView from './IssueView.vue';
import MoreSheet from './MoreSheet.vue';
import NewView from './NewView.vue';
import NowView from './NowView.vue';
import PkIcon from './PkIcon.vue';
import PullDown from './PullDown.vue';
import ReadView from './ReadView.vue';
import RepoView from './RepoView.vue';
import SearchView from './SearchView.vue';
import SettingsView from './SettingsView.vue';
import ToastBar from './ToastBar.vue';
import TopBar from './TopBar.vue';
import WaitingView from './WaitingView.vue';
import { from, route } from './route.ts';
import { asHere, broken, issues, logins, ready, whole } from './state.ts';
import { keyOf } from './types.ts';

const page = computed(() => route.value[0] ?? '');
const issueKey = computed(() => `${route.value[1]} ${route.value[2]}`);
const chosen = computed(() => {
  const i = sheet.value === undefined ? undefined : issues.value.get(sheet.value);
  return i && asHere(i);
});
</script>

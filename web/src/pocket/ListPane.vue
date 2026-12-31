<!-- A page that is a list, for its address. -->
<template>
  <BoardView v-if="at[0] === 'board'" />
  <SearchView v-else-if="at[0] === 'search'" />
  <template v-else-if="at[0] === 'r'">
    <TopBar><a class="pk-round" href="#/search" aria-label="Back"><PkIcon name="back" :size="24" /></a></TopBar>
    <main class="pk-main"><RepoView :key="at.join('/')" :full="at[1] ?? ''" /></main>
  </template>
  <NowView v-else />
</template>

<script setup lang="ts">
import BoardView from './BoardView.vue';
import NowView from './NowView.vue';
import PkIcon from './PkIcon.vue';
import RepoView from './RepoView.vue';
import SearchView from './SearchView.vue';
import TopBar from './TopBar.vue';

defineProps<{ at: string[] }>();
</script>

<!-- Pocket: your issues of every organisation, on a phone, offline too
     (docs/guide/pocket.md). -->
<template>
  <div class="gb pk">
    <header class="gb-rail pk-top">
      <a href="#/" class="pk-name" aria-label="All your issues"><img :src="'./git-board.svg'" alt="" width="28" height="28" /> <b>Pocket</b></a>
      <template v-if="logins.length">
        <a v-if="waiting.length" href="#/waiting" class="gb-pill" :data-needs="waiting.some((w) => w.error) ? '' : undefined">{{ waiting.length }} not sent</a>
        <a href="#/new" class="pk-round" aria-label="New issue"><LineIcon name="plus" :size="22" /></a>
        <a href="#/settings" class="pk-round" aria-label="Settings"><LineIcon name="settings" :size="22" /></a>
      </template>
    </header>
    <main v-if="broken" class="pk-main"><h1 class="gb-h1">Nothing can be kept here</h1><p class="gb-note" data-needs>{{ broken }}</p></main>
    <main v-else-if="ready" class="pk-main">
      <p v-if="logins.length" class="pk-state gb-dim" role="status">
        <span>{{ !online ? `Offline. ${updated ? `Your issues as of ${when(updated, true)}.` : ''}` : busy ? `${busy}.` : problem || (updated ? `Read ${when(updated, true)}` : '') }}</span>
        <button v-if="online && !busy" type="button" class="gb-btn" data-size="small" @click="refresh()">Read again</button>
      </p>
      <SettingsView v-if="!logins.length || page === 'settings'" />
      <WaitingView v-else-if="page === 'waiting'" />
      <NewView v-else-if="page === 'new'" :key="route.join('/')" :to="`${route[1]}/${route[2]}`" />
      <RepoView v-else-if="page === 'r'" :key="route.join('/')" :full="`${route[1]}/${route[2]}`" />
      <IssueView v-else-if="page === 'i'" :key="route.join('/')" :repo="`${route[1]}/${route[2]}`" :number="Number(route[3])" />
      <HomeView v-else />
    </main>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue';
import LineIcon from '@/design/LineIcon.vue';
import { when } from '@/when';
import HomeView from './HomeView.vue';
import IssueView from './IssueView.vue';
import NewView from './NewView.vue';
import RepoView from './RepoView.vue';
import SettingsView from './SettingsView.vue';
import WaitingView from './WaitingView.vue';
import { route } from './route.ts';
import { broken, busy, logins, online, problem, ready, refresh, updated, waiting } from './state.ts';

const page = computed(() => route.value[0]);
</script>

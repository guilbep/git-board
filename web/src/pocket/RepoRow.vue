<!-- A repository in a list: its face, what waits there, how much is open, and
     its pin. -->
<template>
  <li class="pk-repo">
    <a :href="hrefTo('r', repo.full)">
      <RepoIcon :repo="repo" />
      <span><b>{{ repo.name }}</b><small>{{ repo.error ?? sub }}</small></span>
      <span v-if="waits" class="gb-pill">{{ waits === 1 ? '1 waits' : `${waits} wait` }}</span>
      <i v-else-if="open"><span class="pk-sr">open: </span>{{ open }}</i>
    </a>
    <button type="button" class="pk-round" :aria-pressed="pins.includes(repo.full)" :aria-label="`Pin ${repo.name}`" @click="pin(repo.full)"><PkIcon name="pin" /></button>
  </li>
</template>

<script setup lang="ts">
import { computed } from 'vue';
import PkIcon from './PkIcon.vue';
import RepoIcon from './RepoIcon.vue';
import { hrefTo } from './route.ts';
import { counts, pin, pins } from './state.ts';
import type { Repo } from './types.ts';
import { lineOf } from './words.ts';

const props = defineProps<{ repo: Repo; owner?: boolean }>(); // owner: its list does not say whose it is
const waits = computed(() => counts.value.get(props.repo.full)?.waits ?? 0);
const open = computed(() => counts.value.get(props.repo.full)?.open ?? 0);
const sub = computed(() => lineOf(props.repo, props.owner));
</script>

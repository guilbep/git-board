<!-- A repository's issues. -->
<template>
  <h1 class="gb-h1 pk-title">{{ full.split('/').at(-1) }}</h1>
  <p class="gb-dim">{{ full.split('/').slice(0, -1).join('/') }}</p>
  <p v-if="repos.get(full)?.error" class="gb-note" data-needs>{{ repos.get(full)!.error }}</p>
  <div class="pk-owners" role="group" aria-label="Which issues">
    <button v-for="c in choices" :key="c.is" type="button" :aria-pressed="is === c.is" @click="is = c.is">{{ c.say }} <small>{{ c.list.length }}</small></button>
  </div>
  <p v-if="is === 'closed'" class="gb-dim">Those closed since this phone knows the repository.</p>
  <IssueRows v-if="list.length" :key="is" :list="list" />
  <div v-else class="gb-empty"><strong>None here.</strong></div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue';
import IssueRows from './IssueRows.vue';
import { here as all, latest, repos } from './state.ts';

const props = defineProps<{ full: string }>();
const is = ref('open');
const here = computed(() => all.value.filter((i) => i.repo === props.full).sort(latest));
const choices = computed(() => [
  { is: 'open', say: 'Open', list: here.value.filter((i) => i.open && !i.pull) },
  { is: 'pulls', say: 'Pull requests', list: here.value.filter((i) => i.open && i.pull) },
  { is: 'closed', say: 'Closed', list: here.value.filter((i) => !i.open) },
]);
const list = computed(() => choices.value.find((c) => c.is === is.value)!.list);
</script>

<!-- A repository: what it is, what one can do with it, and its issues. -->
<template>
  <header class="pk-about">
    <RepoIcon v-if="repo" :repo="repo" large />
    <div><h1 class="gb-h1 pk-title">{{ full.split('/').at(-1) }}</h1><p class="gb-dim">{{ full.split('/').slice(0, -1).join('/') }}</p></div>
  </header>
  <p v-if="repo?.about?.text">{{ repo.about.text }}</p>
  <p v-if="repo && lineOf(repo)" class="gb-dim">{{ lineOf(repo) }}</p>
  <p v-if="repo?.error" class="gb-note" data-needs>{{ repo.error }}</p>
  <div v-if="repo" class="pk-tiles">
    <button type="button" :aria-pressed="pins.includes(full)" @click="pin(full)"><span><PkIcon name="pin" /></span>{{ pins.includes(full) ? 'Pinned' : 'Pin' }}</button>
    <a href="#/board" @click="set({ ...none(), repo: full })"><span><PkIcon name="board" /></span>Board</a>
    <a :href="web" target="_blank" rel="noopener"><span><PkIcon name="forge" /></span>{{ forgeOf(full).say.split('.')[0] }}</a>
    <button type="button" :aria-pressed="hidden.includes(full)" @click="hide(full)"><span><PkIcon :name="hidden.includes(full) ? 'eye' : 'cut-eye'" /></span>{{ hidden.includes(full) ? 'Show it' : 'Hide' }}</button>
  </div>
  <button v-if="releases && !hidden.includes(full)" type="button" class="gb-btn pk-big pk-wide" aria-haspopup="dialog" @click="releasing = true"><PkIcon name="tag" />Release</button>
  <ReleaseSheet v-if="releasing" :repo="full" @close="releasing = false" />
  <p v-if="hidden.includes(full)" class="gb-note">It is hidden on this phone: Pocket does not read it, and it shows on no other page. At the end of Search you find it again.</p>
  <template v-else>
    <div class="pk-owners" role="group" aria-label="Which issues">
      <FilterButton />
      <button v-for="c in choices" :key="c.is" type="button" :aria-pressed="is === c.is" @click="is = c.is">{{ c.say }} <small>{{ c.list.length }}</small></button>
    </div>
    <FilterChips here />
    <p v-if="is === 'closed'" class="gb-dim">Those closed since this phone knows the repository.</p>
    <IssueRows v-if="list.length" :key="is" :list="list" />
    <div v-else class="gb-empty"><strong>None here.</strong></div>
  </template>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { forgeOf } from './forges.ts';
import { matches, none } from './filter.ts';
import FilterButton from './FilterButton.vue';
import FilterChips from './FilterChips.vue';
import { filter, ownerOf, set } from './filtering.ts';
import { hostOf } from './hosts.ts';
import IssueRows from './IssueRows.vue';
import PkIcon from './PkIcon.vue';
import { can } from './release.ts';
import ReleaseSheet from './ReleaseSheet.vue';
import RepoIcon from './RepoIcon.vue';
import { here as all, hidden, hide, latest, online, pin, pins, repos } from './state.ts';
import { lineOf } from './words.ts';

const props = defineProps<{ full: string }>();
const repo = computed(() => repos.value.get(props.full));
const web = computed(() => (hostOf(props.full) === 'github.com' ? `https://github.com/${props.full}` : `https://${props.full}`));
const releases = ref(false); // it has a workflow that makes one
const releasing = ref(false);
watch(online, async (yes) => yes && (releases.value ||= await can(props.full)), { immediate: true });
const is = ref('open');
const here = computed(() => all.value.filter((i) => matches(i, { ...filter, repo: props.full }, ownerOf)).sort(latest));
const choices = computed(() => [
  { is: 'open', say: 'Open', list: here.value.filter((i) => i.open && !i.pull) },
  { is: 'pulls', say: 'Pull requests', list: here.value.filter((i) => i.open && i.pull) },
  { is: 'closed', say: 'Closed', list: here.value.filter((i) => !i.open) },
]);
const list = computed(() => choices.value.find((c) => c.is === is.value)!.list);
</script>

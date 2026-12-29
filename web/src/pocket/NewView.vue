<!-- A new issue: a title is enough. -->
<template>
  <h1 class="gb-h1 pk-title">New issue</h1>
  <form class="pk-form" @submit.prevent="add">
    <div class="gb-field">
      <label for="pk-title">Title</label>
      <input id="pk-title" ref="first" v-model="title" type="text" autocomplete="off" enterkeyhint="done" />
    </div>
    <div class="gb-field">
      <label for="pk-repo">Repository</label>
      <div v-if="near.length > 1" class="pk-owners"><button v-for="r in near" :key="r" type="button" :aria-pressed="repo === r" @click="repo = r">{{ r.split('/').at(-1) }}</button></div>
      <select id="pk-repo" v-model="repo"><option v-for="r in list" :key="r" :value="r">{{ r }}</option></select>
    </div>
    <div class="gb-field">
      <label for="pk-body">Text</label>
      <WriteField id="pk-body" v-model="body" :rows="7" :repo="repo" />
      <small>You can leave it empty. Markdown works.</small>
    </div>
    <button type="submit" class="gb-btn pk-big" data-tone="main" :disabled="!title.trim() || !repo">{{ online ? 'Add it' : 'Keep it, and send it once online' }}</button>
  </form>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { draft } from './draft.ts';
import { go, hrefTo } from './route.ts';
import WriteField from './WriteField.vue';
import { online, put, repos, yours } from './state.ts';

const props = defineProps<{ to: string }>();
const title = draft('title');
const body = draft('body');
const lastRepo = draft('repo'); // where the last one went
const list = computed(() => [...repos.value.keys()].sort((a, b) => a.localeCompare(b)));
const repo = ref(repos.value.has(props.to) ? props.to : repos.value.has(lastRepo.value) ? lastRepo.value : (busiest() ?? list.value[0] ?? ''));
// the repositories of your latest issues, one press away
const near = computed(() => [...new Set([repo.value, lastRepo.value, ...yours.value.map((i) => i.repo)])].filter((r) => repos.value.has(r)).slice(0, 4));
// none yet: where the latest of your issues is
function busiest() {
  return yours.value[0]?.repo;
}
const first = ref<HTMLInputElement | null>(null);
onMounted(() => first.value?.focus());

async function add() {
  if (!title.value.trim() || !repo.value) return;
  await put({ kind: 'new', repo: repo.value, title: title.value.trim(), body: body.value });
  lastRepo.value = repo.value;
  title.value = body.value = '';
  go(online.value ? hrefTo('r', repo.value) : '#/waiting');
}
</script>

<!-- One issue: its text, its comments, and what you add. -->
<template>
  <div v-if="!issue" class="gb-empty"><strong>This issue is not on this phone.</strong><a class="gb-btn" :href="forgeOf(repo).web(repo, number, number < 0)" target="_blank" rel="noopener">Open it on {{ forgeOf(repo).say }}</a></div>
  <template v-else>
    <p class="gb-mono"><a :href="hrefTo('r', repo)">{{ repo }}</a> {{ sayNumber(number) }}</p>
    <h1 class="gb-h1 pk-title">{{ issue.title }}</h1>
    <p class="gb-dim">{{ issue.pull ? 'Pull request, ' : '' }}{{ open ? 'Open' : 'Closed' }}<template v-if="turned"> (not sent)</template> · by {{ issue.author }}, {{ when(issue.created) }}<template v-if="issue.assignees.length"> · for {{ issue.assignees.join(', ') }}</template></p>
    <p v-if="issue.labels.length" class="pk-labels"><span v-for="l in issue.labels" :key="l.name" class="gb-tag">{{ l.name }}</span></p>
    <EditForm v-if="editing" :issue="issue" @done="editing = false" />
    <div v-else class="pk-acts"><button type="button" class="gb-btn" data-size="small" @click="editing = true">Change it</button><span v-if="changes" class="gb-dim pk-mid">Your changes are not sent</span></div>
    <div class="gb-prose pk-text" v-html="clean(issue.html, repo) || 'No text.'" />

    <PullPart v-if="issue.pull" :issue="issue" :here="here" />

    <h2 class="gb-h2">Comments <span class="gb-dim pk-count">{{ issue.comments }}</span></h2>
    <p v-if="missing" class="gb-dim" role="status">{{ missing }}</p>
    <article v-for="c in talked?.list ?? []" :key="c.id" class="pk-comment">
      <p><b>{{ c.author }}</b> <span class="gb-dim">{{ when(c.created, true) }}</span></p>
      <div class="gb-prose" v-html="clean(c.html, repo)" />
    </article>
    <article v-for="w in mineHere" :key="w.id" class="pk-comment">
      <p><b>You</b> <span class="gb-dim">not sent</span></p>
      <p class="pk-plain">{{ w.body }}</p>
    </article>

    <form class="gb-field" @submit.prevent="add">
      <label for="pk-say">Add a comment</label>
      <WriteField id="pk-say" v-model="text" :rows="4" :repo="repo" :here="here" />
      <div class="pk-acts">
        <button type="submit" class="gb-btn" data-tone="main" :disabled="!text.trim()">Comment</button>
        <button v-if="!issue.pull" type="button" class="gb-btn" @click="turn">{{ open ? 'Close the issue' : 'Open it again' }}</button>
      </div>
    </form>
    <p><a :href="forgeOf(repo).web(repo, number, issue.pull)" target="_blank" rel="noopener">See it on {{ forgeOf(repo).say }}</a></p>
  </template>
</template>

<script setup lang="ts">
import { computed, ref, shallowRef, watch } from 'vue';
import { when } from '@/when';
import { clean } from './clean.ts';
import EditForm from './EditForm.vue';
import { draft } from './draft.ts';
import { forgeOf } from './forges.ts';
import { hrefTo } from './route.ts';
import PullPart from './PullPart.vue';
import WriteField from './WriteField.vue';
import { asHere, issues, online, put, readTalk, sending, sent, take, talk, waiting } from './state.ts';
import { keyOf, sayNumber, type Talk } from './types.ts';

const props = defineProps<{ repo: string; number: number }>();
const key = computed(() => keyOf(props.repo, props.number));
const issue = computed(() => {
  const i = issues.value.get(key.value);
  return i && asHere(i);
});
const editing = ref(false);
const changes = computed(() => waiting.value.some((w) => w.kind === 'edit' && w.repo === props.repo && w.number === props.number));
const talked = shallowRef<Talk>();
const why = ref('');
const text = draft(`comment ${key.value}`);

const here = computed(() => [...new Set([...(talked.value?.list ?? []).map((c) => c.author).reverse(), issue.value?.author ?? '', ...(issue.value?.assignees ?? [])])].filter(Boolean));
const mineHere = computed(() => waiting.value.filter((w) => w.kind === 'comment' && w.repo === props.repo && w.number === props.number) as { id: string; body: string }[]);
const turned = computed(() => waiting.value.findLast((w) => w.kind === 'state' && w.repo === props.repo && w.number === props.number) as { id: string; open: boolean } | undefined);
const open = computed(() => turned.value?.open ?? issue.value?.open);
const missing = computed(() => {
  const n = (issue.value?.comments ?? 0) - (talked.value?.list.length ?? 0);
  if (n <= 0) return '';
  return why.value || !online.value ? `${n} ${n === 1 ? 'comment is' : 'comments are'} not on this phone. ${why.value || 'They come once you are online.'}` : 'Reading the comments.';
});

async function read() {
  why.value = '';
  talked.value ??= await talk(key.value);
  if (!issue.value) return;
  try {
    talked.value = await readTalk(issue.value);
  } catch (e) {
    why.value = e instanceof Error ? e.message : '';
  }
}
watch([sent, online], () => void read(), { immediate: true });

async function add() {
  if (!text.value.trim()) return;
  await put({ kind: 'comment', repo: props.repo, number: props.number, body: text.value });
  text.value = '';
}
// closed, then opened again before it was sent: nothing to send
async function turn() {
  if (turned.value && turned.value.id !== sending.value) return take(turned.value.id);
  await put({ kind: 'state', repo: props.repo, number: props.number, open: !open.value });
}
</script>

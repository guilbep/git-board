<!-- The organizations that a person added: what each has, how old that is, and
     the acts on it. Each one says what it does before it does it. -->
<template>
  <section v-if="job?.adding && !job.running" ref="asked" class="gb-note lib-asked" role="group" tabindex="-1" :aria-label="`Add ${job.place}?`">
    <strong>Add {{ job.place }}?</strong>
    <p>{{ job.says }}</p>
    <details v-if="job.adding.refused.length"><summary>{{ job.adding.refused.length }} without a folder</summary><ul class="lib-lines"><li v-for="x in job.adding.refused" :key="x">{{ x }}</li></ul></details>
    <p v-if="error" role="alert">{{ error }}</p>
    <div class="lib-adds">
      <button type="button" class="gb-btn" data-tone="main" :disabled="busy" @click="act(async () => { await addOrganization(job!.place); $emit('changed'); })">Add it</button>
      <button type="button" class="gb-btn" @click="$emit('stop')">Cancel</button>
    </div>
  </section>
  <section v-if="job?.syncing && !job.running" ref="asked" class="gb-note lib-asked" role="group" tabindex="-1" :aria-label="`Sync ${job.place}?`">
    <strong>Sync {{ job.place }}?</strong>
    <p>{{ job.says }}</p>
    <details v-for="x in job.syncing.sends" :key="x.repository" :open="job.syncing.sends.length <= 5"><summary>{{ x.repository }}</summary><ul class="lib-lines"><li v-for="l in x.lines" :key="l">{{ l.trim() }}</li><li v-for="l in x.details" :key="l">{{ l.trim() }}</li></ul></details>
    <details v-if="job.syncing.failed.length"><summary>{{ job.syncing.failed.length }} not looked at</summary><ul class="lib-lines"><li v-for="x in job.syncing.failed" :key="x">{{ x }}</li></ul></details>
    <p v-if="error" role="alert">{{ error }}</p>
    <div class="lib-adds">
      <button v-if="job.syncing.boards" type="button" class="gb-btn" data-tone="main" :disabled="busy" @click="act(async () => { await syncHome(job!.place, true); $emit('changed'); })">Sync {{ plural(job.syncing.boards, 'board', 'boards') }}</button>
      <button type="button" class="gb-btn" @click="$emit('stop')">{{ job.syncing.boards ? 'Cancel' : 'Close' }}</button>
    </div>
  </section>
  <article v-for="o in rows" :key="o.place" class="lib-org">
    <div>
      <h2 class="gb-h2">{{ o.place }}</h2>
      <p v-if="o.repositories">{{ countsOf(o) }}</p>
      <p v-if="o.problem" class="lib-wrong"><LineIcon name="warn" :size="16" /> {{ o.problem }}</p>
      <p class="gb-dim">{{ whenOf(o) }}{{ o.later ? ` ${sentence(o.later)}.` : '' }}</p>
    </div>
    <div class="lib-adds">
      <button v-if="o.repositories" type="button" class="gb-btn" @click="$emit('show', o.place)">See its repositories</button>
      <button v-if="o.repositories" type="button" class="gb-btn" :aria-label="`Get all the code of ${o.place}`" :disabled="busyJob" @click="$emit('all', o.place)">Get all the code</button>
      <button v-if="o.boards" type="button" class="gb-btn" :aria-label="`Sync all the boards of ${o.place}`" :disabled="busyJob" @click="$emit('sync', o.place)">Sync all</button>
      <button type="button" class="gb-btn" :aria-label="`Refresh ${o.place}`" :disabled="busyJob" @click="$emit('refresh', o.place)">Refresh</button>
      <button type="button" class="gb-btn" :aria-label="`Remove ${o.place}`" :disabled="busyJob" @click="$emit('remove', o.place)">Remove</button>
    </div>
  </article>
  <div v-if="!rows.length && !job?.running && !job?.adding" class="gb-empty">
    <strong>No organization yet.</strong>
    <span class="gb-dim">Add a GitHub organization, a GitLab group or your own account. All of its repositories then show in the Library with their issues, before you get any code. Nothing is written there.</span>
  </div>
  <label v-if="rows.length" class="gb-check"><input v-model="auto" type="checkbox" /><span>Refresh every 15 minutes<small>While you look at this page, and by the app.</small></span></label>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue';
import { addOrganization, syncHome, type HomeJob, type HomeOrganization } from '@/api/home';
import LineIcon from '@/design/LineIcon.vue';
import { ago } from '@/work';
import { useAct } from './act';
import { plural, sentence } from './words';

const props = defineProps<{ rows: HomeOrganization[]; job: HomeJob | undefined }>();
defineEmits<{ changed: []; stop: []; show: [place: string]; all: [place: string]; refresh: [place: string]; sync: [place: string]; remove: [place: string] }>();
const auto = defineModel<boolean>('auto', { required: true });
const asked = ref<HTMLElement | null>(null);
const { busy, error, act } = useAct();
const busyJob = computed(() => !!props.job?.running);
const countsOf = (o: HomeOrganization) => [plural(o.repositories, 'repository', 'repositories'), `${o.boards} with a board`, o.archived && `${o.archived} archived`].filter(Boolean).join(', ');
const since = (at: string) => ago(at).replace(/\d.*/, '$& ago');
const whenOf = (o: HomeOrganization) => {
  if (Date.parse(o.refreshed) > 0) return o.problem ? `You see the state of ${since(o.refreshed)}.` : `Refreshed ${since(o.refreshed)}.`;
  return o.repositories ? 'Its boards were never all read.' : '';
};
watch(() => !!(props.job?.adding ?? props.job?.syncing) && !props.job.running, (is) => is && void nextTick(() => asked.value?.focus()), { immediate: true });
</script>

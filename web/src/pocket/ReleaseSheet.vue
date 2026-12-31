<!-- A release: the version, what is in it, and how far it is. -->
<template>
  <SheetBox :say="`Release ${name}`" @close="emit('close')">
    <template v-if="run">
      <b class="pk-sheet-title" role="status">{{ run.is === 'done' ? `${version || 'It'} is released` : run.is === 'failed' ? 'It stopped' : `Releasing ${version}` }}</b>
      <div class="pk-goes"><RingPart :part="run.is === 'done' ? 1 : Math.max(0.04, run.part)" :size="72" /><p>{{ run.is === 'done' ? 'The downloads are there. What else the workflow starts can take some minutes more.' : run.is === 'failed' ? `At “${run.step || 'the start'}”. Its page says why.` : run.step || 'It starts.' }}</p></div>
      <p v-if="run.is === 'running'" class="gb-dim">You can close this: it goes on at GitHub.</p>
      <div class="pk-two">
        <button v-if="run.is !== 'running'" type="button" class="gb-btn pk-big" @click="again">Another one</button>
        <a v-if="run.is === 'done'" class="gb-btn pk-big" data-tone="main" :href="`https://github.com/${repo}/releases${version ? `/tag/v${version}` : ''}`" target="_blank" rel="noopener">See it</a>
        <a v-else class="gb-btn pk-big" :href="run.url" target="_blank" rel="noopener noreferrer">Its page</a>
      </div>
    </template>
    <template v-else>
      <b class="pk-sheet-title">Release {{ name }}</b>
      <p v-if="!p && !wrong" class="gb-dim" role="status">{{ online ? 'Reading what is new' : 'A release needs a network' }}</p>
      <template v-if="p">
        <div class="pk-owners pk-wrap" role="group" aria-label="The version"><button v-for="n in nexts(p.tag)" :key="n.version" type="button" :aria-pressed="version === n.version" @click="version = n.version">{{ n.version }} <small>{{ n.say }}</small></button></div>
        <section v-if="p.count" aria-label="What is in it">
          <h2 class="pk-h">{{ p.tag ? `Since ${p.tag}` : 'The first one' }} <span v-if="p.came.length">{{ p.came.length }}</span></h2>
          <ul class="pk-came"><li v-for="(c, n) in all ? p.came : p.came.slice(0, 5)" :key="n">{{ c }}</li></ul>
          <button v-if="!all && p.came.length > 5" type="button" class="gb-btn" @click="all = true">Show all</button>
        </section>
        <p :class="failed ? 'gb-note' : 'gb-dim'" :data-needs="failed ? '' : undefined">{{ stands }}</p>
      </template>
      <p v-if="wrong" class="gb-note" data-needs role="alert">{{ wrong }}</p>
      <div v-if="sure" class="pk-two"><button type="button" class="gb-btn pk-big" @click="sure = false">Cancel</button><button type="button" class="gb-btn pk-big" data-tone="needs" :disabled="!ready" @click="press">Release {{ version }}</button></div>
      <SlideTo v-else-if="p" icon="tag" :disabled="!ready" @done="press" @ask="sure = true">{{ busy ? 'Starting it' : `Release ${version}` }}</SlideTo>
      <button v-if="wrong && !busy" type="button" class="gb-btn pk-big" @click="look">Look again</button>
    </template>
  </SheetBox>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, shallowRef } from 'vue';
import { draft } from './draft.ts';
import { plan, runOf, running, start, type Plan, type Run } from './release.ts';
import RingPart from './RingPart.vue';
import SheetBox from './SheetBox.vue';
import SlideTo from './SlideTo.vue';
import { online } from './state.ts';
import { nexts } from './version.ts';

const props = defineProps<{ repo: string }>();
const emit = defineEmits<{ close: [] }>();
const name = props.repo.split('/').at(-1)!;
const p = shallowRef<Plan>();
const run = shallowRef<Run>();
const version = ref('');
const wrong = ref('');
const busy = ref(false);
const sure = ref(false);
const all = ref(false);
const began = draft(`release ${props.repo}`); // the run that this phone began, and its version
const say = (e: unknown) => (e instanceof Error ? e.message : String(e));

const names = (is: string) => [...new Set((p.value?.checks ?? []).filter((c) => c.is === is).map((c) => c.name))].join(', ');
const failed = computed(() => names('failed'));
const stands = computed(() => {
  const x = p.value!;
  if (!x.may) return 'You may not release in this repository.';
  if (!x.count) return `Nothing is new since ${x.tag}.`;
  return failed.value ? `On ${x.branch} these failed: ${failed.value}.` : names('running') ? `The checks of ${x.branch} still run: ${names('running')}.` : x.checks.length ? `All checks of ${x.branch} passed.` : `No check ran on ${x.branch}.`;
});
const ready = computed(() => online.value && !busy.value && !!p.value?.may && p.value.count !== 0 && !names('running'));

let timer = 0;
let gone = false;
async function follow(id: number): Promise<void> {
  try {
    run.value = await runOf(props.repo, id);
  } catch (e) {
    run.value ??= { id, is: 'running', part: 0, step: say(e), url: `https://github.com/${props.repo}/actions/runs/${id}` };
  }
  if (!gone && run.value.is === 'running') timer = window.setTimeout(() => void follow(id), 4000);
}
async function look(): Promise<void> {
  wrong.value = '';
  p.value = undefined;
  try {
    const id = await running(props.repo);
    if (id) {
      const [mine, v] = began.value.split(' ');
      version.value = mine === String(id) ? v! : '';
      return void (await follow(id));
    }
    p.value = await plan(props.repo);
    version.value = nexts(p.value.tag)[0]!.version;
  } catch (e) {
    wrong.value = say(e);
  }
}
async function press(): Promise<void> {
  sure.value = false;
  busy.value = true;
  wrong.value = '';
  try {
    const id = await start(props.repo, p.value!, version.value);
    began.value = `${id} ${version.value}`;
    await follow(id);
  } catch (e) {
    wrong.value = say(e);
    p.value = undefined; // looked at again before it is pressed again
  }
  busy.value = false;
}
function again() {
  run.value = undefined;
  void look();
}
onMounted(look);
onUnmounted(() => {
  gone = true;
  clearTimeout(timer);
});
</script>

<!-- Home's organizations (docs/guide/home.md): those that a person added,
     each with what its forge said last, and the work that asks a forge: one
     at a time, which says what it does before it does it. -->
<template>
  <section aria-labelledby="home-orgs">
    <h2 id="home-orgs" ref="title" class="h5" tabindex="-1">Organizations <span v-if="rows.length" class="home-n">{{ rows.length }}</span>
      <button v-if="rows.length && !adding" ref="opener" type="button" class="gb-linkbtn home-all" @click="begin">Add an organization</button>
    </h2>
    <template v-if="!rows.length && !adding && !question && !job?.running">
      <p class="gb-hint">Add a GitHub organization, a GitLab group or your own account: home lists its repositories and fetches their boards. It only reads there.</p>
      <button ref="opener" type="button" class="epfl-btn epfl-btn-secondary epfl-btn-sm" @click="begin">Add an organization</button>
    </template>

    <p v-if="said || job?.error" class="gb-error" role="alert">{{ said || `${job?.place || 'The refresh'}: ${job?.error}` }}
      <button v-if="!said" type="button" class="gb-linkbtn" @click="forget">Close</button>
    </p>

    <form v-if="adding && !question && !job?.running" class="home-add" @submit.prevent="look">
      <label class="epfl-label" for="home-org">Organization, group or account</label>
      <input id="home-org" ref="field" v-model="name" class="epfl-input" placeholder="github.com/lab-a" aria-describedby="home-org-hint" autocomplete="off" autocapitalize="off" spellcheck="false" required />
      <p id="home-org-hint" class="gb-hint">With its host. Nothing is made before you say yes.</p>
      <template v-if="unknown">
        <label class="epfl-label" for="home-kind">What kind of forge is {{ host }}?</label>
        <select id="home-kind" v-model="kind" class="epfl-select" required>
          <option value="" disabled>Choose</option>
          <option value="github">GitHub</option>
          <option value="gitlab">GitLab</option>
          <option value="forgejo">Forgejo or Gitea</option>
        </select>
      </template>
      <div class="home-acts">
        <button type="submit" class="epfl-btn epfl-btn-primary epfl-btn-sm" :disabled="busy">Look at it</button>
        <button type="button" class="epfl-btn epfl-btn-secondary epfl-btn-sm" @click="close">Cancel</button>
      </div>
    </form>

    <div v-if="question" ref="asked" class="home-ask" role="group" tabindex="-1" :aria-label="question.title">
      <p class="home-title">{{ question.title }}</p>
      <p>{{ question.says }}</p>
      <details v-if="question.list.length">
        <summary>{{ question.of }}</summary>
        <ul><li v-for="x in question.list" :key="x">{{ x }}</li></ul>
      </details>
      <div class="home-acts">
        <button type="button" class="epfl-btn epfl-btn-primary epfl-btn-sm" :disabled="busy" @click="question.yes">{{ question.act }}</button>
        <button type="button" class="epfl-btn epfl-btn-secondary epfl-btn-sm" @click="question.no">Cancel</button>
      </div>
    </div>

    <div v-if="job?.running" class="home-bar">
      <span role="status">{{ doing }}</span>
      <span v-if="job.total" aria-hidden="true">{{ job.done }} of {{ job.total }}</span>
      <button type="button" class="epfl-btn epfl-btn-secondary epfl-btn-sm" @click="stop">Stop</button>
    </div>

    <p v-if="waiting" class="home-bar" role="status">{{ waiting }}</p>

    <ul v-if="rows.length" class="home-rows">
      <li v-for="o in rows" :key="o.place" class="home-org">
        <span class="home-main">
          <a v-if="o.repositories" class="home-title" :href="`#/${o.place}`">{{ o.place }}</a>
          <span v-else class="home-title">{{ o.place }}</span>
          <span v-if="o.repositories" class="home-asked">{{ countsOf(o) }}</span>
          <span v-if="o.problem" class="home-asked"><GbIcon name="warn" small /> {{ o.problem }}</span>
          <span v-if="o.later" class="gb-hint">{{ o.later.charAt(0).toUpperCase() + o.later.slice(1) }}.</span>
          <span class="gb-hint">{{ whenOf(o) }}</span>
        </span>
        <span v-if="o.repositories || !o.problem" class="home-acts">
          <button type="button" class="gb-linkbtn" :aria-label="`Refresh ${o.place}`" :disabled="busy || job?.running" @click="act(() => refreshHome(o.place))">Refresh</button>
          <button type="button" class="gb-linkbtn" :aria-label="`Remove ${o.place}`" :disabled="busy || job?.running" @click="ask(o.place)">Remove</button>
        </span>
      </li>
    </ul>
    <label v-if="rows.length" class="home-auto"><input v-model="auto" type="checkbox" /> Refresh every 15 minutes while this page is seen, and by the app</label>
  </section>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue';
import GbIcon from '@/components/GbIcon.vue';
import { addOrganization, lookAtOrganization, refreshAlone, refreshHome, removeOrganization, stopHome, type HomeJob, type HomeOrganization, type HomeRemoving } from '@/api/home';
import { ago } from '@/work';

const props = defineProps<{ rows: HomeOrganization[]; alone: boolean; job: HomeJob | undefined }>();
const emit = defineEmits<{ changed: []; failed: [e: unknown] }>();

const adding = ref(false); // the form
const name = ref('');
const kind = ref('');
const removing = ref<HomeRemoving | null>(null);
const said = ref(''); // why the last act was refused
const busy = ref(false);
const waiting = ref(''); // what takes some seconds and is no job
const title = ref<HTMLElement | null>(null);
const opener = ref<HTMLElement | null>(null);
const field = ref<HTMLElement | null>(null);
const asked = ref<HTMLElement | null>(null);

const host = computed(() => name.value.trim().replace(/^https:\/\//, '').split('/')[0] ?? '');
const unknown = computed(() => /[.:]/.test(host.value) && host.value.toLowerCase() !== 'github.com' && !host.value.split('.')[0]!.toLowerCase().includes('gitlab'));
const plural = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;
const countsOf = (o: HomeOrganization) => [plural(o.repositories, 'repository', 'repositories'), `${o.boards} with a board`, o.archived && `${o.archived} archived`].filter(Boolean).join(' · ');
const since = (at: string) => ago(at).replace(/\d.*/, '$& ago');
const whenOf = (o: HomeOrganization) => {
  if (Date.parse(o.refreshed) > 0) return o.problem ? `You see the state of ${since(o.refreshed)}` : `Refreshed ${since(o.refreshed)}`;
  return o.repositories ? 'Its boards were never all read' : '';
};
const doing = computed(() => {
  const j = props.job!;
  const what = { look: 'Looking at', add: 'Adding', refresh: 'Refreshing', get: 'Getting the code of', clone: 'Getting the code of', fork: 'Forking' }[j.kind];
  return `${what} ${j.place || 'your organizations'}${j.doing ? `: ${j.doing}` : '…'}`;
});

// what waits for a yes: a look that ended, or a removal
const question = computed(() => {
  const j = props.job;
  const r = removing.value;
  if (r) return { title: `Remove ${r.place}?`, says: r.says, of: `${plural(r.kept.length, 'folder stays', 'folders stay')}`, list: r.kept.map((k) => `${k.path}: ${k.why}`), act: 'Remove it', yes: remove, no: () => { removing.value = null; rest(); } };
  if (j?.adding && !j.running) return { title: `Add ${j.place}?`, says: j.says ?? '', of: `${j.adding.refused.length} without a folder`, list: j.adding.refused, act: 'Add it', yes: () => { rest(); return act(() => addOrganization(j.place)); }, no: forget };
  return null;
});
watch(() => question.value?.title, (is) => is && void nextTick(() => asked.value?.focus()));
watch(() => props.job?.kind === 'add' && !props.job.running && !props.job.error, (is) => is && (name.value = kind.value = '', adding.value = false), { immediate: true });

async function act(what: () => Promise<unknown>) {
  busy.value = true;
  said.value = '';
  try {
    await what();
  } catch (e) {
    said.value = e instanceof Error ? e.message : String(e);
    emit('failed', e);
  }
  busy.value = false;
  emit('changed');
}
function begin() {
  adding.value = true;
  void nextTick(() => field.value?.focus());
}
function close() {
  adding.value = false;
  said.value = '';
  void nextTick(() => opener.value?.focus());
}
const look = () => act(() => lookAtOrganization(name.value, unknown.value ? kind.value : ''));
// a button that goes hands its focus to the part's title
const rest = () => title.value?.focus({ preventScroll: true });
function stop() {
  rest();
  return act(stopHome);
}
async function ask(place: string) {
  waiting.value = `Looking at the folders of ${place}…`;
  await act(async () => (removing.value = await removeOrganization(place)));
  waiting.value = '';
}
async function remove() {
  const { place } = removing.value!;
  removing.value = null;
  waiting.value = `Deleting the folders that home made for ${place}…`;
  rest();
  let stays = '';
  await act(async () => (stays = (await removeOrganization(place, true)).stays ?? ''));
  waiting.value = '';
  if (stays) said.value = stays;
}
async function forget() {
  await act(stopHome);
  close();
}

// the refresh by itself: only for a page that is seen, and never over a
// question that waits
const EACH = 15 * 60_000;
const auto = computed({ get: () => props.alone, set: (on) => void refreshAlone(on).then(() => emit('changed'), (e: unknown) => emit('failed', e)) });
let last = 0;
watch(() => props.rows, (rows) => {
  const of = rows.filter((o) => o.repositories);
  const now = Date.now();
  if (!auto.value || document.hidden || !of.length || props.job?.running || question.value || now - Math.max(last, ...of.map((o) => Date.parse(o.tried))) < EACH) return;
  last = now;
  refreshHome().then(() => emit('changed'), () => {}); // one that is refused is tried the next time
}, { immediate: true });
</script>

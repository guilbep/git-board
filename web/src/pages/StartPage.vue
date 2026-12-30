<!-- The Start page: a new board's first run (ADR 0003, section 7).
     It reads the board's state (GET /api/state) and walks
     five steps: who you are, what you want, log in, check the first run,
     run it. Each step writes one decision, through the routes the Settings
     pages use, and the page never shows a terminal command. The board
     opens here while it is new and empty, until you skip or finish. -->
<template>
  <AppHeader :views="viewNames" />
  <main class="gb-page gb-start">
    <div class="gb-eyebrow">Start</div>
    <h1 class="h3">Set up this board</h1>
    <p class="gb-lead">Five steps, each one optional. You can change every choice later in Settings.</p>
    <p v-if="error" class="gb-alert gb-alert-danger" role="alert">{{ error }}</p>

    <!-- what goes with this clone's folder: before a new clone, or a start over -->
    <div v-if="st?.findings_here" class="gb-alert gb-alert-warning gb-start-here" data-testid="findings-here">
      <p v-if="here + notes">{{ onlyHere(here, notes) }}. If the clone goes, they go:
        <template v-for="(f, i) in st.findings_here.filter((f) => f.findings || f.notes)" :key="f.issue"><template v-if="i">, </template><template v-if="f.gone">{{ f.issue.slice(0, 8) }}, an issue the board no longer has</template><router-link v-else :to="`/issues/${f.issue}`">{{ f.number || f.issue.slice(0, 8) }}</router-link></template>.
      </p>
      <p v-for="f in st.findings_here.filter((f) => f.problem)" :key="f.issue">{{ f.problem }}</p>
      <p v-if="st.findings_place && here + notes">They are not yet in the private place {{ st.findings_place.name }}{{ st.findings_place.read_at ? `, read ${new Date(st.findings_place.read_at).toLocaleString()}` : '' }}.<template v-if="st.findings_place.problem"> It does not work: {{ st.findings_place.problem }}.</template></p>
    </div>

    <ol v-if="st" class="gb-start-steps">
      <!-- 1. who you are -->
      <li class="gb-start-step" :class="{ done: st.me.state === 'chosen' }">
        <h2 class="h5">1. Who you are</h2>
        <p v-if="st.me.state === 'chosen'" class="gb-hint" data-testid="me-done">You write as <b>{{ myName }}</b>.</p>
        <IdentityChooser v-else />
      </li>

      <!-- 2. what you want -->
      <li class="gb-start-step" :class="{ done: !!goal && goalDone }">
        <h2 class="h5">2. What you want</h2>
        <div class="gb-opts gb-start-goals" role="radiogroup" aria-label="What you want">
          <label v-for="g in goals" :key="g.id" class="gb-opt" :class="{ on: goal === g.id }">
            <input v-model="goal" type="radio" name="start-goal" :value="g.id" />
            <span><b>{{ g.name }}</b><br /><span class="gb-hint">{{ g.hint }}</span></span>
          </label>
        </div>

        <div v-if="goal" class="gb-start-goal" data-testid="goal-panel">
          <template v-if="goal === 'see' || goal === 'both' || goal === 'backup'">
            <p v-for="f in st.forges" :key="f.name" class="gb-start-row" data-testid="goal-forge">
              <span><b>{{ f.name }}</b> · {{ f.project }}: {{ wayWords(f.way) }}<template v-if="f.discovered">, found in your git remotes</template></span>
              <button v-if="goal !== 'backup' && f.way !== wantWay" type="button" class="gb-btn gb-btn-sm" :disabled="busy" @click="setWay(f.name, wantWay)">
                Make it {{ wayWords(wantWay) }}
              </button>
            </p>
            <p v-if="goalDone" class="gb-hint" data-testid="goal-done">Done: {{ goalDoneWords }}</p>
            <button v-else type="button" class="gb-btn gb-btn-primary gb-btn-sm" @click="adding = true">
              {{ goal === 'backup' ? 'Add the backup forge' : 'Add the forge' }}
            </button>
            <AddForgeDialog v-model="adding" :found="foundAsSync" :way="wantWay" @added="reload" />
          </template>
          <p v-else-if="goal === 'markdown'">
            The issues become Markdown files in a folder of the repository, which you edit with any text editor.
            <router-link to="/settings/datastore">Open Settings › Datastore</router-link>: copy the board into a folder, then keep it there.
            For a copy once, <a :href="markdownExportURL()" download data-testid="md-export">download the issues as Markdown</a>.
          </p>
          <p v-else-if="goal === 'project'">
            The fields live in the columns of a GitHub Project.
            <router-link to="/settings/sync">Open Settings › Sync</router-link> and name it: its owner and number.
          </p>
        </div>

        <p v-if="st.file.state === 'none'" class="gb-hint gb-start-file">
          This board has no project file yet, and the defaults hold. The settings you change write <code>.git-board.toml</code>: commit it to share it with your team.
        </p>
        <div v-if="st.file.state === 'none'" class="gb-start-row" data-testid="template">
          <label class="gb-hint" for="start-template">Start from</label>
          <select id="start-template" v-model="template" class="gb-input gb-start-input" :disabled="busy">
            <option v-for="t in templates" :key="t.id" :value="t.id">{{ t.name }}</option>
          </select>
          <input v-if="template === 'other'" v-model="templateAt" class="gb-input gb-start-input" placeholder="https://… or a file path" aria-label="The template's URL or path" spellcheck="false" :disabled="busy" />
          <button type="button" class="gb-btn gb-btn-sm" :disabled="busy || (template === 'other' && !templateAt.trim())" @click="writeFile">
            {{ template === '' ? 'Write the default file now' : 'Write the file now' }}
          </button>
          <p class="gb-hint gb-start-wide" data-testid="template-hint">{{ templates.find((t) => t.id === template)?.hint }}</p>
        </div>
      </li>

      <!-- 3. log in -->
      <li class="gb-start-step" :class="{ done: !needToken && st.forges.length > 0 }">
        <h2 class="h5">3. Log in</h2>
        <p v-if="!st.forges.length" class="gb-hint">No forge yet: step 2 adds one.</p>
        <p v-else-if="!needToken" class="gb-hint" data-testid="tokens-done">A token is found for every forge.</p>
        <ForgeTokens v-else @changed="reload" />
      </li>

      <!-- 4. check the first run, 5. run it -->
      <li class="gb-start-step" :class="{ done: ranAll }">
        <h2 class="h5">4. Check the first run</h2>
        <p v-if="!syncable.length" class="gb-hint">Nothing to run yet: a forge with a token comes first.</p>
        <template v-else>
          <p class="gb-hint">A check reads the forges and writes nothing: it says what the run will do.</p>
          <button type="button" class="gb-btn gb-btn-sm" :disabled="running" data-testid="check" @click="go(true)">{{ running && run?.dry_run ? 'Checking…' : 'Check' }}</button>
          <p v-if="checked" class="gb-start-report" role="status" data-testid="check-report">The check: {{ reportWords(checked.report) || 'nothing to change' }}.</p>
        </template>
      </li>
      <li class="gb-start-step" :class="{ done: ranAll }">
        <h2 class="h5">5. Run it</h2>
        <template v-if="syncable.length">
          <label v-if="creates" class="af-check">
            <input v-model="allowCreate" type="checkbox" />
            <span>Create the board's issues on the forges that do not have them yet</span>
          </label>
          <button type="button" class="gb-btn gb-btn-primary gb-btn-sm" :disabled="running" data-testid="run" @click="go(false)">{{ running && !run?.dry_run ? (run?.checking ? lookingWords : 'Running…') : 'Run it' }}</button>
          <button v-if="running && run?.checking" type="button" class="gb-btn gb-btn-sm" @click="stop">Stop</button>
          <p v-if="run && !run.dry_run && run.state !== 'running'" class="gb-start-report" role="status">
            {{ endWords }}
          </p>
          <SendDialog :asks="asks" />
        </template>
        <p v-else class="gb-hint">Nothing to run yet.</p>
      </li>
    </ol>

    <div class="gb-start-end">
      <button type="button" class="gb-btn gb-btn-primary" data-testid="open-board" @click="finish">Open the board</button>
    </div>
  </main>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { useRouter } from 'vue-router';
import { forPage, getState, getSync, initConfig, markdownExportURL, message, setForgeWay, startSync, type BoardState, type ForgeWay, type SyncForge, type SyncRun } from '@/api';
import { stopSync } from '@/api/sync';
import { useAsks } from '@/asks';
import { configModel } from '@/configmodel';
import { me } from '@/me';
import { onLive } from '@/live';
import { lookingWords } from '@/sending';
import { onlyHere } from '@/cycleact';
import { keptBack } from '@/forgestate';
import { reportWords } from '@/ways';
import AddForgeDialog from '@/components/AddForgeDialog.vue';
import AppHeader from '@/components/AppHeader.vue';
import ForgeTokens from '@/components/ForgeTokens.vue';
import IdentityChooser from '@/components/IdentityChooser.vue';
import SendDialog from '@/components/SendDialog.vue';

const router = useRouter();
const viewNames = computed(() => configModel.value?.view_order ?? []);
const st = ref<BoardState | null>(null);
const here = computed(() => (st.value?.findings_here ?? []).reduce((n, f) => n + f.findings, 0));
const notes = computed(() => (st.value?.findings_here ?? []).reduce((n, f) => n + (f.notes ?? 0), 0));
const error = ref('');
const busy = ref(false);
const adding = ref(false);
const run = ref<SyncRun | null>(null);
const checked = ref<SyncRun | null>(null);
const allowCreate = ref(false);

type Goal = 'see' | 'both' | 'backup' | 'markdown' | 'project';
const goal = ref<Goal | ''>('');
const goals: { id: Goal; name: string; hint: string }[] = [
  { id: 'see', name: 'See my forge’s issues here', hint: 'Read them here. Nothing is written on the forge.' },
  { id: 'both', name: 'Work here, and keep the forge in step', hint: 'What changes here goes there, and what changes there comes here.' },
  { id: 'backup', name: 'Keep a backup on another forge', hint: 'The board’s issues go there. An edit made there is put back.' },
  { id: 'markdown', name: 'Keep the issues as Markdown files', hint: 'A folder of files in the repository, for any text editor.' },
  { id: 'project', name: 'Plan in a GitHub Project', hint: 'The fields live in the Project’s columns.' },
];
const wantWay = computed<ForgeWay>(() => ({ see: 'pull', both: 'both', backup: 'push' } as const)[goal.value as 'see'] ?? 'both');
const wayWords = (way: string) => ({ push: 'a backup (push only)', pull: 'read only', both: 'both ways' })[way] ?? way;

const myName = computed(() => me.value?.me?.name ?? st.value?.me.id?.slice(0, 7) ?? '');
const foundForges = computed(() => st.value?.forges.filter((f) => f.discovered) ?? []);
const foundAsSync = computed<SyncForge[]>(() => foundForges.value.map((f) => ({ name: f.name, kind: f.kind, project: f.project, host: '', sync: true, way: f.way, discovered: true })));
function doneFor(g: Goal | ''): boolean {
  const fs = st.value?.forges ?? [];
  const way = ({ see: 'pull', both: 'both', backup: 'push' } as Record<string, string>)[g];
  if (way) return fs.some((f) => f.way === way && f.state !== 'off');
  if (g === 'markdown') return st.value?.datastore.state === 'markdown';
  if (g === 'project') return st.value?.project.state === 'configured';
  return false;
}
const goalDone = computed(() => doneFor(goal.value));
const goalDoneWords = computed(() => {
  const f = st.value?.forges.find((x) => x.way === wantWay.value && x.state !== 'off');
  return f ? `${f.name} (${f.project}) is ${wayWords(f.way)}.` : '';
});
const needToken = computed(() => st.value?.forges.some((f) => f.state === 'no-token') ?? false);
const syncable = computed(() => st.value?.forges.filter((f) => f.state === 'first' || f.state === 'on' || f.state === 'synced') ?? []);
const creates = computed(() => syncable.value.some((f) => f.way !== 'pull'));
const ranAll = computed(() => syncable.value.length > 0 && syncable.value.every((f) => f.state === 'synced'));
const running = computed(() => run.value?.state === 'running');

async function reload() {
  try {
    st.value = await getState();
    // a goal already reached is the one shown
    if (!goal.value) goal.value = goals.find((g) => doneFor(g.id))?.id ?? '';
  } catch (e) {
    error.value = message(e);
  }
}

async function act(fn: () => Promise<unknown>) {
  busy.value = true;
  error.value = '';
  try {
    await fn();
    await reload();
  } catch (e) {
    error.value = message(e);
  } finally {
    busy.value = false;
  }
}
const setWay = (name: string, way: ForgeWay) => act(() => setForgeWay(name, way));
// ponytail: the built-in templates (app/starter) are listed here, with
// what each gives; a route that lists them waits for a third one
type Template = '' | 'enac' | 'other';
const templates: { id: Template; name: string; hint: string }[] = [
  { id: '', name: 'the default', hint: 'Six statuses from backlog to validated, priorities p0 to p3, MoSCoW, estimates, and ten kinds as labels (bug, feat, docs…), each with a description.' },
  { id: 'enac', name: 'ENAC’s template', hint: 'The same fields, with the names, colors and descriptions of the EPFL-ENAC labels and the ENAC-IT4R GitHub Project, and a sprint and a parent field.' },
  { id: 'other', name: 'a URL or a path', hint: 'A template file on this machine, or at an http(s) URL.' },
];
const template = ref<Template>('');
const templateAt = ref('');
const writeFile = () => act(() => initConfig(template.value === 'other' ? templateAt.value.trim() : template.value));

// how the run ended, in words
const endWords = computed(() => {
  const r = run.value;
  if (!r) return '';
  if (r.state === 'asks') return 'Nothing was sent.';
  if (r.state === 'stopped') return r.checking ? 'Stopped. Nothing was sent.' : 'Stopped. What it wrote stays.';
  if (r.state === 'failed') return `The run stopped: ${forPage(r.error ?? '')}`;
  return [`Done: ${reportWords(r.report)}.`, ...keptBack(r.steps, 'Tick the box above, then run it again.'), ...(r.unsent ?? []).map((l) => `${forPage(l)}.`)].join(' ');
});

let poll: ReturnType<typeof setInterval> | undefined;
// the run says what it sends and asks; its answer goes on here
const asks = useAsks((r) => follow(r));
async function go(dry: boolean) {
  error.value = '';
  try {
    if (dry) follow(await startSync({ scope: 'forges', dry_run: true, allow_create: false }));
    else follow(await asks.start({ scope: 'forges', dry_run: false, allow_create: allowCreate.value }));
  } catch (e) {
    error.value = message(e);
  }
}
async function stop() {
  try {
    await stopSync();
  } catch (e) {
    error.value = message(e);
  }
}
// follow reads a run until it ends
function follow(r: SyncRun) {
  run.value = r;
  clearInterval(poll);
  poll = setInterval(async () => {
    const s = await getSync().catch(() => null);
    if (!s?.run || s.run.id !== run.value?.id) return;
    run.value = s.run;
    if (s.run.state === 'running') return;
    clearInterval(poll);
    if (asks.ended(s.run)) return;
    if (s.run.dry_run) checked.value = s.run;
    await reload();
  }, 400);
}

function finish() {
  void router.push('/');
}

watch(me, () => void reload());
const off = onLive((e) => {
  if (e.kind === 'config' || e.kind === 'sync') void reload();
}, { own: true });
onMounted(reload);
onBeforeUnmount(() => {
  clearInterval(poll);
  off();
});
</script>

<style scoped>
.gb-start-here p { margin: 0; overflow-wrap: anywhere; }
.gb-start { max-width: 52rem; }
.gb-start-steps { display: grid; gap: var(--space-4); margin: var(--space-4) 0; padding: 0; list-style: none; }
.gb-start-step { display: grid; gap: var(--space-2); padding: var(--space-3) var(--space-4); border: var(--border-w) solid var(--line); border-left: 4px solid var(--edge); border-radius: 12px; border-left-width: 1px; border-color: var(--line); }
.gb-start-step.done { border-left-color: var(--cool); }
.gb-start-step h2 { margin: 0; }
.gb-start-goals { display: grid; gap: var(--space-2); }
.gb-start-goal { display: grid; gap: var(--space-2); padding-top: var(--space-2); }
.gb-start-goal .gb-btn, .gb-start-step > .gb-btn, .gb-start-step .gb-btn-sm { justify-self: start; }
.gb-start-row { display: flex; flex-wrap: wrap; gap: var(--space-2); align-items: center; margin: 0; }
.gb-start-file { margin-top: var(--space-2); }
.gb-start-input { width: auto; min-width: 12rem; }
.gb-start-wide { flex-basis: 100%; margin: 0; }
.gb-start-report { margin: 0; }
.gb-start-end { display: flex; flex-wrap: wrap; gap: var(--space-3); align-items: center; }
.gb-linkbtn { cursor: pointer; font: inherit; display: inline-flex; align-items: center; gap: .375rem; min-height: 2rem; padding: 0 .625rem; border: 1px solid var(--line); border-radius: var(--radius); background: var(--bg); color: var(--ink); font-size: .875rem; font-weight: 600; line-height: 1.2; text-align: start; text-decoration: none; }
.af-check { display: flex; gap: var(--space-2); align-items: flex-start; }
</style>

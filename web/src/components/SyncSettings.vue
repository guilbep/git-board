<!-- Settings › Sync: where your issues go, one table, a row per place: each
     git remote and each forge (GET /api/sync), then the GitHub Project. A
     remote's row fetches, pulls or pushes at once (POST
     /api/remotes/<name>/<action>); a forge's row switches its sync on or
     off, or removes its table (PATCH /api/config). A box under the table
     sets [forges] publish-private the same way. Then Check, Sync and
     Stop: a run in the background (POST /api/sync), its steps as they come
     (progress events). Check is the whole sync's dry run, the forges and
     the Project in one report, with what the file lacks for the Project;
     it counts each part, and the person picks the parts Sync runs
     (docs/prd/config-fit.md, Part 2). Sync is confirmed first, with "allow
     creating" for creations a forge holds. #/settings/sync?add=1 opens
     "Add a forge", for one no remote names. Start over settles a board
     started over on one side with origin (POST
     /api/remotes/origin/start-over): take origin's, give it this
     clone's, or empty this clone's, each confirmed first, the empty by a
     typed word. It asks nothing on open. -->
<template>
  <div class="set-panel sy">
    <div class="sy-head">
      <div>
        <h2 class="h4">Sync</h2>
        <p class="sy-lead">
          Where your issues go besides this clone: one Sync pulls {{ remote }}, syncs the forges, then pushes. Each row does it for its side alone.
          The board is the one truth — each forge and the GitHub Project mirror the fields you give them, and every write either side accepts is recorded, so switching one on, off or round moves only what changed since.
          The forges are kept in <code>.git-board.toml</code>; the tokens, in git's credential helper. <button type="button" class="gb-linkbtn" @click="guideOpen = true">How forges work</button>
        </p>
      </div>
      <div class="sy-actions">
        <button type="button" class="epfl-btn epfl-btn-secondary" @click="adding = true">+ Add a forge</button>
      </div>
    </div>
    <p v-if="error" class="epfl-alert epfl-alert-danger" role="alert">{{ error }}</p>

    <div v-if="st" class="gb-table-wrap">
      <table class="gb-table">
        <thead><tr><th>Where</th><th>Project</th><th>Sync</th><th>Last check</th><th>Actions</th><th><span class="sy-hidden">Remove</span></th></tr></thead>
        <tbody>
          <tr v-if="!st.remotes.length">
            <td><b>{{ remote }}</b> <span class="sy-kind">git</span></td>
            <td v-if="kept" colspan="5" class="sy-wrap">None: not needed, {{ kept }}.</td>
            <td v-else colspan="5" class="sy-wrap">
              <span>None: this clone has no {{ remote }} remote, so the git steps are skipped.</span>
              <form class="sy-addremote" @submit.prevent="addOrigin">
                <input v-model="originUrl" class="epfl-input" type="url" placeholder="https://github.com/org/repo.git" required spellcheck="false" />
                <button type="submit" class="epfl-btn epfl-btn-secondary epfl-btn-sm" :disabled="addingRemote || !originUrl">{{ addingRemote ? 'Adding…' : `Add the ${remote} remote` }}</button>
              </form>
            </td>
          </tr>
          <tr v-for="r in st.remotes" :key="r">
            <td><b>{{ r }}</b> <span class="sy-kind">git</span></td>
            <td class="sy-wrap"><span>{{ forgeOf(r) }}</span></td>
            <td>{{ kept ? '—' : 'On' }}</td>
            <td v-if="kept" class="sy-off" aria-disabled="true" :title="noGit('comparing the board with a remote')">Not compared: {{ kept }}</td>
            <td v-else>{{ remoteLine[r] ?? (r === remote && waiting ? remoteWords(waiting) : 'Not checked from here yet') }}</td>
            <td class="sy-acts">
              <button v-for="a in remoteActs" :key="a.action" type="button" class="epfl-btn epfl-btn-secondary epfl-btn-sm" :title="noGit(a.needs) || a.hint" :disabled="!!rowBusy || running || !!noGit(a.needs)" @click="remoteDo(r, a.action)">
                {{ rowBusy === `${r} ${a.action}` ? `${a.label}…` : a.label }}
              </button>
            </td>
            <td />
          </tr>
          <template v-for="f in forges" :key="f.name">
            <tr>
              <td><b>{{ f.name }}</b> <span class="sy-kind">{{ kindName(f.kind) }}</span></td>
              <td class="sy-wrap">
                <span>{{ f.project }}</span>
                <div class="sy-note">
                  {{ f.discovered ? 'found in the remotes' : 'in .git-board.toml' }}
                  <template v-if="placesLine(f.name)"> · fields live here: {{ placesLine(f.name) }} · <router-link to="/settings/fields">change it in Fields</router-link></template>
                </div>
              </td>
              <td>
                <label class="sy-switch" :title="f.discovered ? 'A change writes the forges found in the remotes into .git-board.toml' : undefined">
                  <input type="checkbox" :checked="f.sync" :disabled="busy === f.name || running" @change="toggle(f.name, ($event.target as HTMLInputElement).checked)" />
                  <span>{{ f.sync ? 'On' : 'Off' }}</span>
                </label>
                <div class="sy-note">
                  <select class="sy-way" :value="f.way" :disabled="busy === f.name || running" :aria-label="`The way of ${f.name}`" @change="setWay(f.name, ($event.target as HTMLSelectElement).value as ForgeWay)">
                    <option value="both">both ways</option>
                    <option value="push">push only, a backup</option>
                    <option value="pull">read only</option>
                  </select>
                </div>
              </td>
              <td>{{ tokenWords(f) }}</td>
              <td class="sy-acts">
                <button v-if="f.sync" type="button" class="epfl-btn epfl-btn-secondary epfl-btn-sm" :disabled="starting || running" :title="`What a sync with ${f.name} alone would do: nothing is written`" @click="start({ scope: 'forges', dry_run: true, forges: [f.name], allow_create: allowCreate })">Check</button>
              </td>
              <td><button v-if="!f.discovered" type="button" class="gb-linkbtn" :disabled="busy === f.name || running" @click="confirmingRemove = f.name">Remove</button></td>
            </tr>
            <tr v-if="confirmingRemove === f.name" class="sy-confirm-row">
              <td colspan="6">
                <p role="alert"><b>Remove the forge {{ f.name }}?</b> Its settings go. The issues it brought stay, still linked to {{ kindName(f.kind) }}, and the stored token stays too.</p>
                <button type="button" class="epfl-btn epfl-btn-primary epfl-btn-sm" :disabled="busy === f.name" @click="remove(f.name)">Remove {{ f.name }}</button>
                <button type="button" class="epfl-btn epfl-btn-secondary epfl-btn-sm" @click="confirmingRemove = ''">Cancel</button>
              </td>
            </tr>
          </template>
        </tbody>
      </table>
    </div>
    <p v-else-if="!error" class="sy-note">Loading…</p>
    <div class="sy-private">
      <label class="sy-check">
        <input type="checkbox" :checked="configModel?.publish_private ?? false" :disabled="!configModel || busy === publishKey || running" @change="setPublishPrivate(($event.target as HTMLInputElement).checked)" />
        {{ publishLabel }}
      </label>
      <p class="sy-note">Off, what came from a project that isn't public stays off the public ones, and a push of the board to a public remote is refused while the board holds it. On, it goes, and anyone who can read the public project reads it.</p>
    </div>

    <div class="sy-run">
      <button type="button" class="epfl-btn epfl-btn-secondary" :disabled="!st || starting || running" @click="start({ scope: 'all', dry_run: true, remote, allow_create: allowCreate })">{{ running && run?.dry_run ? 'Checking…' : 'Check' }}</button>
      <button type="button" class="epfl-btn epfl-btn-primary" :disabled="!st || starting || running || only?.length === 0" @click="confirming = true">{{ running && !run?.dry_run ? 'Syncing…' : 'Sync' }}</button>
      <button v-if="running" type="button" class="epfl-btn epfl-btn-secondary" :disabled="stopping" @click="stop">{{ stopping ? 'Stopping…' : 'Stop' }}</button>
      <span class="sy-note">Check says what Sync would do with the forges and the Project, part by part, and writes nothing. Sync pulls, syncs the forges and the Project, and pushes.</span>
    </div>
    <label class="sy-check"><input v-model="allowCreate" type="checkbox" /> Create issues on a forge never synced with, or 50 or more at once (a forge may email everyone watching it, once per issue)</label>
    <p v-if="startError" class="epfl-alert epfl-alert-danger" role="alert"><b>Not started.</b> {{ startError }}</p>
    <!-- a token the server knows bad (7226651): the run does not start;
         after the login, it starts by itself, once -->
    <p v-if="blocked" class="epfl-alert epfl-alert-danger" role="alert" data-testid="login-block">
      <b>{{ blockWords(blocked.login) }}.</b> The {{ blocked.req.dry_run ? 'check' : 'sync' }} did not start: it would stop on forge {{ blocked.login.forge }}. It starts by itself once you are logged in.
      <LoginFix :login="blocked.login" class="epfl-btn epfl-btn-primary epfl-btn-sm" @done="loggedIn">{{ blocked.login.device ? `Log in with ${blocked.login.kind === 'github' ? 'GitHub' : blocked.login.kind}` : 'Add a token' }}</LoginFix>
    </p>

    <!-- the run in progress, or the last one: its steps as they came -->
    <section v-if="run" class="sy-report" aria-labelledby="sy-report">
      <div class="sy-report-head">
        <h3 id="sy-report" class="h5">{{ reportTitle }}</h3>
        <span class="gb-hint">{{ run.dry_run ? 'A check: nothing was written.' : running ? 'Changes you make meanwhile are saved as you make them. It goes on if you leave this page.' : '' }}</span>
      </div>
      <SyncProgress v-if="running" :run="run" />
      <p v-if="run.state === 'failed'" class="epfl-alert epfl-alert-danger" role="alert"><b>{{ run.dry_run ? 'The check' : 'The sync' }} stopped.</b> {{ forPage(run.error ?? '') }}</p>
      <p v-else-if="run.state === 'stopped'" class="gb-hint" role="status">{{ run.dry_run ? 'Stopped. Nothing was written.' : 'Stopped. What it wrote stays; the next sync goes on from there.' }}</p>
      <p v-else-if="run.report" class="gb-hint">{{ reportWords(run.report) }}</p>
      <SyncParts v-if="wholeCheck" v-model="parts" :run="run" :disabled="starting" />
      <div v-for="g in groups" :key="g.forge" class="sy-forge">
        <h4 class="h6">{{ g.forge || 'The run' }}</h4>
        <p v-if="!g.ways.length && !g.warnings.length" class="gb-hint">Nothing to change.</p>
        <div v-for="w in g.ways" :key="w.way" class="sy-way-tallies">
          <span class="sy-way-name">{{ run.dry_run ? `would ${w.way}` : w.way }}</span>
          <ul class="gb-plain-list">
            <li v-for="t in w.tallies" :key="t.what">
              <details>
                <summary>{{ tallyWords(t) }}</summary>
                <ol class="sy-steps"><li v-for="(x, i) in t.examples" :key="i">{{ stepWords(x) }}</li><li v-if="t.n > t.examples.length" class="gb-hint">… and {{ (t.n - t.examples.length).toLocaleString() }} more</li></ol>
              </details>
            </li>
          </ul>
        </div>
        <details v-if="g.warnings.length" class="sy-warnings">
          <summary>{{ g.warnings.reduce((a, t) => a + t.n, 0).toLocaleString() }} warnings, {{ g.warnings.length }} kinds</summary>
          <ul class="gb-plain-list"><li v-for="t in g.warnings" :key="t.what">{{ tallyWords(t) }}</li></ul>
        </details>
      </div>
      <details v-if="run.steps.length" class="sy-lines">
        <summary>Notes ({{ run.steps.length }})</summary>
        <ol class="sy-steps">
          <li v-for="(s, i) in run.steps" :key="i" :class="s.state ? `sy-step-${s.state}` : ''">{{ stepWords(s) }}</li>
        </ol>
      </details>
    </section>

    <ProjectPanel />

    <!-- a board started over on one side: a pull, a push and a check refuse
         until both sides hold the same board (app/reset.go, the reset guard) -->
    <details id="start-over" class="sy-startover" :open="startOverOpen">
      <summary><h3 class="h5">Start over</h3></summary>
      <p class="gb-note">
        When this clone or {{ remote }} started its board over, a pull, a push and a check refuse until both hold the same board. Settle it here, or start this clone's board over, on the git side alone: no forge and no GitHub Project is touched.
        Each action first keeps the board it replaces in a bundle in the git directory.
      </p>
      <div class="sy-startover-acts">
        <div v-for="a in startOverActs" :key="a.way" class="sy-startover-act">
          <button type="button" class="epfl-btn epfl-btn-secondary" :disabled="!!startOverOff || running || !!startingOver" :title="startOverOff" @click="typedWord = ''; confirmStart = a.way">
            {{ startingOver === a.way ? `${a.label}…` : a.label }}
          </button>
          <span class="gb-note">{{ a.when }}</span>
        </div>
      </div>
      <p v-if="startOverError" class="epfl-alert epfl-alert-danger" role="alert"><b>Refused.</b> {{ startOverError }}</p>
      <div v-if="startOverDone" class="sy-startover-report" role="status">
        <p>{{ startOverWords(startOverDone) }}</p>
        <p v-if="startOverDone.backup">The old board is kept in <code>{{ startOverDone.backup }}</code>.</p>
        <p v-if="startOverDone.warn" class="epfl-alert epfl-alert-warning">{{ startOverDone.warn }}</p>
        <p v-if="startOverDone.me">You were a person of the old board, so this clone has no person for you now. Choose who you are again in <router-link to="/settings/you">Settings › You</router-link>.</p>
      </div>
    </details>

    <GbDialog v-model="confirmingStart">
      <section class="gb-dialog" role="dialog" aria-modal="true" aria-labelledby="sy-start-title">
        <header class="gb-dialog-head">
          <h2 id="sy-start-title" class="h5">{{ startAct?.label }}?</h2>
          <button type="button" class="gb-icon-btn" aria-label="Cancel" @click="confirmStart = null"><GbIcon name="close" /></button>
        </header>
        <div class="gb-dialog-body">
          <p>{{ startAct?.replaces }}</p>
          <p class="gb-hint">A bundle in the git directory keeps the old board first, and the report names it. No forge and no GitHub Project is touched.</p>
          <label v-if="startAct?.typed" class="sy-typed">Type <b>{{ startAct.typed }}</b> to confirm.
            <input v-model="typedWord" class="epfl-input" autocomplete="off" spellcheck="false" />
          </label>
        </div>
        <footer class="gb-dialog-foot">
          <span class="gb-grow" />
          <button type="button" class="epfl-btn epfl-btn-secondary" @click="confirmStart = null">Cancel</button>
          <button type="button" class="epfl-btn epfl-btn-primary" :disabled="!!startAct?.typed && typedWord.trim() !== startAct.typed" @click="runStartOver">{{ startAct?.label }}</button>
        </footer>
      </section>
    </GbDialog>

    <GbDialog v-model="confirming">
      <section class="gb-dialog" role="dialog" aria-modal="true" aria-labelledby="sy-confirm-title">
        <header class="gb-dialog-head">
          <h2 id="sy-confirm-title" class="h5">Sync now?</h2>
          <button type="button" class="gb-icon-btn" aria-label="Cancel" @click="confirming = false"><GbIcon name="close" /></button>
        </header>
        <div class="gb-dialog-body">
          <ul class="gb-plain-list">
            <li><span><b>git pull from {{ remote }}</b>{{ kept ? `: skipped, ${kept}` : '' }}</span></li>
            <li v-for="f in forges.filter((x) => x.sync)" :key="f.name"><span><b>{{ f.name }}</b>: {{ wayWords(f.way) }}</span></li>
            <li v-if="only"><span><b>Only</b>: {{ only.join(', ') }}. The other parts are left for the next sync.</span></li>
            <li><span><b>git push to {{ remote }}</b>{{ kept ? `: skipped, ${kept}` : '' }}</span></li>
          </ul>
          <p class="gb-hint">{{ allowCreate ? 'Issues are created on a forge never synced with, or 50 or more at once.' : 'No issue is created on a forge never synced with, nor 50 or more at once: tick “Create issues” first.' }} A failed pull stops the sync; a forge that fails is told, and the push still runs. It goes on if you leave this page.</p>
        </div>
        <footer class="gb-dialog-foot">
          <span class="gb-grow" />
          <button type="button" class="epfl-btn epfl-btn-secondary" @click="confirming = false">Cancel</button>
          <button type="button" class="epfl-btn epfl-btn-primary" :disabled="starting" @click="runReal">Sync</button>
        </footer>
      </section>
    </GbDialog>

    <ForgeTokens :key="forges.map((f) => f.name).join(',')" @changed="reload" />

    <AddForgeDialog v-model="adding" :found="forges.filter((f) => f.discovered)" @added="reload" @guide="guideOpen = true" />
    <ForgesGuide v-model="guideOpen" />
  </div>
</template>

<script setup lang="ts">
import GbDialog from '@/components/GbDialog.vue';
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import LoginFix from '@/components/LoginFix.vue';
import { blockingLogin, blockWords } from '@/logins';
import type { BadLogin } from '@/api';
import { useRoute, useRouter } from 'vue-router';
import { ApiError, forPage, message, patchConfig, publishLabel, remoteAction, startSync, type StartOverReport, type SyncPart, type SyncRequest, type SyncStatus } from '@/api';
import { configModel, loadConfigModel, takeFile } from '@/configmodel';
import { keptIn, needsGit } from '@/datastore';
import { placesSummary } from '@/fieldplaces';
import { datastore, loadDatastore } from '@/kept';
import { onLive } from '@/live';
import { setForgeWay, addRemote, startOver, stopSync, type ForgeWay } from '@/api/sync';
import { loadSync, noteRemote, syncStatus, waiting } from '@/sync';
import { onlyOf, reportWords, remoteWords, startOverWords, stepWords, syncParts, tallyGroups, tallyWords } from '@/ways';
import { boardState, loadMe } from '@/me';
import AddForgeDialog from '@/components/AddForgeDialog.vue';
import ForgeTokens from '@/components/ForgeTokens.vue';
import ForgesGuide from '@/components/ForgesGuide.vue';
import GbIcon from '@/components/GbIcon.vue';
import SyncProgress from '@/components/SyncProgress.vue';
import SyncParts from '@/components/SyncParts.vue';
import ProjectPanel from '@/components/ProjectPanel.vue';

// changed: the sync as it stands, for the menu's line
const emit = defineEmits<{ changed: [st: SyncStatus] }>();

const remote = 'origin'; // the whole sync's, as git board sync's default

const route = useRoute();
const router = useRouter();
// "Add a forge" is open while the address says ?add=1; closing it drops it
const adding = computed({
  get: () => route.query.add === '1',
  set: (on) => void router.replace({ path: '/settings/sync', query: on ? { add: '1' } : {} }),
});
const guideOpen = ref(false);

const st = syncStatus;
const forges = computed(() => st.value?.forges ?? []);
const run = computed(() => st.value?.run ?? null);
const running = computed(() => run.value?.state === 'running');
const groups = computed(() => tallyGroups(run.value?.tallies ?? []));
// where a forge's token was found (/api/state): git's credential helper,
// the environment; the login when the file names one
function tokenWords(f: { name: string; login?: string }): string {
  const found = boardState.value?.forges?.find((x) => x.name === f.name)?.token;
  if (f.login) return `as ${f.login}${found ? `, ${found}` : ''}`;
  return found ? `token: ${found}` : 'no token found';
}
const error = ref('');
const startError = ref('');
const busy = ref(''); // a forge being switched or removed
const rowBusy = ref(''); // "origin fetch"
const starting = ref(false);
const confirming = ref(false);
const confirmingRemove = ref('');
const allowCreate = ref(false);
const remoteLine = ref<Record<string, string>>({});

// a board kept elsewhere than git: what needs git is disabled, saying why
const kept = computed(() => keptIn(datastore.value));

// the origin remote, added from here: a URL, then the page reads the
// sync again and the git steps are on
const originUrl = ref('');
const addingRemote = ref(false);
async function addOrigin() {
  addingRemote.value = true;
  error.value = '';
  try {
    await addRemote(remote, originUrl.value.trim());
    originUrl.value = '';
    await loadSync();
  } catch (e) {
    error.value = message(e);
  } finally {
    addingRemote.value = false;
  }
}
const noGit = (what: string) => needsGit(datastore.value, what);
const kindName = (k: string) => ({ github: 'GitHub', gitlab: 'GitLab' })[k] ?? k;
// the forge a remote's URL names, when one does
const forgeOf = (r: string) => {
  const f = forges.value.find((x) => x.discovered);
  return r === remote && f ? `${kindName(f.kind)} · ${f.project}` : '';
};

const remoteActs = [
  { action: 'fetch', label: 'Fetch', hint: 'Compare the board with this remote: nothing changes here', needs: 'fetching the board from a remote' },
  { action: 'pull', label: 'Pull', hint: 'Take this remote’s changes into the board', needs: 'pulling the board from a remote' },
  { action: 'push', label: 'Push', hint: 'Send the board’s changes to this remote', needs: 'pushing the board to a remote' },
] as const;

const reportTitle = computed(() => {
  const r = run.value!;
  const what = r.dry_run ? 'The check' : r.scope === 'all' ? 'The sync' : 'The forges’ sync';
  if (r.state === 'running') return `${what}: so far`;
  return `${what} ${r.state === 'failed' ? 'failed' : r.state === 'stopped' ? 'stopped' : 'finished'} ${new Date(r.ended_at ?? r.started_at).toLocaleString()}`;
});

// where each field of a forge lives, from the file's model
function placesLine(forge: string): string {
  const m = configModel.value;
  const f = m?.forges.find((x) => x.name === forge);
  if (!m || !f) return '';
  return placesSummary(f, m.fields, m.field_order, Object.keys(m.roles ?? {}), m.github_project?.number ?? 0);
}

async function reload() {
  error.value = '';
  try {
    await Promise.all([loadSync(), loadConfigModel(), loadDatastore()]);
    if (st.value) emit('changed', st.value);
  } catch (e) {
    error.value = message(e);
  }
}

async function remoteDo(name: string, action: 'fetch' | 'pull' | 'push') {
  rowBusy.value = `${name} ${action}`;
  try {
    const r = await remoteAction(name, action);
    noteRemote(r); // the header's count too
    remoteLine.value = { ...remoteLine.value, [name]: remoteWords(r) };
  } catch (e) {
    remoteLine.value = { ...remoteLine.value, [name]: `${action} failed: ${message(e)}` };
  } finally {
    rowBusy.value = '';
  }
}

// a forge's table, written from the version the file was read at
async function writeForge(name: string, value: unknown) {
  busy.value = name;
  error.value = '';
  try {
    await loadConfigModel();
    takeFile(await patchConfig({ [`forges.${name}${value === null ? '' : '.sync'}`]: value }, configModel.value?.hash ?? ''));
    confirmingRemove.value = '';
    await loadSync();
  } catch (e) {
    error.value = message(e);
  } finally {
    busy.value = '';
  }
}
const toggle = (name: string, on: boolean) => writeForge(name, on);

// [forges] publish-private, written as a forge's table is: from the
// version the file was read at
const publishKey = 'forges.publish-private';
async function setPublishPrivate(on: boolean) {
  busy.value = publishKey;
  error.value = '';
  try {
    await loadConfigModel();
    takeFile(await patchConfig({ [publishKey]: on }, configModel.value?.hash ?? ''));
  } catch (e) {
    error.value = message(e);
  } finally {
    busy.value = '';
  }
}
const remove = (name: string) => writeForge(name, null);

// the way of a mirror, in words, and set: push only sends, read only takes
const wayWords = (way: string) => ({ push: 'push only, a backup', pull: 'read only', both: 'both ways' })[way] ?? way;

async function setWay(name: string, way: ForgeWay) {
  busy.value = name;
  error.value = '';
  try {
    await setForgeWay(name, way);
    await loadSync();
  } catch (e) {
    error.value = message(e);
  } finally {
    busy.value = '';
  }
}

// a run held back by a bad login (GET /api/sync's logins), and whether a
// login since asks it to start once the server sees the new token
const blocked = ref<{ login: BadLogin; req: SyncRequest } | null>(null);
let retry = false;
function loggedIn() {
  retry = true;
  void loadSync();
}
watch(
  () => st.value?.logins,
  (logins) => {
    const b = blocked.value;
    if (!b || blockingLogin(logins, b.req.forges)) return;
    blocked.value = null;
    if (retry) void start(b.req);
    retry = false;
  },
);

// a run started: its buttons wait for the status (st), which holds the run
async function start(r: SyncRequest) {
  startError.value = '';
  const bad = blockingLogin(st.value?.logins, r.forges);
  if (bad) {
    blocked.value = { login: bad, req: r };
    return;
  }
  starting.value = true;
  try {
    if (r.dry_run) parts.value = syncParts.map((p) => p.id); // a new check, every part ticked
    if (st.value) st.value = { ...st.value, run: await startSync(r) };
  } catch (e) {
    startError.value = message(e);
    // the server knew a bad login the page did not yet: the box says it
    if (e instanceof ApiError && e.code === 'login') {
      await loadSync();
      const late = blockingLogin(st.value?.logins, r.forges);
      if (late) {
        blocked.value = { login: late, req: r };
        startError.value = '';
      }
    }
  } finally {
    starting.value = false;
  }
}
// stop: the run ends at its next step; its end comes as an event
const stopping = ref(false);
async function stop() {
  stopping.value = true;
  startError.value = '';
  try {
    await stopSync();
  } catch (e) {
    startError.value = message(e);
  } finally {
    stopping.value = false;
  }
}
// the parts Sync runs: those picked under the whole check shown, every
// one (undefined) without it. A choice doesn't outlive its check's boxes.
const parts = ref<SyncPart[]>(syncParts.map((p) => p.id));
const wholeCheck = computed(() => run.value?.scope === 'all' && run.value.dry_run && run.value.state === 'done');
const only = computed(() => (wholeCheck.value ? onlyOf(parts.value) : undefined));
async function runReal() {
  confirming.value = false;
  await start({ scope: 'all', remote, allow_create: allowCreate.value, ...(only.value ? { only: only.value } : {}) });
}

// Start over: take origin's board, give it this clone's, or empty this
// clone's, confirmed first. The empty, the most destructive, also wants
// its word typed. Nothing is asked before a button is pressed.
const startOverActs = [
  {
    way: 'take', label: `Take ${remote}'s board`, typed: '',
    when: `This clone's board becomes ${remote}'s. Use it on each clone after another clone started over and gave ${remote} its board.`,
    replaces: `This clone's board is replaced by ${remote}'s. What only this clone holds goes: issues, people, sync links and release records ${remote} lacks.`,
  },
  {
    way: 'give', label: `Give ${remote} this board`, typed: '',
    when: `${remote}'s board becomes this clone's, for every clone. It works only on a clone that started over. Each other clone then takes ${remote}'s board.`,
    replaces: `${remote}'s board is replaced by this clone's, for every clone. What ${remote} holds and this clone lacks is deleted there.`,
  },
  {
    way: 'empty', label: "Empty this clone's board", typed: 'empty',
    when: `This clone's board starts over empty, to refill it from the forges. Then give ${remote} this board.`,
    replaces: `Every issue, person, sync link and release record of this clone's board goes. A bundle keeps them. Nothing on ${remote} changes. Next, give ${remote} this board to start over for every clone, or take ${remote}'s board to undo.`,
  },
] as const;
const typedWord = ref('');
type StartWay = (typeof startOverActs)[number]['way'];
const confirmStart = ref<StartWay | null>(null);
const confirmingStart = computed({ get: () => !!confirmStart.value, set: (on) => { if (!on) confirmStart.value = null; } });
const startAct = computed(() => startOverActs.find((a) => a.way === confirmStart.value));
const startingOver = ref<StartWay | ''>('');
const startOverError = ref('');
const startOverDone = ref<StartOverReport | null>(null);
// why the actions are off: no origin, or a board kept elsewhere than git
const startOverOff = computed(() => noGit('starting a board over') || (st.value && !st.value.remotes.includes(remote) ? `This clone has no ${remote} remote` : ''));
// open when a refusal of the reset guard shows, or an action's report
const startOverOpen = computed(() => !!startingOver.value || !!startOverDone.value || !!startOverError.value
  || [run.value?.error, startError.value, ...Object.values(remoteLine.value)].some((t) => t?.includes('started over')));

async function runStartOver() {
  const way = confirmStart.value;
  if (!way) return;
  confirmStart.value = null;
  startingOver.value = way;
  startOverError.value = '';
  startOverDone.value = null;
  try {
    startOverDone.value = await startOver(remote, way);
    waiting.value = null; // what waited was the old board's
    remoteLine.value = {};
    await Promise.all([loadSync(), loadMe()]);
  } catch (e) {
    startOverError.value = message(e);
  } finally {
    startingOver.value = '';
  }
}

// a run started or ended, here or elsewhere: the status again
const off = onLive((e) => {
  if (e.kind === 'sync' || e.kind === 'config') void loadSync();
}, { own: true });
onBeforeUnmount(off);
onMounted(reload);

</script>

<style scoped>
.set-panel { display: flex; flex-direction: column; gap: 1.25rem; max-width: 64rem; }
.sy h2, .sy h3, .sy p { margin: 0; }
.sy-head { display: flex; flex-wrap: wrap; align-items: flex-end; justify-content: space-between; gap: 1rem; }
.sy-head h2 { margin-bottom: .375rem; }
.sy-lead { max-width: 44rem; color: var(--fg-muted); }
.sy-actions, .sy-run { display: flex; flex-wrap: wrap; align-items: center; gap: .75rem; }
.sy-addremote { display: flex; flex-wrap: wrap; align-items: center; gap: .5rem; margin-top: .375rem; }
.sy-addremote .epfl-input { max-width: 24rem; }
.sy-note { font-size: .8125rem; color: var(--fg-muted); }
.sy-off { color: var(--fg-muted); }
.sy-kind { margin-left: .25rem; font-size: .8125rem; color: var(--fg-muted); }
.sy-wrap { overflow-wrap: anywhere; }
.sy-hidden { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }
.gb-table-wrap { position: relative; }
.gb-table-wrap > .gb-table { min-width: 46rem; }
.sy-switch { display: inline-flex; align-items: center; gap: .5rem; cursor: pointer; font-weight: 700; }
.sy-switch input { width: 1.125rem; height: 1.125rem; accent-color: var(--primary-hover); }
.sy-way { max-width: 11rem; padding: .125rem .25rem; font: inherit; font-size: .8125rem; color: var(--fg); }
.sy-confirm-row td { background: var(--warning-bg); }
.sy-confirm-row p { margin: 0 0 .5rem; }
.sy-confirm-row .epfl-btn + .epfl-btn { margin-left: .5rem; }
.sy-report { display: grid; gap: 1rem; }
.sy-report-head { display: flex; flex-wrap: wrap; align-items: baseline; gap: .5rem 1.5rem; }
.sy-steps { display: grid; gap: .25rem; margin: .5rem 0 0; padding: 0; list-style: none; font-size: .875rem; }
.sy-step-failed { color: var(--danger-fg); font-weight: 700; }
.sy-step-skipped { color: var(--fg-muted); }
.sy-lines summary, .sy-forge summary { cursor: pointer; }
.sy-forge { display: grid; gap: .5rem; }
.sy-forge h4 { margin: 0; }
.sy-way-tallies { display: grid; grid-template-columns: 7rem 1fr; gap: .25rem 1rem; }
.sy-way-name { color: var(--fg-muted); font-size: .875rem; }
.sy-warnings ul { margin-top: .25rem; font-size: .875rem; overflow-wrap: anywhere; }
.sy-check { display: flex; gap: .5rem; align-items: center; margin-top: .5rem; }
.sy-check input { accent-color: var(--primary-hover); }
.sy-private { display: grid; gap: .25rem; }
.sy-private .sy-check { margin-top: 0; }
.gb-linkbtn { padding: 0; border: 0; background: none; color: var(--fg); text-decoration: underline; cursor: pointer; font: inherit; }
.sy-acts { white-space: nowrap; }
.sy-startover { display: grid; gap: .75rem; }
.sy-startover summary { cursor: pointer; }
.sy-startover summary h3 { display: inline; }
.sy-startover-acts { display: grid; gap: .75rem; }
.sy-startover-act { display: flex; flex-wrap: wrap; align-items: center; gap: .75rem; }
.sy-startover-report { display: grid; gap: .375rem; }
.sy-startover code { overflow-wrap: anywhere; }
.sy-typed { display: grid; gap: .375rem; margin-top: .75rem; }
.sy-typed .epfl-input { max-width: 16rem; }
.sy-acts .epfl-btn + .epfl-btn { margin-left: .25rem; }
</style>

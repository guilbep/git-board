<!-- The Library: all the repositories of a folder, by what they are and how
     much of each is here; what waits for the person; and the worktrees. -->
<template>
  <div class="gb lib" :data-detail="detail || undefined">
    <LibraryRail :places="places" :settings="view === 'settings'" :kind-rows="kindRows" @kind="pickKind" @find="asks = 'find'" />
    <main class="lib-main">
      <p v-if="error" class="gb-note" data-needs role="alert"><strong>{{ out ? 'What to do' : 'Something did not work' }}</strong>{{ error }}</p>
      <p v-if="data?.job && !data.job.running && data.job.adding && view !== 'organizations'" class="gb-note">{{ data.job.place }} can be added. <a href="#/organizations">See what it does</a></p>
      <p v-if="data?.job && !data.job.running && data.job.syncing && view !== 'organizations'" class="gb-note">{{ data.job.place }} can be synced. <a href="#/organizations">See what that sends</a></p>
      <p v-if="data?.job && (data.job.running || data.job.error)" class="gb-note" :data-needs="data.job.error ? true : undefined" ><span role="status">{{ jobSaid(data.job) }}</span> <button type="button" class="gb-btn" data-size="small" @click="stop">{{ data.job.running ? 'Stop' : 'Close' }}</button></p>

      <header class="lib-top">
        <h1 ref="head" class="gb-h1" tabindex="-1">{{ headline }}</h1>
        <div v-if="view === 'library' && data" class="lib-adds">
          <button v-if="copyable(repos).length" type="button" class="gb-btn" :disabled="data.job?.running" @click="asks = 'copies'"><LineIcon name="files" />Copies <small>{{ copyable(repos).filter((r) => r.copied).length }} of {{ copyable(repos).length }}</small></button>
          <button type="button" class="gb-btn" data-tone="main" :disabled="data.job?.running" @click="asks = 'clone'"><LineIcon name="plus" />Get a repository</button>
        </div>
        <button v-else-if="view === 'organizations' && data" type="button" class="gb-btn" data-tone="main" :disabled="data.job?.running" @click="asks = 'add'"><LineIcon name="plus" />Add an organization</button>
        <button v-else-if="view === 'worktrees' && data?.work.length" type="button" class="gb-btn" @click="asks = 'tidy'">Tidy up</button>
      </header>

      <div v-if="data && folder?.inside && view !== 'settings'" class="lib-folder gb-note" data-needs>
        <p><strong>Your folder is a repository</strong>What you add would go among the files of {{ tilde(folder.inside, folder.own) }}.</p>
        <p class="lib-goes"><LineIcon name="files" :size="18" /><span class="gb-mono">{{ tilde(folder.folder, folder.own) }}</span></p>
        <button type="button" class="gb-btn" data-size="small" :disabled="data.job?.running" @click="chooseFolder('')">Change the folder</button>
      </div>

      <template v-if="data && view === 'library'">
        <label class="gb-search"><LineIcon name="search" :size="20" /><input ref="box" v-model="filter.words" type="search" aria-label="Filter the library" placeholder="Name, language, tool: try python compose" autocomplete="off" spellcheck="false" /></label>
        <div class="lib-chips" role="group" aria-label="Filters">
          <button type="button" class="gb-chip" :aria-pressed="filter.here" @click="filter.here = !filter.here">Code here <small>{{ withCode }}</small></button>
          <button v-for="c in chips" :key="c.tag" type="button" class="gb-chip" :aria-pressed="filter.tags.includes(c.tag)" @click="toggle(c.tag)">{{ c.tag }} <small>{{ c.left }}</small></button>
        </div>
        <div class="lib-count gb-dim">
          <span role="status">{{ counted }}</span>
          <div class="lib-adds">
            <button v-if="filtered" type="button" class="gb-btn" data-size="small" @click="clear">Clear the filter</button>
            <button v-else type="button" class="gb-btn" data-size="small" :disabled="data.reading" @click="load(true)">Read again</button>
            <div class="lib-as" role="group" aria-label="Show as"><button type="button" :aria-pressed="!shelves" @click="shelves = false">List</button><button type="button" :aria-pressed="shelves" @click="shelves = true">Shelves</button></div>
          </div>
        </div>
        <ShelvesView v-if="found.length && shelves" :rows="found" :most="most" :chosen="chosen?.path ?? ''" :name-of="nameOf" @choose="choose" @more="pickShelf" />
        <div v-else-if="found.length" class="lib-list">
          <div v-for="r in found.slice(0, most)" :key="r.path" class="gb-row" :aria-current="chosen?.path === r.path || undefined">
            <RepoTile :repo="r" />
            <div>
              <button type="button" class="gb-name" @click="choose(r)">{{ nameOf(r) }}</button>
              <span v-if="r.yours" class="gb-pill">{{ r.yours === 1 ? '1 waits' : `${r.yours} wait` }}</span>
              <span class="gb-sub gb-dim">{{ lineOf(r) }}</span>
            </div>
            <LevelBar :level="r.level" />
            <button v-if="gets(r)" type="button" class="gb-btn" :aria-label="`Get the code of ${r.path}`" :disabled="data.job?.running" @click="get(r)">Get code</button>
            <button v-else-if="waysFor(r)[0]" type="button" class="gb-btn" :aria-label="`Open ${r.path}`" :aria-busy="opening === r.path" @click="go(r, waysFor(r)[0]!.way)">{{ opening === r.path ? 'Opening' : 'Open' }}</button>
          </div>
        </div>
        <button v-if="found.length > most && (!shelves || shelvesOf(found).length === 1)" type="button" class="gb-btn lib-more" @click="most += 100">Show {{ Math.min(100, found.length - most) }} more</button>
        <div v-if="!found.length && !data.left" class="gb-empty">
          <template v-if="filtered"><strong>Nothing here has all of that.</strong><span class="gb-dim">Take one word or one button away.</span></template>
          <template v-else><strong>There is no repository in this folder.</strong><span class="gb-dim gb-mono">{{ data.folder }}</span><button type="button" class="gb-btn" @click="chooseFolder('')">Choose the folder</button></template>
        </div>
      </template>

      <TodayView v-else-if="data && view === 'today'" :data="data" :at="at" :opening="opening" :programs="programs" @issue="open" @tree="openTree" @read="read" />

      <IssuesView v-else-if="data && view === 'issues'" :filter="named" :at="at" @search="search" />

      <IssueView v-else-if="data && view === 'issue'" :key="named" :name="named" :data="data" :at="at" :opening="opening" :programs="programs" @loaded="loaded" @board="toBoard" @branch="branchFor" @repo="showRepo" @tree="openTree" />

      <OrganizationsView v-else-if="data && view === 'organizations'" :rows="data.organizations" :job="asks === 'add' ? undefined : data.job" @changed="changed()" @stop="stop" @show="showPlace" @all="askOf('all', $event)" @remove="askOf('leave', $event)" @refresh="refresh" @sync="syncAll" />

      <SettingsView v-else-if="data && view === 'settings'" v-model:auto="auto" v-model:programs="programs" :folder="folder" :busy="!!data.job?.running" @folder="chooseFolder('')" @said="say" />

      <div v-else-if="data">
        <TreeLine v-for="t in data.work" :key="t.dir" :tree="t" :repo="t.repository" :opening="opening === t.dir" :programs="programs" @open="openTree(t, $event)" />
        <div v-if="!data.work.length" class="gb-empty"><strong>No worktree yet.</strong><span class="gb-dim">Each branch in a folder of its own shows here, with its issue and its agent.</span></div>
      </div>
    </main>
    <RepoPanel v-if="data && chosen && view === 'library'" ref="panel" :repo="chosen" :name="nameOf(chosen)" :place="placeOf(chosen)" :trees="treesOf(chosen)" :ways="waysFor(chosen)" :last="last" :programs="programs" :gets="gets(chosen)" :busy="!!data.job?.running" :opening="opening"
      @back="back" @open="go(chosen, $event)" @own="own(chosen)" @settings="toSettings" @get="get(chosen)" @branch="asks = 'worktree'" @run="asks = 'run'" @fork="asks = 'fork'" @kind="correct(chosen, $event)" @remove="asks = 'remove'" @tag="toggle($event, true)" @tree="openTree" />
    <CloneDialog v-if="asks === 'clone' && data" :folder="data.folder" @close="asks = ''" @done="changed()" />
    <CopiesDialog v-if="asks === 'copies'" :repos="repos" @close="asks = ''" @done="changed()" />
    <AddDialog v-if="asks === 'add' && data && folder" :folder="folder" :known="placesOf(repos, data.organizations.map((o) => o.place))" :job="data.job" @close="asks === 'add' && (asks = '')" @done="changed()" @folder="chooseFolder('add')" />
    <FolderDialog v-if="asks === 'folder' && folder" :now="folder" :sample="data?.organizations[0]?.place ?? 'github.com/lab-a'" @close="asks = forAdd ? 'add' : ''" @done="moved" />
    <AskDialog v-if="asks === 'all'" :title="`Get all the code of ${asksOf}?`" yes-word="Get all the code" :look="lookAll" :does="doAll" @close="asks = ''" @done="changed($event)" />
    <AskDialog v-if="asks === 'leave'" :title="`Remove ${asksOf}?`" yes-word="Remove it" :look="() => removeOrganization(asksOf)" :does="leave" @close="asks = ''" @done="changed($event)" />
    <RemoveDialog v-if="asks === 'remove' && chosen" :repo="chosen" :name="nameOf(chosen)" @close="asks = ''" @done="changed($event)" />
    <WorktreeDialog v-if="asks === 'worktree' && treeFor" :repo="treeFor" :name="nameOf(treeFor)" :branch="branchName" @close="asks = branchName = ''" @done="changed($event)" />
    <RunDialog v-if="asks === 'run' && chosen" :repo="chosen" :name="nameOf(chosen)" :tree="last" @close="asks = ''" @done="say($event)" />
    <ForkDialog v-if="asks === 'fork' && chosen" :repo="chosen" :name="nameOf(chosen)" @close="asks = ''" @done="changed()" />
    <LaunchDialog v-if="asks === 'find'" :things="things" :at="at" @close="asks === 'find' && (asks = '')" />
    <TidyDialog v-if="asks === 'tidy'" @close="asks = ''" @done="changed($event)" />
    <div class="lib-toast" role="status"><span v-if="toast" class="gb-toast">{{ toast }}</span></div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, shallowRef, watch } from 'vue';
import { enter, getAllCode, getCode, getHome, getHomeLooks, getPrograms, keepHomeLook, lookAtFolder, markRead, openBoard, refreshHome, removeOrganization, setKind, startWith, stopHome, stopServer, syncHome, type HomeCheckout, type HomeFolder, type HomeIssue, type HomeJob, type HomeNews, type HomePrograms, type HomeRepository, type HomeRows } from '@/api/home';
import { ApiError } from '@/api/http';
import type { IconName } from '@/design/icons';
import LineIcon from '@/design/LineIcon.vue';
import { all as themes, look, share } from '@/design/looks';
import AddDialog from './AddDialog.vue';
import AskDialog from './AskDialog.vue';
import CloneDialog from './CloneDialog.vue';
import CopiesDialog from './CopiesDialog.vue';
import { copyable } from './copies';
import FolderDialog from './FolderDialog.vue';
import ForkDialog from './ForkDialog.vue';
import IssuesView from './IssuesView.vue';
import IssueView from './IssueView.vue';
import LaunchDialog from './LaunchDialog.vue';
import LevelBar from './LevelBar.vue';
import LibraryRail from './LibraryRail.vue';
import OrganizationsView from './OrganizationsView.vue';
import RemoveDialog from './RemoveDialog.vue';
import RepoPanel from './RepoPanel.vue';
import RepoTile from './RepoTile.vue';
import RunDialog from './RunDialog.vue';
import SettingsView from './SettingsView.vue';
import ShelvesView from './ShelvesView.vue';
import TidyDialog from './TidyDialog.vue';
import TodayView from './TodayView.vue';
import TreeLine from './TreeLine.vue';
import WorktreeDialog from './WorktreeDialog.vue';
import { choices, fromQuery, kinds, matches, shelvesOf, sorted, tagsOf, toQuery, type Filter, type Kind } from './find';
import { searchHref, viewOf, type View } from './address';
import type { Thing } from './launch';
import { issueHref } from './links';
import { withHome } from '@/homelink';
import { placesOf, tilde } from './place';
import { lastOf, used, waysOf, type Way } from './opening';
import { useRefreshing } from './refreshing';
import { plural } from './words';

const data = shallowRef<HomeRows | null>(null);
const error = ref('');
const out = ref(false); // home does not answer this browser
const opening = ref(''); // the row pressed, until its board is there
const programs = ref<HomePrograms | null>(null);
const asks = ref<'' | 'clone' | 'copies' | 'remove' | 'worktree' | 'tidy' | 'run' | 'fork' | 'add' | 'folder' | 'all' | 'leave' | 'find'>(''); // the dialog that is open
const asksOf = ref(''); // the organization that it is about
const toast = ref('');
const picked = ref(''); // the path of the repository in the side panel
const detail = ref(false); // on a narrow page the panel takes the list's place
const most = ref(100);
const head = ref<HTMLElement | null>(null);
const box = ref<HTMLInputElement | null>(null);
const panel = ref<InstanceType<typeof RepoPanel> | null>(null);

// the address: #/, #/today, #/worktrees, #/issues/<filter>, #/issue/<name>,
// and the Library's filter after a ?
const readAddress = (): { view: View; name: string; filter: Filter } => {
  const { view, name, query } = viewOf(location.hash);
  return { view, name, filter: fromQuery(query) };
};
const view = ref<View>(readAddress().view);
const named = ref(readAddress().name); // the filter of the issues, or the issue
const issue = ref<HomeIssue | null>(null); // the one shown
const missed = ref(false); // it is not here
const branchName = ref(''); // for the worktree of an issue
const filter = reactive<Filter>(readAddress().filter);
watch(filter, () => {
  most.value = 100;
  if (view.value !== 'library') return;
  const q = toQuery(filter);
  if (!location.hash.startsWith('#/code=')) history.replaceState(null, '', q ? `#/?${q}` : '#/');
});

const repos = computed(() => sorted(data.value?.repositories ?? []));
const at = computed(() => new Map(repos.value.map((r) => [r.path, r])));
const found = computed(() => repos.value.filter((r) => matches(r, filter)));
const chosen = computed(() => found.value.find((r) => r.path === picked.value) ?? (detail.value ? at.value.get(picked.value) : undefined) ?? found.value[0]);
const chips = computed(() => choices(repos.value, filter));
const withCode = computed(() => repos.value.filter((r) => matches(r, { ...filter, here: true })).length);
const filtered = computed(() => toQuery(filter) !== '');
const kindRows = computed(() => (Object.keys(kinds) as Kind[]).map((kind) => ({ kind, on: view.value === 'library' && filter.kind === kind, n: repos.value.filter((r) => matches(r, { ...filter, kind })).length })).filter((k) => k.on || repos.value.some((r) => r.about?.kind === k.kind)));
const yours = computed(() => data.value?.yours ?? 0);
const places = computed<{ href: string; name: string; icon: IconName; n: number | string; needs?: boolean; now: boolean }[]>(() => [
  { href: '#/today', name: 'Today', icon: 'check', n: yours.value || '', needs: yours.value > 0, now: view.value === 'today' },
  { href: '#/', name: 'Library', icon: 'board', n: data.value ? repos.value.length : '', now: view.value === 'library' },
  { href: searchHref(), name: 'Issues', icon: 'search', n: '', now: view.value === 'issues' || view.value === 'issue' },
  { href: '#/worktrees', name: 'Worktrees', icon: 'branch', n: data.value?.work.length || '', now: view.value === 'worktrees' },
  { href: '#/organizations', name: 'Organizations', icon: 'files', n: data.value?.organizations.length || '', now: view.value === 'organizations' },
]);

const headline = computed(() => {
  if (out.value) return 'Home is not open here';
  if (!data.value) return error.value ? 'Home can’t be read' : 'Looking for repositories';
  if (view.value === 'library') return 'Library';
  if (view.value === 'issues') return 'Issues';
  if (view.value === 'organizations') return 'Organizations';
  if (view.value === 'settings') return 'Settings';
  if (view.value === 'issue') return issue.value?.shown_title ?? (missed.value ? 'No such issue here' : 'Reading the issue');
  if (view.value === 'worktrees') return data.value.work.length ? plural(data.value.work.length, 'worktree', 'worktrees') : 'Worktrees';
  return yours.value ? `${plural(yours.value, 'thing waits', 'things wait')} for you` : data.value.left ? 'Reading your repositories' : 'Nothing waits for you';
});
watch([headline, yours], () => (document.title = `${yours.value ? `(${yours.value}) ` : ''}${headline.value}, git-board`), { immediate: true });
const counted = computed(() => {
  const n = found.value.length;
  const all = filtered.value ? `${n} of ${plural(repos.value.length, 'repository', 'repositories')}` : `All ${plural(n, 'repository', 'repositories')}, the last changed first`;
  const left = data.value?.left;
  return left ? `${all}. Still reading ${left}` : data.value?.cut ? `${all}. Not all are here: ${data.value.cut}` : all;
});

const nameOf = (r: HomeRepository) => (r.path === '.' ? data.value?.folder.split('/').at(-1) : r.path.split('/').at(-1)) ?? r.path;
const placeOf = (r: HomeRepository) => (r.path === '.' ? (data.value?.folder ?? '') : `${data.value?.folder}/${r.path}`);
const treesOf = (r: HomeRepository) => data.value?.work.filter((t) => t.repository === r.path) ?? [];
const lineOf = (r: HomeRepository) => {
  if (r.state === 'broken') return `Can’t be read: ${r.reason}`;
  const trees = treesOf(r).length;
  return [r.path.split('/').slice(0, -1).at(-1), tagsOf(r).slice(0, 4).join(', '), trees && plural(trees, 'worktree', 'worktrees'), r.archived && 'archived', r.fork && 'fork'].filter(Boolean).join(' · ');
};
const opens = (r: HomeRepository) => !['broken', 'reading', 'listed'].includes(r.state);
// home made its folder, or none: an archived one gets it with the code
const gets = (r: HomeRepository) => !!r.address && (!!r.made || (r.state === 'listed' && !!r.archived && !r.reason));
const doing = { look: 'Looking at', add: 'Adding', refresh: 'Refreshing', get: 'Getting the code of', clone: 'Getting the code of', fork: 'Forking', check: 'Looking at a sync of', sync: 'Syncing', copy: 'Making the copies on' };
const jobSaid = (j: HomeJob) => (j.error ? `${j.place || 'The refresh'}: ${j.error}` : `${doing[j.kind]} ${j.place || 'your organizations'}${j.total ? `, ${j.done} of ${j.total}` : ''}`);
const auto = useRefreshing(() => data.value, () => void load(), failed);
const refresh = (place: string) => tryIt(() => refreshHome(place), place);
const syncAll = (place: string) => tryIt(() => syncHome(place), place);
const stop = () => tryIt(stopHome);
async function quit() {
  try {
    await stopServer();
    say('Home stops, and the boards that it opened');
  } catch (e) {
    failed(e);
  }
}
async function tryIt(what: () => Promise<unknown>, of = '') {
  try {
    await what();
    await load(true);
  } catch (e) {
    failed(e, of && `${of}: `);
  }
}
function askOf(what: 'all' | 'leave', place: string) {
  asksOf.value = place;
  asks.value = what;
}
async function lookAll() {
  const w = await getAllCode(asksOf.value);
  return { says: w.says, go: w.repositories > 0 };
}
const doAll = () => getAllCode(asksOf.value, true).then(() => '');
const leave = async () => (await removeOrganization(asksOf.value, true)).stays ?? `${asksOf.value} is removed`;
function showPlace(place: string) {
  location.hash = `#/?${toQuery({ words: `${place}/`, kind: '', tags: [], here: false })}`;
}

function toggle(tag: string, only = false) {
  if (only) clear();
  filter.tags = filter.tags.includes(tag) ? filter.tags.filter((t) => t !== tag) : [...filter.tags, tag];
  if (only) back();
}
function clear() {
  Object.assign(filter, { words: '', kind: '', tags: [], here: false });
}
function pickKind(kind: Kind) {
  filter.kind = filter.kind === kind ? '' : kind;
  if (view.value !== 'library') location.hash = `#/?${toQuery(filter)}`;
}
// a shelf's own kind; those without one are the list's
function pickShelf(kind: string) {
  if (kind) filter.kind = kind;
  else shelves.value = false;
}
const AS = 'gb.library.as';
const shelves = ref(false);
try {
  shelves.value = localStorage.getItem(AS) === 'shelves';
} catch {
  // a private window: the list
}
watch(shelves, (on) => {
  try {
    if (on) localStorage.setItem(AS, 'shelves');
    else localStorage.removeItem(AS);
  } catch {
    // it lasts until the next load
  }
});
const narrow = window.matchMedia('(max-width: 1099px)');
function choose(r: HomeRepository) {
  picked.value = r.path;
  if (!narrow.matches) return;
  detail.value = true;
  window.scrollTo({ top: 0 });
  void nextTick(() => panel.value?.focus());
}
function back() {
  if (!detail.value) return;
  detail.value = false;
  void nextTick(() => document.querySelector<HTMLElement>('.gb-row[aria-current] .gb-name')?.focus());
}

const folder = ref<HomeFolder | null>(null); // where home is
const forAdd = ref(false); // the folder is chosen on the way to an organization
function chooseFolder(from: '' | 'add') {
  forAdd.value = from === 'add';
  asks.value = 'folder';
}
function moved() {
  picked.value = '';
  clear();
  changed();
}
watch(() => data.value?.folder, (f) => f && void lookAtFolder().then((x) => (folder.value = x), failed));

let timer = 0;
async function load(again = false) {
  clearTimeout(timer);
  try {
    data.value = await getHome(again);
    error.value = '';
    out.value = false;
  } catch (e) {
    failed(e);
  }
  clearTimeout(timer);
  // a page nobody sees reads nothing, nor one that gets no answer
  if (!document.hidden && !out.value) timer = window.setTimeout(() => void load(), data.value?.reading || data.value?.job?.running ? 400 : 10_000);
}
function failed(e: unknown, of = '') {
  error.value = of + (e instanceof Error ? e.message : String(e));
  if (e instanceof ApiError && e.code === 'not-connected') {
    out.value = true;
    data.value = null;
    return;
  }
  clearTimeout(timer); // the reason stays until the next look
  timer = window.setTimeout(() => void load(), 10_000);
}
// start gives back the code of the address, if it has one, then reads
let shared = false; // the look is this computer's, once home answers
async function start() {
  let refused: unknown;
  // the address can name a view too: a notification opens its issue
  if (await enter().catch((e: unknown) => ((refused = e), false))) onHash();
  await load();
  if (!out.value && !shared) {
    shared = true;
    share(getHomeLooks, keepHomeLook);
  }
  if (!out.value) programs.value = await getPrograms().catch(() => null); // without them Open is the board
  if (refused && out.value) failed(refused); // it says more than the reading does
}

async function open(repository: string, issue = '', key = repository + issue) {
  if (opening.value) return;
  // without a board, home itself shows the issue
  if (issue && at.value.get(repository)?.issues) return void (location.hash = issueHref({ repository, id: issue }));
  opening.value = key;
  try {
    location.assign(withHome((await openBoard(repository, issue)).url, location.href));
  } catch (e) {
    opening.value = '';
    failed(e, `${repository}: `);
    window.scrollTo({ top: 0 });
  }
}
// the ways to open a repository: in the worktree used last, or its own checkout
const recent = ref(0); // changes when another worktree was used
const last = computed(() => (void recent.value, chosen.value && lastOf(chosen.value, treesOf(chosen.value))));
const forgeOf = (r: HomeRepository) => r.address || r.origin || '';
const waysFor = (r: HomeRepository) => waysOf({ code: r.level === 'code' && r.state !== 'broken', board: opens(r), agent: !!lastOf(r, treesOf(r))?.terminal, forge: forgeOf(r) }, programs.value);
function own(r: HomeRepository) {
  used(r.path, '');
  recent.value++;
}
async function go(r: HomeRepository, way: Way, tree = lastOf(r, treesOf(r)), key = r.path) {
  if (way === 'forge') return void window.open(`https://${forgeOf(r)}`, '_blank', 'noopener,noreferrer');
  if (way === 'board') return open(r.path, tree?.id, key);
  if (opening.value) return;
  opening.value = key;
  try {
    await startWith(r.path, tree?.dir ?? '', way);
    used(r.path, tree?.dir ?? '');
    recent.value++;
    say(`${tree?.branch || nameOf(r)} opens in ${waysOf({ code: true, board: false, agent: true, forge: '' }, programs.value).find((w) => w.way === (way === 'agent' ? 'terminal' : way))?.name}`);
  } catch (e) {
    failed(e, `${nameOf(r)}: `);
    window.scrollTo({ top: 0 });
  }
  opening.value = '';
}
const openTree = (t: HomeCheckout, way: Way) => {
  const r = at.value.get(t.repository);
  if (r) void go(r, way, t, t.dir);
};
// what Ctrl K has, the issues aside
const things = computed<Thing[]>(() => {
  const d = data.value;
  if (!d || asks.value !== 'find') return [];
  const to = (href: string) => () => void (location.hash = href);
  const of = (r: HomeRepository): Thing => {
    const way = waysFor(r)[0];
    const show = () => showRepo(r);
    const says = !way ? 'Show' : way.way === 'forge' ? way.name : way.way === 'board' ? 'Open the board' : `Open in ${way.name}`;
    return { id: `r:${r.path}`, name: nameOf(r), also: r.path, says, icon: 'files', repo: r, go: way ? () => void go(r, way.way) : show, show };
  };
  const tree = (t: HomeCheckout): Thing => {
    const name = programs.value?.editors.find((p) => p.id === programs.value?.editor)?.name;
    const said = [t.repository, t.title].filter(Boolean).join(', ');
    return { id: `t:${t.dir}`, name: t.branch || t.dir, also: said, says: name ? `Open in ${name}` : 'Show', icon: 'branch', go: name ? () => openTree(t, 'editor') : to('#/worktrees') };
  };
  const acts: [string, IconName, () => void][] = [
    ['Get a repository', 'plus', () => (asks.value = 'clone')],
    ['Add an organization', 'plus', () => (asks.value = 'add')],
    ['Change the folder of your repositories', 'files', () => chooseFolder('')],
    ['Tidy up the worktrees', 'branch', () => (asks.value = 'tidy')],
    ['Choose the programs', 'settings', toSettings],
    ['Read again', 'clock', () => void load(true)],
    ['Stop home', 'x', () => void quit()],
  ];
  return [
    ...repos.value.slice(0, 4).map(of),
    ...d.work.slice(0, 2).map(tree),
    ...[...places.value, { href: '#/settings', name: 'Settings', icon: 'settings' as const }].map((p): Thing => ({ id: p.href, name: p.name, also: '', says: 'Go there', icon: p.icon, go: to(p.href) })),
    ...repos.value.slice(4).map(of),
    ...d.work.slice(2).map(tree),
    ...acts.filter(([name]) => (name !== 'Choose the programs' || programs.value) && (name !== 'Tidy up the worktrees' || d.work.length) && !(d.job?.running && /^(Get|Add)/.test(name))).map(([name, icon, act]): Thing => ({ id: name, name, also: '', says: 'Do it', icon, go: act, asked: true })),
    ...[{ id: '', name: 'as the computer' }, ...themes.value].map((l): Thing => ({ id: `look:${l.id}`, name: `Theme: ${l.name}`, also: 'colours look', says: look.value === l.id ? 'It has it' : 'Take it', icon: 'settings', asked: true, go: () => (look.value = l.id) })),
  ];
});
let told = 0;
function say(text: string) {
  toast.value = text;
  clearTimeout(told);
  told = window.setTimeout(() => (toast.value = ''), 3000);
}
// after a dialog's act: the rows are read again
function changed(text = '') {
  if (text) say(text);
  void load(true);
}
async function correct(r: HomeRepository, kind: string) {
  try {
    await setKind(r.path, kind);
    filter.kind = ''; // it may have been the old one
    picked.value = r.path;
    await load(true);
  } catch (e) {
    failed(e, `${nameOf(r)}: `);
  }
}
async function get(r: HomeRepository) {
  try {
    await getCode(r.address!);
    await load(true);
  } catch (e) {
    failed(e, `${r.path}: `);
  }
}
const toSettings = () => void (location.hash = '#/settings');
const search = (filter: string) => (location.hash = searchHref(filter));
const toBoard = (repository: string, id: string) => open(repository, id);
function loaded(i: HomeIssue | null) {
  issue.value = i;
  missed.value = !i;
  // what this page showed is read: what came since stays new
  if (i?.events?.length) void read([{ repository: i.repository, id: i.id, events: i.events.map((e) => e.id) }]);
}
const treeFor = computed(() => (view.value === 'issue' && issue.value ? at.value.get(issue.value.repository) : chosen.value));
function branchFor(name: string) {
  branchName.value = name;
  asks.value = 'worktree';
}
function showRepo(r: HomeRepository) {
  clear();
  picked.value = r.path;
  detail.value = narrow.matches;
  kept = true;
  location.hash = '#/';
}
let kept = false; // the way to the Library has a repository chosen
async function read(rows: Pick<HomeNews, 'repository' | 'id' | 'events'>[]) {
  try {
    await markRead(rows.map((n) => ({ repository: n.repository, id: n.id, events: n.events })));
    await load(true);
  } catch (e) {
    failed(e);
  }
}

const onHash = () => {
  if (location.hash.startsWith('#/code=')) return void start(); // pasted over this page's address
  const now = readAddress();
  view.value = now.view;
  named.value = now.name;
  issue.value = null;
  missed.value = false;
  if (now.view === 'library' && toQuery(now.filter) !== toQuery(filter)) Object.assign(filter, now.filter);
  detail.value = kept && detail.value;
  kept = false;
  window.scrollTo({ top: 0 });
  void nextTick(() => head.value?.focus({ preventScroll: true }));
};
const onSeen = () => !document.hidden && void load();
const onShow = () => (opening.value = ''); // back from a board
const onKey = (e: KeyboardEvent) => {
  const typing = (e.target instanceof HTMLInputElement && e.target.type !== 'radio') || e.target instanceof HTMLSelectElement;
  if (asks.value) return;
  if (e.key === 'k' && (e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey) {
    e.preventDefault();
    if (data.value) asks.value = 'find';
    return;
  }
  if (!typing && !e.ctrlKey && !e.metaKey && !e.altKey && !e.shiftKey && !e.repeat && view.value === 'library' && chosen.value) {
    const way = waysFor(chosen.value).find((w) => w.key === e.key);
    if (way) return e.preventDefault(), void go(chosen.value, way.way);
  }
  if (e.key !== '/' || typing || e.ctrlKey || e.metaKey || e.altKey) return;
  e.preventDefault();
  // the box that is there takes the focus now: a letter typed right after is
  // its own
  const box = () => document.querySelector<HTMLInputElement>('.lib-main .gb-search input');
  const take = () => {
    box()?.focus();
    box()?.select();
  };
  if ((view.value === 'library' || view.value === 'issues') && !detail.value) return take();
  if (view.value !== 'library' && view.value !== 'issues') location.hash = '#/';
  detail.value = false;
  void nextTick(() => window.setTimeout(take));
};
onMounted(() => {
  window.addEventListener('hashchange', onHash);
  window.addEventListener('pageshow', onShow);
  window.addEventListener('keydown', onKey);
  document.addEventListener('visibilitychange', onSeen);
  void start();
});
onBeforeUnmount(() => {
  clearTimeout(timer);
  clearTimeout(told);
  window.removeEventListener('hashchange', onHash);
  window.removeEventListener('pageshow', onShow);
  window.removeEventListener('keydown', onKey);
  document.removeEventListener('visibilitychange', onSeen);
});
</script>

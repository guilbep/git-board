<template>
  <AppHeader :views="viewNames" />

  <div class="page" :class="{ 'page-filters-hidden': filtersHidden }">
    <!-- the filters folded to a rail (wide screens): its badge counts the
         filters still applied -->
    <div v-if="filtersHidden" class="filters-rail">
      <button
        type="button"
        class="filters-rail-show"
        :aria-label="activeFilters ? `Show filters, ${activeFilters} applied` : 'Show filters'"
        title="Show filters"
        @click="filtersHidden = false"
      >
        <GbIcon name="filter" small />
        <span class="filters-rail-label">Filters</span>
        <span v-if="activeFilters" class="filters-rail-badge">{{ activeFilters }}</span>
      </button>
      <!-- the panel's ?, kept when it folds -->
      <FilterHelp align="left" @try="tryWord" />
    </div>
    <FilterSidebar
      v-show="!filtersHidden"
      @mouseenter="inFilters = true"
      @mouseleave="inFilters = false"
      @focusin="inFilters = true"
      @focusout="inFilters = false"
      @hide="filtersHidden = true"
      :facets="facetList"
      :sel="sel"
      :fields="fields"
      :modified="modified"
      @set="setFacet"
      @reset="resetAll"
      @try="tryWord"
    />

    <main class="main">
      <div v-if="configError" class="gb-alert gb-alert-danger notice" role="alert">
        <b>Could not load the board configuration.</b> {{ configError }}
        <button type="button" class="gb-btn gb-btn-sm" @click="loadConfig">Try again</button>
      </div>
      <div v-if="unknownView" class="gb-alert gb-alert-warning notice" role="alert">
        There is no saved view named “{{ unknownView }}”. Showing {{ activeView ? viewLabel(activeView) : 'all open issues' }} instead.
      </div>

      <!-- the saved views, a tab each in the file's order; the layout, a
           switch on any of them -->
      <div class="page-top">
        <h1 class="page-h1">Issues{{ activeView ? `: ${viewLabel(activeView)}` : '' }}</h1>
        <button type="button" class="gb-btn gb-btn-primary" :disabled="!writes" :title="writes ? 'New issue (keyboard: c)' : 'The project’s own people write here'" aria-keyshortcuts="c" @click="newOpen = true"><GbIcon name="plus" small /> New issue</button>
      </div>
      <div class="view-head">
        <nav class="view-tabs" aria-label="Views">
          <router-link
            v-for="name in viewNames"
            :key="name"
            class="gb-tab"
            :to="{ path: '/', query: { view: name } }"
            :aria-current="name === activeView ? 'page' : undefined"
          >{{ viewLabel(name) }}</router-link>
        </nav>
        <p class="view-meta">
          <span v-if="loading && buckets">Updating…</span>
        </p>
        <div class="layout-switch" role="group" aria-label="Layout">
          <button v-for="l in layouts" :key="l" type="button" :aria-pressed="layout === l" @click="setLayout(l)">{{ displayName(l) }}</button>
        </div>
      </div>

      <!-- toolbar, unsaved-view bar and count stick under the header
           (wide screens); their height feeds --gb-tools-h, which the
           table's column titles and the board's height use -->
      <div ref="tools" class="tools">
      <div class="toolbar">
        <div class="toolbar-field toolbar-search">
          <label class="gb-label" for="filter">Filter</label>
          <!-- a combobox (FilterBox): examples from this board when empty,
               completions with their counts as you type -->
          <FilterBox ref="filterBox" :model-value="filter" :fields="fields" :values="values" :facets="facetList" @update:model-value="setFilter" />
        </div>
        <div class="toolbar-field">
          <label class="gb-label" for="group">Group by</label>
          <select id="group" v-model="groupField" class="gb-select" @change="regroupBy">
            <option value="">No grouping</option>
            <option v-for="name in groupChoices" :key="name" :value="name">{{ displayName(name) }}</option>
          </select>
        </div>
        <div v-if="layout === 'board' && groupField" class="toolbar-field toolbar-lanes" title="Which columns this board shows">
          <span class="gb-label">Lanes</span>
          <LaneChooser v-model:lanes="lanes" v-model:limits="limits" :values="laneValues" :field="groupField" />
        </div>
        <!-- A table sorts from its column headers; a board has none. -->
        <div v-if="layout === 'board'" class="toolbar-field">
          <label class="gb-label" for="sort">Sort cards by</label>
          <select id="sort" class="gb-select" :value="sortValue" @change="onSortSelect">
            <option value="">Default order</option>
            <option v-for="o in sortChoices" :key="o.value" :value="o.value">{{ o.label }}</option>
          </select>
        </div>
      </div>

      <div v-if="buckets" class="status" role="status">
        <span><b>{{ count }}</b>{{ count === total ? '' : ` of ${total}` }} {{ total === 1 ? 'issue' : 'issues' }}</span>
        <template v-if="changed.size || onlyChanged">
          <span class="status-sep" aria-hidden="true">|</span>
          <button type="button" class="changed-toggle" :aria-pressed="onlyChanged" @click="onlyChanged = !onlyChanged">
            <span class="gb-changed-dot" aria-hidden="true" />Changed since your last visit ({{ changed.size }})
          </button>
          <button v-if="changed.size" type="button" class="changed-seen" @click="markAllSeen">Mark all seen</button>
        </template>
        <BoardAge />
        <!-- What differs from the saved view (ViewBar), at the row's end:
             saved into .git-board.toml for everyone, or dropped -->
        <ViewBar :draft="draft" :view="view" :active-view="activeView" :view-layout="viewLayout" @saved="onViewSaved" @discard="resetAll" />
      </div>
      </div>

      <div :aria-busy="loading">
        <div v-if="listError" class="gb-alert gb-alert-danger" role="alert">
          <b>Could not load issues.</b> {{ listError }}
        </div>
        <p v-else-if="!buckets" class="state">Loading issues…</p>
        <div v-else-if="total === 0" class="state state-empty">
          <p v-if="isNew" class="state-title">This board is new.</p>
          <p v-if="isNew"><router-link to="/start" class="gb-btn gb-btn-primary gb-btn-sm">Set up this board</router-link></p>
          <p v-else class="state-title">No issues match this filter.</p>
          <p v-if="modified"><button type="button" class="gb-btn gb-btn-sm" @click="resetAll">Back to {{ activeView || 'the open issues' }}</button></p>
          <p v-else-if="broader">Try a broader one: <button type="button" class="gb-linkbtn" @click="setFilter(broader)"><code>{{ broader }}</code></button></p>
        </div>
        <div v-else-if="layout === 'board'">
          <p v-if="moveError" class="gb-alert gb-alert-danger notice" role="alert"><b>Not moved.</b> {{ moveError }}</p>
          <p v-if="laneView.hidden || (showAllLanes && lanes)" class="lanes-note">
            <template v-if="showAllLanes">Every {{ groupField }} shown, beyond this board's lanes.
              <button type="button" class="lanes-note-btn" @click="showAllLanes = false">Back to its lanes</button></template>
            <template v-else>{{ laneView.hidden }} issue{{ laneView.hidden === 1 ? '' : 's' }} in other {{ groupField }} values {{ laneView.hidden === 1 ? 'is' : 'are' }} not on this board.
              <button type="button" class="lanes-note-btn" @click="showAllLanes = true">Show every lane</button></template>
          </p>
          <IssueBoard
            :buckets="laneView.shown"
            :limits="limits"
            :changed="changed"
            :names="names"
            :fields="fields"
            :group="groupField"
            :ranked="sort?.key === RANK && !sort.desc && fields[RANK]?.type === 'number'"
            @open="openIssue"
            @move="onMove"
            @move-many="onMoveMany"
            @rank="onRank"
            @more="lists.more"
          />
        </div>
        <template v-else-if="layout === 'roadmap'">
          <component
            :is="RoadmapView"
            v-if="RoadmapView"
            :buckets="shown.filter((b) => b.issues.length)"
            :group="groupField"
            :fields="fields"
            @open="openIssue"
          />
        </template>
        <IssueTable
          v-else
          :buckets="shown.filter((b) => b.issues.length)"
          :changed="changed"
          :names="names"
          :fields="fields"
          :group="groupField"
          :sort="sort"
          :columns="columns"
          @open="openIssue"
          @sort="sortBy"
          @changed="load()"
          @more="lists.more"
          @update:columns="(c) => (columns = c)"
        />
      </div>
    </main>
  </div>

  <GbDialog
    v-model="detailOpen"
    :position="panelMode === 'side' ? 'right' : 'standard'"
    :full-height="panelMode === 'side'"
    :class="`gb-dialog-${panelMode}`"
    :blur="panelMode === 'wide'"
    no-route-dismiss
    no-focus
    @hide="closePanel"
  >
    <component
      :is="IssuePanel"
      v-if="IssuePanel && detailId"
      :id="detailId"
      :key="detailId"
      :names="names"
      :fields="fields"
      :title="detailTitle"
      :crumb="crumb"
      :position="position"
      :has-prev="!!near.prev"
      :has-next="!!near.next"
      :find-ref="findRef"
      @close="detailOpen = false"
      @prev="step(-1)"
      @next="step(1)"
      @changed="load()"
      @open="openId"
    />
    <h2 v-else-if="detailId" class="h5 gb-dialog-body">{{ detailTitle }}</h2>
  </GbDialog>

  <GbDialog v-model="newOpen">
    <component :is="NewIssueDialog" v-if="NewIssueDialog" :names="names" :fields="fields" :view="activeView" :prefill="prefill" @close="newOpen = false" @created="onCreated" />
  </GbDialog>
</template>

<script setup lang="ts">
import { begin } from '@/interaction';
import { prefetchThread } from '@/issue';
import GbDialog from '@/components/GbDialog.vue';
import FilterBox from '@/components/FilterBox.vue';
import BoardAge from '@/components/BoardAge.vue';
import ViewBar from '@/components/ViewBar.vue';
import FilterHelp from '@/components/FilterHelp.vue';
import { keyContext, noteUse } from '@/keys';
import { debounced, onLive } from '@/live';
import { boardReload } from '@/livereload';
import { neighbours } from '@/panelnav';
import { panelMode } from '@/panelsize';
import { filtersHidden, newIssueRequested, recordRecent } from '@/commands';
import { writes } from '@/me';
import { numberName } from '@/palette';
import { changedSince, loadVisit, saveVisit, visit } from '@/lastvisit';
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { clientId, getFields, getState, isStale, message, patchIssue, type FieldConfig, type Issue } from '@/api';
import type { Bucket } from '@/bucket';
import { apiSort, useBoardLists } from '@/boardlists';
import { configModel, loadConfigModel } from '@/configmodel';
import type { ViewConfig } from '@/configparse';
import { namespaces, parseSelection, parseSort, prefillFrom } from '@/facets';
import { loadColors, values } from '@/colors';
import { completeTerms, composeFilter, withFacet } from '@/viewfilter';
import { displayName, orderBuckets, viewLabel } from '@/fields';
import AppHeader from '@/components/AppHeader.vue';
import FilterSidebar from '@/components/FilterSidebar.vue';
import IssueBoard from '@/components/IssueBoard.vue';
import { RANK, rankLabels } from '@/rank';
import LaneChooser from '@/components/LaneChooser.vue';
import { boardLanes, noneFirst } from '@/lanes';
import IssueTable from '@/components/IssueTable.vue';
import GbIcon from '@/components/GbIcon.vue';
import { late } from '@/late';
import { boardAfter } from '@/local/store';

const route = useRoute();
const router = useRouter();

const views = computed<Record<string, ViewConfig>>(() => configModel.value?.views ?? {});
const fields = ref<Record<string, FieldConfig>>({});
const lists = useBoardLists(fields);
const configError = ref('');

// The filter (the Filter box, ?filter= in the URL once it differs from the
// view's) and the grouping go to the server, which matches and counts the
// facets; the sort below orders its answer here, and lives in the URL.
const groupField = ref('');
const columns = ref<string[] | undefined>(); // the table's, the view's until changed (tablecols.ts)
const lanes = ref<string[] | undefined>(); // the board's, the view's until changed (lanes.ts)
const limits = ref<Record<string, number> | undefined>();
const showAllLanes = ref(false);

const buckets = lists.buckets; // null until a load lands
const loading = lists.loading;
const listError = lists.error;

const viewNames = computed(() => configModel.value?.view_order ?? []); // the file's order
const requestedView = computed(() => (typeof route.query.view === 'string' ? route.query.view : ''));
// The view in the URL, or the first one when none is asked for.
const activeView = computed(() =>
  requestedView.value in views.value ? requestedView.value : (viewNames.value[0] ?? ''),
);
const unknownView = computed(() =>
  requestedView.value && viewNames.value.length && !(requestedView.value in views.value)
    ? requestedView.value
    : '',
);
const view = computed(() => views.value[activeView.value]);
const layouts = ['table', 'board', 'roadmap'];
const viewLayout = computed(() => view.value?.layout || 'table');
// the view's layout, or the switch's (?layout=, so a link keeps it)
const layout = computed(() => {
  const l = route.query.layout;
  return typeof l === 'string' && layouts.includes(l) ? l : viewLayout.value;
});

type Patch = Record<string, string | string[] | undefined>;
/** Merge keys into the URL query; undefined removes one. */
const setQuery = (patch: Patch) => router.replace({ query: { ...route.query, ...patch } });

const viewFilter = computed(() => view.value?.filter ?? 'is:open');
const filter = computed(() => (typeof route.query.filter === 'string' ? route.query.filter : viewFilter.value));
// what the board shows: the filter without a term still being typed (prio:)
const applied = computed(() => completeTerms(filter.value));
// the empty state's suggestion: the filter one term shorter (never the
// filter itself)
const broader = computed(() => filter.value.trim().split(/\s+/).slice(0, -1).join(' '));
function setFilter(f: string) {
  return setQuery({ filter: f === viewFilter.value ? undefined : f });
}
const sort = computed(() =>
  parseSort(typeof route.query.sort === 'string' ? route.query.sort : (view.value?.sort ?? '')),
);
const sortValue = computed(() => (typeof route.query.sort === 'string' ? route.query.sort : ''));

// Try, in "How filtering works": the word joins what the box holds
const filterBox = ref<InstanceType<typeof FilterBox> | null>(null);
function tryWord(term: string) {
  const f = filter.value.trim();
  void setFilter(f ? `${f} ${term}` : term);
  void nextTick(() => filterBox.value?.focus());
}

// the facets, the server's for the filter: the ticks are the values it
// lets through, a tick writes a new filter
const facetList = lists.facets;
const sel = computed(() => Object.fromEntries(facetList.value.map((f) => [f.key, f.selected])));
function setFacet(key: string, values: string[]) {
  const f = facetList.value.find((x) => x.key === key);
  if (f) void setFilter(withFacet(f, values)).then(() => load());
}

// the filters panel hidden to a rail (commands.ts: the palette toggles it
// too): its badge counts the facets the filter narrows
const activeFilters = computed(() => facetList.value.filter((f) => f.selected.length).length);
const modified = computed(
  () =>
    applied.value !== completeTerms(viewFilter.value) ||
    groupField.value !== (view.value?.group ?? '') ||
    Object.keys(route.query).some((k) => k !== 'view' && k !== 'issue'),
);

const all = computed(() => (buckets.value ?? []).flatMap((b) => b.issues));

// Since your last visit (lastvisit.ts): each view remembers the visit
// before this one; the issues changed since get a dot, and can be shown
// alone.
const visitPrev = ref<number | null>(null);
const onlyChanged = ref(false);
const changed = computed(() => changedSince(all.value, visitPrev.value));
watch(
  activeView,
  (v) => {
    const rec = visit(loadVisit(v), Date.now());
    saveVisit(v, rec);
    visitPrev.value = rec.prev;
    onlyChanged.value = false;
  },
  { immediate: true },
);
function markAllSeen() {
  const now = Date.now();
  saveVisit(activeView.value, { prev: now, current: now });
  visitPrev.value = now;
  onlyChanged.value = false;
}

// the sticky tools' height, for what sticks under them
const tools = ref<HTMLElement | null>(null);
let toolsObserver: ResizeObserver | undefined;
onMounted(() => {
  toolsObserver = new ResizeObserver(([e]) => document.documentElement.style.setProperty('--gb-tools-h', `${Math.ceil(e!.borderBoxSize[0]?.blockSize ?? e!.contentRect.height)}px`));
  if (tools.value) toolsObserver.observe(tools.value);
});
onBeforeUnmount(() => {
  toolsObserver?.disconnect();
  document.documentElement.style.removeProperty('--gb-tools-h');
});
const names = computed(() => namespaces(all.value, fields.value));
// the server sorts each list; the page only leaves out what didn't change
const shown = computed<Bucket[]>(() =>
  orderBuckets(buckets.value ?? [], groupField.value, fields.value).map((b) =>
    onlyChanged.value ? { ...b, issues: b.issues.filter((i) => changed.value.has(i.id)), total: undefined, next: undefined } : b,
  ),
);
// A kanban shows every option of the field it's grouped by, empty or not,
// so a card can be dropped there.
const boardBuckets = computed(() => {
  const options = fields.value[groupField.value]?.options ?? [];
  const present = new Set(shown.value.map((b) => b.group));
  const empty = options.filter((o) => !present.has(o)).map((o): Bucket => ({ group: o, issues: [], total: 0 }));
  return noneFirst(orderBuckets([...shown.value, ...empty], groupField.value, fields.value));
});

// lanes are values of the field grouped by: another field, every lane
function regroup() {
  lanes.value = undefined;
  limits.value = undefined;
  showAllLanes.value = false;
  void load();
}

// the board's lanes (a board per role), the other values' issues counted
const laneView = computed(() => (showAllLanes.value ? { shown: boardBuckets.value, hidden: 0 } : boardLanes(boardBuckets.value, lanes.value)));
const laneValues = computed(() => {
  const vs = boardBuckets.value.map((b) => b.group);
  return vs.includes('(none)') ? vs : [...vs, '(none)'];
});

// A card dropped in another lane takes its value: moved at once, saved in
// one label change from the version the card was read at (the old value
// out, the new in). Picked cards, or a lane's "Move all to…": one change
// each, in turn; the first refusal stops and says which. A card someone
// changed meanwhile (412) isn't moved: the board reloads to show it.
const moveError = ref('');
const labelsFor = (from: string, to: string) => ({
  add: to === '(none)' ? [] : [`${groupField.value}:${to}`],
  remove: from === '(none)' ? [] : [`${groupField.value}:${from}`],
});
async function onMoveMany(moves: { issue: Issue; from: string }[], to: string) {
  moveError.value = '';
  for (const { issue, from } of moves) lists.moved(issue, from, to);
  for (const [n, { issue, from }] of moves.entries()) {
    try {
      await patchIssue(issue.id, issue.version, { labels: labelsFor(from, to) });
    } catch (e: unknown) {
      // after the alert's "Not moved."
      moveError.value = `“${issue.shown_title}”: ${moveWhy(e)} ${n} of ${moves.length} moved before it, the rest not tried.`;
      break;
    }
  }
  void load();
}
const moveWhy = (e: unknown) => (isStale(e) ? 'it changed meanwhile; the board shows it as it is now, move it again.' : `${message(e)}.`);
async function onMove(issue: Issue, from: string, to: string) {
  moveError.value = '';
  lists.moved(issue, from, to);
  try {
    await patchIssue(issue.id, issue.version, { labels: labelsFor(from, to) });
  } catch (e: unknown) {
    moveError.value = moveWhy(e);
  }
  void load();
}

// Sorted by rank, a card dropped between two cards takes a rank between
// theirs (rank.ts): one change a card written, the lane's label too when
// the lane changed. The first refusal stops and says which.
async function onRank(writes: { issue: Issue; rank: number }[], dragged: Issue, from: string, to: string) {
  moveError.value = '';
  if (from !== to) lists.moved(dragged, from, to);
  for (const [n, { issue, rank }] of writes.entries()) {
    const labels = rankLabels(issue, rank);
    if (issue.id === dragged.id && from !== to) {
      const lane = labelsFor(from, to);
      labels.add.push(...lane.add);
      labels.remove.push(...lane.remove);
    }
    try {
      await patchIssue(issue.id, issue.version, { labels });
    } catch (e: unknown) {
      moveError.value = `“${issue.shown_title}”: ${moveWhy(e)} ${n} of ${writes.length} ranked before it, the rest not tried.`;
      break;
    }
  }
  void load();
}

const total = computed(() => lists.total.value);
const count = computed(() => (onlyChanged.value ? changed.value.size : total.value));


// New issue starts with the fields the filter picks one value of
const prefill = computed(() => prefillFrom(facetList.value, fields.value));

// A header click sorts ascending, a second one descending.
function sortBy(key: string) {
  const s = sort.value;
  void setQuery({ sort: s?.key === key && !s.desc ? `-${key}` : key });
}

const sortChoices = computed(() =>
  [
    { key: 'title', label: 'Title' },
    { key: 'created', label: 'Created' },
    { key: 'updated', label: 'Updated' },
    ...names.value.map((n) => ({ key: n, label: displayName(n) })),
  ].flatMap(({ key, label }) => [
    { value: key, label: `${label}, ascending` },
    { value: `-${key}`, label: `${label}, descending` },
  ]),
);

// a board by nothing is one column: the switch groups it by status, when
// there's one, and takes that back on the way out
let switchGrouped = false;
// the switch was clicked: the fields, or the view, may come after it
let wantsLanes = false;
function groupLanes(): boolean {
  if (!wantsLanes || layout.value !== 'board' || groupField.value || !groupChoices.value.includes('status')) return false;
  groupField.value = 'status';
  switchGrouped = true;
  regroup();
  return true;
}
function regroupBy() {
  wantsLanes = false; // the person's own choice, no grouping too
  regroup();
}
async function setLayout(l: string) {
  wantsLanes = l === 'board';
  await setQuery({ layout: l === viewLayout.value ? undefined : l });
  if (l === 'board') {
    groupLanes();
  } else if (switchGrouped && groupField.value === 'status') {
    groupField.value = view.value?.group ?? '';
    switchGrouped = false;
    regroup();
  }
}

function onSortSelect(event: Event) {
  void setQuery({ sort: (event.target as HTMLSelectElement).value || undefined });
}

// The fields found on the issues, plus the view's own group key.
const groupChoices = computed(() => {
  const g = view.value?.group;
  return g && !names.value.includes(g) ? [...names.value, g] : names.value;
});
watch(groupChoices, groupLanes);

// The view as the page shows it now, and whether that differs from the
// saved one: the bar offers to save it into .git-board.toml.
const draft = computed<ViewConfig>(() => ({
  layout: layout.value,
  filter: applied.value,
  group: groupField.value,
  sort: sortValue.value || (view.value?.sort ?? ''),
  columns: columns.value,
  lanes: lanes.value,
  limits: limits.value,
}));
// a view saved from the bar: it, without the URL's filter and sort it
// now holds
async function onViewSaved(name: string) {
  await router.replace({ query: { view: name } });
  resetView();
}

// The file first (the views): the list waits for nothing else. The fields
// come beside the first list, the values' colors and suggestions after it.
let fieldsRead: Promise<Record<string, FieldConfig>> | null = null;
async function loadConfig() {
  configError.value = '';
  try {
    await loadConfigModel();
    fieldsRead = getFields();
    fields.value = await fieldsRead;
  } catch (e: unknown) {
    configError.value = message(e);
  }
}

// Back to the view's grouping, columns and lanes (the URL's filter stays:
// a shared link keeps it).
function resetView() {
  switchGrouped = false;
  groupField.value = view.value?.group ?? '';
  columns.value = view.value?.columns;
  lanes.value = view.value?.lanes;
  limits.value = view.value?.limits;
  showAllLanes.value = false;
  if (!groupLanes()) void load();
}

async function resetAll() {
  wantsLanes = false;
  await router.replace({ query: requestedView.value ? { view: requestedView.value } : {} });
  resetView();
}

let loaded = ''; // the filter last asked for
let colorsAsked = false;
async function load(keep = false) {
  loaded = applied.value;
  await lists.load({ filter: applied.value, group: groupField.value, sort: apiSort(sort.value) }, keep);
  if (!colorsAsked && fieldsRead) {
    colorsAsked = true;
    void fieldsRead.then(loadColors, () => {});
  }
}
watch(sort, () => {
  begin('sort');
  void load();
});

watch(activeView, (_, before) => {
  if (before) wantsLanes = false; // another view, not the first one to arrive
  resetView();
});

// the filter runs on the server (git-bug's full-text index for words):
// asked once typing pauses, unless a tick or the view asked already
let filterTimer: ReturnType<typeof setTimeout> | undefined;
watch(applied, () => {
  begin('apply filter'); // timed to the paint after its lists (interaction.ts)
  clearTimeout(filterTimer);
  filterTimer = setTimeout(() => applied.value !== loaded && void load(), 50);
});

// An older link (?q=words&f.status=ready): its filter, in the box.
function upgradeLink() {
  const ticks = parseSelection(route.query);
  const words = typeof route.query.q === 'string' ? route.query.q : '';
  if (!words && !Object.keys(ticks).length) return;
  const rest = Object.fromEntries(Object.entries(route.query).filter(([k]) => k !== 'q' && !k.startsWith('f.')));
  return router.replace({ query: { ...rest, filter: composeFilter(filter.value, ticks, words).filter } });
}

onMounted(async () => {
  void loadConfig();
  await loadConfigModel(); // the views, for the first list
  await upgradeLink();
  watch(() => route.query, upgradeLink);
  // No saved view to switch to (none configured, or the config failed):
  // the watch above never fires, so load the default filter here.
  if (!activeView.value) resetView();
});

// The issue panel: ?issue=<id> in the URL, so a link opens it; j / k move
// through the issues as the board shows them.
const detailOpen = ref(false);
// where you are, for the key line and the tips (keys.ts): the board, an
// issue open over it, the pointer or the focus in the filters
const inFilters = ref(false);
watch([detailOpen, inFilters], ([open, filters]) => {
  keyContext.value = ['board', ...(open ? (['panel'] as const) : []), ...(filters ? (['filters'] as const) : [])];
}, { immediate: true });
onBeforeUnmount(() => (keyContext.value = []));
const detailId = ref('');
const flat = computed(() => shown.value.flatMap((b) => b.issues));
const index = computed(() => flat.value.findIndex((i) => i.id === detailId.value));
// where the open issue last was in the list: closed or moved out of the
// view from the panel, j/k go on from there (panelnav.ts)
const lastAt = ref(-1);
watch(detailId, () => (lastAt.value = index.value));
watch(index, (i) => i >= 0 && (lastAt.value = i));
const near = computed(() => neighbours(flat.value.map((i) => i.id), detailId.value, lastAt.value));
const detailTitle = computed(() => all.value.find((i) => i.id === detailId.value)?.title ?? '');
// the crumb names the list the issue is in: the view, or the filter tried
// over it (is:closed over "open" lists closed issues)
const crumb = computed(() => (applied.value !== completeTerms(viewFilter.value) ? applied.value : activeView.value) || 'All open issues');
// of the list's total, not of its pages loaded so far (those grow as it
// scrolls)
const position = computed(() => {
  if (index.value < 0) return '';
  const b = shown.value.find((x) => x.issues.some((i) => i.id === detailId.value));
  if (groupField.value && b) {
    const at = b.issues.findIndex((i) => i.id === detailId.value);
    return `${b.group === '(none)' ? `no ${groupField.value}` : b.group}, ${at + 1} of ${(b.total ?? b.issues.length).toLocaleString()}`;
  }
  return `${index.value + 1} of ${shown.value.reduce((n, b) => n + (b.total ?? b.issues.length), 0).toLocaleString()}`;
});

function openIssue(issue: Issue) {
  openId(issue.id);
}
function openId(id: string) {
  begin('open issue'); // timed to the paint after its thread (interaction.ts)
  void prefetchThread(id); // its reads at once, not after its thread
  void setQuery({ issue: id });
}
function step(delta: number) {
  const next = delta < 0 ? near.value.prev : near.value.next;
  if (next) openId(next);
}
function closePanel() {
  if (route.query.issue) void setQuery({ issue: undefined });
}
watch(
  () => route.query.issue,
  (id) => {
    if (typeof id === 'string' && id) {
      detailId.value = id;
      detailOpen.value = true;
      const i = all.value.find((x) => x.id === id);
      if (i) recordRecent({ id, title: i.shown_title, number: numberName(i) });
    } else detailOpen.value = false;
  },
  { immediate: true },
);

// #n in a text: the local issue on the same forge as the open one
// what a press opens comes right after the list, and before the rest of the
// board on a first visit
const { part: RoadmapView } = late(() => import('@/components/RoadmapView.vue'), () => layout.value === 'roadmap', 'roadmap');
const { part: IssuePanel, here: panelHere } = late(() => import('@/components/IssuePanel.vue'), () => !!buckets.value || detailOpen.value);
const { part: NewIssueDialog } = late(() => import('@/components/NewIssueDialog.vue'), () => !!IssuePanel.value || newOpen.value);
boardAfter(panelHere);

function findRef(n: string): string | undefined {
  const base = all.value.find((i) => i.id === detailId.value)?.forges?.[0]?.url.replace(/\d+$/, '');
  if (!base) return undefined;
  return all.value.find((i) => i.forges?.some((f) => f.url === base + n))?.id;
}

// New issue: the button, c, or the palette
const newOpen = ref(false);
watch(
  newIssueRequested,
  (v) => {
    if (!v) return;
    newIssueRequested.value = false;
    newOpen.value = writes.value;
  },
  { immediate: true },
);
function onCreated(id: string, another: boolean) {
  void load();
  if (!another) {
    newOpen.value = false;
    openId(id);
  }
}
function onKey(e: KeyboardEvent) {
  if (e.key !== 'c' || !writes.value || e.ctrlKey || e.metaKey || e.altKey || detailOpen.value || newOpen.value) return;
  if (e.target instanceof Element && e.target.closest('input, textarea, select, [contenteditable]')) return;
  e.preventDefault();
  noteUse('new');
  newOpen.value = true;
}
onMounted(() => window.addEventListener('keydown', onKey));
// a new board, with no issue at all: its empty state offers the Start
// page. The state is asked only when the list is empty with no filter
// changed, and again each time it is.
const isNew = ref(false);
watch([total, modified, () => lists.buckets.value === null], async ([n, changed, unread]) => {
  isNew.value = false;
  if (unread || n !== 0 || changed) return; // unread: total is 0 until the list answers
  const st = await getState().catch(() => null);
  isNew.value = st?.phase === 'new' && st.issues === 0 && total.value === 0;
}, { immediate: true });
onBeforeUnmount(() => window.removeEventListener('keydown', onKey));

// live updates (live.ts): another page or a sync changed the issues or the
// configuration; reload once a burst is over, the rows loaded kept (the
// board keeps its scroll)
const reloadLive = debounced(() => void Promise.all([load(true), loadColors(fields.value)]));
const reloadConfig = debounced(async () => {
  await loadConfig();
  void load();
});
// what an event reloads (livereload.ts): this tab's own writes to the
// issues too, so a panel closed before its write answered still shows
const offLive = onLive((e) => {
  const what = boardReload(e, clientId);
  if (what === 'config') reloadConfig();
  else if (what === 'issues') reloadLive();
}, { own: true });
onBeforeUnmount(offLive);
</script>

<style scoped>
/* the tools stick under the header on wider screens */
@media (min-width: 48rem) {
  .tools { position: sticky; top: var(--header-h); z-index: 20; margin: 0 calc(-1 * var(--space-2)); padding: var(--space-2) var(--space-2) 0; background: var(--bg); box-shadow: 0 1px 0 var(--line); }
}
@media (min-width: 64rem) {
  .page > .filters { position: sticky; top: var(--header-h); align-self: start; max-height: calc(100vh - var(--header-h)); overflow-y: auto; }
}
.changed-toggle { display: inline-flex; align-items: center; gap: .375rem; font: inherit; font-size: var(--fs-sm); cursor: pointer; min-height: 2rem; padding: 0 .625rem; border: 1px solid var(--line); border-radius: var(--radius); background: var(--bg); color: var(--ink); font-weight: 600; text-decoration: none; }
.changed-toggle[aria-pressed="true"] { background: var(--cool); border-color: var(--cool); color: var(--on-cool); }
.changed-seen { font: inherit; font-size: var(--fs-sm); cursor: pointer; min-height: 2rem; padding: 0 .625rem; border: 1px solid var(--line); border-radius: var(--radius); background: var(--bg); color: var(--ink); font-weight: 600; text-decoration: none; }
.lanes-note { margin: 0 0 var(--space-3); color: var(--dim); font-size: var(--fs-sm); }
.lanes-note-btn { font: inherit; cursor: pointer; min-height: 2rem; padding: 0 .625rem; border: 1px solid var(--line); border-radius: var(--radius); background: var(--bg); color: var(--ink); font-weight: 600; text-decoration: none; }
/* The masonry-walls database layout: a 17rem filter sidebar, a fluid main
   column; the sidebar goes on top on narrower screens. */
.page {
  display: grid;
  grid-template-columns: 17rem minmax(0, 1fr);
  padding: 0 var(--gutter);
  gap: var(--gutter);
}
.main { min-width: 0; padding: var(--space-4) 0 var(--space-5); padding-top: 1rem; }
.page-filters-hidden { grid-template-columns: 2.75rem minmax(0, 1fr); }
/* the folded filters: the rail shows them, its ? the shortcuts */
.filters-rail { position: sticky; top: var(--header-h); align-self: start; display: flex; flex-direction: column; align-items: center; gap: var(--space-2); width: 2.75rem; margin-top: var(--space-4); padding-bottom: var(--space-3); background: var(--panel); border: 0; border-radius: 12px; }
.filters-rail:has(.filters-rail-show:hover) { border-color: var(--ink); }
.filters-rail-show { display: flex; flex-direction: column; align-items: center; gap: var(--space-2); width: 100%; min-height: 12rem; padding: var(--space-3) 0; border: 0; background: none; color: var(--ink); cursor: pointer; font: inherit; }
.filters-rail-show:focus-visible { outline: var(--focus-w) solid var(--cool); outline-offset: -0.125rem; }
.filters-rail-label { writing-mode: vertical-rl; transform: rotate(180deg); font-weight: var(--w-bold); font-size: var(--fs-sm); letter-spacing: .04em; }
.filters-rail-badge { min-width: 1.25rem; padding: 0 .25rem; background: var(--cool); color: var(--on-cool); font-size: .75rem; font-weight: var(--w-bold); text-align: center; border-radius: var(--radius); }

.notice { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); margin-bottom: var(--space-3); }

/* the header's Issues says it: the h1 is for screen readers */
.page-h1 { overflow: hidden; white-space: nowrap; position: static; width: auto; height: auto; clip-path: none; margin: 0; font-size: 2rem; font-weight: 800; line-height: 1.1; letter-spacing: -.02em; }
/* the tabs (gitboard.css's .gb-tab), scrolling sideways when they're many,
   on a line their bar covers; then what the view is doing, and the layout */
.view-head { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2) var(--space-3); margin-bottom: var(--space-3); }
.view-tabs { display: flex; flex: 1 1 auto; min-width: 0; overflow-x: auto; gap: .375rem; box-shadow: none; }
.view-tabs .gb-tab { display: inline-flex; flex: none; align-items: center; white-space: nowrap; text-decoration: none; }
.view-tabs .gb-tab::after { bottom: 0; }
.view-meta { display: flex; gap: var(--space-2); margin: 0; font-size: var(--fs-sm); color: var(--dim); }
.page-report { padding: 0; border: 0; background: none; color: var(--ink); font: inherit; text-decoration: underline; cursor: pointer; }
.layout-switch { display: inline-flex; gap: .25rem; padding: .25rem; border: 1px solid var(--line); border-radius: 12px; }
.layout-switch button { padding: .375rem .75rem; background: var(--bg); color: var(--dim); font: inherit; font-size: var(--fs-sm); cursor: pointer; min-height: 2.25rem; border: 0; border-radius: var(--radius); font-weight: 600; }
.layout-switch button:hover { color: var(--ink); }
.layout-switch button[aria-pressed="true"] { font-weight: var(--w-bold); background: var(--cool); color: var(--on-cool); }
.layout-switch button:focus-visible { outline: var(--focus-w) solid var(--cool); outline-offset: 0.125rem; }

.toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  gap: var(--space-3);
  margin-bottom: var(--space-2);
}
.toolbar-field { flex: 0 1 13rem; min-width: 0; }
.toolbar-search { flex: 1 1 20rem; max-width: 32rem; }
.toolbar-lanes { flex: 0 0 auto; }
/* as high as the fields beside it */

.status {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2) 0.75rem;
  margin-bottom: var(--space-3);
  padding-bottom: var(--space-2);
  font-size: var(--fs-sm);
  border: 0;
}
.status-sep { color: var(--edge); }
.state { margin: 0; padding: var(--space-5) var(--space-3); text-align: center; color: var(--dim); }
.state-empty { border: var(--border-w) solid var(--line); border-radius: 12px; }
.state-empty p { margin: 0; }
.state-title { color: var(--ink); font-weight: var(--w-bold); margin-bottom: var(--space-1); }

@media (max-width: 63.99rem) {
  .page, .page-filters-hidden { grid-template-columns: minmax(0, 1fr); gap: 0; }
  /* narrow: the filters fold on top of the issues by themselves */
  .filters-rail { display: none; }
  .page-filters-hidden > .filters { display: block !important; }
}
@media (max-width: 47.99rem) {
  .page { padding: 0 var(--space-3); }
  .toolbar-field,
  .toolbar-search { flex-basis: 100%; max-width: none; }
}
.tools { box-shadow: none; }
@media (max-width: 47.99rem) {
  .toolbar { gap: .75rem; }
  .toolbar-field:not(.toolbar-search) { flex: 1 1 8rem; }
  .view-meta:empty { display: none; }
}
.changed-toggle:hover { border-color: var(--cool); }
.lanes-note-btn:hover { border-color: var(--cool); }
.changed-seen:hover { border-color: var(--cool); }
</style>

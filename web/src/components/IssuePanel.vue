<!-- An issue, whole: the side panel (in the board's dialog) or the full
     page (#/issues/<id>). Design: the canvas's "Issue side panel" and "Full
     page" artboards. Every write answers with the whole history (issue.ts). -->
<template>
  <component
    :is="page ? 'div' : 'aside'"
    class="gb-panel"
    :class="[page ? 'gb-panel-page' : panelMode === 'wide' ? 'gb-panel-wide' : 'gb-panel-xl', 'is-head-v2', { 'is-fill': fill, 'is-compact': compact }]"
    :style="!page && panelMode === 'side' && panelWidth ? { width: `${panelWidth}px` } : undefined"
    :aria-labelledby="`title-${uid}`"
    :tabindex="page ? undefined : 0"
    :data-autofocus="page ? undefined : ''"
    ref="root"
    @keydown.esc="leaveField"
  >
    <div
      v-if="!page && panelMode === 'side'"
      class="gb-resize"
      :class="{ 'is-dragging': dragging }"
      role="separator"
      aria-orientation="vertical"
      aria-label="Resize the panel: drag, or use the arrow keys; double-click for the default width"
      tabindex="0"
      @pointerdown="startResize"
      @dblclick="panelWidth = 0"
      @keydown.left.prevent="nudge(32)"
      @keydown.right.prevent="nudge(-32)"
    />
    <p v-if="stale" class="gb-stale" role="status">
      Someone else changed this issue. <button type="button" class="gb-stale-btn" @click="reloadStale">Reload</button>
    </p>
    <div class="gb-ptop">
      <p class="gb-ptop-crumb">
        <template v-if="page"><router-link :to="{ path: '/' }"><GbIcon name="back" small /> Board</router-link></template>
        <span v-else class="gb-ptop-view">{{ crumb }}<template v-if="position"> / {{ position }}</template></span>
        <template v-if="thread">
          <span class="gb-ptop-sep" aria-hidden="true">›</span>
          <span class="gb-ptop-num">{{ barNumber }}</span>
          <span v-if="thread.status === 'closed'" class="gb-badge gb-ptop-state">Closed</span>
        </template>
      </p>
      <template v-if="thread && layout">
        <ForgeIcons :id="thread.id" :forges="thread.forges" :kept-off="thread.kept_off" :events="thread.events" @changed="fieldsChanged" @reveal="reveal" />
        <InboxBell :id="thread.id" :labels="thread.labels" :events="thread.events" />
        <GbPopover label="More" title="This issue" align="right">
          <template #button><GbIcon name="more" /></template>
          <template #default="{ close }">
            <div class="gb-pop-menu" role="menu" aria-label="This issue">
              <button v-if="sets || thread.author.id === meId" type="button" role="menuitem" class="gb-pop-item" @click="close(false), startRename()"><GbIcon name="edit" small /> Edit the title</button>
              <button type="button" role="menuitem" class="gb-pop-item" @click="copy('id', thread.id)"><GbIcon :name="textCopied === 'id' ? 'check' : 'copy'" small /> {{ textCopied === 'id' ? 'Copied' : `Copy the id, ${thread.id.slice(0, 7)}` }}</button>
              <button v-if="thread.address" type="button" role="menuitem" class="gb-pop-item" @click="copy('address', thread.address)"><GbIcon :name="textCopied === 'address' ? 'check' : 'copy'" small /> {{ textCopied === 'address' ? 'Copied' : 'Copy address' }}</button>
              <button v-if="thread.markdown" type="button" role="menuitem" class="gb-pop-item" @click="copy('markdown', thread.markdown)"><GbIcon :name="textCopied === 'markdown' ? 'check' : 'copy'" small /> {{ textCopied === 'markdown' ? 'Copied' : 'Copy as Markdown' }}</button>
              <button type="button" role="menuitem" class="gb-pop-item gb-narrow-only" @click="copyLink"><GbIcon :name="copied ? 'check' : 'link'" small /> {{ copied ? 'Link copied' : 'Copy link to this issue' }}</button>
              <router-link v-if="!page" role="menuitem" class="gb-pop-item gb-narrow-only" :to="`/issues/${id}`"><GbIcon name="external" small /> Open as a page of its own</router-link>
              <button type="button" role="menuitemcheckbox" class="gb-pop-item gb-mid-only" :aria-checked="fill" @click="close(), setWidth(fill ? 'fit' : 'fill')"><GbIcon name="maximize" small /> Fill the panel<GbIcon v-if="fill" name="check" small class="gb-pop-check" /></button>
              <button type="button" role="menuitemcheckbox" class="gb-pop-item gb-mid-only" :aria-checked="compact" @click="close(), setDensity(compact ? 'comfortable' : 'compact')"><GbIcon name="align-justify" small /> Compact spacing<GbIcon v-if="compact" name="check" small class="gb-pop-check" /></button>
              <button v-if="pushes" type="button" role="menuitem" class="gb-pop-item" @click="close(), openDelete()"><GbIcon name="close" small /> Delete this issue…</button>
            </div>
          </template>
        </GbPopover>
        <span class="gb-seg gb-seg-sm gb-ptop-measure gb-wide-only" role="group" aria-label="Width of the issue">
          <button type="button" :aria-pressed="!fill" title="Fit: the issue at a reading width" @click="setWidth('fit')">Fit</button>
          <button type="button" :aria-pressed="fill" title="Fill: the issue across the whole panel" @click="setWidth('fill')">Fill</button>
        </span>
        <span class="gb-seg gb-seg-sm gb-ptop-measure gb-wide-only" role="group" aria-label="Spacing of the issue">
          <button type="button" :aria-pressed="!compact" title="Comfortable: the spacing as designed" @click="setDensity('comfortable')">Comfortable</button>
          <button type="button" :aria-pressed="compact" title="Compact: less space between the lines, the comments and the paragraphs" @click="setDensity('compact')">Compact</button>
        </span>
        <span class="gb-tbsep" aria-hidden="true" />
      </template>
      <template v-if="!page">
        <button type="button" class="gb-icon-btn" aria-label="Previous issue (k)" title="Previous issue (k)" :disabled="!hasPrev" @click="emit('prev')"><GbIcon name="up" /></button>
        <button type="button" class="gb-icon-btn" aria-label="Next issue (j)" title="Next issue (j)" :disabled="!hasNext" @click="emit('next')"><GbIcon name="down" /></button>
        <span class="gb-tbsep" aria-hidden="true" />
      </template>
      <button type="button" class="gb-icon-btn gb-wide-only" :aria-label="copied ? 'Link copied' : 'Copy link to this issue'" :title="copied ? 'Link copied' : 'Copy link to this issue'" @click="copyLink"><GbIcon :name="copied ? 'check' : 'link'" /></button>
      <button v-if="!page" type="button" class="gb-icon-btn" :aria-label="panelMode === 'side' ? 'Expand over the board (f)' : 'Back to the side panel (f)'" :title="panelMode === 'side' ? 'Expand over the board (f)' : 'Back to the side panel (f)'" :aria-pressed="panelMode === 'wide'" @click="togglePanelMode"><GbIcon name="expand" /></button>
      <router-link v-if="!page" class="gb-icon-btn gb-wide-only" :to="`/issues/${id}`" aria-label="Open as a page of its own" title="Open as a page of its own"><GbIcon name="external" /></router-link>
      <template v-if="!page">
        <span class="gb-tbsep" aria-hidden="true" />
        <button type="button" class="gb-icon-btn" aria-label="Close panel (Esc)" title="Close panel (Esc)" @click="emit('close')"><GbIcon name="close" /></button>
      </template>
    </div>

    <div v-if="error && !thread" class="gb-ihead">
      <div class="gb-alert gb-alert-danger" role="alert">
        <b>Couldn’t load this issue.</b> {{ error }}
        <button type="button" class="gb-btn gb-btn-sm" @click="load">Try again</button>
      </div>
    </div>
    <div v-else-if="!thread || !layout" class="gb-ihead" role="status" aria-label="Loading the issue">
      <h2 class="gb-skel-title">{{ title || 'Loading…' }}</h2>
      <div class="gb-skel" /><div class="gb-skel gb-skel-short" />
    </div>

    <template v-else>
      <!-- the head (ADR 0023, section 5): the title alone, the fields
           line, the branch line; the identity is the bar's -->
      <div class="gb-ihead gb-ihead-v2">
        <IssueHead
          :thread="thread"
          :fields="fields"
          :names="sideNames"
          :saving="saving"
          :title-id="`title-${uid}`"
          :page="page"
          :renaming="renaming"
          :set-status="setStatus"
          @changed="fieldsChanged"
          @labels="labels"
          @open="(other: string) => emit('open', other)"
        >
          <template #rename>
            <form class="gb-rename" @submit.prevent="saveTitle">
              <input autocomplete="off" data-1p-ignore data-lpignore="true" data-form-type="other" ref="titleInput" v-model="newTitle" class="gb-input" aria-label="Title" :disabled="saving" @keydown.esc.stop="renaming = false" />
              <button type="submit" class="gb-btn gb-btn-primary gb-btn-sm" :disabled="saving || !newTitle.trim()">Save</button>
              <button type="button" class="gb-btn gb-btn-sm" @click="renaming = false">Cancel</button>
            </form>
          </template>
        </IssueHead>
        <BranchLine v-if="board && sees" :id="thread.id" :version="thread.version" :cycle="cycleOn" :given="cycle?.id === thread.id ? cycle?.branches : undefined" @made="readCycle" />
        <WorktreeLine v-if="sees" :id="thread.id" :closed="thread.status === 'closed'" />
        <p v-if="saveError && !renaming && !conflict" class="gb-save-error" role="alert"><GbIcon name="error" small /> <b>Not saved.</b> {{ saveError }}</p>
        <!-- a write refused as stale (412): someone wrote in between -->
        <p v-if="conflict" class="gb-stale" role="alert">
          <GbIcon name="warn" small /> <b>This issue changed meanwhile:</b> your change isn’t saved.
          <button type="button" class="gb-stale-btn" :disabled="saving" @click="dropMine">Reload</button>
          <button type="button" class="gb-stale-btn" :disabled="saving" @click="keepMine">Overwrite</button>
        </p>
      </div>

      <!-- the classic page (ADR 0023, section 5): the description, then
           every comment and change in order, the composer; the fields are
           the head's -->
      <div class="gb-cols">
        <div class="gb-maincol">
          <div class="gb-tabrow">
          <div class="gb-tabs gb-issue-tabs" role="tablist" aria-label="Issue">
            <button type="button" class="gb-tab" role="tab" :aria-selected="reading.tab !== 'history'" @click="reading.tab = 'conversation'">Conversation</button>
            <button type="button" class="gb-tab" role="tab" :aria-selected="reading.tab === 'history'" @click="reading.tab = 'history'">History <span class="gb-modes-count">{{ changeCount }}</span></button>
          </div>
          <span class="gb-tabs-people"><PeopleButton :author="thread.author" :events="thread.events" /></span>
          </div>
          <HistoryView v-if="reading.tab === 'history'" :thread="thread" :fields="fields" :cycle="cycle" />
          <template v-else>
            <!-- the cycle (experimental): the step, its gate and its controls -->
            <p v-if="cycleError && !cycle" class="gb-save-error" role="alert"><GbIcon name="error" small /> <b>Its steps can’t be shown.</b> {{ cycleError }}</p>
            <CyclePanel v-if="cycle" ref="cyclePanel" :id="thread.id" :cycle="cycle" :events="thread.events" :step="step" @step="setStep" @changed="cycleChanged" @reload="reload" />
            <CommentCard v-if="created" :data-event="created.id" :event="created" :forges="thread.forges" :mine="created.author.id === meId" :save="edit" :role="roleOf(fields, created.author.login)" :hint="criteriaHint(cycle)" plain @ref="onRef" />
            <ol class="gb-tl" aria-label="Conversation">
              <template v-for="e in rest" :key="e.id">
                <li v-if="e.kind === 'comment'" :data-event="e.id">
                  <CommentCard :event="e" :forges="thread.forges" :mine="e.author.id === meId" :save="edit" :remove="remove" :role="roleOf(fields, e.author.login)" plain @ref="onRef" @line="(p: string, l: number, side: 'old' | 'new') => cyclePanel?.showLine(p, l, side)" />
                </li>
                <TimelineEvent v-else :data-event="e.id" :event="e" :fields="fields" />
              </template>
            </ol>
            <IssueComposer
              :status="thread.status"
              :forges="thread.forges"
              :busy="saving"
              :error="saveError"
              :comment="(b: string, st?: 'open' | 'closed') => comment(b, st)"
            />
          </template>
        </div>
      </div>
    </template>
    <!-- Delete: a tombstone here, and each forge copy closed at the next
         sync, with a note (docs/spec/sync.md, "Deletions") -->
    <GbDialog v-model="deleting" no-route-dismiss>
      <section v-if="thread" class="gb-dialog" role="dialog" aria-modal="true" :aria-labelledby="`del-${uid}`">
        <header class="gb-dialog-head">
          <h2 :id="`del-${uid}`">Delete this issue?</h2>
          <button type="button" class="gb-icon-btn" aria-label="Close" :disabled="deleteBusy" @click="deleting = false"><GbIcon name="close" /></button>
        </header>
        <div class="gb-dialog-body">
          <p>“{{ thread.shown_title }}” leaves the board. Its text stays in the board's history.</p>
          <template v-if="thread.forges?.length">
            <p>The next sync closes each copy on a forge, with the note “Deleted in git-board. This issue no longer syncs.” A forge that the board only reads from keeps its copy open.</p>
            <ul>
              <li v-for="f in thread.forges" :key="f.url">{{ f.name }}<template v-if="f.number"> #{{ f.number }}</template>: closes there</li>
            </ul>
          </template>
          <p v-else>It is on no forge, so no forge changes.</p>
          <p v-if="deleteError" class="gb-alert gb-alert-danger" role="alert"><b>Not deleted.</b> {{ deleteError }}</p>
        </div>
        <footer class="gb-dialog-foot">
          <button type="button" class="gb-btn" :disabled="deleteBusy" @click="deleting = false">Cancel</button>
          <button type="button" class="gb-btn gb-btn-primary" :disabled="deleteBusy" @click="removeIssue">Delete</button>
        </footer>
      </section>
    </GbDialog>
  </component>
</template>

<script setup lang="ts">
import { noteUse } from '@/keys';
import { onLive } from '@/live';
import { clampWidth, panelMode, panelWidth, togglePanelMode } from '@/panelsize';
import { computed, nextTick, onBeforeUnmount, onMounted, provide, reactive, ref, toRef, useId, watch } from 'vue';
import { markSeen, type Thread } from '@/api';
import { inbox, inboxError, loadInbox } from '@/inbox';
import { issueWriter } from '@/issuewrite';
import { loadVisit, saveVisit, visit } from '@/lastvisit';
import type { Fields } from '@/fields';
import { useIssue } from '@/issue';
import { board, cycleOn, loadMe, me, meLoaded, pushes, sees, sets } from '@/me';
import { getCycle } from '@/api';
import BranchLine from '@/components/BranchLine.vue';
import WorktreeLine from '@/components/WorktreeLine.vue';
import { OPEN_KEEP } from '@/issue';
import type { Cycle } from '@/api/cycletypes';
import CommentCard from '@/components/CommentCard.vue';
import CyclePanel from '@/components/CyclePanel.vue';
import { criteriaHint } from '@/cycleact';
import HistoryView from '@/components/HistoryView.vue';
import { loadReading, roleOf, saveReading } from '@/flow';
import { steps } from '@/replay';
import GbIcon from '@/components/GbIcon.vue';
import GbDialog from '@/components/GbDialog.vue';
import { deleteIssue, message } from '@/api';
import { useRoute, useRouter } from 'vue-router';
import IssueComposer from '@/components/IssueComposer.vue';
import ForgeIcons from '@/components/ForgeIcons.vue';
import GbPopover from '@/components/GbPopover.vue';
import InboxBell from '@/components/InboxBell.vue';
import IssueHead from '@/components/IssueHead.vue';
import PeopleButton from '@/components/PeopleButton.vue';
import { idLabel } from '@/idlabel';
import { headDensity, headWidth } from '@/headswitch';
import TimelineEvent from '@/components/TimelineEvent.vue';

const props = defineProps<{
  id: string;
  names: string[];
  fields: Fields;
  page?: boolean;
  title?: string; // shown while loading: the card's
  crumb?: string;
  position?: string; // "in-progress, 1 of 4"
  hasPrev?: boolean;
  hasNext?: boolean;
  findRef?: (n: string) => string | undefined; // #n → a local issue's id
  at?: string | undefined; // an event to scroll to once loaded: the inbox's first new one
}>();
const emit = defineEmits<{ close: []; prev: []; next: []; changed: [thread: Thread]; open: [id: string] }>();

const uid = useId();
const { thread, error, saving, saveError, conflict, load, reload, overwrite, comment, edit, remove, rename, setStatus, labels, set } =
  useIssue(toRef(props, 'id'), (t) => emit('changed', t));
// the head's editors write through the panel (issuewrite.ts)
provide(issueWriter, { set: async (a: string[]) => ((await set(a)) ? '' : saveError.value || 'not saved') });
// once the issue is in: the inbox opens it at its first new event
const layout = computed(() => (thread.value ? 'classic' : ''));
watch(
  () => thread.value?.id,
  async (id) => {
    if (id && props.at) void nextTick(() => reveal(props.at!));
    // the last visit, for the flow's "new since" line: once per issue
    if (id) {
      const v = visit(loadVisit(`issue:${id}`), Date.now());
      saveVisit(`issue:${id}`, v);
      since.value = v.prev;
    }
    // an issue the inbox lists is read once opened, from the inbox, the
    // board or a link; on a fresh link the thread can come before the
    // inbox, so the inbox loads first. A failed write leaves it listed,
    // which shows.
    if (!id) return;
    if (!inbox.value && !inboxError.value) await loadInbox();
    const listed = [...(inbox.value?.follows ?? []), ...(inbox.value?.opened ?? [])].some((r) => r.issue.id === id);
    if (listed) void markSeen([id]).then(loadInbox, () => {});
  },
);
const meId = computed(() => me.value?.me?.id ?? '');
const since = ref<number | null>(null);
const created = computed(() => thread.value?.events.find((e) => e.kind === 'created'));
// the classic page's conversation: the comments and the changes, in order,
// as before the cycle (a description's published versions are the flow's)
const rest = computed(() => thread.value?.events.filter((e) => ['comment', 'labels', 'status', 'title'].includes(e.kind)) ?? []);
// the person's reading: the tab (Conversation, or every change in order
// with the issue as it was), the flow's filters, order and grouping; kept
// in the browser, one for every issue
const reading = reactive(loadReading());
watch(reading, saveReading, { deep: true });
// the cycle (experimental): its panel on the conversation, its step bars
// in History; read again as the issue changes; none when the cycle is off
const cycle = ref<Cycle | null>(null);
const cycleError = ref('');
// the panel: a line comment's path:line opens its file's diff there
const cyclePanel = ref<InstanceType<typeof CyclePanel> | null>(null);
// the step in the address (#/issues/<id>?step=plan), on the issue's own
// page; beside a board the address is the board's
const router = useRouter();
const route = useRoute();
const step = computed(() => (props.page ? String(route.query.step ?? '') : ''));
function setStep(id: string) {
  if (!props.page) return;
  const { step: _, ...query } = route.query;
  void router.replace({ query: id ? { ...query, step: id } : query });
}
watch(
  () => [cycleOn.value, thread.value?.version] as const,
  async ([want, version]) => {
    if (!want || !version) return;
    if (cycle.value?.version === version) return; // the action's answer is this version's
    const id = props.id;
    let problem = '';
    const c = await getCycle(id, OPEN_KEEP).catch((e: unknown) => {
      problem = message(e);
      return null;
    });
    if (id === props.id) [cycle.value, cycleError.value] = [c, problem];
  },
  { immediate: true },
);
// a branch made moves no version of the issue, and the cycle reads it
async function readCycle() {
  const id = props.id;
  const c = cycleOn.value ? await getCycle(id).catch(() => null) : null;
  if (c && id === props.id) cycle.value = c;
}
// an action answers the cycle after it; the issue reloads its comments and fields
function cycleChanged(c: Cycle) {
  cycle.value = c;
  void reload();
}
const changeCount = computed(() => (thread.value ? steps(thread.value.events).length : 0));
// the board's fields, and any namespace this issue has besides
const sideNames = computed(() => {
  const own = (thread.value?.labels ?? []).filter((l) => l.includes(':')).map((l) => l.slice(0, l.indexOf(':')));
  return [...props.names, ...[...new Set(own)].filter((n) => !props.names.includes(n)).sort()];
});

const renaming = ref(false);
const newTitle = ref('');
const titleInput = ref<HTMLInputElement | null>(null);
async function startRename() {
  newTitle.value = thread.value?.title ?? '';
  renaming.value = true;
  await nextTick();
  titleInput.value?.focus();
}
// the title shows at once (issue.ts rename); a refusal brings the form
// back with what was typed, a conflict its own question (412)
async function saveTitle() {
  const title = newTitle.value.trim();
  renaming.value = false;
  if (!(await rename(title)) && !conflict.value) {
    newTitle.value = title;
    renaming.value = true;
  }
}

// the bar's Fit and Fill: the head and the conversation at a reading width, or the panel's
const fill = computed(() => headWidth.value === 'fill');
const setWidth = (w: 'fit' | 'fill') => (headWidth.value = w);
// the spacing: Comfortable, or Compact opted into (the bar, or More when narrow)
const compact = computed(() => headDensity.value === 'compact');
const setDensity = (d: 'comfortable' | 'compact') => (headDensity.value = d);
// the bar's number: the project's (CO2-3075), else the first forge's (#2518), else the id
const barNumber = computed(() => (thread.value ? idLabel(thread.value).split(' · ')[0]! : ''));
// the menu's copies: the id, the full address, a Markdown link
const textCopied = ref('');
async function copy(what: 'id' | 'address' | 'markdown', text: string) {
  try {
    await navigator.clipboard.writeText(text);
    textCopied.value = what;
    setTimeout(() => (textCopied.value = ''), 2000);
  } catch {
    window.prompt('Copy', text);
  }
}

// a field changed in the side column: its history line comes from git-bug
async function fieldsChanged() {
  await load();
  if (thread.value) emit('changed', thread.value);
}

// Delete, from the menu: asked first, in a dialog that names each forge copy
const deleting = ref(false);
const deleteBusy = ref(false);
const deleteError = ref('');
function openDelete() {
  deleteError.value = '';
  deleting.value = true;
}
async function removeIssue() {
  if (!thread.value) return;
  deleteBusy.value = true;
  try {
    await deleteIssue(thread.value.id, thread.value.version);
    deleting.value = false;
    if (props.page) void router.push('/');
    else emit('close');
  } catch (e) {
    deleteError.value = message(e);
  } finally {
    deleteBusy.value = false;
  }
}

const copied = ref(false);
async function copyLink() {
  const url = `${location.origin}${location.pathname}#/issues/${props.id}`;
  try {
    await navigator.clipboard.writeText(url);
    copied.value = true;
    setTimeout(() => (copied.value = false), 2000);
  } catch {
    window.prompt('Copy the link', url);
  }
}

// reveal scrolls to a history item and flashes it (a waiting change's
// row), on the Conversation tab with the flow settled and unfolded first.
async function reveal(id: string) {
  reading.tab = 'conversation';
  await nextTick();
  const el = document.querySelector<HTMLElement>(`[data-event="${CSS.escape(id)}"]`);
  if (!el) return;
  el.scrollIntoView({ block: 'center', behavior: 'smooth' });
  el.classList.remove('gb-flash');
  void el.offsetWidth; // restart the animation on a second click
  el.classList.add('gb-flash');
  setTimeout(() => el.classList.remove('gb-flash'), 1800);
}

function onRef(n: string, e: MouseEvent) {
  const local = props.findRef?.(n);
  if (local) {
    e.preventDefault();
    emit('open', local);
  }
}

// j / k move through the board's issues, unless typing
function onKey(e: KeyboardEvent) {
  if (props.page || e.ctrlKey || e.metaKey || e.altKey) return;
  if (e.target instanceof Element && e.target.closest('input, textarea, select, [contenteditable]')) return;
  if (e.key === 'j' && props.hasNext) {
    noteUse('next');
    emit('next');
  }
  if (e.key === 'k' && props.hasPrev) {
    noteUse('prev');
    emit('prev');
  }
  if (e.key === 'f') {
    noteUse('wide');
    togglePanelMode();
  }
}

// the side panel's width: dragged from its left edge, or ←/→ on it
const dragging = ref(false);
function startResize(e: PointerEvent) {
  e.preventDefault();
  dragging.value = true;
  const move = (m: PointerEvent) => (panelWidth.value = clampWidth(window.innerWidth - m.clientX, window.innerWidth));
  const up = () => {
    dragging.value = false;
    window.removeEventListener('pointermove', move);
    window.removeEventListener('pointerup', up);
  };
  window.addEventListener('pointermove', move);
  window.addEventListener('pointerup', up);
}
function nudge(px: number) {
  const now = panelWidth.value || (document.querySelector('.gb-panel-xl') as HTMLElement | null)?.offsetWidth || 1024;
  panelWidth.value = clampWidth(now + px, window.innerWidth);
}
// The panel opens with the keyboard on itself, not in a field (the dialog
// has no-focus): j / k / f / Esc work at once, Tab goes to the fields. It
// is also the first thing the dialog puts focus back on (tabindex 0,
// data-autofocus) when a browser loses it, as Safari does when j swaps the
// panel for the next one. Esc
// in a field leaves the field, stopped here before the dialog's own Esc
// (a window listener) closes the panel; a second Esc closes it.
const root = ref<{ $el?: HTMLElement } | HTMLElement | null>(null);
function rootEl(): HTMLElement | null {
  const r = root.value;
  return r instanceof HTMLElement ? r : (r?.$el ?? null);
}
function leaveField(e: KeyboardEvent) {
  const t = e.target;
  if (!(t instanceof HTMLElement) || !t.closest('input, textarea, select, [contenteditable]')) return;
  e.stopPropagation();
  t.blur();
  rootEl()?.focus({ preventScroll: true });
}
onMounted(() => {
  if (!meLoaded.value) void loadMe(); // who writes: the header may not have asked yet
  window.addEventListener('keydown', onKey);
  if (!props.page) void nextTick(() => rootEl()?.focus({ preventScroll: true }));
});
onBeforeUnmount(() => window.removeEventListener('keydown', onKey));

// live updates (live.ts): this issue changed elsewhere. Reloaded at once,
// unless someone is writing here (a draft, an edit, a rename): then a
// notice offers the reload, and nothing typed is lost.
const stale = ref(false);
function writing(): boolean {
  if (renaming.value) return true;
  const el = rootEl();
  if (!el) return false;
  const active = document.activeElement;
  if (active && el.contains(active) && active.matches('input, textarea, select')) return true;
  return [...el.querySelectorAll('textarea')].some((t) => t.value.trim() !== '');
}
const offLive = onLive((e) => {
  // the security step's entries of this clone move no version of the issue
  if (e.kind === 'cycle' && e.id === thread.value?.id) return void readCycle();
  if (e.kind !== 'issue' && e.kind !== 'resync') return;
  if (e.id && !props.id.startsWith(e.id) && !e.id.startsWith(props.id)) return;
  if (e.version && e.version === thread.value?.version) return; // what this page shows
  if (writing()) stale.value = true;
  else void load();
});
onBeforeUnmount(offLive);
// after a 412: the issue as it is now, the edit dropped; or the edit
// written over it
function dropMine() {
  renaming.value = false;
  stale.value = false;
  void reload();
}
async function keepMine() {
  if (await overwrite()) {
    renaming.value = false;
    stale.value = false;
  }
}
async function reloadStale() {
  stale.value = false;
  await load();
}
</script>

<style scoped>
.gb-since { display: flex; gap: .375rem; align-items: center; font-size: .8125rem; }
.gb-stale { display: flex; align-items: center; gap: .5rem; margin: 0; padding: .5rem 1rem; background: var(--cool-bg); color: var(--ink); border-bottom: var(--border-w) solid var(--cool-bg); font-size: .875rem; }
.gb-stale-btn { padding: 0; border: 0; background: none; color: inherit; font: inherit; font-weight: 700; text-decoration: underline; cursor: pointer; }
.gb-modes-count { margin-left: .25rem; padding: 0 .375rem; border-radius: var(--radius); background: var(--panel); color: var(--dim); font-size: .75rem; font-weight: 700; }
.gb-rename { flex: 1; display: flex; gap: .5rem; }
.gb-rename .gb-input { flex: 1; font-size: 1.25rem; font-weight: 700; }
.gb-save-error, .gb-wait { display: flex; gap: .375rem; align-items: center; margin: .75rem 0 0; padding: .5rem .75rem; font-size: .875rem; }
.gb-save-error { background: var(--warm-bg); color: var(--warm); font-weight: 600; }
.gb-wait { background: var(--panel); }
.gb-skel-title { margin: 0 0 1rem; font-size: 1.5rem; }
.gb-skel { height: 1rem; margin-top: .5rem; background: var(--cool-bg); }
.gb-skel-short { width: 40%; }
.gb-ptop-crumb a { display: inline-flex; align-items: center; gap: .25rem; color: var(--ink); }
.gb-input { border-color: var(--edge); font-size: .9375rem; }
.gb-input[aria-invalid="true"] { border-color: var(--warm); }
.gb-tab .gb-modes-count { background: none; color: inherit; opacity: .8; }
</style>

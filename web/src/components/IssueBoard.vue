<!-- layout = "board": one column per group, cards in the chosen sort
     order. Columns scroll sideways inside the board, never the page.
     Grouped by a field, a card dragged to another column takes that
     column's value (the browser's drag and drop; the panel's field is the
     keyboard way). Sorted by rank, a card dropped between two cards takes
     a rank between theirs (rank.ts). -->
<template>
  <p v-if="picked.length" class="board-picked" role="status">
    <b>{{ picked.length }} card{{ picked.length === 1 ? '' : 's' }} picked</b>
    <span class="board-picked-hint">drag one of them to a lane to move them all, or</span>
    <select class="gb-select board-picked-move" aria-label="Move the picked cards to" @change="movePicked($event)">
      <option value="" selected disabled>Move to…</option>
      <option v-for="b in buckets" :key="b.group" :value="b.group">{{ groupLabel(b.group) }}</option>
    </select>
    <button type="button" class="board-picked-clear" @click="picked = []">Clear (Esc)</button>
  </p>
  <div class="board" :class="{ 'has-picked': picked.length }">
    <section
      v-for="bucket in buckets"
      :key="bucket.group"
      class="board-column"
      :class="[colorClass(group, bucket.group), { 'is-over': over === bucket.group && dragFrom !== bucket.group }]"
      :aria-label="`${groupLabel(bucket.group)}, ${sizeOf(bucket)} issues`"
      @dragover="onOver(bucket.group, $event)"
      @dragleave="onLeave(bucket.group, $event)"
      @drop="onDrop(bucket.group, $event)"
    >
      <h2 class="column-title">
        <span class="column-name"><ValueMark v-if="group" :field="group" :value="bucket.group" />{{ groupLabel(bucket.group) }}</span>
        <span class="column-count" :class="`is-${limitState(sizeOf(bucket), limits?.[bucket.group]) || 'ok'}`" :title="limits?.[bucket.group] ? `At most ${limits[bucket.group]} cards here` : undefined">{{ sizeOf(bucket).toLocaleString() }}<template v-if="limits?.[bucket.group]"> / {{ limits[bucket.group] }}</template></span>
        <select
          v-if="group && bucket.issues.length && buckets.length > 1"
          class="column-move"
          :aria-label="`Move every card of ${groupLabel(bucket.group)} to another lane`"
          title="Move all to…"
          @change="moveAll(bucket, $event)"
        >
          <option value="" selected disabled>⇄</option>
          <option v-for="b in buckets.filter((x) => x.group !== bucket.group)" :key="b.group" :value="b.group">Move all to {{ groupLabel(b.group) }}</option>
        </select>
      </h2>
      <ul class="cards">
        <li
          v-for="(issue, i) in bucket.issues"
          :key="issue.id"
          :class="{ 'drop-before': place?.group === bucket.group && place.at === i, 'drop-after': place?.group === bucket.group && place.at === bucket.issues.length && i === bucket.issues.length - 1 }"
        >
          <input
            v-if="group && sets"
            type="checkbox"
            class="card-pick"
            :class="{ 'is-on': picked.length }"
            :checked="picked.includes(issue.id)"
            :aria-label="`Pick ${issue.shown_title}`"
            @click="onPickBox(issue, bucket, $event)"
          />
          <button
            type="button"
            class="issue-card"
            :class="{ 'is-dragging': dragging === issue.id || (dragging && picked.includes(dragging) && picked.includes(issue.id)), 'is-picked': picked.includes(issue.id) }"
            :draggable="sets && (!!group || ranked)"
            @dragstart="onStart(issue, bucket.group, $event)"
            @dragend="onEnd"
            @click="onCard(issue, bucket, $event)"
            @mouseenter="hover(issue.id)"
            @focus="hover(issue.id)"
            @mouseleave="unhover"
          >
            <span class="card-id"><span v-if="changed?.has(issue.id)" class="gb-changed-dot" title="Changed since your last visit" />{{ idLabel(issue, 8) }}</span>
            <span class="card-title">{{ issue.shown_title }}</span>
            <span v-if="meta(issue).length" class="card-meta">
              <span v-for="m in meta(issue)" :key="m.name" class="meta-item">
                <span class="meta-name">{{ displayName(m.name) }}</span>
                <span v-for="v in m.values" :key="v" class="gb-val" :class="colorClass(m.name, v)"><ValueMark chip :field="m.name" :value="v" />{{ formatValue(m.name, v, fields) }}</span>
              </span>
            </span>
            <span v-for="t in treesByIssue.get(issue.id)" :key="t.dir" class="card-work">
              <LineIcon name="branch" :size="14" /><span class="card-branch">{{ t.branch }}</span>
              <span v-if="t.agent || t.terminal" class="card-agent"><LineIcon name="agent" :size="14" />{{ t.agent || 'At work' }}</span>
            </span>
            <span v-if="otherLabels(issue.labels, names).length" class="card-other">
              {{ otherLabels(issue.labels, names).join(', ') }}
            </span>
          </button>
        </li>
        <!-- the lane's next page, asked as its end comes near -->
        <li v-if="bucket.next" v-near="() => emit('more', bucket)" class="cards-more">
          <button type="button" class="gb-linkbtn" :disabled="bucket.loading" @click="emit('more', bucket)">{{ bucket.loading ? 'Loading…' : `${(sizeOf(bucket) - bucket.issues.length).toLocaleString()} more` }}</button>
        </li>
      </ul>
    </section>
  </div>
</template>

<script setup lang="ts">
import { sets } from '@/me';
import { bottomBarShown } from '@/keys';
import { prefetchThread } from '@/issue';
import ValueMark from '@/components/ValueMark.vue';
import LineIcon from '@/design/LineIcon.vue';
import { treesByIssue, useWorktrees } from '@/worktrees';
import { onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { idLabel } from '@/idlabel';
import { limitState, pickCards } from '@/lanes';
import { ranksFor } from '@/rank';
import type { Issue } from '@/api';
import type { Bucket } from '@/bucket';
import { colorClass } from '@/colors';
import { vNear } from '@/near';
import { displayName, fieldValues, formatValue, otherLabels, type Fields } from '@/fields';

// ranked: the board is sorted by rank, ascending, so a drop between two cards
// is a place in the lane
const props = defineProps<{ buckets: Bucket[]; names: string[]; fields: Fields; group: string; changed?: Set<string>; limits?: Record<string, number> | undefined; ranked?: boolean }>();
useWorktrees();
const emit = defineEmits<{
  open: [issue: Issue];
  move: [issue: Issue, from: string, to: string];
  moveMany: [moves: { issue: Issue; from: string }[], to: string];
  rank: [writes: { issue: Issue; rank: number }[], issue: Issue, from: string, to: string];
  more: [bucket: Bucket];
}>();
// a lane holds its first page: its count is the list's
const sizeOf = (b: Bucket) => b.total ?? b.issues.length;

// Several cards picked (Cmd/Ctrl-click toggles one, Shift-click a range in
// its lane, the box on a card's corner too) move together: dragged, or
// sent to a lane from the bar. Esc lets go.
const picked = ref<string[]>([]);
let anchor = '';
watch(() => props.group, () => (picked.value = []));
function pick(issue: Issue, bucket: Bucket, range: boolean) {
  const order = bucket.issues.map((i) => i.id);
  picked.value = pickCards(picked.value, issue.id, order, { toggle: !range, range, anchor });
  if (!range) anchor = issue.id;
}
function onCard(issue: Issue, bucket: Bucket, e: MouseEvent) {
  if (props.group && (e.metaKey || e.ctrlKey || e.shiftKey)) pick(issue, bucket, e.shiftKey && !!anchor);
  else emit('open', issue);
}
function onPickBox(issue: Issue, bucket: Bucket, e: MouseEvent) {
  pick(issue, bucket, e.shiftKey && !!anchor);
  // the box says what the list holds, even when a range left it picked
  (e.target as HTMLInputElement).checked = picked.value.includes(issue.id);
}
function pickedMoves(): { issue: Issue; from: string }[] {
  return props.buckets.flatMap((b) => b.issues.filter((i) => picked.value.includes(i.id)).map((issue) => ({ issue, from: b.group })));
}
function movePicked(e: Event) {
  const el = e.target as HTMLSelectElement;
  const to = el.value;
  el.value = '';
  const moves = pickedMoves().filter((m) => m.from !== to);
  if (moves.length) emit('moveMany', moves, to);
  picked.value = [];
}
function moveAll(bucket: Bucket, e: Event) {
  const el = e.target as HTMLSelectElement;
  const to = el.value;
  el.value = '';
  const n = bucket.issues.length;
  const of = sizeOf(bucket) > n ? ` (the ${n} loaded of ${sizeOf(bucket).toLocaleString()})` : '';
  if (!window.confirm(`Move all ${n} card${n === 1 ? '' : 's'} of ${groupLabel(bucket.group)}${of} to ${groupLabel(to)}?`)) return;
  emit('moveMany', bucket.issues.map((issue) => ({ issue, from: bucket.group })), to);
}
// the picked cards' bar holds the window's foot: the key line steps aside
watch(() => picked.value.length > 0, (v) => (bottomBarShown.value = v), { immediate: true });
onBeforeUnmount(() => (bottomBarShown.value = false));
function onKey(e: KeyboardEvent) {
  if (e.key === 'Escape' && picked.value.length && !document.querySelector('dialog[open]')) picked.value = [];
}
onMounted(() => window.addEventListener('keydown', onKey));
onBeforeUnmount(() => window.removeEventListener('keydown', onKey));

const dragging = ref(''); // the card's issue id
const dragFrom = ref('');
const over = ref('');
// where a ranked drop goes: an index in the lane, the line shows it
const place = ref<{ group: string; at: number } | null>(null);
let dragged: Issue | null = null;

function onStart(issue: Issue, from: string, e: DragEvent) {
  dragged = issue;
  dragging.value = issue.id;
  dragFrom.value = from;
  e.dataTransfer?.setData('text/plain', issue.id);
  if (e.dataTransfer) e.dataTransfer.effectAllowed = 'move';
}
function onOver(group: string, e: DragEvent) {
  if (!dragged) return;
  e.preventDefault(); // a drop target
  if (e.dataTransfer) e.dataTransfer.dropEffect = 'move';
  over.value = group;
  if (props.ranked) place.value = { group, at: placeAt(e) };
}
// the place under the pointer: before the first card whose middle is
// below it, else the lane's end. The gaps and the title count too.
function placeAt(e: DragEvent): number {
  const lis = [...(e.currentTarget as HTMLElement).querySelectorAll('.cards > li:not(.cards-more)')];
  const i = lis.findIndex((li) => {
    const r = li.getBoundingClientRect();
    return e.clientY < r.top + r.height / 2;
  });
  return i < 0 ? lis.length : i;
}
function onLeave(group: string, e: DragEvent) {
  const to = e.relatedTarget as Node | null;
  if (over.value === group && !(e.currentTarget as HTMLElement).contains(to)) {
    over.value = '';
    place.value = null;
  }
}
function onDrop(group: string, e: DragEvent) {
  e.preventDefault();
  if (dragged && picked.value.includes(dragged.id) && picked.value.length > 1) {
    const moves = pickedMoves().filter((m) => m.from !== group);
    if (moves.length) emit('moveMany', moves, group);
    picked.value = [];
  } else if (dragged && props.ranked && place.value?.group === group) {
    const lane = props.buckets.find((b) => b.group === group)?.issues ?? [];
    const at = place.value.at;
    const was = lane.findIndex((i) => i.id === dragged!.id);
    // dropped where it was: nothing to write
    if (was < 0 || (at !== was && at !== was + 1)) emit('rank', ranksFor(lane, dragged, at), dragged, dragFrom.value, group);
  } else if (dragged && group !== dragFrom.value) emit('move', dragged, dragFrom.value, group);
  onEnd();
}
function onEnd() {
  dragged = null;
  dragging.value = '';
  dragFrom.value = '';
  over.value = '';
  place.value = null;
}

function groupLabel(value: string): string {
  if (!props.group) return 'All issues';
  if (value === '(none)') return `No ${props.group}`;
  return formatValue(props.group, value, props.fields);
}

// Every field but the one the board is grouped by: the column already says it.
function meta(issue: Issue) {
  return props.names
    .filter((name) => name !== props.group)
    .map((name) => ({ name, values: fieldValues(issue.labels, name) }))
    .filter((m) => m.values.length);
}

// a card rested on 80 ms reads its issue's thread: the click opens it at once
let hovering: ReturnType<typeof setTimeout> | undefined;
function hover(id: string) {
  clearTimeout(hovering);
  hovering = setTimeout(() => void prefetchThread(id), 80);
}
const unhover = () => clearTimeout(hovering);
onBeforeUnmount(unhover);
</script>

<style scoped>
.board {
  display: grid;
  grid-auto-flow: column;
  grid-auto-columns: minmax(16rem, 1fr);
  align-items: start;
  overflow-x: auto;
  padding-bottom: var(--space-3);
  gap: .875rem;
}

/* a phone: one lane a screen, the next one peeking, a swipe snaps to it */
@media (max-width: 47.99rem) {
  .board { grid-auto-columns: 85%; scroll-snap-type: x mandatory; }
  .board-column { scroll-snap-align: start; }
}

@media (min-width: 48rem) {
  /* each column scrolls on its own under its title, the board as tall as
     the window under the sticky tools */
  .board-column { display: flex; flex-direction: column; max-height: calc(100vh - var(--header-h) - var(--gb-tools-h, 0px) - var(--space-4)); }
  .board-column .cards { min-height: 2.5rem; overflow-y: auto; }
}
.board-column {
  padding: .75rem;
  border: 0;
  border-radius: 14px;
  background: var(--panel);
}

.column-title {
  display: flex;
  align-items: baseline;
  justify-content: flex-start;
  gap: var(--space-2);
  margin: 0 0 var(--space-3);
  line-height: 1.35;
  text-transform: none;
  letter-spacing: 0;
  font-size: .9375rem;
  margin-bottom: .625rem;
  padding: .125rem .25rem;
  font-weight: 700;
}
.column-count { margin-left: auto; color: var(--dim); font-weight: var(--w-normal); font-variant-numeric: tabular-nums; }
.column-count.is-at { padding: 0 .375rem; color: var(--ink); background: var(--warm-bg); font-weight: var(--w-bold); }
.column-count.is-over { padding: 0 .375rem; color: var(--ink); background: var(--warm-bg); font-weight: var(--w-bold); }
.column-move { width: 1.75rem; height: 1.5rem; padding: 0; border: 1px solid transparent; background: none; color: var(--dim); font: inherit; font-weight: var(--w-bold); text-align: center; cursor: pointer; appearance: none; -webkit-appearance: none; }
.column-move:hover, .column-move:focus-visible { border-color: var(--edge); color: var(--ink); }
.cards li { position: relative; }
.card-pick { position: absolute; top: .5rem; right: 1rem; /* clear of the lane's scrollbar */ z-index: 1; width: 1rem; height: 1rem; margin: 0; opacity: 0; accent-color: var(--cool); cursor: pointer; }
.cards li:hover .card-pick, .card-pick:focus-visible, .card-pick.is-on, .card-pick:checked { opacity: 1; }
.issue-card.is-picked { outline: 2px solid var(--cool); outline-offset: -2px; }
/* room to scroll a lane's last cards above the bar */
.board.has-picked .cards { padding-bottom: 5rem; }
/* over the board's foot, as the table's bulk bar: picking moves nothing */
.board-picked { position: fixed; bottom: var(--space-3); left: 50%; z-index: 20; transform: translateX(-50%); display: flex; flex-wrap: wrap; align-items: center; gap: .5rem .75rem; width: max-content; max-width: calc(100vw - 2rem); margin: 0; padding: var(--space-3) var(--space-4); background: var(--bg); box-shadow: var(--shadow-float); border: 1px solid var(--line); border-radius: 14px; }
.board-picked-hint { color: var(--dim); font-size: var(--fs-sm); }
.board-picked-move { width: auto; min-width: 10rem; }
.board-picked-clear { font: inherit; cursor: pointer; min-height: 2rem; padding: 0 .625rem; border: 1px solid var(--line); border-radius: var(--radius); background: var(--bg); color: var(--ink); font-weight: 600; text-decoration: none; }
.column-name { display: inline-flex; align-items: center; gap: var(--space-2); }
.board-column[class*="gb-c-"] { border-top: 0; }
/* values wrap inside the card: three assignees must not widen it */
.meta-item { display: inline-flex; flex-wrap: wrap; align-items: center; gap: var(--space-1); min-width: 0; }

.cards {
  list-style: none;
  margin: 0;
  padding: 0;
  display: grid;
  gap: var(--space-2);
}

.issue-card {
  display: grid;
  width: 100%;
  text-align: left;
  font: inherit;
  color: var(--ink);
  background: var(--bg);
  border: var(--border-w) solid var(--line);
  cursor: pointer;
  transition: border-color var(--t-fast);
  gap: .4375rem;
  padding: .8125rem .875rem;
  border-color: var(--line);
  border-radius: 11px;
  content-visibility: auto; /* one out of sight is not laid out */
  contain-intrinsic-size: auto 6.5rem;
}
.issue-card:hover { border-color: var(--cool); }
.issue-card[draggable="true"] { cursor: grab; }
.issue-card.is-dragging { opacity: .4; }
.cards li.drop-before::before, .cards li.drop-after::after { content: ''; position: absolute; left: 0; right: 0; height: 3px; background: var(--ink); pointer-events: none; }
.cards li.drop-before::before { top: calc(-1 * var(--space-2) / 2 - 1.5px); }
.cards li.drop-after::after { bottom: calc(-1 * var(--space-2) / 2 - 1.5px); }
.board-column.is-over { outline: 2px dashed var(--ink); outline-offset: -2px; background: var(--cool-bg); outline-color: var(--cool); }
.cards { min-height: 3rem; gap: .625rem; }
.issue-card:focus-visible { outline: var(--focus-w) solid var(--cool); outline-offset: 0.125rem; }

.card-id { font-family: var(--font-mono); font-size: var(--fs-xs); color: var(--dim); }
.card-title { font-size: 0.9375rem; font-weight: var(--w-bold); line-height: 1.35; overflow-wrap: anywhere; }
.card-meta { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-1) var(--space-3); min-width: 0; font-size: var(--fs-sm); }
.meta-name { color: var(--dim); }
.card-work { display: flex; flex-wrap: wrap; align-items: center; gap: .125rem .375rem; min-width: 0; font-size: var(--fs-xs); color: var(--dim); }
.card-branch { font-family: var(--font-mono); overflow-wrap: anywhere; }
.card-agent { display: inline-flex; align-items: center; gap: .25rem; margin-left: auto; color: var(--ink); font-weight: var(--w-bold); }
.card-other { font-size: var(--fs-xs); color: var(--dim); }
.cards-more { padding: .5rem; text-align: center; }
.issue-card .card-title { order: -1; padding-right: 1.25rem; line-height: 1.3; }
.issue-card .card-id { font-size: .8125rem; }
.issue-card .meta-name { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
.issue-card .card-work { font-size: .8125rem; }
.board-picked-clear:hover { border-color: var(--cool); }
</style>

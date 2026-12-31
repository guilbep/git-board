<!-- One issue. Pressed, it opens; swiped, it does what the swipe says; held, or
     by its dots, it shows all one can do with it. -->
<template>
  <li class="pk-item" :data-way="x > 0 ? 'right' : x < 0 ? 'left' : undefined" :data-far="far ? '' : undefined" :data-warm="way?.warm ? '' : undefined">
    <span v-if="way" class="pk-under" aria-hidden="true"><PkIcon :name="way.icon" :size="26" />{{ way.word }}</span>
    <div class="pk-card" :data-held="x ? '' : undefined" :style="x ? { transform: `translateX(${x}px)` } : undefined" @pointerdown="down" @pointermove="move" @pointerup="up" @pointercancel="stop" @contextmenu="(e) => moved && e.preventDefault()">
      <span class="pk-face" :data-bot="bot ? '' : undefined" :data-picked="picked?.has(issue.key) ? '' : undefined" aria-hidden="true"><PkIcon v-if="picked" :name="picked.has(issue.key) ? 'check' : 'plus'" :size="26" /><PersonFace v-else :name="face" :repo="issue.repo" :size="46" /><i v-if="!picked" :data-needs="waits ? '' : undefined"><PkIcon :name="badge" :size="15" /></i></span>
      <a :href="href" :role="picked && 'checkbox'" @keydown.space="space" :aria-checked="picked?.has(issue.key)" :aria-current="now ? 'page' : undefined" draggable="false" @click="click">
        <b><i v-if="isNew" class="pk-fresh"><span class="pk-sr">New: </span></i>{{ issue.title }}</b>
        <span class="pk-meta"><span class="pk-place">{{ place }}</span><span v-if="f?.total" class="pk-sum" :data-needs="f.bad?.length ? '' : undefined"><RingPart :part="f.pass! / f.total" :size="16" /><span class="pk-sr">checks passed: </span>{{ f.pass }}/{{ f.total }}</span><span v-if="!issue.open">{{ issue.pull ? 'Ended' : 'Closed' }}</span><span class="pk-when">{{ when(issue.updated).replace(/^today /, '') }}</span></span>
        <span v-if="tags.length" class="pk-tags"><span v-for="l in tags.slice(0, 2)" :key="l.name"><i :style="l.color ? { background: `#${l.color}` } : undefined" />{{ l.name }}</span><small v-if="tags.length > 2">+{{ tags.length - 2 }}</small></span>
        <span class="pk-sr">{{ kind && kind !== 'later' ? KINDS[kind].word : '' }}</span>
      </a>
      <button v-if="!picked" type="button" class="pk-round" :aria-label="`More for ${issue.title}`" @click="sheet = issue.key"><PkIcon name="more" /></button>
    </div>
  </li>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { when } from '@/when';
import { KINDS, at, picked, sheet, steps, swipes } from './acts.ts';
import { didTry } from './hint.ts';
import { isStep } from './now.ts';
import PersonFace from './PersonFace.vue';
import PkIcon, { type PkIconName } from './PkIcon.vue';
import RingPart from './RingPart.vue';
import { hrefOf, route } from './route.ts';
import { facts, kindHere, unseen } from './state.ts';
import { sayNumber, type Issue } from './types.ts';

// board: a swipe moves it to the step beside
const props = defineProps<{ issue: Issue; board?: boolean }>();
const kind = computed(() => kindHere(props.issue));
const waits = computed(() => !!kind.value && kind.value !== 'going' && kind.value !== 'later');
const f = computed(() => (props.issue.pull ? facts.value.get(props.issue.key) : undefined));
const face = computed(() => (kind.value === 'answer' && f.value === undefined ? facts.value.get(props.issue.key)?.last : undefined) ?? props.issue.author);
const bot = computed(() => face.value.endsWith('[bot]'));
const badge = computed<PkIconName>(() => (kind.value === 'repair' ? 'x' : kind.value && waits.value ? KINDS[kind.value as 'do'].icon : !props.issue.open ? 'check' : props.issue.pull ? 'branch' : kind.value === 'going' ? 'clock' : 'list'));
const now = computed(() => route.value[0] === 'i' && route.value[1] === props.issue.repo && Number(route.value[2]) === props.issue.number); // open beside the list
// a checkbox answers the space bar, a link does not
function space(e: KeyboardEvent) {
  if (!picked.value) return;
  e.preventDefault();
  (e.currentTarget as HTMLElement).click();
}
const isNew = computed(() => unseen.value.has(props.issue.key));
const tags = computed(() => props.issue.labels.filter((l) => !isStep(l)));
const place = computed(() => props.issue.repo.split('/').slice(-2).join('/') + sayNumber(props.issue.number));
const href = computed(() => (kind.value === 'read' ? at(props.issue, 'read') : hrefOf(props.issue)));

const ways = computed(() => (props.board ? steps(props.issue) : swipes(props.issue)));
const x = ref(0);
const way = computed(() => (x.value > 0 ? ways.value.right : x.value < 0 ? ways.value.left : undefined));
const far = computed(() => !!way.value && Math.abs(x.value) > 88);
// far enough: a phone that can says so in the hand
watch(far, (yes) => yes && navigator.vibrate?.(8));
let from: number | undefined;
let top = 0;
let moved = false;
let hold = 0;
function down(e: PointerEvent) {
  moved = false;
  // the edge is the phone's own: it goes back
  if (picked.value || e.button || e.clientX < 20 || (e.target as Element).closest('button')) return;
  from = e.clientX;
  top = e.clientY;
  if (e.pointerType !== 'mouse') hold = window.setTimeout(() => {
    moved = true;
    from = undefined;
    x.value = 0;
    didTry();
    sheet.value = props.issue.key;
  }, 480);
}
function move(e: PointerEvent) {
  if (from === undefined) return;
  const by = e.clientX - from;
  const down = Math.abs(e.clientY - top);
  if (!moved && down > 10 && down > Math.abs(by)) return stop(); // up or down: the list's
  if (!moved && Math.abs(by) > 8) {
    moved = true;
    clearTimeout(hold);
    (e.currentTarget as Element).setPointerCapture(e.pointerId);
  }
  // no way there: it gives a little, and comes back
  if (moved) x.value = (by > 0 ? ways.value.right : ways.value.left) ? Math.max(-170, Math.min(170, by)) : by / 8;
}
function stop() {
  clearTimeout(hold);
  from = undefined;
  x.value = 0;
}
function up() {
  const w = far.value ? way.value : undefined;
  stop();
  if (!w) return;
  didTry();
  void w.go();
}
function click(e: MouseEvent) {
  if (picked.value) {
    e.preventDefault();
    const s = new Set(picked.value);
    if (!s.delete(props.issue.key)) s.add(props.issue.key);
    picked.value = s;
  } else if (moved && e.detail) e.preventDefault();
  moved = false;
}
</script>

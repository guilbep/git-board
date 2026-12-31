<!-- One issue, as a conversation. What you do with it is at the thumb. -->
<template>
  <div class="pk-issue">
  <TopBar>
    <a class="pk-round" :href="from" aria-label="Back"><PkIcon name="back" :size="24" /></a>
    <a class="pk-here" :href="hrefTo('r', repo)">{{ repo.split('/').slice(-2).join('/') }}{{ sayNumber(number) }}</a>
    <template #end><button v-if="issue" type="button" class="pk-round" :aria-label="`More for ${issue.title}`" @click="sheet = issue.key"><PkIcon name="more" :size="24" /></button></template>
  </TopBar>
  <main v-if="!issue" class="pk-main"><div v-if="whole" class="gb-empty"><strong>This issue is not on this phone.</strong><a class="gb-btn" :href="forgeOf(repo).web(repo, number, number < 0)" target="_blank" rel="noopener">Open it on {{ forgeOf(repo).say }}</a></div></main>
  <template v-else>
    <main class="pk-main">
      <h1 class="gb-h1 pk-title">{{ issue.title }}</h1>
      <div v-if="lane !== undefined" class="pk-lane" role="img" :aria-label="`Step: ${LANES[lane]}`"><i v-for="(l, n) in LANES" :key="l" :data-is="n < lane || lane === 3 ? 'past' : n === lane ? (waits ? 'needs' : 'past') : undefined" /></div>
      <div class="pk-tiles">
        <template v-if="issue.pull">
          <button type="button" :aria-expanded="open === 'checks'" :data-needs="p.count('failed') ? '' : undefined" :aria-label="`Checks: ${p.sum.value || 'none'}`" @click="open = open === 'checks' ? '' : 'checks'"><span><RingPart :part="told ? p.count('passed') / told : 0" :size="22" /></span>{{ told ? `${p.count('passed')}/${told}` : 'None' }}</button>
          <a :href="at(issue, 'read')" :aria-label="pull ? `Read the changes: ${pull.count} ${pull.count === 1 ? 'file' : 'files'}` : 'Read the changes'"><span><PkIcon name="doc" /></span>{{ pull ? `+${pull.add} −${pull.cut}` : 'Read' }}</a>
        </template>
        <button type="button" :aria-expanded="open === 'edit'" :aria-label="`Labels: ${issue.labels.length}`" @click="open = open === 'edit' ? '' : 'edit'"><span><PkIcon name="tag" />{{ issue.labels.length }}</span>Labels</button>
        <button type="button" :aria-expanded="open === 'edit'" :aria-label="`People: ${issue.assignees.join(', ') || 'nobody'}`" @click="open = open === 'edit' ? '' : 'edit'"><span><PkIcon name="person" />{{ issue.assignees.length }}</span>People</button>
        <button v-if="!issue.pull" type="button" :aria-label="issue.open ? 'Close the issue' : 'Open it again'" @click="turn"><span><PkIcon :name="issue.open ? 'check' : 'undo'" /></span>{{ issue.open ? 'Close' : 'Open' }}</button>
      </div>
      <p v-if="changes || turned" class="gb-dim">{{ turned ? `${issue.open ? 'Open' : 'Closed'} (not sent)` : 'Your changes are not sent' }}</p>
      <p v-else-if="!issue.open && pull?.is !== 'merged'" class="gb-dim">Closed</p>
      <EditForm v-if="open === 'edit'" :issue="issue" @done="open = ''" />
      <ul v-else-if="open === 'checks'" class="pk-box pk-checks">
        <li v-if="pull?.noChecks">{{ pull.noChecks }}</li>
        <li v-else-if="!told">No check ran on this commit.</li>
        <li v-for="(c, n) in p.listed.value" :key="n" :data-is="c.is"><PkIcon :name="c.is === 'passed' ? 'check' : c.is === 'failed' ? 'x' : 'clock'" :size="20" /><a v-if="/^https:/.test(c.url)" :href="c.url" target="_blank" rel="noopener noreferrer">{{ c.name }}</a><b v-else>{{ c.name }}</b><span>{{ c.is }}</span></li>
      </ul>
      <p v-if="tags.length && open !== 'edit'" class="pk-labels"><span v-for="l in tags" :key="l.name" class="gb-tag">{{ l.name }}</span></p>
      <div v-if="p.next.value" class="gb-note" data-needs role="status"><strong>New commits came.</strong> You still see {{ pull!.sha.slice(0, 7) }}. A merge waits until you saw them. <span class="pk-acts"><button type="button" class="gb-btn" data-tone="needs" @click="p.show">Show the new changes</button></span></div>
      <p v-if="p.why.value" class="gb-dim" role="status">{{ p.why.value }}<template v-if="pull"> This is as of {{ when(pull.at, true) }}.</template></p>

      <article class="pk-comment" :data-mine="isMe(repo, issue.author) ? '' : undefined"><p><span class="pk-face" aria-hidden="true"><PersonFace :name="issue.author" :repo="repo" :size="24" /></span><b>{{ issue.author }}</b> {{ when(issue.created) }}</p><div ref="words" class="gb-prose pk-text" @click="press" v-html="body.html || 'No text.'" /></article>
      <p v-if="missing" class="gb-dim" role="status">{{ missing }}</p>
      <article v-for="c in said" :key="c.key" class="pk-comment" :data-mine="isMe(repo, c.author) ? '' : undefined">
        <p><span class="pk-face" aria-hidden="true"><PersonFace :name="c.author" :repo="repo" :size="24" /></span><b>{{ c.author }}</b> <template v-if="c.did"><PkIcon :name="c.icon" :size="16" /><span>{{ c.did }}</span></template> <span>{{ c.at && when(c.at, true) }}</span></p>
        <div v-if="c.html" class="gb-prose" v-html="clean(c.html, repo)" />
      </article>
      <article v-for="w in mineHere" :key="w.id" class="pk-comment" data-mine>
        <p><b>You</b> <PkIcon name="cut" :size="16" />not sent</p>
        <div class="pk-plain">{{ w.body }}</div>
      </article>
    </main>

    <div class="pk-bar" @focusin="(e) => (typing = (e.target as Element).id === 'pk-say' || (typing && !!(e.target as Element).closest('.pk-quick,.pk-write-row')))" @focusout="(e) => (e.currentTarget as Element).contains(e.relatedTarget as Node) || (typing = false)">
      <div v-if="typing && !text" class="pk-owners pk-quick"><button v-for="q in quick" :key="q.say" type="button" @pointerdown.prevent @mousedown.prevent @click="quickly(q.say)"><PkIcon :name="q.icon" :size="18" />{{ q.say }}</button></div>
      <form class="pk-write-row" @submit.prevent="add">
        <label for="pk-say" class="pk-sr">Add a comment</label>
        <WriteField id="pk-say" ref="field" v-model="text" :rows="1" hint="Answer, or @" :repo="repo" :here="here" />
        <button type="submit" class="pk-round" aria-label="Comment" :disabled="!text.trim()"><PkIcon name="send" /></button>
      </form>
      <template v-if="!typing">
        <p v-if="p.wrong.value" class="gb-note" data-needs role="alert">{{ p.wrong.value }}</p>
        <div v-if="did" class="pk-did" role="status"><span><PkIcon name="check" :size="26" />{{ online ? did : 'Sent once online' }}</span><button type="button" class="pk-round" aria-label="The next that waits" @click="toNext(issue.key)"><PkIcon name="next" :size="26" /></button></div>
        <template v-else-if="pull?.is === 'open'">
          <p v-if="!online" class="pk-quiet"><PkIcon name="cut" />Merge needs a network</p>
          <p v-else-if="pull.conflicts" class="pk-quiet"><PkIcon name="warn" />It conflicts with {{ pull.into }}</p>
          <p v-else-if="pull.blocked" class="pk-quiet"><PkIcon name="clock" />{{ pull.blocked }}</p>
          <div v-else-if="kind === 'read' || kind === 'repair'" class="pk-two">
            <a v-if="kind === 'read'" class="gb-btn pk-big" data-tone="needs" :href="at(issue, 'read')"><PkIcon name="eye" />Read it</a>
            <button v-else type="button" class="gb-btn pk-big" data-tone="needs" @click="ask"><PkIcon name="agent" />Ask @{{ agent }} to repair</button>
            <button type="button" class="gb-btn pk-big" :disabled="!p.ready.value" @click="p.question">Merge</button>
          </div>
          <SlideTo v-else icon="branch" :disabled="!p.ready.value" @done="p.slid" @ask="p.question">Merge into {{ pull.into }}</SlideTo>
        </template>
        <p v-else-if="pull?.is === 'draft'" class="pk-quiet"><PkIcon name="clock" />A draft. {{ forgeOf(repo).say }} marks it as ready</p>
        <p v-else-if="pull" class="pk-quiet"><PkIcon :name="pull.is === 'merged' ? 'check' : 'x'" />{{ pull.is === 'merged' ? `Merged into ${pull.into}` : 'Closed without a merge' }}</p>
      </template>
    </div>

    <SheetBox v-if="p.asking.value" :say="`Merge into ${pull!.into}`" @close="p.asking.value = false">
      <b class="pk-sheet-title">Merge {{ pull!.sha.slice(0, 7) }} into {{ pull!.into }}?</b>
      <p>{{ p.stands.value.say }}</p>
      <p v-if="p.moved.value" class="gb-note" data-needs>It has newer commits than the ones you read.</p>
      <div v-if="p.ways.value!.length > 1" class="pk-owners" role="group" aria-label="How"><button v-for="w in p.ways.value" :key="w" type="button" :aria-pressed="w === p.way.value" @click="p.chosen.value = w">{{ WAYS[w] }}</button></div>
      <div class="pk-two"><button type="button" class="gb-btn pk-big" @click="p.asking.value = false">Cancel</button><button type="button" class="gb-btn pk-big" data-tone="needs" autofocus :disabled="!p.ready.value" @click="p.join">Merge into {{ pull!.into }}</button></div>
    </SheetBox>
  </template>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, ref, shallowRef, watch } from 'vue';
import { when } from '@/when';
import { answer, at, repair, sheet, tick, toNext } from './acts.ts';
import { agent } from './agent.ts';
import { show } from './boxes.ts';
import { clean } from './clean.ts';
import { draft } from './draft.ts';
import EditForm from './EditForm.vue';
import { forgeOf } from './forges.ts';
import { LANES, isStep, laneOf } from './now.ts';
import PersonFace from './PersonFace.vue';
import PkIcon, { type PkIconName } from './PkIcon.vue';
import { WAYS, usePull } from './pull.ts';
import RingPart from './RingPart.vue';
import { from, hrefTo } from './route.ts';
import SheetBox from './SheetBox.vue';
import SlideTo from './SlideTo.vue';
import { asHere, isMe, issues, kindHere, look, online, put, readTalk, sending, sent, take, talk, waiting, whole } from './state.ts';
import TopBar from './TopBar.vue';
import { keyOf, sayNumber, type Review, type Talk, type Waiting } from './types.ts';
import WriteField from './WriteField.vue';

const props = defineProps<{ repo: string; number: number; first: string }>(); // first: what it opens with, answer or change
const key = keyOf(props.repo, props.number);
const issue = computed(() => {
  const i = issues.value.get(key);
  return i && asHere(i);
});
const kind = computed(() => issue.value && kindHere(issue.value));
const waits = computed(() => !!kind.value && kind.value !== 'going' && kind.value !== 'later');
const lane = computed(() => (issue.value && (issue.value.pull || issue.value.labels.some(isStep)) ? laneOf(issue.value) : undefined));
const tags = computed(() => issue.value?.labels.filter((l) => !isStep(l)) ?? []); // the step shows above
const p = usePull(issue.value ?? { key, pull: false, repo: props.repo } as never);
const pull = p.pull;
const told = computed(() => p.listed.value.length - p.count('skipped'));

const open = ref<'' | 'checks' | 'edit'>(props.first === 'change' ? 'edit' : '');
const field = ref<InstanceType<typeof WriteField> | null>(null);
onMounted(() => props.first === 'answer' && field.value?.focus());
const edits = computed(() => waiting.value.filter((w) => w.kind === 'edit' && w.repo === props.repo && w.number === props.number) as Extract<Waiting, { kind: 'edit' }>[]);
// a box says itself that it is ticked: a line for it would move the page under the thumb
const changes = computed(() => edits.value.some((w) => !w.ticks || w.error || !online.value));

// the boxes of its text: a press on the box or on its words
const words = ref<HTMLElement | null>(null);
const body = computed(() => show(clean(issue.value?.html ?? '', props.repo), edits.value.flatMap((w) => w.ticks ?? [])));
async function press(e: MouseEvent) {
  const on = e.target as HTMLElement;
  const box = on.closest('li')?.querySelector<HTMLInputElement>(':scope>input,:scope>p>input');
  if (!box || on.closest('a,summary') || (on !== box && getSelection()?.toString())) return;
  if (on !== box) box.checked = !box.checked;
  const n = [...words.value!.querySelectorAll('input')].indexOf(box);
  const focused = document.activeElement === box;
  await tick(issue.value!, { ...body.value.boxes[n]!, on: box.checked });
  await nextTick();
  if (focused) words.value?.querySelectorAll('input')[n]?.focus({ preventScroll: true });
}
const talked = shallowRef<Talk>();
const why = ref('');
const text = draft(`comment ${key}`);
const typing = ref(false);
const did = ref('');
watch(p.joined, (yes) => yes && (did.value = 'Merged'));

const here = computed(() => [...new Set([...(talked.value?.list ?? []).map((c) => c.author).reverse(), ...(pull.value?.reviews ?? []).map((r) => r.author), issue.value?.author ?? '', ...(issue.value?.assignees ?? [])])].filter(Boolean));
const DID: Record<Review['is'], [string, PkIconName]> = { approved: ['approved', 'check'], changes: ['asked for changes', 'undo'], comment: ['read it', 'eye'] };
// the comments and the reviews, as they came
const said = computed(() => [
  ...(talked.value?.list ?? []).map((c) => ({ key: `c${c.id}`, author: c.author, html: c.html, at: c.created, did: '', icon: 'chat' as PkIconName })),
  ...(pull.value?.reviews ?? []).map((r, n) => ({ key: `r${n}`, author: r.author, html: r.html, at: r.at, did: DID[r.is][0] + (r.sha === pull.value!.sha ? '' : ' an earlier version'), icon: DID[r.is][1] })),
].sort((a, b) => (a.at < b.at ? -1 : a.at > b.at ? 1 : 0)));
const mineHere = computed(() => waiting.value.filter((w) => w.kind === 'comment' && w.repo === props.repo && w.number === props.number) as { id: string; body: string }[]);
const turned = computed(() => waiting.value.findLast((w) => w.kind === 'state' && w.repo === props.repo && w.number === props.number) as { id: string; open: boolean } | undefined);
const missing = computed(() => {
  const n = (issue.value?.comments ?? 0) - (talked.value?.list.length ?? 0);
  if (n <= 0) return '';
  return why.value || !online.value ? `${n} ${n === 1 ? 'comment is' : 'comments are'} not on this phone. ${why.value || 'They come once you are online.'}` : 'Reading the comments.';
});

async function read() {
  why.value = '';
  talked.value ??= await talk(key);
  if (!issue.value) return;
  try {
    talked.value = await readTalk(issue.value);
  } catch (e) {
    why.value = e instanceof Error ? e.message : '';
  }
}
watch([sent, online], () => void read(), { immediate: true });
watch(() => issues.value.get(key)?.updated, () => void look(key), { immediate: true }); // you see it now

const quick = computed<{ say: string; icon: PkIconName }[]>(() => [{ say: 'Good', icon: 'thumb' }, { say: 'Why?', icon: 'ask' }, ...(issue.value?.pull ? [{ say: 'Please add a test', icon: 'flask' as const }] : [{ say: 'I look at it', icon: 'eye' as const }])]);
async function quickly(say: string) {
  await answer(issue.value!, say);
  (document.activeElement as HTMLElement | null)?.blur();
}
async function ask() {
  await repair(issue.value!);
}
async function add() {
  if (!text.value.trim()) return;
  await put({ kind: 'comment', repo: props.repo, number: props.number, body: text.value });
  text.value = '';
  await nextTick();
  (document.activeElement as HTMLElement | null)?.blur();
  if (!issue.value?.pull) did.value = 'Answered';
}
// closed, then opened again before it was sent: nothing to send
async function turn() {
  did.value = issue.value!.open ? 'Closed' : '';
  if (turned.value && turned.value.id !== sending.value) return take(turned.value.id);
  await put({ kind: 'state', repo: props.repo, number: props.number, open: !issue.value!.open });
}
</script>

<!-- The changes of a pull request, a file at a time, then a yes or a no. What
     is said is about the commit that shows (pull.ts). -->
<template>
  <TopBar>
    <a class="pk-round" :href="from" aria-label="Back"><PkIcon name="back" :size="24" /></a>
    <div v-if="files.length && files.length <= 12" class="pk-files" role="group" aria-label="Files"><button v-for="(f, n) in files" :key="f.name" type="button" :aria-label="f.name" :aria-current="n === now ? 'true' : undefined" :data-seen="seen.has(n) ? '' : undefined" @click="to(n)"><i /></button></div>
    <b v-else-if="files.length" class="pk-here">{{ now + 1 }} of {{ files.length }}</b>
    <template #end><a class="pk-round" :href="hrefOf({ repo, number })" aria-label="The pull request"><PkIcon name="branch" :size="24" /></a></template>
  </TopBar>
  <h1 class="pk-sr">{{ issue?.title }}</h1>
  <main v-if="!pull" class="pk-main"><p class="gb-dim" role="status">{{ p.why.value || (online ? 'Reading the changes.' : 'The changes are not on this phone. They come once you are online.') }}</p></main>
  <template v-else>
    <div v-if="p.next.value" class="gb-note pk-new" data-needs role="status"><strong>New commits came while you read.</strong> <button type="button" class="gb-btn" data-tone="needs" @click="p.show">Show the new changes</button></div>
    <main ref="pages" class="pk-pages" @scroll.passive="scrolled">
      <section v-for="(f, n) in files" :key="f.name" :aria-label="f.name" :inert="n !== now">
        <h2><PkIcon name="doc" :size="20" /><b>{{ f.name.split('/').at(-1) }}</b><span>+{{ f.add }} −{{ f.cut }}</span></h2>
        <p class="gb-dim">{{ f.how === 'modified' ? '' : `${f.how}: ` }}{{ f.name }}<template v-if="f.was">, it was {{ f.was }}</template></p>
        <template v-if="Math.abs(n - now) < 2">
          <ol v-if="f.patch" class="pk-code">
            <template v-for="(l, k) in lines(f.patch).slice(0, all.has(f.name) ? undefined : 300)" :key="k">
              <li v-if="l.is === 'jump'" data-line="jump">{{ l.text }}</li>
              <li v-else :data-line="l.is"><button type="button" :data-n="l.n" :aria-pressed="noted(f, l) ? true : undefined" @click="mark(f, l)"><i>{{ l.is === 'add' ? '+' : l.is === 'cut' ? '−' : '' }}</i><code>{{ l.text }}</code><PkIcon v-if="noted(f, l)" name="chat" :size="18" /></button>
                <textarea v-if="writing === spot(f, l)" :ref="focus" :value="noted(f, l)?.text ?? ''" rows="2" :aria-label="`Note on line ${l.n}`" placeholder="Your note" @input="(e) => note(f, l, (e.target as HTMLTextAreaElement).value)" @keydown.esc="writing = ''" />
              </li>
            </template>
          </ol>
          <p v-else class="gb-dim">No text to show: a picture, a moved file, or too big for {{ forge.say }}.</p>
          <button v-if="!all.has(f.name) && lines(f.patch).length > 300" type="button" class="gb-btn pk-more" @click="all.add(f.name)">Show all {{ lines(f.patch).length }} lines</button>
        </template>
      </section>
    </main>
    <footer class="pk-reader">
      <button type="button" :disabled="now === 0" aria-label="The file before" @click="to(now - 1)"><PkIcon name="back" :size="26" /></button>
      <button type="button" :aria-label="notes.length ? `Your review, ${notes.length} ${notes.length === 1 ? 'note' : 'notes'}` : 'Your review'" @click="writes = true"><PkIcon name="chat" :size="26" /><b v-if="notes.length">{{ notes.length }}</b></button>
      <button type="button" :disabled="now >= files.length - 1" aria-label="The next file" data-tone="main" @click="to(now + 1)"><PkIcon name="next" :size="28" /></button>
      <a v-if="own || !live" class="pk-yes" :href="hrefOf({ repo, number })" aria-label="To the pull request"><RingPart :part="part" :size="82" /><span :data-ready="part === 1 ? '' : undefined"><PkIcon name="branch" :size="30" /></span></a>
      <button v-else type="button" class="pk-yes" :disabled="!p.can.value || part < 1" :aria-label="part < 1 ? `Approve, once you saw all ${files.length} files` : 'Approve'" @click="send('yes')"><RingPart :part="part" :size="82" /><span :data-ready="part === 1 ? '' : undefined"><PkIcon name="check" :size="32" /></span></button>
    </footer>
    <p v-if="p.wrong.value && !writes" class="gb-note pk-new" data-needs role="alert">{{ p.wrong.value }}</p>

    <SheetBox v-if="writes" say="Your review" @close="writes = false">
      <div class="gb-field"><label for="pk-review">Your review</label><WriteField id="pk-review" v-model="text" :rows="3" :repo="repo" :here="people" />
        <small>It is about the commit {{ pull.sha.slice(0, 7) }}<template v-if="notes.length">, with {{ notes.length }} {{ notes.length === 1 ? 'note' : 'notes' }} on its lines</template>. {{ part < 1 ? `You saw ${seen.size} of ${files.length} files. ` : '' }}{{ online ? '' : 'It needs a network: a review is sent at once or not at all.' }}</small></div>
      <p v-if="p.wrong.value" class="gb-note" data-needs role="alert">{{ p.wrong.value }}</p>
      <div class="pk-acts">
        <button v-if="!own" type="button" class="gb-btn" data-tone="main" :disabled="!p.can.value" @click="send('yes')">Approve</button>
        <button v-if="forge.refuses && !own" type="button" class="gb-btn" :disabled="!p.can.value || !said" @click="send('no')">Ask for changes</button>
        <button type="button" class="gb-btn" :disabled="!p.can.value || !said" @click="send('note')">Comment</button>
      </div>
    </SheetBox>
    <div v-if="done" class="pk-over" role="status"><span><PkIcon :name="done === 'Approved' ? 'check' : 'chat'" :size="60" /></span><b>{{ done }}</b><div><a class="gb-btn pk-big" :href="hrefOf({ repo, number })">Open it</a><button type="button" class="gb-btn pk-big" data-tone="main" aria-label="The next that waits" @click="toNext(key)"><PkIcon name="next" :size="26" /></button></div></div>
  </template>
</template>

<script setup lang="ts">
import { computed, nextTick, reactive, ref, watch } from 'vue';
import { toNext } from './acts.ts';
import { draft } from './draft.ts';
import { forgeOf } from './forges.ts';
import { lines, type Line } from './patch.ts';
import PkIcon from './PkIcon.vue';
import { usePull } from './pull.ts';
import RingPart from './RingPart.vue';
import { from, hrefOf } from './route.ts';
import SheetBox from './SheetBox.vue';
import { isMe, issues, online } from './state.ts';
import TopBar from './TopBar.vue';
import { keyOf, type Changed, type Note, type Say } from './types.ts';
import WriteField from './WriteField.vue';

const props = defineProps<{ repo: string; number: number }>();
const key = keyOf(props.repo, props.number);
const forge = forgeOf(props.repo);
const issue = computed(() => issues.value.get(key));
const p = usePull(issue.value ?? { key, pull: true, repo: props.repo, number: props.number } as never);
const pull = p.pull;
const files = computed(() => pull.value?.files ?? []);
const own = computed(() => !forge.ownReviews && !!pull.value && isMe(props.repo, pull.value.author));
const live = computed(() => pull.value?.is === 'open' || pull.value?.is === 'draft');
const people = computed(() => [...new Set([pull.value?.author ?? '', ...(pull.value?.reviews ?? []).map((r) => r.author)])].filter(Boolean));

// the files: the browser's own scroll goes from one to the next
const pages = ref<HTMLElement | null>(null);
const now = ref(0);
const seen = reactive(new Set<number>());
const all = reactive(new Set<string>());
const part = computed(() => (files.value.length ? seen.size / files.value.length : 1));
const scrolled = () => (now.value = Math.round(pages.value!.scrollLeft / pages.value!.clientWidth));
const to = (n: number) => pages.value!.scrollTo({ left: n * pages.value!.clientWidth, behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' });
watch([now, () => files.value.length], () => files.value.length && seen.add(now.value), { immediate: true });
watch(() => pull.value?.sha, (sha, was) => {
  if (sha) p.looked.value = sha;
  if (!was || !sha) return;
  // other commits: nothing of them was seen, and their lines are others
  seen.clear();
  const had = kept.value ? (JSON.parse(kept.value) as { notes: Note[] }).notes : []; // notes are those of the new commit already
  if (had.length) text.value = [text.value.trim(), ...had.map((x) => `\`${x.path}:${x.line}\` ${x.text}`)].filter(Boolean).join('\n\n');
  notes.value = [];
  writing.value = '';
  void nextTick(() => {
    pages.value?.scrollTo({ left: 0 });
    if (files.value.length) seen.add((now.value = 0));
  });
});

// notes on lines, kept while the review is written
const text = draft(`review ${key}`);
const kept = draft(`notes ${key}`);
const notes = computed<Note[]>({
  get: () => {
    const k = kept.value ? (JSON.parse(kept.value) as { sha: string; notes: Note[] }) : undefined;
    return k && k.sha === pull.value?.sha ? k.notes : [];
  },
  set: (n) => (kept.value = n.length ? JSON.stringify({ sha: pull.value!.sha, notes: n }) : ''),
});
const writing = ref('');
const spot = (f: Changed, l: Line) => `${f.name} ${l.is === 'cut'} ${l.n}`;
const is = (x: Note, f: Changed, l: Line) => x.path === f.name && x.line === Number(l.n) && x.old === (l.is === 'cut');
const noted = (f: Changed, l: Line) => notes.value.find((x) => is(x, f, l));
const mark = (f: Changed, l: Line) => (writing.value = writing.value === spot(f, l) ? '' : spot(f, l));
const note = (f: Changed, l: Line, t: string) => (notes.value = [...notes.value.filter((x) => !is(x, f, l)), ...(t.trim() ? [{ path: f.name, line: Number(l.n), old: l.is === 'cut', text: t }] : [])]);
const focus = (e: unknown) => (e as HTMLElement | null)?.focus();

const writes = ref(false);
const said = computed(() => !!text.value.trim() || notes.value.length > 0);
const done = ref('');
async function send(how: Say) {
  if (!(await p.send(how, text.value, notes.value))) return;
  text.value = '';
  notes.value = [];
  writes.value = false;
  done.value = { yes: 'Approved', no: 'Sent back', note: 'Sent' }[how];
}
</script>

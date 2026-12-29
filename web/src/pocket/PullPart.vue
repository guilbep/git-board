<!-- A pull request on its page: the checks, the changes, the reviews, and yours. -->
<template>
  <section aria-label="Pull request">
    <p v-if="!pull" class="gb-dim" role="status">{{ why || (online ? 'Reading the changes.' : 'The changes are not on this phone. They come once you are online.') }}</p>
    <template v-else>
      <p class="gb-dim"><span class="gb-mono">{{ pull.from }}</span> into <span class="gb-mono">{{ pull.into }}</span> · {{ says }}</p>
      <p v-if="why" class="gb-dim" role="status">{{ why }} This is as of {{ when(pull.at, true) }}.</p>
      <div v-if="next" class="gb-note" data-needs role="status"><strong>New commits came while you read.</strong> You still see {{ pull.sha.slice(0, 7) }}. A review waits until you saw them. <span class="pk-acts"><button type="button" class="gb-btn" data-tone="needs" @click="show">Show the new changes</button></span></div>
      <p v-if="pull.conflicts" class="gb-note">It conflicts with <span class="gb-mono">{{ pull.into }}</span>: it can’t be merged as it is.</p>

      <h2 class="gb-h2">Checks</h2>
      <p v-if="pull.noChecks" class="gb-dim">{{ pull.noChecks }}</p>
      <p v-else-if="!pull.checks.length" class="gb-dim">No check ran on this commit.</p>
      <template v-else>
        <p>{{ sum }}</p>
        <ul><li v-for="(c, n) in listed" :key="n" class="gb-result" :data-result="c.is === 'failed' ? 'failed' : c.is === 'passed' ? undefined : 'waiting'"><LineIcon :name="c.is === 'passed' ? 'check' : c.is === 'failed' ? 'x' : 'clock'" /><div><a v-if="/^https:/.test(c.url)" :href="c.url" target="_blank" rel="noopener noreferrer">{{ c.name }}</a><template v-else>{{ c.name }}</template></div><strong>{{ c.is }}</strong></li></ul>
      </template>

      <h2 class="gb-h2">Changes <span class="gb-dim pk-count">{{ pull.count }} {{ pull.count === 1 ? 'file' : 'files' }}, {{ pull.add }} lines more, {{ pull.cut }} less</span></h2>
      <details v-for="f in pull.files" :key="f.name" class="gb-diff" @toggle="(e) => (e.target as HTMLDetailsElement).open && opened.add(f.name)">
        <summary><span class="gb-mono">{{ f.name }}</span> <span class="gb-dim">{{ f.how === 'modified' ? '' : `${f.how}, ` }}+{{ f.add }} −{{ f.cut }}</span></summary>
        <p v-if="f.was" class="gb-dim pk-in">It was {{ f.was }}.</p>
        <template v-if="opened.has(f.name)">
          <pre v-if="f.patch"><code v-for="(l, n) in lines(f.patch).slice(0, all.has(f.name) ? undefined : 300)" :key="n" :data-line="l.is" :data-n="l.n">{{ l.text }}</code></pre>
          <p v-else class="gb-dim pk-in">No text to show: a picture, a moved file, or too big for {{ forge.say }}.</p>
          <button v-if="!all.has(f.name) && lines(f.patch).length > 300" type="button" class="gb-btn pk-more" @click="all.add(f.name)">Show all {{ lines(f.patch).length }} lines</button>
        </template>
      </details>

      <h2 class="gb-h2">Reviews</h2>
      <p v-if="!pull.reviews.length" class="gb-dim">Nobody reviewed it yet.</p>
      <article v-for="(r, n) in pull.reviews" :key="n" class="pk-comment">
        <p><b>{{ r.author }}</b> {{ r.is === 'approved' ? 'approved' : r.is === 'changes' ? 'asked for changes' : 'commented' }}<template v-if="r.sha !== pull.sha">, on an earlier version</template> <span class="gb-dim">{{ r.at && when(r.at, true) }}</span></p>
        <div v-if="r.html" class="gb-prose" v-html="clean(r.html, issue.repo)" />
      </article>

      <template v-if="pull.is === 'open' || pull.is === 'draft'">
        <p v-if="!forge.ownReviews && isMe(issue.repo, pull.author)" class="gb-dim">You opened it, so {{ forge.say }} does not let you review it.</p>
        <form v-else class="gb-field" @submit.prevent>
          <label for="pk-review">Your review</label>
          <textarea id="pk-review" v-model="text" rows="3" />
          <small>It is about the commit <span class="gb-mono">{{ pull.sha.slice(0, 7) }}</span>, as you see it here. {{ online ? '' : 'It needs a network: a review is sent at once or not at all.' }}</small>
          <p v-if="wrong" class="gb-note" data-needs role="alert">{{ wrong }}</p>
          <div class="pk-acts">
            <button type="button" class="gb-btn" data-tone="main" :disabled="!online || sending || !tried || !!next" @click="say(true)">Approve</button>
            <button v-if="forge.refuses" type="button" class="gb-btn" :disabled="!online || sending || !tried || !!next || !text.trim()" @click="say(false)">Ask for changes</button>
          </div>
        </form>
      </template>
    </template>
  </section>
</template>

<script setup lang="ts">
import { computed, reactive, ref, shallowRef, watch } from 'vue';
import LineIcon from '@/design/LineIcon.vue';
import { when } from '@/when';
import { Offline } from './asking.ts';
import { clean } from './clean.ts';
import { draft } from './draft.ts';
import { lines } from './patch.ts';
import { forgeOf } from './forges.ts';
import { isMe, online, pullOf, readPull, review, updated } from './state.ts';
import type { Check, Issue, Pull } from './types.ts';

const props = defineProps<{ issue: Issue }>();
const forge = forgeOf(props.issue.repo);
const pull = shallowRef<Pull>();
// newer commits than those on the page: they show when the person says so. A yes
// is for what was read, so nothing changes it under their eyes
const next = shallowRef<Pull>();
const tried = ref(false); // the first reading ended: before it, the page may show an old copy
const why = ref('');
const wrong = ref('');
const sending = ref(false);
const opened = reactive(new Set<string>());
const all = reactive(new Set<string>());
const text = draft(`review ${props.issue.key}`);

async function read(now = false) {
  const began = performance.now();
  why.value = '';
  pull.value ??= await pullOf(props.issue.key);
  try {
    const got = await readPull(props.issue);
    // the copy of last time, for a moment as the page opens: nobody read it yet
    const opening = !tried.value && performance.now() - began < 2000;
    if (now || opening || !pull.value || got.sha === pull.value.sha) {
      pull.value = got;
      next.value = undefined;
    } else next.value = got;
  } catch (e) {
    why.value = e instanceof Error ? e.message : String(e);
  }
  tried.value = true;
}
function show() {
  pull.value = next.value;
  next.value = undefined;
}
// each reading of all, too: the checks end while the page is open
watch([online, updated], () => void read(), { immediate: true });

const says = computed(() => ({ open: 'open', draft: 'a draft', merged: 'merged', closed: 'closed without a merge' })[pull.value!.is]);
const order: Check['is'][] = ['failed', 'running', 'passed', 'skipped'];
const listed = computed(() => [...pull.value!.checks].sort((a, b) => order.indexOf(a.is) - order.indexOf(b.is) || a.name.localeCompare(b.name)));
const sum = computed(() => order.map((is) => [pull.value!.checks.filter((c) => c.is === is).length, is] as const).filter(([n]) => n).map(([n, is]) => `${n} ${is}`).join(', '));

async function say(yes: boolean) {
  wrong.value = '';
  sending.value = true;
  try {
    await review(props.issue, pull.value!.sha, yes, text.value);
    text.value = '';
  } catch (e) {
    wrong.value = `${e instanceof Error ? e.message : String(e)}${e instanceof Offline ? ' Look at the reviews above before you try again.' : ''}`;
  }
  await read(true); // it was sent, or the message above says that the changes moved
  sending.value = false;
}
</script>

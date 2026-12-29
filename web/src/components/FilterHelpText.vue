<!-- What "How filtering works" says (FilterHelp.vue): code of its own, as the
     page shows it only once asked. -->
<template>
  <div class="fh" role="dialog" aria-label="How filtering works">
      <p class="fh-title">How filtering works</p>
      <p class="fh-lead">Each tick in the filters panel writes words into the Filter box: both say the same thing.</p>
      <div class="fh-tabs" role="tablist" aria-label="How filtering works">
        <button v-for="t in tabs" :id="`fh-tab-${t}`" :key="t" type="button" role="tab" :aria-selected="tab === t" :aria-controls="`fh-${t}`" :tabindex="tab === t ? 0 : -1" @click="tab = t" @keydown.right.prevent="tab = other(t)" @keydown.left.prevent="tab = other(t)">{{ t }}</button>
      </div>
      <div v-if="tab === 'Words'" id="fh-Words" class="fh-words" role="tabpanel" aria-labelledby="fh-tab-Words">
        <ul v-for="(col, i) in columns" :key="i">
          <li v-for="w in col" :key="w.term">
            <code>{{ w.term }}</code>
            <span>{{ w.means }}</span>
            <button type="button" class="gb-linkbtn" :aria-label="`Try ${w.example}`" @click="emit('try', w.example)">Try</button>
          </li>
        </ul>
      </div>
      <ul v-else id="fh-Ticks" class="fh-ticks" role="tabpanel" aria-labelledby="fh-tab-Ticks">
        <li v-for="t in TICKS" :key="t.means">
          <span class="fh-keys"><kbd v-for="k in t.keys" :key="k">{{ keyLabel(k) }}</kbd></span>
          <span>{{ t.means }}</span>
        </li>
      </ul>
      <p class="fh-foot">
        Words are AND’ed: <code>status:ready assignee:@me</code> is both. <kbd>Tab</kbd> completes a value.
        <button type="button" class="gb-linkbtn" @click="emit('close'), (helpOpen = true)">Every shortcut <kbd>?</kbd></button>
      </p>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue';
import { GRAMMAR, TICKS } from '@/filterhelp';
import { keyLabel } from '@/keys';
import { helpOpen } from '@/shortcuts';

const emit = defineEmits<{ try: [term: string]; close: []; here: [] }>();

const tabs = ['Words', 'Ticks'] as const;
type Tab = (typeof tabs)[number];
const tab = ref<Tab>('Words');
const other = (t: Tab): Tab => (t === 'Words' ? 'Ticks' : 'Words');
const half = Math.ceil(GRAMMAR.length / 2);
const columns = [GRAMMAR.slice(0, half), GRAMMAR.slice(half)];
onMounted(() => emit('here'));
</script>

<style scoped>
.fh { width: min(46rem, calc(100vw - 2rem)); box-sizing: border-box; padding: .875rem 1rem 1rem; font-size: .84375rem; }
.fh-title { margin: 0 0 .25rem; font-size: 1rem; font-weight: var(--w-bold); }
.fh-lead { margin: 0 0 .75rem; color: var(--dim); }
.fh-tabs { display: flex; gap: 1.25rem; border-bottom: var(--border-w) solid var(--line); }
.fh-tabs > button { padding: .5rem 0 .4375rem; border: 0; border-bottom: .125rem solid transparent; background: none; color: var(--ink); font: inherit; font-size: .875rem; cursor: pointer; }
.fh-tabs > button[aria-selected='true'] { border-bottom-color: var(--cool); font-weight: var(--w-bold); }
.fh-tabs > button:focus-visible { outline: var(--focus-w) solid var(--cool); outline-offset: .125rem; }
.fh-words { display: grid; grid-template-columns: 1fr 1fr; gap: 0 1.75rem; }
.fh-words ul, .fh-ticks { margin: 0; padding: .25rem 0 0; list-style: none; }
.fh-words li { display: grid; grid-template-columns: 9.5rem 1fr auto; align-items: center; gap: .625rem; padding: .375rem 0; border-bottom: var(--border-w) solid var(--line); }
.fh-ticks li { display: grid; grid-template-columns: 7.5rem 1fr; align-items: center; gap: .625rem; padding: .375rem 0; border-bottom: var(--border-w) solid var(--line); }
.fh code { justify-self: start; padding: .0625rem .3125rem; border: var(--border-w) solid var(--line); background: var(--panel); font-size: .78125rem; white-space: nowrap; border-radius: 6px; }
.fh-words li > span, .fh-ticks li > span:last-child { color: var(--dim); }
.fh-keys { display: inline-flex; gap: .1875rem; }
.fh kbd { min-width: .75rem; padding: 0 .3125rem; border: var(--border-w) solid var(--edge); border-bottom-width: .125rem; border-radius: var(--radius); background: var(--bg); color: var(--ink); font-family: var(--font-sans); font-size: .75rem; line-height: 1.35; text-align: center; }
.fh-foot { margin: .75rem 0 0; color: var(--dim); }
@media (max-width: 47.99rem) { .fh-words { grid-template-columns: 1fr; } }
</style>

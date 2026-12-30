<!-- Settings › Numbers: the project's own numbers, GB-39
     (docs/guide/configuration.md, Numbers). Start them: a prefix from the
     repository's name, a start above the forges' numbers (POST
     /api/numbers {prefix, start}). Once on, where they stand (GET), and
     number the issues that have none (POST {}). -->
<template>
  <div class="set-panel nb">
    <h2 class="h4">Numbers</h2>
    <p class="nb-lead">One number per issue, the same on every forge: <b>{{ now?.on ? `${now.prefix}-${now.start}` : `${prefixErr ? 'ABC' : prefix}-${start || 123}` }}</b>. The counter is kept on origin in git, or beside the board in PostgreSQL, where every writer reads it.</p>
    <p v-if="datastore && !datastore.counter" class="gb-alert" role="note">The board is kept in {{ datastore.name }}, which hands out no project numbers: the issues go by the forges' numbers. <router-link to="/settings/datastore">Datastore</router-link></p>
    <p v-if="error" class="gb-alert gb-alert-danger" role="alert">{{ error }}</p>
    <p v-if="result" class="gb-alert" role="status">{{ result }}</p>

    <template v-if="now?.on">
      <p v-if="now.ahead" class="gb-alert" role="alert">This clone has numbers that origin hasn’t. The next <router-link to="/settings/sync">Sync</router-link> sends them.</p>
      <dl class="nb-tiles">
        <div><dt>Prefix</dt><dd>{{ now.prefix }}</dd></div>
        <div><dt>Start</dt><dd>{{ now.start }}</dd></div>
        <div><dt>Next</dt><dd>{{ now.prefix }}-{{ now.next }}</dd></div>
        <div><dt>Numbered</dt><dd>{{ issuesOf(now.numbered) }}</dd></div>
      </dl>
      <div v-if="now.waiting" class="nb-wait">
        <p><b>{{ issuesOf(now.waiting) }} without a number.</b> {{ now.waiting === 1 ? 'It takes' : 'They take' }} {{ span(now) }}.</p>
        <button type="button" class="gb-btn gb-btn-primary" :disabled="busy" @click="numberAll">{{ busy ? 'Numbering…' : 'Number them now' }}</button>
      </div>
      <p v-if="now.unpushed">{{ issuesOf(now.unpushed) }} not on origin yet. The next <router-link to="/settings/sync">Sync</router-link> sends and numbers {{ now.unpushed === 1 ? 'it' : 'them' }}.</p>
      <p v-if="!now.waiting && !now.unpushed" class="nb-muted">Every issue has its number.</p>
    </template>
    <div v-else-if="now" class="nb-setup">
      <form class="nb-form" @submit.prevent="confirming = true">
        <div>
          <label class="nb-label" for="nb-prefix">Prefix</label>
          <input id="nb-prefix" v-model.trim="prefix" class="gb-input nb-prefix" autocomplete="off" :aria-invalid="!!prefixErr" />
          <p class="gb-hint" :class="{ 'nb-bad': prefixErr }">{{ prefixErr || 'From the repository’s name: its initials.' }}</p>
        </div>
        <div>
          <label class="nb-label" for="nb-start">Start</label>
          <input id="nb-start" v-model.number="start" class="gb-input nb-start" type="number" min="1" />
          <p class="gb-hint">Above every number an issue has on a forge: below it, an issue keeps its forge number (#41 is {{ prefixErr ? 'ABC' : prefix }}-41).</p>
        </div>
        <div v-if="confirming" class="nb-confirm" role="alert">
          <p><b>This starts the counter at {{ prefix }}-{{ start }}</b>, on origin (a push of refs/board/seq) or in PostgreSQL. Nothing else goes anywhere.</p>
          <div class="nb-actions">
            <button type="button" class="gb-btn gb-btn-primary" :disabled="busy" @click="begin">{{ busy ? 'Starting…' : 'Start numbering' }}</button>
            <button type="button" class="gb-btn" :disabled="busy" @click="confirming = false">Cancel</button>
          </div>
        </div>
        <button v-else type="submit" class="gb-btn gb-btn-primary nb-start-btn" :disabled="!!prefixErr || !start || datastore?.counter === false">Start numbering…</button>
      </form>
      <aside class="nb-help">
        <h3 class="nb-help-title">Once started</h3>
        <ul>
          <li>Every issue made here, or imported later, takes the next number when it reaches origin.</li>
          <li>Then this page says how many issues have none, and numbers them when you press.</li>
        </ul>
      </aside>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { getNumbers, message, numbers, type NumbersNow } from '@/api';
import { board } from '@/me';
import { datastore, loadDatastore } from '@/kept';
import { issuesOf, prefixProblem, span, suggestPrefix } from '@/numbers';

const now = ref<NumbersNow | null>(null); // where they stand
const prefix = ref('');
const start = ref(1);
const busy = ref(false);
const error = ref('');
const result = ref('');
const confirming = ref(false);
const prefixErr = computed(() => prefixProblem(prefix.value));

async function act(fn: () => Promise<string>) {
  busy.value = true;
  error.value = '';
  result.value = '';
  try {
    result.value = await fn();
    now.value = await getNumbers();
    confirming.value = false;
  } catch (e) {
    error.value = message(e);
  } finally {
    busy.value = false;
  }
}
const begin = () => act(async () => {
  const r = await numbers({ prefix: prefix.value, start: start.value });
  return `Numbering started at ${prefix.value}-${start.value}${r.where ? `, the counter ${r.where}` : ''}.`;
});
const numberAll = () => act(async () => {
  const r = await numbers();
  return r.numbered ? `${r.numbered} issue${r.numbered === 1 ? '' : 's'} numbered.` : 'No issue needed a number.';
});

onMounted(() => {
  void getNumbers().then((n) => (now.value = n), (e: unknown) => (error.value = message(e)));
  void loadDatastore();
  prefix.value = suggestPrefix(board.value?.dir.split('/').filter(Boolean).at(-1) ?? '');
});
</script>

<style scoped>
.set-panel { display: flex; flex-direction: column; gap: 1.25rem; max-width: 64rem; }
.nb h2, .nb h3, .nb p { margin: 0; }
.nb-lead { max-width: 40rem; color: var(--dim); }
.nb-muted { color: var(--dim); }
.nb-tiles { display: grid; grid-template-columns: repeat(auto-fit, minmax(9rem, 1fr)); gap: .75rem; max-width: 45rem; margin: 0; }
.nb-tiles div { padding: .75rem 1rem; border-radius: .75rem; background: var(--cool-bg); }
.nb-tiles dt { color: var(--ink); font-size: .875rem; }
.nb-tiles dd { margin: 0; font-size: 1.25rem; font-weight: 700; }
.nb-wait { display: grid; gap: .75rem; justify-items: start; }
.nb-setup { display: grid; grid-template-columns: minmax(0, 1fr) minmax(16rem, 22rem); gap: 2rem; align-items: start; }
.nb-form { display: flex; flex-direction: column; gap: 1.25rem; min-width: 0; }
.nb-label { display: block; margin-bottom: .375rem; font-weight: 700; }
.nb-prefix { max-width: 10rem; }
.nb-start { max-width: 10rem; }
.nb-bad { color: var(--ink); }
.nb-preview { padding: .75rem 1rem; background: var(--panel); border-left: 3px solid var(--edge); }
.nb-confirm { display: grid; gap: .75rem; padding: .875rem 1rem; background: var(--warm-bg); }
.nb-actions { display: flex; flex-wrap: wrap; gap: .5rem; }
.nb-start-btn { align-self: flex-start; }
.nb-help { display: flex; flex-direction: column; gap: .75rem; padding: 1.25rem 1.5rem; background: var(--panel); font-size: .875rem; }
.nb-help-title { font-size: 1.0625rem; font-weight: 700; }
.nb-help ul { display: grid; gap: .625rem; margin: 0; padding-left: 1.125rem; }
.nb-help code, .nb code { font-size: .8125rem; overflow-wrap: anywhere; }
@media (max-width: 59.99rem) {
  .nb-setup { grid-template-columns: minmax(0, 1fr); }
}
</style>

<!-- Settings › Cycle's set-up (GET and POST /api/cycle/setup): one button
     while no check is configured, a short preview of what the project's
     own files suggest, one Save; then whose signed results count. -->
<template>
  <p v-if="error" class="gb-alert gb-alert-danger" role="alert">{{ error }}</p>
  <template v-if="setup">
    <section v-if="!setup.checks.length || saved" class="cu" aria-label="Set up the cycle">
      <p v-if="saved" role="status"><b>The cycle is set up.</b> {{ setup.checks.length }} check{{ setup.checks.length === 1 ? '' : 's' }}, {{ setup.tests.length }} test suite{{ setup.tests.length === 1 ? '' : 's' }}.</p>
      <template v-else-if="!open">
        <p>This project has no check yet, so nothing can be proven.</p>
        <button type="button" class="gb-btn gb-btn-primary cu-fit" @click="open = true">Set up the cycle for this project</button>
      </template>
      <form v-else class="cu" aria-label="What the set-up writes" @submit.prevent="save">
        <template v-if="rows.length">
          <p>Found in {{ setup.proposed.source || 'the project' }}. Uncheck what you do not want.</p>
          <label v-for="r in rows" :key="r.id" class="cu-row">
            <input v-model="picked" type="checkbox" :value="r.id" />
            <span><b>{{ r.name }}</b> {{ r.kind === 'check' ? 'check' : 'test suite' }}: <code>{{ r.run }}</code><template v-if="r.dir"> in <code>{{ r.dir }}</code></template></span>
          </label>
        </template>
        <p v-else>There is no command to propose in lefthook.yml, the Makefile or package.json. Add a check below: a name and a command.</p>
        <details v-if="setup.proposed.skipped?.length">
          <summary>{{ setup.proposed.skipped.length }} command{{ setup.proposed.skipped.length === 1 ? '' : 's' }} left out</summary>
          <ul class="cu-list"><li v-for="x in setup.proposed.skipped" :key="x.name"><b>{{ x.name }}</b>: {{ x.why }}</li></ul>
        </details>
        <label v-if="setup.you" class="cu-name">
          <span>Your signing key is added too: a result counts only when a listed key signed it. It signs as</span>
          <input v-model="name" class="gb-input" aria-label="The name your key signs as" spellcheck="false" />
        </label>
        <p v-else-if="setup.key_error" class="gb-hint">Your key is not added: {{ setup.key_error }}. Without a signer, no result counts.</p>
        <div class="cu-actions">
          <button type="submit" class="gb-btn gb-btn-primary gb-btn-sm" :disabled="busy || !(picked.length || setup.you)">Save the set-up</button>
          <button type="button" class="gb-btn gb-btn-sm" :disabled="busy" @click="open = false">Cancel</button>
        </div>
      </form>
    </section>

    <p v-if="(setup.checks.length || setup.signers.length) && setup.not_on_base.length" class="gb-note" data-testid="not-on-base">
      Not on {{ setup.base }} yet: {{ setup.not_on_base.join(', ') }}. The checks and the signers count from there: commit and push.
    </p>

    <section class="cu" aria-label="The signers">
      <h3 class="h5">Signers</h3>
      <p class="gb-hint">Whose signed results count, in <code>{{ setup.signers_file }}</code>.</p>
      <ul v-if="setup.signers.length" class="cu-list">
        <li v-for="x in setup.signers" :key="x.key">
          <b>{{ x.name }}</b><template v-if="x.yours"> (your key)</template> <code>{{ x.type }} …{{ x.key.slice(-12) }}</code>
          <button type="button" class="gb-linkbtn" :disabled="busy" :aria-label="`Remove ${x.name}`" @click="write(() => removeCycleSigner(x.key))">Remove</button>
        </li>
      </ul>
      <p v-else>Nobody yet: no result can count.</p>
      <button v-if="!adding" type="button" class="gb-btn gb-btn-sm cu-fit" @click="adding = true">Add a signer</button>
      <form v-else class="cu" aria-label="Add a signer" @submit.prevent="add">
        <input v-model="who" class="gb-input" aria-label="The signer's name" placeholder="Name: one word" spellcheck="false" />
        <textarea v-model="key" class="gb-input gb-mono" rows="2" aria-label="Their public key" :placeholder="setup.you ? 'The line of their .pub file. Empty: your own key' : 'The line of their .pub file: ssh-ed25519 AAAA…'" spellcheck="false" />
        <div class="cu-actions">
          <button type="submit" class="gb-btn gb-btn-primary gb-btn-sm" :disabled="busy || !who.trim() || !(key.trim() || setup.you)">Add</button>
          <button type="button" class="gb-btn gb-btn-sm" :disabled="busy" @click="adding = false">Cancel</button>
        </div>
      </form>
    </section>

    <section v-if="setup.findings" class="cu" aria-label="The private place">
      <h3 class="h5">Private place for security findings</h3>
      <p class="gb-hint">Your machines share the findings there, and not on the board. A private repository, or a PostgreSQL database.</p>
      <form class="cu" @submit.prevent="write(() => saveFindings(place.trim(), word))">
        <input v-model="place" class="gb-input" aria-label="Its address" placeholder="https://github.com/you/findings.git" spellcheck="false" autocomplete="off" />
        <label v-if="place.trim() && !(setup.findings.asked && place.trim() === setup.findings.findings)" class="cu-row">
          <input v-model="word" type="checkbox" />
          <span>It is private, and I checked. <span class="gb-hint">Needed for a database, or a server git-board can't ask.</span></span>
        </label>
        <div class="cu-actions">
          <button type="submit" class="gb-btn gb-btn-sm" :disabled="busy || (place.trim() === setup.findings.findings && word === setup.findings.private)">Save the place</button>
        </div>
      </form>
      <p v-if="setup.findings.counts" data-testid="place-counts">In use: <b>{{ setup.findings.counts.name }}</b>{{ setup.findings.counts.read_at ? `, read ${new Date(setup.findings.counts.read_at).toLocaleString()}` : ', not read yet' }}.<template v-if="setup.findings.counts.problem"> It does not work: {{ setup.findings.counts.problem }}.</template></p>
      <p v-else-if="setup.findings.findings" class="gb-note" data-testid="place-waits">It counts once this change is on {{ setup.base }}: commit and push.</p>
    </section>
  </template>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useRoute } from 'vue-router';
import { addCycleSigner, getCycleSetup, message, removeCycleSigner, saveCycleSetup, saveFindings, type CycleSetup } from '@/api';

const emit = defineEmits<{ written: [] }>(); // .git-board.toml has other checks now

const setup = ref<CycleSetup | null>(null);
const error = ref('');
const busy = ref(false);
const open = ref(false);
const saved = ref(false);
const picked = ref<string[]>([]);
const name = ref('');
const adding = ref(false);
const who = ref('');
const key = ref('');
const place = ref('');
const word = ref(false);

const rows = computed(() =>
  (['check', 'test'] as const).flatMap((kind) =>
    Object.entries((kind === 'check' ? setup.value?.proposed.checks : setup.value?.proposed.tests) ?? {}).map(([n, s]) => ({ id: `${kind}:${n}`, kind, name: n, run: s.run.join(' '), dir: s.dir })),
  ),
);
function take(s: CycleSetup) {
  setup.value = s;
  picked.value = rows.value.map((r) => r.id);
  name.value = s.you?.name ?? '';
  place.value = s.findings?.findings ?? '';
  word.value = s.findings?.private ?? false;
}
async function write(f: () => Promise<CycleSetup>): Promise<boolean> {
  busy.value = true;
  error.value = '';
  try {
    take(await f());
    emit('written');
    return true;
  } catch (e) {
    error.value = message(e);
    return false;
  } finally {
    busy.value = false;
  }
}
async function save() {
  const of = (kind: string) => picked.value.filter((p) => p.startsWith(`${kind}:`)).map((p) => p.slice(kind.length + 1));
  if (await write(() => saveCycleSetup({ checks: of('check'), tests: of('test'), name: name.value.trim() }))) saved.value = !(open.value = false);
}
async function add() {
  if (await write(() => addCycleSigner(who.value.trim(), key.value.trim()))) {
    adding.value = false;
    who.value = key.value = '';
  }
}
// every tab of Settings is mounted at once: this one asks when it is shown
const route = useRoute();
watch(
  () => route.params.tab === 'cycle',
  (shown) => {
    if (shown && !setup.value) getCycleSetup().then(take, (e: unknown) => (error.value = message(e)));
  },
  { immediate: true },
);
</script>

<style scoped>
.cu { display: grid; gap: .5rem; min-width: 0; }
.cu p, .cu h3 { margin: 0; }
.cu-fit { justify-self: start; }
.cu-row { display: flex; align-items: flex-start; gap: .5rem; overflow-wrap: anywhere; }
.cu-list { margin: 0; padding-left: 1.25rem; overflow-wrap: anywhere; }
.cu-name { display: grid; gap: .25rem; }
.cu-name input { max-width: 20rem; }
.cu-actions { display: flex; flex-wrap: wrap; gap: .5rem; }
</style>

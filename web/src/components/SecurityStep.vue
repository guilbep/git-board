<!-- The security step (experimental; [cycle] steps lists "security"): who
     looked for security problems and at which commit, the findings and
     what became of each, and, at the step, the forms: a finding, a look. -->
<template>
  <div class="gb-sec">
    <p v-if="cycle.security_left" data-testid="security-left">Left to do: {{ cycle.security_left }}.</p>
    <p v-else-if="looks.length" data-testid="security-left">Nothing left to do here.</p>
    <p v-if="place?.problem" class="gb-note" data-testid="place-problem">The private place{{ place.name && ` ${place.name}` }} does not work: {{ place.problem }}.<template v-if="place.read_at"> Last read: {{ new Date(place.read_at).toLocaleString() }}.</template></p>
    <ul v-if="looks.length" class="gb-sec-list" aria-label="Who looked">
      <li v-for="(l, i) in looks" :key="i">Looked at by {{ byWhom(l.by, l.agent) }}<template v-if="l.commit"> at <code>{{ short(l.commit) }}</code></template> on {{ new Date(l.at).toLocaleString() }}: {{ l.body }}<span v-if="l.only_here" class="gb-hint"> (only in this clone)</span></li>
    </ul>
    <ul v-if="findings.length" class="gb-sec-list" aria-label="The findings">
      <li v-for="f in shown" :key="f.id" :data-finding="f.id">
        <b>{{ cap(f.severity) }}</b>, {{ f.state }}<template v-if="f.path">, <button type="button" class="gb-linkbtn gb-mono" @click="emit('show', f.path, f.head_line || f.line || 0)">{{ f.path }}{{ f.line ? `:${f.head_line || f.line}` : '' }}</button><template v-if="f.changed"> (the line changed since)</template></template>
        <span class="gb-hint"><template v-if="f.found">. {{ f.found }}</template><template v-else> by {{ byWhom(f.by, f.agent) }}</template></span>
        <p class="gb-sec-text">{{ f.text }}</p>
        <p v-if="f.state !== 'open'" class="gb-hint">{{ cap(f.state) }} by {{ byWhom(f.settled_by ?? '', f.settled_agent) }}{{ f.why ? `: ${f.why}` : '' }}</p>
        <p v-if="f.still" class="gb-sec-here" data-testid="still">{{ f.still }}</p>
        <p v-if="f.only_here" class="gb-sec-here" data-testid="only-here">{{ whereItIs(cycle, f) }}</p>
        <p v-if="f.answer_here" class="gb-sec-here">What became of it is only in this clone. Your team does not see it.</p>
        <p v-if="f.waits" class="gb-hint" data-testid="waits">{{ f.waits }}</p>
        <div v-if="acting || publishable(cycle, f.id)" class="gb-sec-actions">
          <template v-if="acting && unsure(f)">
            <button v-if="may || !f.still" type="button" class="gb-btn gb-btn-sm" :disabled="busy" @click="act('settle-finding', { comment: f.id, state: 'fixed' })">{{ f.still ? 'I confirm that it is fixed' : 'It is fixed' }}</button>
            <button v-if="may" type="button" class="gb-btn gb-btn-sm" :aria-expanded="accepting === f.id" :disabled="busy" @click="accepting = accepting === f.id ? '' : f.id">Accept with a reason</button>
          </template>
          <button v-if="acting && f.state !== 'open'" type="button" class="gb-btn gb-btn-sm" :disabled="busy" @click="act('settle-finding', { comment: f.id, state: 'open' })">Open again</button>
          <!-- last: it is for a problem that is dealt with -->
          <button v-if="publishable(cycle, f.id)" type="button" class="gb-btn gb-btn-sm" :disabled="busy" @click="ask(f.id)">Publish…</button>
        </div>
        <form v-if="acting && accepting === f.id && unsure(f)" class="gb-sec-form" aria-label="Accept the finding" @submit.prevent="accept(f.id)">
          <input v-model="why" class="gb-input" aria-label="Why it is accepted" placeholder="Why is it fine to leave it?" />
          <button type="submit" class="gb-btn gb-btn-primary gb-btn-sm" :disabled="busy || !why.trim()">Accept</button>
        </form>
      </li>
    </ul>
    <button v-if="findings.length > shown.length || unfolded" type="button" class="gb-linkbtn gb-sec-all" :aria-expanded="unfolded" @click="unfolded = !unfolded">{{ unfolded ? 'Hide the settled ones' : findings.length - shown.length === 1 ? 'Show the settled one' : `Show the ${findings.length - shown.length} settled ones` }}</button>
    <p v-if="here && cycle.evidence.pr?.state !== 'OPEN'" class="gb-hint">Others can merge without seeing this.</p>
    <button v-if="publishable(cycle, '')" type="button" class="gb-btn gb-btn-sm gb-sec-all" :disabled="busy" @click="ask('')">Publish all…</button>
    <div v-if="done" class="gb-alert gb-sec-kept" role="status" data-testid="imported">
      <p v-for="(l, i) in done.says" :key="i">{{ forPage(l) }}</p>
    </div>
    <div v-if="kept" class="gb-alert gb-sec-kept" :class="{ 'gb-alert-warning': !kept.place }" role="status" data-testid="kept-here">
      <p>{{ kept.says }}</p>
      <p v-if="kept.not_sent"><b>Not sent.</b> {{ kept.not_sent }}</p>
      <p class="gb-sec-path-line">{{ kept.path }}</p>
    </div>
    <PublishDialog :publishing="asked" :busy="busy" :error="refused ? error : ''" :changed="changed" @cancel="asked = null" @publish="publish" />

    <template v-if="acting">
      <form class="gb-sec-form" aria-label="A security finding" @submit.prevent="find">
        <b>Add a finding</b>
        <textarea v-model="text" class="gb-input" rows="2" aria-label="What is wrong" placeholder="What is wrong, and what does it allow?" />
        <div class="gb-sec-actions">
          <select v-model="severity" class="gb-input gb-sec-small" aria-label="How bad it is">
            <option value="high">High: it holds the step</option>
            <option value="medium">Medium</option>
            <option value="low">Low</option>
          </select>
          <input v-model="path" class="gb-input gb-sec-path" aria-label="The file, if there is one" placeholder="File (optional)" spellcheck="false" />
          <input v-model.number="line" class="gb-input gb-sec-line" type="number" min="1" aria-label="The line in the file" placeholder="Line" :disabled="!path.trim()" />
          <button type="submit" class="gb-btn gb-btn-sm" :disabled="busy || !text.trim()">Add the finding</button>
        </div>
        <div class="gb-sec-actions">
          <button type="button" class="gb-btn gb-btn-sm" :disabled="busy" @click="file?.click()">Import a scan…</button>
          <input ref="file" type="file" hidden accept=".sarif,.json,application/sarif+json,application/json" aria-label="The scan's file" @change="bring" />
          <label class="gb-sec-check"><input v-model="all" type="checkbox" /> {{ allLabel }}</label>
        </div>
        <span class="gb-hint">A file that a scanner wrote, in the SARIF format. Each problem on lines this issue changed becomes a finding.</span>
        <p v-if="unread" class="gb-save-error" role="alert">{{ unread }}</p>
      </form>
      <form v-if="may" class="gb-sec-form" aria-label="A security look" @submit.prevent="look">
        <b>Say that you looked</b>
        <span class="gb-hint">It counts for the commit{{ cycle.evidence.head ? ` ${short(cycle.evidence.head)}` : ' the branch is at' }}. A new commit asks for a new look.</span>
        <input v-model="looked" class="gb-input" aria-label="What you looked at" placeholder="What did you look at?" />
        <button type="submit" class="gb-btn gb-btn-sm" :class="cycle.security_left ? 'gb-btn-primary' : ''" :disabled="busy || !looked.trim()">I looked for security problems</button>
      </form>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, shallowRef, watch } from 'vue';
import type { Cycle, CycleActBody, Publishing, SecurityFinding } from '@/api/cycletypes';
import { allLabel, forPage } from '@/api/error';
import { byWhom, publishable, short, whereItIs } from '@/cycleact';
import PublishDialog from '@/components/PublishDialog.vue';

const props = defineProps<{ cycle: Cycle; acting: boolean; busy: boolean; error: string; act: (action: string, body?: CycleActBody) => Promise<boolean> }>();
const emit = defineEmits<{ show: [path: string, line: number] }>();

const looks = computed(() => props.cycle.evidence.security?.looks ?? []);
const findings = computed(() => props.cycle.evidence.security?.findings ?? []);
const place = computed(() => props.cycle.findings_place);
const may = computed(() => !!props.cycle.actions?.includes('security-look'));
const cap = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);

// what needs someone comes first, the worst of it at the top, then what is
// settled; many settled ones are folded
const unsure = (f: SecurityFinding) => f.state === 'open' || !!f.still;
const rank = (f: SecurityFinding) => (unsure(f) ? 0 : 3) + ['high', 'medium', 'low'].indexOf(f.severity);
const sorted = computed(() => [...findings.value].sort((a, b) => rank(a) - rank(b)));
const unfolded = ref(false);
const shown = computed(() => (unfolded.value || findings.value.length <= 5 ? sorted.value : sorted.value.filter(unsure)));

// the scan's file: read here and sent as text, so that no upload keeps it
const file = ref<HTMLInputElement>();
const all = ref(false);
const unread = ref('');
const done = ref<Cycle['import']>();
watch(() => props.busy, (b) => b && (done.value = undefined));
watch(() => props.cycle.import, (d) => d && (done.value = d));
async function bring() {
  const f = file.value?.files?.[0];
  if (!f || !file.value) return;
  unread.value = '';
  if (f.size > 10 << 20) unread.value = 'The scan has more than 10 MB: scan with fewer rules, or fewer folders.';
  else {
    try {
      await props.act('import-findings', { scan: await f.text(), ...(all.value && { all: true }) });
    } catch {
      unread.value = 'The browser could not read the file. Choose it again.';
    }
  }
  file.value.value = ''; // the same file again is a change too
}

// what was just kept in this clone, and why: said until the next act, as the
// cycle read again no longer has it
const kept = ref<Cycle['kept_here']>();
watch(() => props.busy, (b) => b && (kept.value = undefined));
watch(() => props.cycle.kept_here, (k) => k && (kept.value = k));
const here = computed(() => findings.value.some((f) => f.only_here && !f.shared));
// what the publish dialog shows, null for none: a copy, made when it opens.
// The cycle moves on under it (another page records a finding), and a yes
// is for the text the person has read alone
const asked = shallowRef<Publishing | null>(null);
const refused = ref(false); // error is this dialog's, not of an act before it
const changed = ref(false); // it shows another text than the one refused
function ask(id: string) {
  refused.value = changed.value = false;
  asked.value = publishable(props.cycle, id) ?? null;
}
async function publish() {
  const p = asked.value;
  if (!p) return;
  refused.value = changed.value = false;
  if (await props.act('publish-findings', { shown: p.shown, ...(p.finding && { comment: p.finding }) })) asked.value = null;
  else refused.value = true;
}
// refused, the cycle is read again: when the text moved, the new one shows,
// to be read before another yes
watch([refused, () => props.cycle], () => {
  const p = asked.value;
  if (!refused.value || !p) return;
  const now = publishable(props.cycle, p.finding ?? '') ?? null;
  if (now?.shown === p.shown) return;
  asked.value = now;
  refused.value = false;
  changed.value = !!now;
});

const severity = ref<'high' | 'medium' | 'low'>('high');
const text = ref('');
const path = ref('');
const line = ref<number | ''>('');
const looked = ref('');
const accepting = ref('');
const why = ref('');
async function find() {
  const p = path.value.trim();
  const ok = await props.act('security-finding', { severity: severity.value, body: text.value.trim(), ...(p && { path: p }), ...(p && line.value && { line: line.value }) });
  if (ok) text.value = path.value = line.value = '';
}
async function look() {
  if (await props.act('security-look', { body: looked.value.trim() })) looked.value = '';
}
async function accept(id: string) {
  if (await props.act('settle-finding', { comment: id, state: 'accepted', body: why.value.trim() })) accepting.value = why.value = '';
}
</script>

<style scoped>
.gb-sec, .gb-sec-form { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--space-2); min-width: 0; }
.gb-sec p { margin: 0; }
.gb-sec-list { margin: 0; padding-left: 1.25rem; overflow-wrap: anywhere; }
.gb-sec-list li + li { margin-top: var(--space-2); }
.gb-sec-here { font-size: .875rem; font-weight: 600; }
.gb-sec-kept { overflow-wrap: anywhere; }
.gb-sec-kept .gb-sec-path-line { font-size: .75rem; }
.gb-sec-all { justify-self: start; }
.gb-sec-text { white-space: pre-wrap; }
.gb-sec-form { justify-items: start; }
.gb-sec-form > textarea, .gb-sec-form > input { width: 100%; }
.gb-sec-actions { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); max-width: 100%; }
.gb-sec-check { display: inline-flex; align-items: baseline; gap: var(--space-1); }
.gb-sec-small { width: auto; }
.gb-sec-path { flex: 1 1 10rem; min-width: 0; }
.gb-sec-line { width: 6rem; }
</style>

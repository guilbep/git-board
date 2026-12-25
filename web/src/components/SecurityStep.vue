<!-- The security step (experimental; [cycle] steps lists "security"): who
     looked for security problems and at which commit, the findings and
     what became of each, and, at the step, the forms: a finding, a look. -->
<template>
  <div class="gb-sec">
    <p v-if="cycle.security_left" data-testid="security-left">Left to do: {{ cycle.security_left }}.</p>
    <p v-else-if="looks.length" data-testid="security-left">Nothing left to do here.</p>
    <ul v-if="looks.length" class="gb-sec-list" aria-label="Who looked">
      <li v-for="l in looks" :key="l.at + l.by">Looked at by {{ byWhom(l.by, l.agent) }}<template v-if="l.commit"> at <code>{{ short(l.commit) }}</code></template> on {{ new Date(l.at).toLocaleString() }}: {{ l.body }}<span v-if="l.only_here" class="gb-hint"> (only in this clone)</span></li>
    </ul>
    <ul v-if="findings.length" class="gb-sec-list" aria-label="The findings">
      <li v-for="f in findings" :key="f.id" :data-finding="f.id">
        <b>{{ cap(f.severity) }}</b>, {{ f.state }}<template v-if="f.path">, <button type="button" class="gb-linkbtn gb-mono" @click="emit('show', f.path, f.head_line || f.line || 0)">{{ f.path }}{{ f.line ? `:${f.head_line || f.line}` : '' }}</button><template v-if="f.changed"> (the line changed since)</template></template>
        <span class="gb-hint"> by {{ byWhom(f.by, f.agent) }}</span>
        <p class="gb-sec-text">{{ f.text }}</p>
        <p v-if="f.state !== 'open'" class="gb-hint">{{ cap(f.state) }} by {{ byWhom(f.settled_by ?? '', f.settled_agent) }}{{ f.why ? `: ${f.why}` : '' }}</p>
        <p v-if="f.only_here" class="gb-sec-here" data-testid="only-here">Only in this clone. Your team does not see it.</p>
        <p v-if="f.waits" class="gb-hint" data-testid="waits">{{ f.waits }}</p>
        <div v-if="acting || publishable(cycle, f.id)" class="gb-sec-actions">
          <template v-if="acting && f.state === 'open'">
            <button type="button" class="epfl-btn epfl-btn-secondary epfl-btn-sm" :disabled="busy" @click="act('settle-finding', { comment: f.id, state: 'fixed' })">It is fixed</button>
            <button v-if="may" type="button" class="epfl-btn epfl-btn-secondary epfl-btn-sm" :aria-expanded="accepting === f.id" :disabled="busy" @click="accepting = accepting === f.id ? '' : f.id">Accept with a reason</button>
          </template>
          <button v-else-if="acting" type="button" class="epfl-btn epfl-btn-secondary epfl-btn-sm" :disabled="busy" @click="act('settle-finding', { comment: f.id, state: 'open' })">Open again</button>
          <!-- last: it is for a problem that is dealt with -->
          <button v-if="publishable(cycle, f.id)" type="button" class="epfl-btn epfl-btn-secondary epfl-btn-sm" :disabled="busy" @click="ask(f.id)">Publish…</button>
        </div>
        <form v-if="acting && accepting === f.id && f.state === 'open'" class="gb-sec-form" aria-label="Accept the finding" @submit.prevent="accept(f.id)">
          <input v-model="why" class="epfl-input" aria-label="Why it is accepted" placeholder="Why is it fine to leave it?" />
          <button type="submit" class="epfl-btn epfl-btn-primary epfl-btn-sm" :disabled="busy || !why.trim()">Accept</button>
        </form>
      </li>
    </ul>
    <p v-if="here && cycle.evidence.pr?.state !== 'OPEN'" class="gb-hint">Others can merge without seeing this.</p>
    <button v-if="publishable(cycle, '')" type="button" class="epfl-btn epfl-btn-secondary epfl-btn-sm gb-sec-all" :disabled="busy" @click="ask('')">Publish all…</button>
    <div v-if="kept" class="epfl-alert epfl-alert-warning gb-sec-kept" role="status" data-testid="kept-here">
      <p>{{ kept.says }}</p>
      <p class="gb-sec-path-line">{{ kept.path }}</p>
    </div>
    <PublishDialog :publishing="asked" :busy="busy" :error="refused ? error : ''" @cancel="publishing = null" @publish="publish" />

    <template v-if="acting">
      <form class="gb-sec-form" aria-label="A security finding" @submit.prevent="find">
        <b>Add a finding</b>
        <textarea v-model="text" class="epfl-input" rows="2" aria-label="What is wrong" placeholder="What is wrong, and what does it allow?" />
        <div class="gb-sec-actions">
          <select v-model="severity" class="epfl-input gb-sec-small" aria-label="How bad it is">
            <option value="high">High: it holds the step</option>
            <option value="medium">Medium</option>
            <option value="low">Low</option>
          </select>
          <input v-model="path" class="epfl-input gb-sec-path" aria-label="The file, if there is one" placeholder="File (optional)" spellcheck="false" />
          <input v-model.number="line" class="epfl-input gb-sec-line" type="number" min="1" aria-label="The line in the file" placeholder="Line" :disabled="!path.trim()" />
          <button type="submit" class="epfl-btn epfl-btn-secondary epfl-btn-sm" :disabled="busy || !text.trim()">Add the finding</button>
        </div>
      </form>
      <form v-if="may" class="gb-sec-form" aria-label="A security look" @submit.prevent="look">
        <b>Say that you looked</b>
        <span class="gb-hint">It counts for the commit{{ cycle.evidence.head ? ` ${short(cycle.evidence.head)}` : ' the branch is at' }}. A new commit asks for a new look.</span>
        <input v-model="looked" class="epfl-input" aria-label="What you looked at" placeholder="What did you look at?" />
        <button type="submit" class="epfl-btn epfl-btn-sm" :class="cycle.security_left ? 'epfl-btn-primary' : 'epfl-btn-secondary'" :disabled="busy || !looked.trim()">I looked for security problems</button>
      </form>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import type { Cycle, CycleActBody } from '@/api/cycletypes';
import { byWhom, publishable, short } from '@/cycleact';
import PublishDialog from '@/components/PublishDialog.vue';

const props = defineProps<{ cycle: Cycle; acting: boolean; busy: boolean; error: string; act: (action: string, body?: CycleActBody) => Promise<boolean> }>();
const emit = defineEmits<{ show: [path: string, line: number] }>();

const looks = computed(() => props.cycle.evidence.security?.looks ?? []);
const findings = computed(() => props.cycle.evidence.security?.findings ?? []);
const may = computed(() => !!props.cycle.actions?.includes('security-look'));
const cap = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);

// what was just kept in this clone, and why: said until the next act, as the
// cycle read again no longer has it
const kept = ref<Cycle['kept_here']>();
watch(() => props.busy, (b) => b && (kept.value = undefined));
watch(() => props.cycle.kept_here, (k) => k && (kept.value = k));
// the publish dialog: the finding asked about, '' for all, null for none
const here = computed(() => findings.value.some((f) => f.only_here));
const publishing = ref<string | null>(null);
const asked = computed(() => (publishing.value === null ? null : (publishable(props.cycle, publishing.value) ?? null)));
const refused = ref(false); // error is this dialog's, not of an act before it
function ask(id: string) {
  refused.value = false;
  publishing.value = id;
}
async function publish(shown: string) {
  refused.value = !(await props.act('publish-findings', { shown, ...(publishing.value && { comment: publishing.value }) }));
  if (!refused.value) publishing.value = null;
}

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
.gb-sec-small { width: auto; }
.gb-sec-path { flex: 1 1 10rem; min-width: 0; }
.gb-sec-line { width: 6rem; }
</style>

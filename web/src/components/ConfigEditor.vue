<!-- .git-board.toml, edited in place: colored, checked as you type (where it
     breaks, what git-board won't use), reviewed as a diff, then saved; the
     server takes it at once. The textarea lies over its colored copy. -->
<template>
  <section class="cfg" aria-labelledby="set-file">
    <div class="cfg-head">
      <h2 id="set-file" class="h4">The file</h2>
      <code class="cfg-path">{{ file?.path }}</code>
    </div>
    <p class="gb-hint">The whole <code>.git-board.toml</code>, every tab's keys and any the forms don't show. Checked as you type; the reference beside it follows your cursor.</p>

    <!-- the save stays in reach above the editor, however far it scrolls -->
    <div class="cfg-tools" role="toolbar" aria-label="The file">
      <span class="gb-grow" />
      <span class="cfg-state" :class="stateClass" role="status">{{ stateText }}</span>
      <button v-if="dirty" type="button" class="gb-linkbtn" @click="discard">Discard changes</button>
      <button v-if="!reviewing" type="button" class="gb-btn gb-btn-primary gb-btn-sm" :disabled="!dirty || !check?.ok" @click="review">Save…</button>
      <template v-else>
        <button type="button" class="gb-btn gb-btn-sm" @click="reviewing = false">Keep editing</button>
        <button type="button" class="gb-btn gb-btn-primary gb-btn-sm" :disabled="!dirty || !check?.ok || saving" @click="save()">{{ saving ? 'Saving…' : 'Save and apply' }}</button>
      </template>
    </div>

    <p v-if="file && !file.exists && !text" class="gb-hint">
      No project file yet: every <code>ns:value</code> label is a field, in no order.
      <button type="button" class="gb-linkbtn" :disabled="initing" @click="init">{{ initing ? 'Writing…' : 'Write the default file' }}</button>
      — the statuses, priorities, kinds and estimates, the branch names and four views, each explained in a comment, seeded with origin's labels and its Project's fields when it can read them.
    </p>

    <div v-if="reviewing && dirty" class="cfg-diff" aria-label="Changes to save">
      <div v-for="(h, i) in hunks" :key="i" :class="`cfg-d cfg-d${h.op === ' ' ? 'same' : h.op === '+' ? 'add' : h.op === '-' ? 'del' : 'skip'}`">
        <span class="cfg-d-op">{{ h.op === '~' ? '' : h.op }}</span>{{ h.text }}
      </div>
    </div>

    <p v-if="saveError" class="gb-alert gb-alert-danger" role="alert">
      {{ saveError }}
      <template v-if="conflict">
        <button type="button" class="gb-linkbtn" @click="load()">Load the file as it is now (your edits are dropped)</button>
        or <button type="button" class="gb-linkbtn" :disabled="saving" @click="save(true)">overwrite it with yours</button>
      </template>
    </p>
    <p v-if="saved" class="cfg-msg cfg-msg-ok" role="status">Saved. Views, fields and sprints are live.</p>

    <div class="cfg-body">
      <div class="cfg-main">
      <div class="cfg-editor" :class="{ 'cfg-editor-err': errLine }">
        <div ref="gutter" class="cfg-gutter" aria-hidden="true">
          <div v-for="n in lines.length" :key="n" :class="{ 'cfg-err': n === errLine }">{{ n }}</div>
        </div>
        <div class="cfg-code">
          <div ref="hl" class="cfg-hl" aria-hidden="true">
            <div v-for="(line, i) in lines" :key="i" class="cfg-line" :class="{ 'cfg-err': i + 1 === errLine }">
              <span v-for="(t, j) in tomlTokens(line)" :key="j" :class="t.cls && `tk-${t.cls}`">{{ t.text }}</span>
            </div>
          </div>
          <textarea
            ref="area"
            v-model="text"
            class="cfg-area"
            spellcheck="false"
            autocapitalize="off"
            autocomplete="off"
            aria-label=".git-board.toml"
            @scroll="syncScroll"
          @click="followCursor"
          @keyup="followCursor"
          @focus="followCursor"
            @keydown.meta.s.prevent="noteUse('save'), review()"
            @keydown.ctrl.s.prevent="noteUse('save'), review()"
          />
        </div>
      </div>

      <p v-if="check?.error" class="cfg-msg cfg-msg-err" role="alert">
        <button type="button" class="gb-linkbtn" @click="goTo(check.error.line, check.error.col)">Line {{ check.error.line }}</button>: {{ check.error.message }}
      </p>
      <p v-else-if="check?.message" class="cfg-msg cfg-msg-err" role="alert">{{ check.message }}</p>
      <ul v-if="check?.warnings.length" class="cfg-msg cfg-msg-warn">
        <li v-for="w in check.warnings" :key="w">{{ w }}</li>
      </ul>

      </div>
      <aside class="cfg-doc" aria-labelledby="cfg-doc-title">
        <div class="cfg-doc-head">
          <h3 id="cfg-doc-title" class="cfg-doc-title">Reference</h3>
          <span class="gb-hint">follows your cursor</span>
        </div>
        <nav class="cfg-doc-nav" aria-label="Reference sections">
          <button v-for="d in docs" :key="d.id" type="button" class="cfg-doc-tab" :aria-current="d.id === docId ? 'true' : undefined" @click="docId = d.id">{{ d.title }}</button>
        </nav>
        <div v-if="doc" class="cfg-doc-body">
          <h4 class="cfg-doc-section">{{ doc.title }}</h4>
          <div v-if="doc.id === 'colors'" class="cfg-swatches" aria-label="The colors">
            <span v-for="c in palette" :key="c" class="gb-val" :class="`gb-c-${c}`">{{ c }}</span>
          </div>
          <div ref="docBody" class="gb-md" v-html="doc.html" />
        </div>
      </aside>
    </div>
  </section>
</template>

<script setup lang="ts">
import { noteUse } from '@/keys';
import { computed, nextTick, onMounted, ref, watch } from 'vue';
import { getConfig, getDocs, initConfig, isStale, putConfig, type ConfigFile, type DocSection } from '@/api';
import { takeFile } from '@/configmodel';
import { checkOf, type ConfigCheck } from '@/configcheck';
import { docSectionAt } from '@/configsnippets';
import { message } from '@/issue';
import { lineDiff } from '@/linediff';
import { tomlTokens } from '@/toml';

const emit = defineEmits<{ saved: [] }>();

const file = ref<ConfigFile | null>(null);
const text = ref(''); // the file as edited here
const check = ref<ConfigCheck | null>(null);
const reviewing = ref(false);
const saving = ref(false);
const saved = ref(false);
const saveError = ref('');
const conflict = ref(false);
const area = ref<HTMLTextAreaElement | null>(null);
const hl = ref<HTMLElement | null>(null);
const gutter = ref<HTMLElement | null>(null);

const lines = computed(() => text.value.split('\n'));

// the reference: the section of the table under the cursor, until a tab
// is picked by hand (kept until the cursor moves to another table)
const docs = ref<DocSection[]>([]);
const docId = ref('overview');
let cursorDoc = 'overview';
const doc = computed(() => docs.value.find((d) => d.id === docId.value) ?? docs.value[0]);
const palette = ['grey', 'blue', 'purple', 'amber', 'orange', 'green', 'red', 'teal', 'pink'];

// the section as the editor shows TOML: its examples colored, and each
// table cell labelled with its column, for the narrow layout (cards)
const docBody = ref<HTMLElement | null>(null);
watch(doc, () => void nextTick(enhanceDoc), { flush: 'post' });
function enhanceDoc() {
  const el = docBody.value;
  if (!el) return;
  for (const code of el.querySelectorAll('pre > code.language-toml')) {
    const lines = (code.textContent ?? '').replace(/\n$/, '').split('\n');
    code.replaceChildren(
      ...lines.flatMap((line, i) => [
        ...tomlTokens(line).map((t) => {
          const span = document.createElement('span');
          if (t.cls) span.className = `tk-${t.cls}`;
          span.textContent = t.text;
          return span;
        }),
        ...(i < lines.length - 1 ? [document.createTextNode('\n')] : []),
      ]),
    );
  }
  for (const table of el.querySelectorAll('table')) {
    const heads = [...table.querySelectorAll('thead th')].map((th) => th.textContent ?? '');
    for (const row of table.querySelectorAll('tbody tr')) {
      [...row.children].forEach((td, i) => ((td as HTMLElement).dataset.label = heads[i] ?? ''));
    }
  }
}

function followCursor() {
  const a = area.value;
  if (!a) return;
  const id = docSectionAt(text.value, a.selectionStart);
  if (id !== cursorDoc) docId.value = cursorDoc = id;
}
const dirty = computed(() => file.value !== null && text.value !== file.value.text);
const errLine = computed(() => check.value?.error?.line ?? 0);

const stateClass = computed(() => (!check.value ? '' : check.value.ok ? (dirty.value ? 'cfg-state-dirty' : 'cfg-state-ok') : 'cfg-state-err'));
const stateText = computed(() => {
  const c = check.value;
  if (!c) return 'Checking…';
  if (!c.ok) return c.error ? `Error on line ${c.error.line}` : 'Not valid';
  const s = c.summary;
  const parts = [`${s.fields?.length ?? 0} fields`, `${s.views?.length ?? 0} views`, `${s.sprints} sprints`].join(' · ');
  return `${dirty.value ? 'Unsaved · ' : 'Valid · '}${parts}`;
});

// the diff to save, unchanged runs folded to two lines of context
const hunks = computed(() => {
  const d = lineDiff(file.value?.text ?? '', text.value);
  const keep = d.map((l, i) => l.op !== ' ' || d.slice(Math.max(0, i - 2), i + 3).some((x) => x.op !== ' '));
  const out: { op: ' ' | '+' | '-' | '~'; text: string }[] = [];
  let skipped = 0;
  d.forEach((l, i) => {
    if (keep[i]) {
      if (skipped) out.push({ op: '~', text: `… ${skipped} unchanged line${skipped === 1 ? '' : 's'}` });
      skipped = 0;
      out.push(l);
    } else skipped++;
  });
  if (skipped) out.push({ op: '~', text: `… ${skipped} unchanged line${skipped === 1 ? '' : 's'}` });
  return out;
});

let timer: ReturnType<typeof setTimeout> | undefined;
watch(text, () => {
  saved.value = false;
  clearTimeout(timer);
  timer = setTimeout(runCheck, 300);
});

async function runCheck() {
  const t = text.value;
  // the server's dry run: what it reads, and refuses, as a save would
  let refused = '';
  try {
    await putConfig(t, '', true);
  } catch (e) {
    refused = message(e);
  }
  if (t === text.value) check.value = checkOf(t, refused);
}

function syncScroll() {
  const a = area.value;
  if (!a) return;
  if (hl.value) hl.value.style.transform = `translate(${-a.scrollLeft}px, ${-a.scrollTop}px)`;
  if (gutter.value) gutter.value.scrollTop = a.scrollTop;
}

async function select(start: number, end: number) {
  await nextTick();
  const a = area.value;
  if (!a) return;
  a.focus();
  a.setSelectionRange(start, end);
  // bring the selection into view: a line is 20px
  const line = text.value.slice(0, start).split('\n').length;
  a.scrollTop = Math.max(0, (line - 5) * 20);
  syncScroll();
  followCursor();
}

function goTo(line: number, col: number) {
  const before = lines.value.slice(0, line - 1).join('\n').length + (line > 1 ? 1 : 0);
  void select(before + col - 1, before + col - 1);
}

function review() {
  if (dirty.value && check.value?.ok) reviewing.value = true;
}

function discard() {
  text.value = file.value?.text ?? '';
  reviewing.value = false;
}

// save writes the text from the version read; overwrite, after a 412,
// over whatever the file is now
async function save(overwrite = false) {
  if (!file.value) return;
  saving.value = true;
  saveError.value = '';
  conflict.value = false;
  try {
    takeFile(await putConfig(text.value, overwrite ? '' : file.value.version));
    await load(true);
    saved.value = true;
    emit('saved');
  } catch (e) {
    conflict.value = isStale(e);
    saveError.value = `Not saved: ${message(e)}`;
  } finally {
    saving.value = false;
  }
}

async function load(keepSaved = false) {
  try {
    file.value = await getConfig();
    text.value = file.value.text;
    reviewing.value = false;
    saveError.value = '';
    conflict.value = false;
    await nextTick();
    saved.value = keepSaved;
    void runCheck();
  } catch (e) {
    saveError.value = message(e);
  }
}

// the default file, written as `git board init` does, from here
const initing = ref(false);
async function init() {
  initing.value = true;
  saveError.value = '';
  try {
    await initConfig();
    emit('saved');
    await load();
  } catch (e) {
    saveError.value = `Not written: ${message(e)}`;
  } finally {
    initing.value = false;
  }
}

onMounted(() => {
  void load();
  getDocs('configuration').then(
    (d) => (docs.value = d),
    () => (docs.value = []),
  );
});
</script>

<style scoped>
.cfg { container-type: inline-size; display: grid; gap: .5rem; }
.cfg h2, .cfg p { margin: 0; }
.cfg-head { display: flex; align-items: baseline; gap: 1rem; flex-wrap: wrap; }
.cfg-path { font-size: .8125rem; color: var(--dim); overflow-wrap: anywhere; }
.cfg-tools { position: sticky; top: var(--header-h); z-index: 5; display: flex; align-items: center; gap: .5rem; flex-wrap: wrap; padding: .5rem 0; background: var(--bg); }
.cfg-tools .gb-linkbtn { font-size: .875rem; }
.cfg-start { display: grid; gap: .5rem; padding: .75rem 1rem; border: 1px solid var(--line); border-left: 3px solid var(--cool); background: var(--panel); }
.cfg-start-do { display: flex; align-items: center; gap: .75rem; flex-wrap: wrap; }
.gb-grow { flex: 1; }
.cfg-state { font-size: .8125rem; font-weight: 700; padding: .25rem .625rem; border: 1px solid var(--line); color: var(--dim); border-radius: 6px; }
.cfg-state-ok { color: var(--ink); border-color: var(--cool-bg); background: var(--cool-bg); }
.cfg-state-dirty { color: var(--ink); border-color: var(--warm-bg); background: var(--warm-bg); }
.cfg-state-err { color: var(--ink); border-color: var(--warm); background: var(--warm-bg); }

/* the editor: gutter + code; the textarea's text is transparent over the
   colored copy, both with the same font, line height and padding */
.cfg-body { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: 1rem; align-items: start; }
.cfg-main { display: grid; gap: .5rem; min-width: 0; }
/* side by side while each half has room, else the reference under */
@container (max-width: 52rem) { .cfg-body { grid-template-columns: minmax(0, 1fr); } }
/* no container-type here either: see ConfigRefPanel — it stays off the sticky box */
.cfg-doc { position: sticky; top: calc(var(--header-h) + .75rem); display: grid; align-content: start; gap: .5rem; height: calc(100vh - var(--header-h) - 1.5rem); min-height: 0; padding: .75rem .875rem; border: 1px solid var(--line); background: var(--panel); overflow: auto; border-radius: 12px; }
@container (max-width: 52rem) { .cfg-doc { position: static; height: auto; max-height: 32rem; } }
.cfg-doc-head { display: flex; align-items: baseline; gap: .5rem; }
.cfg-doc-title { margin: 0; font-size: .8125rem; font-weight: 700; text-transform: uppercase; letter-spacing: .06em; color: var(--cool); }
.cfg-doc-nav { display: flex; flex-wrap: wrap; gap: .25rem; }
.cfg-doc-tab { padding: .125rem .5rem; border: 1px solid var(--line); background: var(--bg); color: var(--ink); font: inherit; font-size: .75rem; cursor: pointer; border-radius: 12px; }
@media (pointer: coarse) { .cfg-doc-tab { min-height: 36px; padding: 0 .75rem; } }
.cfg-doc-tab:hover { border-color: var(--ink); }
.cfg-doc-tab[aria-current] { border-color: var(--ink); background: var(--ink); color: var(--bg); font-weight: 700; }
.cfg-doc-section { margin: .5rem 0 0; font-size: 1.0625rem; font-weight: 700; }
.cfg-doc-body { container-type: inline-size; }
.cfg-doc-body .gb-md { font-size: .9375rem; }
.cfg-doc-body :deep(table) { width: 100%; border-collapse: collapse; font-size: .875rem; }
.cfg-doc-body :deep(th), .cfg-doc-body :deep(td) { padding: .375rem .5rem; border: 0; border-bottom: 1px solid var(--line); text-align: left; vertical-align: top; overflow-wrap: normal; }
.cfg-doc-body :deep(th) { background: none; font-size: .8125rem; color: var(--dim); }
.cfg-doc-body :deep(td:first-child code) { white-space: nowrap; }
.cfg-doc-body :deep(pre) { padding: .625rem .875rem; background: var(--bg); border: 1px solid var(--line); white-space: pre-wrap; overflow-wrap: anywhere; font-size: .8125rem; color: var(--ink); }
.cfg-doc-body :deep(pre code) { color: inherit; }
/* a narrow reference: each table row a card, its cells labelled */
@container (max-width: 36rem) {
  .cfg-doc-body :deep(thead) { display: none; }
  .cfg-doc-body :deep(table), .cfg-doc-body :deep(tbody), .cfg-doc-body :deep(tr), .cfg-doc-body :deep(td) { display: block; }
  .cfg-doc-body :deep(tr) { padding: .625rem .75rem; margin-top: .5rem; border: 1px solid var(--line); background: var(--bg); }
  .cfg-doc-body :deep(td) { padding: 0; border: 0; }
  .cfg-doc-body :deep(td:first-child) { font-weight: 700; }
  .cfg-doc-body :deep(td + td:not(:last-child)) { display: inline-block; margin: .25rem .5rem 0 0; font-size: .8125rem; color: var(--dim); }
  .cfg-doc-body :deep(td + td:not(:last-child)::before) { content: attr(data-label) ": "; }
  .cfg-doc-body :deep(td:last-child) { margin-top: .375rem; }
}
.cfg-swatches { display: flex; flex-wrap: wrap; gap: .25rem; }
.cfg-editor { display: flex; height: max(24rem, calc(100vh - 13rem)); border: 1px solid var(--edge); background: var(--bg); overflow: hidden; border-radius: 12px; }
.cfg-editor:focus-within { border-color: var(--ink); }
.cfg-editor-err { border-color: var(--warm); }
.cfg-gutter, .cfg-hl, .cfg-area { font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 13px; line-height: 20px; tab-size: 2; }
.cfg-gutter { flex: none; min-width: 3rem; padding: 12px 8px 12px 0; overflow: hidden; text-align: right; color: var(--dim); background: var(--panel); border-right: 1px solid var(--line); user-select: none; }
.cfg-code { position: relative; flex: 1; overflow: hidden; }
.cfg-hl { position: absolute; top: 0; left: 0; min-width: 100%; padding: 12px; white-space: pre; pointer-events: none; color: var(--ink); }
.cfg-line { min-height: 20px; }
.cfg-gutter .cfg-err { color: var(--ink); font-weight: 700; }
.cfg-hl .cfg-err { background: var(--warm-bg); box-shadow: inset 3px 0 0 var(--warm); margin: 0 -12px; padding: 0 12px; }
.cfg-area { position: absolute; inset: 0; width: 100%; height: 100%; margin: 0; padding: 12px; border: 0; outline: none; resize: none; white-space: pre; overflow: auto; overflow-wrap: normal; color: transparent; background: transparent; caret-color: var(--ink); }
.cfg-area::selection { background: color-mix(in srgb, var(--cool) 30%, transparent); }

.cfg-msg { font-size: .875rem; padding: .5rem .75rem; border-left: 3px solid; }
.cfg-msg-err { color: var(--ink); background: var(--warm-bg); border-color: var(--warm); }
.cfg-msg-warn { margin: 0; padding-left: 1.75rem; color: var(--ink); background: var(--warm-bg); border-color: var(--warm); }
.cfg-msg-ok { color: var(--ink); background: var(--cool-bg); border-color: var(--cool); }
.cfg-msg .gb-linkbtn { color: inherit; font-weight: 700; }

.cfg-diff { max-height: 20rem; overflow: auto; padding: .5rem 0; border: 1px solid var(--line); font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 12.5px; line-height: 19px; white-space: pre; border-radius: 12px; }
.cfg-d { padding: 0 .75rem; }
.cfg-d-op { display: inline-block; width: 1.25rem; color: var(--dim); }
.cfg-dadd { background: var(--cool-bg); color: var(--ink); }
.cfg-ddel { background: var(--warm-bg); color: var(--ink); text-decoration: line-through; text-decoration-color: color-mix(in srgb, currentColor 40%, transparent); }
.cfg-dskip { color: var(--dim); font-style: italic; }

.gb-linkbtn { cursor: pointer; font: inherit; display: inline-flex; align-items: center; gap: .375rem; min-height: 2rem; padding: 0 .625rem; border: 1px solid var(--line); border-radius: var(--radius); background: var(--bg); color: var(--ink); font-size: .875rem; font-weight: 600; line-height: 1.2; text-align: start; text-decoration: none; }

.gb-linkbtn:hover { border-color: var(--cool); }

.gb-linkbtn:disabled { background: var(--panel); color: var(--dim); }

@container (max-width: 66rem) {
 .cfg-body { grid-template-columns: minmax(0, 1fr); }
 .cfg-doc { position: static; height: auto; max-height: 32rem; } }
</style>
